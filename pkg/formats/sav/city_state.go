package sav

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/formats/reg"
)

type cityStateValue struct {
	kind  uint32
	int32 int32
	bytes []byte
}

type cityState struct {
	rootKind       uint32
	directoryKinds map[string]uint32
	values         map[string]cityStateValue
}

type stateDirectory struct {
	directory string
	children  []stateLeaf
}

type stateLeaf struct {
	name string
	kind uint32
}

var cityStateShape = []stateDirectory{
	{"Character", []stateLeaf{{"Name", 0}}},
	{"CurrentState", []stateLeaf{{"InBattle", 2}}},
	{"GameOptions", []stateLeaf{{"FlyingHP", 2}, {"Formation", 2}, {"ShowHP", 2}, {"ShowTimeFlow", 2}, {"Speed", 2}, {"Wimpy", 2}}},
	{"Inventory", []stateLeaf{{"IsOpen", 2}}},
	{"Objects", []stateLeaf{{"Selection", 6}}},
	{"SpellBook", []stateLeaf{{"IsOpen", 2}, {"Pressed", 2}, {"Shortcuts", 6}}},
	{"View", []stateLeaf{{"X", 2}, {"Y", 2}}},
}

// secondOptionOrder is the order the second game's town and mission saves hold
// their options in (R2-SESSION-900, R2-ENGINE-5930).
var secondOptionOrder = []string{"Wimpy", "ShowHP", "FlyingHP", "Formation", "Speed", "ShowTimeFlow"}

// orderOptions puts the GameOptions leaves of shape in the order p's game
// writes them. Readers find a leaf by its name.
func (p *Profile) orderOptions(shape []stateDirectory) []stateDirectory {
	at := slices.IndexFunc(shape, func(d stateDirectory) bool { return d.directory == "GameOptions" })
	if at < 0 || p.optionOrder == nil {
		return shape
	}
	out := slices.Clone(shape)
	out[at].children = slices.Clone(out[at].children)
	slices.SortStableFunc(out[at].children, func(a, b stateLeaf) int {
		return cmp.Compare(slices.Index(p.optionOrder, a.name), slices.Index(p.optionOrder, b.name))
	})
	return out
}

type cityStateRecord struct {
	value uint32
	size  uint32
	kind  uint32
	name  string
}

func parseCityState(raw []byte) (*cityState, error) { return parseCityStateFor(raw, FirstGame) }

// parseCityStateFor reads a town store with the profile's shortcut width.
func parseCityStateFor(raw []byte, p *Profile) (*cityState, error) {
	return parseStateStore(raw, p.readsMarked, len(cityStateShape), -1, func(s *cityState) error { return validateCityStateFor(s, p) })
}

// parseStateStore detaches typed values from YA1 transport. A negative expected
// count selects the bounded variable world shape; city counts remain exact. A
// record no directory reaches is passed over, and deleted records follow the
// game's rule, both as reg.ParseStore does, so a store the saves list opens
// also loads.
func parseStateStore(raw []byte, readsMarked bool, expectedRoots, expectedRecords int, validate func(*cityState) error) (*cityState, error) {
	if readsMarked {
		if s, err := parseStateRecords(raw, true, expectedRoots, expectedRecords, validate); err == nil {
			return s, nil
		}
	}
	return parseStateRecords(raw, false, expectedRoots, expectedRecords, validate)
}

