package mod

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"againrom/pkg/formats/res"
	"againrom/pkg/hostfile"
)

// viewHoldMu serializes holds: one load holds its views from Hold until
// release. The map is guarded apart from the hold lock so OpenTree can read it
// while the holder runs.
var (
	viewHoldMu sync.Mutex
	viewSeq    int64
	viewHeld   = struct {
		sync.RWMutex
		byPath map[string]Tree
	}{byPath: map[string]Tree{}}
)

// Hold shares a view for one load. Readers report paths that cannot be opened.
func Hold(paths []string) (release func()) {
	release, _ = HoldDraft(paths, nil)
	return release
}

type FolderDraft struct {
	Dir   string
	Files map[string][]byte
}

func HoldDraft(paths []string, draft *FolderDraft) (func(), error) {
	viewHoldMu.Lock()
	registered := make([]string, 0, len(paths))
	seen := map[string]bool{}
	var once sync.Once
	release := func() {
		once.Do(func() {
			viewHeld.Lock()
			for _, p := range registered {
				delete(viewHeld.byPath, p)
			}
			viewHeld.Unlock()
			viewHoldMu.Unlock()
		})
	}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		t, ok := heldTreeOf(p)
		if draft != nil && p == draft.Dir {
			if !ok || t.view == nil {
				release()
				return nil, &fs.PathError{Op: "draft", Path: p, Err: fs.ErrInvalid}
			}
			for _, rel := range slices.Sorted(maps.Keys(draft.Files)) {
				if err := t.holdFile(rel, draft.Files[rel]); err != nil {
					release()
					return nil, err
				}
			}
		}
		if !ok {
			continue
		}
		viewHeld.Lock()
		viewHeld.byPath[p] = t
		viewHeld.Unlock()
		registered = append(registered, p)
	}
	return release, nil
}

// Overlay the held listing before any reader sees it. ReadInside, the digest
// and the script loader then see the same bytes, including a new entry.
func (t Tree) holdFile(rel string, data []byte) error {
	name, err := modFilePath(rel)
	if err != nil {
		return err
	}
	dir, err := t.host(path.Dir(name))
	if err != nil {
		return err
	}
	v := t.view
	key := v.key(dir)
	list, ok := v.dirs[key]
	if !ok || list.err != nil {
		return &fs.PathError{Op: "draft", Path: dir, Err: fs.ErrInvalid}
	}
	base := path.Base(name)
	if full, err := t.host(name); err == nil {
		base = filepath.Base(full)
	}
	info := packedInfo{&packedNode{name: base, Size: int64(len(data))}}
	entry := &viewEntry{name: base, info: info}
	i, exists := slices.BinarySearchFunc(list.entries, base, func(e fs.DirEntry, s string) int { return strings.Compare(e.Name(), s) })
	if exists && !hostfile.IsFileEntry(list.entries[i]) {
		return &fs.PathError{Op: "draft", Path: name, Err: fs.ErrInvalid}
	}
	if data == nil {
		if exists {
			list.entries = slices.Delete(list.entries, i, i+1)
			v.dirs[key] = list
			delete(v.files, filepath.Join(key, base))
		}
		return nil
	}
	if exists {
		list.entries[i] = entry
	} else {
		list.entries = slices.Insert(list.entries, i, fs.DirEntry(entry))
	}
	v.dirs[key] = list
	full, real := filepath.Join(dir, base), filepath.Join(key, base)
	v.inside(dir, full, entry)
	v.lstats[full], v.stats[real] = infoResult{info, nil}, infoResult{info, nil}
	v.files[real] = fileResult{data: data}
	return nil
}

// heldView is the tree registered for path while a hold is active.
func heldView(path string) (Tree, bool) {
	viewHeld.RLock()
	t, ok := viewHeld.byPath[path]
	viewHeld.RUnlock()
	return t, ok
}

// heldTreeOf opens one held tree: a packed RES through a held archive, or a
// folder through a view captured by walking it.
func heldTreeOf(path string) (Tree, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return Tree{}, false
	}
	if hostfile.IsFile(st) {
		a, err := res.OpenFileIndex(path)
		if err != nil {
			return Tree{}, false
		}
		p, err := newPackedTree(newHeldPacked(a))
		if err != nil {
			return Tree{}, false
		}
		return Tree{path: path, packed: p, held: nextViewStamp()}, true
	}
	return Tree{path: path, view: newFolderView(path), held: nextViewStamp()}, true
}

// nextViewStamp names one held view; each hold makes its own stamp so the
// description and digest memo never crosses loads.
func nextViewStamp() string {
	viewSeq++
	return "held-" + strconv.FormatInt(viewSeq, 10)
}

type fileResult struct {
	data []byte
	err  error
}

