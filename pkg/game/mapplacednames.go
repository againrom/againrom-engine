package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// placedNameKind is a kind of placed record that may carry a name of its own.
type placedNameKind int

const (
	namedUnit placedNameKind = iota
	namedStructure
	placedKinds
)

// placedNameRow is one placedNameKind: its record section, the offset of the
// 16-bit script number its page lists names by, the page and where a mission
// serves it, and the editor's words for the field and for a record numbered 0.
type placedNameRow struct {
	kind           mapedit.Kind
	number         int
	page           string
	source         *textSource
	note, unnumber string
}

var placedNameRows = [placedKinds]placedNameRow{
	namedUnit: {kind: mapedit.KindUnit, page: unitNamesPage, source: unitNamesSource,
		note: "editor.unit.name.note", unnumber: "editor.err.unitname.noid"},
	namedStructure: {kind: mapedit.KindStructure, number: alm.ObjectIdentity, page: structureNamesPage, source: structureNamesSource,
		note: "editor.structure.name.note", unnumber: "editor.err.structurename.noid"},
}

// placedNames are the authored names of a map's placed records, by kind and
// by the record's script number.
type placedNames [placedKinds]map[uint16]string

// placedNameField is the record window's field of the authored name.
const placedNameField = "name"

// maxPlacedNameRunes bounds an authored name, so it fits the card's name line.
const maxPlacedNameRunes = 32

// placedNameOf is the placed kind whose authored name field key of a record
// of kind k is.
func placedNameOf(k mapedit.Kind, key string) (placedNameKind, bool) {
	n := slices.IndexFunc(placedNameRows[:], func(r placedNameRow) bool { return r.kind == k })
	return placedNameKind(n), n >= 0 && key == placedNameField
}

// placedNamePage reports that name is a names page.
func placedNamePage(name string) bool {
	return slices.ContainsFunc(placedNameRows[:], func(r placedNameRow) bool { return r.page == name })
}

// readPlacedNames reads a names page, UTF-8 with or without a byte-order mark
// or the font's bytes: each line's number and name, both cut of ASCII blanks. A line that is not
// "<number>=<name>" with a number of 1..65535 and a name names nothing; the
// first line for a number holds. bad are the numbers, from 1, of the lines
// that name nothing or hold more than maxPlacedNameRunes characters.
func readPlacedNames(text string) (names map[uint16]string, bad []int) {
	const blanks = " \t\r\n"
	at := 0
	for line := range strings.Lines(strings.TrimPrefix(text, string(rune(0xfeff)))) {
		at++
		number, name, ok := strings.Cut(line, "=")
		n, err := strconv.ParseUint(strings.Trim(number, blanks), 10, 16)
		name = strings.Trim(name, blanks)
		_, held := names[uint16(n)]
		if !ok || err != nil || n == 0 || name == "" || held {
			if strings.Trim(line, blanks) != "" {
				bad = append(bad, at)
			}
			continue
		}
		if utf8.RuneCountInString(name) > maxPlacedNameRunes {
			bad = append(bad, at)
		}
		if names == nil {
			names = map[uint16]string{}
		}
		names[uint16(n)] = name
	}
	return names, bad
}

// placedNamesText is the page of names, one CRLF line per number in order.
func placedNamesText(names map[uint16]string) []byte {
	var b bytes.Buffer
	for _, n := range slices.Sorted(maps.Keys(names)) {
		fmt.Fprintf(&b, "%d=%s\r\n", n, names[n])
	}
	return b.Bytes()
}

// missionPlacedNames is the authored names of mission's placed records, in
// the font's bytes: the mission's names pages read as its other pages are.
func missionPlacedNames(src entrySource, code TextCode, mission int) placedNames {
	var out placedNames
	for k, row := range placedNameRows {
		out[k], _ = readPlacedNames(installText(src, row.source.at(mission), code).text())
	}
	return out
}

