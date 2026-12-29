//go:build !windows && (!unix || aix || solaris)

package hostfile

import (
	"errors"
	"io"
	"os"
)

// Hold is not offered here: no file is ever held.
func Hold(string) (io.Closer, error) { return nil, errors.ErrUnsupported }

func openHeld(path string) (*os.File, error) { return os.Open(path) }
