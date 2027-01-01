package mapload

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"againrom/pkg/data"
	"againrom/pkg/namefold"
)

// personKind is the kind of every person and of the row named Human.
const personKind = "human"

// unitKindRow is one kind of creature: the Units row names before the dot that
// belong to it. listed are the rows the editor's unit list puts under head,
// more the rows it leaves among the other creatures.
type unitKindRow struct {
	kind, head   string
	listed, more []string
}

// numbered is each word with each number behind it.
func numbered(words []string, from, to, step int) (out []string) {
	for _, word := range words {
		for n := from; n <= to; n += step {
			out = append(out, word+strconv.Itoa(n))
		}
	}
	return out
}

// unitKinds is the one table of kinds. The heads stand in the order of the
// editor's list.
var unitKinds = []unitKindRow{
	{kind: "catapult", head: "editor.unit.groups.catapults", listed: []string{"Catapult"}, more: []string{"CatapultBase", "MercenaryCatapult"}},
	{kind: "ballista", head: "editor.unit.groups.catapults", listed: []string{"Ballista"}},
	{kind: "goblin", head: "editor.unit.groups.goblins", listed: []string{"Goblin_Pike", "Goblin_Sling"}},
	{kind: "orc", head: "editor.unit.groups.orcs", listed: []string{"Orc_Sword", "Orc_Bow"},
		more: append([]string{"Orc_Shaman", "Orc_ShamanLeader", "MercenaryOrc", "MercenaryOrcBase"}, numbered([]string{"MercenaryOrc"}, 60, 110, 10)...)},
	{kind: "ogre", head: "editor.unit.groups.ogres", listed: []string{"Ogre"}},
	{kind: "troll", head: "editor.unit.groups.ogres", listed: []string{"Troll"},
		more: append([]string{"MercenaryTroll", "MercenaryTrollBase"}, numbered([]string{"MercenaryTroll"}, 70, 110, 10)...)},
	{kind: "bat", head: "editor.unit.groups.bats", listed: []string{"Bat_Sonic"}},
	{kind: "ghost", head: "editor.unit.groups.bats", listed: []string{"Ghost"}},
	{kind: "bee", head: "editor.unit.groups.bats", listed: []string{"Bee"}},
	{kind: "squirrel", head: "editor.unit.groups.squirrels", listed: []string{"Squirrel"}},
	{kind: "caterpillar", head: "editor.unit.groups.squirrels", listed: []string{"Foot_Animated"}},
	{kind: "turtle", head: "editor.unit.groups.squirrels", listed: []string{"Turtle"}},
	{kind: "dragon", head: "editor.unit.groups.dragons", listed: []string{"Dragon"}},
	{kind: "daemon", head: "editor.unit.groups.daemon", listed: []string{"Daemon"}},
	{kind: "wolf", more: []string{"Wolf"}},
	{kind: "spider", more: []string{"Spider"}},
	{kind: "succubus", more: []string{"Succubus"}},
	{kind: "dino", more: []string{"Dino"}},
	{kind: "sheep", more: []string{"Sheep"}},
	{kind: "urd", more: []string{"Urd"}},
	{kind: "root", more: []string{"Root"}},
	{kind: "skeleton", more: []string{"F_Skeleton", "A_Skeleton", "M_Skeleton"}},
	{kind: "zombie", more: []string{"F_Zombie", "A_Zombie"}},
	{kind: "necromancer", more: append([]string{"Necromancer", "GoodNecro", "GoodNecroLeader",
		"Necro_Air", "Necro_Astral", "Necro_Earth", "Necro_Fire", "Necro_Water"},
		numbered([]string{"Necro_Female", "Necro_Male", "Necro_Leader"}, 1, 5, 1)...)},
	{kind: "druid", more: slices.Concat([]string{"Druid", "Druid_Mercenary", "Druid_Preacher", "MercenaryDruidBase"},
		numbered([]string{"Druid_Female", "Druid_Male", "Druid_Leader"}, 2, 5, 1),
		numbered([]string{"MercenaryDruid"}, 60, 110, 10))},
	{kind: personKind, more: []string{"Human"}},
}

// unitKindOf is the kind each row name before the dot belongs to.
var unitKindOf = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, row := range unitKinds {
		for _, name := range slices.Concat(row.listed, row.more) {
			out[name] = row.kind
		}
	}
	return out
})

// CreatureGroup is one heading of the editor's unit list with its rows.
type CreatureGroup struct {
	Word string
	Rows []string
}

// CreatureGroups are the headings of the editor's unit list, in its order.
func CreatureGroups() (out []CreatureGroup) {
	for _, row := range unitKinds {
		if row.head == "" {
			continue
		}
		if n := len(out); n == 0 || out[n-1].Word != row.head {
			out = append(out, CreatureGroup{Word: row.head})
		}
		last := &out[len(out)-1]
		last.Rows = append(last.Rows, row.listed...)
	}
	return out
}

// ModCreature is what scripts call a creature a mod brings: its key, its face
// and its kind.
type ModCreature struct {
	Key, Kind string
	Face      int32
	// Word is the mod's word for the creature, empty when it has none.
	Word string
}

// NewModCreature uses the declared kind, the imported family or the key.
func NewModCreature(key, name, origin, kind string, face int32) ModCreature {
	if kind == "" && origin != "" {
		kind = unitKindOf()[rowFamily(name)]
	}
	if kind == "" {
		kind = key
	}
	return ModCreature{Key: key, Kind: kind, Face: face}
}

func KnownUnitWord(t *Table, field, word string) bool {
	matches := func(kind, typ string) bool {
		return word != "" && (field == "kind" && word == kind || field == "type" && word == typ)
	}
	for family, kind := range unitKindOf() {
		if matches(kind, namefold.Archive(family)) {
			return true
		}
	}
	if t != nil && t.Units != nil {
		for row := 1; row < t.Units.Len(); row++ {
			kind, typ, _ := unitFamily(t, row)
			if matches(kind, typ) {
				return true
			}
		}
	}
	if t != nil && t.Humans != nil {
		for row := 1; row < t.Humans.Len(); row++ {
			if matches(personKind, personType(t, row)) {
				return true
			}
		}
	}
	return false
}

// rowFamily is a Units row name before the dot.
func rowFamily(name string) string {
	family, _, _ := strings.Cut(strings.TrimSpace(name), ".")
	return family
}

// personType is the type scripts read of a person: the name of his Humans row
// in small letters, empty for a row t does not hold.
func personType(t *Table, row int) string {
	if t == nil || t.Humans == nil || row <= 0 || row >= t.Humans.Len() {
		return ""
	}
	return namefold.Archive(strings.TrimSpace(t.Humans.EntryName(row)))
}

// unitFamily is the kind, type and tier of Units row row, nothing for a row t
// does not hold.
func unitFamily(t *Table, row int) (kind, typ string, tier int32) {
	if t == nil || t.Units == nil || row <= 0 || row >= t.Units.Len() {
		return "", "", 0
	}
	if c, ok := t.Mods.Creatures[row]; ok {
		return c.Kind, c.Key, c.Face
	}
	name := strings.TrimSpace(t.Units.EntryName(row))
	family, end, _ := strings.Cut(name, ".")
	tier = 1
	if n, ok, err := data.SignedDecimalPrefix(end); end != "" && ok && err == nil {
		tier = int32(n)
	}
	typ = namefold.Archive(family)
	if known, ok := unitKindOf()[family]; ok {
		return known, typ, tier
	}
	return typ, typ, tier
}
