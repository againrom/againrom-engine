package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
	"againrom/pkg/render/textfit"
)

// savePaint is a screen's picture and the captions held back to be drawn by
// the font once there is one.
type savePaint struct {
	pix   *image.RGBA
	texts []savePaintText
}

type savePaintText struct {
	text  string
	at    image.Point
	color color.RGBA
}

func (s *savePaint) label(value string, x, y int, c color.RGBA) {
	s.texts = append(s.texts, savePaintText{text: value, at: image.Pt(x, y), color: c})
}

// composeListPage is the open list page's picture.
func (a *App) composeListPage() (*image.RGBA, error) {
	v, ok := a.flow.openPage()
	if !ok {
		return nil, fmt.Errorf("no list page is open")
	}
	return a.composePage(v)
}

// composePage draws a page's frame, captions, name box, list or confirmation,
// message line and buttons. Its host decides whether the backing is transparent.
// LOAD rows remain UTF-8 until drawing. Its installed font uses the same
// presentation encoder as the save dialog; names passed to LoadGame stay exact.
func (a *App) composePage(v pageView) (*image.RGBA, error) {
	s, err := a.paintPage(v)
	if err != nil {
		return nil, err
	}
	if a.flow.menuFont == nil {
		return nil, fmt.Errorf("list page has no installed font")
	}
	for _, label := range s.texts {
		a.flow.menuFont.Draw(s.pix, a.flow.menuDisplayText(label.text), label.at.X, label.at.Y, label.color)
	}
	return s.pix, nil
}

// pageGround is what a list page paints first. backdrop, when set, is a
// picture filling the screen; else colour, when opaque, fills it; else the
// page is a window over the menu's backdrop.
type pageGround struct {
	backdrop *pageBackdrop
	colour   color.RGBA
}

func (g pageGround) paint(a *App, dst *image.RGBA) {
	switch {
	case g.backdrop != nil:
		b := g.backdrop
		drawTownPane(dst, TownPane{Body: b.plate}, b.plateBox, image.Rectangle{})
		b.paintColumn(dst)
		drawTownPane(dst, TownPane{Seam: b.seam}, image.Rectangle{}, b.seamBox)
	case g.colour.A != 0:
		draw.Draw(dst, dst.Bounds(), image.NewUniform(g.colour), image.Point{}, draw.Src)
	default:
		a.flow.menuPlacement().backdrop.paint(a, dst)
	}
}

// paintColumn draws the column into its box. An unscrolled column stands
// whole, as it always has. A scrolled list moves the column's top and
// bottom ornament parts with its rows: each part is drawn displaced by the
// scroll offset and clipped to the column box, while the column's middle
// stays put. The column is one picture with no ornament band to read, so
// the parts are its vertical thirds.
func (b *pageBackdrop) paintColumn(dst *image.RGBA) {
	drawPicture(dst, b.column, b.columnBox.Min, b.columnBox, pictureSrc)
	box := b.columnBox
	h := box.Dy() / 3
	if b.scroll == 0 || h <= 0 {
		return
	}
	sub, ok := b.column.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return
	}
	sb, height := b.column.Bounds(), box.Dy()
	part := func(y0, y1 int) image.Image {
		return sub.SubImage(image.Rect(sb.Min.X, sb.Min.Y+y0*sb.Dy()/height, sb.Max.X, sb.Min.Y+y1*sb.Dy()/height))
	}
	drawPicture(dst, part(0, h), image.Pt(box.Min.X, box.Min.Y-b.scroll), box, pictureSrc)
	drawPicture(dst, part(height-h, height), image.Pt(box.Min.X, box.Max.Y-h-b.scroll), box, pictureSrc)
}

// overMenu reports whether the page is a window over the game menu.
func (g pageGround) overMenu() bool { return g.backdrop == nil && g.colour.A == 0 }

// framed reports whether the menu's window frame closes round the panel:
// over the menu always, on a colour only with the menu's art, on a picture
// never.
func (g pageGround) framed(a *App) bool {
	return g.overMenu() || g.backdrop == nil && a.flow.menuArt != nil
}

