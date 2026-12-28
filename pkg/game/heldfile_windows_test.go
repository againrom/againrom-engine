package game

import (
	"syscall"
	"testing"
)

// closeToReaders holds path as a program that shares it with nobody does. The
// answer lets it go.
func closeToReaders(t *testing.T, path string) func() {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	held := true
	free := func() {
		if held {
			held = false
			_ = syscall.CloseHandle(h)
		}
	}
	t.Cleanup(free)
	return free
}
