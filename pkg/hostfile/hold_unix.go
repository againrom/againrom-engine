//go:build unix && !aix && !solaris

package hostfile

import (
	"errors"
	"io"
	"os"
	"syscall"
)

// Hold keeps the existing file at path for one holder until the answer is
// closed or the process ends, however it ends. Another Hold answers ErrHeld.
func Hold(path string) (io.Closer, error) {
	f, err := openHeld(path)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func openHeld(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrHeld
		}
		return nil, err
	}
	return f, nil
}
