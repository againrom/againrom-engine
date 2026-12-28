package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
	"againrom/pkg/render/textfit"
)

// EndingView supplies the campaign ending and the independent main-menu hall.
// Hall rows retain their source order. This interface awards no score.
type EndingView struct {
	Hero           string
	Gold           int
	Score          int32
	HasScore       bool
	Recorded       bool
	Credits        []string
	Hall           []EndingHallRow
	HallAvailable  bool
	HallProblem    string
	HallBackground *image.RGBA
	HallOK         [2]*image.RGBA // under the pointer, pressed
	HallFont       *text.Font
}

type EndingHallRow struct {
	Name  string
	Score int32
}

// endingSeams are the installed callbacks of the ending: the campaign ending
// source, the main-menu hall source, the credits roll opener and the campaign
// reset that ends the ending.
type endingSeams struct {
	endingSource func() (EndingView, bool)
	hallSource   func() EndingView
	rollOpener   func() bool
	endingExit   func()
}

type endingWords struct {
	Title, Hall, Credits, Menu, Back, Previous, Next, Gold    string
	MissingHall, MissingCredits, EmptyHall                    string
	Score, UnknownScore, RecordedHall, PendingHall, RetryHall string
}

func (f *flow) endingWords() endingWords {
	return endingWords{Title: f.word("ending.title"), Hall: f.word("ending.hall"), Credits: f.word("ending.credits"),
		Menu: f.word("ending.menu"), Back: f.word("ending.back"), Previous: f.word("ending.previous"),
		Next: f.word("ending.next"), Gold: f.word("ending.gold"), MissingHall: f.word("ending.missing_hall"),
		MissingCredits: f.word("ending.missing_credits"), EmptyHall: f.word("ending.empty_hall"),
		Score: f.word("ending.score"), UnknownScore: f.word("ending.unknown_score"),
		RecordedHall: f.word("ending.recorded_hall"), PendingHall: f.word("ending.pending_hall"),
		RetryHall: f.word("ending.retry_hall")}
}

// SetCampaignEndingExit installs the campaign reset that runs when the hall
// ends the ending.
func (a *App) SetCampaignEndingExit(exit func()) { a.flow.endingSeams.endingExit = exit }

func (a *App) SetCampaignEnding(source func() (EndingView, bool)) {
	a.flow.endingSeams.rollOpener = func() bool {
		if a.media.credits == nil {
			return false
		}
		a.openCredits(ScreenEnding)
		return true
	}
	if source == nil {
		a.flow.endingSeams.endingSource = nil
		return
	}
	a.flow.endingSeams.endingSource = func() (EndingView, bool) {
		view, complete := source()
		if complete {
			credits := strings.Join(view.Credits, "\n")
			view.Credits = nil
			if strings.TrimSpace(credits) != "" {
				view.Credits = a.saveLines(credits, 544)
			}
		}
		return view, complete
	}
}

func (a *App) SetHallOfFame(source func() EndingView) { a.flow.endingSeams.hallSource = source }

func (f *flow) showHallOfFame() {
	if f.endingSeams.hallSource == nil {
		return
	}
	f.hallFromMenu = true
	f.endingToHall()
	f.clearMessage()
	f.setScreen(ScreenEnding)
}

func (v *EndingView) pendingResult() bool { return v.HasScore && !v.Recorded }

func (f *flow) showCampaignEnding() bool {
	if f.endingSeams.endingSource == nil {
		return false
	}
	view, complete := f.endingSeams.endingSource()
	if !complete {
		return false
	}
	f.ending = view
	f.hallFromMenu = false
	f.endingPage, f.endingTop, f.endingPress = 2, 0, windowRun{}
	f.clearMessage()
	// The ending runs the credits and then the hall (FAME-029). Without a
	// credits roll the ending's own text page stands in for it.
	if f.endingSeams.rollOpener != nil && f.endingSeams.rollOpener() {
		return true
	}
	f.endingPage = 1
	f.setScreen(ScreenEnding)
	return true
}

// endingBack leaves the ending's current page. The credits text page leads to
// the hall; the hall's own button leaves the ending; the menu's hall view
// returns to the menu.
func (f *flow) endingBack() {
	switch {
	case f.hallFromMenu:
		f.hallFromMenu = false
		f.toMenu()
	case f.endingPage == 1:
		f.endingToHall()
	default:
		f.endingLeave()
	}
}

// endingToHall refreshes the view, which retries an unrecorded result, and
// shows the hall page.
func (f *flow) endingToHall() {
	if (!f.hallFromMenu || f.ending.pendingResult()) && f.endingSeams.endingSource != nil {
		if view, complete := f.endingSeams.endingSource(); complete {
			f.ending, f.hallFromMenu = view, false
		}
	}
	if f.hallFromMenu {
		f.ending = f.endingSeams.hallSource()
	}
	f.endingPage, f.endingTop, f.endingPress = 2, 0, windowRun{}
}

