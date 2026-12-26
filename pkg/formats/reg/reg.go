package reg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// Layout constants for the ROM1 .reg registry (little-endian throughout). See
// the package doc and docs/story/1_100/0011-reg-registry/spec.md for the byte-level format:
//
//	header (0x18) | node table (nodeCount x 0x20) | heapSize (u32) | heap
const (
	signature  = 0x31415926 // header[0x00], shared with the .res container
	headerSize = 0x18       // the header is also the root directory's record
	nodeSize   = 0x20       // one node record, its 16-byte name field included
	nameLen    = 16         // node[0x10:0x20]

	// maxDepth is the stack backstop, not the cycle guard: the single-parent
	// set below is what makes a cyclic or self-referencing range terminate.
	// The root is depth 0 and a child of the root is depth 1, so 32 levels of
	// on-disk nodes below the root parse and a node that would sit at depth 33
	// is rejected.
	maxDepth = 32
)

// Bits of a node's kind word. The word is a bitfield, not an enumeration: the
// value type is kind&typeMask and every other bit is a flag that is never on its
// own grounds for rejection.
const (
	flagDir       = 0x01       // the node is a directory; its type bits are 0
	flagSorted    = 0x10       // this node's child list is name-sorted
	flagDeleted   = 0x40000000 // the node is deleted: lookup passes it over
	flagTruncated = 0x10000000 // the name was longer than 15 chars and was cut
	typeMask      = 0x0e       // the value type
)

// ValueType is a node's value type, the kind word masked with 0x0E. It is
// meaningless for a directory, whose type bits are zero.
type ValueType uint32

// The value types this parser recognises. Every other value is undecoded and
// rejected rather than guessed at.
const (
	TypeString   ValueType = 0 // heap offset in data, byte length in size
	TypeInt      ValueType = 2 // the signed value itself in data
	TypeFloat    ValueType = 4 // binary64: data is the low word, size the high
	TypeIntArray ValueType = 6 // heap offset in data, byte length in size
	// TypeStringArray is a dword count and that many NUL-terminated strings in
	// the heap span; TypeFloatArray is size/8 doubles there.
	TypeStringArray ValueType = 8
	TypeFloatArray  ValueType = 10
)

// Node is one decoded registry node. Exactly one of the value fields carries
// meaning, selected by Type, and only when Dir is false.
//
// Name and Str hold the stream's bytes verbatim. The format defines no character
// encoding and this package applies none, so neither is guaranteed to be valid
// UTF-8; whatever displays one chooses and states its own convention.
type Node struct {
	Name string // raw bytes, cut at the first NUL of the 16-byte name field
	Kind uint32 // the kind word with its flag bits; verbatim but for ParseStore's mark
	Dir  bool   // Kind&0x01: this node is a directory
	Type ValueType

	// Children is non-nil for every directory, including one with no children,
	// and nil for every value node, so Dir and Children != nil always agree.
	// Children are in node-table order.
	Children []*Node

	Str   string  // TypeString
	Int   int32   // TypeInt
	Float float64 // TypeFloat

	// Ints is the parser's own slice, not a copy: a caller reading the tree
	// directly must not mutate it. It is empty-but-non-nil for a zero-length
	// array.
	Ints []int32 // TypeIntArray

	Strs   []string  // TypeStringArray
	Floats []float64 // TypeFloatArray

	// index is this node's position in the on-disk node table: its record's
	// first byte is at headerSize+nodeSize*index. It is meaningless for Root,
	// which has no on-disk record of its own. SetInt and SetIntArray are the
	// only readers; nothing here exposes it, so a caller cannot mistake it
	// for a stable cross-file identity.
	index int

	// rawD, rawSz are the node record's own two words verbatim: the value
	// itself for TypeInt, the two halves of a TypeFloat, or a heap [rawD,
	// rawD+rawSz) span for TypeString/TypeIntArray. SetIntArray uses them to
	// find and resize a value's own heap bytes without re-deriving them from
	// the decoded fields above.
	rawD, rawSz uint32
}

// Deleted reports the bit of a kind word that marks a deleted record, which a
// reader passes over with what lies under it.
func Deleted(kind uint32) bool { return kind&flagDeleted != 0 }

