package ui

import (
	"image"
	"strings"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
)

// TownBoxScreen is the optional seam for a notice box over the town page:
// TownBox is the open box's text, empty for none, and CloseTownBox closes it.
// The box is a text window of the one notice builder with one Ok; Enter,
// Escape and Ok close it and the page stays as it was.
type TownBoxScreen interface {
	TownBox() string
	CloseTownBox()
}

// townBoxShape is the box's text window, centred on the town page.
var townBoxShape = Dialog{ShapeSize: image.Pt(432, 208), TextTop: 40, TextWidth: 384, LinePitch: 17,
	AnswerSize: image.Pt(82, 24), AnswerBottom: 28}

var townBoxPanel = image.Rect(0, 0, frame.W, frame.H)

// townBox is the open box's window and the text it was built for.
type townBox struct {
	run  *dialogRun
	text string
}

// townBoxRun is the open box's window, built again when the town's text
// changes; nil when the town shows no box.
func (f *flow) townBoxRun() *dialogRun {
	s, ok := f.town.(TownBoxScreen)
	body := ""
	if ok {
		body = s.TownBox()
	}
	if body == "" {
		f.townBox = townBox{}
		return nil
	}
	if f.townBox.run == nil || f.townBox.text != body {
		d := townBoxShape
		for _, line := range strings.Split(body, "\n") {
			d.Runs = append(d.Runs, noticeRow{{Text: strings.TrimRight(line, "\r")}})
		}
		d.Answers = dialogAnswers(f.connectionWords().OK)
		f.townBox = townBox{run: &dialogRun{Dialog: d}, text: body}
	}
	return f.townBox.run
}

// closeTownBox closes the open box and reports whether one was open.
func (f *flow) closeTownBox() bool {
	if f.townBoxRun() == nil {
		return false
	}
	f.town.(TownBoxScreen).CloseTownBox()
	f.townBox = townBox{}
	return true
}

// stepTownBox drives the open box and reports whether one was open: Enter
// and a released Ok close it.
func (a *App) stepTownBox(in appInput) bool {
	b := a.flow.townBoxRun()
	if b == nil {
		return false
	}
	p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
	if _, done := b.step(in, p, ok, b.layout(a.flow.menuFont, townBoxPanel), len(b.Runs)); done {
		a.flow.closeTownBox()
	}
	return true
}

// composeTownBox draws the open box over the composed town page.
func (a *App) composeTownBox(dst *image.RGBA, font *text.Font) {
	if b := a.flow.townBoxRun(); b != nil {
		b.compose(dst, font, townBoxPanel, a.flow.menuArt, a.media.scroll, connectDisplay, a.townCursor, a.hasTownCursor)
	}
}

// HeadlessTownBox is the open town box as a scenario reads it: its rows and
// answers.
func (a *App) HeadlessTownBox() (rows, answers []string, open bool) {
	if a == nil || a.flow == nil || a.flow.screen != ScreenTown {
		return nil, nil, false
	}
	b := a.flow.townBoxRun()
	if b == nil {
		return nil, nil, false
	}
	for _, row := range b.Runs {
		rows = append(rows, row[0].Text)
	}
	return rows, answerLabels(b.Answers), true
}
