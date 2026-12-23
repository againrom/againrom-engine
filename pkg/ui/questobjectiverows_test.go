package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/textinput"
	"againrom/pkg/render/text"
)

// solidMark is a 24x24 mark frame of one colour.
func solidMark(c color.RGBA) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return m
}

var questMarkColours = [3]color.RGBA{{R: 250, A: 255}, {G: 250, A: 255}, {B: 250, A: 255}}

// The objectives window's layout record against MENU-516 and R2-ENGINE-888:
// 488 wide on the dialog base, the briefing from y 68 at 17 a line, a height
// of trunc((108+17r)/64)*64+104 for r lines; below the briefing, one row per
// shown objective with its mark at x 48..72 from y - 3 and its text from
// x 80, the first row 16 below the briefing and 10 px between rows, a row
// line the font height plus 4 (R2-ENGINE-5316).
func TestQuestObjectiveRowsStandBelowTheBriefing(t *testing.T) {
	f := openMissionMenu(t)
	f.menuFont = gameMenuTestFont()
	f.menuContext.Objective = "Find the gate."
	base := f.questLayout()
	if base.Panel != image.Rect(76, 156, 556, 316) || base.Button != image.Rect(272, 264, 368, 288) || base.Visible != 1 || len(base.Rows) != 0 {
		t.Fatalf("the window without rows is %+v", base)
	}
	long := strings.Repeat("Reach the elder before the bridge falls. ", 4)
	f.menuContext.Objectives = []QuestObjective{{Text: "", Mark: 0}, {Text: "Find the sack.", Mark: 1},
		{Text: long, Mark: 2}, {Text: "Plain", Mark: NoObjectiveMark}}
	l := f.questLayout()
	pitch := f.questPitch()
	wantLines := []int{1, 1, len(f.questRowLines(long, 360)), 1}
	if wantLines[2] < 2 {
		t.Fatalf("the long text wraps to %d lines", wantLines[2])
	}
	y := 68 + len(f.questLines())*pitch + 16
	var ys []int
	for _, n := range wantLines {
		ys = append(ys, y)
		y += n*(f.menuFont.Height()+4) + 10
	}
	h := (y+40)/64*64 + 104
	d := image.Pt(76, (480-h)/2)
	if l.Panel != image.Rect(0, 0, 480, h-8).Add(d) || l.Button != image.Rect(196, h-60, 292, h-36).Add(d) ||
		l.Title != image.Rect(40, 48, 448, 64).Add(d) || l.Body != image.Pt(40, 68).Add(d) {
		t.Fatalf("the grown window is %+v, height %d", l, h)
	}
	if len(l.Rows) != 4 {
		t.Fatalf("%d rows, want 4", len(l.Rows))
	}
	for i, r := range l.Rows {
		if r.Mark != f.menuContext.Objectives[i].Mark || len(r.Lines) != wantLines[i] ||
			r.MarkRect != image.Rect(48, ys[i]-3, 72, ys[i]+21).Add(d) || r.Text != image.Pt(80, ys[i]).Add(d) {
			t.Fatalf("row %d is %+v, want mark at y %d", i, r, ys[i]+d.Y)
		}
	}
	if l.Rows[0].Lines[0] != "" || l.Rows[1].Lines[0] != "Find the sack." {
		t.Fatalf("row texts %q %q", l.Rows[0].Lines, l.Rows[1].Lines)
	}
	var texts []string
	for _, row := range f.questRows() {
		texts = append(texts, row.Label)
	}
	want := append([]string{f.words.QuestHeading, "Find the gate.", "", "Find the sack."}, l.Rows[2].Lines...)
	want = append(want, "Plain")
	if len(texts) == 0 || !slices.Equal(texts[:len(texts)-1], want) {
		t.Fatalf("the window's rows read %q, want %q", texts, want)
	}
}

