package mod

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

// The bounds of a creature row: the tiers the unit sheet colours (the
// registry's four colour tables), the sound slots of a units.reg class, and
// the columns of a Units row.
const (
	MaxCreatureFace    = 4
	MaxCreatureSounds  = 5
	MaxCreatureColumns = 64
	MaxCreatureSpells  = 31
	// CreatureSkills are the magic skills of a creature row: fire, water,
	// air, earth and astral, each 0 to MaxCreatureSkill.
	CreatureSkills   = 5
	MaxCreatureSkill = 100
)

// creaturePalette names the colour tables the loader reads beside a row's
// sheet, one a tier, as the install's unit folders hold them.
const creaturePalette = "palette%s.pal"

// CreaturePaletteName is the colour table of tier t (1 to 4) beside a sheet.
func CreaturePaletteName(t int) string {
	n := ""
	if t > 1 {
		n = strconv.Itoa(t)
	}
	return fmt.Sprintf(creaturePalette, n)
}

// CreatureClassKey is one units.reg key a creature row states in its class
// table: an integer, or an array of integers.
type CreatureClassKey struct {
	Name  string
	Int   int32
	Ints  []int32
	Array bool
}

// Creature is one creature a mod declares: a unit class (its sheet, colour
// tables, registry keys, portrait and sounds) and the Units row a placement
// plays by. The engine gives it a class id above the install's
// (CreatureIDs), which is also the row's type id.
type Creature struct {
	RowHead

	Key string
	// Name is the text key of the display name and the name of the Units row;
	// Word is that key's text in the game's language, empty when it has none.
	Name string
	Word string
	// Sheet is the class's .256 sheet; the Bytes are its content and those of
	// the files beside it when the mod loaded: the outline sheet, when
	// present, and the colour tables of tiers 1 up to the first absent.
	Sheet        string
	SheetBytes   []byte
	OverlayBytes []byte
	PaletteBytes [][]byte
	InfoPicture  string
	InfoPicBytes []byte
	Sounds       []string
	SoundBytes   [][]byte
	Face         int
	Class        []CreatureClassKey
	Stats        []int32
	// Weapon is the item the creature fights with, as an equipment cell
	// spells it; Spells the names of the spells its book holds; Skills its
	// five magic skills, none for the game's.
	Weapon string
	Spells []string
	Skills []int32
	Origin string
	Kind   string
}

// CreatureData is the creature rows the mods declare, in load order.
type CreatureData struct {
	Creatures []Creature
	Order     Precedence
}

// Empty reports whether no mod declares a creature.
func (d CreatureData) Empty() bool { return len(d.Creatures) == 0 }

// Places in stats. A SAVE keeps the dying time in a signed byte.
const (
	creatureHealthColumn = 4
	creatureDyingColumn  = 33
	maxCreatureDying     = 127
)

