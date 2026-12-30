package sav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
)

// Supplement leaves: Againrom state as registry dword arrays under
// /CurrentState (REG-099..102). This file alone finds, frames, stores and
// places one.
const (
	// NativeActionsPath: original application acceptance unknown (DIV-1369).
	NativeActionsPath = "/" + supplementDirectory + "/" + nativeActionsName
	NativeModsPath    = "/" + supplementDirectory + "/" + nativeModsName
	// NativeRandomPath: SAV-914..916 do not establish original preservation.
	NativeRandomPath  = "/" + supplementDirectory + "/" + nativeRandomName
	NativeSessionPath = "/" + supplementDirectory + "/" + nativeSessionName
	// NativeFormPath: the original loads a file with the leaf and drops it.
	NativeFormPath = "/" + supplementDirectory + "/" + nativeFormName

	// NativeActionsName and NativeModsName name these leaves in LoadSource.
	NativeActionsName = nativeActionsName
	NativeModsName    = nativeModsName
)

const (
	supplementDirectory = "CurrentState"
	// supplementPrefix opens the name of every leaf of the engine, also of one
	// a later build adds.
	supplementPrefix  = "Againrom"
	nativeActionsName = "AgainromActions"
	nativeModsName    = "AgainromMods"
	nativeRandomName  = "AgainromRng"
	nativeSessionName = "AgainromSeed"
	nativeFormName    = "AgainromForm"
	nativeRowsName    = "AgainromRows"
)

type leafFraming uint8

const (
	// framedPayload: version 1, byte length, payload, zero dword padding.
	framedPayload leafFraming = iota + 1
	fixedDwords
)

type leafForms uint8

const (
	cityForm leafForms = 1 << iota
	worldForm
)

// leafRefusals keep each leaf's own error texts.
type leafRefusals struct {
	ambiguous, kind, framing, length, padding, empty string
}

type supplementLeaf struct {
	directory string
	name      string
	path      string
	kind      uint32
	framing   leafFraming
	validate  func([]byte) error // fixedDwords layout
	forms     leafForms
	refusals  leafRefusals
}

var (
	nativeActionsLeaf = &supplementLeaf{directory: supplementDirectory, name: nativeActionsName, path: NativeActionsPath,
		kind: 6, framing: framedPayload, forms: cityForm | worldForm,
		refusals: leafRefusals{
			ambiguous: "sav: ambiguous native action leaf", kind: "sav: ambiguous native action leaf",
			framing: "sav: invalid native action framing", length: "sav: invalid native action length",
			padding: "sav: nonzero native action padding", empty: "sav: native actions require a payload"}}
	nativeModsLeaf = &supplementLeaf{directory: supplementDirectory, name: nativeModsName, path: NativeModsPath,
		kind: 6, framing: framedPayload, forms: cityForm | worldForm,
		refusals: leafRefusals{
			ambiguous: "sav: ambiguous mod mark leaf", kind: "sav: invalid mod mark framing",
			framing: "sav: invalid mod mark framing", length: "sav: invalid mod mark length",
			padding: "sav: nonzero mod mark padding", empty: "sav: the mod mark requires a payload"}}
	nativeRandomLeaf = &supplementLeaf{directory: supplementDirectory, name: nativeRandomName, path: NativeRandomPath,
		kind: 6, framing: fixedDwords, validate: validateNativeRandom, forms: worldForm,
		refusals: leafRefusals{ambiguous: "sav: ambiguous or invalid AgainromRng leaf", kind: nativeRandomRefusal}}
	nativeSessionLeaf = &supplementLeaf{directory: supplementDirectory, name: nativeSessionName, path: NativeSessionPath,
		kind: 6, framing: fixedDwords, validate: validateNativeSession, forms: cityForm | worldForm,
		refusals: leafRefusals{ambiguous: "sav: ambiguous or invalid AgainromSeed leaf", kind: nativeSessionRefusal}}
	nativeFormLeaf = &supplementLeaf{directory: supplementDirectory, name: nativeFormName, path: NativeFormPath,
		kind: 6, framing: framedPayload, forms: cityForm | worldForm,
		refusals: leafRefusals{
			ambiguous: "sav: ambiguous engine document leaf", kind: "sav: invalid engine document framing",
			framing: "sav: invalid engine document framing", length: "sav: invalid engine document length",
			padding: "sav: nonzero engine document padding", empty: "sav: the engine document requires a payload"}}
	nativeRowsLeaf = &supplementLeaf{directory: supplementDirectory, name: nativeRowsName, path: "/" + supplementDirectory + "/" + nativeRowsName,
		kind: 6, framing: fixedDwords, validate: validateTokenRows, forms: cityForm | worldForm,
		refusals: leafRefusals{ambiguous: "sav: ambiguous or invalid AgainromRows leaf", kind: tokenRowsRefusal}}
)

