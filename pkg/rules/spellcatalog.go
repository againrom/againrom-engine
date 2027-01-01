package rules

import (
	"fmt"
	"slices"
	"strings"
)

// The spell catalog: one name per spell, each game's profile as data
// (MAGIC-SPELL-001, R2-ENGINE-019, DAT-NAMES-016, AI-SPELLIDENT-286,
// MAGIC-ICON-024, R2-ENGINE-444, SHOP-CONSUME-073, R2-ENGINE-024).

// BookTarget is a book cell's target predicate (AI-1306): zero derives from
// the spell's rule row.
type BookTarget uint8

const (
	BookTargetRule BookTarget = iota
	BookTargetPoint
	BookTargetUnit
	// BookTargetHostileUnit is a unit target that is hostile-only, AI-1411.
	BookTargetHostileUnit
)

// GameSpell is one row of a game's profile; Slot counts from 1, 0 is none.
type GameSpell struct {
	Name         string
	Slot         uint8
	Book, Scroll bool
	Arm          uint16
	BookTarget   BookTarget
	// ScrollUnit: a scroll of the spell wants a unit (AI-1625, R2-ENGINE-7424).
	ScrollUnit bool
}

const (
	SpellArmNone   uint16 = 0xffff
	SpellArmSummon uint16 = 0xfffe
)

// SpellIDs is the first game's spell count.
const SpellIDs = len(firstGameSpells)