type infoResult struct {
	info fs.FileInfo
	err  error
}

type dirResult struct {
	entries []fs.DirEntry
	err     error
}

type pathResult struct {
	path string
	err  error
}

// treeView is one held view of a folder mod's files. It keeps the host calls
// the mod readers make, answered from what the hold captured or from the first
// use, so every reader of one load sees the same files. A nil view is the
// plain host call.
type treeView struct {
	root     string
	mu       sync.Mutex
	files    map[string]fileResult
	stats    map[string]infoResult
	lstats   map[string]infoResult
	dirs     map[string]dirResult
	resolved map[string]pathResult
}

// Capture listings and heldAtStart bytes without following links.
// Readers share immutable bytes, fetching other files on first use.
func newFolderView(root string) *treeView {
	v := &treeView{
		root:     root,
		files:    map[string]fileResult{},
		stats:    map[string]infoResult{},
		lstats:   map[string]infoResult{},
		dirs:     map[string]dirResult{},
		resolved: map[string]pathResult{},
	}
	v.capture(root, true)
	return v
}

// heldAtStart reports a file whose bytes a view takes before any reader asks:
// what can change the game and is small. A picture, a sound or a large file is
// read at its first use, so a file no reader opens is never loaded.
func heldAtStart(name string, size int64) bool {
	return size <= MaxFileBytes && !drawnOrPlayed(name)
}

// capture records dir's listing and entries, recurses into its folders and
// reads the bytes of the files heldAtStart names.
func (v *treeView) capture(dir string, top bool) {
	info, lerr := os.Lstat(dir)
	ck := filepath.Clean(dir)
	v.mu.Lock()
	v.lstats[ck] = infoResult{info, lerr}
	v.mu.Unlock()
	if lerr == nil && info.Mode()&fs.ModeSymlink == 0 {
		if r, err := v.resolve(dir); err == nil {
			v.mu.Lock()
			v.stats[r] = infoResult{info, nil}
			v.mu.Unlock()
		}
	}
	if !top && (lerr != nil || !info.IsDir()) {
		return
	}
	entries, err := os.ReadDir(dir)
	key := v.key(dir)
	if err != nil {
		v.mu.Lock()
		v.dirs[key] = dirResult{err: err}
		v.mu.Unlock()
		return
	}
	captured := v.captureEntries(dir, entries)
	v.mu.Lock()
	v.dirs[key] = dirResult{entries: captured}
	v.mu.Unlock()
	rel, _ := filepath.Rel(v.root, dir)
	for i, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || Kept(filepath.ToSlash(filepath.Join(rel, e.Name())), e.IsDir()) {
			continue
		}
		child := filepath.Join(dir, e.Name())
		if e.IsDir() {
			v.capture(child, false)
			continue
		}
		info, ierr := captured[i].Info()
		if ierr != nil || !hostfile.IsFile(info) || !heldAtStart(e.Name(), info.Size()) {
			continue
		}
		ckey := v.key(child)
		data, rerr := os.ReadFile(child)
		v.mu.Lock()
		v.files[ckey] = fileResult{data: data, err: rerr}
		v.mu.Unlock()
	}
}

// captureEntries keeps each entry's info and lstat, and the stat of each name
// that is not a link.
func (v *treeView) captureEntries(dir string, entries []fs.DirEntry) []fs.DirEntry {
	out := make([]fs.DirEntry, len(entries))
	for i, e := range entries {
		info, err := e.Info()
		child := filepath.Clean(filepath.Join(dir, e.Name()))
		v.inside(dir, child, e)
		v.mu.Lock()
		v.lstats[child] = infoResult{info: info, err: err}
		v.mu.Unlock()
		if err == nil && info.Mode()&fs.ModeSymlink == 0 {
			if r, rerr := v.resolve(child); rerr == nil {
				v.mu.Lock()
				if _, ok := v.stats[r]; !ok {
					v.stats[r] = infoResult{info: info}
				}
				v.mu.Unlock()
			}
		}
		out[i] = &viewEntry{name: e.Name(), typ: e.Type(), info: info, err: err}
	}
	return out
}

// inside keeps the resolved path of an entry that is no link: its folder's
// resolved path and its own name, without asking the host for each file.
func (v *treeView) inside(dir, child string, e fs.DirEntry) {
	if e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return
	}
	parent, err := v.resolve(dir)
	if err != nil {
		return
	}
	real := filepath.Join(parent, e.Name())
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, p := range []string{child, real} {
		if _, ok := v.resolved[p]; !ok {
			v.resolved[p] = pathResult{path: real}
		}
	}
}

// viewEntry is a listing entry whose info the view already holds.
type viewEntry struct {
	name string
	typ  fs.FileMode
	info fs.FileInfo
	err  error
}