func parseStateRecords(raw []byte, readsMarked bool, expectedRoots, expectedRecords int, validate func(*cityState) error) (*cityState, error) {
	if len(raw) < 28 || string(raw[:4]) != "&YA1" {
		return nil, fmt.Errorf("sav: state store has no &YA1 header")
	}
	rootStart := binary.LittleEndian.Uint32(raw[4:8])
	rootCount := binary.LittleEndian.Uint32(raw[8:12])
	rootKind := binary.LittleEndian.Uint32(raw[12:16])
	n := binary.LittleEndian.Uint32(raw[16:20])
	if rootKind != 17 || rootStart != 0 || rootCount > n {
		return nil, fmt.Errorf("sav: state store root is start=%d count=%d kind=%d", rootStart, rootCount, rootKind)
	}
	if (expectedRecords >= 0 && n != uint32(expectedRecords)) || n > maxWorldStateRecords {
		return nil, fmt.Errorf("sav: state store has unsupported record count %d", n)
	}
	recordEnd64 := uint64(24) + uint64(n)*32
	if recordEnd64+4 > uint64(len(raw)) {
		return nil, fmt.Errorf("sav: city state record table overruns %d bytes", len(raw))
	}
	if recordEnd64+4 > MaxSaveData {
		return nil, fmt.Errorf("sav: state store record table exceeds %d detached bytes", MaxSaveData)
	}
	recordEnd := int(recordEnd64)
	// Pool spans may alias. Bound the sum of every declared leaf copy, not
	// just the input pool, before allocating records, maps or detached values.
	// Ill-typed records are still rejected by the ordinary walk; none may
	// cause an earlier allocation amplification.
	declaredBytes := recordEnd64 + 4
	for i := uint32(0); i < n; i++ {
		off := 24 + 32*int(i)
		kind := reg.ReadKind(binary.LittleEndian.Uint32(raw[off+12:off+16]), readsMarked)
		if kind != 0 && kind != 6 {
			continue
		}
		size := uint64(binary.LittleEndian.Uint32(raw[off+8 : off+12]))
		if size > MaxSaveData-declaredBytes {
			return nil, fmt.Errorf("sav: state store declared detached state bytes exceed %d at record %d", MaxSaveData, i)
		}
		declaredBytes += size
	}
	records := make([]cityStateRecord, int(n))
	for i := range records {
		off := 24 + 32*i
		name := string(raw[off+16 : off+32])
		if at := strings.IndexByte(name, 0); at >= 0 {
			name = name[:at]
		}
		records[i] = cityStateRecord{
			value: binary.LittleEndian.Uint32(raw[off+4 : off+8]),
			size:  binary.LittleEndian.Uint32(raw[off+8 : off+12]),
			kind:  reg.ReadKind(binary.LittleEndian.Uint32(raw[off+12:off+16]), readsMarked),
			name:  name,
		}
	}
	poolLen := binary.LittleEndian.Uint32(raw[recordEnd : recordEnd+4])
	end := uint64(recordEnd) + 4 + uint64(poolLen)
	if end != uint64(len(raw)) {
		return nil, fmt.Errorf("sav: city state extent is %d bytes, Store has %d", end, len(raw))
	}
	pool := raw[recordEnd+4:]
	state := &cityState{rootKind: rootKind, directoryKinds: make(map[string]uint32, int(rootCount)), values: make(map[string]cityStateValue)}
	used := make([]bool, len(records))
	detachedBytes := recordEnd64 + 4
	var walk func(uint32, uint32, string) error
	walk = func(start, count uint32, prefix string) error {
		if uint64(start)+uint64(count) > uint64(len(records)) {
			return fmt.Errorf("sav: city state child block %s [%d,%d) exceeds %d", prefix, start, start+count, len(records))
		}
		for i := start; i < start+count; i++ {
			if used[i] {
				return fmt.Errorf("sav: city state record %d (%s) is reached twice", i, records[i].name)
			}
			used[i] = true
			r := records[i]
			if reg.Deleted(r.kind) {
				continue
			}
			path := prefix + "/" + r.name
			if _, exists := state.directoryKinds[path]; exists {
				return fmt.Errorf("sav: state store repeats path %s", path)
			}
			if _, exists := state.values[path]; exists {
				return fmt.Errorf("sav: state store repeats path %s", path)
			}
			if r.kind&1 != 0 {
				if prefix != "" {
					return fmt.Errorf("sav: state store has nested directory %s", path)
				}
				if r.kind&0x0e != 0 {
					return fmt.Errorf("sav: city state directory %s kind %#x claims a value type", path, r.kind)
				}
				state.directoryKinds[path] = r.kind
				if err := walk(r.value, r.size, path); err != nil {
					return err
				}
				continue
			}
			v := cityStateValue{kind: r.kind, int32: int32(r.value)}
			switch r.kind {
			case 0, 6:
				if uint64(r.value)+uint64(r.size) > uint64(len(pool)) {
					return fmt.Errorf("sav: city state value %s [%d,%d) exceeds pool %d", path, r.value, r.value+r.size, len(pool))
				}
				if r.kind == 6 && r.size%4 != 0 {
					return fmt.Errorf("sav: city state int array %s has %d bytes", path, r.size)
				}
				if uint64(r.size) > MaxSaveData-detachedBytes {
					return fmt.Errorf("sav: state store detached state bytes exceed %d before copying %s", MaxSaveData, path)
				}
				detachedBytes += uint64(r.size)
				v.bytes = append([]byte(nil), pool[r.value:r.value+r.size]...)
			case 2:
			default:
				return fmt.Errorf("sav: city state value %s has unsupported kind %d", path, r.kind)
			}
			state.values[path] = v
		}
		return nil
	}
	if err := walk(rootStart, rootCount, ""); err != nil {
		return nil, err
	}
	roots := 0
	for _, r := range records[:rootCount] {
		if !reg.Deleted(r.kind) {
			roots++
		}
	}
	if roots != len(state.directoryKinds) {
		return nil, fmt.Errorf("sav: state store has nested or non-directory roots")
	}
	if expectedRoots >= 0 && roots != expectedRoots {
		return nil, fmt.Errorf("sav: state store has %d roots, want %d", roots, expectedRoots)
	}
	if err := validate(state); err != nil {
		return nil, err
	}
	return state, nil
}

