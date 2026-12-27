package res

import (
	"io"
	"io/fs"
	"os"
)

// FileArchive is a read-only archive index backed by a host file. It retains
// only the registry and path index; each ReadFile opens and reads one payload.
// It is suitable for large optional archives whose complete bytes must not
// remain resident.
type FileArchive struct {
	path    string
	entries []Entry
	index   map[string]int
	nodes   []node
	roots   []int
}

// OpenFileIndex reads only the fixed header and registry from path.
func OpenFileIndex(path string) (*FileArchive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	a, err := ReadIndex(f, info.Size())
	if err != nil {
		return nil, err
	}
	a.path = path
	return a, nil
}

// ReadIndex reads the fixed header and registry of the total bytes under f.
// The index has no host file, so it names entries and reads none.
func ReadIndex(f io.ReaderAt, total int64) (*FileArchive, error) {
	header := make([]byte, min(max(total, 0), headerSize))
	if _, err := io.ReadFull(io.NewSectionReader(f, 0, total), header); err != nil {
		return nil, err
	}
	regOffset, headerNodeCount, err := checkHeader(header, total)
	if err != nil {
		return nil, err
	}
	nodeBytes := headerNodeCount * nodeSize
	records := make([]byte, int(nodeBytes))
	if n, err := f.ReadAt(records, regOffset); err != nil || int64(n) != nodeBytes {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	nodes, err := parseNodeRecords(records, regOffset, total, int(headerNodeCount))
	if err != nil {
		return nil, err
	}
	entries, index, roots, err := indexNodes(nodes)
	if err != nil {
		return nil, err
	}
	return &FileArchive{entries: entries, index: index, nodes: nodes, roots: roots}, nil
}

// Has reports whether the index names an entry, whatever the case of name.
func (a *FileArchive) Has(name string) bool {
	if a == nil {
		return false
	}
	_, ok := a.index[normalize(name)]
	return ok
}

func (a *FileArchive) Entries() []Entry {
	if a == nil {
		return nil
	}
	out := make([]Entry, len(a.entries))
	copy(out, a.entries)
	return out
}

func (a *FileArchive) ReadFile(name string) ([]byte, error) {
	if a == nil {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
	}
	i, ok := a.index[normalize(name)]
	if !ok {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
	}
	e := a.entries[i]
	return a.readRange(name, e.Offset, e.Size)
}

// readRange reads size bytes at offset of the archive's file.
func (a *FileArchive) readRange(name string, offset, size int64) ([]byte, error) {
	f, err := os.Open(a.path)
	if err != nil {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: err}
	}
	defer f.Close()
	out := make([]byte, int(size))
	n, err := f.ReadAt(out, offset)
	if err != nil && err != io.EOF {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: err}
	}
	if int64(n) != size {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: io.ErrUnexpectedEOF}
	}
	return out, nil
}