var firstGameSpells = [...]GameSpell{
	{Name: "Fire_Arrow", Slot: 1, Scroll: true, Arm: 1, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Fire_Ball", Slot: 2, Book: true, Scroll: true, Arm: 2, BookTarget: BookTargetPoint},
	{Name: "Wall_of_Fire", Slot: 3, Book: true, Scroll: true, Arm: 3, BookTarget: BookTargetPoint},
	{Name: "Fire_Sacrifice", Slot: 4, Book: true, Scroll: true, Arm: 4, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Protection_from_Fire", Slot: 5, Book: true, Scroll: true, Arm: 5, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Heal", Slot: 13, Scroll: true, Arm: 6, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Freezing_Cloud", Slot: 14, Book: true, Scroll: true, Arm: 7, BookTarget: BookTargetPoint},
	{Name: "Poison_Cloud", Slot: 15, Book: true, Scroll: true, Arm: 8, BookTarget: BookTargetPoint},
	{Name: "Acid_Stream", Slot: 16, Book: true, Scroll: true, Arm: 9, BookTarget: BookTargetPoint},
	{Name: "Protection_from_Water", Slot: 17, Book: true, Scroll: true, Arm: 10, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Drain_Life", Scroll: true, Arm: 11, ScrollUnit: true},
	{Name: "Light", Slot: 12, Scroll: true, Arm: 12, BookTarget: BookTargetPoint},
	{Name: "Lightning", Slot: 11, Book: true, Scroll: true, Arm: 13, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Prismatic_Spray", Slot: 10, Book: true, Scroll: true, Arm: 14, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Invisibility", Slot: 9, Book: true, Scroll: true, Arm: 15, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Protection_from_Air", Slot: 8, Book: true, Scroll: true, Arm: 16, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Darkness", Scroll: true, Arm: 17},
	{Name: "Shield", Slot: 24, Scroll: true, Arm: 18, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Wall_of_Earth", Slot: 23, Book: true, Scroll: true, Arm: 19, BookTarget: BookTargetPoint},
	{Name: "Stone_Curse", Slot: 22, Book: true, Scroll: true, Arm: 20, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Meteor_Storm", Slot: 21, Book: true, Scroll: true, Arm: 21, BookTarget: BookTargetPoint},
	{Name: "Protection_from_Earth", Slot: 20, Book: true, Scroll: true, Arm: 22, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Bless", Slot: 6, Book: true, Scroll: true, Arm: 23, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Haste", Slot: 7, Book: true, Scroll: true, Arm: 24, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Control_Spirit", Slot: 18, Book: true, Scroll: true, Arm: 25, BookTarget: BookTargetPoint, ScrollUnit: true},
	{Name: "Teleport", Slot: 19, Book: true, Scroll: true, Arm: 26, BookTarget: BookTargetPoint},
	{Name: "Curse", Scroll: true, Arm: 27, ScrollUnit: true},
	{Name: "Slow", Arm: 28, ScrollUnit: true},
}

var secondGameSpells = [...]GameSpell{
	{Name: "Fire_Arrow", Slot: 1, Scroll: true, Arm: 1, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Fire_Ball", Slot: 2, Book: true, Scroll: true, Arm: 2, BookTarget: BookTargetPoint},
	{Name: "Wall_of_Fire", Slot: 3, Book: true, Scroll: true, Arm: 3, BookTarget: BookTargetPoint},
	{Name: "Protection_from_Fire", Slot: 4, Book: true, Scroll: true, Arm: 5, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Ice_Missile", Slot: 13, Book: true, Scroll: true, Arm: SpellArmNone, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Poison_Cloud", Slot: 14, Scroll: true, Arm: 8, BookTarget: BookTargetPoint},
	{Name: "Blizzard", Slot: 15, Book: true, Scroll: true, Arm: 21, BookTarget: BookTargetPoint},
	{Name: "Protection_from_Water", Slot: 16, Book: true, Scroll: true, Arm: 10, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Acid_Stream", Book: true, Scroll: true, Arm: 9, BookTarget: BookTargetPoint},
	{Name: "Lightning", Slot: 12, Book: true, Scroll: true, Arm: 13, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Prismatic_Spray", Slot: 11, Scroll: true, Arm: 14, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Invisibility", Slot: 10, Scroll: true, Arm: 15, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Protection_from_Air", Slot: 9, Book: true, Scroll: true, Arm: 16, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Darkness", Book: true, Scroll: true, Arm: 17, BookTarget: BookTargetPoint},
	{Name: "Light", Book: true, Scroll: true, Arm: 12, BookTarget: BookTargetPoint},
	{Name: "Diamond_Dust", Slot: 24, Book: true, Scroll: true, Arm: SpellArmNone, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Wall_of_Earth", Slot: 23, Scroll: true, Arm: 19, BookTarget: BookTargetPoint},
	{Name: "Stone_Curse", Slot: 22, Scroll: true, Arm: 20, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Protection_from_Earth", Slot: 21, Book: true, Scroll: true, Arm: 22, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Bless", Slot: 6, Book: true, Scroll: true, Arm: 23, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Haste", Slot: 7, Book: true, Scroll: true, Arm: 24, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Control_Spirit", Slot: 18, Book: true, Scroll: true, Arm: 25, BookTarget: BookTargetPoint},
	{Name: "Teleport", Slot: 19, Book: true, Scroll: true, Arm: 26, BookTarget: BookTargetPoint},
	{Name: "Heal", Slot: 5, Book: true, Scroll: true, Arm: 6, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Summon", Slot: 17, Book: true, Scroll: true, Arm: SpellArmSummon, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Drain_Life", Slot: 8, Book: true, Scroll: true, Arm: 11, BookTarget: BookTargetHostileUnit, ScrollUnit: true},
	{Name: "Shield", Slot: 20, Scroll: true, Arm: 18, BookTarget: BookTargetUnit, ScrollUnit: true},
	{Name: "Curse", Arm: 27, ScrollUnit: true},
	{Name: "Slow", Arm: 28, ScrollUnit: true},
}

var spellProfiles = [...][]GameSpell{SpellGameFirst: firstGameSpells[:], SpellGameSecond: secondGameSpells[:]}

// broughtSpells are the spells of the other game a mod may bring into a game,
// each under a number of its own past the game's: the first takes the number
// after the profile's last. The numbers stand in saves and scripts, so a name
// keeps its place here. A known-spell mask holds the numbers below
// SpellNumberLimit; Summon and Meteor Storm find none left.
var broughtSpells = [...][]string{
	SpellGameFirst:  {"Ice_Missile", "Blizzard", "Diamond_Dust"},
	SpellGameSecond: {"Fire_Sacrifice", "Freezing_Cloud"},
}

// SpellNumberLimit bounds every spell number: a known-spell mask has 32 bits.
const SpellNumberLimit = 32

// otherSpellGame is the game a spell brought into g comes from.
func otherSpellGame(g SpellGame) SpellGame {
	if g == SpellGameFirst {
		return SpellGameSecond
	}
	return SpellGameFirst
}

// broughtSpell is the row of spell number id a mod brings into g, as its own
// game's profile states it, without a book position; own is its number there.
func broughtSpell(g SpellGame, id int) (row GameSpell, own int, ok bool) {
	i := id - len(SpellProfile(g)) - 1
	if int(g) >= len(broughtSpells) || i < 0 || i >= len(broughtSpells[g]) {
		return GameSpell{}, 0, false
	}
	from := otherSpellGame(g)
	own, ok = SpellNumber(from, broughtSpells[g][i])
	row, _ = GameSpellOf(from, own)
	row.Slot, row.Book, row.Scroll = 0, true, true
	return row, own, ok
}

// BroughtSpellNumber is the number game g gives a spell only the other game
// has when a mod brings it, false for a name of g or one no number is left for.
func BroughtSpellNumber(g SpellGame, name string) (int, bool) {
	if int(g) >= len(broughtSpells) {
		return 0, false
	}
	i := slices.Index(broughtSpells[g], SpellKey(name))
	return len(SpellProfile(g)) + i + 1, i >= 0
}

// SpellBrought reports a number of g a mod's brought spell takes.
func SpellBrought(g SpellGame, id int) bool {
	_, _, ok := broughtSpell(g, id)
	return ok
}

// CastPicture is the projectile picture of spell number id's cast object;
// the picture after it is its burst (MAGIC-CASTSPAWN-033).
func CastPicture(id int) int { return 2*id + 8 }

// broughtPicture is the game and the picture a brought spell's picture of g is
// driven as: the one the spell has in its own game.
func broughtPicture(g SpellGame, picture int32) (SpellGame, int32, bool) {
	id := (int(picture) - CastPicture(0)) / 2
	_, own, ok := broughtSpell(g, id)
	if !ok {
		return g, picture, false
	}
	return otherSpellGame(g), int32(CastPicture(own)) + picture%2, true
}

// PictureOrigin is the game and picture whose drawing rules picture of g
// takes: itself, or for a brought spell's the one of its own game.
func PictureOrigin(g SpellGame, picture int32) (SpellGame, int32) {
	g, picture, _ = broughtPicture(g, picture)
	return g, picture
}

// SpellProfile is game's profile, row n-1 being spell number n.
func SpellProfile(g SpellGame) []GameSpell {
	if int(g) >= len(spellProfiles) {
		return nil
	}
	return spellProfiles[g]
}

// GameSpellOf is the row of spell number id in game's profile, or of a spell
// a mod brings under it.
func GameSpellOf(g SpellGame, id int) (GameSpell, bool) {
	p := SpellProfile(g)
	if id < 1 || id > len(p) {
		row, _, ok := broughtSpell(g, id)
		return row, ok
	}
	return p[id-1], true
}

// SpellCatalog is every catalog name once.
func SpellCatalog() []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range spellProfiles {
		for _, s := range p {
			if !seen[s.Name] {
				seen[s.Name] = true
				out = append(out, s.Name)
			}
		}
	}
	return out
}

// ScriptSpell answers for a spell a script casts by its catalog name. atUnit
// says it needs a unit as its target. A spell that is an act of the mage at his
// book is an error.
func ScriptSpell(name string) (atUnit bool, err error) {
	switch name {
	case "Teleport":
		return false, fmt.Errorf("%s does nothing without a mage at his book", name)
	case "Control_Spirit", "Summon":
		return false, fmt.Errorf("%s does nothing without a mage at his book; spawn_unit puts units on the map", name)
	case "Fire_Sacrifice":
		return false, fmt.Errorf("%s spends its caster, so no script casts it", name)
	}
	for _, p := range spellProfiles {
		for _, s := range p {
			if s.Name == name {
				return s.ScrollUnit, nil
			}
		}
	}
	return false, fmt.Errorf("unknown spell %q", name)
}

// SpellKey is the catalog form of a name: "_" for a space.
func SpellKey(name string) string { return strings.ReplaceAll(name, " ", "_") }

// SpellNumber is the number game gives name.
func SpellNumber(g SpellGame, name string) (int, bool) {
	key := SpellKey(name)
	for i, s := range SpellProfile(g) {
		if s.Name == key {
			return i + 1, true
		}
	}
	return 0, false
}

// SpellBookRows is game's book order by spell number.
func SpellBookRows(g SpellGame) []uint16 { return GameProfile(g).BookRows() }

// SpellShopBook reports that a shop of game sells the book of spell id.
func SpellShopBook(g SpellGame, id int) bool { return GameProfile(g).ShopBook(id) }

// SpellShopScroll reports that a shop of game sells the scroll of spell id.
func SpellShopScroll(g SpellGame, id int) bool { return GameProfile(g).ShopScroll(id) }

// SpellBookMax is the most spells the SAV book holds; a spell past it has no
// book position.
const SpellBookMax = 28

// SpellGameProfile is a game's profile and its book's number of positions.
type SpellGameProfile struct {
	Spells   []GameSpell
	BookSize int
}

// GameProfile is game's own profile; its book is the positions from 1 that
// hold a spell, the positions the book draws.
func GameProfile(g SpellGame) SpellGameProfile {
	p := SpellGameProfile{Spells: SpellProfile(g)}
	for p.BookSize < SpellBookMax && slices.ContainsFunc(p.Spells, func(s GameSpell) bool { return int(s.Slot) == p.BookSize+1 }) {
		p.BookSize++
	}
	return p
}

// WithBrought is game g's profile p with the spells names of the other game
// under their numbers, each sold in the shops and without a book position; a
// number none of names takes holds a nameless row.
func (p SpellGameProfile) WithBrought(g SpellGame, names []string) SpellGameProfile {
	p.Spells = slices.Clone(p.Spells)
	for _, name := range names {
		n, ok := BroughtSpellNumber(g, name)
		if !ok {
			continue
		}
		for len(p.Spells) < n {
			p.Spells = append(p.Spells, GameSpell{Arm: SpellArmNone})
		}
		p.Spells[n-1], _ = GameSpellOf(g, n)
	}
	return p
}

// PlaceBrought gives each brought spell of p that is on and has no position
// the first empty one, and the book a new one past its last where none is
// empty, up to SpellBookPositions. own is the number of the game's own spells.
func (p SpellGameProfile) PlaceBrought(own int) SpellGameProfile {
	p.Spells = slices.Clone(p.Spells)
	for i := own; i < len(p.Spells); i++ {
		s := &p.Spells[i]
		if s.Slot != 0 || !s.Book {
			continue
		}
		at := slices.Index(p.BookRows(), 0) + 1
		if at == 0 && p.BookSize < SpellBookPositions() {
			p.BookSize++
			at = p.BookSize
		}
		s.Slot = uint8(at)
	}
	return p
}

// SpellBookPositions is the most book positions a mod may give any game: the
// SAV book's slots. A wider save format is what may lift it.
func SpellBookPositions() int {
	return SpellBookMax
}

// BookRows is the spell number at each book position, 0 at an empty one.
func (p SpellGameProfile) BookRows() []uint16 {
	out := make([]uint16, p.BookSize)
	for i, s := range p.Spells {
		if s.Slot != 0 && int(s.Slot) <= p.BookSize {
			out[s.Slot-1] = uint16(i + 1)
		}
	}
	return out
}

// ShopBook reports that a shop sells the book of spell id.
func (p SpellGameProfile) ShopBook(id int) bool {
	return id >= 1 && id <= len(p.Spells) && p.Spells[id-1].Book
}

// ShopScroll reports that a shop sells the scroll of spell id.
func (p SpellGameProfile) ShopScroll(id int) bool {
	return id >= 1 && id <= len(p.Spells) && p.Spells[id-1].Scroll
}

// SpellEdit is a mod's switch and book position of one spell by catalog
// name; On is an explicit on, Position 0 keeps the profile's.
type SpellEdit struct {
	Name     string
	Off, On  bool
	Position int
}

// SpellEditError is the edit Edited refuses; Edit -1 is the book size.
type SpellEditError struct {
	Edit int
	Msg  string
}

func (e *SpellEditError) Error() string { return e.Msg }

// Edited is p with size book positions (0 keeps p's) and edits applied. An
// off spell, or one whose position falls past the size, leaves the book and
// the shops' books and scrolls; its arm and number stay. A spell p's book
// draws no cell for may take a position, its cell drawn empty until it has a
// picture; an explicit on alone needs a cell.
func (p SpellGameProfile) Edited(size int, edits []SpellEdit) (SpellGameProfile, error) {
	if size == 0 {
		size = p.BookSize
	}
	if size < 1 || size > SpellBookPositions() {
		return p, &SpellEditError{-1, fmt.Sprintf("book_size is %d, outside 1..%d", size, SpellBookPositions())}
	}
	out := SpellGameProfile{Spells: slices.Clone(p.Spells), BookSize: size}
	moved, off, asked := map[int]int{}, map[int]bool{}, map[int]int{}
	for k, e := range edits {
		i := slices.IndexFunc(out.Spells, func(s GameSpell) bool { return s.Name == SpellKey(e.Name) })
		_, hasPosition := moved[i]
		bad := func(format string, args ...any) (SpellGameProfile, error) {
			return p, &SpellEditError{k, fmt.Sprintf(format, args...)}
		}
		switch {
		case i < 0:
			return bad("%s is not a spell of this game's catalog", e.Name)
		case e.Off && (e.Position != 0 || hasPosition), e.Position != 0 && off[i]:
			return bad("%s is off, so book_position does not apply to it", e.Name)
		case e.Position < 0 || e.Position > size:
			return bad("book_position of %s is %d, outside 1..%d", e.Name, e.Position, size)
		}
		if e.On && e.Position == 0 {
			asked[k] = i
		}
		s := &out.Spells[i]
		if e.Off {
			s.Slot, s.Book, s.Scroll, off[i] = 0, false, false, true
		}
		if e.Position != 0 {
			s.Slot, moved[i] = uint8(e.Position), k
		}
	}
	// An explicit on is tested against the cell the edits leave.
	for k, e := range edits {
		i, ok := asked[k]
		switch {
		case !ok || movedAt(moved, i):
		case p.Spells[i].Slot == 0:
			return p, &SpellEditError{k, fmt.Sprintf("%s has no place in this game's book, so it is on only with a book_position", e.Name)}
		case int(p.Spells[i].Slot) > size:
			return p, &SpellEditError{k, fmt.Sprintf("%s is on, but its book position %d is past book_size %d", e.Name, p.Spells[i].Slot, size)}
		}
	}
	held := map[uint8]int{}
	for i := range out.Spells {
		s := &out.Spells[i]
		if int(s.Slot) > size {
			s.Slot, s.Book, s.Scroll = 0, false, false
		}
		if s.Slot == 0 {
			continue
		}
		if j, dup := held[s.Slot]; dup {
			k, ok := moved[i]
			if !ok {
				k = moved[j]
			}
			return p, &SpellEditError{k, fmt.Sprintf("book_position %d holds both %s and %s", s.Slot, out.Spells[j].Name, s.Name)}
		}
		held[s.Slot] = i
	}
	return out, nil
}

func movedAt(m map[int]int, k int) bool {
	_, ok := m[k]
	return ok
}

// SpellArm is the arm spell id runs in game.
func SpellArm(g SpellGame, id int) uint16 {
	if s, ok := GameSpellOf(g, id); ok {
		return s.Arm
	}
	return SpellArmNone
}

// SpellScrollUnit reports whether a scroll of spell id wants a unit in game.
func SpellScrollUnit(g SpellGame, id int) bool {
	s, ok := GameSpellOf(g, id)
	return ok && s.ScrollUnit
}

// SpellBookTarget is spell id's book target predicate in game.
func SpellBookTarget(g SpellGame, id int) BookTarget {
	if s, ok := GameSpellOf(g, id); ok {
		return s.BookTarget
	}
	return BookTargetRule
}
