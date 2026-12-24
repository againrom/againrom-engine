package game

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// otherCreatureFloor is the highest palette value of the other game's
// creatures: the value of its Units row 0, each row one below. No identity,
// heading or structure value reaches it.
const otherCreatureFloor int64 = -1 << 40

// otherCreatureValue is the identity choice value of the other game's Units
// row.
func otherCreatureValue(row int) int64 { return otherCreatureFloor - int64(row) }

// otherCreatureRowOf is the other game's Units row a choice value names;
// false for any other value.
func otherCreatureRowOf(v int64) (int, bool) {
	if v <= otherCreatureFloor && v > otherCreatureFloor-0x10000 {
		return int(otherCreatureFloor - v), true
	}
	return 0, false
}

// otherCreature is one Units row of the other game the Units palette lists:
// its row, its name, its class (registry and drawn) and its face.
type otherCreature struct {
	row        int
	name       string
	reg        *data.UnitClass
	drawn      *terrain.UnitClass
	params     []int32
	typeID     int32
	face       int
	portraitAt string
}

// otherCreatureOf is the other game's Units row row when the palette lists
// it: a named row whose type id names a class the other install draws, at a
// face of one of its colour tables or none.
func otherCreatureOf(art otherGameArt, row int) (otherCreature, bool) {
	if art.table == nil || art.table.Units == nil || art.units == nil || art.unitClasses == nil ||
		row < 1 || row >= art.table.Units.Len() {
		return otherCreature{}, false
	}
	name := strings.TrimSpace(art.table.Units.EntryName(row))
	params := art.table.Units.EntryParams(row)
	typeID, face, ok := data.UnitKeyPair(params)
	if name == "" || !ok || typeID < 0x1a || typeID > 0xff || face < 1 || face > 0xff {
		return otherCreature{}, false
	}
	reg, ok := art.unitClasses.ByID(typeID)
	drawn := art.units.Classes[typeID]
	if !ok || drawn == nil || len(drawn.Frames) == 0 || reg.SpritePath() == "" {
		return otherCreature{}, false
	}
	return otherCreature{row: row, name: name, reg: reg, drawn: drawn, params: params, typeID: typeID, face: int(face),
		portraitAt: graphicsPrefix + data.PortraitTierPath(reg.InfoPicture, face)}, true
}

// otherCreatures are the other game's Units rows the Units palette lists, in
// row order; none when the mod names no valid install of the other game, and
// none on a map whose units key a creature by its server id: a written row
// carries no server id of this game.
func (s *mapInspectionEdits) otherCreatures() []otherCreature {
	if !s.modPageHolds() || s.model == nil {
		return nil
	}
	if keys := s.model.NewUnitKeys(); keys[0] == "definition" || keys[1] == "definition" {
		return nil
	}
	if base := s.inspector.contextBase(); base.units == nil || base.table == nil || base.table.Units == nil {
		return nil
	}
	art, ok := s.otherGameArt()
	if !ok || art.table == nil || art.table.Units == nil {
		return nil
	}
	var out []otherCreature
	for row := 1; row < art.table.Units.Len(); row++ {
		if c, ok := otherCreatureOf(art, row); ok {
			out = append(out, c)
		}
	}
	return out
}

// otherCreaturePicture is the palette picture of the other game's row: the
// sprite its class draws at its face.
func (s *mapInspectionEdits) otherCreaturePicture(row int) *image.RGBA {
	art, ok := s.otherGameArt()
	if !ok {
		return nil
	}
	c, ok := otherCreatureOf(art, row)
	if !ok {
		return nil
	}
	return s.unitPreview(c.drawn, c.face)
}

// otherCreatureKey is the mod row key the other game's row takes among the
// rows held: the key of the row the editor wrote for it (the row's origin
// and name are the other row's), and whether that row exists; else a new
// key made free among them. A row written by hand is never that row.
func otherCreatureKey(origin, name string, rows []mod.Creature) (string, bool) {
	for _, r := range rows {
		if r.Origin == origin && r.Name == name {
			return r.Key, true
		}
	}
	return classKeyOf(strings.ReplaceAll(name, ".", "_"), rowKeys(rows, func(r mod.Creature) string { return r.Key })), false
}