// creatureKind is the creatures kind: [[creature]] rows named by key.
var creatureKind = rowKind[string, Creature]{
	table: "creature",
	id:    func(c Creature) string { return c.Key },
	head:  func(c *Creature) *RowHead { return &c.RowHead },
	rows:  func(d *Data) *[]Creature { return &d.Creatures.Creatures },
	fields: []kindField[Creature]{
		keyField(func(c *Creature) *string { return &c.Key }),
		creatureNameField(),
		textField("origin", func(c *Creature) *string { return &c.Origin }),
		nameField("kind", func(c *Creature) *string { return &c.Kind }),
		creatureSheetField(),
		fileField("info_picture", CreaturePicture, func(c *Creature) (*string, *[]byte) { return &c.InfoPicture, &c.InfoPicBytes }),
		{name: "sounds",
			read: func(v rowValue, c *Creature) (err error) {
				c.Sounds, err = creatureTexts(v, MaxCreatureSounds)
				return err
			},
			write: func(c Creature) (string, error) { return writeStringList(c.Sounds) },
			lay:   func(c *Creature, from Creature) { c.Sounds, c.SoundBytes = from.Sounds, from.SoundBytes },
			load: func(c *Creature, f rowFiles) (err error) {
				c.SoundBytes = make([][]byte, len(c.Sounds))
				for i, s := range c.Sounds {
					if s != "" && err == nil {
						c.SoundBytes[i], err = f.read(CreatureSound, s)
					}
				}
				return err
			}},
		wholeField("face", 1, MaxCreatureFace, func(c *Creature) *int { return &c.Face }),
		classField(func(c *Creature) *[]CreatureClassKey { return &c.Class }),
		{name: "stats",
			read: func(v rowValue, c *Creature) error {
				list, ok, err := v.int32s()
				if err != nil {
					return err
				}
				if !ok || len(list) == 0 || len(list) > MaxCreatureColumns {
					return v.bad("intlist", "%s must be a list of 1 to %d integers", v.key, MaxCreatureColumns)
				}
				// -1 is the game's default.
				if len(list) > creatureHealthColumn && list[creatureHealthColumn] < -1 {
					return v.bad("creaturehealth", "%s: health, the fifth number, is %d: it must be 0 or more, or -1 for the game's default",
						v.key, list[creatureHealthColumn])
				}
				if len(list) > creatureDyingColumn && list[creatureDyingColumn] > maxCreatureDying {
					return v.bad("creaturedying", "%s: the dying time, the 34th number, is %d: at most %d",
						v.key, list[creatureDyingColumn], maxCreatureDying)
				}
				c.Stats = list
				return nil
			},
			write: func(c Creature) (string, error) { return intsValue(c.Stats), nil },
			lay:   func(c *Creature, from Creature) { c.Stats = from.Stats }},
		textField("weapon", func(c *Creature) *string { return &c.Weapon }),
		{name: "spells",
			read: func(v rowValue, c *Creature) (err error) {
				c.Spells, err = creatureTexts(v, MaxCreatureSpells)
				return err
			},
			write: func(c Creature) (string, error) { return writeStringList(c.Spells) },
			lay:   func(c *Creature, from Creature) { c.Spells = from.Spells }},
		{name: "skills",
			read: func(v rowValue, c *Creature) error {
				list, ok, err := v.int32s()
				if err != nil {
					return err
				}
				if !ok || len(list) != CreatureSkills || slices.Min(list) < 0 || slices.Max(list) > MaxCreatureSkill {
					return v.bad("skilllist", "%s must be a list of %d integers from 0 to %d", v.key, CreatureSkills, MaxCreatureSkill)
				}
				c.Skills = list
				return nil
			},
			write: func(c Creature) (string, error) { return intsValue(c.Skills), nil },
			lay:   func(c *Creature, from Creature) { c.Skills = from.Skills }},
		flagField(OffField, func(c *Creature) *bool { return &c.Off }),
	},
	record: func(c *Creature) error {
		switch {
		case c.Name == "":
			return c.Errorf("name", "creature %q has no name", c.Key)
		case len(c.SheetBytes) == 0:
			return c.Errorf("sheet", "creature %q has no sheet", c.Key)
		case c.Face == 0:
			return c.Errorf("face", "creature %q has no face", c.Key)
		case len(c.Stats) == 0:
			return c.Errorf("stats", "creature %q has no stats", c.Key)
		}
		return nil
	},
}

// creatureSheetField is the sheet key: the sheet, and the outline sheet and
// the colour tables that stand beside it.
func creatureSheetField() kindField[Creature] {
	f := fileField("sheet", CreatureSheet, func(c *Creature) (*string, *[]byte) { return &c.Sheet, &c.SheetBytes })
	f.lay = func(c *Creature, from Creature) {
		c.Sheet, c.SheetBytes, c.OverlayBytes, c.PaletteBytes = from.Sheet, from.SheetBytes, from.OverlayBytes, from.PaletteBytes
	}
	f.load = func(c *Creature, f rowFiles) (err error) {
		if c.Sheet == "" {
			return nil
		}
		if c.SheetBytes, err = f.read(CreatureSheet, c.Sheet); err != nil {
			return err
		}
		beside, err := CreatureSheet.ReadBeside(f.dir, c.Sheet, f.pending)
		if err != nil {
			return c.Errorf("sheet", "creature %q: %v", c.Key, err)
		}
		for _, b := range beside {
			switch b.Role {
			case CompanionOutline:
				c.OverlayBytes = b.Bytes
			case CompanionPalette:
				c.PaletteBytes = append(c.PaletteBytes, b.Bytes)
			}
		}
		return nil
	}
	return f
}

