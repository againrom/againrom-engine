package game

import (
	"fmt"
	"io/fs"
	"maps"
	"path"

	"againrom/pkg/data"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	terrain "againrom/pkg/render/terrain"
	"againrom/pkg/sim"
)

// modCreatureSoundBase is the first sound slot a mod creature's sounds take:
// past every slot a sound registry names, eight slots a class.
const modCreatureSoundBase = 0x10000

// modCreatureClassOwn are the units.reg keys the engine sets for a mod
// creature, which its row's class table does not state: its identity, its
// files, its tiers (the colour tables beside the sheet), its corpse (itself)
// and its sounds (the row's sounds).
var modCreatureClassOwn = map[string]bool{"ID": true, "File": true, "DescText": true, "Sound": true, "InfoPicture": true,
	"Parent": true, "Palette": true, "Dying": true, "InMapEditor": true, "Index": true}

// applyClassKeys sets the units.reg keys keys on reg. A key the engine sets
// itself or one the registry refuses is refused through fail; noun and key name
// the creature or body row in that refusal.
func applyClassKeys(reg *data.UnitClass, keys []mod.CreatureClassKey, noun, key string, fail func(field, format string, args ...any) error) error {
	for _, k := range keys {
		if modCreatureClassOwn[k.Name] {
			return fail("class", "%s %q: the engine sets class key %s", noun, key, k.Name)
		}
		var v any = k.Int
		if k.Array {
			v = k.Ints
		}
		if err := reg.SetKeyValue(k.Name, v); err != nil {
			return fail("class", "%s %q: %v", noun, key, err)
		}
	}
	return nil
}

// modCreature is one creature row built: its registry class, its drawn
// class and its Units row.
type modCreature struct {
	reg    data.UnitClass
	drawn  *terrain.UnitClass
	params []int32
	name   string
}

// creatureClassKind is the Creatures kind: a row's class joins the unit set,
// its sounds the sound bank, its flight geometry the flight inputs and its
// row the Units table, under one id that is its class and its type id.
var creatureClassKind = modClassKind[mod.Creature, *modCreature]{
	noun: "creatures", registry: "unit", behaviour: false,
	declared: func(d mod.Data) []mod.Creature { return d.Creatures.Creatures },
	rows: func(d mod.Data) ([]mod.Creature, []mod.Override, map[string]int, error) {
		records, overrides, err := mod.MergeCreatures(d.Creatures)
		return records, overrides, mod.CreatureIDs(d.Creatures), err
	},
	key:     func(c mod.Creature) string { return c.Key },
	nameKey: func(c mod.Creature) string { return c.Name },
	build: func(id int, c mod.Creature, name string) (*modCreature, error) {
		return buildModCreature(int32(id), c, name)
	},
	open: func(f *FrontEnd) (int, func([]int, []mod.Creature, []*modCreature, []int) error, bool) {
		if f.Units == nil || f.Table == nil || f.Table.Units == nil {
			return 0, nil, false
		}
		return firstFreeCreatureID(f.Units, f.Table.Units), func(placed []int, rows []mod.Creature, built []*modCreature, _ []int) error {
			return f.joinModCreatures(placed, rows, built)
		}, true
	},
}

// firstFreeCreatureID is the id after the last class the unit set holds and
// the last type id a Units row names.
func firstFreeCreatureID(set *terrain.UnitSet, units data.Collection) int {
	last := 0
	for id := range set.Classes {
		last = max(last, int(id))
	}
	for i := 0; i < units.Len(); i++ {
		if typeID, _, ok := data.UnitKeyPair(units.EntryParams(i)); ok {
			last = max(last, int(typeID))
		}
	}
	return last + 1
}

// modCreatureBase is the sheet path, without its extension, a row's sheet is
// served at inside the graphics container.
func modCreatureBase(c mod.Creature) string {
	return path.Join("mod", c.Mod, "creatures", c.Key, "sprites")
}

// memorySource is a graphics source of the bytes it holds.
type memorySource map[string][]byte

