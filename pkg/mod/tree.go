package mod

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"againrom/pkg/formats/res"
	"againrom/pkg/hostfile"
	"againrom/pkg/namefold"
)

// PackedPrefix and PackedExt frame the file name of a packed mod in the mods
// directory: mod-<id>.res.
const (
	PackedPrefix = "mod-"
	PackedExt    = ".res"
)

// PackedName is the file name of mod id packed into one RES file.
func PackedName(id string) string { return PackedPrefix + id + PackedExt }

// packedID is the id a packed mod's file name names, when the name is
// mod-<id>.res with a valid id.
func packedID(name string) (string, bool) {
	if !strings.HasPrefix(name, PackedPrefix) || !strings.HasSuffix(name, PackedExt) {
		return "", false
	}
	id := strings.TrimSuffix(strings.TrimPrefix(name, PackedPrefix), PackedExt)
	return id, ValidID(id)
}

// looksPacked reports whether a file of the mods directory is meant as a
// packed mod: its name, case folded, is mod*.res.
func looksPacked(name string) bool {
	low := namefold.Host(name)
	return strings.HasPrefix(low, "mod") && strings.HasSuffix(low, PackedExt)
}

// Tree is the files of one mod: the folder the mod is, or the RES file it is
// packed into. Every reader of a mod's files reads through a Tree, so a
// packed mod is the same tree under the same checks as its folder. Paths are
// slash-separated and relative to the mod's top. In a packed mod a name
// matches without case (ASCII and CP866 Cyrillic, namefold.ModTree), and a
// folder's name matches the same way, not as the host file system folds it. A path with a component starting with a dot is refused by every
// reader, in a folder and in a packed mod.
type Tree struct {
	path   string
	packed *packedTree
	draft  bool      // the editor's reading, see Draft
	view   *treeView // the held view of a folder's files, see Hold
	held   string    // the stamp of the hold this tree belongs to; "" when not held
}

// OpenTree opens the mod at path: a folder, or a packed mod's RES file. A
// path that is not a regular file is read as a folder, so a missing folder
// fails where it is read, as before. While a hold covers path, it answers the
// held tree.
func OpenTree(path string) (Tree, error) {
	if t, ok := heldView(path); ok {
		return t, nil
	}
	st, err := os.Stat(path)
	if err != nil || !hostfile.IsFile(st) {
		return Tree{path: path}, nil
	}
	a, err := res.OpenFileIndex(path)
	if err != nil {
		return Tree{}, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", path, err), err, path)
	}
	p, err := newPackedTree(a)
	if err != nil {
		return Tree{}, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", path, err), err, path)
	}
	return Tree{path: path, packed: p}, nil
}

// openPackedBytes is the tree of a packed mod held in memory.
func openPackedBytes(name string, b []byte) (Tree, error) {
	a, err := res.OpenBytes(b)
	if err != nil {
		return Tree{}, err
	}
	p, err := newPackedTree(a)
	if err != nil {
		return Tree{}, err
	}
	return Tree{path: name, packed: p}, nil
}

// Path is the mod's folder or RES file.
func (t Tree) Path() string { return t.path }

// Draft is the tree as the editor reads it: a data file that does not parse
// is listed with the files its rows name left out. The game's own reading
// refuses the mod over it.
func (t Tree) Draft() Tree {
	t.draft = true
	return t
}

// Packed reports whether the mod is a RES file.
func (t Tree) Packed() bool { return t.packed != nil }

// host is the file system path of name in a folder, found by the mod tree's
// own name rule: each component is looked up in the folder's listing, an exact
// name first, then a name equal under namefold.ModTree. A name the listing
// does not hold under that rule is not found, whatever the host's own folding
// would open, so a folder and its pack answer one way.
func (t Tree) host(name string) (string, error) {
	if t.view != nil {
		return t.hostIn(name, t.view.readDir)
	}
	return t.hostIn(name, nil)
}

