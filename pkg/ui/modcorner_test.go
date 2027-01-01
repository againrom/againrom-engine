package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/modui"
)

var modCornerGrey = color.RGBA{40, 40, 40, 255}

// modCornerPlain is a flat opaque picture of one colour.
func modCornerPlain(side int, c color.RGBA) *image.RGBA {
	pic := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(pic, pic.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return pic
}

type modCornerCase struct {
	a    *App
	v    *Viewer
	seam *mapSeam
	f    *flow
}

// newModCornerCase is the shared set-up of the corner tests: a mission over a
// recording seam, on the map with the test fonts, the shipped pane art and a
// flat tile for a small button.
func newModCornerCase(t *testing.T) *modCornerCase {
	t.Helper()
	a, v, seam := atOnMap(t)
	a.Layout(1024, 768)
	f := a.flow
	f.menuFont = gameMenuTestFont()
	v.SetFont(panelFont())
	pane := TownPane{Body: solidPic(160, 242, missionPaneCornerColours.body)}
	v.SetCharacterPaneArt(pane, pane, missionPaneArt())
	f.gameOptions.Tile = modCornerPlain(modui.ButtonSide, modCornerGrey)
	return &modCornerCase{a: a, v: v, seam: seam, f: f}
}

// framed is the frame of the mission over the map, the pane drawn in it.
func (fx *modCornerCase) framed(t *testing.T) *image.RGBA {
	t.Helper()
	set := fx.v.frameLayers(missionLayers)
	at := func(name string) int {
		return slices.IndexFunc(set, func(l missionLayer) bool { return l.name == name })
	}
	f := &cpuPass{canvas: image.NewRGBA(image.Rect(0, 0, fx.v.frameW, fx.v.frameH))}
	if err := composeLayerSet(set[at("mods"):at("map to window")], fx.v, f); err != nil {
		t.Fatal(err)
	}
	return f.canvas
}

// modCornerOf is the overlay's corner of a place, or nil.
func modCornerOf(o *mapOverlay, place string) *modCorner {
	for _, c := range o.corners {
		if mapPlaces[c.id-1].name == place {
			return c
		}
	}
	return nil
}

func TestTheCornerOfThePaneTakesASmallButton(t *testing.T) {
	fx := newModCornerCase(t)
	a, v, seam, f := fx.a, fx.v, fx.seam, fx.f
	red, blue, green := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}, color.RGBA{0, 200, 0, 255}
	sword, bow, camp := modCornerPlain(80, red), modCornerPlain(80, blue), modCornerPlain(modui.ButtonSide, green)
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
	if c := modCornerOf(&f.modUI.dynamic.overlay, modui.Portrait); c == nil || len(c.lines) == 0 || !c.lines[0].reported || c.lines[0].row.Kind != "" {
		t.Error("a broken fill is silent or shows a button", c)
	}
	mid := midOf(rect)
	shows := func(what string, middle, edge color.RGBA) {
		t.Helper()
		pic := fx.framed(t)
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
	shows("the first state", red, modCornerGrey)
	if got := tip(); !strings.HasPrefix(got, "Near") || !strings.Contains(got, "Camp") {
		t.Error("the hint does not name the state and the next button:", got)
	}
	atTapPoint(a, mid.X, mid.Y)
	a.step(appInput{}, atAt)
	if far != 1 || a.Screen() != ScreenMap {
		t.Fatal("the press did not change the setting", far)
	}
	shows("the second state", blue, modCornerGrey)
	waits = true
	if fx.framed(t).RGBAAt(mid.X, mid.Y).B >= blue.B || !strings.HasPrefix(tip(), "... Far") {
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
		fx.framed(t)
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

func TestTheStatisticsTakeASmallButtonInEachCorner(t *testing.T) {
	fx := newModCornerCase(t)
	a, v, seam := fx.a, fx.v, fx.seam
	cases := []struct {
		place, name, caption string
		col                  color.RGBA
		right, bottom        bool
	}{
		{modui.StatsTopLeft, "tl", "Stats TL", color.RGBA{200, 40, 40, 255}, false, false},
		{modui.StatsTopRight, "tr", "Stats TR", color.RGBA{40, 200, 40, 255}, true, false},
		{modui.StatsBottomLeft, "bl", "Stats BL", color.RGBA{40, 40, 200, 255}, false, true},
		{modui.StatsBottomRight, "br", "Stats BR", color.RGBA{200, 200, 40, 255}, true, true},
	}
	secondCol := color.RGBA{200, 40, 200, 255}
	portraitCol := color.RGBA{40, 200, 200, 255}
	counts := map[string]int{}
	names := []string{"portrait", "tl", "tr", "bl", "br", "second"}
	makeEntry := func(mod, name, place, caption string, col color.RGBA) modui.Entry {
		return modui.Entry{Mod: mod, Name: name, Place: place, Caption: caption, Fill: func(modui.View) (modui.Row, error) {
			return modui.Row{Kind: "button", ID: name, Faces: []modui.Face{{Label: caption, Icon: modCornerPlain(modui.ButtonSide, col)}}}, nil
		}, Press: func(modui.View, modui.Row, int, modui.Press) (modui.Row, error) {
			counts[name]++
			return modui.Row{}, nil
		}}
	}
	screens := []modui.Entry{makeEntry("one", "portrait", modui.Portrait, "Portrait", portraitCol)}
	for _, c := range cases {
		screens = append(screens, makeEntry("one", c.name, c.place, c.caption, c.col))
	}
	screens = append(screens, makeEntry("two", "second", modui.StatsTopLeft, "Second", secondCol))
	if err := a.SetModScreens(nil, screens...); err != nil {
		t.Fatal(err)
	}
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return 1, modui.Snapshot{} })
	a.updateModLines(v)
	rects := func() []image.Rectangle {
		out := make([]image.Rectangle, len(cases))
		for i, c := range cases {
			out[i] = statsCorner(c.right, c.bottom)(v, 0)
		}
		return out
	}
	noOrders := func() {
		t.Helper()
		if len(seam.orders)+len(seam.attacks)+len(seam.grabs) != 0 {
			t.Error("a press went to the map")
		}
	}
	rightClick := func(p image.Point) {
		t.Helper()
		down := atFrame(p.X, p.Y)
		down.SecondaryPressed = true
		a.step(down, atAt)
		up := atFrame(p.X, p.Y)
		up.SecondaryReleased = true
		a.step(up, atAt)
		a.step(appInput{}, atAt)
	}
	countedAlone := func(name string, at image.Point, what string) {
		t.Helper()
		before := make(map[string]int, len(names))
		for _, n := range names {
			before[n] = counts[n]
		}
		atTapPoint(a, at.X, at.Y)
		for _, n := range names {
			want := before[n]
			if n == name {
				want++
			}
			if counts[n] != want {
				t.Errorf("%s: a tap counted %s %d times, want %d", what, n, counts[n]-before[n], want-before[n])
			}
		}
	}
	for _, size := range []image.Point{{1024, 768}, {1280, 720}} {
		a.Layout(size.X, size.Y)
		a.updateModLines(v)
		a.step(atFrame(1, 1), atAt)
		card, ok := missionCardBoxRect(image.Pt(v.frameW, v.frameH))
		if !ok {
			t.Fatal("no statistics card at", size)
		}
		widened := image.Rect(card.Min.X-characterPaneSeamW, card.Min.Y, card.Max.X, card.Max.Y)
		portraitRect := modCornerRect(v, 0)
		rs := rects()
		pic := fx.framed(t)
		for i, c := range cases {
			rect := rs[i]
			if rect.Size() != image.Pt(modui.ButtonSide, modui.ButtonSide) || !rect.In(widened) {
				t.Errorf("%s at %v: %v is not a 32x32 button inside %v", c.place, size, rect, widened)
				continue
			}
			if rect.Overlaps(portraitRect) {
				t.Errorf("%s at %v overlaps the portrait", c.place, size)
			}
			for j := range i {
				if rect.Overlaps(rs[j]) {
					t.Errorf("%s at %v overlaps %s", c.place, size, cases[j].place)
				}
			}
			mid := midOf(rect)
			if got := pic.RGBAAt(mid.X, mid.Y); got != c.col {
				t.Errorf("%s at %v has %v in the middle, want %v", c.place, size, got, c.col)
			}
			hint := strings.Join(a.modTip(v, mid).lines, "|")
			if !strings.Contains(hint, c.caption) {
				t.Errorf("the hint of %s at %v is %q, want %q", c.place, size, hint, c.caption)
			}
			countedAlone(c.name, mid, fmt.Sprintf("%s at %v", c.place, size))
		}
		noOrders()
		topLeft := midOf(rs[0])
		rightClick(topLeft)
		pic = fx.framed(t)
		if got := pic.RGBAAt(topLeft.X, topLeft.Y); got != secondCol {
			t.Errorf("%s at %v does not show the second entry after a right click: %v", cases[0].place, size, got)
		}
		for i := 1; i < len(cases); i++ {
			mid := midOf(rs[i])
			if got := pic.RGBAAt(mid.X, mid.Y); got != cases[i].col {
				t.Errorf("a right click on %s at %v changed %s: %v", cases[0].place, size, cases[i].place, got)
			}
		}
		if mid := midOf(portraitRect); pic.RGBAAt(mid.X, mid.Y) != portraitCol {
			t.Errorf("a right click on %s at %v changed the portrait: %v", cases[0].place, size, pic.RGBAAt(mid.X, mid.Y))
		}
		if hint := strings.Join(a.modTip(v, topLeft).lines, "|"); !strings.Contains(hint, "Second") {
			t.Errorf("the hint at %s after a right click is %q", cases[0].place, hint)
		}
		rightClick(topLeft)
		if got := fx.framed(t).RGBAAt(topLeft.X, topLeft.Y); got != cases[0].col {
			t.Errorf("a second right click at %s does not return to %s: %v", cases[0].place, cases[0].name, got)
		}
		v.SetPackShown(true)
		if _, _, ok := v.packBarShown(); !ok {
			t.Fatal("the pack strip is not open at", size)
		}
		a.updateModLines(v)
		pic = fx.framed(t)
		for i, c := range cases {
			mid := midOf(rs[i])
			if got := pic.RGBAAt(mid.X, mid.Y); got != c.col {
				t.Errorf("%s at %v disappears with the pack strip open: %v", c.place, size, got)
			}
			countedAlone(c.name, mid, fmt.Sprintf("%s at %v with the pack strip open", c.place, size))
		}
		noOrders()
	}
	v.SetEntities([]MapEntity{panelEntity(1, "Warrior", 50, 100, 3, 3)})
	v.sel = selection{1}
	v.toggleHudPanel(hudPanelDoll)
	if !v.characterPaneStatistics() {
		t.Fatal("setup: the pane does not show the statistics")
	}
	for _, size := range []image.Point{{1024, 768}, {1280, 720}} {
		a.Layout(size.X, size.Y)
		a.updateModLines(v)
		if _, _, ok := v.missionCardPresent(); ok {
			t.Errorf("the lower card stands at %v while the pane shows the statistics", size)
		}
		for _, rect := range rects() {
			if !rect.Empty() {
				t.Errorf("a statistics corner stands at %v while the pane shows the statistics: %v", size, rect)
			}
		}
		if modCornerRect(v, 0).Empty() {
			t.Errorf("the portrait vanished at %v while the pane shows the statistics", size)
		}
	}
	v.toggleHudPanel(hudPanelDoll)
	if v.characterPaneStatistics() {
		t.Fatal("setup: the pane still shows the statistics")
	}
	for _, size := range []image.Point{{640, 480}, {800, 600}, {1920, 1080}} {
		a.Layout(size.X, size.Y)
		a.updateModLines(v)
		card, ok := missionCardBoxRect(image.Pt(v.frameW, v.frameH))
		if !ok {
			t.Fatal("no statistics card at", size)
		}
		widened := image.Rect(card.Min.X-characterPaneSeamW, card.Min.Y, card.Max.X, card.Max.Y)
		for _, c := range cases {
			rect := statsCorner(c.right, c.bottom)(v, 0)
			if rect.Size() != image.Pt(modui.ButtonSide, modui.ButtonSide) || !rect.In(widened) {
				t.Errorf("%s at %v: %v is not a 32x32 button inside %v", c.place, size, rect, widened)
			}
		}
		controls := a.modButtons(v)
		for i, place := range mapPlaces {
			if !place.small {
				continue
			}
			if _, ok := controls.control(i + 1); !ok {
				t.Errorf("no control for %s at %v", place.name, size)
			}
		}
	}
}
