package ui

import (
	"encoding/binary"
	"syscall"
	"time"
)

func init() {
	// The Darwin timeval holds 64-bit seconds and 32-bit microseconds.
	if raw, err := syscall.Sysctl("kern.boottime"); err == nil && len(raw) >= 12 {
		tv := []byte(raw)
		systemBoot = time.Unix(int64(binary.NativeEndian.Uint64(tv)), int64(binary.NativeEndian.Uint32(tv[8:]))*1000)
	}
}