func matchingEntry(entries []fs.DirEntry, name string) fs.DirEntry {
	var folded fs.DirEntry
	key := namefold.ModTree(name)
	for _, e := range entries {
		if e.Name() == name {
			return e
		}
		if folded == nil && namefold.ModTree(e.Name()) == key {
			folded = e
		}
	}
	return folded
}

// A nil list selects the live folder cache.
func (t Tree) hostIn(name string, list func(string) ([]fs.DirEntry, error)) (string, error) {
	cur := t.path
	parent := ""
	if name == "." || name == "" {
		return cur, nil
	}
	for _, c := range strings.Split(filepath.ToSlash(name), "/") {
		if c == "" || c == "." {
			continue
		}
		var found fs.DirEntry
		if list == nil {
			found = liveEntry(cur, c)
		} else if entries, err := list(cur); err == nil {
			found = matchingEntry(entries, c)
		}
		if found == nil {
			return "", &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
		parent = path.Join(parent, found.Name())
		if Kept(parent, found.IsDir()) {
			return "", &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
		cur = filepath.Join(cur, found.Name())
	}
	return cur, nil
}

// ReadFile reads the file name, unbounded and without ReadInside's checks;
// the manifest and the settings are read so.
func (t Tree) ReadFile(name string) ([]byte, error) {
	if err := refuseDotted(name); err != nil {
		return nil, err
	}
	if t.packed == nil {
		h, err := t.host(name)
		if err != nil {
			return nil, err
		}
		return t.view.readFile(h)
	}
	return t.packed.readFile(name)
}

// Stat describes name, following a folder's links.
func (t Tree) Stat(name string) (fs.FileInfo, error) {
	if err := refuseDotted(name); err != nil {
		return nil, err
	}
	if t.packed == nil {
		h, err := t.host(name)
		if err != nil {
			return nil, err
		}
		return t.view.stat(h)
	}
	return t.packed.stat(name)
}

// Lstat describes name without following a folder's links.
func (t Tree) Lstat(name string) (fs.FileInfo, error) {
	if err := refuseDotted(name); err != nil {
		return nil, err
	}
	if t.packed == nil {
		h, err := t.host(name)
		if err != nil {
			return nil, err
		}
		return t.view.lstat(h)
	}
	return t.packed.stat(name)
}

// ReadDir lists the folder name, sorted by name.
func (t Tree) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := refuseDotted(name); err != nil {
		return nil, err
	}
	if t.packed == nil {
		h, err := t.host(name)
		if err != nil {
			return nil, err
		}
		entries, err := t.view.readDir(h)
		rel, _ := filepath.Rel(t.path, h)
		return withoutKept(filepath.ToSlash(rel), entries), err
	}
	entries, err := t.packed.readDir(name)
	if err != nil {
		return nil, err
	}
	n, _ := t.packed.lookup(name)
	return withoutKept(n.path, entries), nil
}

// FS is the tree as a file system rooted at the mod's top.
func (t Tree) FS() fs.FS {
	if t.packed != nil {
		return t.packed
	}
	if t.view != nil {
		return &viewFS{root: t.path, view: t.view}
	}
	return os.DirFS(t.path)
}

// WalkDir walks the whole tree in name order, giving fn each relative slash
// path ("." for the top). A folder is walked as filepath.WalkDir walks it.
func (t Tree) WalkDir(fn fs.WalkDirFunc) error {
	if t.packed != nil {
		return fs.WalkDir(t.packed, ".", fn)
	}
	if t.view != nil {
		return walkView(t.path, t.view, fn)
	}
	return filepath.WalkDir(t.path, func(p string, d fs.DirEntry, err error) error {
		rel, rerr := filepath.Rel(t.path, p)
		if rerr != nil {
			return rerr
		}
		return fn(filepath.ToSlash(rel), d, err)
	})
}

// WalkVisible skips the root, dotted names and editor copies with their contents.
func (t Tree) WalkVisible(fn func(rel string, d fs.DirEntry) error) error {
	return t.walkVisible(fn, nil)
}

func (t Tree) walkVisible(fn func(string, fs.DirEntry) error, left func(string)) error {
	return t.WalkDir(func(rel string, d fs.DirEntry, err error) error {
		if err != nil || rel == "." {
			return err
		}
		kept := Kept(rel, d.IsDir())
		if kept && left != nil {
			left(rel)
		}
		if kept || strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		return fn(rel, d)
	})
}

func modFilePath(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || path.IsAbs(name) || strings.HasPrefix(name, "/") {
		return "", Refuse("editor.mod.why.ref.inside", fmt.Errorf("%q is not a path inside the mod folder", name), name)
	}
	rel := path.Clean(name)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", Refuse("editor.mod.why.ref.inside", fmt.Errorf("%q is not a path inside the mod folder", name), name)
	}
	if err := refuseDotted(rel); err != nil {
		return "", err
	}
	return rel, nil
}

