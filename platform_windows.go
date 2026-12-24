package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var foreground = user.NewProc("GetForegroundWindow")
var sender = user.NewProc("SendInput")

var atPoint = user.NewProc("WindowFromPoint")
var pidFor = user.NewProc("GetWindowThreadProcessId")
var imagePath = kernel.NewProc("QueryFullProcessImageNameW")
var held = map[uint16]bool{}
var buttons = [3]bool{}

func ptr(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func initPlatform() {
	runtime.LockOSThread()
	usePhysicalPixels()
}
func alert(s string) {
	user.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(ptr(s))), uintptr(unsafe.Pointer(ptr("CutLink"))), 48)
}
func hold(active bool) {
	v := uintptr(0x80000000)
	if active {
		v |= 1
	}
	kernel.NewProc("SetThreadExecutionState").Call(v)
}
func showApp(url string) error {
	for _, name := range []string{"Microsoft/Edge/Application/msedge.exe", "Google/Chrome/Application/chrome.exe"} {
		for _, root := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			dir := os.Getenv(root)
			if dir == "" {
				continue
			}
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err == nil {
				cmd := exec.Command(path, "--app="+url, "--window-size=860,780")
				if cmd.Start() == nil {
					go cmd.Wait()
					return nil
				}
			}
		}
	}
	return errors.New("Edge or Chrome was not found.")
}
func pid(w uintptr) uint32 {
	var n uint32
	pidFor.Call(w, uintptr(unsafe.Pointer(&n)))
	return n
}
func resolve(w uintptr) bool {
	if w == 0 {
		return false
	}
	h, err := syscall.OpenProcess(0x1000, false, pid(w))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var name [1024]uint16
	n := uint32(len(name))
	ok, _, _ := imagePath.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&n)))
	return ok != 0 && strings.EqualFold(filepath.Base(syscall.UTF16ToString(name[:])), "Resolve.exe")
}

var findCB = syscall.NewCallback(func(w, flag uintptr) uintptr {
	v, _, _ := user.NewProc("IsWindowVisible").Call(w)
	if v == 0 || !resolve(w) {
		return 1
	}
	if flag != 0 {
		mini, _, _ := user.NewProc("IsIconic").Call(w)
		if mini != 0 {
			user.NewProc("ShowWindowAsync").Call(w, 9)
		}
		user.NewProc("SetForegroundWindow").Call(w)
	}
	return 0
})

func findResolve(focus uintptr) bool {
	v, _, _ := user.NewProc("EnumWindows").Call(findCB, focus)
	return v == 0
}
func editorState() string {
	w, _, _ := foreground.Call()
	if resolve(w) {
		return "front"
	}
	if findResolve(0) {
		return "open"
	}
	return "closed"
}
func openEditor() error {
	if findResolve(1) {
		return nil
	}
	path := filepath.Join(os.Getenv("ProgramFiles"), "Blackmagic Design", "DaVinci Resolve", "Resolve.exe")
	if _, err := os.Stat(path); err != nil {
		return errors.New("Open DaVinci Resolve from your Start menu, then come back here.")
	}
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	if cmd.Start() != nil {
		return errors.New("Open DaVinci Resolve from your Start menu.")
	}
	go cmd.Wait()
	return nil
}

// Windows x64 INPUT has eight bytes before its 32-byte union.
type input struct {
	typ, pad uint32
	data     [8]uint32
}

func send(i input) { sender.Call(1, uintptr(unsafe.Pointer(&i)), unsafe.Sizeof(i)) }
func key(k uint16, up bool) {
	i := input{typ: 1}
	i.data[0] = uint32(k)
	if up {
		i.data[1] = 2
		delete(held, k)
	} else {
		held[k] = true
	}
	if k >= 0x21 && k <= 0x2e {
		i.data[1] |= 1
	}
	send(i)
}
func mouse(flags uint32, delta int) {
	i := input{}
	i.data[2] = uint32(delta)
	i.data[3] = flags
	send(i)
}

var downFlags = [3]uint32{2, 32, 8}

func release() {
	for k := range held {
		key(k, true)
	}
	for b, on := range buttons {
		if on {
			mouse(downFlags[b]*2, 0)
			buttons[b] = false
		}
	}
}

var keys = map[string]uint16{
	"ControlLeft": 17, "ControlRight": 17, "ShiftLeft": 16, "ShiftRight": 16, "Space": 32, "Enter": 13, "Escape": 27,
	"ArrowLeft": 37, "ArrowRight": 39, "ArrowUp": 38, "ArrowDown": 40, "Delete": 46, "Backspace": 8, "Home": 36, "End": 35,
	"PageUp": 33, "PageDown": 34, "Minus": 189, "Equal": 187, "Comma": 188, "Period": 190, "Slash": 191,
	"BracketLeft": 219, "BracketRight": 221, "Backslash": 220, "Semicolon": 186, "Quote": 222, "Backquote": 192,
}

func code(s string) uint16 {
	if len(s) == 4 && s[:3] == "Key" && s[3] >= 'A' && s[3] <= 'Z' {
		return uint16(s[3])
	}
	if len(s) == 6 && s[:5] == "Digit" && s[5] >= '0' && s[5] <= '9' {
		return uint16(s[5])
	}
	return keys[s]
}
func apply(e event, surface string) {
	if e.Kind == "release" {
		release()
		return
	}
	w, _, _ := foreground.Call()
	if !resolve(w) {
		release()
		return
	}
	switch e.Kind {
	case "kd", "ku":
		k := code(e.Key)
		if k == 0 {
			return
		}
		if e.Kind == "ku" {
			if held[k] {
				key(k, true)
			}
			return
		}
		if (held[17] && (k == 27 || k == 46)) || (k == 17 && (held[27] || held[46])) {
			return
		}
		key(k, false)
	case "move", "down", "up", "wheel":
		if e.B < 0 || e.B > 2 {
			return
		}
		if e.Kind == "up" {
			if buttons[e.B] {
				mouse(downFlags[e.B]*2, 0)
				buttons[e.B] = false
			}
			return
		}
		x, y, ok := inputFrame(w, surface).point(e.X, e.Y)
		if !ok {
			release()
			return
		}
		target, _, _ := atPoint.Call(packedPoint(x, y))
		if target == 0 || pid(target) != pid(w) {
			release()
			return
		}
		if ok, _, _ := setCursor.Call(uintptr(x), uintptr(y)); ok == 0 {
			release()
			return
		}
		if e.Kind == "down" {
			mouse(downFlags[e.B], 0)
			buttons[e.B] = true
		}
		if e.Kind == "wheel" {
			if e.B == 0 {
				mouse(2048, 120)
			} else {
				mouse(2048, -120)
			}
		}
	}
}
