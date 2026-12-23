package ui

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

// TestPanelShadowsRemapTheSceneUnderThem: a menu window and the second game's
// outcome page cast their frame shadow on the scene under them through the
// level 6 table (DLG-PANEL-035, R2-ENGINE-1302, R2-ENGINE-5747).
func TestPanelShadowsRemapTheSceneUnderThem(t *testing.T) {
	ground := color.RGBA{200, 160, 120, 255}
	scene := func() *image.RGBA {
		s := image.NewRGBA(image.Rect(0, 0, 640, 480))
		draw.Draw(s, s.Bounds(), &image.Uniform{C: ground}, image.Point{}, draw.Src)
		return s
	}
	for _, c := range []struct {
		name    string
		profile GameMenuProfile
	}{{"first game menu", GameMenuProfile{}}, {"second game menu", GameMenuProfile{Rows: SecondGameMenuRows}}} {
		a := newTestApp(t, appRows(1), nil)
		a.flow = openTownMenu(t)
		a.flow.menuFont, a.flow.menuArt = chargenTestFont(), dialogueClaimFrame()
		a.SetGameMenuProfile(c.profile)
		under := a.flow.menuWindowFrame().body().Max.Add(image.Pt(2, 2))
		dst := scene()
		a.menuShadowPlan(image.Point{}, 1, dst.Bounds()).paint(dst, nil)
		pic := a.GameMenuPanel()
		if pic == nil {
			t.Fatalf("%s: no panel picture", c.name)
		}
		draw.Draw(dst, dst.Bounds(), pic, image.Point{}, draw.Over)
		want := DialogueBackdrop{}.shadowTable().Color(ground)
		if got := dst.RGBAAt(under.X, under.Y); got != want {
			t.Errorf("%s: scene under the shadow at %v = %v, want the level 6 remap %v", c.name, under, got, want)
		}
		if got := pic.RGBAAt(under.X, under.Y); got != (color.RGBA{}) {
			t.Errorf("%s: panel picture at %v = %v, want nothing", c.name, under, got)
		}
	}

	l := SecondGameOutcomeReport().Success.onto(AuthoredSuccessLayout(), AuthoredSuccessLayout())
	l.Frame = dialogueClaimFrame()
	dst := scene()
	ComposeDialogueNotice(dst, l, chargenTestFont(), "x", nil, l.Box.Min)
	under := l.Box.Max.Sub(image.Pt(dialogShadowBand, dialogShadowBand)).Add(image.Pt(2, 2))
	if got, want := dst.RGBAAt(under.X, under.Y), l.DialogueBackdrop.shadowTable().Color(ground); got != want {
		t.Errorf("second game outcome page: scene under the shadow at %v = %v, want the level 6 remap %v", under, got, want)
	}
}
