package res

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/text/encoding/charmap"

	"againrom/pkg/namefold"
)

// Layout constants for the ROM1 .res container (little-endian). See the package
// doc and docs/story/1_100/0001-res-archive/spec.md for the byte-level format.
const (
	signature  = 0x31415926 // header[0x00] magic ("&YA1", little-endian)
	headerSize = 0x18       // 24-byte header; data payloads occupy [0x18, regOffset)
	nodeSize   = 0x20       // 32-byte registry node
	typeFile   = 0          // bit 0 of the kind word at node[0x0C] is clear
	typeDir    = 1          // bit 0 is set

	flagNoFile    = 0x10       // a file node with this bit is not found
	flagDeleted   = 0x40000000 // a node with this bit is passed over
	flagTableHead = 0x80000000 // header[0x0C]: the node table follows the header
	maxDepth      = 64         // fixed depth guard against a cyclic/deep registry
)

// Entry is one indexed file in an archive. Directories are structure, not
// entries, and are never returned. Path is the normalized key (see Open);
// Offset and Size delimit the payload within the archive's data region.
type Entry struct {
	Path   string
	Offset int64
	Size   int64
}

// Archive is a read-only index over an opened .res archive. It is safe for
// concurrent reads. The zero value is not usable; construct one with Open or
// OpenBytes.
type Archive struct {
	data    []byte
	entries []Entry        // file entries in registry (node) order
	index   map[string]int // normalized path -> position in entries
	nodes   []node
	roots   []int
}

// Open reads and indexes the .res archive at path. The whole file is read into
// memory; payloads are served by positioned indexing (see ReadFile).
func Open(path string) (*Archive, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return OpenBytes(b)
}

// OpenBytes indexes an in-memory .res archive. The byte slice is retained for
// payload reads; callers must not mutate it while the Archive is in use.
// A malformed archive yields a non-nil error and a nil Archive, never a panic.
func OpenBytes(b []byte) (*Archive, error) {
	// Header + registry geometry. The registry is exactly the header's
	// nodeCount records starting at regOffset: its size is that word and never
	// the archive's length, and bytes past the records are not part of the
	// archive. The one thing the length decides is whether those records are
	// present — checked here, before the count is narrowed to int, so a
	// crafted 0x14 can neither drive a read past EOF nor overflow int.
	total := int64(len(b))
	regOffset, headerNodeCount, err := checkHeader(b, total)
	if err != nil {
		return nil, err
	}
	nodeCount := int(headerNodeCount)

	nodes, err := parseNodes(b, regOffset, nodeCount)
	if err != nil {
		return nil, err
	}
	entries, index, roots, err := indexNodes(nodes)
	if err != nil {
		return nil, err
	}
	return &Archive{data: b, entries: entries, index: index, nodes: nodes, roots: roots}, nil
}

// checkHeader answers the registry geometry a header states, refusing a
// header the archive's total size cannot hold. regOffset is where the node
// table is read. header holds the archive's
// leading bytes, at least headerSize of them unless the archive is shorter.
func checkHeader(header []byte, total int64) (regOffset, nodeCount int64, err error) {
	if total < headerSize || len(header) < headerSize {
		return 0, 0, fmt.Errorf("res: archive too small: %d bytes", total)
	}
	if sig := binary.LittleEndian.Uint32(header[0x00:0x04]); sig != signature {
		return 0, 0, fmt.Errorf("res: bad signature %#08x", sig)
	}
	regOffset = int64(binary.LittleEndian.Uint32(header[0x10:0x14]))
	if binary.LittleEndian.Uint32(header[0x0C:0x10])&flagTableHead != 0 {
		regOffset = headerSize
	}
	// int64 throughout: the widest header count, 0xFFFFFFFF records of 32 bytes,
	// is under 2^37, so neither the product nor the sum below can wrap.
	nodeCount = int64(binary.LittleEndian.Uint32(header[0x14:0x18]))
	if regOffset < headerSize || regOffset > total {
		return 0, 0, fmt.Errorf("res: regOffset %d outside [%d, %d]", regOffset, headerSize, total)
	}
	nodeBytes := nodeCount * nodeSize
	if regOffset+nodeBytes > total {
		return 0, 0, fmt.Errorf("res: registry of %d nodes at %d ends at %d, past the archive's %d bytes",
			nodeCount, regOffset, regOffset+nodeBytes, total)
	}
	return regOffset, nodeCount, nil
}

