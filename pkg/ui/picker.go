package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"unicode/utf8"

	"againrom/pkg/render/textfit"
	"againrom/pkg/ui/widgetkit"
	"againrom/pkg/words"
)

// Map-picker layout, in frame pixels of the 640x480 virtual frame.
//
// The list is drawn with the engine's debug font, whose glyph cell is a fixed
// 6x16 — this screen's text is deliberately placeholder text, and rendering it
// with the game's own fonts is a later story. The line pitch is that cell height,
// so these constants and the font agree by construction rather than by taste.
//
// A stock install lists 38 maps and only 25 rows fit, which is why the model owns
// a scroll window. The draw path and the hit test share these constants AND share
// Visible(), so a row that is drawn is a row that can be clicked.
const (
	pickerLeft     = 8   // left margin of every line
	pickerHeaderY  = 8   // the header line
	pickerTop      = 40  // top of the first list row
	pickerLine     = 16  // line pitch == the debug font's cell height
	pickerVisible  = 25  // rows on screen; the list occupies y in [40, 440)
	pickerMessageY = 452 // where a failed load reports itself
	pickerCols     = 104 // 8 + 104*6 = 632 <= 640, so a row cannot run off the frame
)

// PickerRow is one line of the map list: the text to show, and whether it can be
// chosen.
//
// A row that cannot be chosen is still listed. A map whose metadata will not
// decode has to stay visible — dropping it would hide part of an install rather
// than report it — and so does a map that turned out not to load when it was
// picked.
type PickerRow struct {
	Text      string
	Choosable bool
	// Also is a second name Find finds the row by; the list does not draw it.
	Also string

	// Width, Height and Description are this row's own decoded map size and
	// prose, carried from game.MapEntry unchanged, zero/empty for every row
	// a non-map list builds and for a map row whose metadata did not decode.
	// The hover hint below reads them; drawList's own text does not.
	Width, Height int
	Description   string

	// Word70 and Word74 fill the last two columns.
	Word70, Word74 uint32

	// Icon is a picture a list box draws at the row's left, square at the
	// row's height, with the text after it; nil draws the text alone.
	Icon *image.RGBA
	// IconCell keeps the picture's cell when Icon is nil, empty, so the row's
	// text lines up with the rows of its list that carry a picture.
	IconCell bool
	// IconFree draws the picture at its own size, 4 right of the row's edge and
	// 2 above it, and starts the text 30 right of the picture.
	IconFree bool

	// Ink draws the row's text in this colour, selected or not; the zero
	// colour keeps the list's own inks.
	Ink color.RGBA

	// Heading marks a group heading, which a list box draws in its heading
	// face when it has one, the rows under it in the list's own.
	Heading bool

	// Tail is how many last bytes of Text a list box never cuts: a mark that
	// stands whole after a name cut short.
	Tail int

	// Indent moves the row's text right by that many steps of a tree; zero
	// draws the row as every flat list does.
	Indent int
	// Fold marks a tree branch row open or closed in front of its text;
	// FoldNone draws no mark.
	Fold RowFold
}

// RowFold is a tree row's open or closed mark.
type RowFold uint8

const (
	FoldNone RowFold = iota
	FoldOpen
	FoldClosed
)

// rowFoldMarks are the marks a list box draws for an open and a closed
// branch.
var rowFoldMarks = [...]string{FoldOpen: "-", FoldClosed: "+"}

// listIndentStep is one indent step of a tree row, in pixels.
const listIndentStep = 14

// Column edges in frame pixels from pickerLeft (TEXT-083); the hover
// thresholds are the same edges.
const (
	pickerColumnSize = 300
	pickerColumnWord = 390
	pickerColumnLast = 420
)

// HasColumns reports whether the row shows the metadata columns.
func (r PickerRow) HasColumns() bool { return r.Width > 0 && r.Height > 0 }

// mapListSizeBorder is what the map list takes off each header dimension
// before printing it (MENU-067).
const mapListSizeBorder = 16

// ColumnTexts are the size and the two record words as drawn. The size is the
// map header's width and height each minus 16, as the original's row text
// prints them.
func (r PickerRow) ColumnTexts() [3]string {
	return [3]string{fmt.Sprintf("%dx%d", r.Width-mapListSizeBorder, r.Height-mapListSizeBorder), fmt.Sprintf("%d", r.Word70), fmt.Sprintf("%d", r.Word74)}
}

// InList reports whether p lies in the list's window, filled or not.
func (pk *Picker) InList(p image.Point) bool {
	return p.X >= pickerLeft && p.Y >= pickerTop && p.Y < pickerTop+pk.visibleRows()*pickerLine
}

// MapListColumnAt names the column x selects: 0 description, 1 size, 2 and 3
// the record words. Only x decides.
func MapListColumnAt(x int) int {
	switch rel := x - pickerLeft; {
	case rel < pickerColumnSize:
		return 0
	case rel < pickerColumnWord:
		return 1
	case rel < pickerColumnLast:
		return 2
	}
	return 3
}

