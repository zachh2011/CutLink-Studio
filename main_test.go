package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGates(t *testing.T) {
	a := &app{token: "test", urls: []string{"http://192.168.1.2:8765"}}
	_, network, _ := net.ParseCIDR("192.168.1.0/24")
	host := "192.168.1.2:8765"
	lan := a.viewer(host, network)
	local := a.local(host)
	req := func(h http.Handler, addr, origin, token, route, body string, want int) {
		r := httptest.NewRequest("POST", "http://"+host+"/"+route, strings.NewReader(body))
		r.RemoteAddr = addr + ":54321"
		r.Header.Set("Origin", "http://"+origin)
		r.Header.Set("X-Host", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s received %d, want %d", route, w.Code, want)
		}
	}
	other := "192.168.1.4"
	req(lan, "192.168.2.3", host, "", "pair", "{}", 403)
	req(lan, other, "outside", "", "pair", "{}", 403)
	req(lan, other, host, "test", "events", "[]", 404)
	req(local, other, host, "", "start", "{}", 403)
	req(local, other, host, "test", "events", "[]", 403)
	req(lan, other, host, "", "pair", "{\"sdp\":\"v=0\"}", 403)
	req(local, other, host, "test", "start", "{}", 200)
	req(local, other, host, "test", "answer", "{}", 409)
	req(local, other, host, "test", "stop", "{}", 200)
	if a.active || a.allowInput || a.listening {
		t.Fatal("failed to stop")
	}
}
func TestBrowser(t *testing.T) {
	runner := os.Getenv("CUTLINK_TEST")
	if runner == "" {
		t.Skip("optional integration test")
	}
	a := &app{token: "test", last: time.Now()}
	l, _ := net.Listen("tcp4", "127.0.0.1:0")
	v, _ := net.Listen("tcp4", "127.0.0.1:0")
	defer l.Close()
	defer v.Close()
	_, network, _ := net.ParseCIDR("127.0.0.0/8")
	host := l.Addr().String()
	viewer := v.Addr().String()
	a.urls = []string{"http://" + viewer}
	serve(l, a.local(host))
	serve(v, a.viewer(viewer, network))
	cmd := exec.Command("node", runner, "http://"+host+"/#test", a.urls[0])
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestInviteExpiry(t *testing.T) {
	a := &app{listening: true, invite: "unused", start: time.Now(), expires: time.Now().Add(-time.Second), granted: true}
	a.expire()
	if a.listening || a.invite != "" || a.granted {
		t.Fatal("expired link retained")
	}
	a.listening = true
	a.active = true
	a.allowInput = true
	a.expire()
	if !a.active {
		t.Fatal("link expiry cut off a connected viewer")
	}
	a.start = time.Now().Add(-5 * time.Hour)
	a.expire()
	if a.active || a.allowInput || a.listening {
		t.Fatal("session did not stop")
	}
}
