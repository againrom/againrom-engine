package ui

import (
	"image"
	"strconv"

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

// plaque is command i's plaque.
func (c *CharacterFrame) plaque(i int) image.Rectangle {
	return c.Art.Layout.Detail.Commands[i].Rect.Rectangle()
}

// plaques are the four commands' plaques as controls, by command.
func (c *CharacterFrame) plaques() controlLayout {
	l := make(controlLayout, characterCommands)
	for i := range l {
		l[i] = controlRow{i, c.plaque(i)}
	}
	return l
}

// place lays the character list page p out on the frame: the rows in the
// column, Accept, Delete (where the game has it), Rename and Cancel on their
// plaques, the message line under the rows. As on the load page, the
// selected row's label is not repeated under the rows.
func (c *CharacterFrame) place(p *SavePage, del bool) {
	lo := c.loader()
	p.Texts, p.detail = nil, PageText{}
	p.List, p.Rows = lo.List.Rectangle(), lo.Rows
	p.Framed, p.Ruled, p.RowHint = false, false, true
	p.Message = lo.Message.Rectangle()
	p.rename = c.plaque(characterRename)
	p.Buttons[loadOKButton] = PageButton{Rect: c.plaque(characterAccept), Caption: c.Words[characterAccept]}
	p.Buttons[loadDeleteButton] = PageButton{}
	if del {
		p.Buttons[loadDeleteButton] = PageButton{Rect: c.plaque(characterDelete), Caption: c.Words[characterDelete]}
	}
	p.Buttons[loadCancelButton] = PageButton{Rect: c.plaque(characterCancel), Caption: c.Words[characterCancel]}
	p.renameWord = c.Words[characterRename]
	p.rowFont, p.rowPitch, p.rowLook = c.rowFont(), c.pitch(), c.rowLook()
	p.paint = func(a *App, dst *image.RGBA, v pageView) { a.paintCharacterPage(c, dst, v) }
}

// rowFont is the face of the rows, the counts' values and the captions.
func (c *CharacterFrame) rowFont() *text.Font {
	if c.Art.NameFont != nil {
		return c.Art.NameFont
	}
	return c.Art.Font
}

// rowLook is the column's row look: the loader's inks and the selected
// row's dark bar.
func (c *CharacterFrame) rowLook() *listLook {
	lo := c.loader()
	return &listLook{Row: lo.RowInk.RGBA(), Selected: lo.Selected.RGBA(), Fill: lo.Fill.RGBA()}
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

// paintCharacterPage draws the character page under its rows: the loader's
// board and column, the command panel with its four captions, and for the
// selected character its counts, statistics card and figure; with none the
// board and card are empty and the portrait says no unit is selected.
func (a *App) paintCharacterPage(c *CharacterFrame, dst *image.RGBA, v pageView) {
	p, l := c.Art, c.Art.Layout
	d, lo := &l.Detail, l.Loader
	drawTownPane(dst, TownPane{Body: p.LoaderPlate}, lo.Plate.Rect.Rectangle(), image.Rectangle{})
	column := lo.Column.Rect.Rectangle()
	copyNative(dst, p.LoaderColumn, column.Min, column)
	if p.CardSeam != nil {
		drawTownPane(dst, TownPane{Seam: p.CardSeam}, image.Rectangle{}, paneRect(d.CardSeam))
	}
	pointer, ok := a.pointerFrame()
	idle := ok && !v.ui.connect.open() && v.ui.mismatch == nil && !v.asking()
	controls := [characterCommands]saveControl{saveWriteControl, saveDeleteControl, saveRenameControl, saveCancelControl}
	captions := make([]string, characterCommands)
	off := make([]bool, characterCommands)
	hover, pressed := -1, -1
	if row, on := c.plaques().hit(pointer); idle && on {
		hover = row.id
	}
	for i := range characterCommands {
		if i == characterDelete && v.page.Buttons[loadDeleteButton].Rect.Empty() {
			if hover == i {
				hover = -1
			}
			continue
		}
		captions[i] = c.Words[i]
		// A command that cannot act draws disabled, as the page's buttons do.
		off[i] = a.flow.controlDisabled(v, controls[i])
		if v.ui.press.Pressed(v.latchID(controls[i], 0)) {
			pressed = i
		}
	}
	panel := generatorCommandPanel(l, p, captions, hover, pressed, off)
	panel.drawBody(dst)
	panel.drawButtons(dst, c.rowFont())
	sheet, has := a.flow.characterSheet(v)
	if has && p.Font != nil {
		for i, line := range lo.Counts {
			drawChargenCentered(dst, p.Font, c.Words[characterCommands+i], line.Label.Rectangle(), lo.LabelInk.RGBA())
			drawChargenCentered(dst, c.rowFont(), strconv.FormatInt(sheet.Counts[i], 10), line.Value.Rectangle(), lo.ValueInk.RGBA())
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
			drawSelectionStatus(dst, p.Font, r, [3]string{c.Empty[0], c.Empty[1]})
		}
	})
}

// renameSelected is the Rename plaque: it opens the Rename box for the
// selected character.
func (f *flow) renameSelected(v pageView) {
	if entry, _, ok := v.selected(); ok && !v.page.rename.Empty() {
		f.openRename(entry, v.page.renameWord)
	}
}
