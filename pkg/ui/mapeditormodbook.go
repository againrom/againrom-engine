package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
)

// InspectionBook is a spell book a page of W shows under its grid, drawn by
// the game's book painter from Art: Cells in book order, Chosen's cell lit,
// each cell's tip. Grow is the tip of the + at each end of the book, which
// takes no press. Drops are the page's drag and drop rules: a spell leaves
// the book by a drop on the grid. Toggle, on a record's book, makes each
// cell a switch: a press sets the record's field Toggle plus the spell's
// number to 1 on a cell drawn Unavailable, else to 0.
type InspectionBook struct {
	Art    *BottomHUDArt
	Cells  []SpellEntry
	Chosen uint32
	Tips   []string
	Grow   string
	// Caption, when set, stands above the book.
	Caption string
	Drops   []InspectionDrop
	Toggle  string
}

// DropPlace is where a drag starts or ends on a page with a book.
type DropPlace uint8

const (
	// DropGrid is a cell of the page's grid as a start, the whole grid as
	// an end.
	DropGrid DropPlace = iota + 1
	// DropBook is a cell of the book.
	DropBook
)

// InspectionDrop is one drag and drop rule of a page with a book: a press
// carried from From onto To sends the book field's key "Word from to". A
// grid cell is named by its choice's value, a book cell by its number from
// 1, the grid as an end by 0. Empty lands only on an empty book cell.
type InspectionDrop struct {
	From, To DropPlace
	Word     string
	Empty    bool
}

// dropParts is each DropPlace's part of a window.
var dropParts = map[DropPlace]popupPart{DropGrid: popupGridPart, DropBook: popupCanvasBox}

// bookGrow is the width of the + at each end of a book and its gap to the
// end column.
const bookGrow, bookGrowGap = 20, 6

// modBook is book b as a canvas width pixels wide and its drop rules: the
// painter draws the book over the canvas's whole width, each cell is a box
// that takes a press, its tip naming its spell, and the + stands outside
// each end column. Without art each cell is a button.
func (e *MapEditor) modBook(b *InspectionBook, width int) (*popupCanvas, []popupDrop) {
	cols := bookColumnsOf(len(b.Cells))
	view := max(bookAtlasW(cols)+2*(bookGrow+bookGrowGap), width-2*popupPad)
	// A caption stands in a band above the book.
	top := 0
	if b.Caption != "" {
		top = fontHeight(e.bodyFont(), 15) + 2
	}
	bar := image.Rect(0, 0, view-2, bookBarH)
	c := &popupCanvas{Sheet: image.Pt(view, bookBarH+2+top), Height: bookBarH + 2 + top}
	if top > 0 {
		c.Lines = append(c.Lines, canvasLine{Points: []image.Point{{X: 0, Y: top / 2}}, Ink: editorPaper, Label: b.Caption})
	}
	if b.Art != nil {
		c.Picture = composeSpellBar(b.Art, nil, b.Cells, b.Chosen, bar, cols, 0)
		c.Picture.Rect = c.Picture.Rect.Add(image.Pt(1, 1+top))
		var d chromeDigest
		c.PictureKey = d.sum(b.Art, b.Cells, b.Chosen, bar.Size(), cols, top)
	}
	cells := bookCellRects(bar, cols)
	for i, r := range cells[:min(len(cells), len(b.Cells))] {
		box := canvasBox{Area: r.Add(image.Pt(1, 1+top)), Bare: c.Picture != nil, Empty: b.Cells[i].ID == 0, Held: b.Cells[i].Icon}
		if b.Cells[i].Dim && box.Held != nil {
			// Without the book's art the cell holds its icon: dimmed by the same rule.
			held := image.NewRGBA(box.Held.Bounds())
			copy(held.Pix, box.Held.Pix)
			tintSlot(held, held.Bounds(), shadeTint(2))
			box.Held = held
		}
		if i < len(b.Tips) {
			box.Tip = b.Tips[i]
		}
		c.Boxes = append(c.Boxes, box)
	}
	if b.Grow != "" && len(cells) > 0 {
		top, bottom := cells[0].Min.Y+1+top, cells[len(cells)-1].Max.Y+1+top
		left, right := cells[0].Min.X+1-bookGrowGap-bookGrow, cells[cols-1].Max.X+1+bookGrowGap
		for _, x := range []int{left, right} {
			c.Boxes = append(c.Boxes, canvasBox{Area: image.Rect(x, top, x+bookGrow, bottom), Lines: []string{"+"}, Inert: true, Tip: b.Grow})
		}
	}
	var drops []popupDrop
	for _, d := range b.Drops {
		drops = append(drops, popupDrop{From: dropParts[d.From], To: dropParts[d.To], Empty: d.Empty, Word: d.Word})
	}
	return c, drops
}