// noModFile is the refusal of a path the mod holds no file at.
func noModFile(rel string) error {
	log := fmt.Errorf("%s: no such file in the mod folder", rel)
	file := rel[strings.LastIndexAny(rel, " \t\r\n\f")+1:]
	if file == "" || strings.Contains(rel, "\n") {
		return log
	}
	return Refuse("editor.mod.why.nofile", log, file)
}

// ReadInside reads a regular file within the mod, returning its relative
// slash path. Absolute paths, backslashes and paths that resolve outside the
// mod are refused, and so is a file over MaxFileBytes.
func (t Tree) ReadInside(name string) ([]byte, string, error) {
	rel, err := modFilePath(name)
	if err != nil {
		return nil, "", err
	}
	missing := func() error { return noModFile(rel) }
	if t.packed != nil {
		n, ok := t.packed.lookup(rel)
		switch {
		case !ok:
			return nil, "", missing()
		case n.Dir:
			return nil, "", Refuse("editor.mod.why.tree.notfile", fmt.Errorf("%s is not a file", rel), rel)
		case n.Size > MaxFileBytes:
			return nil, "", Refuse("editor.mod.why.tree.big", fmt.Errorf("%s is larger than %d bytes", rel, MaxFileBytes), rel, MaxFileBytes)
		}
		data, err := t.packed.read(n)
		return data, rel, err
	}
	full, err := t.host(rel)
	if err != nil {
		return nil, "", missing()
	}
	root, err := t.view.resolve(t.path)
	if err != nil {
		return nil, "", err
	}
	real, err := t.view.resolve(full)
	if err != nil {
		return nil, "", missing()
	}
	if real != root && !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return nil, "", Refuse("editor.mod.why.tree.outside", fmt.Errorf("%q leads outside the mod folder", name), name)
	}
	st, err := t.view.stat(real)
	if err != nil || !hostfile.IsFile(st) {
		return nil, "", Refuse("editor.mod.why.tree.notfile", fmt.Errorf("%s is not a file", rel), rel)
	}
	if st.Size() > MaxFileBytes {
		return nil, "", Refuse("editor.mod.why.tree.big", fmt.Errorf("%s is larger than %d bytes", rel, MaxFileBytes), rel, MaxFileBytes)
	}
	data, err := t.view.readFile(real)
	return data, rel, err
}

// ReadListed reads the regular files of one folder as ReadInside reads each,
// for entries that hold the folder's listing: the folder is resolved and
// checked against the mod's top once, not once per file. A file it cannot
// answer so is read by ReadInside.
func (t Tree) ReadListed(folder string) func(e fs.DirEntry) ([]byte, string, error) {
	slow := func(e fs.DirEntry) ([]byte, string, error) { return t.ReadInside(folder + "/" + e.Name()) }
	if t.packed != nil {
		return slow
	}
	rel, err := modFilePath(folder)
	if err != nil {
		return slow
	}
	dir, err := t.host(rel)
	if err != nil {
		return slow
	}
	root, err := t.view.resolve(t.path)
	if err != nil {
		return slow
	}
	real, err := t.view.resolve(dir)
	if err != nil || real != root && !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return slow
	}
	return func(e fs.DirEntry) ([]byte, string, error) {
		if !hostfile.IsFileEntry(e) || strings.HasPrefix(e.Name(), ".") || Kept(path.Join(rel, e.Name()), false) {
			return slow(e)
		}
		if info, err := e.Info(); err != nil || info.Size() > MaxFileBytes {
			return slow(e)
		}
		data, err := t.view.readFile(filepath.Join(real, e.Name()))
		return data, path.Join(rel, e.Name()), err
	}
}