// creatureTexts is a list of at most most strings.
func creatureTexts(v rowValue, most int) (list []string, err error) {
	notList := v.val.kind != tomlArray || len(v.val.list) > most
	for _, e := range v.val.list {
		notList = notList || e.kind != tomlString
		list = append(list, e.str)
	}
	if notList {
		return nil, v.bad("textlist", "%s must be a list of at most %d strings", v.key, most)
	}
	return list, nil
}

// ParseCreatures reads data/creatures.toml of the mod id.
func ParseCreatures(id, file string, data []byte) (CreatureData, error) {
	list, err := creatureKind.parse(id, file, data)
	return CreatureData{Creatures: list}, err
}

// CreatureIDs is the runtime class offset of each creature key of d.
func CreatureIDs(d CreatureData) map[string]int { return creatureKind.ordinals(d.Creatures) }

// MergeCreatures is the creature rows of the set after the layer step, in the
// order of CreatureIDs; a row the layers leave without a name, a sheet, a face
// or stats is refused at its line.
func MergeCreatures(d CreatureData) ([]Creature, []Override, error) {
	return creatureKind.merge(d.Creatures, d.Order)
}

// parseClassKeys reads a class inline table: the units.reg keys a creature
// or body row states, each an integer or an array of integers.
func parseClassKeys(file string, p tomlPair) ([]CreatureClassKey, error) {
	if p.val.kind != tomlInline {
		return nil, badAt(file, p.line, "classkeys", "class must be an inline table of units.reg keys")
	}
	var out []CreatureClassKey
	for _, kv := range p.val.tbl {
		k := CreatureClassKey{Name: kv.key}
		v := rowValue{file: file, tomlPair: tomlPair{key: kv.key, val: kv.val, line: p.line}}
		if k.Array = kv.val.kind != tomlInt; !k.Array {
			v.val = tomlValue{kind: tomlArray, list: []tomlValue{kv.val}}
		}
		list, ok, err := v.int32s()
		switch {
		case err != nil:
			return nil, err
		case !ok:
			return nil, badAt(file, p.line, "classkey", "class key %s must be an integer or a list of integers", kv.key)
		case k.Array:
			k.Ints = list
		default:
			k.Int = list[0]
		}
		out = append(out, k)
	}
	return out, nil
}

// intsValue is a list of integers as the file writes it.
func intsValue(list []int32) string {
	parts := make([]string, len(list))
	for i, v := range list {
		parts[i] = strconv.FormatInt(int64(v), 10)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// classField is the class key: an inline table of units.reg keys.
func classField[T any](at func(*T) *[]CreatureClassKey) kindField[T] {
	return kindField[T]{name: "class",
		read:  func(v rowValue, r *T) (err error) { *at(r), err = parseClassKeys(v.file, v.tomlPair); return err },
		write: func(r T) (string, error) { return classValue(*at(&r)), nil },
		lay:   func(r *T, from T) { *at(r) = *at(&from) }}
}

// classValue is a units.reg class inline table as the file writes it.
func classValue(class []CreatureClassKey) string {
	parts := make([]string, len(class))
	for k, kv := range class {
		v := strconv.FormatInt(int64(kv.Int), 10)
		if kv.Array {
			v = intsValue(kv.Ints)
		}
		parts[k] = kv.Name + " = " + v
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

func readBeside(dir, rel string, pending func(rel string) ([]byte, bool)) ([]byte, error) {
	if pending != nil {
		if b, ok := pending(rel); ok {
			return b, nil
		}
	}
	if dir == "" {
		return nil, nil
	}
	t, err := OpenTree(dir)
	if err != nil {
		return nil, err
	}
	if _, err := t.Stat(rel); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	b, _, err := t.ReadInside(rel)
	return b, err
}

// creatureNameField is the name key; a later layer that states it takes its
// word too.
func creatureNameField() kindField[Creature] {
	f := textField("name", func(c *Creature) *string { return &c.Name })
	f.lay = func(c *Creature, from Creature) { c.Name, c.Word = from.Name, from.Word }
	return f
}
