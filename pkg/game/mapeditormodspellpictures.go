package game

import (
	"bytes"
	"fmt"
	"image/png"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/databin"
	"againrom/pkg/installpath"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
)

// setSpellPicture sets the picture field of r to p. A cast picture or burst
// set anew draws by its own sheet's frames, so the registry row the row
// stated for the picture before goes; the row's imported mark goes with its
// last picture.
func setSpellPicture(r *mod.SpellRow, field string, p mod.SpellPicture) {
	if p.Set {
		p.Line = map[string]int{"icon": r.Icon.Line, "cast": r.Cast.Line, "burst": r.Burst.Line,
			"cast_sound": r.CastSound.Line, "burst_sound": r.BurstSound.Line}[field]
	}
	switch field {
	case "icon":
		r.Icon = p
	case "cast":
		r.Cast, r.CastRow = p, nil
	case "burst":
		r.Burst, r.BurstRow = p, nil
	case "cast_sound":
		r.CastSound = p
	case "burst_sound":
		r.BurstSound = p
	}
	if len(r.Pictures()) == 0 && !r.Brings() {
		r.Imported = mod.SpellBool{}
	}
}

// spellSheetText is sheet row s as its file keys, "" for none.
func spellSheetText(s *mod.SpellSheet) string {
	if s == nil {
		return ""
	}
	var parts []string
	for i, v := range s.Ints() {
		if v.Set {
			parts = append(parts, fmt.Sprintf("%s = %d", mod.SpellSheetKeys()[i], v.Val))
		}
	}
	return strings.Join(parts, ", ")
}

// spellSheetOf is the sheet row text (spellSheetText) states, nil for "".
func spellSheetOf(field, text string) (*mod.SpellSheet, error) {
	if text == "" {
		return nil, nil
	}
	vals, given := make([]int32, len(mod.SpellSheetKeys())), make([]bool, len(mod.SpellSheetKeys()))
	for _, part := range strings.Split(text, ",") {
		k, v, ok := strings.Cut(part, "=")
		i := slices.Index(mod.SpellSheetKeys(), strings.TrimSpace(k))
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32)
		if !ok || i < 0 || err != nil {
			return nil, wordErr("editor.err.spell.number", field, text)
		}
		vals[i], given[i] = int32(n), true
	}
	s := mod.NewSpellSheet(vals...)
	for i, v := range s.Ints() {
		if !given[i] {
			*v = mod.SpellInt{}
		} else if !v.Set {
			return nil, wordErr("editor.err.spell.number", field, text)
		}
	}
	return s, nil
}

// importSpellPicture is the host file the value names on its way into the mod
// under assets/spells, held to the check the game reads the picture by, as the
// picture field of the spell's row.
func importSpellPicture(at *spellAt, field string) (pageImport, error) {
	rel, b, err := at.s.modAssetDraft(mod.SpellIcon.Kind, at.value, modAssetName(at.value), noSlot)
	if err != nil {
		return pageImport{}, err
	}
	if !spellFieldFile(field).Names(rel) {
		return pageImport{}, at.x.notSpellPicture(field, rel)
	}
	return at.brings([]modDraftFile{{rel, b}}, false, func(at *spellAt, rels []string) error {
		setSpellPicture(at.r, field, mod.SpellPicture{Set: true, Path: rels[0]})
		return nil
	}), nil
}

// spellFieldFile is the sort of file the picture or sound field takes.
func spellFieldFile(field string) mod.Reference {
	switch field {
	case "icon":
		return mod.SpellIcon
	case "cast_sound", "burst_sound":
		return mod.SpellSound
	}
	return mod.SpellEffect
}

// notSpellPicture refuses a file of the wrong sort for field: a PNG for the
// book icon, a sheet for the cast picture and the burst.
func (x *MapInspector) notSpellPicture(field, rel string) error {
	return x.inLanguage(spellPictureRefusal(field, rel))
}

