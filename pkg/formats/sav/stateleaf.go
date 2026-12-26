package sav

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/formats/reg"
)

const stateNameBytes = 15

// StateNameMatches is the one name rule of the state store (REG-100). A
// parent whose kind carries bit 4 is sorted: the query is cut to fifteen
// bytes and compared byte for byte. Any other parent is scanned: fifteen bytes
// compared with ASCII case folded.
func StateNameMatches(parentKind uint32, stored, query string) bool {
	return stateRootKey(parentKind, stored, false) == stateRootKey(parentKind, query, true)
}

func splitStatePath(path string) (root, leaf string) {
	root, leaf, _ = strings.Cut(strings.TrimPrefix(path, "/"), "/")
	return root, leaf
}

func StateRootMatches(rootKind uint32, storedPath, root string) bool {
	stored, _ := splitStatePath(storedPath)
	return StateNameMatches(rootKind, stored, root)
}

// StateRecordIs: the root by the root kind, the leaf by its directory's kind.
func StateRecordIs(rootKind uint32, dirs []CityStateDirectoryData, storedPath, path string) bool {
	root, leaf := splitStatePath(path)
	storedRoot, storedLeaf := splitStatePath(storedPath)
	if !StateNameMatches(rootKind, storedRoot, root) {
		return false
	}
	dirPath := "/" + storedRoot
	if strings.HasPrefix(storedPath, "/") {
		dirPath = storedPath[:1+len(storedRoot)]
	}
	kind := uint32(0)
	for _, d := range dirs {
		if d.Path == dirPath {
			kind = d.Kind
			break
		}
	}
	return StateNameMatches(kind, storedLeaf, leaf)
}

// StateLeafRecords returns every matching record in input order.
func StateLeafRecords(rootKind uint32, dirs []CityStateDirectoryData, values []CityStateRecordData, path string) []int {
	return indexStateLeaves(rootKind, dirs, values).records(path)
}

type StateLeafIndex struct {
	rootKind uint32
	kinds    map[string]uint32
	values   []CityStateRecordData
	roots    map[string][]int
}

func stateRootKey(kind uint32, name string, query bool) string {
	if (query || kind&0x10 == 0) && len(name) > stateNameBytes {
		name = name[:stateNameBytes]
	}
	if kind&0x10 == 0 {
		b := []byte(name)
		for i, c := range b {
			if c >= 'A' && c <= 'Z' {
				b[i] = c + 'a' - 'A'
			}
		}
		name = string(b)
	}
	return name
}

func indexStateLeaves(rootKind uint32, dirs []CityStateDirectoryData, values []CityStateRecordData) *StateLeafIndex {
	out := &StateLeafIndex{rootKind: rootKind, kinds: map[string]uint32{}, values: values, roots: map[string][]int{}}
	for _, d := range dirs {
		if _, exists := out.kinds[d.Path]; !exists {
			out.kinds[d.Path] = d.Kind
		}
	}
	for i, r := range values {
		root, _ := splitStatePath(r.Path)
		key := stateRootKey(rootKind, root, false)
		out.roots[key] = append(out.roots[key], i)
	}
	return out
}

func (s *StateLeafIndex) records(path string) []int {
	root, leaf := splitStatePath(path)
	var out []int
	for _, i := range s.roots[stateRootKey(s.rootKind, root, true)] {
		storedRoot, storedLeaf := splitStatePath(s.values[i].Path)
		if StateNameMatches(s.kinds["/"+storedRoot], storedLeaf, leaf) {
			out = append(out, i)
		}
	}
	return out
}

func (s *StateLeafIndex) Single(path string) (int, bool, error) {
	at := s.records(path)
	if len(at) > 1 {
		return 0, false, fmt.Errorf("sav: ambiguous state leaf %s (%d matches)", path, len(at))
	}
	if len(at) == 0 {
		return 0, false, nil
	}
	return at[0], true, nil
}

func (s *StateLeafIndex) read(path string) (CityStateRecordData, bool, error) {
	i, present, err := s.Single(path)
	if !present || err != nil {
		return CityStateRecordData{}, present, err
	}
	return s.values[i], true, nil
}

func (s *cityState) leafIndex() *StateLeafIndex {
	dirs := make([]CityStateDirectoryData, 0, len(s.directoryKinds))
	for path, kind := range s.directoryKinds {
		dirs = append(dirs, CityStateDirectoryData{path, kind})
	}
	values := make([]CityStateRecordData, 0, len(s.values))
	for _, path := range documentSortedKeys(s.values) {
		v := s.values[path]
		values = append(values, CityStateRecordData{path, CityStateValueData{v.kind, v.int32, v.bytes}})
	}
	return indexStateLeaves(s.rootKind, dirs, values)
}

