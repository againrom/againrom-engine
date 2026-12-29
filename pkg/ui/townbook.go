package ui

import (
	"image"

	"againrom/pkg/render/text"
)

type TownBook struct {
	Book         bool
	Spells       []SpellEntry
	SpellCatalog bool
	// BookPage is the open book's page; TownBookPages says how many it has.
	BookPage int
}

// The picture and its cells may move within a fixed page-turn area.
type TownBookView struct {
	TownBook
	Bar, Hit image.Rectangle
	Art      *BottomHUDArt
	Font     *text.Font
	Tip      DollTip
}

func (v TownBookView) draw(dst *image.RGBA) {
	if !v.Book {
		return
	}
	art, bar := (*BottomHUDArt)(nil), v.Bar
	if v.Art != nil && v.SpellCatalog {
		art, bar = v.Art, image.Rect(0, 0, bookBarW, bookBarH)
	}
	book := composeSpellBar(art, v.Font, v.Spells[v.first():], 0, bar, bookColumns, 0)
	drawPicture(dst, book, v.Bar.Min, dst.Bounds(), pictureOver)
}

func TownBookPages(n int) int {
	return (bookColumnsOf(n) + bookColumns - 1) / bookColumns
}

func (v TownBook) first() int {
	page := min(max(v.BookPage, 0), TownBookPages(len(v.Spells))-1)
	return min(page*bookColumns*bookRows, len(v.Spells))
}

func (v TownBookView) entryAt(p image.Point) (SpellEntry, int, bool) {
	if !v.Book {
		return SpellEntry{}, 0, false
	}
	i, ok := spellCellAt(v.Bar, bookColumns, p)
	i += v.first()
	if !ok || i >= len(v.Spells) {
		return SpellEntry{}, 0, false
	}
	return v.Spells[i], i, true
}

func (v TownBookView) covers(p image.Point) bool {
	return v.Book && p.In(v.Hit)
}

func (v TownBookView) pageAt(p image.Point) (int, bool) {
	if !v.covers(p) {
		return 0, false
	}
	if _, i, ok := v.entryAt(p); ok {
		return i, true
	}
	return -1, true
}

// A spell without a hint still masks the item beneath it.
func (v TownBookView) hintAt(p image.Point) ([]string, bool) {
	e, _, hit := v.entryAt(p)
	if !hit || e.Unavailable {
		return nil, hit
	}
	if len(e.Info) > 0 {
		return e.Info, true
	}
	if e.Name != "" {
		return []string{e.Name}, true
	}
	return nil, true
}

func townPaneKey(mode, book bool) (CharacterPaneCorner, bool) {
	if mode {
		return CharacterPaneMode, true
	}
	return CharacterPaneBook, book
}