// supplementLeaves is every leaf, in shape validation order.
var supplementLeaves = []*supplementLeaf{nativeRandomLeaf, nativeSessionLeaf, nativeModsLeaf, nativeActionsLeaf, nativeFormLeaf, nativeRowsLeaf}

func (d *supplementLeaf) check(kind uint32, b []byte) error {
	if kind != d.kind {
		return errors.New(d.refusals.kind)
	}
	if d.framing != framedPayload {
		return d.validate(b)
	}
	if len(b) < 8 || len(b)%4 != 0 || binary.LittleEndian.Uint32(b) != 1 {
		return errors.New(d.refusals.framing)
	}
	n := uint64(binary.LittleEndian.Uint32(b[4:]))
	if n == 0 || n > uint64(len(b)-8) || uint64(len(b)) != (n+11)&^3 {
		return errors.New(d.refusals.length)
	}
	for _, pad := range b[8+n:] {
		if pad != 0 {
			return errors.New(d.refusals.padding)
		}
	}
	return nil
}

func (d *supplementLeaf) lookup(state DocumentStateData) ([]byte, bool, error) {
	value, found, err := state.ReadLeaf(d.path)
	if err != nil {
		return nil, false, errors.New(d.refusals.ambiguous)
	}
	if !found {
		return nil, false, nil
	}
	if value.Int32 != 0 {
		return nil, false, errors.New(d.refusals.ambiguous)
	}
	if err := d.check(value.Kind, value.Bytes); err != nil {
		return nil, false, err
	}
	return value.Bytes, true, nil
}

func (d *supplementLeaf) payload(b []byte) []byte {
	return b[8 : 8+binary.LittleEndian.Uint32(b[4:])]
}

func (d *supplementLeaf) lookupPayload(state DocumentStateData) ([]byte, bool, error) {
	b, found, err := d.lookup(state)
	if err != nil || !found {
		return nil, false, err
	}
	return d.payload(b), true, nil
}

// store replaces or appends the framed value.
func (d *supplementLeaf) store(state *DocumentStateData, b []byte) error {
	if _, _, err := d.lookup(*state); err != nil {
		return err
	}
	storeStateRecord(state, CityStateRecordData{Path: d.path, Value: CityStateValueData{Kind: d.kind, Bytes: b}})
	return nil
}

func (d *supplementLeaf) storePayload(state *DocumentStateData, value []byte) error {
	if state == nil || len(value) == 0 {
		return errors.New(d.refusals.empty)
	}
	b := make([]byte, (len(value)+11)&^3)
	binary.LittleEndian.PutUint32(b, 1)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(value)))
	copy(b[8:], value)
	return d.store(state, b)
}

func (d *supplementLeaf) remove(state *DocumentStateData) {
	if state == nil {
		return
	}
	removeStateRecord(state, d.path)
}

// dropAgainromState removes every supplement leaf.
func (s *DocumentStateData) dropAgainromState() {
	for _, d := range supplementLeaves {
		d.remove(s)
	}
}

// unread are the leaves of s that do not read, by table order.
func (s DocumentStateData) unread() []*supplementLeaf {
	var out []*supplementLeaf
	for _, d := range supplementLeaves {
		if _, _, err := d.lookup(s); err != nil {
			out = append(out, d)
		}
	}
	return out
}

// holds reports that s has the leaf d, readable or not.
func (s DocumentStateData) holds(d *supplementLeaf) bool {
	_, present, err := s.ReadLeaf(d.path)
	return present || err != nil
}

// settleTownLeaves takes the leaves no reader has a form for out of a profile's
// town store, so that one of them refuses no file: a leaf of an unknown name,
// and a known one that does not read. LoadDocument looks at them in the whole
// store. An engine document that does not read stays and refuses, but where the
// session leaf and every other leaf read.
func settleTownLeaves(s *cityState) {
	const directory = "/" + supplementDirectory + "/"
	known := func(name string) bool {
		return slices.ContainsFunc(supplementLeaves, func(d *supplementLeaf) bool { return d.name == name })
	}
	for path := range s.values {
		if name, ok := strings.CutPrefix(path, directory); ok && strings.HasPrefix(name, supplementPrefix) && !known(name) {
			delete(s.values, path)
		}
	}
	state := parsedStateData(s)
	unread := state.unread()
	for _, d := range unread {
		if d != nativeFormLeaf || len(unread) == 1 && state.holds(nativeSessionLeaf) {
			for _, at := range StateLeafRecords(state.RootKind, state.DirectoryRecords, state.ValueRecords, d.path) {
				delete(s.values, state.ValueRecords[at].Path)
			}
		}
	}
}

// LoadSource is the document a LOAD reads.
type LoadSource struct {
	Saved []byte
	// Unread are the leaves of a town file that do not read and that no engine
	// document stands in for. Their fields come from the records.
	Unread []UnreadLeaf
}