// ReadKind is a kind word as a game's lookup takes it, the one rule of the
// deleted mark for every reader of a save's store: a game that reads marked
// records does not see the mark.
func ReadKind(kind uint32, readsMarked bool) uint32 {
	if readsMarked {
		return kind &^ flagDeleted
	}
	return kind
}

// Sorted reports the kind word's bit 4: this node's child list is name-sorted.
func (n *Node) Sorted() bool { return n.Kind&flagSorted != 0 }

// NameTruncated reports the kind word's bit 28: the name was longer than 15
// characters and the writer cut it.
func (n *Node) NameTruncated() bool { return n.Kind&flagTruncated != 0 }

// Reg is a parsed registry: one synthetic root directory over the node table.
type Reg struct {
	// Root is the root directory, and is never nil. It has no on-disk node and
	// no name — the header is its record — so Root.Name is "" and Root.Dir is
	// true by construction rather than derived from a kind word.
	//
	// Root.Kind carries the header's rootFlags verbatim and unvalidated: the
	// format exempts that word from every rejection ground, so nothing here has
	// checked it. Root.Type is always 0 and is never derived from it.
	Root *Node

	// NodeCount is the header's node count, i.e. the length of the node table.
	// It counts every on-disk node at every depth, orphans included, and so may
	// exceed the number of nodes reachable from Root.
	NodeCount int
}

// Parse decodes a .reg registry from data and returns its tree.
//
// Parse retains no reference to data: names, string values and array elements
// are copied out during the parse, so a caller may reuse or modify the slice
// afterwards. A malformed stream yields a nil *Reg and a non-nil error — never a
// partial tree and never a panic.
//
// Parse does not know the game, so it passes deleted records over; ParseStore
// takes that from the game.
func Parse(data []byte) (*Reg, error) { return parse(data, false, nil) }

// ParseStore is Parse of a save's store under its game's rule for deleted
// records. The original checks no record it does not look up, so a store that
// its marked records make malformed is read without them.
func ParseStore(data []byte, readsMarked bool) (*Reg, error) {
	return parseStore(data, readsMarked, nil)
}

// StateStore reads a flat store of directories and their raw leaves. Accept
// checks the complete shape on each attempt, including the marked one.
type StateStore struct {
	RootKind        uint32
	ExpectedRecords int // Negative accepts any count within MaxRecords.
	MaxRecords      uint32
	MaxBytes        uint64
	Accept          func([]StateRecord) error
}

// StateRecord.Bytes borrows the entire heap span, including any NULs.
type StateRecord struct {
	Path        string
	Kind, Value uint32
	Bytes       []byte
}

func (r StateRecord) Dir() bool { return directory(r.Kind) }

func (s StateStore) Read(data []byte, readsMarked bool) error {
	if s.Accept == nil {
		return errors.New("reg: state store needs a shape check")
	}
	_, err := parseStore(data, readsMarked, &s)
	return err
}

func parseStore(data []byte, readsMarked bool, state *StateStore) (*Reg, error) {
	if readsMarked {
		if r, err := parse(data, true, state); err == nil {
			return r, nil
		}
	}
	return parse(data, false, state)
}

