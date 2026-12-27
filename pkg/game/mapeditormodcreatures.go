package game

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/pal"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// otherCreature is one Units row of the other game the Units palette lists:
// its row, its name, its class (sheet, registry and drawn) and its face.
type otherCreature struct {
	row        int
	name       string
	sheet      string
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
	return otherCreature{row: row, name: name, sheet: reg.SpritePath(), reg: reg, drawn: drawn, params: params, typeID: typeID, face: int(face),
		portraitAt: graphicsPrefix + data.PortraitTierPath(reg.InfoPicture, face)}, true
}

// otherCreatures are the other game's Units rows the Units palette lists, in
// row order; none when the mod names no valid install of the other game, and
// none on a map whose units key a creature by its server id: a written row
// carries no server id of this game.
func (s *mapInspectionEdits) otherCreatures() []otherCreature {
	if !s.modPageHolds() {
		return nil
	}
	format := editFormat(s.model, s.inspector)
	if keys := mapedit.NewUnitKeysFor(format); keys[0] == "definition" || keys[1] == "definition" {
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

func (s *mapInspectionEdits) reservedCreatureKeys() (keys []string) {
	if m := s.inspector.mod; m != nil && m.loaded != nil {
		for _, r := range m.loaded.Creatures.Creatures {
			if r.Mod != m.id {
				keys = append(keys, r.Key)
			}
		}
	}
	if p := s.project0(); p != nil {
		prefix := mod.AssetsFolder + "/" + mod.CreatureSheet.Kind + "/"
		for _, file := range s.projectFiles(p) {
			if tail, ok := strings.CutPrefix(mod.FoldAddress(file), prefix); ok {
				key, _, _ := strings.Cut(tail, "/")
				keys = append(keys, key)
			}
		}
	}
	return keys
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

// otherCreatureImport is the mod row and the files the other game's row writes
// as the creature key: its class's sheet and outline sheet, with the frames of
// the class that draws its bodies (withCorpse), the colour table of its face as
// the row's one tier, its portrait at that face, its sounds, its class keys, its
// Units row cut or filled to this game's row width and its arms
// (otherCreatureArms). Its note names what of the arms this game lacks.
func (s *mapInspectionEdits) otherCreatureImport(c otherCreature, key string) (pageImport, error) {
	art, ok := s.otherGameArt()
	if !ok || art.src == nil {
		return pageImport{}, wordErr("editor.other.none")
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
		return pageImport{}, wordErr("editor.other.gone", c.name)
	}
	overlay := read(graphicsPrefix + c.reg.OverlayPath())
	if dead, ok := art.unitClasses.ByID(c.reg.Dying); ok && dead != c.reg {
		sheet, overlay = withCorpse(c, dead, sheet, overlay, read)
	}
	if err := add(mod.CreatureSheetName, sheet); err != nil {
		return pageImport{}, err
	}
	if overlay != nil {
		if err := add(mod.CreatureOverlay, overlay); err != nil {
			return pageImport{}, err
		}
	}
	tier := min(c.face, c.reg.TierCount())
	if b := read(graphicsPrefix + c.reg.PalettePath(c.face)); b != nil && c.reg.Palette > 0 {
		if err := add(mod.CreaturePaletteName(1), b); err != nil {
			return pageImport{}, err
		}
	} else if tier > 0 {
		return pageImport{}, wordErr("editor.other.gone", c.name)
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
	arms := s.otherCreatureArms(c)
	// The spells of the other game it casts come by the import of the Spells
	// page; one the mod holds already stays as the mod has it.
	held, err := s.heldRows(nil, nil, mod.SpellsFile)
	if err != nil {
		return pageImport{}, err
	}
	own := len(files)
	type spellCopy struct {
		name string
		at   int
		otherSpell
	}
	var spells []spellCopy
	for _, name := range arms.brings {
		if i := spellRowIndex(held.Spells, name); i >= 0 && held.Spells.Rows[i].Brings() {
			continue
		}
		sp, err := s.otherSpellRow(name)
		if err != nil {
			return pageImport{}, err
		}
		spells = append(spells, spellCopy{name, len(files), sp})
		files = append(files, sp.files...)
	}
	writes := []string{mod.CreaturesFile}
	if len(spells) > 0 {
		writes = append(writes, mod.SpellsFile)
	}
	stats := append([]int32(nil), arms.stats...)
	if width := s.unitRowWidth(); width > 0 {
		for len(stats) < width {
			stats = append(stats, -1)
		}
		stats = stats[:width]
	}
	origin, name := otherOrigin(c.row), c.name
	note := s.inspector.armsNote(arms)
	return pageImport{files: files, note: &note, edit: func(w *editorWorkspaceState, rels []string) error {
		at := map[string]string{}
		for i, n := range names[:own] {
			at[n] = rels[i]
		}
		return kindFiles{s: s, w: w}.editRows(nil, writes, func(d *mod.Data) error {
			for _, sp := range spells {
				if r := spellRow(&d.Spells, sp.name); !r.Brings() {
					sp.put(r, rels[sp.at:sp.at+len(sp.files)])
				}
			}
			r := mod.Creature{Key: key, Name: name, Sheet: at[mod.CreatureSheetName], InfoPicture: at[mod.CreaturePortraitName], Face: 1,
				Class: class, Stats: stats, Weapon: arms.weapon, Spells: arms.spells, Skills: arms.skills, Origin: origin}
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
			if r.Weapon != "" {
				r.SetField("weapon")
			}
			if len(r.Spells) > 0 {
				r.SetField("spells")
			}
			if len(r.Skills) > 0 {
				r.SetField("skills")
			}
			d.Creatures.Creatures = append(d.Creatures.Creatures, r)
			return nil
		})
	}}, nil
}

// withCorpse are the sheet and outline sheet of creature c with the dying and
// bone frames of dead, the class c's bodies are drawn by, after its own: a mod
// creature is its own corpse. The frames keep dead's look, each colour of its
// table at c's face the nearest one of c's. A sheet that has the frames, or
// that dead's do not fit, stays as it is.
func withCorpse(c otherCreature, dead *data.UnitClass, sheet, overlay []byte, read func(at string) []byte) ([]byte, []byte) {
	own, his := c.reg.Anim(), dead.Anim()
	if own.D != his.D || own.DyingSlot != his.DyingSlot || max(own.BoneSlot, own.IdleSlot) != max(his.BoneSlot, his.IdleSlot) ||
		image.Rect(int(c.reg.CenterX), int(c.reg.CenterY), int(c.reg.Width), int(c.reg.Height)) != image.Rect(int(dead.CenterX), int(dead.CenterY), int(dead.Width), int(dead.Height)) {
		return sheet, overlay
	}
	to, err := pal.Decode(read(graphicsPrefix + c.reg.PalettePath(c.face)))
	from, err2 := pal.Decode(read(graphicsPrefix + dead.PalettePath(min(c.face, dead.TierCount()))))
	if err != nil || err2 != nil {
		return sheet, overlay
	}
	near := spr256.NearestEntries(from, to)
	whole, err := spr256.AppendFrames(sheet, own.DyingBase, read(graphicsPrefix+dead.SpritePath()), his.DyingBase, near)
	if err != nil {
		return sheet, overlay
	}
	outline, err := spr256.AppendFrames(overlay, own.DyingBase, read(graphicsPrefix+dead.OverlayPath()), his.DyingBase, near)
	if err != nil {
		outline = nil
	}
	return whole, outline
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

// modCreatureIdentity is the identity value of the mod creature key among
// the rows held, in the context the editor reads now: the Units row whose
// type id is the class id the key takes.
func (s *mapInspectionEdits) modCreatureIdentity(rows []mod.Creature, key string) (int64, bool) {
	x := s.inspector
	base := x.contextBase()
	if base.units == nil || base.table == nil || base.table.Units == nil || x.table == nil || x.table.Units == nil {
		return 0, false
	}
	if x.mod != nil && x.mod.loaded != nil {
		rows = x.mod.loaded.Creatures.Creatures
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
	written := s.otherWritten(otherCreatureKind)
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
		v := otherCreatureKind.value(c.row)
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
