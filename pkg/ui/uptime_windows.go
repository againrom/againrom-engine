package ui

import (
	"syscall"
	"time"
)

func init() {
	ms, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetTickCount64").Call()
	systemBoot = time.Now().Add(-time.Duration(ms) * time.Millisecond)
}
