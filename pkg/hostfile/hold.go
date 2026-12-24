package hostfile

import "errors"

// ErrHeld says that another holder has the file.
var ErrHeld = errors.New("the file is held")
