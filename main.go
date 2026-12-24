package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var files embed.FS

type attempt struct {
	Invite  string `json:"invite,omitempty"`
	SDP     string `json:"sdp"`
	Address string `json:"address"`
	ID      string `json:"id"`
	result  chan string
}
type event struct {
	Kind string  `json:"kind"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	B    int     `json:"b"`
	Key  string  `json:"key"`
}
type app struct {
	sync.Mutex
	token       string
	last, start time.Time
	listening   bool
	active      bool
	allowInput  bool
	invite      string
	expires     time.Time
	granted     bool
	surface     string
	pending     *attempt
	urls        []string
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func guard(w http.ResponseWriter, r *http.Request, host string) bool {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'; img-src 'self' data:; media-src 'self' blob:")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	if r.Host != host || (r.Method != "GET" && (r.Method != "POST" || r.Header.Get("Origin") != "http://"+host || r.Header.Get("Content-Type") != "application/json")) {
		http.Error(w, "Invalid request", 403)
		return false
	}
	return true
}
func assets(w http.ResponseWriter, r *http.Request, local bool) {
	page := "client"
	if local {
		page = "host"
	}
	name, mime := "", ""
	switch r.URL.Path {
	case "/":
		name = page + ".html"
		mime = "text/html; charset=utf-8"
	case "/style.css":
		name = "style.css"
		mime = "text/css"
	case "/common.js":
		name = "common.js"
		mime = "text/javascript"
	case "/app.js":
		name = page + ".js"
		mime = "text/javascript"
	case "/mark.svg":
		name = "mark.svg"
		mime = "image/svg+xml"
	default:
		http.NotFound(w, r)
		return
	}
	b, err := files.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Write(b)
}
func (a *app) expire() {
	if a.listening && (time.Since(a.start) > 4*time.Hour || (a.invite != "" && !time.Now().Before(a.expires))) {
		a.reset()
	}
}
func (a *app) reset() {
	if a.pending != nil {
		a.pending.result <- ""
		a.pending = nil
	}
	a.active = false
	a.listening = false
	a.allowInput = false
	a.surface = ""
	a.invite = ""
	a.granted = false
	a.expires = time.Time{}
	release()
}
func (a *app) viewer(host string, network *net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r, host) {
			return
		}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !network.Contains(net.ParseIP(ip)) {
			http.Error(w, "Use the same home network", 403)
			return
		}
		if r.Method == "GET" {
			assets(w, r, false)
			return
		}
		if r.URL.Path != "/pair" {
			http.NotFound(w, r)
			return
		}
		var p attempt
		if json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&p) != nil || !strings.HasPrefix(p.SDP, "v=0") || len(p.SDP) > 60000 {
			http.Error(w, "Invalid browser offer", 400)
			return
		}
		p.Address = ip
		p.ID = rand.Text()
		p.result = make(chan string, 1)
		a.Lock()
		// The local host grants one session when it starts capture. Consume the
		// capability atomically, before sending the offer to the host window.
		if !a.listening || a.active || a.pending != nil || a.invite == "" || time.Now().After(a.expires) ||
			subtle.ConstantTimeCompare([]byte(p.Invite), []byte(a.invite)) != 1 {
			a.Unlock()
			http.Error(w, "This link is missing, expired or already used. Start a new share in CutLink and copy the full private link.", 403)
			return
		}
		p.Invite = ""
		a.invite = ""
		a.pending = &p
		a.Unlock()
		defer func() {
			a.Lock()
			if a.pending == &p {
				a.reset()
			}
			a.Unlock()
		}()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(35 * time.Second):
			http.Error(w, "The Windows app did not respond. Start a new share.", 408)
		case answer := <-p.result:
			if answer == "" {
				http.Error(w, "Sharing stopped on Windows.", 403)
				return
			}
			reply(w, map[string]string{"sdp": answer})
		}
	}
}
func (a *app) local(host string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r, host) {
			return
		}
		if r.Method == "GET" {
			assets(w, r, true)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Host")), []byte(a.token)) != 1 {
			http.Error(w, "Open CutLink.exe again.", 403)
			return
		}
		a.Lock()
		defer a.Unlock()
		a.last = time.Now()
		switch r.URL.Path {
		case "/tick":
			a.expire()
			urls := []string{}
			if a.invite != "" {
				for _, base := range a.urls {
					urls = append(urls, base+"/#"+a.invite)
				}
			}
			reply(w, map[string]any{"urls": urls, "online": len(a.urls) > 0, "pending": a.pending, "active": a.active,
				"sharing": a.listening, "resolve": editorState(), "ttl": int(time.Until(a.expires).Seconds() + 1), "controls": a.granted})
			return
		case "/open":
			a.Unlock()
			err := openEditor()
			a.Lock()
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
		case "/start":
			if len(a.urls) == 0 {
				http.Error(w, "Join a private Wi-Fi network and reopen CutLink.", 400)
				return
			}
			var capture struct {
				Surface  string
				Controls bool
			}
			if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&capture) != nil {
				http.Error(w, "Invalid capture", 400)
				return
			}
			if capture.Surface == "" {
				capture.Surface = "monitor"
			}
			if capture.Surface != "window" && capture.Surface != "monitor" && capture.Surface != "browser" {
				http.Error(w, "Unknown capture type", 400)
				return
			}
			a.reset()
			a.surface = capture.Surface
			a.listening = true
			a.start = time.Now()
			a.invite = rand.Text()
			a.expires = a.start.Add(5 * time.Minute)
			a.granted = capture.Controls && (a.surface == "monitor" || a.surface == "window")
		case "/answer":
			var data struct {
				ID, SDP string
			}
			if json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&data) != nil || a.pending == nil || a.pending.ID != data.ID {
				http.Error(w, "Pairing expired.", 409)
				return
			}
			if !strings.HasPrefix(data.SDP, "v=0") {
				http.Error(w, "Invalid response", 400)
				return
			}
			a.active = true
			a.allowInput = a.granted
			a.pending.result <- data.SDP
			a.pending = nil
		case "/events":
			if !a.active || !a.allowInput {
				http.Error(w, "Controls paused", 403)
				return
			}
			var events []event
			if json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&events) != nil || len(events) > 80 {
				http.Error(w, "Invalid events", 400)
				return
			}
			for _, e := range events {
				apply(e, a.surface)
			}
		case "/stop":
			a.reset()
		default:
			http.NotFound(w, r)
			return
		}
		reply(w, true)
	}
}
func serve(l net.Listener, h http.Handler) {
	s := &http.Server{Handler: h, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 95 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
	go s.Serve(l)
}
func main() {
	initPlatform()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		alert("Could not start the local app. " + err.Error())
		return
	}
	a := &app{token: rand.Text(), last: time.Now(), urls: []string{}}
	networks, _ := net.InterfaceAddrs()
	for _, addr := range networks {
		n, ok := addr.(*net.IPNet)
		if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
			continue
		}
		for port := 8765; port <= 8769; port++ {
			v, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", n.IP, port))
			if err != nil {
				continue
			}
			host := v.Addr().String()
			a.urls = append(a.urls, "http://"+host)
			serve(v, a.viewer(host, n))
			break
		}
	}
	host := l.Addr().String()
	serve(l, a.local(host))
	if err := showApp("http://" + host + "/#" + a.token); err != nil {
		alert("Open Edge or Chrome on Windows, then restart CutLink. " + err.Error())
		return
	}
	for {
		time.Sleep(time.Second)
		a.Lock()
		if time.Since(a.last) > 40*time.Second {
			a.reset()
			a.Unlock()
			hold(false)
			return
		}
		a.expire()
		hold(a.listening)
		if a.active && editorState() != "front" {
			release()
		}
		a.Unlock()
	}
}
