package ui

import (
	"image"
	"image/color"
	"image/draw"
	"strings"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
	"againrom/pkg/render/textsmooth"
	"github.com/hajimehoshi/ebiten/v2"
)

// The objectives sheet stands on the dialog base, asked for at 576x500
// (MENU-516). Relative to it: the title at y 48..64 between x 40 and 40 from
// the right, the briefing from y 68 (R2-ENGINE-5828), the scroll bar 24 wide
// at x 422 with the text ending at its left edge, and the 96x24 button
// centred with its top 60 from the bottom (MENU-079).
const (
	questAskW, questAskH = 576, 500
	questTextLeft        = 40
	questTitleTop        = 48
	questTextTop         = 68
	questBarW            = 24
	questBarInset        = 66
	questButtonW         = 96
	questButtonH         = 24
	questButtonUp        = 60
	// questGrowth is what the base adds under the last line or row before it
	// snaps the height (R2-ENGINE-888).
	questGrowth = 40
)

func (a *App) SetGameMenuArt(art *MenuPanelArt) {
	a.flow.menuArt = art
	if a.flow.viewer != nil {
		a.flow.viewer.SetDialogFrame(art)
	}
}

// questLines is the briefing's lines as the sheet draws them.
func (f *flow) questLines() []string { return f.questLayout().Lines }

func (f *flow) questBriefing(width int) []string {
	s := strings.TrimSpace(f.menuContext.Objective)
	if s == "" && len(f.menuContext.Objectives) != 0 {
		return nil
	}
	if s == "" {
		s = f.word("quest.empty")
	}
	if f.menuFont == nil {
		return gameMenuTextLines(s)
	}
	paras := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	// Title, blank line, body: the title and the body's first line indent.
	titled := len(paras) > 2 && strings.TrimSpace(paras[0]) != "" &&
		strings.TrimSpace(paras[1]) == "" && strings.TrimSpace(paras[2]) != ""
	var lines []string
	for i, para := range paras {
		if titled && i == 1 {
			continue
		}
		wrapped := shopTipLines(f.menuFont, f.menuDisplayText(para), width)
		if titled && i <= 2 {
			wrapped[0] = questIndent + wrapped[0]
		}
		lines = append(lines, wrapped...)
	}
	return lines
}

const questIndent = " "

// questLayout is the objectives window as drawn. Below the briefing stands
// one row per shown objective: its 24x24 mark at x 48..72 from y - 3 beside
// its text, wrapped from x 80 to 48 short of the right edge, the first row
// 16 below the briefing's last drawn line and 10 px between rows
// (R2-ENGINE-888). The height snaps to what the text and the rows need. A
// briefing longer than the first height holds keeps that height and scrolls
// (MENU-516); Visible is the number of its lines on the sheet.
type questLayout struct {
	Panel, Button, Bar, Title image.Rectangle
	Body                      image.Point
	Lines                     []string
	Visible                   int
	Rows                      []questRowLayout
}

// questRowInks is the text ink of an objective row by its mark frame: the
// brightest entry of the style ramp its state selects, grey 17i for frame 1,
// (255i, 64i, 64i)/15 for frame 2 and grey 14i for frame 0 (R2-ENGINE-4139). A
// row with no mark keeps the previous row's ink; the first such row the
// panel's own (R2-ENGINE-888).
var questRowInks = [...]color.RGBA{
	0: {210, 210, 210, 255},
	1: {255, 255, 255, 255},
	2: {255, 64, 64, 255},
}

// questRowLayout is one objective row: its mark frame and rectangle, and its
// text lines from Text down at questRowPitch.
type questRowLayout struct {
	Mark     int
	MarkRect image.Rectangle
	Text     image.Point
	Lines    []string
}

func (f *flow) questPitch() int {
	if f.menuFont == nil {
		return 16
	}
	return max(1, f.menuFont.Height()+2)
}

// questRowPitch is the line height of an objective row's text: the font's
// height plus 4 (R2-ENGINE-5316).
func (f *flow) questRowPitch() int { return f.questPitch() + 2 }

