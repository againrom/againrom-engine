package game

import (
	"fmt"
	"math"
	"slices"
	"strconv"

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
// other game's palette or by hand; the page adds none.
var creaturesRows = pageRows{files: heldFiles(mod.CreaturesFile), save: "editor.creatures.err.save", records: []pageRecords{
	pageOwn("editor.creatures.", fieldRow[mod.Data]{key: "explain", word: "help", show: (*pageAt).says}),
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
		}, creatureFigureRows())},
}}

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
				return at.typed("")
			}
			return at.number(int64(at.r.Stats[f.column]))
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
