package hostfile

import "io/fs"

// IsFile reports whether info is an ordinary file, one whose bytes a program
// reads and writes as they are: a regular file, and on Windows also a file a
// cloud folder keeps, which carries a reparse point of its keeper and reads as
// irregular. A folder, a link, a junction, a socket, a pipe and a device are
// none.
func IsFile(info fs.FileInfo) bool {
	mode := info.Mode()
	return mode.IsRegular() || mode.Type() == fs.ModeIrregular && keptByCloud(info)
}

// IsFileEntry is IsFile of a folder's entry.
func IsFileEntry(e fs.DirEntry) bool {
	if e.Type() != fs.ModeIrregular {
		return e.Type().IsRegular()
	}
	info, err := e.Info()
	return err == nil && IsFile(info)
}