// UnreadLeaf is one leaf by its name and why it does not read.
type UnreadLeaf struct {
	Name string
	Err  error
}

// LoadDocument is the one choice of what a LOAD reads. A town file of a profile
// with the session leaf is read by its records and leaves where every leaf
// reads; value is the game's reading of one leaf's payload. Every other file
// is read by the engine document it carries, else by its records: a town file
// then keeps the leaves that read, but a mod mark that does not read refuses.
func LoadDocument(saved []byte, value func(doc DocumentData, leaf string) error) (LoadSource, error) {
	if p, ok := ProfileOf(saved); !ok || p.form == nil {
		return LoadSource{Saved: saved}, nil
	}
	doc, err := DecodeDocumentData(saved)
	if err != nil {
		engine, _, err := engineBehind(saved, err)
		return LoadSource{Saved: engine}, err
	}
	engine := func(state DocumentStateData) (LoadSource, error) {
		engine, err := engineOf(saved, state)
		return LoadSource{Saved: engine}, err
	}
	if doc.World != nil {
		return engine(doc.State)
	}
	state, err := townFileState(saved)
	if err != nil {
		return LoadSource{}, err
	}
	copied := state.holds(nativeFormLeaf)
	if !state.holds(nativeSessionLeaf) {
		if copied || !doc.State.CarriesAgainromState() {
			return engine(state)
		}
		doc.State.dropAgainromState()
		raw, err := EncodeDocumentData(doc)
		return LoadSource{Saved: raw}, err
	}
	var out LoadSource
	for _, d := range supplementLeaves {
		if d == nativeFormLeaf {
			continue
		}
		_, present, err := d.lookup(state)
		framed := err == nil
		if framed && present {
			err = value(doc, d.name)
		}
		if err == nil {
			continue
		}
		if copied {
			return engine(state)
		}
		if d == nativeModsLeaf {
			if framed {
				// The LOAD reads the mark itself and refuses it in its words.
				continue
			}
			return LoadSource{}, err
		}
		out.Unread = append(out.Unread, UnreadLeaf{Name: d.name, Err: err})
		d.remove(&doc.State)
	}
	nativeFormLeaf.remove(&doc.State)
	out.Saved, err = EncodeDocumentData(doc)
	return out, err
}

// townFileState is the whole state store of a profile's town file.
func townFileState(saved []byte) (DocumentStateData, error) {
	f, err := Open(saved)
	if err != nil {
		return DocumentStateData{}, err
	}
	store, err := parseStateStore(f.Store, f.profile().readsMarked, -1, -1, func(*cityState) error { return nil })
	if err != nil {
		return DocumentStateData{}, err
	}
	return parsedStateData(store), nil
}

// placeSupplementLeaves inserts each present leaf the form carries where its
// name sorts: REG-100 sorted lookup compares case-sensitive bytes.
func placeSupplementLeaves(state *cityState, shape []stateDirectory, form leafForms) ([]stateDirectory, error) {
	if state == nil {
		return shape, nil
	}
	lookup := state.leafIndex()
	for _, d := range supplementLeaves {
		record, ok, err := lookup.read(d.path)
		if err != nil {
			return nil, err
		}
		value := record.Value
		if d.forms&form == 0 || !ok {
			continue
		}
		if err := d.check(value.Kind, value.Bytes); err != nil {
			return nil, err
		}
		for i := range shape {
			if shape[i].directory != d.directory {
				continue
			}
			children := slices.Clone(shape[i].children)
			at := slices.IndexFunc(children, func(l stateLeaf) bool { return l.name > d.name })
			if at < 0 {
				at = len(children)
			}
			shape[i].children = slices.Insert(children, at, stateLeaf{d.name, d.kind})
		}
	}
	return shape, nil
}

// HasNativeActionsLeaf includes collisions so a malformed authored save cannot
// fall through to the original-save route.
func (f *File) HasNativeActionsLeaf() bool { return f.carriesLeaf(nativeActionsLeaf) }

// carriesLeaf reports a value record at d's path, a colliding one included,
// without validating its value.
func (f *File) carriesLeaf(d *supplementLeaf) bool {
	_, present, err := f.StateLeaves().ReadLeaf(d.path)
	return present || err != nil
}

// CarriesAgainromState reports whether the state holds an Againrom supplement
// leaf, a colliding one included. ROM1 writes none.
func (s DocumentStateData) CarriesAgainromState() bool {
	for _, d := range supplementLeaves {
		if _, present, err := s.ReadLeaf(d.path); present || err != nil {
			return true
		}
	}
	return false
}

// MayCarryNativeMods: the mod mark's name appears in the save's bytes.
func MayCarryNativeMods(saved []byte) bool {
	return bytes.Contains(saved, []byte(nativeModsLeaf.name))
}
