//go:build windows

package systemclick

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	getDoubleClickTime = user32.NewProc("GetDoubleClickTime")
	getSystemMetrics   = user32.NewProc("GetSystemMetrics")
	systemParameters   = user32.NewProc("SystemParametersInfoW")
)

// The SystemParametersInfo actions that read the keyboard's repeat.
const (
	spiGetKeyboardSpeed = 0x0a
	spiGetKeyboardDelay = 0x16
)

// keyRepeat is the user's repeat delay, 0 to 3, and speed, 0 to 31.
func keyRepeat() (delay, speed int32) {
	if systemParameters.Find() != nil {
		return 1, 31
	}
	if ok, _, _ := systemParameters.Call(spiGetKeyboardDelay, 0, uintptr(unsafe.Pointer(&delay)), 0); ok == 0 || delay < 0 || delay > 3 {
		delay = 1
	}
	if ok, _, _ := systemParameters.Call(spiGetKeyboardSpeed, 0, uintptr(unsafe.Pointer(&speed)), 0); ok == 0 || speed < 0 || speed > 31 {
		speed = 31
	}
	return delay, speed
}

// The GetSystemMetrics indices of the double-click rectangle's width and
// height.
const (
	smCXDoubleClk = 36
	smCYDoubleClk = 37
)

// read is the user's double-click time and rectangle.
func read() Setting {
	s := Fallback
	if getDoubleClickTime.Find() != nil || getSystemMetrics.Find() != nil {
		return s
	}
	if ms, _, _ := getDoubleClickTime.Call(); uint32(ms) > 0 {
		s.Time = time.Duration(uint32(ms)) * time.Millisecond
	}
	if w, _, _ := getSystemMetrics.Call(smCXDoubleClk); int32(w) > 0 {
		s.Width = int(int32(w))
	}
	if h, _, _ := getSystemMetrics.Call(smCYDoubleClk); int32(h) > 0 {
		s.Height = int(int32(h))
	}
	return s
}