func parse(data []byte, readsMarked bool, state *StateStore) (*Reg, error) {
	// --- Framing -----------------------------------------------------------
	if len(data) < headerSize {
		return nil, fmt.Errorf("reg: stream too small: %d bytes", len(data))
	}
	if sig := binary.LittleEndian.Uint32(data[0x00:0x04]); sig != signature {
		return nil, fmt.Errorf("reg: bad signature %#08x", sig)
	}
	rootFirst := binary.LittleEndian.Uint32(data[0x04:0x08])
	rootCount := binary.LittleEndian.Uint32(data[0x08:0x0c])
	rootFlags := binary.LittleEndian.Uint32(data[0x0c:0x10])
	nodeCount := binary.LittleEndian.Uint32(data[0x10:0x14])
	if state != nil {
		if rootFlags != state.RootKind || rootFirst != 0 {
			return nil, fmt.Errorf("reg: state store root is start=%d count=%d kind=%d", rootFirst, rootCount, rootFlags)
		}
		if (state.ExpectedRecords >= 0 && uint64(nodeCount) != uint64(state.ExpectedRecords)) || nodeCount > state.MaxRecords {
			return nil, fmt.Errorf("reg: state store has unsupported record count %d", nodeCount)
		}
	}

	// Every length here is uint64: nodeCount and heapSize are u32 read from the
	// stream, and int is 32 bits on a 32-bit build, so int arithmetic could wrap
	// where these cannot.
	total := uint64(len(data))
	heapOrigin := uint64(headerSize) + uint64(nodeSize)*uint64(nodeCount)
	if heapOrigin > total {
		return nil, fmt.Errorf("reg: node table of %d nodes needs %d bytes, stream has %d",
			nodeCount, heapOrigin, total)
	}
	if heapOrigin+4 > total {
		return nil, fmt.Errorf("reg: heapSize word at %d past the end of a %d-byte stream", heapOrigin, total)
	}
	heapSize := uint64(binary.LittleEndian.Uint32(data[int(heapOrigin) : int(heapOrigin)+4]))
	heapStart := heapOrigin + 4
	heapEnd := heapStart + heapSize
	if heapEnd > total {
		return nil, fmt.Errorf("reg: heap [%d, %d) past the end of a %d-byte stream", heapStart, heapEnd, total)
	}
	if state != nil && heapEnd != total {
		return nil, fmt.Errorf("reg: state extent is %d bytes, store has %d", heapEnd, total)
	}
	heap := data[int(heapStart):int(heapEnd)]

	// The root's own child range is a directory range and is checked by the
	// same rule as every other one. It is easy to miss because the root has no
	// node record, and missing it is a panic rather than an error: the walk
	// below would slice the node table out of range.
	if uint64(rootFirst)+uint64(rootCount) > uint64(nodeCount) {
		return nil, fmt.Errorf("reg: root child range [%d, %d) exceeds node count %d",
			rootFirst, uint64(rootFirst)+uint64(rootCount), nodeCount)
	}

	// The table fits in the stream, so nodeCount <= len(data)/nodeSize and the
	// conversion to int cannot overflow even on a 32-bit build.
	count := int(nodeCount)

	table := nodeTable{data: data, heap: heap, count: nodeCount, readsMarked: readsMarked}
	if state != nil {
		if err := table.checkCopies(state, heapStart); err != nil {
			return nil, err
		}
	}
	// Registry lookup validates even orphans. State reads decode only
	// reachable records and keep the original bytes instead of typed arrays.
	var nodes []Node
	var records []StateRecord
	root := &Node{Kind: rootFlags, Dir: true}
	if state == nil {
		nodes = make([]Node, count)
		for i := range nodes {
			if err := table.decode(i, &nodes[i], false); err != nil {
				return nil, err
			}
		}
		root.Children = make([]*Node, 0, rootCount)
	} else {
		records = make([]StateRecord, 0, count)
	}

	seen := make([]bool, count)
	var visit func(i, depth int, parent *Node, prefix string) error
	visit = func(i, depth int, parent *Node, prefix string) error {
		if depth > maxDepth {
			return fmt.Errorf("reg: node %d nests deeper than the depth guard %d", i, maxDepth)
		}
		if seen[i] {
			return fmt.Errorf("reg: node %d referenced more than once (non-tree registry)", i)
		}
		seen[i] = true
		var first, span uint32
		var dir *Node
		if state == nil {
			n := &nodes[i]
			if !Deleted(n.Kind) {
				parent.Children = append(parent.Children, n)
			}
			// A deleted directory still owns any valid child range.
			if n.Dir && uint64(n.rawD)+uint64(n.rawSz) <= uint64(nodeCount) {
				dir, first, span = n, n.rawD, n.rawSz
			}
		} else {
			var n Node
			if err := table.decode(i, &n, true); err != nil {
				return err
			}
			if Deleted(n.Kind) {
				return nil
			}
			prefix += "/" + n.Name
			if n.Dir != (depth == 1) {
				return fmt.Errorf("reg: state store has nested or non-directory roots at %s", prefix)
			}
			r := StateRecord{Path: prefix, Kind: n.Kind, Value: n.rawD}
			if n.Dir {
				first, span = n.rawD, n.rawSz
			} else if stateSpan(n.Kind) {
				r.Bytes = heap[n.rawD : n.rawD+n.rawSz]
			}
			records = append(records, r)
		}
		for c := int(first); c < int(first)+int(span); c++ {
			if err := visit(c, depth+1, dir, prefix); err != nil {
				return err
			}
		}
		return nil
	}

	for c := int(rootFirst); c < int(rootFirst)+int(rootCount); c++ {
		if err := visit(c, 1, root, ""); err != nil {
			return nil, err
		}
	}
	if state != nil {
		return nil, state.Accept(records)
	}
	return &Reg{Root: root, NodeCount: count}, nil
}

