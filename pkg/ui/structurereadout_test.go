package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"againrom/pkg/render/text"
)

// readoutExpected draws the centred lines on the whole card independently.
func readoutExpected(f *text.Font, lines [3]string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 160, 242))
	for i, ys := range [3]int{28, 44, 54} {
		w, _ := f.Measure(lines[i])
		x := 72 - w/2
		ink := color.RGBA{R: 185, G: 159, B: 73, A: 255}
		if i == 2 {
			ink = color.RGBA{R: 107, G: 154, B: 120, A: 255}
		}
		f.DrawFlat(img, lines[i], x+1, ys+1, color.RGBA{R: 8, G: 8, B: 8, A: 255})
		f.Draw(img, lines[i], x, ys, ink)
	}
	return img
}

func readoutSame(t *testing.T, got *image.RGBA, want *image.RGBA) bool {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		return false
	}
	for y := 0; y < got.Bounds().Dy(); y++ {
		for x := 0; x < got.Bounds().Dx(); x++ {
			if got.RGBAAt(x, y) != want.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

// Widget 8 centres each structure line inside the card (MENU-071).
func TestStructureReadoutIsTheHoveredThenTheSelectedStructure(t *testing.T) {
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	v.sel = nil
	ref := InspectionSubject{InspectionStructure, 7}
	f := v.cardFont()
	f.Glyphs['H'-text.FirstChar].Advance += 3
	if w, _ := f.Measure(v.words.PanelCaptions[19]); w != 30 {
		t.Fatalf("caption width %d, want 30", w)
	}
	if w, _ := f.Measure("456/789"); w != 29 {
		t.Fatalf("ratio width %d, want 29", w)
	}

	if _, _, ok := v.structureReadoutPresent(); ok {
		t.Fatal("a readout is drawn with nothing hovered or selected")
	}
	inspectionHover(t, a, v, ref)
	lines := [3]string{"Gate", v.words.PanelCaptions[19], "456/789"}
	check := func(what string) {
		t.Helper()
		pic, at, ok := v.structureReadoutPresent()
		if !ok {
			t.Fatalf("%s: no structure readout", what)
		}
		width := 0
		for _, line := range lines {
			w, _ := v.cardFont().Measure(line)
			width = max(width, w)
		}
		if want := image.Pt(v.frameW-88-width/2, 526+28); at != want {
			t.Errorf("%s: readout at %v, want %v", what, at, want)
		}
		if v.structHUD.key.lines != lines {
			t.Errorf("%s: lines %q, want %q", what, v.structHUD.key.lines, lines)
		}
		got := image.NewRGBA(image.Rect(0, 0, 160, 242))
		rect := pic.Bounds().Add(at.Sub(image.Pt(v.frameW-160, 526)))
		if !rect.In(got.Bounds()) {
			t.Errorf("%s: readout %v lies outside the card", what, rect)
		}
		draw.Draw(got, rect, pic, pic.Bounds().Min, draw.Src)
		if !readoutSame(t, got, readoutExpected(v.cardFont(), lines)) {
			t.Errorf("%s: the card differs from the independently centred lines", what)
		}
	}
	check("hovered")
	// A held button keeps the readout, a held item drops it (MENU-207).
	v.primaryDown = true
	check("hovered under a held button")
	v.primaryDown, v.dragActive = false, true
	if _, _, ok := v.structureReadoutPresent(); ok {
		t.Error("a held item left the hovered structure's readout")
	}
	v.dragActive = false
	v.selStructure = ref
	if err := a.HeadlessPointer("hover", -1, -1); err != nil {
		t.Fatal(err)
	}
	check("selected")
	a.Layout(1280, 768)
	check("selected at wider frame")

	// Hovering a unit draws no structure readout, though a structure is selected.
	v.selStructure = ref
	inspectionHover(t, a, v, InspectionSubject{InspectionUnit, 7})
	if _, _, ok := v.structureReadoutPresent(); ok {
		t.Error("a hovered unit drew a structure readout")
	}
}

// A plain click selects a destructible structure and a rectangle never does
// (MISSION-065).
func TestAPlainClickSelectsAStructureAndARectangleDoesNot(t *testing.T) {
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	ref := InspectionSubject{InspectionStructure, 7}
	x, y, err := v.InspectionPoint(ref)
	if err != nil {
		t.Fatal(err)
	}

	// A rectangle round the structure selects nothing and leaves the unit.
	for _, act := range []struct {
		edge string
		x, y int
	}{{"press", x - 30, y - 30}, {"release", x + 30, y + 30}} {
		if err := a.HeadlessPointer(act.edge, act.x, act.y); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := a.HeadlessSelectedStructure(); ok {
		t.Error("a rectangle selected a structure")
	}

	if err := a.HeadlessPointer("hover", x, y); err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"press", "release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	got, ok := a.HeadlessSelectedStructure()
	if !ok || got != ref {
		t.Fatalf("selected structure %+v,%v after a plain click, want %+v", got, ok, ref)
	}
	if sel := a.HeadlessSelection(); len(sel) != 0 {
		t.Errorf("the unit selection %v survived a structure click", sel)
	}
	if v.selectionSummary()&selSummaryStructure == 0 {
		t.Error("the selection summary lacks bit 0x20 for a selected structure")
	}

	// With the pointer on plain ground the selected structure's readout shows.
	gx, gy, err := a.HeadlessGroundPoint()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessPointer("hover", gx, gy); err != nil {
		t.Fatal(err)
	}
	if _, extras, err := a.HeadlessPicture(HeadlessRequest{Part: HeadlessPartStructureReadout}); err != nil || extras.Lines[2] != "456/789" {
		t.Errorf("selected-structure readout %q, %v", extras.Lines, err)
	}

	// A right click clears it.
	for _, edge := range []string{"right-press", "right-release"} {
		if err := a.HeadlessPointer(edge, gx, gy); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := a.HeadlessSelectedStructure(); ok {
		t.Error("a right click left the structure selected")
	}
}

// An indestructible class is not selected by a click (MISSION-065).
func TestAPlainClickDoesNotSelectAnIndestructibleStructure(t *testing.T) {
	for _, indestructible := range []bool{false, true} {
		a, v := inspectionFixture(t, image.Pt(1024, 768))
		v.SetMissionScreen(MissionScreen{ShiftStructures: true, GrazingBox: true})
		v.structureInfo[7].Indestructible = indestructible
		ref := InspectionSubject{InspectionStructure, 7}
		x, y, err := v.InspectionPoint(ref)
		if err != nil {
			t.Fatal(err)
		}
		for _, edge := range []string{"hover", "press", "release"} {
			if err := a.HeadlessPointer(edge, x, y); err != nil {
				t.Fatal(err)
			}
		}
		if len(v.sel) != 1 || v.sel[0] != 1 || len(v.SaveApplication().Structures) != 0 {
			t.Fatal("plain click changed selection")
		}
		if indestructible {
			if err := a.HeadlessPointer("shift-hover", x, y); err != nil {
				t.Fatal(err)
			}
			if name, ok := v.missionHoverCursor(); !ok || name != "move" {
				t.Fatalf("Shift over an unusable building: %q, %v", name, ok)
			}
			v.sel = nil
		}
		for _, edge := range []string{"shift-press", "shift-release"} {
			if err := a.HeadlessPointer(edge, x, y); err != nil {
				t.Fatal(err)
			}
		}
		if ids := v.SaveApplication().Structures; len(ids) != 1 || ids[0] != 7 {
			t.Fatalf("Shift selection %v", ids)
		}
		if err := a.HeadlessPointer("shift-press", x-28, y-28); err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessPointer("shift-release", x+28, y+28); err != nil {
			t.Fatal(err)
		}
		if len(v.SaveApplication().Structures) != 0 {
			t.Fatal("Shift box did not toggle building off")
		}
	}
	a, v := inspectionFixture(t, image.Pt(1024, 768))
	v.sel = nil
	c := v.structureInfo[7]
	c.Indestructible, c.Usable = true, true
	ref := InspectionSubject{InspectionStructure, 7}
	x, y, err := v.InspectionPoint(ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessPointer("hover", x, y); err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"press", "release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok := a.HeadlessSelectedStructure(); ok {
		t.Errorf("an indestructible structure was selected: %+v", got)
	}

	v.SetMissionScreen(MissionScreen{ShiftStructures: true, GrazingBox: true})
	v.sel = selection{1}
	v.entities[0].PlayerCharacter = true
	c.ID = 70
	size := image.Pt(1, 1)
	sign := structureAdmission(70, size)
	sign.UseAmount = 1
	v.SetStructures([]MapStructure{{ID: 7, Kind: 70, Size: size, Cell: image.Pt(6, 6), UseAdmission: sign}})
	var used [2]uint32
	v.SetStructureUseSink(func(hero, building uint32) { used = [2]uint32{hero, building} })
	for _, edge := range []string{"hover", "shift-hover"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
		if name, ok := v.missionHoverCursor(); !ok || name != "town" {
			t.Fatalf("%s over a usable building: %q, %v", edge, name, ok)
		}
	}
	for _, edge := range []string{"shift-press", "shift-release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	if used != [2]uint32{1, 7} || len(v.SaveApplication().Structures) != 0 {
		t.Fatalf("Shift click used %v, selected %v", used, v.SaveApplication().Structures)
	}
}

// structureReadoutHash is the picture's bounds and every byte of it.
func structureReadoutHash(img *image.RGBA) string {
	if img == nil {
		return "nil"
	}
	h := sha256.New()
	fmt.Fprint(h, img.Bounds())
	h.Write(img.Pix)
	return hex.EncodeToString(h.Sum(nil))
}

// The picture of the centred lines is pinned byte for byte, for widths of
// either parity and every length order.
func TestStructureReadoutPictureIsPinned(t *testing.T) {
	f := &text.Font{Spacing: 1, Glyphs: make([]text.Glyph, 224)}
	for i := range f.Glyphs {
		w := 4 + i%4
		g := text.Glyph{Width: w, Height: 9, Advance: 3 + i%5, Pixels: make([]text.Pixel, w*9)}
		for p := range g.Pixels {
			g.Pixels[p] = text.Pixel{Level: uint8(1 + (i+p)%15), Painted: (i+p)%3 != 0}
		}
		f.Glyphs[i] = g
	}
	pinned := []string{
		"37489ac7f275edadacba9ec274bf3db4ca9b24217c1631b5f3acf3690febe990",
		"e4bbc80b16b7ec818663da74d76aecd4faf7155672446523a5fd3894ce687529",
		"4c9345724b0576300e4e15b641f889691341dd8b6476775170df86b3ff2b6a70",
		"3af28e28540c9bfab4608195cc382332c73ef491b06272904046d7d53d430c20",
		"a944c62aedcbce5449552a7fa3118b063ad3c717dd94d802c02a8eccfa0f0b7b",
		"509cb943197a9fb241d364a67712b81fdd19ad6cb5fa052d1b4e063a9abc0449",
	}
	cases := [][3]string{
		{"Tower", "Health", "100/1000"},
		{"Barracks of the Guard", "Health", "7/9"},
		{"Gate", "Health", "1000/1000"},
		{"Wall", "Health", "12/1000"},
		{"A", "B", "C"},
		{"Keep", "Hlth", "55/70"},
	}
	for i, lines := range cases {
		if got := structureReadoutHash(composeStructureReadout(lines, f)); got != pinned[i] {
			t.Errorf("case %d %q: picture hash %s, want %s", i, lines, got, pinned[i])
		}
	}
}
