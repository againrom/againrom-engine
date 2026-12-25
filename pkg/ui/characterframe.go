package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/render/text"
)

// CharacterSheet is a stored character as the character page shows it: its
// gold, monsters killed, players killed and died, its statistics card and
// its figure.
type CharacterSheet struct {
	Counts  [4]int64
	Subject PanelSubject
	Doll    image.Image
}

// CharacterFrame is the character page's frame (R2-ENGINE-1844): the
// generator's presentation with its loader, the page's words (the four
// command captions, then the four count labels) and the empty portrait's
// two lines.
type CharacterFrame struct {
	Art   *ChargenPresentation
	Words [8]string
	Empty [2]string
}

// The character page's commands, one per plaque of the detail page's
// command panel, top to bottom.
const (
	characterAccept = iota
	characterDelete
	characterRename
	characterCancel
	characterCommands
)

// characterSheetCache is the selected character's sheet as last read, so a
// frame reads the file only when the selection moves.
type characterSheetCache struct {
	name     string
	sheet    CharacterSheet
	ok, read bool
}

// usable reports whether the frame has the loader's art and four plaques.
func (c *CharacterFrame) usable() bool {
	return c != nil && c.Art != nil && c.Art.Layout != nil && c.Art.Layout.Loader != nil &&
		c.Art.LoaderPlate != nil && c.Art.LoaderColumn != nil && len(c.Art.Layout.Detail.Commands) == characterCommands
}

func (c *CharacterFrame) loader() *GeneratorLoader { return c.Art.Layout.Loader }

// pitch is the character rows' pitch.
func (c *CharacterFrame) pitch() int {
	if p := c.loader().Pitch; p > 0 {
		return p
	}
	return listFallbackPitch
}

// pageBackdrop is a picture ground: the plate, the column and the seam. All
// stand still while the rows scroll (R2-ENGINE-5861).
type pageBackdrop struct {
	plate, column, seam          image.Image
	plateBox, columnBox, seamBox image.Rectangle
}

// pageArrow is a picture that steps the list by one row on its press. It shows
// under the pointer alone, and only with a row beyond (R2-ENGINE-5901).
type pageArrow struct {
	rect        image.Rectangle
	step        int
	hover, held image.Image
}

// pageArrowLatch is the first arrow's latch id, over every row's.
const pageArrowLatch = 1 << 30

// beyond reports a row the arrow can step to.
func (r pageArrow) beyond(l *Picker) bool {
	if l == nil {
		return false
	}
	at := l.Selection() + r.step
	return at >= 0 && at < l.Len()
}

// pressArrow steps the list by the arrow under p and reports whether one took
// the press.
func (v pageView) pressArrow(p image.Point) bool {
	i, r, ok := v.arrowAt(p)
	if !ok {
		return false
	}
	v.ui.rowPressed = false
	v.ui.press.Press(pageArrowLatch+i, true)
	if r.beyond(v.list) {
		v.list.Move(r.step)
	}
	return true
}

// arrowAt is the arrow under p and its index.
func (v pageView) arrowAt(p image.Point) (int, pageArrow, bool) {
	var set controlSet[pageArrow]
	for _, r := range v.page.arrows {
		set.add(r, r.rect, false)
	}
	row, ok := set.rows.under(p)
	if !ok {
		return 0, pageArrow{}, false
	}
	return row.id, set.controls[row.id], true
}

// drawArrows draws the lit arrow under p.
func (v pageView) drawArrows(dst *image.RGBA, p image.Point) {
	i, r, ok := v.arrowAt(p)
	if !ok || !r.beyond(v.list) {
		return
	}
	pic := r.hover
	if v.ui.press.Pressed(pageArrowLatch + i) {
		pic = r.held
	}
	if pic != nil {
		drawPicture(dst, pic, r.rect.Min, r.rect, pictureSrc)
	}
}

// pagePreview supplies the selected row's count labels, card and figure.
type pagePreview struct {
	art    *ChargenPresentation
	labels [4]string
	empty  [2]string
}