type nodeTable struct {
	data, heap  []byte
	count       uint32
	readsMarked bool
}

func (t nodeTable) record(i int) (rec []byte, size, kind uint32) {
	start := headerSize + nodeSize*i
	rec = t.data[start : start+nodeSize]
	return rec, binary.LittleEndian.Uint32(rec[8:12]), ReadKind(binary.LittleEndian.Uint32(rec[12:16]), t.readsMarked)
}

func directory(kind uint32) bool { return kind&flagDir != 0 }

func stateSpan(kind uint32) bool {
	return kind == uint32(TypeString) || kind == uint32(TypeIntArray)
}

func (t nodeTable) checkCopies(state *StateStore, declared uint64) error {
	// Count every declared copy before allocating, including aliases and
	// unreachable leaves. The walk can visit each index at most once.
	if declared > state.MaxBytes {
		return fmt.Errorf("reg: state store record table exceeds %d detached bytes", state.MaxBytes)
	}
	for i := range int(t.count) {
		_, size, kind := t.record(i)
		if stateSpan(kind) {
			if uint64(size) > state.MaxBytes-declared {
				return fmt.Errorf("reg: state store declared detached state bytes exceed %d at record %d", state.MaxBytes, i)
			}
			declared += uint64(size)
		}
	}
	return nil
}

func (t nodeTable) decode(i int, n *Node, raw bool) error {
	rec, sz, kind := t.record(i)
	heap, heapSize := t.heap, uint64(len(t.heap))
	d := binary.LittleEndian.Uint32(rec[4:8])
	n.Name = cutNUL(rec[0x10 : 0x10+nameLen])
	n.Kind = kind
	n.Dir = directory(kind)
	n.Type = ValueType(kind & typeMask)
	n.index, n.rawD, n.rawSz = i, d, sz

	if Deleted(kind) {
		return nil
	}

	if n.Dir {
		if kind&typeMask != 0 {
			return fmt.Errorf("reg: node %d: directory kind %#x claims value type %d",
				i, kind, kind&typeMask)
		}
		if uint64(d)+uint64(sz) > uint64(t.count) {
			return fmt.Errorf("reg: node %d child range [%d, %d) exceeds node count %d",
				i, d, uint64(d)+uint64(sz), t.count)
		}
		if !raw {
			n.Children = make([]*Node, 0, sz)
		}
		return nil
	}
	if raw && kind != uint32(TypeInt) && !stateSpan(kind) {
		return fmt.Errorf("reg: state value %s has unsupported kind %d", n.Name, kind)
	}
	switch n.Type {
	case TypeString, TypeIntArray:
		if raw && n.Type == TypeIntArray && sz%4 != 0 {
			return fmt.Errorf("reg: node %d: int32 array size %d is not a multiple of 4", i, sz)
		}
		if uint64(d)+uint64(sz) > heapSize {
			return heapErr(i, d, sz, heapSize)
		}
		if raw {
			return nil
		}
		if n.Type == TypeString {
			n.Str = cutNUL(heap[int(d) : int(d)+int(sz)])
		} else {
			n.Ints = make([]int32, sz/4)
			for k := range n.Ints {
				n.Ints[k] = int32(binary.LittleEndian.Uint32(heap[int(d)+4*k:]))
			}
		}
	case TypeInt:
		n.Int = int32(d)
	case TypeFloat:
		n.Float = math.Float64frombits(uint64(sz)<<32 | uint64(d))
	case TypeStringArray:
		if uint64(d)+uint64(sz) > heapSize {
			return heapErr(i, d, sz, heapSize)
		}
		n.Strs = stringArray(heap[int(d) : int(d)+int(sz)])
	case TypeFloatArray:
		if uint64(d)+uint64(sz) > heapSize {
			return heapErr(i, d, sz, heapSize)
		}
		// Bytes past the last whole element are ignored.
		floats := make([]float64, sz/8)
		for k := range floats {
			floats[k] = math.Float64frombits(binary.LittleEndian.Uint64(heap[int(d)+8*k:]))
		}
		n.Floats = floats
	default:
		return fmt.Errorf("reg: node %d: unrecognised value type %d", i, uint32(n.Type))
	}
	return nil
}

