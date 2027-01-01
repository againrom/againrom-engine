package rules

import "errors"

// UnitField is a number of a unit that a script reads by name.
type UnitField uint8

const (
	UnitMaxMana UnitField = iota
	UnitTier
	UnitOwner
	UnitHired
	UnitSummoned
	UnitFlying
	UnitX
	UnitY
	UnitDefence
	UnitArmor
	UnitSpeed
	UnitSight
	UnitMage
	UnitExperience
)

// StatWords are the words of the four statistics, in the hero's order.
var StatWords = [4]string{"body", "reaction", "mind", "spirit"}

// SkillWords are the words of skill slots 1 to 5: the fighter's word and the
// mage's word name the same slot.
var SkillWords = [5][2]string{{"blade", "fire"}, {"axe", "water"}, {"bludgeon", "air"}, {"pike", "earth"}, {"shooting", "astral"}}

// Rating is a statistic or a skill. Name is a shown name, which only a window
// has; Price is what the school asks for the next level of a skill.
type Rating struct {
	ID, Name            string
	Value, Limit, Price int32
}

// Ratings are a hero's statistics and skills. Known is false for a unit that
// has none.
type Ratings struct {
	Stats  [4]Rating
	Skills [5]Rating
	Known  bool
}

// UnitEffect is a spell or a potion at work on a unit.
type UnitEffect struct {
	Word    string
	Seconds int32
}

// ItemRef names a table item by Word, otherwise a unit item by zero-based
// At or by a worn place or pack Cell counted from one.
type ItemRef struct {
	Word   string
	Unit   uint32
	Worn   bool
	At     int
	Cell   int
	Change Enchantment
}

type Enchantment struct {
	Effect, Replace uint8
	Amount          int64
}

type EnchantChoice struct {
	ItemChoice
	Value, Minimum, Limit int64
}

// ItemFacts are what an item states by itself. Place is the worn place, 0 in
// the pack; Cell is the pack cell from 1, 0 on the body.
type ItemFacts struct {
	Count, Price                                       int64
	Place, Cell                                        int32
	Weight, Capacity, Free                             int64
	DamageMin, DamageMax, ToHit, Defence, Armor, Range int64
	Slot, Wearer                                       string
}

// ItemChoice is a table word. Place is the scale index or the reference
// code of a mod row. Installed rows use the editor caption of Word.
type ItemChoice struct {
	Axis, Word string
	Place      int
}

// ItemCatalogue reads the loaded tables. The lists belong to the catalogue.
type ItemCatalogue interface {
	EffectKind(word string) uint8
	FindItem(name, tier, material string) string
	KnownChoice(axis, word string) bool
	MissingPair(word string) (missing, bare bool)
	ItemList(axis, filter, tier string) ([]ItemChoice, error)
}

// BookSpell is what scripts read of a spell of a unit's book.
type BookSpell struct {
	Word                       string
	Cost, School, Level, Range int32
}

// HeroRatings is what scripts read of a hero, in an event and in a window: his
// statistics with the limits they have now, and the levels of skill slots 1
// to 5.
func (r Rules) HeroRatings(mage bool, values, limits [4]int32, levels [6]int32) Ratings {
	out, class := Ratings{Known: true}, 0
	if mage {
		class = 1
	}
	for i := range out.Stats {
		out.Stats[i] = Rating{ID: StatWords[i], Value: values[i], Limit: limits[i]}
	}
	for i := range out.Skills {
		level := levels[i+1]
		out.Skills[i] = Rating{ID: SkillWords[i][class], Value: level, Limit: r.SkillCap(), Price: SchoolAsks(level)}
	}
	return out
}

// ItemEffect is what an item does. A range and a spell are Text, any other
// value is Number.
type ItemEffect struct {
	Kind       uint8
	Word, Text string
	Number     int64
}

// UnitName names a kind of unit: a row of the tables, or a type with its tier.
type UnitName struct {
	Name   string
	Tier   int32
	Tiered bool
}

// UnitOwnerChoice is the player a new unit gets, the hostile side when none is
// named.
type UnitOwnerChoice struct {
	Player int64
	Named  bool
}

// CellAsk asks about the cell (X, Y) for the size and the way of moving of a
// standing unit, of a named kind of unit, or of a walker of one cell.
type CellAsk struct {
	X, Y     int32
	Name     UnitName
	Unit     uint32
	Standing bool
}

// CellState is what a cell is to a unit. Hidden says the player does not see
// it now, so the rest is not told.
type CellState struct{ Passable, Free, Hidden bool }

// UnitsNearest is the most units one question by place answers with.
const UnitsNearest = 64

// NearWhat is what the units asked for stand near.
type NearWhat uint8

const (
	NearNothing NearWhat = iota
	NearUnit
	NearCell
)

// UnitsAsk asks for the units within Reach cells of Unit, himself left out, or
// of the cell (X, Y), or for all of them. Owned asks for those of one player.
type UnitsAsk struct {
	From  NearWhat
	Unit  uint32
	X, Y  int32
	Reach uint8
	Owned bool
	Owner int64
}

// Player is a player of the map by his number, which a unit has as its owner.
// Units are his living units on the map, UnitsUntold where that is hidden.
type Player struct {
	ID             uint32
	Human, Playing bool
	Units          int32
}

const UnitsUntold int32 = -1

// Relation is how one player treats another, by its two bits in the World.
type Relation uint8

const (
	RelationNeutral Relation = iota
	RelationHostile
	RelationAlly
)

// ErrNoMap answers a question about a map where there is none.
var ErrNoMap = errors.New("there is no map here")

// UnitSource answers for the units a script reads, field by field, so that
// nothing is made before it is read. A list it gives belongs to the caller.
type UnitSource interface {
	// Open starts the picture one run of a function reads: every unit as it is
	// now, whatever the run changes. Close ends it.
	Open() UnitSource
	Close()
	Live(id uint32, field int32) (int32, bool)

	Unit(id uint32) (Unit, bool)
	Number(id uint32, field UnitField) int64
	// Family is the unit's kind and type, empty where he has none.
	Family(id uint32) (kind, typ string)
	Ratings(id uint32) Ratings
	Effects(id uint32) []UnitEffect

	Catalogue() ItemCatalogue
	Items(id uint32, worn bool) int
	Item(ref ItemRef) ItemFacts
	ItemWord(ref ItemRef) string
	ItemKind(ref ItemRef) (kind string, twoHanded bool)
	EnchantChoices(ref ItemRef, replace uint8) []EnchantChoice
	ItemEffects(ref ItemRef) []ItemEffect
	// CountItem is how many things called word a unit wears and carries. It is
	// false for a word that names no item.
	CountItem(id uint32, word string) (int64, bool)
	// HasRoom reports that a unit's pack takes one more thing called word;
	// known is false for a word that names no item.
	HasRoom(id uint32, word string) (fits, known bool)
	// Cell is a cell as it is now, with the units made by the run itself.
	Cell(CellAsk) (CellState, error)
	// UnitsNear are the ids of the living units on the map that fit the ask, at
	// most UnitsNearest: the nearest first, those of one distance by id. The
	// units the run itself made are among them. An error is a number no player
	// has.
	UnitsNear(UnitsAsk) ([]uint32, error)
	// Players are the players the map has, by number, and Relation is how from
	// treats to; an error is a number no player has.
	Players() ([]Player, error)
	Relation(from, to int64) (Relation, error)
}