// paintPage puts the ground, plaques and preview under the list or question.
// Window buttons follow the message. The window that owns input comes last.
func (a *App) paintPage(v pageView) (*savePaint, error) {
	page, font, e := v.page, a.flow.menuFont, v.edit
	if font == nil && !page.deferredText {
		return nil, fmt.Errorf("list page has no installed font")
	}
	s := &savePaint{pix: image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))}
	pointer, pointerOK := a.pointerFrame()
	if g := v.ui.connect.overGenerator(); g != nil {
		draw.Draw(s.pix, s.pix.Bounds(), composeChargenPage(g, chargenNone, chargenNone), image.Point{}, draw.Src)
		a.composeConnection(s.pix, font, v, pointer, pointerOK)
		return s, nil
	}
	window := v.ui.mismatch != nil || v.ui.connect.open()
	hover := pointerOK && !window && !v.asking()
	layout := page.saveLayout()
	ink := townShellText
	if page.ink != (color.RGBA{}) {
		ink = page.ink
	}
	button := func(c saveControl, b PageButton) pushButton {
		r := layout.rect(int(c))
		if r.Empty() {
			return pushButton{}
		}
		value := a.flow.saveCaption(b.word, b.Caption)
		if page.fitButtons {
			value = a.flow.menuDisplayText(a.saveTextFit(value, r.Dx()-10))
		}
		inside := hover && pointer.In(r)
		return pushButton{Rect: r, Label: value, Hover: inside, Inside: inside, Disabled: a.flow.controlDisabled(v, c),
			Focus: page.keyboardFocus && e.focus == c, Pressed: v.ui.press.Pressed(v.latchID(c, 0))}
	}
	drawButton := func(b pushButton) {
		if font != nil {
			drawPushButton(s.pix, font, b)
			return
		}
		value, r := b.Label, b.Rect
		b.Label = ""
		drawPushButton(s.pix, nil, b)
		cink := ink
		if b.Disabled {
			cink = loadDisabledText
		}
		s.label(value, r.Min.X+(r.Dx()-a.saveTextWidth(value))/2, r.Min.Y+5, cink)
	}
	ground := page.pageGround
	if b := ground.backdrop; b != nil && v.list != nil {
		if top, _ := v.list.Visible(); top > 0 {
			pitch := page.rowPitch
			if pitch <= 0 {
				face := page.rowFont
				if face == nil {
					face = font
				}
				pitch = listRowPitch(face)
			}
			backdrop := *b
			backdrop.scroll = top * pitch
			ground.backdrop = &backdrop
		}
	}
	ground.paint(a, s.pix)
	commands := make([]pushButton, 0, len(page.Buttons)+1)
	var plaques []panelButton
	if art := page.plaques; art != nil {
		plaques = make([]panelButton, len(art.Layout.Detail.Commands))
	}
	command := func(c saveControl, b PageButton) {
		state := button(c, b)
		if state.Rect.Empty() {
			return
		}
		if plaques != nil {
			plaques[b.plaque] = panelButton{Captions: []string{state.Label}, Hover: state.Hover && !state.Disabled,
				Inside: state.Inside, Pressed: state.Pressed, Disabled: state.Disabled}
		} else {
			commands = append(commands, state)
		}
	}
	for i, c := range pageButtonControls {
		b := page.Buttons[i]
		if v.confirmingInPage() && page.confirmRows > 0 {
			if c == saveWriteControl && v.ui.remove != nil || c == saveDeleteControl && v.ui.remove == nil {
				continue
			}
			b = page.confirmButtons[i]
		}
		command(c, b)
	}
	command(saveRenameControl, page.rename)
	if art := page.plaques; art != nil {
		panel := generatorCommandPanel(art.Layout, art, plaques)
		panel.drawBody(s.pix)
		panel.drawButtons(s.pix, page.rowFont)
	}
	if page.preview != nil {
		sheet, ok := a.flow.characterSheet(v)
		page.preview.draw(s.pix, page.rowFont, sheet, ok)
	}
	if page.fill.A != 0 {
		drawFrame(s.pix, panelFrame(page.Panel, page.fill, page.border))
	}
	if page.framed(a) {
		drawFrame(s.pix, windowFrame(page.windowPanel(), a.flow.menuArt))
	}
	label := func(value string, at image.Point, c color.RGBA) {
		if page.deferredText || font == nil {
			s.label(value, at.X, at.Y, c)
		} else {
			font.Draw(s.pix, value, at.X, at.Y, c)
		}
	}
	caption := func(t PageText) {
		t = v.captionInk(t)
		value := a.flow.saveCaption(t.word, t.Text)
		if !t.Box.Empty() {
			drawTownShellText(s.pix, font, value, t.Box, t.Ink)
		} else {
			label(value, t.At, t.Ink)
		}
	}
	for _, t := range v.captions() {
		caption(t)
	}
	if v.confirmingInPage() {
		if page.confirmRows > 0 {
			heading := page.confirmHeading
			if v.ui.remove != nil {
				heading = page.deleteHeading
			}
			caption(heading)
			a.clampConfirmationScroll(v)
			lines := a.confirmationLines(v)
			for i := 0; i < page.confirmRows && e.confirmTop+i < len(lines); i++ {
				label(lines[e.confirmTop+i], page.confirmAt.Add(image.Pt(0, i*page.confirmPitch)), ink)
			}
			if len(lines) > page.confirmRows {
				caption(page.scrollHint)
			}
		} else {
			a.drawPageQuestion(s.pix, font, v)
		}
	} else {
		for _, c := range []saveControl{saveDirectoryControl, saveNameControl} {
			r := layout.rect(int(c))
			if r.Empty() {
				continue
			}
			value := *v.nameField()
			if c == saveDirectoryControl {
				value = e.request.Directory
			}
			runes := []rune(value)
			start := 0
			textH := listFallbackPitch - listPitchExtra
			if font != nil {
				textH = font.Height()
			}
			field := editField{Rect: r, TextH: textH, Focus: !page.keyboardFocus || e.focus == c, Phase: a.blink.on()}
			if field.Focus {
				caret := min(e.caret, len(runes))
				for start < caret && a.saveTextWidth(string(runes[start:caret])) > r.Dx()-16 {
					start++
				}
				field.Caret = a.saveTextWidth(string(runes[start:caret]))
				if e.selectedText {
					field.SelTo = a.saveTextWidth(string(runes[start:]))
				}
			}
			shown := a.saveTextFit(string(runes[start:]), r.Dx()-12)
			drawEditField(s.pix, field, func(at image.Point) {
				if font != nil {
					font.Draw(s.pix, a.flow.menuDisplayText(shown), at.X, at.Y, ink)
				} else {
					s.label(shown, at.X, at.Y, ink)
				}
			})
		}
		for i, c := range []saveControl{saveOpenControl, saveUpControl} {
			if !page.Navigation[i].Rect.Empty() {
				drawButton(button(c, page.Navigation[i]))
			}
		}
		if v.list != nil {
			box := a.pageListBox(v)
			rowFont := font
			if page.rowFont != nil {
				rowFont = page.rowFont
			}
			if rowFont != nil {
				a.drawPageList(s.pix, rowFont, v, func(row, width int) string { return a.pageRowText(v, row, width) })
			} else {
				drawEditField(s.pix, listWell(box), nil)
				top, count := v.list.Visible()
				for i := 0; i < count; i++ {
					s.label(a.saveTextFit(v.list.Rows()[top+i].Text, box.Rect.Dx()-2*listTextX),
						box.Row(i).Min.X+listTextX, box.Row(i).Min.Y+listTextY, townShellText)
				}
				drawVScrollBar(s.pix, a.media.scroll, listBar(box, v.list).withPointer(pointer, pointerOK))
			}
			if v.list.Len() == 0 && page.empty.word != "" {
				caption(page.empty)
			}
			if entry, _, ok := v.selected(); ok && page.detail.At != (image.Point{}) {
				t := page.detail
				t.Text = a.saveTextFit(entry.Label, 560)
				caption(t)
			}
		}
		for _, block := range page.blocks {
			for i, line := range a.saveLines(a.flow.saveCaption(block.word, ""), block.width) {
				if i >= block.rows {
					break
				}
				label(line, block.at.Add(image.Pt(0, i*block.pitch)), ink)
			}
		}
	}
	v.role().side.draws(a, s.pix, font, v, pointer, hover)
	if !page.Message.Empty() {
		a.drawPageMessage(s.pix, font, v)
	}
	for _, b := range commands {
		drawButton(b)
	}
	if v.ui.connect.open() {
		a.composeConnection(s.pix, font, v, pointer, pointerOK)
	} else if window {
		w := v.ui.mismatch
		w.compose(s.pix, font, page.Panel, a.flow.menuArt, a.media.scroll, a.modMismatchDisplay, pointer, pointerOK)
	} else if v.asking() {
		w := &v.ui.question
		w.compose(s.pix, font, page.Panel, a.flow.menuArt, a.media.scroll, func(s string) string { return s }, pointer, pointerOK)
	}
	return s, nil
}

