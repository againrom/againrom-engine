package game

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// otherKind is one kind of class the open mod takes from the other game:
// creatures, structures, objects, dolls and speakers. A page's import, a
// placement on the map and MCP all go through importOther. Dolls and speakers
// are placed on no map and leave key, top and id unset.
type otherKind struct {
	// key is the new-record value that names a class, and top the palette
	// value class n lies n below.
	key string
	top int64
	// file is the mod's file of the rows, and page a row's key on its page.
	file, page string
	rows       func(d mod.Data) []otherHeld
	// list are the classes the palettes offer.
	list func(s *mapInspectionEdits) []int
	// named is class n's name and what its key is made of, or why the other
	// game gives none.
	named func(s *mapInspectionEdits, n int) (name, source string, err error)
	// brings is the import of class n as the row key. With held the row
	// stands already and the import adds only what it lacks.
	brings func(s *mapInspectionEdits, d mod.Data, n int, key string, held bool) (pageImport, error)
	// id is the value a map's record takes for the row key among d's.
	id func(s *mapInspectionEdits, d mod.Data, key string) (int64, error)
	// lasting: a row stays class n's own under another name.
	lasting bool
	// free is a new row's key among d's when it is not made of the source.
	free     func(s *mapInspectionEdits, d mod.Data, n int) (string, error)
	reserved func(*mapInspectionEdits) []string
	// label is how a page's list calls class n named name, picture what the
	// list shows of it.
	label   func(name string, n int) string
	picture func(s *mapInspectionEdits, n int) *image.RGBA
}

// otherHeld is a mod row as the import reads it.
type otherHeld struct {
	key, name, origin, owner string
	off                      bool
}

// otherOriginPrefix begins the origin the editor writes in a row it makes for
// a class of the other game; the class's number follows. A row written by hand
// has none.
const otherOriginPrefix = "second-game:"

func otherOrigin(n int) string { return otherOriginPrefix + strconv.Itoa(n) }

var otherCreatureKind = &otherKind{key: "identity", top: -1 << 40, file: mod.CreaturesFile, page: "creature",
	reserved: (*mapInspectionEdits).reservedCreatureKeys,
	rows: func(d mod.Data) (out []otherHeld) {
		for _, r := range d.Creatures.Creatures {
			out = append(out, otherHeld{r.Key, r.Name, r.Origin, r.Mod, r.Off})
		}
		return out
	},
	list: func(s *mapInspectionEdits) (out []int) {
		for _, c := range s.otherCreatures() {
			out = append(out, c.row)
		}
		return out
	},
	named: func(s *mapInspectionEdits, n int) (string, string, error) {
		art, ok := s.otherGameArt()
		if !ok {
			return "", "", wordErr("editor.other.none")
		}
		c, ok := otherCreatureOf(art, n)
		if !ok {
			return "", "", wordErr("editor.other.gone", strconv.Itoa(n))
		}
		return c.name, strings.ReplaceAll(c.name, ".", "_"), nil
	},
	brings: func(s *mapInspectionEdits, _ mod.Data, n int, key string, held bool) (pageImport, error) {
		if held {
			return pageImport{}, nil
		}
		art, _ := s.otherGameArt()
		c, _ := otherCreatureOf(art, n)
		return s.otherCreatureImport(c, key)
	},
	id: func(s *mapInspectionEdits, d mod.Data, key string) (int64, error) {
		if v, ok := s.modCreatureIdentity(d.Creatures.Creatures, key); ok {
			return v, nil
		}
		return 0, wordErr("editor.other.gone", key)
	},
}

