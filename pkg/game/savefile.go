package game

import (
	"fmt"
	"os"

	"againrom/pkg/hostfile"
)

// ReadSaveFile bounds explicit-path reads with the same ceiling as SaveStore.
func ReadSaveFile(path string) ([]byte, error) {
	data, _, err := readSaveWithInfo(path)
	return data, err
}

// readSaveWithInfo returns the identity of the file that supplied the bytes.
// A sync program can replace a save between the directory scan and Open,
// keeping both length and timestamp. Using the directory entry here could
// cache the new label against the old file, or the old label against its
// replacement.
func readSaveWithInfo(path string) ([]byte, os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !hostfile.IsFile(info) {
		return nil, nil, fmt.Errorf("save input is not a regular file")
	}
	data, err := readBoundedSave(f, info.Size())
	return data, info, err
}