// spellPictureRefusal is the refusal of rel for the picture field: the
// file sorts the field takes.
func spellPictureRefusal(field, rel string) error {
	takes := data.ProjectileSheetExt(true) + ", " + data.ProjectileSheetExt(false)
	if field == "icon" {
		takes = ".png"
	} else if strings.HasSuffix(field, "_sound") {
		takes = ".wav"
	}
	return wordErr("editor.spells.err.kind", path.Base(rel), wordRef("editor.spells."+field), takes)
}

// otherGameInstall is the root the open mod's manifest keeps under
// second-game, when its install is valid and its game is not the editor
// install's; "" otherwise. The answer is looked for once per stored root.
func (s *mapInspectionEdits) otherGameInstall() (string, bool) {
	x := s.inspector
	look := x.spellsLook()
	stored := ""
	if s.workspace != nil {
		stored = strings.TrimSpace(s.workspace.Package.Manifest.SecondGame)
	}
	if !look.otherTried || look.otherKey != stored {
		look.otherTried, look.otherKey = true, stored
		look.other, look.otherArt, look.otherArtTried = "", otherGameArt{}, false
		if stored != "" {
			info := InspectInstall(stored)
			if info.Valid() && data.SpellPresentationNamed(info.Base.Profile.GameOf().Edition().Spells).Game != mapload.SpellGameOf(x.contextBase().table) {
				look.other = stored
			}
		}
	}
	return look.other, look.other != ""
}

// starterOtherInstall is the root of the first valid install the starter
// lists whose game is not the editor install's; "" for none.
func (s *mapInspectionEdits) starterOtherInstall() (string, bool) {
	x := s.inspector
	if x.testPlay == nil || x.testPlay.Installs == nil {
		return "", false
	}
	game := mapload.SpellGameOf(x.contextBase().table)
	for _, root := range x.testPlay.Installs() {
		info := InspectInstall(root)
		if root == "" || !info.Valid() {
			continue
		}
		if data.SpellPresentationNamed(info.Base.Profile.GameOf().Edition().Spells).Game != game {
			return root, true
		}
	}
	return "", false
}

// otherGameStructures are the structure classes of the other game's install
// the manifest names, loaded once from its graphics archive and kept in the
// memo beside that install's lookup.
func (s *mapInspectionEdits) otherGameStructures() (*terrain.StructureSet, bool) {
	art, ok := s.otherGameArt()
	return art.structures, ok && art.structures != nil
}

// otherGameObjects are the object classes of the other game's install and
// its catalog, which names them.
func (s *mapInspectionEdits) otherGameObjects() (*terrain.StaticSet, *ObjectCatalog, bool) {
	art, ok := s.otherGameArt()
	return art.statics, art.catalog, ok && art.statics != nil
}

// otherGameArt loads the other install's classes once per stored root.
func (s *mapInspectionEdits) otherGameArt() (otherGameArt, bool) {
	root, ok := s.otherGameInstall()
	if !ok {
		return otherGameArt{}, false
	}
	look := s.inspector.spellsLook()
	if !look.otherArtTried {
		look.otherArtTried = true
		if host, err := installpath.New(root).Path(GraphicsArchive); err == nil {
			if src, err := OpenContainers(host); err == nil {
				look.otherArt.structures, _ = LoadStructures(src)
				look.otherArt.src = src
				look.otherArt.unitClasses, _ = loadUnitClasses(src)
				if look.otherArt.unitClasses != nil {
					look.otherArt.units = unitSet(src, look.otherArt.unitClasses)
				}
				look.otherArt.sounds = OpenSounds(root)
				if a, err := OpenArchives(root); err == nil {
					look.otherArt.archives = a
					if b, err := a.Containers.ReadFile(tableAddress); err == nil {
						if f, err := parseDefinitionTable(b, a.Base.Profile.GameOf()); err == nil {
							look.otherArt.table = &mapload.Table{Buildings: f.Collection(databin.Buildings), Units: f.Collection(databin.Units),
								Shapes: f.Collection(databin.Shapes), Materials: f.Collection(databin.Materials), Weapons: f.Collection(databin.Weapons), Spells: f.Collection(databin.Spells)}
						}
					}
				}
				look.otherArt.catalog, _ = LoadObjectCatalog(src)
				if look.otherArt.catalog != nil {
					look.otherArt.statics = staticsOf(src, look.otherArt.catalog)
				}
			}
		}
	}
	return look.otherArt, true
}