// stringArray reads a dword count and the NUL-terminated strings behind it.
// Strings past the count are dropped, and elements past the last string are
// empty. The span's size bounds the count.
func stringArray(b []byte) []string {
	if len(b) < 4 {
		return []string{}
	}
	rest := b[4:]
	out := make([]string, min(uint64(binary.LittleEndian.Uint32(b)), uint64(len(rest))))
	for i := range out {
		s, after, _ := bytes.Cut(rest, []byte{0})
		out[i], rest = string(s), after
	}
	return out
}

// Size returns how many bytes of data the registry's own framing claims:
// header, node table, the heap-length word and the heap.
//
// IT IS THE FRAMED EXTENT AND NOT len(data). The two differ whenever a registry
// is embedded in a larger stream — the original save's uncompressed tail is one
// such stream, and a further region follows the registry there — and a consumer
// that took the whole slice as the registry would read that region as heap.
// Parse itself tolerates the trailing bytes; this is how a caller learns where
// they begin.
//
// It validates only what it has to read to answer: the signature, and that the
// node table and the heap-length word are inside data. The extent it returns may
// exceed len(data), in which case it reports that rather than a number: a stream
// whose declared heap does not fit is not a stream a split can be taken from.
// Every other rejection ground is Parse's.
func Size(data []byte) (int, error) {
	if len(data) < headerSize {
		return 0, fmt.Errorf("reg: stream too small: %d bytes", len(data))
	}
	if sig := binary.LittleEndian.Uint32(data[0x00:0x04]); sig != signature {
		return 0, fmt.Errorf("reg: bad signature %#08x", sig)
	}
	nodeCount := uint64(binary.LittleEndian.Uint32(data[0x10:0x14]))
	total := uint64(len(data))
	heapOrigin := uint64(headerSize) + uint64(nodeSize)*nodeCount
	if heapOrigin+4 > total {
		return 0, fmt.Errorf("%w: node table of %d nodes plus the heap-length word needs %d bytes, stream has %d",
			ErrCut, nodeCount, heapOrigin+4, total)
	}
	heapSize := uint64(binary.LittleEndian.Uint32(data[int(heapOrigin) : int(heapOrigin)+4]))
	end := heapOrigin + 4 + heapSize
	if end > total {
		return 0, fmt.Errorf("%w: framing declares %d bytes, stream has %d", ErrCut, end, total)
	}
	return int(end), nil
}

// heapErr reports a type-0 or type-6 reference that leaves the heap window.
func heapErr(i int, off, size uint32, heapSize uint64) error {
	return fmt.Errorf("reg: node %d heap reference [%d, %d) outside a %d-byte heap",
		i, off, uint64(off)+uint64(size), heapSize)
}

// ErrCut is Size's refusal of a stream shorter than its own header declares.
var ErrCut = errors.New("reg: the stream is cut")

// cutNUL returns the bytes before the first NUL as a string, or all of them if
// there is none — the cutting rule both a name and a string value follow.
// Neither an unterminated name nor an unterminated string value is a rejection:
// the caller has already bounded the slice, so taking it whole cannot overrun.
// The conversion copies, which is what keeps Parse from retaining data.
func cutNUL(b []byte) string {
	if i := bytes.IndexByte(b, 0x00); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
