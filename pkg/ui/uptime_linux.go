package ui

import (
	"syscall"
	"time"
	"unsafe"
)

func init() {
	const clockBoottime = 7
	var uptime syscall.Timespec
	if _, _, err := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockBoottime, uintptr(unsafe.Pointer(&uptime)), 0); err == 0 {
		systemBoot = time.Now().Add(-time.Duration(uptime.Nano()))
	}
}
