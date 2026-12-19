package game

import (
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// itemSuit is one "for" choice of an added item row: the suit and the word
// book key of its label.
type itemSuit struct {
	suit int32
	word string
}

// editorTables are the install's tables the map editor's routes read: the
// one value of each kind, held by the install's gameFiles. A table the
// research does not name for a game is empty there.
type editorTables struct {
	// objectKinds are the structure kinds listed in Objects, which their
	// class fields cannot separate from the fixed bridges and floor marks.
	objectKinds []int32
	rosterKinds []int32
	// handoutBuildings are the offer tables of the building choice, in its
	// order.
	handoutBuildings []town.OfferTable
	// heroChoices are the class and sex fields' choices in order: the word
	// the mission table holds and the word book key of its label. Choice 0
	// names no word, so the row leaves that axis open.
	heroChoices map[string][3][2]string
	// itemSuits are the "for" choices of an added row, by choice value less
	// one.
	itemSuits []itemSuit
	// suitsWord is the word the empty "for" choice states; "": the table is
	// not named for the game.
	suitsWord string
}

// suitsNone is the word the "for" line and its refusal give when no choice
// is offered.
func (t editorTables) suitsNone() string {
	if t.suitsWord != "" {
		return t.suitsWord
	}
	return "editor.tables.none"
}

var modHeroChoices = map[string][3][2]string{
	"class": {{"", "editor.mod.anyhero"}, {herokind.Fighter, "editor.message.hero.fighter"}, {herokind.Mage, "editor.message.hero.mage"}},
	"sex":   {{"", "editor.mod.anyhero"}, {herokind.Male, "editor.unit.look.male"}, {herokind.Female, "editor.unit.look.female"}},
}

var firstEditorTables = editorTables{
	// The Magic Symbol (structures.reg ID 27).
	objectKinds:      []int32{27},
	handoutBuildings: []town.OfferTable{town.TavernTable, town.ShopTable, town.SchoolTable},
	heroChoices:      modHeroChoices,
	itemSuits:        []itemSuit{{mod.SuitAny, "editor.items.for.any"}, {mod.SuitFighter, "editor.items.for.fighter"}, {mod.SuitMage, "editor.items.for.mage"}},
}

// secondPlainKinds are the type-4 kinds with no loader branch, no client map
// build branch and no state-15 arm (R2-ENGINE-2156, R2-ASSET-415,
// R2-ENGINE-1695; "plain" is Medium: the bodies read). Left out are the Shop,
// Inn and Pointer ranges, kinds 0x21 and 0x25, the wells 15 and 16, the
// toggles 28, 29, 76 and 77 and the Multiplayer Church 66.
func secondPlainKinds() []int32 {
	special := [][2]int32{{15, 16}, {28, 29}, {0x21, 0x23}, {0x25, 0x25}, {0x42, 0x4d}, {0x5d, 0x5f}, {0x63, 0x65}, {0x69, 0x6b}, {0x6f, 0x71}}
	var out []int32
	for k := int32(1); k <= 255; k++ {
		if !slices.ContainsFunc(special, func(r [2]int32) bool { return k >= r[0] && k <= r[1] }) {
			out = append(out, k)
		}
	}
	return out
}

// No claim names the second game's mod hero words. An item's class limit is
// parameter 15 of its data row (R2-ENGINE-2155), so no "for" choice is
// offered.
var secondEditorTables = editorTables{
	objectKinds:      secondPlainKinds(),
	rosterKinds:      secondPlainKinds(),
	handoutBuildings: []town.OfferTable{town.InnTable},
	heroChoices:      modHeroChoices,
	suitsWord:        "editor.items.for.datarow",
}

// editorTables is the open install's tables.
func (x *MapInspector) editorTables() editorTables {
	return filesOf(x.installGame()).editorTables
}

// isObjectKind reports that structure kind id lists in Objects.
func (t editorTables) isObjectKind(id int32) bool {
	for _, k := range t.objectKinds {
		if k == id {
			return true
		}
	}
	return false
}

// heroWord is the mission table word of key's choice value: the choice
// index, or the word itself.
func (t editorTables) heroWord(key, value string) (string, bool) {
	value = strings.TrimSpace(value)
	for i, c := range t.heroChoices[key] {
		if value == strconv.Itoa(i) || value != "" && value == c[0] {
			return c[0], true
		}
	}
	return "", false
}
