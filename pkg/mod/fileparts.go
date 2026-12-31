package mod

import (
	"bytes"
	"io"
	"os"
	"path"
	"path/filepath"
	"sync"

	"againrom/pkg/namefold"
)

// FileParts reads parts of one file.
type FileParts interface {
	io.ReaderAt
	Size() int64
}

// Sheet is the file in parts, whether it comes in parts or in Bytes.
func (f InstallFile) Sheet() FileParts {
	if f.Parts != nil {
		return f.Parts
	}
	return bytes.NewReader(f.Bytes)
}

// parted reports a file that comes in parts: a .256 sheet of a dense mod.
func (f InstallFile) parted() bool {
	return f.Density > 1 && f.Frames == nil && namefold.Host(path.Ext(f.Address)) == ".256"
}

// atDensity is f in a mod that states density, in the form such a mod's file
// has.
func (f InstallFile) atDensity(density int) (InstallFile, error) {
	f.Density = max(density, 1)
	switch parted := f.parted(); {
	case parted && f.Parts == nil:
		f.Parts, f.Bytes = f.Sheet(), nil
	case !parted && f.Parts != nil:
		b, err := f.Read()
		if err != nil {
			return InstallFile{}, refuseSource(Source{Mod: f.Mod, File: f.File}, "file.os", "%v", err)
		}
		f.Bytes, f.Parts = b, nil
	}
	return f, nil
}

// KeepOpen holds the host file of f's parts open for many reads, until
// release. Without it each read opens the file.
func (f InstallFile) KeepOpen() (release func()) {
	p, ok := f.Parts.(*filePart)
	if !ok {
		return func() {}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.kept != nil {
		return func() {}
	}
	file, err := os.Open(p.path)
	if err != nil {
		return func() {} // the reads report it
	}
	p.kept = file
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.kept.Close()
		p.kept = nil
	}
}

// filePart is the size bytes at at of a host file. It holds no bytes and no
// view of the mod's folder, so a front end can keep it for good.
type filePart struct {
	path     string
	at, size int64
	mu       sync.RWMutex
	kept     *os.File
}

func (p *filePart) Size() int64 { return p.size }

func (p *filePart) ReadAt(b []byte, off int64) (int, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	file := p.kept
	if file == nil {
		var err error
		if file, err = os.Open(p.path); err != nil {
			return 0, err
		}
		defer file.Close()
	}
	return io.NewSectionReader(file, p.at, p.size).ReadAt(b, off)
}

// parts is the file rel of the tree in parts: of the host's file, or of the
// bytes of a draft and of a mod held in memory.
func (t Tree) parts(rel string) (FileParts, error) {
	if t.packed != nil {
		n, err := t.packed.find("open", rel)
		if err != nil {
			return nil, err
		}
		if a, ok := t.packed.a.(interface {
			NodeFile(i int) (string, int64, int64, error)
		}); ok {
			name, at, size, err := a.NodeFile(n.index)
			return &filePart{path: name, at: at, size: size}, err
		}
		b, err := t.packed.read(n)
		return bytes.NewReader(b), err
	}
	h := filepath.Join(t.path, filepath.FromSlash(rel))
	info, err := t.view.stat(h)
	if err != nil {
		return nil, err
	}
	if _, draft := info.(packedInfo); draft {
		b, err := t.view.readFile(h)
		return bytes.NewReader(b), err
	}
	return &filePart{path: h, size: info.Size()}, nil
}