// confirmationLines are the lines the page's confirmation lists: the file a
// deletion removes, or the files a write creates or replaces.
func (a *App) confirmationLines(v pageView) []string {
	e := v.edit
	if v.ui.remove != nil {
		return a.saveLines(e.removePath, v.page.confirmWidth)
	}
	if e.prepared == nil {
		return nil
	}
	w := a.flow.saveWords()
	var lines []string
	for _, path := range e.prepared.Paths {
		verb := w.Create
		for _, existing := range e.prepared.Existing {
			if path == existing {
				verb = w.Replace
				break
			}
		}
		lines = append(lines, verb)
		lines = append(lines, a.saveLines(path, v.page.confirmWidth)...)
		lines = append(lines, "")
	}
	return lines
}

func (a *App) clampConfirmationScroll(v pageView) {
	if v.page.confirmRows == 0 {
		return
	}
	v.edit.confirmTop = max(0, min(v.edit.confirmTop, len(a.confirmationLines(v))-v.page.confirmRows))
}

// captionInk gives a caption its default or focus ink.
func (v pageView) captionInk(t PageText) PageText {
	if t.Ink == (color.RGBA{}) {
		t.Ink = townShellText
	}
	if t.Focus && v.listFocus() {
		t.Ink = loadSelectedText
	}
	return t
}

