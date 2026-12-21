package mod

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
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
	Mod, File string
	Line      int
	// Dir is the mod's folder or RES file.
	Dir string

	Key  string
	Name string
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
	Off          bool
	Origin       string
	Fields       []PatchField
}

// CreatureData is the creature rows the mods declare, in load order.
type CreatureData struct {
	Creatures []Creature
	Order     Precedence
}

// Empty reports whether no mod declares a creature.
func (d CreatureData) Empty() bool { return len(d.Creatures) == 0 }

// ParseCreatures reads data/creatures.toml of the mod id: [[creature]] tables
// with the keys key, name, sheet, info_picture, sounds, face, class, stats,
// origin and off. A refusal names the file and the line.
func ParseCreatures(id, file string, data []byte) (CreatureData, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return CreatureData{}, fileError(file, err)
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return CreatureData{}, bad(p.line, "str.outside", "%s is outside a [[creature]] table", p.key)
	}
	var out CreatureData
	seen := map[string]bool{}
	for _, t := range tables[1:] {
		if t.name != "creature" || !t.array {
			return CreatureData{}, bad(t.line, "str.table", "unknown table %q (this file holds [[creature]])", t.name)
		}
		c := Creature{Mod: id, File: file, Line: t.line}
		hasKey := false
		for _, p := range t.pairs {
			var err error
			text := func(dst *string) {
				if p.val.kind != tomlString || p.val.str == "" {
					err = bad(p.line, "str.string", "%s must be a string that is not empty", p.key)
					return
				}
				*dst = p.val.str
			}
			ints := func(v tomlValue) ([]int32, bool) {
				if v.kind != tomlArray {
					return nil, false
				}
				out := make([]int32, 0, len(v.list))
				for _, e := range v.list {
					if e.kind != tomlInt || e.num < -1<<31 || e.num > 1<<31-1 {
						return nil, false
					}
					out = append(out, int32(e.num))
				}
				return out, true
			}
			switch p.key {
			case "key":
				text(&c.Key)
				if err == nil && !structureKeyPattern.MatchString(c.Key) {
					err = bad(p.line, "str.key", "key %q must be 1 to 32 characters of a-z, 0-9 and _, starting with a letter", c.Key)
				}
				hasKey = true
			case "name":
				text(&c.Name)
			case "origin":
				text(&c.Origin)
			case "sheet":
				text(&c.Sheet)
			case "info_picture":
				text(&c.InfoPicture)
			case "sounds":
				if p.val.kind != tomlArray || len(p.val.list) > MaxCreatureSounds {
					err = bad(p.line, "str.string", "sounds must be an array of at most %d strings", MaxCreatureSounds)
					break
				}
				for _, e := range p.val.list {
					if e.kind != tomlString {
						err = bad(p.line, "str.string", "sounds must be an array of at most %d strings", MaxCreatureSounds)
						break
					}
					c.Sounds = append(c.Sounds, e.str)
				}
			case "face":
				if p.val.kind != tomlInt || p.val.num < 1 || p.val.num > MaxCreatureFace {
					err = bad(p.line, "str.int", "face must be an integer from 1 to %d", MaxCreatureFace)
					break
				}
				c.Face = int(p.val.num)
			case "stats":
				list, ok := ints(p.val)
				if !ok || len(list) == 0 || len(list) > MaxCreatureColumns {
					err = bad(p.line, "str.int", "stats must be an array of 1 to %d integers", MaxCreatureColumns)
					break
				}
				c.Stats = list
			case "class":
				c.Class, err = parseClassKeys(file, p)
			case OffField:
				if p.val.kind != tomlBool {
					err = bad(p.line, "str.off", "off must be true or false, not %s", p.val.kind)
				}
				c.Off = p.val.flag
			default:
				err = bad(p.line, "str.unknown", "unknown key %q (keys: key, name, sheet, info_picture, sounds, face, class, stats, origin, off)", p.key)
			}
			if err != nil {
				return CreatureData{}, err
			}
			if p.key != "key" {
				c.Fields = append(c.Fields, PatchField{Name: p.key, Line: p.line})
			}
		}
		if !hasKey {
			return CreatureData{}, bad(t.line, "str.nokey", "[[creature]] has no key")
		}
		if seen[c.Key] {
			return CreatureData{}, bad(t.line, "str.twice", "creature %q stands twice in this file", c.Key)
		}
		seen[c.Key] = true
		out.Creatures = append(out.Creatures, c)
	}
	return out, nil
}

