package game

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

type creatureRowAt = recordAt[mod.Creature]

// creatureFigure is a figure the Creatures page edits: its field, its word
// where another page has one, and its column of a units row.
type creatureFigure struct {
	key, word string
	column    int
}

var creatureFigures = []creatureFigure{
	{"body", "editor.unit.override.body", 0}, {"reaction", "editor.unit.override.reaction", 1},
	{"mind", "editor.unit.override.mind", 2}, {"spirit", "editor.unit.override.spirit", 3},
	{"health", "editor.unit.override.hpmax", 4}, {"healthregen", "", 5},
	{"mana", "editor.unit.override.manamax", 6}, {"manaregen", "", 7},
	{"speed", "editor.unit.override.speed", 8}, {"rotation", "", 9}, {"sight", "editor.unit.override.sight", 10},
	{"damagemin", "", 11}, {"damagemax", "", 12}, {"tohit", "", 14},
	{"defence", "editor.unit.override.defence", 15}, {"absorption", "editor.unit.override.absorption", 16},
	{"charge", "", 17}, {"relax", "", 18},
	{"protectfire", "editor.unit.override.protection.fire", 19}, {"protectwater", "editor.unit.override.protection.water", 20},
	{"protectair", "editor.unit.override.protection.air", 21}, {"protectearth", "editor.unit.override.protection.earth", 22},
	{"protectastral", "editor.unit.override.protection.astral", 23},
	{"resistblade", "", 24}, {"resistaxe", "", 25}, {"resistbludgeon", "", 26}, {"resistpike", "", 27}, {"resistshooting", "", 28},
	{"experience", "", 37},
}

// creatureUnset is a units cell that keeps the game's starting value.
const creatureUnset = -1

func creatureHead(r mod.Creature) string { return fmt.Sprintf("%s (%s)", r.Name, r.Key) }

// creaturesRows is the Creatures page: each creature the mod holds with its
// name, its pictures and its figures. A creature comes into a mod from the
// other game's palette, with the other game's set or by hand.
var creaturesRows = pageRows{files: heldFiles(mod.CreaturesFile), save: "editor.creatures.err.save", records: []pageRecords{
	pageOwn("editor.creatures.",
		fieldRow[mod.Data]{key: "explain", word: "help", show: (*pageAt).says},
		fieldRow[mod.Data]{key: "otherset.count", word: "set.count", show: showCreatureSetCount},
		fieldRow[mod.Data]{key: creatureSetKey, word: "set", show: showCreatureSet, press: takeCreatureSet}),
	&recordKind[mod.Creature]{pageKind: pageKind{name: "creature"}, words: "editor.creatures.",
		list:  func(at *fieldAt) *[]mod.Creature { return &at.d.Creatures.Creatures },
		isOff: func(r *mod.Creature) bool { return r.Off },
		head:  func(at *creatureRowAt) string { return creatureHead(*at.r) },
		rows: slices.Concat([]fieldRow[mod.Creature]{
			{key: "key", word: "editor.structures.key.is", off: true, show: func(at *creatureRowAt) shown { return at.data(at.r.Key, fmt.Sprintf(at.label(), at.r.Key)) }},
			{key: "off", word: "isoff", off: true, when: func(r *mod.Creature) bool { return r.Off }, show: (*creatureRowAt).says},
			{key: "name", show: func(at *creatureRowAt) shown { return at.typed(at.r.Name) }, set: func(at *creatureRowAt) error {
				if at.value == "" {
					return wordErr("editor.structures.err.noname")
				}
				at.r.Name = at.value
				at.r.SetField("name")
				return nil
			}},
			{key: "look", show: showCreature},
			{key: "info.look", show: func(at *creatureRowAt) shown {
				pic, err := modPictureRGBA(at.r.InfoPicBytes, bmpPictureRule)
				if err != nil {
					return nil
				}
				return at.look(pic)
			}},
		}, creatureArmsRows(), creatureFigureRows(), []fieldRow[mod.Creature]{{key: "remove", off: true, show: (*creatureRowAt).action, set: removeCreature}})},
}}