// The first row stands 16 below the briefing's last drawn line. A briefing
// longer than the first height holds keeps the height 488 and scrolls.
func TestQuestObjectiveFirstRowFollowsTheBriefing(t *testing.T) {
	f := openMissionMenu(t)
	f.menuFont = gameMenuTestFont()
	pitch := f.questPitch()
	f.menuContext.Objectives = []QuestObjective{{Text: "a", Mark: 0}, {Text: "b", Mark: 1},
		{Text: "c", Mark: 2}, {Text: "d", Mark: NoObjectiveMark}}
	rowY := func() int {
		l := f.questLayout()
		return l.Rows[0].Text.Y - l.Body.Y
	}
	f.menuContext.Objective = "one\ntwo\nthree"
	if n := len(f.questLines()); n != 3 {
		t.Fatalf("the briefing has %d lines, want 3", n)
	}
	if got, want := rowY(), 3*pitch+16; got != want {
		t.Fatalf("first row at %d, want %d", got, want)
	}
	f.menuContext.Objective = strings.TrimSpace(strings.Repeat("line\n", 30))
	l := f.questLayout()
	if got, want := rowY(), l.Visible*pitch+16; got != want || l.Visible >= 30 || l.Panel.Dy() != 480 || l.Rows[3].Text.Y >= l.Button.Min.Y {
		t.Fatalf("a long briefing shows %d lines, first row at %d, want %d, in %+v", l.Visible, got, want, l)
	}
	f.menuContext.Objectives = nil
	if l = f.questLayout(); len(l.Lines) != 30 || l.Panel.Dy() != 480 || l.Bar.Dx() != 24 || l.Bar.Max.X != l.Panel.Max.X-34 {
		t.Fatalf("the long briefing alone is %+v", l)
	}
}

// Each shown row draws its mark frame of subobj.256 at its mark rectangle
// and a row without a mark draws none; the button stands where the layout
// puts it.
func TestQuestObjectiveRowsDrawTheirMarks(t *testing.T) {
	a := NewApp("quest", appAssets(t), appRows(1), nil)
	a.Layout(640, 480)
	f := a.flow
	f.menuFont = gameMenuTestFont()
	f.menuArt = &MenuPanelArt{ObjectiveMarks: [3]*image.RGBA{
		solidMark(questMarkColours[0]), solidMark(questMarkColours[1]), solidMark(questMarkColours[2])}}
	f.menuContext.Objective = "Find the gate."
	f.menuContext.Objectives = []QuestObjective{{Text: "open", Mark: 0}, {Text: "done", Mark: 1},
		{Text: "failed", Mark: 2}, {Text: "none", Mark: NoObjectiveMark}}
	pix := a.questPicture()
	l := f.questLayout()
	for i, r := range l.Rows {
		got := pix.RGBAAt(r.MarkRect.Min.X+12, r.MarkRect.Min.Y+12)
		if r.Mark == NoObjectiveMark {
			if slices.Contains(questMarkColours[:], got) {
				t.Fatalf("row %d without a mark drew %v", i, got)
			}
			continue
		}
		if got != questMarkColours[r.Mark] {
			t.Fatalf("row %d mark %d drew %v", i, r.Mark, got)
		}
	}
	if l.Button.Min.Y <= l.Rows[3].Text.Y {
		t.Fatalf("the button %v stands above the last row at %d", l.Button, l.Rows[3].Text.Y)
	}
	// Each row's text takes the ink of its mark's style; the row without a
	// mark keeps the row above's (R2-ENGINE-4139, R2-ENGINE-888).
	wantInk := []color.RGBA{{210, 210, 210, 255}, {255, 255, 255, 255}, {255, 64, 64, 255}, {255, 64, 64, 255}}
	for i, r := range l.Rows {
		box := image.Rect(r.Text.X, r.Text.Y, r.Text.X+120, r.Text.Y+f.questPitch())
		inks := map[color.RGBA]int{}
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				inks[pix.RGBAAt(x, y)]++
			}
		}
		if inks[wantInk[i]] == 0 || inks[townShellText] != 0 {
			t.Errorf("row %d (mark %d) text inks %v, want %v", i, r.Mark, inks, wantInk[i])
		}
	}
}

// A Russian row reaches the font's bytes as the briefing does, one byte per
// letter, with no stand-in.
func TestQuestObjectiveRowsKeepRussianText(t *testing.T) {
	f := openMissionMenu(t)
	f.menuFont = &text.Font{Selector: text.SelectorConverting, Spacing: 1, Glyphs: gameMenuTestFont().Glyphs}
	f.encodeMenuKey = func(r rune) (byte, bool) { return textinput.EncodeRune(r, text.SelectorConverting) }
	row := "Найти мешок."
	f.menuContext.Objectives = []QuestObjective{{Text: row, Mark: 1}}
	l := f.questLayout()
	if len(l.Rows) != 1 || len(l.Rows[0].Lines) != 1 {
		t.Fatalf("the Russian row is %+v", l.Rows)
	}
	got := l.Rows[0].Lines[0]
	if got != f.menuDisplayText(row) || len(got) != len([]rune(row)) || strings.Contains(got, "?") {
		t.Fatalf("the Russian row reads % x", []byte(got))
	}
	if lines := f.questLines(); len(lines) != 0 {
		t.Fatalf("an empty briefing beside rows reads %q", lines)
	}
}