// indexNodes validates the registry tree and builds its file index and the
// list of top-level nodes. Both the in-memory reader and the disk-indexed
// reader use this one walk.
func indexNodes(nodes []node) ([]Entry, map[string]int, []int, error) {
	nodeCount := len(nodes)
	// Roots are nodes never referenced as a child of any directory (the header
	// root count is a cross-check we deliberately do not consume).
	referenced := make([]bool, nodeCount)
	for i := range nodes {
		if nodes[i].typ == typeDir {
			for c := int(nodes[i].off); c < int(nodes[i].off)+int(nodes[i].size); c++ {
				referenced[c] = true // range already validated <= nodeCount
			}
		}
	}

	// Bounded, total tree walk: a visited-set rejects any node reached twice (a
	// cycle or a shared subtree, bounding total work to O(nodeCount)); the depth
	// guard bounds recursion; a final reachability check rejects unreachable
	// nodes and disjoint cycles. Whatever a deleted directory holds is deleted.
	paths := make([]string, nodeCount)
	visited := make([]bool, nodeCount)
	visitedCount := 0
	var walk func(i int, prefix string, depth int, dead bool) error
	walk = func(i int, prefix string, depth int, dead bool) error {
		if depth > maxDepth {
			return fmt.Errorf("res: registry nesting exceeds depth guard %d", maxDepth)
		}
		if visited[i] {
			return fmt.Errorf("res: node %d referenced more than once (non-tree registry)", i)
		}
		visited[i] = true
		visitedCount++
		nodes[i].dead = nodes[i].dead || dead
		full := nodes[i].name
		if prefix != "" {
			full = prefix + "/" + nodes[i].name
		}
		if nodes[i].typ == typeDir {
			for c := int(nodes[i].off); c < int(nodes[i].off)+int(nodes[i].size); c++ {
				if err := walk(c, full, depth+1, nodes[i].dead); err != nil {
					return err
				}
			}
			return nil
		}
		paths[i] = normalize(full)
		return nil
	}
	var roots []int
	for i := 0; i < nodeCount; i++ {
		if !referenced[i] {
			if err := walk(i, "", 0, false); err != nil {
				return nil, nil, nil, err
			}
			if !nodes[i].dead {
				roots = append(roots, i)
			}
		}
	}
	if visitedCount != nodeCount {
		return nil, nil, nil, fmt.Errorf("res: %d of %d nodes unreachable from any root", nodeCount-visitedCount, nodeCount)
	}

	// Build the file index in registry (node) order.
	entries := make([]Entry, 0, nodeCount)
	index := make(map[string]int)
	for i := range nodes {
		if nodes[i].typ != typeFile || nodes[i].dead {
			continue
		}
		e := Entry{Path: paths[i], Offset: int64(nodes[i].off), Size: int64(nodes[i].size)}
		if _, ok := index[e.Path]; !ok {
			index[e.Path] = len(entries)
		}
		entries = append(entries, e)
	}
	return entries, index, roots, nil
}

// node is a decoded 32-byte registry record. The opaque word at 0x00 is read and
// discarded (spec R-1). For a file, off/size are the payload byte range; for a
// directory, off is the first child's node index and size the child count.
type node struct {
	off  uint32
	size uint32
	typ  uint32
	dead bool // deleted, under a deleted directory, or a file no lookup finds
	name string
}

// parseNodes decodes and validates every registry record. File payload ranges
// of a found file must lie within the data region, which ends at the node
// table, or at the archive's end when the table follows the header; directory
// child ranges must lie within [0, nodeCount). Bit 0 of the kind word tells a
// directory from a file.
// All range arithmetic is done in 64-bit to defeat 32-bit overflow.
func parseNodes(b []byte, regOffset int64, nodeCount int) ([]node, error) {
	return parseNodeRecords(b[regOffset:regOffset+int64(nodeCount)*nodeSize], regOffset, int64(len(b)), nodeCount)
}