func (m memorySource) ReadFile(name string) ([]byte, error) {
	if b, ok := m[name]; ok {
		return b, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// modSheet is the bytes a class's .256 sheet and the files beside it are
// served from: the sheet, its outline and its colour tables, none for a hero
// body.
type modSheet struct {
	base           string
	sheet, outline []byte
	tables         [][]byte
}

// modSheetRefusal is how a caller of modSheetClass words its refusals: noun
// and key name the row in applyClassKeys's refusal, fail words it, positive
// names the class keys that must be above 0, noFrame words a sheet that cuts
// no frame (given the sheet decoder's refusal, nil when the sheet decodes)
// and short a sheet holding fewer frames than the class keys address.
type modSheetRefusal struct {
	noun, key string
	fail      func(field, format string, args ...any) error
	positive  []string
	noFrame   func(decodeErr error) error
	short     func(have, want int) error
}

// modSheetClass is the one builder of a class drawn from a .256 sheet and
// class keys, for a hero body and a mod creature alike: it applies the keys to
// reg, checks them and the frames they address, and answers reg and the class
// drawnClass makes of the sheet, decoded once.
func modSheetClass(s modSheet, reg data.UnitClass, keys []mod.CreatureClassKey,
	words modSheetRefusal) (data.UnitClass, *terrain.UnitClass, error) {
	sheetPath, overlayPath := data.UnitSheetPaths(s.base)
	src := memorySource{graphicsPrefix + sheetPath: s.sheet}
	if s.outline != nil {
		src[graphicsPrefix+overlayPath] = s.outline
	}
	for i, b := range s.tables {
		src[graphicsPrefix+path.Join(path.Dir(s.base), mod.CreaturePaletteName(i+1))] = b
	}
	sheets := sheetCache{src: src, decoded: map[string]*spr256.Sprite{}, converted: map[string][]*terrain.StaticFrame{}}
	frames := sheets.frames(sheetPath)
	if len(frames) == 0 {
		return reg, nil, words.noFrame(sheetCheck(s.sheet))
	}
	if err := applyClassKeys(&reg, keys, words.noun, words.key, words.fail); err != nil {
		return reg, nil, err
	}
	set := map[string]int32{"Width": reg.Width, "Height": reg.Height, "MovePhases": reg.MovePhases, "AttackPhases": reg.AttackPhases}
	for _, name := range words.positive {
		if set[name] <= 0 {
			return reg, nil, words.fail("class", "%s %q: class sets no %s above 0", words.noun, words.key, name)
		}
	}
	anim := reg.Anim()
	if len(frames) < anim.Total {
		return reg, nil, words.short(len(frames), anim.Total)
	}
	classes, err := data.NewUnitClassesAt([]data.UnitClass{reg}, []string{s.base})
	if err != nil {
		return reg, nil, words.fail("sheet", "%s %q: %v", words.noun, words.key, err)
	}
	drawn := drawnClass(&sheets, make(map[string][]*terrain.StaticFrame), classes.All()[0])
	return reg, drawn, nil
}

// buildModCreature is a row's class under id: the class table's keys, the
// engine's own keys, and the sheet and colour tables, built by modSheetClass;
// the class is its own corpse.
func buildModCreature(id int32, c mod.Creature, name string) (*modCreature, error) {
	reg := data.UnitClass{ID: id, Parent: -1, Dying: id, DescText: name, Palette: int32(len(c.PaletteBytes))}
	base := modCreatureBase(c)
	reg, drawn, err := modSheetClass(modSheet{base: base, sheet: c.SheetBytes, outline: c.OverlayBytes, tables: c.PaletteBytes},
		reg, c.Class, modSheetRefusal{
			noun: "creature", key: c.Key,
			fail: c.Errorf,
			noFrame: func(error) error {
				return c.Errorf("sheet", "creature %q: sheet %q holds no frame the unit loader reads", c.Key, c.Sheet)
			},
			short: func(have, want int) error {
				return c.Errorf("sheet", "creature %q: sheet %q holds %d frames and the class keys address %d", c.Key, c.Sheet, have, want)
			},
		})
	if err != nil {
		return nil, err
	}
	drawn.Corpse = drawn
	if c.Face > max(1, len(c.PaletteBytes)) && len(c.PaletteBytes) > 0 {
		return nil, c.Errorf("face", "creature %q: face %d has no colour table beside the sheet", c.Key, c.Face)
	}
	return &modCreature{reg: reg, drawn: drawn, params: data.WithUnitKeyPair(c.Stats, id, int32(c.Face)), name: name}, nil
}

// creatureArms are the equipment strings and the book of row c under type id
// id in table t, or why the game of t lacks its weapon or a spell of it.
func creatureArms(t *mapload.Table, c mod.Creature, id int32) ([]string, mapload.CreatureBookRow, error) {
	book := mapload.CreatureBookRow{TypeID: id, Opens: len(c.Spells) > 0, Skill: [6]int32{-1, -1, -1, -1, -1, -1}}
	copy(book.Skill[1:], c.Skills)
	for _, name := range c.Spells {
		n, ok := mapload.ModSpellNumber(t, name)
		if !ok {
			return nil, book, c.Errorf("spells", "creature %q: this game has no spell %q", c.Key, name)
		}
		book.Spells = append(book.Spells, int32(n))
	}
	if c.Weapon == "" {
		return nil, book, nil
	}
	c.Weapon = mapload.ModItemCell(c.Weapon, t)
	if err := checkGear(t, gearCells(mod.RowGear{Weapon: &c.Weapon}), nil, nil); err != nil {
		return nil, book, c.Errorf("weapon", "creature %q: weapon: %v", c.Key, err)
	}
	return []string{c.Weapon}, book, nil
}

// joinModCreatures puts the built creatures under their ids: each class into
// the unit set, its portrait at its address, its sounds into the bank, its
// flight geometry into the flight inputs, its row with its weapon past the
// Units table's last, and its spells and skills into the creature books.
func (f *FrontEnd) joinModCreatures(placed []int, rows []mod.Creature, built []*modCreature) error {
	set := *f.Units
	set.Classes = maps.Clone(f.Units.Classes)
	sounds := maps.Clone(f.SoundClasses)
	if sounds == nil {
		sounds = map[int32]UnitSound{}
	}
	added := map[int][]byte{}
	overlay := map[int]data.OverlayRow{}
	words := maps.Clone(f.Table.Mods.Creatures)
	if words == nil {
		words = map[int]mapload.ModCreature{}
	}
	var books []mapload.CreatureBookRow
	n := f.Table.Units.Len()
	var regs []data.UnitClass
	var bases []string
	for i, c := range rows {
		id, b := int32(placed[i]), built[i]
		class := *b.drawn
		if len(c.InfoPicBytes) > 0 {
			name := path.Join("mod", c.Mod, "creatures", c.Key)
			if err := f.modFileLayer(mod.Precedence{}, nil).serveBytes(c.Mod, c.File, graphicsPrefix+data.PortraitPath(name), c.InfoPicBytes); err != nil {
				return err
			}
			class.Portrait = name
		}
		class.Corpse = &class
		set.Classes[id] = &class
		slots := make([]int32, len(c.SoundBytes))
		for k, raw := range c.SoundBytes {
			if len(raw) == 0 {
				continue
			}
			slot := modCreatureSoundBase + int(id)*8 + k
			slots[k], added[slot] = int32(slot), raw
		}
		sounds[id] = UnitSound{Slots: slots, AttackDelay: b.reg.AttackDelay}
		arms, book, err := creatureArms(f.Table, c, id)
		if err != nil {
			return err
		}
		overlay[n+i] = data.OverlayRow{Name: b.name, Params: b.params, Strings: arms}
		words[n+i] = mapload.NewModCreature(c.Key, c.Name, c.Origin, c.Kind, int32(c.Face))
		f.showModUnitName(id, c.Word)
		named := words[n+i]
		named.Word = c.Word
		words[n+i] = named
		if len(book.Spells) > 0 || len(c.Skills) > 0 {
			books = append(books, book)
		}
		regs, bases = append(regs, b.reg), append(bases, modCreatureBase(c))
	}
	f.Units, f.SoundClasses = &set, sounds
	if len(added) > 0 {
		f.SoundBank = f.SoundBank.withSlots(added)
	}
	f.Table.Units = data.NewRowOverlay(f.Table.Units, overlay)
	f.Table.Mods.Creatures = words
	f.Table.AddCreatureBooks(books)
	if in := f.Table.FlightInputs; in != nil {
		classes, err := data.NewUnitClassesAt(regs, bases)
		if err != nil {
			return fmt.Errorf("creatures: %w", err)
		}
		own := *in
		own.Classes = maps.Clone(in.Classes)
		if own.Classes == nil {
			own.Classes = map[int32]sim.FlightClass{}
		}
		for _, r := range installedClassRows(classes) {
			own.Classes[r.ID] = r.FlightClass
		}
		f.Table.FlightInputs = &own
	}
	return nil
}

// showModUnitName gives class id the mod's word in the unit names every card
// and label reads, in place of the install's line of that number.
func (f *FrontEnd) showModUnitName(id int32, word string) {
	if word == "" {
		return
	}
	names := make([]string, max(len(f.Words.UnitNames), int(id)+1))
	copy(names, f.Words.UnitNames)
	names[id] = EncodeModText(word, f.textSelector())
	f.Words.UnitNames = names
}
