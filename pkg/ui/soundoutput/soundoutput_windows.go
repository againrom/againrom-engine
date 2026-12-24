//go:build windows

package soundoutput

import "syscall"

var waveOutGetNumDevs = syscall.NewLazyDLL("winmm.dll").NewProc("waveOutGetNumDevs")

func present() bool {
	if waveOutGetNumDevs.Find() != nil {
		return true
	}
	n, _, _ := waveOutGetNumDevs.Call()
	return uint32(n) != 0
}