func parseNodeRecords(records []byte, regOffset, total int64, nodeCount int) ([]node, error) {
	nodes := make([]node, nodeCount)
	dataEnd := regOffset
	if regOffset == headerSize {
		dataEnd = total
	}
	for i := 0; i < nodeCount; i++ {
		rec := records[int64(i)*nodeSize : int64(i)*nodeSize+nodeSize]
		off := binary.LittleEndian.Uint32(rec[0x04:0x08])
		size := binary.LittleEndian.Uint32(rec[0x08:0x0C])
		kind := binary.LittleEndian.Uint32(rec[0x0C:0x10])
		typ := kind & 1
		dead := kind&flagDeleted != 0 || typ == typeFile && kind&flagNoFile != 0
		switch {
		case typ == typeFile && !dead:
			if int64(off) < headerSize || int64(off)+int64(size) > dataEnd || int64(off)+int64(size) > total {
				return nil, fmt.Errorf("res: node %d payload [%d, %d) outside data region [%d, %d)",
					i, off, int64(off)+int64(size), headerSize, dataEnd)
			}
		case typ == typeDir:
			if int64(off)+int64(size) > int64(nodeCount) {
				return nil, fmt.Errorf("res: node %d child range [%d, %d) exceeds node count %d",
					i, off, int64(off)+int64(size), nodeCount)
			}
		}
		nodes[i] = node{off: off, size: size, typ: typ, dead: dead, name: decodeName(rec[0x10:0x20])}
	}
	return nodes, nil
}

// Entries returns the archive's file entries in registry (node) order. The
// returned slice is a fresh copy the caller may retain or modify freely.
func (a *Archive) Entries() []Entry {
	out := make([]Entry, len(a.entries))
	copy(out, a.entries)
	return out
}

// ReadFile returns a copy of the bytes of the entry at name. Lookup is
// case-insensitive and accepts '/' or '\' separators. A path with no matching
// entry yields an error satisfying errors.Is(err, fs.ErrNotExist).
func (a *Archive) ReadFile(name string) ([]byte, error) {
	i, ok := a.index[normalize(name)]
	if !ok {
		return nil, &fs.PathError{Op: "readfile", Path: name, Err: fs.ErrNotExist}
	}
	e := a.entries[i]
	out := make([]byte, e.Size)
	copy(out, a.data[e.Offset:e.Offset+e.Size])
	return out, nil
}

// decodeName decodes a 16-byte node name: bytes up to the first NUL, interpreted
// as CP866 (the 0xCD padding lives past the NUL and is dropped). CP866 is a
// total single-byte map, so decoding cannot fail.
func decodeName(raw []byte) string {
	if i := bytes.IndexByte(raw, 0x00); i >= 0 {
		raw = raw[:i]
	}
	return DecodeCP866(raw)
}

// DecodeCP866 is this archive's code page turned into a Go string.
//
// IT IS EXPORTED FOR CONSUMERS THAT REPORT AN ARCHIVE'S CONTENT rather than draw
// it: a tier above this one that has to put an entry's words into JSON, or any
// other UTF-8 sink, needs the same map the names are read with, and the x/text
// grant that supplies it belongs to this tier alone.
//
// THE DRAW PATH MUST NOT USE IT. A renderer built for the game's own byte string
// receives the bytes unconverted, and converting first would corrupt every
// non-ASCII byte on the way there.
//
// CP866 is a total single-byte map, so decoding cannot fail; the error arm
// returns the bytes unchanged rather than inventing a replacement.
func DecodeCP866(raw []byte) string {
	s, err := charmap.CodePage866.NewDecoder().Bytes(raw)
	if err != nil {
		return string(raw)
	}
	return string(s)
}

// normalize maps a lookup path or an archive path to the canonical index key:
// '\' becomes '/', leading/trailing '/' are trimmed, and case is folded by the
// archive policy (namefold.Archive) — only 'A'-'Z' changes; every other byte,
// including every byte of a multi-byte UTF-8 sequence decoded from a high
// CP866 byte, compares as itself. Entry names decode as CP866 (see
// decodeName), so a Unicode fold would collapse pairs the original engine
// keeps distinct.
func normalize(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.Trim(p, "/")
	return namefold.Archive(p)
}