var otherStructureKind = &otherKind{key: "kind", top: -1, file: mod.StructuresFile, page: "structure",
	rows: func(d mod.Data) (out []otherHeld) {
		for _, r := range d.Structures.Structures {
			out = append(out, otherHeld{r.Key, r.Name, structureRowOrigin(r), r.Mod, r.Off})
		}
		return out
	},
	list: func(s *mapInspectionEdits) (out []int) {
		for _, c := range s.otherStructureChoices() {
			out = append(out, c.id)
		}
		return out
	},
	named: func(s *mapInspectionEdits, n int) (string, string, error) {
		set, ok := s.otherGameStructures()
		if !ok {
			return "", "", wordErr("editor.other.none")
		}
		c, ok := otherStructureClass(set, n)
		if !ok {
			return "", "", wordErr("editor.other.gone", strconv.Itoa(n))
		}
		name, source := s.inspector.otherStructureName(c)
		return name, source, nil
	},
	brings: func(s *mapInspectionEdits, d mod.Data, n int, key string, held bool) (pageImport, error) {
		row, err := s.otherStructureRow(n)
		if err != nil {
			return pageImport{}, err
		}
		return s.otherStructureImport(d.Structures.Structures, row, key, !held)
	},
	id: func(s *mapInspectionEdits, d mod.Data, key string) (int64, error) {
		base := s.inspector.contextBase()
		if base.structures == nil || base.table == nil {
			return 0, wordErr("editor.other.none")
		}
		if m := s.inspector.mod; m != nil && m.loaded != nil {
			d.Structures = m.loaded.Structures
		}
		return rowClassID(mod.StructureIDs(d.Structures), key, firstFreeStructureID(base.structures, base.table.Buildings), "structures", true)
	},
}

var otherObjectKind = &otherKind{key: "object", top: -1 << 16, file: mod.ObjectsFile, page: "object",
	rows: func(d mod.Data) (out []otherHeld) {
		for _, r := range d.Objects.Objects {
			out = append(out, otherHeld{r.Key, r.Name, r.Origin, r.Mod, r.Off})
		}
		return out
	},
	list: (*mapInspectionEdits).otherObjects,
	named: func(s *mapInspectionEdits, n int) (string, string, error) {
		set, catalog, ok := s.otherGameObjects()
		if !ok {
			return "", "", wordErr("editor.other.none")
		}
		if _, ok := otherObjectClass(set, n); !ok {
			return "", "", wordErr("editor.other.gone", strconv.Itoa(n))
		}
		name := otherObjectName(catalog, n)
		return name, name, nil
	},
	brings: func(s *mapInspectionEdits, _ mod.Data, n int, key string, held bool) (pageImport, error) {
		if held {
			return pageImport{}, nil
		}
		return s.otherObjectImport(n, key)
	},
	id: func(s *mapInspectionEdits, d mod.Data, key string) (int64, error) {
		base := s.inspector.contextBase()
		if base.statics == nil {
			return 0, wordErr("editor.other.none")
		}
		return rowClassID(mod.ObjectIDs(d.Objects), key, firstFreeObjectID(base.statics), "objects", false)
	},
}

// rowClassID is the runtime class id of the mod row key, whose kind's rows
// take the free ids from first up (modClassIDs).
func rowClassID(ordinals map[string]int, key string, first int, noun string, behaviour bool) (int64, error) {
	ord, held := ordinals[key]
	if !held {
		return 0, wordErr("editor.other.gone", key)
	}
	ids, err := modClassIDs(first, len(ordinals), noun, behaviour)
	if err != nil {
		return 0, err
	}
	return int64(ids[ord]), nil
}

// value is the palette value of the other game's class n: a negative value no
// class, identity or heading of this game takes.
func (k *otherKind) value(n int) int64 { return k.top - int64(n) }

// class is the other game's class the palette value v names; false for a value
// of this game.
func (k *otherKind) class(v int64) (int, bool) {
	if v < k.top && v >= k.top-0xffff {
		return int(k.top - v), true
	}
	return 0, false
}

// check refuses a palette value that names a class the other game's install
// does not give.
func (k *otherKind) check(s *mapInspectionEdits, v int64) error {
	n, other := k.class(v)
	if !other {
		return nil
	}
	_, _, err := k.named(s, n)
	return err
}