// place lays the character list page p out on the frame: the rows in the
// column, Accept, Delete (where the game has it), Rename and Cancel on their
// plaques, the message line under the rows. As on the load page, the
// selected row's label is not repeated under the rows.
func (c *CharacterFrame) place(p *SavePage, del bool) {
	lo := c.loader()
	p.Texts, p.detail = nil, PageText{}
	p.List, p.Rows = lo.List.Rectangle(), lo.Rows
	p.View = lo.View.Rectangle()
	p.Framed, p.Ruled, p.RowHint = false, false, true
	p.Message = lo.Message.Rectangle()
	button := func(i int) PageButton {
		return PageButton{Rect: c.Art.Layout.Detail.Commands[i].Rect.Rectangle(), Caption: c.Words[i], plaque: i}
	}
	p.Buttons[loadOKButton] = button(characterAccept)
	p.Buttons[loadDeleteButton] = PageButton{}
	if del {
		p.Buttons[loadDeleteButton] = button(characterDelete)
	}
	p.rename = button(characterRename)
	p.Buttons[loadCancelButton] = button(characterCancel)
	p.rowFont, p.rowPitch, p.rowLook = c.rowFont(), c.pitch(), c.rowLook()
	p.backdrop = &pageBackdrop{
		plate: c.Art.LoaderPlate, plateBox: lo.Plate.Rect.Rectangle(),
		column: c.Art.LoaderColumn, columnBox: lo.Column.Rect.Rectangle(),
		seam: c.Art.CardSeam, seamBox: paneRect(c.Art.Layout.Detail.CardSeam),
	}
	p.arrows = nil
	for i, arrow := range lo.Arrows {
		p.arrows = append(p.arrows, pageArrow{rect: arrow.Rect.Rectangle(), step: 2*i - 1, hover: c.Art.LoaderArrows[i][0], held: c.Art.LoaderArrows[i][1]})
	}
	p.plaques = c.Art
	p.preview = &pagePreview{art: c.Art, labels: [4]string(c.Words[characterCommands:]), empty: c.Empty}
}

// rowFont is the face of the rows, the counts' values and the captions.
func (c *CharacterFrame) rowFont() *text.Font {
	if c.Art.NameFont != nil {
		return c.Art.NameFont
	}
	return c.Art.Font
}

// characterHoverInk is the row under the pointer, New Character like any other
// (R2-ENGINE-5861, R2-ENGINE-5171).
var characterHoverInk = color.RGBA{255, 255, 116, 255}

// rowLook is the column's row look: the loader's inks, the darkened picture
// under the selected row and the yellow row under the pointer.
func (c *CharacterFrame) rowLook() *listLook {
	lo := c.loader()
	return &listLook{Row: lo.RowInk.RGBA(), Selected: lo.Selected.RGBA(), Hover: characterHoverInk, Level: lo.Level}
}

// characterSheet is the selected row's sheet; the New row and a store
// without sheets have none.
func (f *flow) characterSheet(v pageView) (CharacterSheet, bool) {
	entry, _, ok := v.selected()
	read := f.pages.characterFiles.Sheet
	if !ok || read == nil {
		return CharacterSheet{}, false
	}
	s := &v.ui.sheet
	if !s.read || s.name != entry.Name {
		s.name, s.read = entry.Name, true
		s.sheet, s.ok = read(entry.Name)
	}
	return s.sheet, s.ok
}