// parseClassKeys reads a class inline table: the units.reg keys a creature
// or body row states, each an integer or an array of integers.
func parseClassKeys(file string, p tomlPair) ([]CreatureClassKey, error) {
	bad := func(format string, args ...any) error {
		return badAt(file, p.line, "str.int", format, args...)
	}
	if p.val.kind != tomlInline {
		return nil, bad("class must be an inline table of units.reg keys")
	}
	ints := func(v tomlValue) ([]int32, bool) {
		if v.kind != tomlArray {
			return nil, false
		}
		out := make([]int32, 0, len(v.list))
		for _, e := range v.list {
			if e.kind != tomlInt || e.num < -1<<31 || e.num > 1<<31-1 {
				return nil, false
			}
			out = append(out, int32(e.num))
		}
		return out, true
	}
	var out []CreatureClassKey
	for _, kv := range p.val.tbl {
		k := CreatureClassKey{Name: kv.key}
		switch {
		case kv.val.kind == tomlInt && kv.val.num >= -1<<31 && kv.val.num <= 1<<31-1:
			k.Int = int32(kv.val.num)
		case kv.val.kind == tomlArray:
			list, ok := ints(kv.val)
			if !ok {
				return nil, bad("class key %s must be an integer or an array of integers", kv.key)
			}
			k.Ints, k.Array = list, true
		default:
			return nil, bad("class key %s must be an integer or an array of integers", kv.key)
		}
		out = append(out, k)
	}
	return out, nil
}

func (c Creature) fieldLine(name string) int {
	if i := slices.IndexFunc(c.Fields, func(f PatchField) bool { return f.Name == name }); i >= 0 {
		return c.Fields[i].Line
	}
	return c.Line
}

// Errorf is a refusal of the row's field, naming the mod and its file.
func (c Creature) Errorf(field, format string, args ...any) error {
	return Source{Mod: c.Mod, File: c.File, Line: c.fieldLine(field)}.Errorf(format, args...)
}

// apply writes the fields c sets into r.
func (c Creature) apply(r *Creature) {
	r.Mod, r.File, r.Line, r.Dir, r.Key = c.Mod, c.File, c.Line, c.Dir, c.Key
	for _, f := range c.Fields {
		switch f.Name {
		case "name":
			r.Name = c.Name
		case "origin":
			r.Origin = c.Origin
		case "sheet":
			r.Sheet, r.SheetBytes, r.OverlayBytes, r.PaletteBytes = c.Sheet, c.SheetBytes, c.OverlayBytes, c.PaletteBytes
		case "info_picture":
			r.InfoPicture, r.InfoPicBytes = c.InfoPicture, c.InfoPicBytes
		case "sounds":
			r.Sounds, r.SoundBytes = c.Sounds, c.SoundBytes
		case "face":
			r.Face = c.Face
		case "class":
			r.Class = c.Class
		case "stats":
			r.Stats = c.Stats
		}
	}
}

// CreatureIDs is the runtime class offset of each creature key of d: the
// key's place among the distinct keys in the order the mods and their rows
// state them, off rows included, so switching a row off leaves every other
// creature its class and a map that places one keeps its meaning.
func CreatureIDs(d CreatureData) map[string]int {
	ids := map[string]int{}
	for _, c := range d.Creatures {
		if _, ok := ids[c.Key]; !ok {
			ids[c.Key] = len(ids)
		}
	}
	return ids
}

// MergeCreatures is the creature rows of the set after the layer step. Layer
// 0 holds none. The result is in the order of CreatureIDs; a row the layers
// leave without a name, a sheet, a face or stats is refused at its line.
func MergeCreatures(d CreatureData) ([]Creature, []Override, error) {
	patches := make([]Patch[string, Creature], 0, len(d.Creatures))
	for _, c := range d.Creatures {
		patches = append(patches, Patch[string, Creature]{Source: Source{Mod: c.Mod, File: c.File, Line: c.Line},
			Key: c.Key, Fields: c.Fields, Off: c.Off, Apply: c.apply})
	}
	l, err := Merge("creature", nil, func(c Creature) string { return c.Key }, patches, d.Order, nil)
	if err != nil {
		return nil, nil, err
	}
	for i := range l.Records {
		c := &l.Records[i]
		switch {
		case c.Name == "":
			return nil, nil, c.Errorf("name", "creature %q has no name", c.Key)
		case len(c.SheetBytes) == 0:
			return nil, nil, c.Errorf("sheet", "creature %q has no sheet", c.Key)
		case c.Face == 0:
			return nil, nil, c.Errorf("face", "creature %q has no face", c.Key)
		case len(c.Stats) == 0:
			return nil, nil, c.Errorf("stats", "creature %q has no stats", c.Key)
		}
	}
	ids := CreatureIDs(d)
	slices.SortFunc(l.Records, func(a, b Creature) int { return ids[a.Key] - ids[b.Key] })
	return l.Records, l.Overrides, nil
}

// SetField marks name as a key the row sets, so the writer writes it.
func (c *Creature) SetField(name string) {
	if !slices.ContainsFunc(c.Fields, func(f PatchField) bool { return f.Name == name }) {
		c.Fields = append(slices.Clone(c.Fields), PatchField{Name: name, Line: c.Line})
	}
}

// writeCreatures is the creatures kind's writer: source made to hold
// d.Creatures.Creatures, each [[creature]] table kept where it stands with
// its lines but for the keys it changes.
func writeCreatures(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Creatures.Creatures, rowFile[[]Creature]{
		parse: func(b []byte) ([]Creature, error) {
			c, err := ParseCreatures("", rel, b)
			return c.Creatures, err
		},
		rows:     creatureSourceRows,
		mismatch: rel + ": the written rows do not read back as the rows given",
	})
}