// row is the key class n has among d's rows, and whether the row stands: the
// first one the editor wrote for the class that keeps the class's name and is
// on. With allocate a missing row gets a free key. A row written by hand is the
// mod's own class, and a renamed one too unless the kind's rows are lasting.
func (k *otherKind) row(s *mapInspectionEdits, d mod.Data, n int, allocate bool) (key, name string, held bool, err error) {
	name, source, err := k.named(s, n)
	if err != nil {
		return "", "", false, err
	}
	var taken []string
	for _, r := range k.rows(d) {
		if r.origin == otherOrigin(n) && (k.lasting || r.name == name) && !r.off {
			return r.key, name, true, nil
		}
		if allocate {
			taken = append(taken, r.key)
		}
	}
	if !allocate {
		return "", name, false, nil
	}
	if k.free != nil {
		key, err = k.free(s, d, n)
		return key, name, false, err
	}
	if k.reserved != nil {
		taken = append(taken, k.reserved(s)...)
	}
	return classKeyOf(source, taken), name, false, nil
}

// importOther is the one way a class of the other game enters the mod: the row
// the mod holds for it, else a new row with its files. It notes for the window
// and MCP which of the two it was.
func (s *mapInspectionEdits) importOther(k *otherKind, d mod.Data, n int) (im pageImport, key string, err error) {
	key, name, held, err := k.row(s, d, n, true)
	if err != nil {
		return pageImport{}, "", err
	}
	if im, err = k.brings(s, d, n, key, held); err != nil {
		return pageImport{}, "", err
	}
	word := "editor.other.made"
	if held {
		word = "editor.other.used"
	}
	if s.importNote != "" {
		s.importNote += " "
	}
	s.importNote += fmt.Sprintf(s.inspector.word(word), name, key)
	if im.note != nil && *im.note != "" {
		s.importNote += " " + *im.note
	}
	return im, key, nil
}

// importOtherOn is a page's import of the class its field's value names.
func importOtherOn(at *pageAt, k *otherKind) (pageImport, error) {
	n, err := strconv.Atoi(at.value)
	if err != nil {
		return pageImport{}, wordErr("editor.other.gone", at.value)
	}
	at.s.importNote = ""
	im, _, err := at.s.importOther(k, *at.d, n)
	at.s.saveNote = at.s.importNote
	return im, err
}

// ImportNote is what the last edit took from the other game, said once.
func (s *mapInspectionEdits) ImportNote() string {
	note := s.importNote
	s.importNote = ""
	return note
}

// resolveOther is the value of this game that palette value v places: v itself
// unless it names a class of the other game, whose row then enters the mod in
// the edit's draft. A preview places on a trial of the mod (tryOther).
func (s *mapInspectionEdits) resolveOther(k *otherKind, v int64) (int64, error) {
	n, other := k.class(v)
	if !other {
		return v, nil
	}
	if s.inspector.mod == nil {
		return 0, wordErr("editor.other.none")
	}
	if s.stage == nil {
		return s.tryOther(k, v, n)
	}
	w, err := s.stage.workspace()
	if err != nil {
		return 0, err
	}
	return s.stageOther(k, w, n)
}

// stageOther imports class n into the draft w, builds the mod's context again
// when the draft changed, and answers the row's value there.
func (s *mapInspectionEdits) stageOther(k *otherKind, w *editorWorkspaceState, n int) (int64, error) {
	if err := w.openProject(s.inspector.mod); err != nil {
		return 0, err
	}
	d, err := s.heldRows(w.Project, nil, k.file)
	if err != nil {
		return 0, err
	}
	d, key, changed, err := s.takeOther(k, w, d, n)
	if err != nil {
		return 0, err
	}
	if changed {
		if err := s.draftModContext(w); err != nil {
			return 0, err
		}
	}
	return k.id(s, d, key)
}

// takeOther imports class n into the draft w, whose rows are d: the rows
// after it, the class's row key and whether the draft changed.
func (s *mapInspectionEdits) takeOther(k *otherKind, w *editorWorkspaceState, d mod.Data, n int) (_ mod.Data, key string, changed bool, err error) {
	im, key, err := s.importOther(k, d, n)
	if err != nil || im.edit == nil {
		return d, key, false, err
	}
	rels := make([]string, len(im.files))
	for i, f := range im.files {
		rels[i] = f.rel
	}
	putDraftFiles(w, im.files, rels)
	if err := im.edit(w, rels); err != nil {
		return d, key, false, err
	}
	d, err = s.heldRows(w.Project, nil, k.file)
	return d, key, err == nil, err
}