// removeCreature takes the creature out with its files. A removal of a
// creature a map places, or of one that moves the number of a creature a map
// places, is asked first.
func removeCreature(at *creatureRowAt) error {
	if err := at.k.question(at.s.creatureRemoveAsk(at.d.Creatures, at.i)); err != nil {
		return err
	}
	files := creatureFiles(*at.r)
	err := removeRecord(at)
	var named []string
	for _, r := range *at.list {
		for _, name := range creatureFiles(r) {
			named = append(named, mod.FoldAddress(name))
		}
	}
	for _, name := range files {
		if err == nil && mod.HeldDraft(name) && !slices.Contains(named, mod.FoldAddress(name)) {
			err = at.k.drop(name)
		}
	}
	return err
}

// creatureFiles are the mod's files creature r is made of: its sheet with the
// outline and the colour tables beside it, its portrait and its sounds.
func creatureFiles(r mod.Creature) []string {
	var out []string
	if r.Sheet != "" {
		out = append(out, r.Sheet)
		palettes := 0
		for _, b := range mod.CreatureSheet.BesideNames(r.Sheet) {
			if b.Role == mod.CompanionPalette {
				if palettes >= len(r.PaletteBytes) {
					break
				}
				palettes++
			}
			out = append(out, b.Path)
		}
	}
	for _, name := range append([]string{r.InfoPicture}, r.Sounds...) {
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// creatureRemoveAsk is the question a removal of creature i of d puts: the
// maps that place it, or a creature after it whose number the removal moves.
// Nil when no map does or when the editor holds no install to number them by.
func (s *mapInspectionEdits) creatureRemoveAsk(d mod.CreatureData, i int) *ui.WorkspaceConfirmation {
	x := s.inspector
	base := x.contextBase()
	if base.units == nil || base.table == nil || base.table.Units == nil {
		return nil
	}
	return s.classRemoveAsk(classRemoval{name: creatureHead(d.Creatures[i]), ordinals: mod.CreatureIDs(d), noun: "creatures",
		keys:  rowKeys(d.Creatures[i:], func(c mod.Creature) string { return c.Key }),
		first: firstFreeCreatureID(base.units, base.table.Units),
		places: func(m *alm.Map, moved map[int]bool) bool {
			return slices.ContainsFunc(m.Units, func(u alm.Unit) bool { return moved[x.creatureClass(u)] })
		}})
}

// creatureClass is the type id of the units row placement u resolves to, else
// the class it names.
func (x *MapInspector) creatureClass(u alm.Unit) int {
	if x.table != nil && x.table.Units != nil {
		if id, ok := mapload.Identify(u, x.table); ok && id.Kind == mapload.UnitCreature {
			if typeID, _, ok := data.UnitKeyPair(x.table.Units.EntryParams(id.Row)); ok {
				return int(typeID)
			}
		}
	}
	return int(u.ClassID)
}

// showCreature is the creature as the map draws it, or why the game cannot
// build its class.
func showCreature(at *creatureRowAt) shown {
	built, err := buildModCreature(0, *at.r, at.r.Name)
	if err != nil {
		return at.line(ui.NoteWarning, at.x.inLanguage(err).Error())
	}
	return at.look(at.s.unitPreview(built.drawn, at.r.Face))
}

// creatureFigureRows are the figures, each a cell of the creature's units
// row; an empty field is the game's starting value.
func creatureFigureRows() []fieldRow[mod.Creature] {
	var out []fieldRow[mod.Creature]
	for _, f := range creatureFigures {
		word := f.word
		if word == "" {
			word = f.key
		}
		out = append(out, fieldRow[mod.Creature]{key: f.key, word: word, help: "editor.creatures.figure.help", show: func(at *creatureRowAt) shown {
			if f.column >= len(at.r.Stats) || at.r.Stats[f.column] == creatureUnset {
				return withBounds(at.typed(""), 0, math.MaxInt32)
			}
			return withBounds(at.number(int64(at.r.Stats[f.column])), 0, math.MaxInt32)
		}, set: func(at *creatureRowAt) error {
			v := int64(creatureUnset)
			if at.value != "" {
				var err error
				if v, err = strconv.ParseInt(at.value, 10, 32); err != nil || v < 0 {
					return wordErr("editor.structures.err.number", at.value, 0, math.MaxInt32)
				}
			}
			stats := slices.Clone(at.r.Stats)
			for len(stats) <= f.column {
				stats = append(stats, creatureUnset)
			}
			stats[f.column] = int32(v)
			at.r.Stats = stats
			at.r.SetField("stats")
			return nil
		}})
	}
	return out
}