// authoredName is the name the map's names page gives entity e, placed as
// map unit e.MapUnitID; false for an entity the map did not place or did not
// name.
func (mw *mapWorld) authoredName(e *sim.Entity) (string, bool) {
	name, ok := mw.authoredNames[namedUnit][e.MapUnitID]
	return name, ok && e.MapUnitID != 0
}

// structureName is the name the map's names page gives structure id, "" for
// a structure the map did not place or did not name.
func (mw *mapWorld) structureName(id sim.StructureID) string {
	o, ok := mw.structurePlacement(id)
	if !ok {
		return ""
	}
	return mw.authoredNames[namedStructure][o.Field12]
}

// workspaceStage is the workspace an edit in progress writes a record's name
// or a copied trigger's page into: change adopts it with the edited model as
// one undo step. root is the edits value whose workspace
// the stage starts from.
type workspaceStage struct {
	root        *mapInspectionEdits
	next        *editorWorkspaceState
	nameHolders [placedKinds]map[uint64]bool
	// variables are the map's variables as the edit has them; nil: the
	// copy the edit writes holds cells.
	variables *variableNumbers
}

// workspace is the stage's workspace, a copy of the root's at the first
// write.
func (st *workspaceStage) workspace() (*editorWorkspaceState, error) {
	if st.next == nil {
		if err := st.root.prepareWorkspace(); err != nil {
			return nil, err
		}
		st.next = cloneWorkspace(st.root.workspace)
	}
	return st.next, nil
}

// staged reports whether the stage holds a workspace other than image.
func (st *workspaceStage) staged(image []byte) bool {
	return st != nil && st.next != nil && !bytes.Equal(workspaceBytes(st.next), image)
}

// ownNames is the names page of kind the workspace holds, UTF-8.
func (s *mapInspectionEdits) ownNames(kind placedNameKind) map[uint16]string {
	w := s.workspace
	if s.stage != nil && s.stage.next != nil {
		w = s.stage.next
	}
	if w == nil {
		if s.prepareWorkspace() != nil {
			return nil
		}
		w = s.workspace
	}
	return w.ownNames(kind)
}

func (w *editorWorkspaceState) ownNames(kind placedNameKind) map[uint16]string {
	if w == nil {
		return nil
	}
	names, _ := readPlacedNames(string(w.Pages[placedNameRows[kind].page]))
	return names
}