// Picker is the map list's selection model: which row is selected, which rows are
// on screen, and which row a frame position falls on.
//
// It is pure — no engine, no assets, no clock — so the whole of its behaviour is
// decidable in a test.
type Picker struct {
	rows []PickerRow
	sel  int // index of the selected row
	top  int // index of the first visible row

	// window is how many rows this list may occupy, in rows.
	//
	// A zero window is pickerVisible, so a Picker built by a composite literal
	// behaves exactly as one built before this field existed.
	window int

	// most is the most rows SetWindow admits; zero is pickerVisible. A list
	// that fills a tall panel raises it with SetRowLimit.
	most int
}

// SetRowLimit raises or lowers the most rows the list's window may hold; an
// n below 1 restores pickerVisible.
func (p *Picker) SetRowLimit(n int) *Picker {
	if p == nil {
		return nil
	}
	p.most = max(0, n)
	return p
}

// rowLimit is the most rows the window may hold.
func (p *Picker) rowLimit() int {
	if p.most > 0 {
		return p.most
	}
	return pickerVisible
}

// NewPicker builds a picker over rows. The first row is selected; an empty list
// is legal and selects nothing.
func NewPicker(rows []PickerRow) *Picker {
	return &Picker{rows: rows}
}

func (p *Picker) Find(query string, decode func(string) string) bool {
	query = strings.ToLower(query)
	for i, row := range p.rows {
		text := row.Text
		if decode != nil {
			text = decode(text)
		}
		if row.Choosable && (strings.Contains(strings.ToLower(text), query) || strings.Contains(strings.ToLower(row.Also), query)) {
			p.Select(i)
			return true
		}
	}
	return false
}

func (p *Picker) MoveChoice(delta int) {
	direction := 1
	if delta < 0 {
		direction = -1
		delta = -delta
	}
	for step := 0; step < delta; step++ {
		for i := p.Selection() + direction; i >= 0 && i < len(p.rows); i += direction {
			if p.rows[i].Choosable {
				p.Select(i)
				break
			}
		}
	}
}

// SetWindow limits the list to n rows on screen, and reports the picker so a
// caller can build and size one in a single statement. An n outside 1..
// pickerVisible restores the full window rather than being refused: this is a
// layout hint, and a wrong one should not leave a screen with no rows on it.
func (p *Picker) SetWindow(n int) *Picker {
	if p == nil {
		return nil
	}
	if n < 1 || n > p.rowLimit() {
		n = 0
	}
	p.window = n
	p.scrollToSelection()
	return p
}

// visibleRows is this list's window in rows.
func (p *Picker) visibleRows() int {
	if p.window <= 0 || p.window > p.rowLimit() {
		return p.rowLimit()
	}
	return p.window
}

// Len reports how many rows the list holds.
func (p *Picker) Len() int { return len(p.rows) }

// Rows returns the list. The slice is the picker's own; callers read it.
func (p *Picker) Rows() []PickerRow { return p.rows }

// Selection reports the selected row index, or -1 when the list is empty.
func (p *Picker) Selection() int {
	if len(p.rows) == 0 {
		return -1
	}
	return p.sel
}

// Move shifts the selection by d rows, clamping at both ends, and scrolls the
// window by the least amount that keeps the selection visible.
//
// Clamping rather than wrapping is deliberate: with 38 rows and 25 on screen, a
// wrap would jump the view a whole page on a keypress that looks like a nudge.
func (p *Picker) Move(d int) {
	if len(p.rows) == 0 {
		return
	}
	p.sel = clampIndex(p.sel+d, len(p.rows))
	p.scrollToSelection()
}

// Select moves the selection to an absolute row, scrolling it into view, and
// reports whether the index was in range.
//
// This is what a click needs: the hit test names a row, and the selection has to
// go there. Expressing it as a relative Move of the difference would put
// arithmetic on top of a clamped operation, which is where an off-by-one hides.
func (p *Picker) Select(i int) bool {
	if i < 0 || i >= len(p.rows) {
		return false
	}
	p.sel = i
	p.scrollToSelection()
	return true
}

// scrollToSelection moves the window by the least amount that keeps the selected
// row on screen.
func (p *Picker) scrollToSelection() {
	if p.sel < p.top {
		p.top = p.sel
	}
	if n := p.visibleRows(); p.sel >= p.top+n {
		p.top = p.sel - n + 1
	}
	p.top = widgetkit.ListTop(p.top, len(p.rows), p.visibleRows())
}

// Visible reports the window the draw path must render: the first row index and
// how many rows follow it.
//
// The hit test is derived from the same value, so the set of rows a user can see
// and the set they can click are the same set by construction — not by two
// pieces of code agreeing about a constant.
func (p *Picker) Visible() (top, n int) {
	n = p.visibleRows()
	if rest := len(p.rows) - p.top; rest < n {
		n = rest
	}
	if n < 0 {
		n = 0
	}
	return p.top, n
}