// otherTrial is the mod as it would stand once the class value names is
// taken, made over the mod under; previews of the class read by it.
type otherTrial struct {
	under    *editorMod
	value    int64
	mod      *editorMod
	id       int64
	err      error
	model    *mapedit.Editor
	defaults map[string]fieldDefault
}

type fieldDefault struct {
	value int64
	text  string
}

// tryOther is resolveOther for a preview: the inspector reads by the trial
// until the preview's keepMod gives the open mod back. The draft is untouched.
func (s *mapInspectionEdits) tryOther(k *otherKind, v int64, n int) (int64, error) {
	x := s.inspector
	if t := s.otherTrial; t == nil || t.under != x.mod || t.value != v {
		if err := s.prepareWorkspace(); err != nil {
			return 0, err
		}
		t = &otherTrial{under: x.mod, value: v}
		t.id, t.err = s.stageOther(k, cloneWorkspace(s.workspace), n)
		t.mod, s.otherTrial, s.importNote = x.mod, t, ""
	} else {
		x.setEditorMod(t.mod)
	}
	return s.otherTrial.id, s.otherTrial.err
}

// keepMod gives a function that puts the open mod back after a preview.
func (s *mapInspectionEdits) keepMod() func() {
	old := s.inspector.mod
	return func() {
		if s.inspector.mod != old {
			s.inspector.setEditorMod(old)
			s.speakers = nil
		}
	}
}

// otherDefault is the default read gives field key of r. For a record of a
// class of the other game it is read once for each trial and map.
func (s *mapInspectionEdits) otherDefault(r ui.InspectionNewRecord, key string, read func() (int64, string)) (int64, string) {
	kept := func() *otherTrial {
		for _, k := range []*otherKind{otherCreatureKind, otherStructureKind} {
			v := recordValue(r, k.key)
			if _, other := k.class(v); other && s.otherTrial != nil && s.otherTrial.value == v && s.otherTrial.under == s.inspector.mod {
				return s.otherTrial
			}
		}
		return nil
	}
	if t := kept(); t != nil && t.model == s.model {
		if d, ok := t.defaults[key]; ok {
			return d.value, d.text
		}
	}
	value, text := read()
	if t := kept(); t != nil {
		if t.model != s.model {
			t.model, t.defaults = s.model, map[string]fieldDefault{}
		}
		t.defaults[key] = fieldDefault{value, text}
	}
	return value, text
}

// otherKeep is the last answers of otherWritten, for the workspace and the
// table they were made of.
type otherKeep struct {
	workspace *editorWorkspaceState
	table     *mapload.Table
	written   map[*otherKind]map[int64]int64
}

// otherWritten are the values of the rows the editor wrote for the classes the
// palettes offer of kind k, each with the class's palette value: the palette
// lists such a row under its class alone.
func (s *mapInspectionEdits) otherWritten(k *otherKind) map[int64]int64 {
	keep := &s.otherKeep
	if keep.written == nil || keep.workspace != s.workspace || keep.table != s.inspector.table {
		*keep = otherKeep{s.workspace, s.inspector.table, map[*otherKind]map[int64]int64{}}
	}
	if out, ok := keep.written[k]; ok {
		return out
	}
	out := map[int64]int64{}
	keep.written[k] = out
	if s.workspace == nil || s.workspace.Project == nil {
		return out
	}
	listed := k.list(s)
	if len(listed) == 0 {
		return out
	}
	d, err := s.heldRows(s.workspace.Project, nil, k.file)
	if err != nil {
		return out
	}
	for _, r := range k.rows(d) {
		n, err := strconv.Atoi(strings.TrimPrefix(r.origin, otherOriginPrefix))
		if err != nil || !slices.Contains(listed, n) {
			continue
		}
		if key, _, held, err := k.row(s, d, n, false); err != nil || !held || key != r.key {
			continue
		}
		if v, err := k.id(s, d, r.key); err == nil {
			out[v] = k.value(n)
		}
	}
	return out
}