func (e *viewEntry) Name() string               { return e.name }
func (e *viewEntry) IsDir() bool                { return e.typ.IsDir() }
func (e *viewEntry) Type() fs.FileMode          { return e.typ }
func (e *viewEntry) Info() (fs.FileInfo, error) { return e.info, e.err }

// resolve is resolvedPath kept in the view, so ReadInside checks the same
// physical path through the hold.
func (v *treeView) resolve(p string) (string, error) {
	if v == nil {
		return resolvedPath(p)
	}
	p = filepath.Clean(p)
	v.mu.Lock()
	if r, ok := v.resolved[p]; ok {
		v.mu.Unlock()
		return r.path, r.err
	}
	v.mu.Unlock()
	r, err := resolvedPath(p)
	v.mu.Lock()
	if have, ok := v.resolved[p]; ok {
		v.mu.Unlock()
		return have.path, have.err
	}
	v.resolved[p] = pathResult{path: r, err: err}
	if err == nil {
		if _, ok := v.resolved[r]; !ok {
			v.resolved[r] = pathResult{path: r}
		}
	}
	v.mu.Unlock()
	return r, err
}

// key is the view's name for p: its resolved path when resolution works,
// else the clean path.
func (v *treeView) key(p string) string {
	if r, err := v.resolve(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// readFile is os.ReadFile over the held view, keeping bytes and errors.
func (v *treeView) readFile(p string) ([]byte, error) {
	if v == nil {
		return os.ReadFile(p)
	}
	k := v.key(p)
	v.mu.Lock()
	if r, ok := v.files[k]; ok {
		v.mu.Unlock()
		return r.data, r.err
	}
	v.mu.Unlock()
	data, err := os.ReadFile(p)
	v.mu.Lock()
	if r, ok := v.files[k]; ok {
		v.mu.Unlock()
		return r.data, r.err
	}
	v.files[k] = fileResult{data: data, err: err}
	v.mu.Unlock()
	return data, err
}

// readDir is os.ReadDir over the held view, keeping the listing and error.
// The listing is shared and read only, as listDir shares its own.
func (v *treeView) readDir(p string) ([]fs.DirEntry, error) {
	if v == nil {
		return os.ReadDir(p)
	}
	k := v.key(p)
	v.mu.Lock()
	if r, ok := v.dirs[k]; ok {
		v.mu.Unlock()
		return r.entries, r.err
	}
	v.mu.Unlock()
	entries, err := os.ReadDir(p)
	if err == nil {
		entries = v.captureEntries(p, entries)
	}
	v.mu.Lock()
	if r, ok := v.dirs[k]; ok {
		v.mu.Unlock()
		return r.entries, r.err
	}
	v.dirs[k] = dirResult{entries: entries, err: err}
	v.mu.Unlock()
	return entries, err
}

// stat is os.Stat over the held view, keeping the info and error.
func (v *treeView) stat(p string) (fs.FileInfo, error) {
	if v == nil {
		return os.Stat(p)
	}
	k := v.key(p)
	v.mu.Lock()
	if r, ok := v.stats[k]; ok {
		v.mu.Unlock()
		return r.info, r.err
	}
	v.mu.Unlock()
	info, err := os.Stat(p)
	v.mu.Lock()
	if r, ok := v.stats[k]; ok {
		v.mu.Unlock()
		return r.info, r.err
	}
	v.stats[k] = infoResult{info: info, err: err}
	v.mu.Unlock()
	return info, err
}

// lstat is os.Lstat over the held view; a link keeps its own info.
func (v *treeView) lstat(p string) (fs.FileInfo, error) {
	if v == nil {
		return os.Lstat(p)
	}
	k := filepath.Clean(p)
	v.mu.Lock()
	if r, ok := v.lstats[k]; ok {
		v.mu.Unlock()
		return r.info, r.err
	}
	v.mu.Unlock()
	info, err := os.Lstat(p)
	v.mu.Lock()
	if r, ok := v.lstats[k]; ok {
		v.mu.Unlock()
		return r.info, r.err
	}
	v.lstats[k] = infoResult{info: info, err: err}
	v.mu.Unlock()
	return info, err
}

// walkView walks root as filepath.WalkDir walks it: links are not followed,
// relative slash paths are passed with "." for the top.
func walkView(root string, v *treeView, fn fs.WalkDirFunc) error {
	var walk func(host string, d fs.DirEntry) error
	walk = func(host string, d fs.DirEntry) error {
		rel, err := filepath.Rel(root, host)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if err := fn(rel, d, nil); err != nil || !d.IsDir() {
			if err == fs.SkipDir && d.IsDir() {
				err = nil
			}
			return err
		}
		entries, err := v.readDir(host)
		if err != nil {
			err = fn(rel, d, err)
			if err != nil {
				if err == fs.SkipDir && d.IsDir() {
					err = nil
				}
				return err
			}
		}
		for _, e := range entries {
			if err := walk(filepath.Join(host, e.Name()), e); err != nil {
				if err == fs.SkipDir {
					break
				}
				return err
			}
		}
		return nil
	}
	info, err := v.lstat(root)
	if err != nil {
		err = fn(".", nil, err)
	} else {
		err = walk(root, fs.FileInfoToDirEntry(info))
	}
	if err == fs.SkipDir || err == fs.SkipAll {
		return nil
	}
	return err
}

// viewFS is the held folder as an fs.FS: it reads through the view and keeps
// os.DirFS's slash paths.
type viewFS struct {
	root string
	view *treeView
}

func (f *viewFS) host(op, name string) (string, error) {
	if !fs.ValidPath(name) {
		return "", &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		return f.root, nil
	}
	return filepath.Join(f.root, filepath.FromSlash(name)), nil
}

func (f *viewFS) Open(name string) (fs.File, error) {
	h, err := f.host("open", name)
	if err != nil {
		return nil, err
	}
	info, err := f.view.stat(h)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	if info.IsDir() {
		entries, err := f.view.readDir(h)
		if err != nil {
			return nil, &fs.PathError{Op: "open", Path: name, Err: err}
		}
		return &viewDir{name: name, info: info, entries: entries}, nil
	}
	data, err := f.view.readFile(h)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &viewFile{name: name, info: info, r: bytes.NewReader(data)}, nil
}

func (f *viewFS) ReadDir(name string) ([]fs.DirEntry, error) {
	h, err := f.host("readdir", name)
	if err != nil {
		return nil, err
	}
	entries, err := f.view.readDir(h)
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	return entries, nil
}

func (f *viewFS) ReadFile(name string) ([]byte, error) {
	h, err := f.host("readfile", name)
	if err != nil {
		return nil, err
	}
	data, err := f.view.readFile(h)
	if err != nil {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: err}
	}
	return data, nil
}

func (f *viewFS) Stat(name string) (fs.FileInfo, error) {
	h, err := f.host("stat", name)
	if err != nil {
		return nil, err
	}
	info, err := f.view.stat(h)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return info, nil
}

type viewFile struct {
	name string
	info fs.FileInfo
	r    *bytes.Reader
}

func (f *viewFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *viewFile) Read(b []byte) (int, error) { return f.r.Read(b) }
func (f *viewFile) Close() error               { return nil }

type viewDir struct {
	name    string
	info    fs.FileInfo
	entries []fs.DirEntry
	done    int
}

func (d *viewDir) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *viewDir) Close() error               { return nil }
func (d *viewDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: errors.New("is a directory")}
}

