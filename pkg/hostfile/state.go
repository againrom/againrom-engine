package hostfile

import (
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

// State records absence, file bytes or the tree chosen for replacement.
type State struct {
	Present bool
	Sum     [sha256.Size]byte
	folder  *folderState
}

type folderState struct {
	root    fs.FileInfo
	entries map[string]folderEntry
}

type folderEntry struct {
	kind fs.FileMode
	link string
	sum  [sha256.Size]byte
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

// LookFolder includes every name, even empty directories.
func LookFolder(path string) (*State, error) {
	return readFolder(path, path)
}

func readFolder(root, display string) (*State, error) {
	tree := &folderState{entries: make(map[string]folderEntry)}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root && d.IsDir() {
			dir, err := os.Open(path)
			if err != nil {
				return err
			}
			defer dir.Close()
			tree.root, err = dir.Stat()
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entry := folderEntry{kind: d.Type()}
		switch {
		case entry.kind&fs.ModeSymlink != 0:
			entry.link, err = os.Readlink(path)
		case IsFileEntry(d):
			if path == root {
				return fs.ErrInvalid
			}
			entry.sum, err = folderFileSum(path)
		case runtime.GOOS == "windows" && entry.kind == fs.ModeIrregular:
			// A junction can appear as an irregular directory reparse point.
			entry.link, err = os.Readlink(path)
			if errors.Is(err, fs.ErrInvalid) || errors.Is(err, errors.ErrUnsupported) {
				err = nil
			}
		}
		if err != nil {
			return &fs.PathError{Op: "read", Path: filepath.Join(display, rel), Err: err}
		}
		if path == root && entry.link == "" {
			return fs.ErrInvalid
		}
		tree.entries[rel] = entry
		return nil
	})
	if err != nil {
		if tree.root == nil && errors.Is(err, fs.ErrNotExist) {
			return NoFile(), nil
		}
		return nil, err
	}
	return &State{Present: true, folder: tree}, nil
}

func folderFileSum(path string) (sum [sha256.Size]byte, err error) {
	f, err := openHeld(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return [sha256.Size]byte(h.Sum(nil)), err
}

func (was *State) checkFolder(root, display string) error {
	now, err := readFolder(root, display)
	if errors.Is(err, fs.ErrNotExist) {
		var file *fs.PathError
		if errors.As(err, &file) {
			return &ChangedError{Path: file.Path}
		}
	}
	if err != nil {
		return err
	}
	if !was.Present && !now.Present {
		return nil
	}
	if was.folder == nil || now.folder == nil {
		return &ChangedError{Path: display}
	}
	a, b := was.folder.root, now.folder.root
	if (a == nil) != (b == nil) || a != nil && !os.SameFile(a, b) {
		return &ChangedError{Path: display}
	}
	old, current := was.folder.entries, now.folder.entries
	if maps.Equal(old, current) {
		return nil
	}
	var directory string
	for _, entries := range []map[string]folderEntry{old, current} {
		for _, name := range slices.Sorted(maps.Keys(entries)) {
			before, had := old[name]
			after, has := current[name]
			if had == has && before == after {
				continue
			}
			if had && !before.kind.IsDir() || has && !after.kind.IsDir() {
				return &ChangedError{Path: filepath.Join(display, name)}
			}
			directory = name
		}
	}
	return &ChangedError{Path: filepath.Join(display, directory)}
}

var ErrChanged = errors.New("the file was changed by another program")

// ChangedError is ErrChanged for the file at Path.
type ChangedError struct{ Path string }

func (e *ChangedError) Error() string {
	return e.Path + " was changed by another program meanwhile and is not written over"
}
func (e *ChangedError) Unwrap() error { return ErrChanged }

// still refuses file i when its path no longer holds what the row names.
func (t *txn) still(i int, path string) error {
	f := t.s.Files[i]
	if f.Was == nil {
		return nil
	}
	if f.Folder != "" {
		err := f.Was.checkFolder(path, f.Path)
		if errors.Is(err, ErrChanged) && t.s.Changed != nil {
			return t.changed(i)
		}
		return err
	}
	now, err := Look(path)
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