// endingLeave ends the campaign: the terminal route resets it and returns to
// the main menu (FAME-029, SAV-971).
func (f *flow) endingLeave() {
	if f.endingSeams.endingExit != nil {
		f.endingSeams.endingExit()
	}
	f.toMenu()
}

func (f *flow) endingRows() ([]string, int) {
	if f.endingPage == 1 {
		return f.ending.Credits, 20
	}
	rows := make([]string, len(f.ending.Hall))
	for i, row := range f.ending.Hall {
		rows[i] = row.Name
	}
	if f.hallHasArtButton() {
		return rows, hallFit // one page of every record (R2-ENGINE-6060)
	}
	return rows, 10
}

func (f *flow) endingButtons() []string {
	w := f.endingWords()
	rows, count := f.endingRows()
	if len(rows) <= count {
		return []string{w.Back}
	}
	return []string{w.Back, w.Previous, w.Next}
}

// hallEndRect is the hall's button rectangle: a left-button release inside it
// ends the hall, whether or not the press began there (FAME-029).
var hallEndRect = image.Rect(0x230, 0x1a0, 0x25c, 0x1c0)

// hallOK is the picture over hallEndRect: none, HallOK's first or its second.
type hallOK int

// hallFit is how many of the hall's rows, 24 pixels apart from row 145, start
// inside the 480-pixel frame.
const hallFit = 14

// hallHasArtButton reports the hall layout whose only control is the art's
// own button: a list with more rows than fit takes pages and their buttons.
func (f *flow) hallHasArtButton() bool {
	return f.endingPage == 2 && len(f.ending.Hall) <= hallFit && f.ending.HallBackground != nil
}

func (f *flow) endingButtonRect(index int) image.Rectangle {
	if f.hallHasArtButton() {
		return hallEndRect
	}
	return image.Rect(28+index*148, 430, 168+index*148, 462)
}

func (f *flow) endingActivate(index int) {
	f.endingPress.Clear()
	f.endingOK = 0
	rows, count := f.endingRows()
	switch index {
	case 0:
		f.endingBack()
	case 1:
		f.endingTop = max(0, f.endingTop-count)
	case 2:
		f.endingTop = min(max(0, len(rows)-count), f.endingTop+count)
	}
}

func (a *App) stepEnding(in appInput) {
	f := a.flow
	if in.Unfocused {
		f.endingPress.Clear()
		return
	}
	window := f.endingWindow()
	window.Sound = a.endingClick
	f.endingPress.keys(window, in)
	rows, count := f.endingRows()
	keys := in
	keys.Up, keys.Down = false, false // the arrows move the button focus
	f.endingTop = textTop(endingList, keys, f.endingTop, count, max(0, len(rows)-count))
	if id, enter := f.endingPress.enter(window, in); enter {
		f.endingActivate(id)
		return
	}
	p, ok := a.windowToNativeFrame(in.CursorX, in.CursorY)
	hit, over := window.at(p, ok)
	// The art's button shows only under the pointer, pressed while the left
	// button is down there (MENU-533, R2-ENGINE-6061).
	f.endingOK = 0
	if over && f.hallHasArtButton() {
		f.endingOK = 1
		if in.PrimaryPressed || in.Viewer.PrimaryDown {
			f.endingOK = 2
		}
	}
	if id, activate := f.endingPress.point(window, in, hit, over); activate {
		f.endingActivate(id)
	}
}

// endingWindow is the ending page's buttons; the arrows walk them too. The
// hall with its art ends on any release over its button (FAME-029, FAME-031,
// MENU-533, R2-ENGINE-6061).
func (f *flow) endingWindow() windowSpec {
	s := windowSpec{Arrows: true}
	if f.hallHasArtButton() {
		s.Release = releaseAlone
	}
	for i := range f.endingButtons() {
		s.Controls = append(s.Controls, controlSpec{ID: i, Rect: f.endingButtonRect(i)})
	}
	return s
}

// endingClick is the sound of a press on an ending button. The hall's Ok asks
// for ok.wav, unless it plays (VIDEO-SFX-060, MENU-533).
func (a *App) endingClick(id int) {
	if id == 0 && a.flow.endingPage == 2 {
		a.hallSounds.RequestFor("hall-of-fame", a.soundPlayer, a.namedSounds(), a.interfaceGenerator.OKSound())
		return
	}
	a.controlClick(id)
}