func (f *flow) questLayout() questLayout {
	pitch := f.questPitch()
	first := newDialogGeometry(questAskW, questAskH)
	w, below := first.W(), 0
	texts := make([][]string, len(f.menuContext.Objectives))
	for i, o := range f.menuContext.Objectives {
		texts[i] = f.questRowLines(o.Text, w-128)
		below += len(texts[i])*f.questRowPitch() + 10
	}
	if below != 0 {
		below += 16
	}
	l := questLayout{Lines: f.questBriefing(w - 2*questTextLeft)}
	// The tallest text whose snapped height is still the first one.
	room := max(1, (first.Dy()-dialogSnapBaseH+dialogSnapTileH-1-questGrowth-questTextTop-below)/pitch)
	l.Visible = min(len(l.Lines), room)
	if len(l.Lines) > room {
		l.Lines = f.questBriefing(w - questBarInset - questTextLeft)
	}
	bottom := questTextTop + l.Visible*pitch
	g := newDialogGeometry(questAskW, (bottom+below+questGrowth)/dialogSnapTileH*dialogSnapTileH+dialogSnapBaseH)
	if g.Dy() > frame.H+dialogShadowBand {
		g = newTopDialogGeometry(questAskW, g.Dy())
	}
	at := func(x, y int) image.Point { return g.Min.Add(image.Pt(x, y)) }
	h := g.Dy()
	l.Panel = g.Body()
	l.Button = g.Rect((w-questButtonW)/2, h-questButtonUp, (w+questButtonW)/2, h-questButtonUp+questButtonH)
	l.Bar = g.Rect(w-questBarInset, questTextTop, w-questBarInset+questBarW, bottom)
	l.Title = g.Rect(questTextLeft, questTitleTop, w-questTextLeft, questTitleTop+16)
	l.Body = at(questTextLeft, questTextTop)
	y := bottom + 16
	for i, o := range f.menuContext.Objectives {
		l.Rows = append(l.Rows, questRowLayout{Mark: o.Mark, MarkRect: g.Rect(48, y-3, 72, y+21), Text: at(80, y), Lines: texts[i]})
		y += len(texts[i])*f.questRowPitch() + 10
	}
	return l
}

