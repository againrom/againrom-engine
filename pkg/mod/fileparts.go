package mod

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"againrom/pkg/formats/sprpack"
)

// FileParts reads parts of one file.
type FileParts interface {
	io.ReaderAt
	Size() int64
}

// headBytes is how much of a file its head reads at a time. The size, the
// palette and the clear colours of a PNG mostly fit.
const headBytes = 1024

// Head reads p from its start, a small part at a time.
func Head(p FileParts) io.Reader {
	return bufio.NewReaderSize(io.NewSectionReader(p, 0, p.Size()), headBytes)
}

// ReadParts is the whole of p, read at once.
func ReadParts(p FileParts) ([]byte, error) {
	b := make([]byte, p.Size())
	n, err := p.ReadAt(b, 0)
	if n == len(b) {
		err = nil
	}
	return b, err
}

// Stamp writes to w what names the content of p without reading a host file:
// its path, place, size and time. Bytes held in memory are written whole.
func Stamp(w io.Writer, p FileParts) {
	f, ok := p.(*filePart)
	if !ok {
		fmt.Fprintf(w, "%d\n", p.Size())
		io.Copy(w, io.NewSectionReader(p, 0, p.Size()))
		return
	}
	written := f.written
	if written.IsZero() { // a packed mod's own file
		if info, err := os.Stat(f.path); err == nil {
			written = info.ModTime()
		}
	}
	fmt.Fprintf(w, "%q %d %d %d\n", f.path, f.at, f.size, written.UnixNano())
}

// Folder reports a sheet given as a folder of frames.
func (f InstallFile) Folder() bool { return f.Frames != nil || f.FrameParts != nil }

// FrameNumbers are the numbers of the folder's frames, sorted.
func (f InstallFile) FrameNumbers() []int {
	out := slices.AppendSeq(slices.Collect(maps.Keys(f.Frames)), maps.Keys(f.FrameParts))
	slices.Sort(out)
	return out
}

// emptyFolder makes f a folder with no frame, in the form its density has.
func (f *InstallFile) emptyFolder() {
	f.Frames, f.FrameParts = nil, nil
	if f.Density > 1 {
		f.FrameParts = map[int]FileParts{}
	} else {
		f.Frames = map[int][]byte{}
	}
}

// putFrame makes b frame i of the folder f; a nil b takes the frame out.
func (f InstallFile) putFrame(i int, b []byte) {
	switch {
	case b == nil:
		delete(f.Frames, i)
		delete(f.FrameParts, i)
	case f.FrameParts != nil:
		f.FrameParts[i] = bytes.NewReader(b)
	default:
		f.Frames[i] = b
	}
}

// Sheet is the file in parts, whether it comes in parts or in Bytes.
func (f InstallFile) Sheet() FileParts {
	if f.Parts != nil {
		return f.Parts
	}
	return bytes.NewReader(f.Bytes)
}

// parted reports a file that comes in parts: a .256 or .16a sheet of a dense
// mod.
func (f InstallFile) parted() bool {
	return f.Density > 1 && !f.Folder() && InParts(f.Address)
}

// InParts reports the name of a file a dense mod gives in parts: a sheet, or a
// frame in a sheet's folder of files/.
func InParts(rel string) bool {
	return FrameFolder(rel) != "" || sheetFolder(rel) && checkFrameFolder("", rel) == nil
}

// atDensity is f in a mod that states density, in the form such a mod's file
// has. A folder's frames are its own copy of the map.
func (f InstallFile) atDensity(density int) (InstallFile, error) {
	f.Density = max(density, 1)
	if f.Folder() {
		out := f
		out.emptyFolder()
		for i, b := range f.Frames {
			if out.Frames != nil {
				out.Frames[i] = b
			} else {
				out.FrameParts[i] = bytes.NewReader(b)
			}
		}
		for i, p := range f.FrameParts {
			if out.FrameParts != nil {
				out.FrameParts[i] = p
				continue
			}
			b, err := ReadParts(p)
			if err != nil {
				return InstallFile{}, refuseSource(Source{Mod: f.Mod, File: f.File + "/" + sprpack.FrameName(i)}, "file.os", "%v", err)
			}
			out.Frames[i] = b
		}
		return out, nil
	}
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
	written  time.Time // as the view read it; zero in a packed mod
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
	return &filePart{path: h, size: info.Size(), written: info.ModTime()}, nil
}