func (a *App) endingPaint() *savePaint {
	f, w := a.flow, a.flow.endingWords()
	p := &savePaint{pix: image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))}
	draw.Draw(p.pix, p.pix.Bounds(), image.NewUniform(pickerBackground), image.Point{}, draw.Src)
	ink, scoreInk, shadow := gameMenuText, gameMenuText, false
	if f.endingPage == 2 && f.ending.HallBackground != nil {
		draw.Draw(p.pix, p.pix.Bounds(), f.ending.HallBackground, image.Point{}, draw.Src)
		if f.endingOK > 0 && f.hallHasArtButton() {
			drawPicture(p.pix, f.ending.HallOK[f.endingOK-1], hallEndRect.Min, hallEndRect, pictureSrc)
		}
		ink, scoreInk, shadow = color.RGBA{R: 65, G: 47, B: 20, A: 255}, color.RGBA{R: 101, G: 39, B: 61, A: 255}, true
	} else {
		drawFrame(p.pix, panelFrame(image.Rect(20, 20, 620, 416), pickerBackground, saveFocusColor))
		title := w.Title
		if f.endingPage == 1 {
			title = w.Credits
		}
		if f.endingPage == 2 {
			title = w.Hall
		}
		p.label(title, 46, 42, saveFocusColor)
	}
	cell := func(s string, x, y int, c color.RGBA) {
		if shadow {
			p.label(s, x+1, y+1, color.RGBA{A: 255})
		}
		p.label(s, x, y, c)
	}
	label := func(s string, x, y, width int) { cell(a.fitEndingText(s, width), x, y, ink) }
	rows, count := f.endingRows()
	top := min(f.endingTop, max(0, len(rows)-count))
	x, y, pitch, width := 48, 86, 15, 544
	if f.endingPage == 2 {
		x, y, pitch, width = 145, 145, 24, 342
	}
	for i := 0; i < count && top+i < len(rows) && y+i*pitch < frame.H; i++ {
		if f.endingPage == 2 {
			row := f.ending.Hall[top+i]
			// The places and inks are R2-ENGINE-6060's; a name is not cut.
			cell(fmt.Sprintf("%d.", top+i+1), 145, y+i*pitch, ink)
			cell(row.Name, 175, y+i*pitch, ink)
			score := hallScoreText(row.Score)
			cell(score, 485-a.endingTextWidth(score), y+i*pitch, scoreInk)
		} else {
			label(rows[top+i], x, y+i*pitch, width)
		}
	}
	if len(rows) == 0 {
		note := w.MissingCredits
		if f.endingPage == 2 {
			note = w.MissingHall
			if f.ending.HallProblem != "" {
				note = f.ending.HallProblem
			} else if f.ending.HallAvailable {
				note = w.EmptyHall
			}
		}
		label(note, x, y, width)
	}
	if f.endingPage == 2 && !f.hallFromMenu && f.ending.pendingResult() {
		note := w.PendingHall
		if len(rows) > 0 && f.ending.HallProblem != "" {
			note = f.ending.HallProblem
		}
		label(note, 145, 380, 342)
	}
	focus := f.endingPress.focused(f.endingWindow())
	for i, name := range f.endingButtons() {
		if f.hallHasArtButton() {
			continue
		}
		r := f.endingButtonRect(i)
		border := gameMenuText
		if i == focus {
			border = saveFocusColor
		}
		drawFrame(p.pix, panelFrame(r, pickerBackground, border))
		p.label(a.fitEndingText(name, r.Dx()-12), r.Min.X+6, r.Min.Y+8, gameMenuText)
	}
	return p
}

// hallScoreText is a row's score in grouped decimal digits; a zero score
// prints as 0 (FAME-SCORE-004).
func hallScoreText(score int32) string { return GroupDigits(int64(score)) }

func (a *App) fitEndingText(value string, width int) string {
	if a.endingFont() == nil {
		return value
	}
	return textfit.Spec{Measure: a.endingTextWidth, Unit: textfit.Rune, Side: textfit.End}.Fit(value, width)
}

func (a *App) endingFont() *text.Font {
	if a.flow.endingPage == 2 && a.flow.ending.HallFont != nil {
		return a.flow.ending.HallFont
	}
	return a.flow.menuFont
}

func (a *App) endingTextWidth(s string) int {
	if font := a.endingFont(); font != nil {
		width, _ := font.Measure(a.flow.menuDisplayText(s))
		return width
	}
	return len(s) * 8
}

func (a *App) composeEndingScreen() (*image.RGBA, error) {
	font := a.endingFont()
	if font == nil {
		return nil, fmt.Errorf("ending has no installed font")
	}
	p := a.endingPaint()
	for _, label := range p.texts {
		font.Draw(p.pix, a.flow.menuDisplayText(label.text), label.at.X, label.at.Y, label.color)
	}
	return p.pix, nil
}

func (a *App) drawEnding() {
	a.hasMenu = false
	if pix, err := a.composeEndingScreen(); err == nil {
		a.writeCanvas(pix)
		return
	}
	p := a.endingPaint()
	a.writeCanvas(p.pix)
	for _, label := range p.texts {
		a.printCanvas(label.text, label.at.X, label.at.Y)
	}
}

func (a *App) headlessEnding(target string) error {
	labels := a.flow.endingButtons()
	index, err := headlessMatch(target, "ending buttons", len(labels), func(i int) bool { return headlessSame(target, labels[i]) })
	if err != nil {
		return err
	}
	if index < 0 {
		return fmt.Errorf("ending has no control %q", target)
	}
	for i := 0; i < len(labels) && a.flow.endingPress.focused(a.flow.endingWindow()) != index; i++ {
		if err := a.HeadlessKey("down"); err != nil {
			return err
		}
	}
	return a.HeadlessKey("enter")
}
