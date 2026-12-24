package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var dwmBounds = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "dwmapi.dll")).NewProc("DwmGetWindowAttribute")
var getBounds = user.NewProc("GetWindowRect")
var getMonitor = user.NewProc("MonitorFromWindow")
var monitorInfo = user.NewProc("GetMonitorInfoW")
var ancestor = user.NewProc("GetAncestor")
var visible = user.NewProc("IsWindowVisible")
var setCursor = user.NewProc("SetCursorPos")

func usePhysicalPixels() {
	f := user.NewProc("SetProcessDpiAwarenessContext")
	if f.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
		if ok, _, _ := f.Call(^uintptr(3)); ok != 0 {
			return
		}
	}
	user.NewProc("SetProcessDPIAware").Call()
}

// Query on each event because the window may move or resize during a stream.
func inputFrame(w uintptr, surface string) frame {
	if owner, _, _ := ancestor.Call(w, 3); owner != 0 && owner != w && pid(owner) == pid(w) {
		if shown, _, _ := visible.Call(owner); shown != 0 {
			w = owner
		}
	}
	if surface == "window" {
		var r frame
		if dwmBounds.Find() == nil {
			// DWMWA_EXTENDED_FRAME_BOUNDS excludes invisible resize handles.
			if result, _, _ := dwmBounds.Call(w, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); result == 0 && r.valid() {
				return r
			}
		}
		if ok, _, _ := getBounds.Call(w, uintptr(unsafe.Pointer(&r))); ok != 0 {
			return r
		}
		return frame{}
	}
	if surface != "monitor" {
		return frame{}
	}
	// Use the monitor containing Resolve, including displays left of the primary.
	m, _, _ := getMonitor.Call(w, 2)
	var info struct {
		Size         uint32
		Screen, Work frame
		Flags        uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := monitorInfo.Call(m, uintptr(unsafe.Pointer(&info))); ok != 0 {
		return info.Screen
	}
	return frame{}
}
