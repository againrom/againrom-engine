//go:build windows

package hostfile

import (
	"errors"
	"io"
	"os"
	"syscall"
)

// windowsSharingViolation is the refusal of a file another holder writes: each
// holder opens it to write and shares it with readers alone.
const windowsSharingViolation = syscall.Errno(32)

// Hold keeps the existing file at path for one holder until the answer is
// closed or the process ends, however it ends. Another Hold answers ErrHeld.
func Hold(path string) (io.Closer, error) {
	f, err := openExisting(path, syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_DELETE)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func openHeld(path string) (*os.File, error) {
	return openExisting(path, syscall.GENERIC_READ, 0)
}

func openExisting(path string, access, share uint32) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, access, share, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windowsSharingViolation) {
		return nil, ErrHeld
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