// otherCreatureImport is the mod row and the files the other game's row
// writes as the creature key: its class's sheet and outline sheet, the
// colour table of its face as the row's one tier, its portrait at that
// face, its sounds, its class keys and its Units row cut or filled to this
// game's row width.
func (s *mapInspectionEdits) otherCreatureImport(c otherCreature, key string) (pageImport, error) {
	art, ok := s.otherGameArt()
	if !ok || art.src == nil {
		return pageImport{}, wordErr("editor.structures.import.none")
	}
	kind := mod.CreatureSheet.Kind
	var files []modDraftFile
	var names []string
	add := func(name string, b []byte) error {
		rel, err := s.modAssetBytes(kind, key+"/"+name, b)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		files, names = append(files, modDraftFile{rel, b}), append(names, name)
		return nil
	}
	read := func(at string) []byte {
		b, err := art.src.ReadFile(at)
		if err != nil {
			return nil
		}
		return b
	}
	sheet := read(graphicsPrefix + c.reg.SpritePath())
	if sheet == nil {
		return pageImport{}, wordErr("editor.structures.err.gone", c.name)
	}
	if err := add(mod.CreatureSheetName, sheet); err != nil {
		return pageImport{}, err
	}
	if b := read(graphicsPrefix + c.reg.OverlayPath()); b != nil {
		if err := add(mod.CreatureOverlay, b); err != nil {
			return pageImport{}, err
		}
	}
	tier := min(c.face, c.reg.TierCount())
	if b := read(graphicsPrefix + c.reg.PalettePath(c.face)); b != nil && c.reg.Palette > 0 {
		if err := add(mod.CreaturePaletteName(1), b); err != nil {
			return pageImport{}, err
		}
	} else if tier > 0 {
		return pageImport{}, wordErr("editor.structures.err.gone", c.name)
	}
	picture := read(c.portraitAt)
	if picture == nil && c.reg.InfoPicture != "" {
		picture = read(graphicsPrefix + data.PortraitPath(c.reg.InfoPicture))
	}
	if picture != nil {
		if err := add(mod.CreaturePortraitName, picture); err != nil {
			return pageImport{}, err
		}
	}
	sounds := make([]string, len(c.reg.Sound))
	for k, slot := range c.reg.Sound {
		if b := art.sounds.slotBytes(int(slot)); b != nil {
			name := "sound" + strconv.Itoa(k+1) + ".wav"
			if err := add(name, b); err != nil {
				return pageImport{}, err
			}
			sounds[k] = name
		}
	}
	var class []mod.CreatureClassKey
	for _, name := range data.UnitClassKeys() {
		if modCreatureClassOwn[name] || data.UnitClassKeyKind(name) == "str" {
			continue
		}
		v, _ := c.reg.KeyValue(name)
		switch v := v.(type) {
		case int32:
			class = append(class, mod.CreatureClassKey{Name: name, Int: v})
		case []int32:
			class = append(class, mod.CreatureClassKey{Name: name, Ints: v, Array: true})
		}
	}
	stats := append([]int32(nil), c.params...)
	if width := s.unitRowWidth(); width > 0 {
		for len(stats) < width {
			stats = append(stats, -1)
		}
		stats = stats[:width]
	}
	origin, name := otherStructureOrigin(c.row), c.name
	return pageImport{files: files, edit: func(w *editorWorkspaceState, rels []string) error {
		at := map[string]string{}
		for i, n := range names {
			at[n] = rels[i]
		}
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.CreaturesFile}, func(d *mod.Data) error {
			r := mod.Creature{Key: key, Name: name, Sheet: at[mod.CreatureSheetName], InfoPicture: at[mod.CreaturePortraitName], Face: 1,
				Class: class, Stats: stats, Origin: origin}
			for _, snd := range sounds {
				if snd != "" {
					snd = at[snd]
				}
				r.Sounds = append(r.Sounds, snd)
			}
			for _, f := range []string{"name", "origin", "sheet", "face", "class", "stats"} {
				r.SetField(f)
			}
			if r.InfoPicture != "" {
				r.SetField("info_picture")
			}
			if len(r.Sounds) > 0 {
				r.SetField("sounds")
			}
			d.Creatures.Creatures = append(d.Creatures.Creatures, r)
			return nil
		})
	}}, nil
}

// unitRowWidth is the column count of this game's Units rows: its first row
// that holds any; 0 for a table with none.
func (s *mapInspectionEdits) unitRowWidth() int {
	t := s.inspector.contextBase().table
	if t == nil || t.Units == nil {
		return 0
	}
	for i := 0; i < t.Units.Len(); i++ {
		if n := len(t.Units.EntryParams(i)); n > 0 {
			return n
		}
	}
	return 0
}

// otherCreatureWritten are the identity values of the mod rows the editor
// wrote for the other game's rows in other, by the value of the other row:
// of each the one otherCreatureKey names. A row written by hand, a renamed
// one and a second one are the mod's own creatures.
func (s *mapInspectionEdits) otherCreatureWritten(other []otherCreature) map[int64]int64 {
	out := map[int64]int64{}
	if len(other) == 0 || s.workspace == nil || s.workspace.Project == nil {
		return out
	}
	held, err := s.heldRows(s.workspace.Project, nil, mod.CreaturesFile)
	if err != nil {
		return out
	}
	for _, o := range other {
		key, found := otherCreatureKey(otherStructureOrigin(o.row), o.name, held.Creatures.Creatures)
		if !found {
			continue
		}
		if v, ok := s.modCreatureIdentity(held.Creatures.Creatures, key); ok {
			out[v] = otherCreatureValue(o.row)
		}
	}
	return out
}