// captions are the texts that show now; the list heading hides while asking.
func (v pageView) captions() []PageText {
	var texts []PageText
	for _, t := range v.page.Texts {
		if !t.Listing || !v.confirmingInPage() {
			texts = append(texts, v.captionInk(t))
		}
	}
	return texts
}

// drawPageQuestion draws the in-page delete question.
func (a *App) drawPageQuestion(pix *image.RGBA, font *text.Font, v pageView) {
	c := v.page.Confirm
	font.Draw(pix, strings.ReplaceAll(c.Before, "#", " "), c.At.X, c.At.Y, townShellText)
	if entry, _, ok := v.selected(); ok {
		font.Draw(pix.SubImage(c.Label).(*image.RGBA), a.flow.menuDisplayText(a.fitLoadText(entry.Label, c.Label.Dx()-6)),
			c.Label.Min.X+3, c.Label.Min.Y+2, loadSelectedText)
	}
}

// pageRowText is row's text as the font receives it. A column page keeps the
// tab between cells, so each cell is encoded alone and the list splits them.
func (a *App) pageRowText(v pageView, row, width int) string {
	value := v.list.Rows()[row].Text
	if len(v.page.Columns) > 0 {
		cells := strings.Split(value, "\t")
		for i, cell := range cells {
			cells[i] = a.flow.menuDisplayText(a.drawableLoadText(cell))
		}
		return strings.Join(cells, "\t")
	}
	if v.page.fileNames {
		return a.flow.menuDisplayText(a.saveTextFit(value, width))
	}
	return a.flow.menuDisplayText(a.fitLoadText(value, width))
}

// drawPageList draws the list.
func (a *App) drawPageList(pix *image.RGBA, font *text.Font, v pageView, rowText listRowText) {
	pointer, pointerOK := a.pointerFrame()
	pointerOK = pointerOK && v.ui.mismatch == nil && !v.ui.connect.open() && !v.asking()
	drawListBox(pix, font, a.media.scroll, a.pageListBox(v), v.list, rowText, pointer, pointerOK)
}

// drawPageMessage wraps the refusal or detail below the list.
func (a *App) drawPageMessage(pix *image.RGBA, font *text.Font, v pageView) {
	message := a.flow.pageMessage(v)
	if message == "" {
		return
	}
	y := v.page.Message.Min.Y
	if !v.confirmingInPage() {
		y = max(y, a.pageListBox(v).Rect.Max.Y+2)
	}
	for i, line := range noticeFlowLines(font, a.flow.menuDisplayText(message), v.page.Message.Dx()) {
		if i >= 2 {
			break
		}
		font.Draw(pix, string(line), v.page.Message.Min.X, y+i*(font.Height()+1), townShellText)
	}
}

func (a *App) loadMessage() string {
	if a.flow.msg != "" {
		return a.flow.msg
	}
	if a.flow.screen != ScreenLoad {
		return ""
	}
	return a.flow.pageMessage(a.flow.loadView())
}

// pageMessage is the refusal, else the selected save's detail, else its
// label.
func (f *flow) pageMessage(v pageView) string {
	if f.msg != "" {
		return f.msg
	}
	entry, _, ok := v.selected()
	if !ok || v.page.RowHint {
		return ""
	}
	if entry.Detail != "" {
		return entry.Detail
	}
	return entry.Label
}

// The installed font is proportional, so a row is clipped by measured pixels
// inside the shared row rectangles. The disk token is never clipped.
func (a *App) fitLoadText(value string, width int) string {
	value = a.drawableLoadText(value)
	measure := func(s string) int {
		w, _ := a.flow.menuFont.Measure(a.flow.menuDisplayText(s))
		return w
	}
	return textfit.Spec{Measure: measure, Unit: textfit.Rune, Side: textfit.End}.Fit(value, width)
}

// drawableLoadText is value as the menu font can show it. The EN font's
// non-ASCII records do not reproduce Unicode Cyrillic, so it shows '?' for
// them; the exact UTF-8 disk token is kept apart.
func (a *App) drawableLoadText(value string) string {
	if locale.FontRemaps(a.flow.menuFont.Selector) {
		return value
	}
	var ascii strings.Builder
	for _, r := range value {
		if r > 0x7e {
			r = '?'
		}
		ascii.WriteRune(r)
	}
	return ascii.String()
}