// holdsNames reports that the map has a names page or had one at its last
// save, or that its pages cannot be read.
func (s *mapInspectionEdits) holdsNames() bool {
	if s.prepareWorkspace() != nil {
		return true
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	return slices.ContainsFunc(placedNameRows[:], func(r placedNameRow) bool {
		_, held := s.workspace.Pages[r.page]
		_, was := saved.Pages[r.page]
		return held || was
	})
}

// namedLabel is the editor's label of a placed record whose class is class:
// its own name, when it has one, before the class in brackets.
func namedLabel(own, class string) string {
	if own == "" {
		return class
	}
	return fmt.Sprintf("%s (%s)", own, class)
}

// placedNumber is the script number of record index of kind on model m.
func placedNumber(m *mapedit.Editor, kind placedNameKind, index int) (uint16, error) {
	row := placedNameRows[kind]
	rec, err := m.Record(row.kind, index)
	if err != nil {
		return 0, err
	}
	at := row.number
	if row.kind == mapedit.KindUnit {
		at = m.UnitIDAt()
	}
	if len(rec) < at+2 {
		return 0, fmt.Errorf("record %d has no script number", index)
	}
	return binary.LittleEndian.Uint16(rec[at:]), nil
}

// placedNameAllowed refuses a name that is not 1..maxPlacedNameRunes
// characters without a control character, or holds a character the install's
// font cannot show.
func (s *mapInspectionEdits) placedNameAllowed(name string) error {
	x := s.inspector
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxPlacedNameRunes || strings.ContainsFunc(name, unicode.IsControl) {
		return fmt.Errorf(x.word("editor.unit.name.refused"), maxPlacedNameRunes)
	}
	selector := x.textSelector()
	if r, dropped := ModTextDropped([]byte(name), selector); dropped {
		return wordErr("editor.err.unitname.glyph", fmt.Sprintf("%U", r))
	}
	return nil
}

// RecordKey is lazy. Assign keys before the edit.
func (st *workspaceStage) rememberNameHolders(m *mapedit.Editor) {
	if st.root.workspace == nil {
		return
	}
	for kind, row := range placedNameRows {
		if len(st.root.workspace.Pages[row.page]) == 0 {
			continue
		}
		count := m.Count(row.kind)
		holders := make(map[uint64]bool, count)
		for i := range count {
			holders[m.RecordKey(row.kind, i)] = true
		}
		st.nameHolders[kind] = holders
	}
}

func (s *mapInspectionEdits) clearReusedNames(m *mapedit.Editor) error {
	for kind := range placedKinds {
		holders := s.stage.nameHolders[kind]
		if holders == nil {
			continue
		}
		names := s.ownNames(kind)
		row := placedNameRows[kind]
		keep := map[uint16]bool{}
		for i := range m.Count(row.kind) {
			number, err := placedNumber(m, kind, i)
			if err != nil {
				return err
			}
			if number != 0 && names[number] != "" {
				keep[number] = keep[number] || holders[m.RecordKey(row.kind, i)]
			}
		}
		for number, held := range keep {
			if held {
				continue
			}
			if err := s.stageNames(kind, s.ownNames(kind), number, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *mapInspectionEdits) setPlacedName(m *mapedit.Editor, kind placedNameKind, index int, name string) (bool, error) {
	name = strings.TrimSpace(name)
	if s.stage == nil {
		return false, errors.New("a record's name is not set here")
	}
	number, err := placedNumber(m, kind, index)
	if err != nil {
		return false, err
	}
	names := s.ownNames(kind)
	// An explicit name can match the line of a deleted record.
	if holders := s.stage.nameHolders[kind]; holders != nil {
		holders[m.RecordKey(placedNameRows[kind].kind, index)] = true
	}
	if names[number] == name {
		return false, nil
	}
	if number == 0 {
		return false, wordErr(placedNameRows[kind].unnumber, index)
	}
	if err := s.placedNameAllowed(name); err != nil {
		return false, err
	}
	return false, s.stageNames(kind, names, number, name)
}

// stageNames writes names with number's name changed to name into the staged
// names page. A page left with no line is removed, or stays empty when the
// map was opened with one or belongs to a mod's project: the file there must
// lose its lines.
func (s *mapInspectionEdits) stageNames(kind placedNameKind, names map[uint16]string, number uint16, name string) error {
	w, err := s.stage.workspace()
	if err != nil {
		return err
	}
	if names = maps.Clone(names); names == nil {
		names = map[uint16]string{}
	}
	if name == "" {
		delete(names, number)
	} else {
		names[number] = name
	}
	page := placedNameRows[kind].page
	if len(names) == 0 {
		var saved editorWorkspaceState
		decodeWorkspace(s.savedWorkspace, &saved)
		if _, held := saved.Pages[page]; !held && w.Project == nil {
			delete(w.Pages, page)
			return nil
		}
	}
	if w.Pages == nil {
		w.Pages = map[string][]byte{}
	}
	w.Pages[page] = append([]byte{}, placedNamesText(names)...)
	return nil
}

// renumberName moves the name of number old to the number record index of k
// now holds on m, as the script's references follow the record.
func (s *mapInspectionEdits) renumberName(m *mapedit.Editor, k mapedit.Kind, index int, old uint16) error {
	kind, ok := placedNameOf(k, placedNameField)
	if !ok || old == 0 || s.stage == nil {
		return nil
	}
	number, err := placedNumber(m, kind, index)
	name := s.ownNames(kind)[old]
	if err != nil || number == old || number == 0 || name == "" {
		return err
	}
	if err := s.stageNames(kind, s.ownNames(kind), old, ""); err != nil {
		return err
	}
	return s.stageNames(kind, s.ownNames(kind), number, name)
}

// nameField edits the authored name of record index of kind; an empty input
// shows inherited, the name the game gives the record without it.
func (s *mapInspectionEdits) nameField(kind placedNameKind, index int, inherited string) ui.InspectionField {
	x := s.inspector
	f := ui.InspectionField{Key: placedNameField, Label: x.word("editor.unit.field.name"), Text: true, Inherit: true,
		Inherited: inherited, Meaning: x.word(placedNameRows[kind].note)}
	if number, err := placedNumber(s.model, kind, index); err == nil {
		f.TextValue = s.ownNames(kind)[number]
	}
	return f
}

// unitKindName is the name the game shows for unit index without its
// authored one.
func (s *mapInspectionEdits) unitKindName(index int) string {
	c := s.unitViewCache()
	if c.kindNames == nil {
		if _, _, err := s.unitWorld(c); err != nil {
			c.kindNames = map[int]string{}
		}
	}
	return c.kindNames[index]
}

// structureClassName is the name the game shows for structure index without
// its authored one, UTF-8.
func (s *mapInspectionEdits) structureClassName(index int) string {
	x := s.inspector
	kind, err := s.model.FieldValue(mapedit.KindStructure, index, "kind")
	if err != nil {
		return ""
	}
	if name := ui.BuildingDisplayName(x.panelWords, int(byte(kind)), ""); name != "" {
		return x.fontUTF8(name)
	}
	return x.structureEntry(uint32(kind)).name
}

// badNameLines names each line of the names pages that names nothing or is
// too long, by its file and line number.
func (c *mapCheck) badNameLines(p *mod.MissionPages) []mapHit {
	var out []mapHit
	for _, row := range placedNameRows {
		_, bad := readPlacedNames(string(p.Pages[row.page].Bytes))
		for _, line := range bad {
			out = append(out, mapHit{Text: c.say("editor.check.mod.nameline", p.ID, pageFolder(p), row.page, line, maxPlacedNameRunes)})
		}
	}
	return out
}

// structurePlacement is the ALM type-4 placement structure id is bound to. A
// structure binds by its ID when the world holds no saved roster, and through
// HasAuthored, whose ID equals the placement index, when it does. The roster
// never changes inside a mission, so the bound set is built once.
func (mw *mapWorld) structurePlacement(id sim.StructureID) (alm.Object, bool) {
	if mw.mission == nil || mw.mission.state == nil || mw.mission.state.Map == nil {
		return alm.Object{}, false
	}
	objects := mw.mission.state.Map.Objects
	if mw.structurePlaced == nil {
		mw.structurePlaced = map[sim.StructureID]bool{}
		saved, _, present := mw.world.SavedStructures()
		for _, s := range saved {
			mw.structurePlaced[s.ID] = s.HasAuthored
		}
		if !present {
			for _, s := range mw.world.Structures() {
				mw.structurePlaced[s.ID] = true
			}
		}
	}
	if !mw.structurePlaced[id] || uint64(id) >= uint64(len(objects)) {
		return alm.Object{}, false
	}
	return objects[id], true
}

// structureShownName is the name the structure card shows for s: its own,
// else its class's building text line, else the data table's name.
func (mw *mapWorld) structureShownName(s sim.Structure, table *mapload.Table, words *ui.Words) string {
	if mw != nil {
		if own := mw.structureName(s.ID); own != "" {
			return own
		}
	}
	_, name, _ := mapload.BuildingName(table, uint32(s.Kind))
	return ui.BuildingDisplayName(words, int(uint8(s.Kind)), name)
}