// intsValue is a list of integers as the file writes it.
func intsValue(list []int32) string {
	parts := make([]string, len(list))
	for i, v := range list {
		parts[i] = strconv.FormatInt(int64(v), 10)
	}
	return "[" + strings.Join(parts, ", ") + "]"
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

func creatureSourceRows(list []Creature) ([]sourceRow, error) {
	rows := make([]sourceRow, len(list))
	for i, c := range list {
		sets := func(name string) bool {
			return slices.ContainsFunc(c.Fields, func(f PatchField) bool { return f.Name == name })
		}
		wrap := func(field string, err error) error {
			return refuseIn("editor.mod.wrap.field", fmt.Errorf("%s.%s: %w", c.Key, field, err), err, c.Key+"."+field)
		}
		q, err := writeString(c.Key)
		if err != nil {
			return nil, wrap("key", err)
		}
		pairs := []missionPair{{"key", q}}
		for _, f := range []struct{ key, value string }{{"name", c.Name}, {"origin", c.Origin}, {"sheet", c.Sheet}, {"info_picture", c.InfoPicture}} {
			if !sets(f.key) || f.value == "" {
				continue
			}
			q, err := writeString(f.value)
			if err != nil {
				return nil, wrap(f.key, err)
			}
			pairs = append(pairs, missionPair{f.key, q})
		}
		if sets("sounds") {
			parts := make([]string, len(c.Sounds))
			for k, s := range c.Sounds {
				if parts[k], err = writeString(s); err != nil {
					return nil, wrap("sounds", err)
				}
			}
			pairs = append(pairs, missionPair{"sounds", "[" + strings.Join(parts, ", ") + "]"})
		}
		if sets("face") {
			pairs = append(pairs, missionPair{"face", strconv.Itoa(c.Face)})
		}
		if sets("class") {
			pairs = append(pairs, missionPair{"class", classValue(c.Class)})
		}
		if sets("stats") {
			pairs = append(pairs, missionPair{"stats", intsValue(c.Stats)})
		}
		if sets(OffField) {
			pairs = append(pairs, missionPair{OffField, strconv.FormatBool(c.Off)})
		}
		rows[i] = sourceRow{table: "creature", identity: c.Key, pairs: pairs}
	}
	return rows, nil
}

// ReadBeside reads the file name beside sheet in the mod at dir, or nil
// when neither the draft nor the mod holds it.
func ReadBeside(dir, sheet, name string, pending func(rel string) ([]byte, bool)) ([]byte, error) {
	p := path.Join(path.Dir(sheet), name)
	if pending != nil {
		if b, ok := pending(p); ok {
			return b, nil
		}
	}
	t, err := OpenTree(dir)
	if err != nil {
		return nil, err
	}
	if _, err := t.Stat(p); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	b, _, err := t.ReadInside(p)
	return b, err
}

// ReadCreatures parses a creatures file of the mod at dir and reads each file
// a row names and the files beside its sheet, refusing a missing named one at
// its line. A file pending holds is taken from there and not from the mod,
// for a file not written yet.
func ReadCreatures(id, dir, rel string, src []byte, pending func(rel string) ([]byte, bool)) (CreatureData, error) {
	d, err := ParseCreatures(id, rel, src)
	if err != nil {
		return CreatureData{}, err
	}
	for i := range d.Creatures {
		c := &d.Creatures[i]
		c.Dir = dir
		read := func(ref Reference, field, name string) ([]byte, error) {
			return readPicture(ref, dir, field, name, pending, pictureFailAt(rel, c.fieldLine(field)))
		}
		// beside is a file next to the sheet, nil when neither the draft
		// nor the mod holds it.
		beside := func(name string) ([]byte, error) {
			return ReadBeside(dir, c.Sheet, name, pending)
		}
		if c.Sheet != "" {
			if c.SheetBytes, err = read(CreatureSheet, "sheet", c.Sheet); err != nil {
				return CreatureData{}, err
			}
			if c.OverlayBytes, err = beside(CreatureOverlay); err != nil {
				return CreatureData{}, c.Errorf("sheet", "creature %q: %v", c.Key, err)
			}
			for t := 1; t <= MaxCreatureFace; t++ {
				b, err := beside(CreaturePaletteName(t))
				if err != nil {
					return CreatureData{}, c.Errorf("sheet", "creature %q: %v", c.Key, err)
				}
				if b == nil {
					break
				}
				c.PaletteBytes = append(c.PaletteBytes, b)
			}
		}
		if c.InfoPicture != "" {
			if c.InfoPicBytes, err = read(CreaturePicture, "info_picture", c.InfoPicture); err != nil {
				return CreatureData{}, err
			}
		}
		c.SoundBytes = make([][]byte, len(c.Sounds))
		for k, s := range c.Sounds {
			if s == "" {
				continue
			}
			if c.SoundBytes[k], err = read(CreatureSound, "sounds", s); err != nil {
				return CreatureData{}, err
			}
		}
	}
	return d, nil
}