func validateCityState(state *cityState) error { return validateCityStateFor(state, FirstGame) }

func validateCityStateFor(state *cityState, p *Profile) error {
	shape, err := currentCityStateShape(state)
	if err != nil {
		return err
	}
	return validateStateShape(state, shape, p)
}

func currentCityStateShape(state *cityState) ([]stateDirectory, error) {
	shape, err := commonStateShape(state)
	if err != nil {
		return nil, err
	}
	return placeSupplementLeaves(state, shape, cityForm)
}

func validateStateShape(state *cityState, shape []stateDirectory, p *Profile) error {
	if state == nil {
		return fmt.Errorf("sav: city state is nil")
	}
	if state.rootKind != 17 {
		return fmt.Errorf("sav: city state root kind is %d, want measured value 17", state.rootKind)
	}
	if len(state.directoryKinds) != len(shape) {
		return fmt.Errorf("sav: state store has %d directories, want %d", len(state.directoryKinds), len(shape))
	}
	leaves := 0
	lookup := state.leafIndex()
	for _, directory := range shape {
		leaves += len(directory.children)
	}
	if len(state.values) != leaves {
		return fmt.Errorf("sav: state store has %d leaves, want %d", len(state.values), leaves)
	}
	for _, directory := range shape {
		directoryPath := "/" + directory.directory
		kind, ok := state.directoryKinds[directoryPath]
		if !ok {
			return fmt.Errorf("sav: city state lacks directory %s", directoryPath)
		}
		if kind&1 == 0 || kind&0x0e != 0 {
			return fmt.Errorf("sav: city state directory %s has non-directory kind %#x", directoryPath, kind)
		}
		for _, child := range directory.children {
			path := "/" + directory.directory + "/" + child.name
			record, ok, err := lookup.read(path)
			if err != nil {
				return err
			}
			value := record.Value
			if !ok {
				return fmt.Errorf("sav: city state lacks %s", path)
			}
			if value.Kind != child.kind {
				// The second game's word-array reader admits a scalar int
				// Selection or Group as one word (R2-ENGINE-4202).
				scalarWord := p.wordSelection && value.Kind == 2 && directory.directory == objectsDirectory
				if !scalarWord {
					return fmt.Errorf("sav: city state %s kind is %d, want %d", path, value.Kind, child.kind)
				}
			}
		}
	}
	nameRecord, _, _ := lookup.read("/Character/Name")
	name := nameRecord.Value.Bytes
	if len(name) == 0 || name[len(name)-1] != 0 || strings.IndexByte(string(name[:len(name)-1]), 0) >= 0 {
		return fmt.Errorf("sav: city state Character/Name is not one NUL-terminated string")
	}
	shortcutsRecord, _, _ := lookup.read("/SpellBook/Shortcuts")
	if shortcuts := shortcutsRecord.Value.Bytes; p.shortcutBytes >= 0 && len(shortcuts) != p.shortcutBytes {
		return fmt.Errorf("sav: city state SpellBook/Shortcuts has %d bytes, want %d", len(shortcuts), p.shortcutBytes)
	}
	return nil
}