// storeStateRecord replaces or appends a record; records stay sorted by path.
func storeStateRecord(state *DocumentStateData, r CityStateRecordData) {
	records := slices.Clone(state.ValueRecords)
	if at := StateLeafRecords(state.RootKind, state.DirectoryRecords, records, r.Path); len(at) == 0 {
		records = append(records, r)
	} else {
		r.Path = records[at[0]].Path
		records[at[0]] = r
	}
	slices.SortFunc(records, func(a, b CityStateRecordData) int { return strings.Compare(a.Path, b.Path) })
	state.ValueRecords = records
}

func removeStateRecord(state *DocumentStateData, path string) {
	state.ValueRecords = slices.DeleteFunc(slices.Clone(state.ValueRecords), func(r CityStateRecordData) bool {
		return StateRecordIs(state.RootKind, state.DirectoryRecords, r.Path, path)
	})
}

// ReadStateLeaf selects at most one value. Absence is distinct from ambiguity;
// callers supply their own defaults and decode the selected value.
func ReadStateLeaf(rootKind uint32, dirs []CityStateDirectoryData, values []CityStateRecordData, path string) (CityStateValueData, bool, error) {
	return indexStateLeaves(rootKind, dirs, values).ReadLeaf(path)
}

// LeafIndex permits value changes. Rebuild it when paths, order or kinds change.
func (s DocumentStateData) LeafIndex() *StateLeafIndex {
	return indexStateLeaves(s.RootKind, s.DirectoryRecords, s.ValueRecords)
}

func (s *StateLeafIndex) ReadLeaf(path string) (CityStateValueData, bool, error) {
	r, present, err := s.read(path)
	return r.Value, present, err
}

func (s *StateLeafIndex) Patch(path string, patch func(*CityStateValueData) error) (int, error) {
	at := s.records(path)
	for _, i := range at {
		if err := patch(&s.values[i].Value); err != nil {
			return 0, err
		}
	}
	return len(at), nil
}

// StateReader selects raw registry nodes without decoding their values.
type StateReader struct {
	lookup *StateLeafIndex
	nodes  []*reg.Node
}

// StateLeaves adapts the SAV registry to the same lookup as a Document.
func (f *File) StateLeaves() *StateReader {
	out := &StateReader{}
	var dirs []CityStateDirectoryData
	var values []CityStateRecordData
	var kind uint32
	if f.store != nil {
		kind = f.store.Root.Kind
		for _, section := range f.store.Root.Children {
			if !section.Dir {
				continue
			}
			path := "/" + section.Name
			dirs = append(dirs, CityStateDirectoryData{Path: path, Kind: section.Kind})
			for _, leaf := range section.Children {
				values = append(values, CityStateRecordData{Path: path + "/" + leaf.Name})
				out.nodes = append(out.nodes, leaf)
			}
		}
	}
	out.lookup = indexStateLeaves(kind, dirs, values)
	return out
}

func (s *StateReader) ReadLeaf(path string) (*reg.Node, bool, error) {
	i, present, err := s.lookup.Single(path)
	if !present || err != nil {
		return nil, present, err
	}
	return s.nodes[i], true, nil
}

func (s DocumentStateData) ReadLeaf(path string) (CityStateValueData, bool, error) {
	return ReadStateLeaf(s.RootKind, s.DirectoryRecords, s.ValueRecords, path)
}

// StateWordWords decodes a state leaf through the second game's word-array
// reader (R2-ENGINE-4202): an int array gives each dword's low word, and a
// scalar int gives one word, the zero-extended low byte of its record value.
// Any other record kind is refused; what the second game's LOAD does with a
// Selection of another kind is Unknown.
func StateWordWords(v CityStateValueData) ([]uint16, error) {
	switch v.Kind {
	case 2:
		if len(v.Bytes) != 0 {
			return nil, fmt.Errorf("sav: word scalar has %d stored bytes", len(v.Bytes))
		}
		return []uint16{uint16(uint8(v.Int32))}, nil
	case 6:
		if v.Int32 != 0 || len(v.Bytes)%4 != 0 {
			return nil, fmt.Errorf("sav: word array has invalid storage")
		}
		out := make([]uint16, len(v.Bytes)/4)
		for i := range out {
			out[i] = uint16(binary.LittleEndian.Uint32(v.Bytes[4*i:]))
		}
		return out, nil
	}
	return nil, fmt.Errorf("sav: value kind %d is not a word array or scalar", v.Kind)
}