// questRowLines is an objective's text wrapped to width; a text of line
// breaks alone keeps one empty line.
func (f *flow) questRowLines(s string, width int) []string {
	var lines []string
	for _, para := range strings.Split(strings.ReplaceAll(strings.TrimSpace(s), "\r\n", "\n"), "\n") {
		if f.menuFont == nil {
			lines = append(lines, para)
			continue
		}
		for _, line := range questRowRule.plain(lineBox{Measure: boxOf(f.menuFont), Width: width}, f.menuDisplayText(para)) {
			lines = append(lines, strings.TrimRight(line, " "))
		}
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

func (f *flow) questRows() []gameMenuRow {
	rows := []gameMenuRow{{Label: f.words.QuestHeading, Literal: true, Status: true}}
	l := f.questLayout()
	for _, line := range l.Lines {
		rows = append(rows, gameMenuRow{Label: line, Literal: true, Status: true})
	}
	for _, r := range l.Rows {
		for _, line := range r.Lines {
			rows = append(rows, gameMenuRow{Label: line, Literal: true, Status: true})
		}
	}
	label := f.words.NoticeButton
	if label == "" {
		label = "OK"
	}
	return append(rows, gameMenuRow{Label: label, Literal: true, Action: gameMenuPageReturn, Enabled: true})
}

func (a *App) questPicture() *image.RGBA {
	f := a.flow
	pix := image.NewRGBA(image.Rect(0, 0, frame.W, frame.H))
	l := f.questLayout()
	drawDialog(pix, f.menuFont, Dialog{Box: pix.Bounds(), Frames: []dialogFrame{f.menuPlacement().frame(windowFrame(f.windowPanel(windowQuest), f.menuArt))}})
	for _, r := range l.Rows {
		if mark := f.menuArt.objectiveMark(r.Mark); mark != nil {
			draw.Draw(pix, image.Rectangle{Min: r.MarkRect.Min, Max: r.MarkRect.Min.Add(mark.Bounds().Size())}, mark, mark.Bounds().Min, draw.Over)
		}
	}
	font := f.menuFont
	if font == nil {
		return pix
	}
	label := func(s string, x, y int, ink color.RGBA) {
		font.Draw(pix, s, x+1, y+1, color.RGBA{A: 255})
		font.Draw(pix, s, x, y, ink)
	}
	titleW, _ := font.Measure(f.words.QuestHeading)
	label(f.words.QuestHeading, l.Title.Min.X+(l.Title.Dx()-titleW)/2, l.Title.Min.Y, townShellText)
	lines := l.Lines
	pitch := f.questPitch()
	count := l.Visible
	top := min(max(0, f.questTop), max(0, len(lines)-count))
	for i := 0; i < count && top+i < len(lines); i++ {
		label(lines[top+i], l.Body.X, l.Body.Y+i*pitch, townShellText)
	}
	ink := townShellText
	for _, r := range l.Rows {
		if r.Mark >= 0 && r.Mark < len(questRowInks) {
			ink = questRowInks[r.Mark]
		}
		for i, line := range r.Lines {
			label(line, r.Text.X, r.Text.Y+i*f.questRowPitch(), ink)
		}
	}
	pointer, pointerOK := a.pointerFrame()
	if len(lines) > count {
		drawVScrollBar(pix, a.media.scroll, lineBar(l.Bar, top, len(lines), count).withPointer(pointer, pointerOK))
	}
	rows := f.questRows()
	inside := pointerOK && pointer.In(l.Button)
	drawPushButton(pix, font, pushButton{Rect: l.Button, Label: rows[len(rows)-1].Label, Literal: true,
		Hover: inside, Inside: inside, Pressed: f.questPress.Pressed(0)})
	return pix
}

// QuestObjectivePanel exposes the same CPU composition uploaded by Draw.
func (a *App) QuestObjectivePanel() *image.RGBA {
	if a == nil || a.flow == nil || a.flow.screen != ScreenGameMenu {
		return nil
	}
	if a.flow.menuPageRow().window != windowQuest {
		return nil
	}
	return a.questPicture()
}

func (a *App) paintCurrentGameMenu(dst *ebiten.Image) {
	since := markCapture()
	if pic := a.GameMenuPanel(); pic != nil {
		blit := pic
		if a.textSmoothingEnabled && a.gameMenuAcknowledgement() != "" {
			var status []text.DrawCall
			calls := text.Stream()
			for i := since; i < len(calls); i++ {
				if calls[i].Y == pickerMessageY {
					status = append(status, calls[i])
					calls[i].Erased = true
				}
			}
			if len(status) > 0 {
				blit = image.NewRGBA(pic.Bounds())
				copy(blit.Pix, pic.Pix)
				textsmooth.Erase(blit, status)
			}
		}
		dst.DrawImage(ebiten.NewImageFromImage(blit), nil)
		a.menuLog.over(pic, image.Point{})
		return
	}
	paintGameMenu(dst, a.flow.menuFont, a.flow.menuPanelSurface(), a.flow.menuRows(), a.flow.menuList, a.flow.menuGeometryProfile(), &a.menuLog)
}

func (a *App) stepQuestObjectives(in appInput) {
	f := a.flow
	if in.Unfocused {
		f.questPress, f.questBar = buttonLatch{}, scrollBarInput{}
		return
	}
	if in.Enter {
		f.closeGameMenu()
		f.questPress.Clear()
		return
	}
	if in.Up {
		f.questTop = max(0, f.questTop+questList.keyStep(true, false))
	}
	if in.Down {
		f.questTop += questList.keyStep(false, true)
	}
	if wheeled(in) {
		f.questTop = max(0, f.questTop+questList.wheelStep(in))
	}
	l := f.questLayout()
	most := max(0, len(l.Lines)-l.Visible)
	f.questTop = min(f.questTop, most)
	p, valid := a.windowToNativeFrame(in.CursorX, in.CursorY)
	if most > 0 {
		owner := scrollOwner{Bar: lineBar(l.Bar, f.questTop, most, 0), Spec: questList, Visible: l.Visible,
			Set: func(n int) { f.questTop = n }}
		f.questBar.drive(&owner, p, valid, in)
		if f.questBar.active() {
			return
		}
	}
	hit := valid && p.In(l.Button)
	if in.buttonPress() {
		f.questPress.Press(0, hit)
	}
	if in.PrimaryReleased {
		_, activate := f.questPress.Release(0, hit)
		if activate {
			a.playUISound(UISoundCommonControl)
			f.closeGameMenu()
		}
	}
}
