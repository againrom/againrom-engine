package hostfile

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
)

// State is what lay at a path when a file there was read or chosen: no file,
// or a file with these bytes. A File that names it is written only over that.
type State struct {
	Present bool
	Sum     [sha256.Size]byte
}

// StateOf is the state of a file that holds b.
func StateOf(b []byte) *State { return &State{Present: true, Sum: sha256.Sum256(b)} }

// NoFile is the state of a path with no file.
func NoFile() *State { return &State{} }

// Look is the state of path now. A file that another program holds closed to
// readers is the error.
func Look(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NoFile(), nil
	}
	if err != nil {
		return nil, err
	}
	return StateOf(b), nil
}

// ErrChanged marks the refusal to replace a file that is no longer the one
// that was read or chosen.
var ErrChanged = errors.New("the file was changed by another program")

// ChangedError is ErrChanged for the file at Path.
type ChangedError struct{ Path string }

func (e *ChangedError) Error() string {
	return e.Path + " was changed by another program meanwhile and is not written over"
}
func (e *ChangedError) Unwrap() error { return ErrChanged }

// still refuses file i when its path no longer holds what the row names.
func (t *txn) still(i int) error {
	f := t.s.Files[i]
	if f.Was == nil {
		return nil
	}
	now, err := Look(f.Path)
	if err != nil {
		return err
	}
	if *now != *f.Was {
		return t.changed(i)
	}
	return nil
}

func (t *txn) changed(i int) error {
	if t.s.Changed != nil {
		return t.s.Changed(i)
	}
	return &ChangedError{Path: t.s.Files[i].Path}
}