// otherHeld are the mod's values of the classes it took of kind k, each under
// the class's palette value.
func (s *mapInspectionEdits) otherHeld(k *otherKind) map[int64]int64 {
	held := map[int64]int64{}
	for v, other := range s.otherWritten(k) {
		held[other] = v
	}
	return held
}

// ownRows are the mod's rows of the kind, each under the value its palette cell
// has: a row taken from the other game under its class's.
func (k *otherKind) ownRows(s *mapInspectionEdits, d mod.Data, own func(v int64, key, id string)) {
	written := s.otherWritten(k)
	for i, r := range k.rows(d) {
		v, err := k.id(s, d, r.key)
		if err != nil || r.off {
			continue
		}
		if other, copied := written[v]; copied {
			v = other
		}
		own(v, fmt.Sprintf("%s.%d", k.page, i), r.key)
	}
}

// otherObjects are the other game's object classes the brush lists, by
// placement byte: the drawn ones its catalog names. A class with no name is a
// burning picture.
func (s *mapInspectionEdits) otherObjects() []int {
	if !s.modPageHolds() || s.inspector.contextBase().statics == nil {
		return nil
	}
	set, catalog, ok := s.otherGameObjects()
	if !ok || catalog == nil {
		return nil
	}
	var out []int
	for b := 1; b <= 0xff; b++ {
		if _, ok := otherObjectClass(set, b); ok && strings.TrimSpace(catalog.Name(byte(b))) != "" {
			out = append(out, b)
		}
	}
	return out
}

// withOtherObjects is the object list rows with the other game's classes after
// them, and without the rows the mod took from those classes. The one row of a
// taken class stands in the palette the mod's row has.
func (s *mapInspectionEdits) withOtherObjects(rows []ui.BrushObject) []ui.BrushObject {
	other := s.otherObjects()
	if len(other) == 0 {
		return rows
	}
	written := s.otherWritten(otherObjectKind)
	out := make([]ui.BrushObject, 0, len(rows)+len(other))
	taken := map[int64]ui.Palette{}
	for _, r := range rows {
		if other, copied := written[int64(r.Code)]; copied {
			taken[other] = r.Palette
		} else {
			out = append(out, r)
		}
	}
	_, catalog, _ := s.otherGameObjects()
	for _, b := range other {
		oc, _ := catalog.ByCode(byte(b))
		palette, _ := editorPalette(objectPaletteInput(oc))
		if p, ok := taken[otherObjectKind.value(b)]; ok {
			palette = p
		}
		out = append(out, ui.BrushObject{Code: int(otherObjectKind.value(b)), Palette: palette,
			Name: fmt.Sprintf(s.inspector.word("editor.other.object"), otherObjectName(catalog, b))})
	}
	return out
}

// placedObjects is the object stroke op with its classes of the other game
// taken into the mod. A stroke that thins takes none: of those classes it
// keeps the ones the mod holds. ok is false when it is left with no class.
func (s *mapInspectionEdits) placedObjects(op ui.BrushStroke) (_ ui.BrushStroke, ok bool, _ error) {
	v, err := s.resolveOther(otherObjectKind, int64(op.Value))
	if err != nil {
		return op, false, err
	}
	op.Value = int(v)
	if len(op.Forest.Kinds) == 0 {
		return op, true, nil
	}
	held := s.otherHeld(otherObjectKind)
	var kinds []int
	for _, code := range op.Forest.Kinds {
		v := int64(code)
		if _, other := otherObjectKind.class(v); other && op.Forest.Thin {
			if v = held[v]; v == 0 {
				continue
			}
		} else if v, err = s.resolveOther(otherObjectKind, v); err != nil {
			return op, false, err
		}
		kinds = append(kinds, int(v))
	}
	op.Forest.Kinds = kinds
	return op, len(kinds) > 0, nil
}