// importOtherGameSpell is the spell as the other game has it on its way into
// the mod (otherSpellRow), the button of the page.
func importOtherGameSpell(at *spellAt) (pageImport, error) {
	c, err := at.s.otherSpellRow(at.id)
	if err != nil {
		return pageImport{}, err
	}
	return at.brings(c.files, false, func(at *spellAt, rels []string) error {
		c.put(at.r, rels)
		return nil
	}), nil
}

// otherSpell is a spell of the other game on its way into the mod: its files,
// and put, which writes them, at their paths in the mod, into the spell's row.
type otherSpell struct {
	files []modDraftFile
	put   func(r *mod.SpellRow, rels []string)
}

// otherSpellRow is catalog spell name read from the install of the other game:
// its book icon, its cast picture and burst, each with its registry row, and,
// for a spell this game lacks, its row of the Spells table, its name and its
// sounds, which bring it. The row is marked imported and keeps no reference to
// the install. A file the other game lacks is left out.
func (s *mapInspectionEdits) otherSpellRow(name string) (otherSpell, error) {
	root, ok := s.otherGameInstall()
	if !ok {
		return otherSpell{}, wordErr("editor.spells.othergame.absent")
	}
	host, err := installpath.New(root).Path(GraphicsArchive)
	if err != nil {
		return otherSpell{}, err
	}
	src, err := OpenContainers(host)
	if err != nil {
		return otherSpell{}, err
	}
	other := data.SpellPresentationNamed(InspectInstall(root).Base.Profile.GameOf().Edition().Spells)
	spaced := strings.ReplaceAll(rules.SpellKey(name), "_", " ")
	n, ok := rules.SpellNumber(other.Game, name)
	if !ok {
		return otherSpell{}, wordErr("editor.spells.othergame.lacking", spaced)
	}
	brought, brings := mod.SpellRow{}, false
	if _, brings = rules.BroughtSpellNumber(mapload.SpellGameOf(s.inspector.contextBase().table), name); brings {
		if brought, ok = s.otherSpellNumbers(name, n); !ok {
			return otherSpell{}, wordErr("editor.spells.othergame.nothing", spaced)
		}
	}
	stem := namefold.ModTree(rules.SpellKey(name))
	var files []modDraftFile
	var fields []string
	var sheets []*mod.SpellSheet
	add := func(field, file string, b []byte, sheet *mod.SpellSheet) error {
		rel, err := s.modAssetBytes(mod.SpellIcon.Kind, file, b)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		files, fields, sheets = append(files, modDraftFile{rel, b}), append(fields, field), append(sheets, sheet)
		return nil
	}
	if icon := cutBookIcon(loadSpellAtlas(src), other.BookRows, nil, uint16(n)); icon != nil {
		var buf bytes.Buffer
		if err := png.Encode(&buf, icon); err != nil {
			return otherSpell{}, err
		}
		if err := add("icon", stem+".png", buf.Bytes(), nil); err != nil {
			return otherSpell{}, err
		}
	}
	records, _ := loadProjectileRecords(src)
	for _, c := range []struct {
		field   string
		picture int
	}{{"cast", data.CastPicture(n)}, {"burst", data.BurstPicture(n)}} {
		rec, ok := records.ByID(int32(c.picture))
		if !ok || rec.SpritePath() == "" {
			continue
		}
		b, err := src.ReadFile(graphicsPrefix + rec.SpritePath())
		if err != nil {
			continue
		}
		sheet := mod.NewSpellSheet(rec.Phases, rec.RotationPhases, rec.Width, rec.Height, rec.Palette, rec.Flip)
		if brings && rec.Homing != 0 {
			sheet.Homing = mod.SpellInt{Set: true, Val: rec.Homing}
		}
		if err := add(c.field, stem+"-"+c.field+path.Ext(rec.SpritePath()), b, sheet); err != nil {
			return otherSpell{}, err
		}
	}
	if len(files) == 0 && !brings {
		return otherSpell{}, wordErr("editor.spells.othergame.nothing", spaced)
	}
	if art, _ := s.otherGameArt(); brings {
		for _, c := range []struct {
			field string
			slot  int
		}{{"cast_sound", castSpellSoundSlot(other, uint16(n))}, {"burst_sound", effectSpellSoundSlot(other, uint16(n))}} {
			if b := art.sounds.slotBytes(c.slot); b != nil {
				if err := add(c.field, stem+"-"+strings.TrimSuffix(c.field, "_sound")+".wav", b, nil); err != nil {
					return otherSpell{}, err
				}
			}
		}
	}
	return otherSpell{files: files, put: func(r *mod.SpellRow, rels []string) {
		if brings {
			r.Table, r.Effects = brought.Table, brought.Effects
			if !r.Name.Set {
				r.Name = brought.Name
			}
		}
		for i, field := range fields {
			p := mod.SpellPicture{Set: true, Path: rels[i]}
			setSpellPicture(r, field, p)
			switch field {
			case "cast":
				r.CastRow = sheets[i]
			case "burst":
				r.BurstRow = sheets[i]
			}
		}
		r.Imported = mod.SpellBool{Set: true, Val: true, Line: r.Imported.Line}
	}}, nil
}

