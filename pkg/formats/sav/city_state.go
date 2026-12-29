package sav

import (
	"cmp"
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

func parseCityState(raw []byte) (*cityState, error) { return parseCityStateFor(raw, FirstGame) }

// parseCityStateFor reads a town store with the profile's shortcut width.
func parseCityStateFor(raw []byte, p *Profile) (*cityState, error) {
	return parseStateStore(raw, p.readsMarked, len(cityStateShape), -1, func(s *cityState) error {
		if p.form != nil {
			settleTownLeaves(s)
		}
		return validateCityStateFor(s, p)
	})
}

// The shape check participates in the retry without marked records.
func parseStateStore(raw []byte, readsMarked bool, expectedRoots, expectedRecords int, validate func(*cityState) error) (*cityState, error) {
	const rootKind = 17
	var state *cityState
	store := reg.StateStore{
		RootKind: rootKind, ExpectedRecords: expectedRecords, MaxRecords: maxWorldStateRecords, MaxBytes: MaxSaveData,
		Accept: func(records []reg.StateRecord) error {
			s := &cityState{rootKind: rootKind, directoryKinds: make(map[string]uint32), values: make(map[string]cityStateValue)}
			for _, r := range records {
				_, dir := s.directoryKinds[r.Path]
				_, value := s.values[r.Path]
				if dir || value {
					return fmt.Errorf("sav: state store repeats path %s", r.Path)
				}
				if r.Dir() {
					s.directoryKinds[r.Path] = r.Kind
				} else {
					s.values[r.Path] = cityStateValue{kind: r.Kind, int32: int32(r.Value), bytes: append([]byte(nil), r.Bytes...)}
				}
			}
			if roots := len(s.directoryKinds); expectedRoots >= 0 && roots != expectedRoots {
				return fmt.Errorf("sav: state store has %d roots, want %d", roots, expectedRoots)
			}
			if err := validate(s); err != nil {
				return err
			}
			state = s
			return nil
		},
	}
	if err := store.Read(raw, readsMarked); err != nil {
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
