package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"againrom/pkg/render/text"
)

// screenBox is the open kind's popup rectangle on the live frame, in frame pixels.
func screenBox(v *Viewer, kind NoticeKind) image.Rectangle {
	v.noticeKind = kind
	l := v.noticeLayout()
	ox, oy := v.noticePlace().Origin()
	return l.Box.Add(image.Pt(int(ox), int(oy)))
}

func TestSecondGameSuccessPopupAndButtons(t *testing.T) {
	for _, c := range []struct {
		size image.Point
		want image.Rectangle
	}{
		{image.Pt(640, 480), image.Rect(172, 156, 468, 324)},
		{image.Pt(800, 600), image.Rect(252, 216, 548, 384)},
		{image.Pt(1024, 768), image.Rect(364, 300, 660, 468)},
	} {
		_, v := inspectionFixture(t, c.size)
		v.frameW, v.frameH = c.size.X, c.size.Y
		v.SetMissionScreen(MissionScreen{NoticeOnScreen: true, Outcome: SecondGameOutcomeReport()})
		if got := screenBox(v, NoticeSuccess); got != c.want {
			t.Fatalf("%v popup %v, want %v", c.size, got, c.want)
		}
		l := v.noticeLayout()
		if l.Button != image.Rect(40, 84, 248, 108) || l.SecondaryButton != image.Rect(40, 108, 248, 132) {
			t.Fatalf("%v buttons %v %v", c.size, l.Button, l.SecondaryButton)
		}
	}
}

// The failure page's height, place and buttons by its lines, for a font 15
// high; no installed text passes 3 lines (R2-ENGINE-5438).
func TestSecondGameFailurePageGeometry(t *testing.T) {
	_, v := inspectionFixture(t, image.Pt(640, 480))
	v.frameW, v.frameH = 640, 480
	f := panelFont()
	for i := range f.Glyphs {
		f.Glyphs[i].Height, f.Glyphs[i].Pixels = 15, make([]text.Pixel, f.Glyphs[i].Width*15)
	}
	v.SetFont(f)
	v.SetMissionScreen(MissionScreen{NoticeOnScreen: true, Outcome: SecondGameOutcomeReport()})
	word := strings.Repeat("a", 250/f.Advance("a")) + " "
	for _, c := range []struct{ lines, top, height int }{{0, 156, 232}, {1, 156, 232}, {2, 124, 296}, {4, 124, 296}, {5, 92, 360}, {6, 124, 296}, {40, 124, 296}} {
		v.SetNotice(strings.TrimSpace(strings.Repeat(word, c.lines)), NoticeFailure)
		if got, want := screenBox(v, NoticeFailure), image.Rect(76, c.top, 564, c.top+c.height); got != want {
			t.Fatalf("%d lines: failure page %v, want %v", c.lines, got, want)
		}
		l := v.noticeLayout()
		width := 408
		if c.lines > 5 {
			width = 382
			if l.Text.Max.Y != 146 || l.Scrollbar != image.Rect(422, 68, 446, 146) || v.HelpOpen() {
				t.Fatalf("%d lines: text %v, bar %v, help %v", c.lines, l.Text, l.Scrollbar, v.HelpOpen())
			}
			v.helpStep(false, false, false, true)
			if got := v.noticeLayout().FirstLine; got != min(3, c.lines-4) {
				t.Fatalf("%d lines: first after Page Down = %d", c.lines, got)
			}
		} else if !l.Scrollbar.Empty() || v.help != nil {
			t.Fatalf("%d lines: unexpected scrollbar", c.lines)
		}
		if h := c.height; l.Button != image.Rect(61, h-96, 427, h-72) || l.SecondaryButton != image.Rect(61, h-72, 427, h-48) ||
			l.Text.Min != image.Pt(40, 68) || l.Text.Dx() != width || l.Text.Max.Y > l.Button.Min.Y {
			t.Fatalf("%d lines: text %v, buttons %v %v", c.lines, l.Text, l.Button, l.SecondaryButton)
		}
		lines := layoutDialog(l, f).Lines
		if title := lines[0]; title.At.X != 40 || title.At.Y != 48 || title.Runs[0].Text != v.Words().OutcomeText(true) ||
			title.Ink != (color.RGBA{210, 210, 210, 255}) {
			t.Fatalf("%d lines: title %+v", c.lines, title)
		}
	}
}

func TestFirstGameOutcomePagesAreAuthored(t *testing.T) {
	_, v := inspectionFixture(t, image.Pt(1024, 768))
	v.SetMissionScreen(MissionScreen{NoticeOnScreen: true})
	s, f := AuthoredSuccessLayout(), AuthoredFailureLayout()
	for _, c := range []struct {
		kind NoticeKind
		want Dialog
	}{{NoticeSuccess, s}, {NoticeFailure, f}} {
		v.noticeKind = c.kind
		l := v.noticeLayout()
		if l.Box != c.want.Box || l.Text != c.want.Text || l.Button != c.want.Button ||
			l.SecondaryButton != c.want.SecondaryButton || l.FrameInset != dialogShadowBand || l.CenterText {
			t.Fatalf("kind %d changed: %+v", c.kind, l)
		}
	}
	if s.Box != image.Rect(172, 156, 468, 324) || f.Box != image.Rect(76, 156, 564, 324) {
		t.Fatalf("first-game success box %v", s.Box)
	}
}

func TestMovieRectAtEachMode(t *testing.T) {
	for _, c := range []struct {
		screen image.Point
		want   image.Rectangle
	}{
		{image.Pt(640, 480), image.Rect(0, 60, 640, 420)},
		{image.Pt(800, 600), image.Rect(80, 120, 720, 480)},
		{image.Pt(1024, 768), image.Rect(192, 204, 832, 564)},
	} {
		if got := movieRect(c.screen, 640, 360); got != c.want {
			t.Fatalf("%v movie %v, want %v", c.screen, got, c.want)
		}
	}
	if got := movieRect(image.Pt(640, 480), 640, 480); got != image.Rect(0, 0, 640, 480) {
		t.Fatalf("full-height movie %v", got)
	}
}

func TestCutsceneScreenFollowsProfile(t *testing.T) {
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	v.frameW, v.frameH = 1024, 768
	v.SetMissionScreen(MissionScreen{})
	if got := a.cutsceneScreen(); got != image.Pt(640, 480) {
		t.Fatalf("first game movie screen %v", got)
	}
	v.SetMissionScreen(MissionScreen{MovieOnScreen: true})
	if got := a.cutsceneScreen(); got != image.Pt(1024, 768) {
		t.Fatalf("second game movie screen %v", got)
	}
}