// modCreatureIdentity is the identity value of the mod creature key among
// the rows held, in the context the editor reads now: the Units row whose
// type id is the class id the key takes.
func (s *mapInspectionEdits) modCreatureIdentity(rows []mod.Creature, key string) (int64, bool) {
	x := s.inspector
	base := x.contextBase()
	if base.units == nil || base.table == nil || base.table.Units == nil || x.table == nil || x.table.Units == nil {
		return 0, false
	}
	ordinals := mod.CreatureIDs(mod.CreatureData{Creatures: rows})
	ord, held := ordinals[key]
	if !held {
		return 0, false
	}
	ids, err := modClassIDs(firstFreeCreatureID(base.units, base.table.Units), len(ordinals), "creatures", false)
	if err != nil {
		return 0, false
	}
	for i := base.table.Units.Len(); i < x.table.Units.Len(); i++ {
		if typeID, _, ok := data.UnitKeyPair(x.table.Units.EntryParams(i)); ok && int(typeID) == ids[ord] {
			return identityChoiceValue(mapload.Identity{Kind: mapload.UnitCreature, Row: i}), true
		}
	}
	return 0, false
}

// checkOtherCreature refuses an identity value that names a row of the
// other game the install does not offer.
func (s *mapInspectionEdits) checkOtherCreature(v int64) error {
	row, ok := otherCreatureRowOf(v)
	if !ok {
		return nil
	}
	art, ok := s.otherGameArt()
	if !ok {
		return wordErr("editor.structures.import.none")
	}
	if _, ok := otherCreatureOf(art, row); !ok {
		return wordErr("editor.structures.err.gone", strconv.Itoa(row))
	}
	return nil
}

// resolveOtherCreature is the identity value a unit's identity value v
// places: an identity of the context answers v, and a row of the other game
// writes its mod row and files when the mod holds none for it and answers
// the identity of that row. In a draft step the row is staged into the
// step's workspace and the mod context is built again; a preview writes
// nothing and answers v.
func (s *mapInspectionEdits) resolveOtherCreature(v int64) (int64, error) {
	row, other := otherCreatureRowOf(v)
	if !other {
		return v, nil
	}
	if err := s.checkOtherCreature(v); err != nil {
		return 0, err
	}
	if s.stage == nil {
		return v, nil
	}
	staged, err := s.stage.workspace()
	if err != nil {
		return 0, err
	}
	if staged == nil || staged.Project == nil {
		return 0, wordErr("editor.structures.import.none")
	}
	held, err := s.heldRows(staged.Project, nil, mod.CreaturesFile)
	if err != nil {
		return 0, err
	}
	art, _ := s.otherGameArt()
	c, _ := otherCreatureOf(art, row)
	key, found := otherCreatureKey(otherStructureOrigin(row), c.name, held.Creatures.Creatures)
	if !found {
		im, err := s.otherCreatureImport(c, key)
		if err != nil {
			return 0, err
		}
		rels := make([]string, len(im.files))
		for i, f := range im.files {
			rels[i] = f.rel
		}
		putDraftFiles(staged, im.files, rels)
		if err := im.edit(staged, rels); err != nil {
			return 0, err
		}
		if err := s.draftModContext(staged); err != nil {
			return 0, err
		}
		if held, err = s.heldRows(staged.Project, nil, mod.CreaturesFile); err != nil {
			return 0, err
		}
	}
	id, ok := s.modCreatureIdentity(held.Creatures.Creatures, key)
	if !ok {
		return 0, wordErr("editor.structures.err.gone", c.name)
	}
	return id, nil
}

// otherCreatureGroup adds the other game's creatures to the identity step
// out: one group of their own under the creatures' block, each with the
// picture its class draws, and the mod rows written for them left out of
// the other groups.
func (s *mapInspectionEdits) otherCreatureGroup(out *ui.InspectionNewStep) {
	other := s.otherCreatures()
	if len(other) == 0 {
		return
	}
	x := s.inspector
	written := s.otherCreatureWritten(other)
	kept := out.Choices[:0:0]
	for _, c := range out.Choices {
		if _, w := written[c.Value]; !w {
			kept = append(kept, c)
		}
	}
	out.Choices = kept
	for i := range out.Groups {
		var values []int64
		for _, v := range out.Groups[i].Values {
			if _, w := written[v]; !w {
				values = append(values, v)
			}
		}
		out.Groups[i].Values = values
	}
	group := ui.InspectionChoiceGroup{Block: plainText(x.word("editor.unit.groups.creatures")), Head: plainText(x.word("editor.unit.groups.othergame"))}
	for _, c := range other {
		v := otherCreatureValue(c.row)
		out.Choices = append(out.Choices, x.textChoice(v, c.name))
		group.Values = append(group.Values, v)
	}
	out.Groups = append(out.Groups, group)
}

// otherCreatureCount is how many creatures the Units palette offers to
// import: the ones otherCreatures lists.
func (s *mapInspectionEdits) otherCreatureCount() int { return len(s.otherCreatures()) }

// slotBytes is the WAV bytes of the sound registry's slot; nil for a slot
// the registry or the archive does not hold.
func (b *SoundBank) slotBytes(slot int) []byte {
	if b == nil || slot <= 0 {
		return nil
	}
	if raw, ok := b.added[slot]; ok {
		return raw
	}
	p, ok := b.entries[slot]
	if !ok || b.src == nil {
		return nil
	}
	raw, err := b.src.ReadFile(sfxPrefix + p)
	if err != nil {
		return nil
	}
	return raw
}