func (v pagePreview) draw(dst *image.RGBA, font *text.Font, sheet CharacterSheet, has bool) {
	p, l := v.art, v.art.Layout
	d, lo := &l.Detail, l.Loader
	if has && p.Font != nil {
		for i, line := range lo.Counts {
			drawChargenCentered(dst, p.Font, v.labels[i], line.Label.Rectangle(), lo.LabelInk.RGBA())
			drawChargenCentered(dst, font, strconv.FormatInt(sheet.Counts[i], 10), line.Value.Rectangle(), lo.ValueInk.RGBA())
		}
	}
	if p.Font != nil {
		var body image.Image
		if p.CardBackground != nil {
			body = p.CardBackground
		}
		card := p.CardView(sheet.Subject, d.Card.Rect.Rectangle(), d.CardOffset.Pt(), body, p.CardSeam)
		card.HasSubject = has
		drawCharacterPaneBody(dst, card)
	}
	var figure image.Image
	if has {
		figure = sheet.Doll
	}
	drawGeneratorDoll(dst, l, p, figure, func(r image.Rectangle) {
		if p.Font != nil {
			drawSelectionStatus(dst, p.Font, r, [3]string{v.empty[0], v.empty[1]})
		}
	})
}

// ClanSeparator stands between the name and the clan in a character's stored
// name, and RenameNumberMark before the number Rename stores.
const (
	ClanSeparator    = "|"
	RenameNumberMark = ":"
)

// The Rename field over its row: its width, how far above the row it stands
// and what it is higher than the rows' font (R2-ENGINE-6140).
const (
	renameFieldWidth = 0xce
	renameFieldLift  = 1
	renameFieldExtra = 4
)

// characterListPage is the character list; while Rename is open the page's
// name field stands over the selected row.
func (f *flow) characterListPage() SavePage {
	p := f.installedLoadPage().asCharacterList(f.characterPage())
	if !f.loadUI.renaming || f.loadList == nil {
		return p
	}
	top, _ := f.loadList.Visible()
	i := f.loadList.Selection()
	r := p.listBox(f.menuFont).Row(i - top)
	height := r.Dy()
	if p.rowFont != nil {
		height = p.rowFont.Height()
	}
	at := image.Pt(r.Min.X, r.Min.Y-renameFieldLift)
	p.NameBox = image.Rectangle{Min: at, Max: at.Add(image.Pt(renameFieldWidth, height+renameFieldExtra))}
	return p
}

// clanFits reports whether the Rename field may hold typed: every character has
// a byte in the install's text, and the name with the clan is no longer than a
// character file holds.
func (v pageView) clanFits(typed string) bool {
	for _, r := range typed {
		if _, ok := v.encode(r); !ok {
			return false
		}
	}
	first := ""
	if i := v.list.Selection(); i < len(v.saves) {
		first, _, _ = strings.Cut(v.saves[i].Label, ClanSeparator)
	}
	clan, _, _ := strings.Cut(typed, RenameNumberMark)
	return clan == "" || utf8.RuneCountInString(first)+len(ClanSeparator)+utf8.RuneCountInString(clan) <= connectNameLimit
}

// renameSelected is the Rename plaque: the selected character's clan is
// edited in its row. The New row and a store that cannot rename open nothing.
func (f *flow) renameSelected(v pageView) {
	entry, _, ok := v.selected()
	if !ok || v.page.rename.Rect.Empty() || f.pages.characterFiles.Rename == nil {
		return
	}
	_, clan, _ := strings.Cut(entry.Label, ClanSeparator)
	v.ui.renaming = true
	*v.nameField() = clan
	v.focusOn(saveNameControl)
	f.clearMessage()
}

// endRename closes the field and gives the list its keys again.
func (f *flow) endRename(v pageView) {
	v.ui.renaming = false
	v.takeFocus(saveListControl)
}

// stepRename drives the open field; the list and the plaques take nothing.
// Enter stores a changed text and lists the page again on the same character,
// a refusal on its message line.
func (a *App) stepRename(v pageView, in appInput) {
	f := a.flow
	if in.Unfocused {
		return
	}
	f.editText(v, in)
	if !in.Enter {
		return
	}
	entry, _, _ := v.selected()
	if _, clan, _ := strings.Cut(entry.Label, ClanSeparator); *v.nameField() == clan {
		f.endRename(v)
		return
	}
	message := ""
	if err := f.pages.characterFiles.Rename(entry.Name, *v.nameField()); err != nil {
		message = err.Error()
	}
	f.endRename(v)
	f.characterAgain(f.loadBack, entry.Name)(message)
}