// otherSpellNumbers is the row that brings catalog spell name, number n of the
// other game, without its files: the cells and the text of its row of the
// Spells table there, and its name in that install's language.
func (s *mapInspectionEdits) otherSpellNumbers(name string, n int) (mod.SpellRow, bool) {
	art, _ := s.otherGameArt()
	if art.table == nil || art.table.Spells == nil || n >= art.table.Spells.Len() {
		return mod.SpellRow{}, false
	}
	row := mod.SpellRow{Target: rules.SpellKey(name), Table: slices.Clone(art.table.Spells.EntryParams(n))}
	if len(row.Table) != mod.SpellColumns {
		return mod.SpellRow{}, false
	}
	if t := art.table.Spells.EntryStrings(n); len(t) > 0 && t[0] != "" {
		row.Effects = mod.SpellChoice{Set: true, Val: t[0]}
	}
	if a := art.archives; a != nil {
		if t, ok := LoadTextTable(a.Containers, SpellNamesTextPath, InstallTextCode(a.Containers, a.Game().Edition())).At(n - 1); ok {
			text := installText(nil, editorFontSource.holding([]byte(t)), TextCode{Selector: LanguageSelector(a.Containers)}).text()
			row.Name = mod.SpellChoice{Set: true, Val: text}
		}
	}
	return row, true
}

// otherSpells are the rows that bring every spell the mod can bring, for a
// reader that asks what a thing of the other game casts; no files.
func (s *mapInspectionEdits) otherSpells() (out mod.SpellData) {
	art, ok := s.otherGameArt()
	base := s.inspector.contextBase().table
	if !ok || art.archives == nil || base == nil {
		return out
	}
	other := data.SpellPresentationNamed(art.archives.Game().Edition().Spells).Game
	for _, name := range rules.SpellCatalog() {
		if _, ok := rules.BroughtSpellNumber(mapload.SpellGameOf(base), name); !ok {
			continue
		}
		if n, ok := rules.SpellNumber(other, name); ok {
			if r, ok := s.otherSpellNumbers(name, n); ok {
				out.Rows = append(out.Rows, r)
			}
		}
	}
	return out
}