func cloneCityState(source *cityState) *cityState {
	out := &cityState{rootKind: source.rootKind, directoryKinds: make(map[string]uint32, len(source.directoryKinds)), values: make(map[string]cityStateValue, len(source.values))}
	for path, kind := range source.directoryKinds {
		out.directoryKinds[path] = kind
	}
	for path, value := range source.values {
		value.bytes = append([]byte(nil), value.bytes...)
		out.values[path] = value
	}
	return out
}

func serializeCityState(state *cityState) ([]byte, error) {
	return serializeCityStateFor(state, FirstGame)
}

func serializeCityStateFor(state *cityState, p *Profile) ([]byte, error) {
	if err := validateCityStateFor(state, p); err != nil {
		return nil, err
	}
	shape, err := currentCityStateShape(state)
	if err != nil {
		return nil, err
	}
	return serializeStateStore(state, p.orderOptions(shape))
}

// serializeStateStore writes names, indices, record tables and the pool anew.
// The caller validates its city or world shape before entering this helper.
func serializeStateStore(state *cityState, shape []stateDirectory) ([]byte, error) {
	type record struct {
		name        string
		value, size uint32
		kind        uint32
	}
	records := make([]record, 0, len(shape)+len(state.values))
	childAt := len(shape)
	for _, directory := range shape {
		records = append(records, record{name: directory.directory, value: uint32(childAt), size: uint32(len(directory.children)), kind: state.directoryKinds["/"+directory.directory]})
		childAt += len(directory.children)
	}
	lookup := state.leafIndex()
	var pool []byte
	for _, directory := range shape {
		for _, child := range directory.children {
			path := "/" + directory.directory + "/" + child.name
			leaf, present, err := lookup.read(path)
			if err != nil {
				return nil, err
			}
			if !present {
				return nil, fmt.Errorf("sav: state store lacks %s", path)
			}
			value := leaf.Value
			_, name := splitStatePath(leaf.Path)
			r := record{name: name, kind: value.Kind, value: uint32(value.Int32)}
			if value.Kind == 0 || value.Kind == 6 {
				r.value = uint32(len(pool))
				r.size = uint32(len(value.Bytes))
				pool = append(pool, value.Bytes...)
			}
			records = append(records, r)
		}
	}
	if len(records) != len(shape)+len(state.values) {
		return nil, fmt.Errorf("sav: state store writer built an inconsistent record count")
	}
	var out []byte
	out = append(out, "&YA1"...)
	out = cityAppendU32(out, 0)
	out = cityAppendU32(out, uint32(len(shape)))
	out = cityAppendU32(out, state.rootKind)
	out = cityAppendU32(out, uint32(len(records)))
	out = cityAppendU32(out, 0)
	for _, r := range records {
		if r.name == "" || len(r.name) > 15 || strings.IndexByte(r.name, 0) >= 0 {
			return nil, fmt.Errorf("sav: city state node name %q does not fit its field", r.name)
		}
		out = cityAppendU32(out, 0)
		out = cityAppendU32(out, r.value)
		out = cityAppendU32(out, r.size)
		out = cityAppendU32(out, r.kind)
		name := make([]byte, 16)
		copy(name, r.name)
		out = append(out, name...)
	}
	out = cityAppendU32(out, uint32(len(pool)))
	out = append(out, pool...)
	return out, nil
}
