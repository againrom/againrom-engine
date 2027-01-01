package game

import (
	"fmt"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// offerTableRow is what differs between the offer tables the one offer
// editor (townOffer and putOffer) serves: its fields, their
// order and its page keys. A new offer table is a row of offerTableRows, not
// a branch of the editor. A table without a row (a building's) is the zero
// row: a chapter, a mission and no further field. Every row names every
// field.
type offerTableRow struct {
	Table town.OfferTable
	// Prefix is the key prefix of the table's rows on the Towns page, Of
	// the kind the rows belong to there, Parts the numbers of a row's id.
	Prefix, Of string
	Parts      int
	// ID are the fields of an offer key the numbers of a row id fill.
	ID func(k *town.OfferKey) []*int
	// Name is the page name of an offer's fields.
	Name func(k town.OfferKey) string
	// Ordered rows hold their order in the key and have the more field.
	Ordered bool
	// Quest rows carry the tavern quest's payment and may leave
	// their town to the game's default.
	Quest bool
	// Topics rows are keyed by character and topic, state the stages they
	// sound in as a list, have a kind, and always have a talk text.
	Topics bool
	// Hires rows state the terms of a hire and stand in the page's Hires list,
	// with fields of their own.
	Hires bool
	// FromWord is the word of the from field's exact choice.
	FromWord string
	// Heads, Shares and Cells are the table of the town's talks; Title the
	// word of an offer's heading.
	Heads  []string
	Shares []int
	Cells  func(s *mapInspectionEdits, d *editorModDocument, book *townBook, r town.OfferRow, off bool) []string
	Title  func(s *mapInspectionEdits, who string, r town.OfferRow) string
}

// offerTableRows are the offer tables the editor serves, in page order.
var offerTableRows = []offerTableRow{{
	Table: town.TavernTable, Prefix: "offer", Of: "town", Parts: 3,
	ID: func(k *town.OfferKey) []*int { return []*int{&k.Town, &k.Chapter, &k.NPC} },
	Name: func(k town.OfferKey) string {
		if k.Order != 0 {
			return fmt.Sprintf("offer.%d.%d.%d+%d.", k.Town, k.Chapter, k.NPC, k.Order)
		}
		return fmt.Sprintf("offer.%d.%d.%d.", k.Town, k.Chapter, k.NPC)
	},
	Ordered: true, Quest: true, Topics: false, Hires: false, FromWord: "editor.handout.from.one",
	Heads:  []string{"editor.towns.head.chapter", "editor.towns.head.character", "editor.towns.head.gives", "editor.towns.head.sounds"},
	Shares: []int{7, 25, 40, 28},
	Cells: func(s *mapInspectionEdits, d *editorModDocument, book *townBook, r town.OfferRow, off bool) []string {
		x := s.inspector
		sounds := x.word("editor.towns.sounds.every")
		if r.Once {
			sounds = x.word("editor.towns.sounds.once")
		}
		if offerTownDefault(d, book.offerTable(), r) {
			sounds += ", " + x.word("editor.towns.offer.default")
		}
		return []string{strconv.Itoa(r.Chapter()), s.characterLabel(r.NPC), s.missionLabel(d, r.Topic), sounds}
	},
	Title: func(s *mapInspectionEdits, who string, r town.OfferRow) string {
		return fmt.Sprintf(s.inspector.word("editor.towns.offer.title"), who, r.Chapter())
	},
}, {
	Table: town.InnTable, Prefix: "inn", Of: "", Parts: 2,
	ID:      func(k *town.OfferKey) []*int { return []*int{&k.Topic, &k.NPC} },
	Name:    func(k town.OfferKey) string { return fmt.Sprintf("inn.%d.%d.", k.Topic, k.NPC) },
	Ordered: false, Quest: false, Topics: true, Hires: false, FromWord: "editor.handout.from.list",
	Heads:  []string{"editor.towns.head.character", "editor.towns.head.topic"},
	Shares: []int{45, 55},
	Cells: func(s *mapInspectionEdits, _ *editorModDocument, _ *townBook, r town.OfferRow, _ bool) []string {
		return []string{s.characterLabel(r.NPC), strconv.Itoa(r.Topic)}
	},
	Title: func(s *mapInspectionEdits, who string, r town.OfferRow) string {
		return fmt.Sprintf(s.inspector.word("editor.towns.offer.title.inn"), who, r.Topic)
	},
}, {
	Table: town.HireTable, Prefix: "hire", Of: "", Parts: 1,
	ID: func(k *town.OfferKey) []*int { return []*int{&k.NPC} },
	Name: func(k town.OfferKey) string {
		if k.Chapter != 0 {
			return fmt.Sprintf("hire.%d+%d.", k.NPC, k.Chapter)
		}
		return fmt.Sprintf("hire.%d.", k.NPC)
	},
	Ordered: false, Quest: false, Topics: false, Hires: true, FromWord: "",
	Heads:  []string{"editor.towns.hire.head.who", "editor.towns.hire.head.from", "editor.towns.hire.head.price"},
	Shares: []int{50, 20, 30},
	Cells: func(s *mapInspectionEdits, d *editorModDocument, _ *townBook, r town.OfferRow, _ bool) []string {
		x := s.inspector
		from, price := x.word("editor.towns.hire.start"), x.word("editor.towns.hire.unstated")
		if r.From != 0 {
			from = strconv.Itoa(r.From)
		}
		if text, ok := mod.OfferValue(town.HireTable, "price", r); ok {
			price = strings.Trim(text, `"`)
		}
		return []string{s.hireLabel(d, r.Hire), from, price}
	},
	Title: func(s *mapInspectionEdits, who string, _ town.OfferRow) string {
		return fmt.Sprintf(s.inspector.word("editor.towns.hire.title"), who)
	},
}}

// offerRowOf is the row of table t, the zero row for a table without one.
func offerRowOf(t town.OfferTable) offerTableRow {
	for _, r := range offerTableRows {
		if r.Table == t {
			return r
		}
	}
	return offerTableRow{FromWord: "editor.handout.from.one", Name: offerTableRows[0].Name}
}

// offerQuestTable is the table whose rows carry the quest values.
var offerQuestTable = func() town.OfferTable {
	for _, r := range offerTableRows {
		if r.Quest {
			return r.Table
		}
	}
	return ""
}()