// RowAt reports which row the frame position p falls on.
//
// Only the y coordinate decides. Any x inside the frame selects the row, which
// is both friendlier than a text-width hit box and immune to the debug font's
// per-glyph horizontal offset. A position above the list, below the last visible
// row, or past the end of a short list falls on no row.
func (pk *Picker) RowAt(p image.Point) (int, bool) {
	if p.Y < pickerTop {
		return 0, false
	}
	k := (p.Y - pickerTop) / pickerLine
	top, n := pk.Visible()
	if k < 0 || k >= n {
		return 0, false
	}
	return top + k, true
}

// Choose reports the selected row when it can be chosen.
//
// A row that is listed but unusable — unreadable metadata, or a map that failed
// to load when it was picked — yields nothing rather than an error, so the caller
// has one thing to check instead of two.
func (p *Picker) Choose() (int, bool) {
	if len(p.rows) == 0 {
		return 0, false
	}
	if !p.rows[p.sel].Choosable {
		return 0, false
	}
	return p.sel, true
}

// SetUnusable marks a row as no longer choosable, leaving it listed.
//
// This is what a failed load calls. The row stays on screen, visibly marked, so
// the user sees which map failed rather than watching it disappear.
func (p *Picker) SetUnusable(i int) {
	if i < 0 || i >= len(p.rows) {
		return
	}
	p.rows[i].Choosable = false
}

// RowText renders row i as the draw path shows it: a selection marker, then the
// row's text, clipped to the frame width.
//
// The marker is two columns wide whether or not the row is selected, so the text
// of every row starts at the same x and the list does not jitter as the selection
// moves.
func (p *Picker) RowText(i int) string {
	if i < 0 || i >= len(p.rows) {
		return ""
	}
	marker := "  "
	if i == p.sel {
		marker = "> "
	}
	return marker + clipRunes(p.rows[i].Text, pickerCols-len(marker))
}

// clipRunes truncates s to at most n runes, counting runes rather than bytes so a
// multi-byte character is never cut in half.
//
// A CUT IS MARKED WITH AN ELLIPSIS and was silent before (1032 return 1).
// These lines are drawn with ebitenutil's ASCII debug font, so the mark is
// three full stops rather than the one ellipsis rune. The three fit INSIDE
// n: a marked line is exactly as wide as an unmarked one, so nothing this
// bounds can run off the frame. Below four columns there is no room for the
// mark and the text is cut silently, which is the old behaviour for a width
// nothing readable fits in anyway.
func clipRunes(s string, n int) string {
	return textfit.Spec{Measure: utf8.RuneCountInString, Unit: textfit.Rune, Side: textfit.End}.Fit(s, n)
}

func clampIndex(i, n int) int {
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

// The map list's header, in two fixed parts with the list's extent between them.
// Like every string on this screen they are placeholder debug text: rendering the
// game's own fonts is a later story and no font asset is read here.
const (
// The title ("picker.title") names both kinds of row this screen lists now:
// the whole distinction between a mission row and a map row is expressible
// in the row's own text, so the title's only job is to say that both are on
// offer, not to gain a second field or a second key.
)

// HeaderText is the map list's one-line header: what the screen is, how much of
// the list is on it, and how to drive it.
//
// The range comes from Visible() -- the same value the draw path iterates and
// RowAt derives from -- so the extent a user reads and the rows they can reach
// cannot drift apart. It is 1-based because a human reads it; nothing indexes
// with it.
//
// Without it a 38-row list drawn 25 rows at a time looks exactly like a 25-row
// list: nothing on screen says otherwise, and a user who does not think to
// scroll concludes the install is short. That is what was reported, so the count
// is not decoration.
func (p *Picker) HeaderText(book words.Book) string {
	extent := book.Text("picker.none")
	if top, n := p.Visible(); len(p.rows) > 0 {
		extent = fmt.Sprintf(book.Text("picker.extent"), top+1, top+n, len(p.rows))
	}
	return clipRunes(book.Text("picker.title")+"   "+extent+"   "+book.Text("picker.help"), pickerCols)
}

// pickerBackground is the map list's fill. It is the project's own choice, not a
// reproduction of anything the original draws.
var pickerBackground = color.RGBA{R: 0x0d, G: 0x0d, B: 0x14, A: 0xff}

// SetRows replaces the list's rows, keeping the selection and the window
// inside the new list.
func (p *Picker) SetRows(rows []PickerRow) {
	if p == nil {
		return
	}
	p.rows = rows
	if p.sel >= len(rows) {
		p.sel = max(0, len(rows)-1)
	}
	p.Scroll(0)
}

// AppendRows adds rows to the end of the list without moving the selection or
// scroll position.
func (p *Picker) AppendRows(rows ...PickerRow) {
	if p == nil || len(rows) == 0 {
		return
	}
	p.rows = append(p.rows, rows...)
	if p.sel >= len(p.rows) {
		p.sel = max(0, len(p.rows)-1)
	}
	p.Scroll(0)
}

// Scroll moves the window by d rows without moving the selection: the
// wheel's travel over a list whose selection is an object the author chose.
func (p *Picker) Scroll(d int) {
	if p == nil {
		return
	}
	p.top = max(0, min(p.top+d, len(p.rows)-p.visibleRows()))
}
