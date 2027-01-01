package ui

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/modui"
)

func TestTheCornerOfThePaneTakesASmallButton(t *testing.T) {
	plain := func(side int, c color.RGBA) *image.RGBA {
		pic := image.NewRGBA(image.Rect(0, 0, side, side))
		draw.Draw(pic, pic.Rect, image.NewUniform(c), image.Point{}, draw.Src)
		return pic
	}
	grey, red, blue, green := color.RGBA{40, 40, 40, 255}, color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}, color.RGBA{0, 200, 0, 255}
	sword, bow, camp := plain(80, red), plain(80, blue), plain(modui.ButtonSide, green)
	a, v, seam := atOnMap(t)
	a.Layout(1024, 768)
	f := a.flow
	f.menuFont = gameMenuTestFont()
	v.SetFont(panelFont())
	pane := TownPane{Body: solidPic(160, 242, missionPaneCornerColours.body)}
	v.SetCharacterPaneArt(pane, pane, missionPaneArt())
	f.gameOptions.Tile = plain(modui.ButtonSide, grey)
	far, waits := 0, false
	f.gameOptions.Live = func(hero bool, _ uint32) []LiveOption {
		if !hero {
			return nil
		}
		return []LiveOption{{Mod: "one", Key: "far", Boolean: true, Max: 1, Value: far, Pending: waits, Set: func(n int) { far = n }}}
	}
	kills, off := uint32(1), ""
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) {
		return uint64(kills), modui.Snapshot{HasHero: true, Kills: kills}
	})
	weapon := modui.Entry{Mod: "one", Name: "weapon", Place: modui.Portrait, Caption: "Weapon", Hero: "any", Key: true, Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "button", ID: "w", Setting: "far", Off: off, Faces: []modui.Face{{Label: "Near", Icon: sword, Item: true}, {Label: "Far", Icon: bow, Item: true}}}, nil
	}}
	tent := modui.Entry{Mod: "two", Name: "tent", Place: modui.Portrait, Caption: "Camp", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "button", ID: "c", Faces: []modui.Face{{Label: "Camp", Icon: camp}}}, nil
	}, Press: func(modui.View, modui.Row, int, modui.Press) (modui.Row, error) {
		return modui.Row{Children: []modui.Row{{Kind: "close"}, {Kind: "open", ID: "page"}}}, nil
	}}
	page := modui.Entry{Mod: "two", Name: "page", Place: "panel", Caption: "Page", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "window", Label: "Page"}, nil
	}}
	mage := modui.Entry{Mod: "two", Name: "mage", Place: modui.Portrait, Caption: "Mage", Hero: "mage", Fill: tent.Fill}
	broken := modui.Entry{Mod: "none", Name: "broken", Place: modui.Portrait, Caption: "Broken", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{}, errors.New("a broken fill")
	}}
	if err := a.SetModScreens(nil, broken, weapon, tent, page, mage); err != nil {
		t.Fatal(err)
	}
	a.updateModLines(v)
	rect := modCornerRect(v, 0)
	if box, _ := v.characterPaneRect(); rect.Size() != image.Pt(modui.ButtonSide, modui.ButtonSide) || !rect.In(CharacterPaneCornerRect(box, CharacterPaneMode)) {
		t.Fatal("the button stands beside the place of the eye", rect)
	}
	if l := f.modUI.dynamic.overlay.corner[0]; !l.reported || l.row.Kind != "" {
		t.Error("a broken fill is silent or shows a button", l)
	}
	mid := midOf(rect)
	// framed is the frame of the mission over the map, the pane drawn in it.
	framed := func() *image.RGBA {
		t.Helper()
		set := v.frameLayers(missionLayers)
		at := func(name string) int {
			return slices.IndexFunc(set, func(l missionLayer) bool { return l.name == name })
		}
		f := &cpuPass{canvas: image.NewRGBA(image.Rect(0, 0, v.frameW, v.frameH))}
		if err := composeLayerSet(set[at("mods"):at("map to window")], v, f); err != nil {
			t.Fatal(err)
		}
		return f.canvas
	}
	shows := func(what string, middle, edge color.RGBA) {
		t.Helper()
		pic := framed()
		if got := pic.RGBAAt(mid.X, mid.Y); got != middle {
			t.Error(what, "has the middle", got)
		}
		if got := pic.RGBAAt(rect.Min.X+1, rect.Min.Y+1); got != edge {
			t.Error(what, "has the edge", got)
		}
		if got := pic.RGBAAt(rect.Min.X-5, mid.Y); got != missionPaneCornerColours.body {
			t.Error(what, "stands on no pane", got)
		}
	}
	tip := func() string { return strings.Join(a.modTip(v, mid).lines, "|") }
	shows("the first state", red, grey)
	if got := tip(); !strings.HasPrefix(got, "Near") || !strings.Contains(got, "Camp") {
		t.Error("the hint does not name the state and the next button:", got)
	}
	atTapPoint(a, mid.X, mid.Y)
	a.step(appInput{}, atAt)
	if far != 1 || a.Screen() != ScreenMap {
		t.Fatal("the press did not change the setting", far)
	}
	shows("the second state", blue, grey)
	waits = true
	if framed().RGBAAt(mid.X, mid.Y).B >= blue.B || !strings.HasPrefix(tip(), "... Far") {
		t.Error("a waiting change does not hold the button down", tip())
	}
	waits = false

	// Two quick presses are two, and nothing scrolls under the pointer.
	atTapPoint(a, mid.X, mid.Y)
	atTapPoint(a, mid.X, mid.Y)
	if far != 1 {
		t.Error("a quick second press is swallowed", far)
	}
	right := atFrame(rect.Max.X-1, mid.Y)
	a.tooltip.baseFont = gameMenuTestFont()
	a.step(right, atAt)
	if l, r, u, d := v.edgeScrollBands(false); l || r || u || d || rect.Max.X <= v.frameW-v.edgeMargin() {
		t.Error("the map scrolls under the button", l, r, u, d, rect)
	}
	a.step(right, atAt.Add(time.Second))
	// The mission draws its hover box through the viewer, at every size.
	for i, size := range []image.Point{{640, 480}, {800, 600}, {1920, 1080}, {1024, 768}} {
		a.Layout(size.X, size.Y)
		a.step(atFrame(1, 1), atAt.Add(time.Duration(i+1)*10*time.Second))
		framed()
		rect = modCornerRect(v, 0)
		mid = midOf(rect)
		later := atAt.Add(time.Duration(i+2) * 10 * time.Second)
		px, py, err := v.frameToWindow(image.Pt(rect.Max.X-2, rect.Max.Y-2), "the button")
		if err != nil {
			t.Fatal(err)
		}
		a.step(atFrame(px, py), later)
		a.step(atFrame(px, py), later.Add(time.Second))
		pic, at, ok := v.tooltipPresent()
		if !ok || pic.Bounds().Sub(pic.Bounds().Min).Add(at).Overlaps(rect) {
			t.Error("the hint is absent or covers the button", size, ok, at, rect)
		}
	}

	off, kills = "No bow", 2
	a.updateModLines(v)
	atTapPoint(a, mid.X, mid.Y)
	if far != 1 || !strings.Contains(tip(), "No bow") {
		t.Error("a button that is off", far, tip())
	}
	off, kills = "", 3

	next := atFrame(mid.X, mid.Y)
	next.SecondaryPressed = true
	a.step(next, atAt)
	up := atFrame(mid.X, mid.Y)
	up.SecondaryReleased = true
	a.step(up, atAt)
	a.step(appInput{}, atAt)
	shows("the picture of a mod", green, green)
	if got := tip(); !strings.HasPrefix(got, "Camp") || !strings.Contains(got, "Weapon") {
		t.Error("the hint of the next button:", got)
	}
	atTapPoint(a, mid.X, mid.Y)
	m := &f.modUI
	if a.Screen() != ScreenMod || m.screens[m.open].Key != "page" {
		t.Fatal("the press opened no page", a.Screen(), f.msg)
	}
	a.step(appInput{Escape: true}, atAt)
	if len(seam.orders)+len(seam.attacks)+len(seam.grabs) != 0 {
		t.Error("a press went to the map")
	}

	for _, size := range []image.Point{{1024, 720}, {1024, 768}, {1280, 720}} {
		a.Layout(size.X, size.Y)
		if rect, mid = modCornerRect(v, 0), midOf(modCornerRect(v, 0)); rect.Empty() {
			t.Fatal("no free corner at", size)
		}
		shows(size.String(), green, green)
	}
	if a.stepModOverlay(v, appInput{modKey: m.screens[1].pageKey()}); far != 0 {
		t.Error("the key of the entry does not press its button", far)
	}
	for _, c := range []struct {
		row   modui.Row
		width int
	}{
		{modui.Row{Kind: "button", Label: "Go", Faces: []modui.Face{{Label: "Go"}}}, modui.ButtonSide},
		{modui.Row{Kind: "button", Label: "Go"}, 80},
	} {
		if width, _ := a.rowNatural(c.row); width != c.width {
			t.Errorf("%d pixels wide in a row, want %d", width, c.width)
		}
	}
}