func (d *viewDir) ReadDir(n int) ([]fs.DirEntry, error) {
	rest := d.entries[d.done:]
	if n > 0 && len(rest) > n {
		rest = rest[:n]
	}
	if n > 0 && len(rest) == 0 {
		return nil, io.EOF
	}
	d.done += len(rest)
	return slices.Clone(rest), nil
}

// heldPacked is a packed archive whose node bytes are kept: at Hold for the
// files heldAtStart names, and on first use for the rest.
type heldPacked struct {
	a     *res.FileArchive
	nodes []res.Node
	roots []int
	mu    sync.Mutex
	bytes map[int]packedResult
}

type packedResult struct {
	data []byte
	err  error
}

func newHeldPacked(a *res.FileArchive) *heldPacked {
	nodes, roots := a.Tree()
	h := &heldPacked{a: a, nodes: nodes, roots: roots, bytes: map[int]packedResult{}}
	for i, n := range nodes {
		if n.Dir || !heldAtStart(n.Name, n.Size) {
			continue
		}
		data, err := a.ReadNode(i)
		h.bytes[i] = packedResult{data: data, err: err}
	}
	return h
}

func (h *heldPacked) Tree() ([]res.Node, []int) { return h.nodes, h.roots }

func (h *heldPacked) ReadNode(i int) ([]byte, error) {
	h.mu.Lock()
	if r, ok := h.bytes[i]; ok {
		h.mu.Unlock()
		return r.data, r.err
	}
	h.mu.Unlock()
	data, err := h.a.ReadNode(i)
	h.mu.Lock()
	if r, ok := h.bytes[i]; ok {
		h.mu.Unlock()
		return r.data, r.err
	}
	h.bytes[i] = packedResult{data: data, err: err}
	h.mu.Unlock()
	return data, err
}

// NodeFile is the archive's own: parts of a file are read from the disk.
func (h *heldPacked) NodeFile(i int) (string, int64, int64, error) { return h.a.NodeFile(i) }