// modBookField is the shown page's field with a book; false for none.
func (e *MapEditor) modBookField() (InspectionField, bool) {
	for _, f := range e.obj.fields {
		if f.Book != nil {
			return f, true
		}
	}
	return InspectionField{}, false
}

// modCarryClick is a press on a grid cell, a book cell or a world map's mark
// that did not carry: the cell's choice for the grid's field, "choose N" for
// the book's, "choose" and the mark's mission for the map's.
func (e *MapEditor) modCarryClick(s popupSpec, part popupPart, n int) {
	if f, ok := e.modWorldMapField(); ok && part == popupCanvasBox {
		if n >= 0 && n < len(f.WorldMap.Marks) && f.WorldMap.Marks[n].Number > 0 {
			_ = e.modAction(f.Key, "choose "+strconv.Itoa(f.WorldMap.Marks[n].Number))
		}
		return
	}
	if part == popupCanvasBox {
		if f, ok := e.modBookField(); ok {
			_ = e.modAction(f.Key, "choose "+strconv.Itoa(n+1))
		}
		return
	}
	e.modGridPress(n)
}

// modGridPress picks choice n of the page's grid field.
func (e *MapEditor) modGridPress(n int) {
	for _, f := range e.obj.fields {
		if f.Grid && n >= 0 && n < len(f.Choices) {
			_ = e.modAction(f.Key, strconv.FormatInt(f.Choices[n].Value, 10))
		}
	}
}

// modCarryDrop sends the book field's key the drop of carry c by rule d
// onto box to, -1 for the grid; on a world map, the map's field its move.
func (e *MapEditor) modCarryDrop(s popupSpec, d popupDrop, c popupCarry, to int) {
	if f, ok := e.modWorldMapField(); ok {
		e.worldMapDrop(s, f, c)
		return
	}
	f, ok := e.modBookField()
	if !ok {
		return
	}
	place := func(part popupPart, n int) string {
		switch {
		case part == popupCanvasBox:
			return strconv.Itoa(n + 1)
		case n < 0:
			return "0"
		}
		for _, g := range e.obj.fields {
			if g.Grid && n < len(g.Choices) {
				return strconv.FormatInt(g.Choices[n].Value, 10)
			}
		}
		return "0"
	}
	_ = e.modAction(f.Key, fmt.Sprintf("%s %s %s", d.Word, place(c.from, c.index), place(d.To, to)))
}

// slotCardLines is the height, in rows, of a row of picture cards: the
// picture frame, then the caption and the action line under it.
const slotCardLines = 8

// modSlotPick asks the host file of the field a card's key names, as the
// field's own press does, so an empty card imports and a filled one replaces.
func (e *MapEditor) modSlotPick(key string) {
	if i := slices.IndexFunc(e.obj.fields, func(f InspectionField) bool { return f.Key == key && len(f.Pick) > 0 }); i >= 0 {
		e.askPathQuestion(e.modPickQuestion(e.obj.fields[i]))
	}
}