// packedArchive is what a packed tree reads: the RES index, from a file or
// from memory.
type packedArchive interface {
	Tree() ([]res.Node, []int)
	ReadNode(i int) ([]byte, error)
}

// packedNode is one node of a packed tree.
type packedNode struct {
	index    int
	name     string
	path     string
	Dir      bool
	Size     int64
	children []*packedNode // sorted by name
}

// packedTree is a packed mod's RES read as a tree of names. It implements
// fs.FS, fs.ReadDirFS, fs.ReadFileFS and fs.StatFS.
type packedTree struct {
	a     packedArchive
	root  *packedNode
	byKey map[string]*packedNode // path folded by namefold.ModTree
}

// newPackedTree indexes a RES. A name that is empty, "." or "..", or holds
// a slash or a backslash, and two names of one folder that differ only by
// case (namefold.ModTree) are refused: no folder can hold them.
func newPackedTree(a packedArchive) (*packedTree, error) {
	nodes, roots := a.Tree()
	table := -1
	aliases := map[string]string{}
	for _, i := range roots {
		n := nodes[i]
		if namefold.ModTree(n.Name) != packedNamesFile {
			continue
		}
		bad := func(reason error) error {
			return refuseIn("editor.mod.why.tree.table", fmt.Errorf("%s: reserved for the packed mod name table: %v", packedNamesFile, reason), reason, packedNamesFile)
		}
		if table >= 0 || n.Dir || n.Size > MaxInstallFileBytes {
			return nil, bad(Refuse("editor.mod.why.tree.tablesize", errors.New("expected one file of at most 16 MiB")))
		}
		table = i
		data, err := a.ReadNode(i)
		if err != nil {
			return nil, bad(err)
		}
		var names packedNames
		if !utf8.Valid(data) {
			return nil, bad(Refuse("editor.mod.why.value.notutf8", errors.New("the table is not UTF-8 text")))
		}
		if err := json.Unmarshal(data, &names); err != nil {
			return nil, bad(err)
		}
		if names.Version != 1 || len(names.Entries) == 0 || len(names.Entries) > len(nodes)-1 {
			return nil, bad(Refuse("editor.mod.why.tree.tableshape", errors.New("expected version 1 and one entry per renamed node")))
		}
		for _, entry := range names.Entries {
			if !fs.ValidPath(entry.Path) || entry.Path == "." || strings.Contains(entry.Path, `\`) {
				return nil, bad(Refuse("editor.mod.why.tree.tablepath", fmt.Errorf("%q is not an archive path", entry.Path), entry.Path))
			}
			if err := checkPackedComponent(entry.Name); err != nil {
				return nil, bad(err)
			}
			if _, dup := aliases[entry.Path]; dup {
				return nil, bad(Refuse("editor.mod.why.tree.tabletwice", fmt.Errorf("%s is given twice", entry.Path), entry.Path))
			}
			aliases[entry.Path] = entry.Name
		}
	}
	t := &packedTree{a: a, root: &packedNode{index: -1, name: ".", path: ".", Dir: true}, byKey: map[string]*packedNode{}}
	var add func(parent *packedNode, rawParent string, kids []int) error
	add = func(parent *packedNode, rawParent string, kids []int) error {
		for _, i := range kids {
			if i == table {
				continue
			}
			n := nodes[i]
			if !namefold.Component(n.Name) {
				return Refuse("editor.mod.why.tree.archivename", fmt.Errorf("the archive holds the name %q, which no mod folder can hold", n.Name), n.Name)
			}
			rawPath := path.Join(rawParent, n.Name)
			if name, ok := aliases[rawPath]; ok {
				n.Name = name
				delete(aliases, rawPath)
			}
			if parent == t.root && namefold.ModTree(n.Name) == packedNamesFile {
				return Refuse("editor.mod.why.tree.reservedname", fmt.Errorf("%s is reserved for the packed mod name table", n.Name), n.Name)
			}
			p := n.Name
			if parent.path != "." {
				p = parent.path + "/" + n.Name
			}
			key := namefold.ModTree(p)
			if other, dup := t.byKey[key]; dup {
				return Refuse("editor.mod.why.tree.samename", fmt.Errorf("the archive holds %s and %s, one name in a folder", other.path, p), other.path, p)
			}
			c := &packedNode{index: i, name: n.Name, path: p, Dir: n.Dir, Size: n.Size}
			t.byKey[key] = c
			parent.children = append(parent.children, c)
			if n.Dir {
				if err := add(c, rawPath, n.Children); err != nil {
					return err
				}
			}
		}
		sort.Slice(parent.children, func(i, j int) bool { return parent.children[i].name < parent.children[j].name })
		return nil
	}
	if err := add(t.root, "", roots); err != nil {
		return nil, err
	}
	if len(aliases) != 0 {
		return nil, Refuse("editor.mod.why.tree.tablenode", fmt.Errorf("%s: a name table entry names no archive node", packedNamesFile), packedNamesFile)
	}
	return t, nil
}

// dottedPath reports whether a clean relative path has a component starting
// with a dot, other than "." itself: no mod reader takes such a name.
func dottedPath(p string) bool {
	for _, c := range strings.Split(p, "/") {
		if c != "." && strings.HasPrefix(c, ".") {
			return true
		}
	}
	return false
}

func refuseDotted(p string) error {
	if dottedPath(filepath.ToSlash(p)) {
		return Refuse("editor.mod.why.tree.dotted", fmt.Errorf("%s: a name starting with a dot is not read from a mod", filepath.ToSlash(p)), filepath.ToSlash(p))
	}
	return nil
}

// lookup finds the clean relative path name.
func (t *packedTree) lookup(name string) (*packedNode, bool) {
	if name == "." {
		return t.root, true
	}
	n, ok := t.byKey[namefold.ModTree(name)]
	return n, ok && !keptPath(n.path, n.Dir)
}

func (t *packedTree) find(op, name string) (*packedNode, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	n, ok := t.lookup(name)
	if !ok {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return n, nil
}

func (t *packedTree) read(n *packedNode) ([]byte, error) {
	b, err := t.a.ReadNode(n.index)
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: n.path, Err: err}
	}
	return b, nil
}

func (t *packedTree) readFile(name string) ([]byte, error) {
	n, err := t.find("read", name)
	if err != nil {
		return nil, err
	}
	if n.Dir {
		return nil, &fs.PathError{Op: "read", Path: name, Err: errors.New("is a folder")}
	}
	return t.read(n)
}

func (t *packedTree) stat(name string) (fs.FileInfo, error) {
	n, err := t.find("stat", name)
	if err != nil {
		return nil, err
	}
	return packedInfo{n}, nil
}

func (t *packedTree) readDir(name string) ([]fs.DirEntry, error) {
	n, err := t.find("readdir", name)
	if err != nil {
		return nil, err
	}
	if !n.Dir {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a folder")}
	}
	out := make([]fs.DirEntry, len(n.children))
	for i, c := range n.children {
		out[i] = fs.FileInfoToDirEntry(packedInfo{c})
	}
	return out, nil
}

// Open, ReadDir, ReadFile and Stat make the tree an fs.FS.
func (t *packedTree) Open(name string) (fs.File, error) {
	n, err := t.find("open", name)
	if err != nil {
		return nil, err
	}
	if n.Dir {
		return &packedDir{t: t, n: n}, nil
	}
	b, err := t.read(n)
	if err != nil {
		return nil, err
	}
	return &packedFile{n: n, r: bytes.NewReader(b)}, nil
}

func (t *packedTree) ReadDir(name string) ([]fs.DirEntry, error) { return t.readDir(name) }
func (t *packedTree) ReadFile(name string) ([]byte, error)       { return t.readFile(name) }
func (t *packedTree) Stat(name string) (fs.FileInfo, error)      { return t.stat(name) }
func (t *packedTree) String() string                             { return "packed mod" }
func (f *packedFile) Stat() (fs.FileInfo, error)                 { return packedInfo{f.n}, nil }
func (f *packedFile) Read(b []byte) (int, error)                 { return f.r.Read(b) }
func (f *packedFile) Close() error                               { return nil }
func (d *packedDir) Stat() (fs.FileInfo, error)                  { return packedInfo{d.n}, nil }
func (d *packedDir) Close() error                                { return nil }
func (d *packedDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.n.path, Err: errors.New("is a folder")}
}
func (i packedInfo) Name() string       { return i.n.name }
func (i packedInfo) Size() int64        { return i.n.Size }
func (i packedInfo) ModTime() time.Time { return time.Time{} }
func (i packedInfo) IsDir() bool        { return i.n.Dir }
func (i packedInfo) Sys() any           { return nil }
func (i packedInfo) Mode() fs.FileMode {
	if i.n.Dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

type packedFile struct {
	n *packedNode
	r *bytes.Reader
}

type packedDir struct {
	t    *packedTree
	n    *packedNode
	done int
}

type packedInfo struct{ n *packedNode }

// ReadDir lists the folder's entries; n > 0 reads at most n at a time.
func (d *packedDir) ReadDir(n int) ([]fs.DirEntry, error) {
	rest := d.n.children[d.done:]
	if n > 0 && len(rest) > n {
		rest = rest[:n]
	}
	if n > 0 && len(rest) == 0 {
		return nil, io.EOF
	}
	d.done += len(rest)
	out := make([]fs.DirEntry, len(rest))
	for i, c := range rest {
		out[i] = fs.FileInfoToDirEntry(packedInfo{c})
	}
	return out, nil
}

// digest is ContentDigest of the tree, read from the files the fingerprint
// covers: the description's digest-covered files that are not carried by a
// list field or a beside rule. The manifest is read as it is given to others,
// except in a draft tree.
func (t Tree) digest() (string, error) {
	paths, err := t.fingerprinted()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, p := range paths {
		data, err := t.ReadFile(p)
		if err != nil {
			return "", err
		}
		if !t.draft && namefold.ModTree(p) == namefold.ModTree(ManifestName) {
			data = SharedManifest(data)
		}
		hashFile(h, p, data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// hashFile adds the file p to a digest, a text file with line ends read as LF.
func hashFile(h io.Writer, p string, data []byte) {
	switch namefold.Host(path.Ext(p)) {
	case ".toml", ".star", ".txt", ".md":
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	fmt.Fprintf(h, "%s\x00%d\x00", p, len(data))
	h.Write(data)
}

// Files lists the description's digest-covered regular files in path order,
// carried files included: files admitted only by a list field or a beside
// rule, which the editor copies and test-plays but the fingerprint leaves
// out.
func (t Tree) Files() ([]string, error) { return t.files(true) }

// fingerprinted lists the description's regular files the fingerprint covers:
// digest-covered files that are not carried.
func (t Tree) fingerprinted() ([]string, error) { return t.files(false) }

func (t Tree) files(includeCarried bool) ([]string, error) {
	description, err := t.Describe()
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, f := range description.Files {
		if !f.Digest || f.Carried && !includeCarried {
			continue
		}
		st, err := t.Lstat(f.Path)
		if err != nil {
			return nil, err
		}
		if hostfile.IsFile(st) {
			paths = append(paths, f.Path)
		}
	}
	sort.Strings(paths)
	return paths, nil
}
