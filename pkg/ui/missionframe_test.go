package ui

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestMissionLayersNameWhatTheCPUFrameSkips pins the plan: the steps in the
// original's paint order, and a reason beside every step or part of one the
// CPU frame leaves out.
func TestMissionLayersNameWhatTheCPUFrameSkips(t *testing.T) {
	want := []string{
		// MENU-238, R2-ENGINE-4176: the map, the edge fills, the message
		// lines, the F12 box.
		"map", "marks", "path strokes", "numerals", "backings", "readout", "message", "frame rate",
		// MENU-239, MENU-240, MENU-241, R2-ENGINE-4177..4179: the map view's children.
		"quest card", "mission tip", "pack bar", "spellbook", "chat entry", "cursor mode",
		// MENU-237, R2-ENGINE-4175: minimap, command panel, character panel;
		// the filler under the card (DIV-6340).
		"minimap", "command panel", "panel", "column filler", "mission card", "structure readout", "worn",
		// MENU-242, R2-ENGINE-4180: boxes over the frame with the darkening under them.
		"gold", "popup backdrop", "tooltip",
		"map to window", "canvas to window", "text overlay", "game menu",
		// AI-CURSOR-219, R2-ENGINE-4181: the pointer at every present.
		"pointer"}
	var got, skipped []string
	placed := false
	for _, l := range missionLayers {
		got = append(got, l.name)
		if l.window == nil {
			t.Errorf("%s: no window step", l.name)
		}
		if l.cpu == nil && l.cpuSkips == "" {
			t.Errorf("%s: the CPU frame skips it without saying so", l.name)
		}
		if l.cpu == nil {
			skipped = append(skipped, l.name)
		}
		if placed && !l.placed {
			t.Errorf("%s: a canvas step after a placed one", l.name)
		}
		placed = placed || l.placed
		if l.editor != (l.name == "map" || l.placed && l.name != "game menu" && l.name != "pointer") {
			t.Errorf("%s: editor %v", l.name, l.editor)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("missionLayers = %q, want %q", got, want)
	}
	wantSkipped := []string{"path strokes", "readout", "frame rate", "mission tip", "cursor mode", "mission card",
		"structure readout", "worn", "gold", "tooltip", "text overlay", "pointer"}
	if !slices.Equal(skipped, wantSkipped) {
		t.Fatalf("CPU skips %q, want %q", skipped, wantSkipped)
	}
}

// TestBothExecutorsWalkTheMissionLayers runs Viewer.Draw and the headless
// frame over a recording copy of the list: the window runs every step once
// in order, the CPU every step that has a cpu, in the same order.
func TestBothExecutorsWalkTheMissionLayers(t *testing.T) {
	orig := missionLayers
	t.Cleanup(func() { missionLayers = orig })
	var window, cpu, all, composed []string
	rec := make([]missionLayer, len(orig))
	for i, l := range orig {
		r := l
		r.window = func(v *Viewer, screen *ebiten.Image, f *windowPass) {
			window = append(window, l.name)
			l.window(v, screen, f)
		}
		if l.cpu != nil {
			r.cpu = func(v *Viewer, f *cpuPass) error {
				cpu = append(cpu, l.name)
				return l.cpu(v, f)
			}
			composed = append(composed, l.name)
		}
		all = append(all, l.name)
		rec[i] = r
	}
	missionLayers = rec
	v := zoomViewer(t, false, true, 1.2)
	v.Layout(1920, 1080)
	screen := ebiten.NewImage(1920, 1080)
	v.Draw(screen)
	if _, _, err := v.headlessMissionFrame(image.Pt(1920, 1080)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(window, all) {
		t.Errorf("window ran %q, want %q", window, all)
	}
	if !slices.Equal(cpu, composed) {
		t.Errorf("CPU ran %q, want %q", cpu, composed)
	}
}

// TestMapChildrenPaintInTheOrderTheyOpened: the mission tip opened before the
// QUESTS card lies under it, opened after it over it.
func TestMapChildrenPaintInTheOrderTheyOpened(t *testing.T) {
	open := [mapChildCount]bool{}
	saved := mapChildren
	t.Cleanup(func() { mapChildren = saved })
	for i := range mapChildren {
		mapChildren[i].open = func(*Viewer) bool { return open[i] }
	}
	v := &Viewer{}
	order := func() []string {
		v.stepMapChildren()
		var out []string
		for _, l := range v.frameLayers(missionLayers) {
			for i, c := range mapChildren {
				if c.layer == l.name && open[i] {
					out = append(out, l.name)
				}
			}
		}
		return out
	}
	for _, s := range []struct {
		child int
		open  bool
		want  []string
	}{
		{1, true, []string{"mission tip"}},
		{0, true, []string{"mission tip", "quest card"}},
		{3, true, []string{"mission tip", "quest card", "spellbook"}},
		{1, false, []string{"quest card", "spellbook"}},
		{1, true, []string{"quest card", "spellbook", "mission tip"}},
	} {
		open[s.child] = s.open
		if got := order(); !slices.Equal(got, s.want) {
			t.Fatalf("children paint %q, want %q", got, s.want)
		}
	}
	if got := v.frameLayers(missionLayers); len(got) != len(missionLayers) {
		t.Fatalf("%d layers, want %d", len(got), len(missionLayers))
	}
}

// TestTheFrameUnderAnOpenGameMenuHoldsAcrossTicks: the pointer held at the
// window's right edge scrolls the map from one tick to the next, and with the
// game menu open the same ticks leave the drawn frame and the camera unchanged
// (MENU-242, R2-ENGINE-4180).
func TestTheFrameUnderAnOpenGameMenuHoldsAcrossTicks(t *testing.T) {
	a, v, _ := atOnMap(t)
	edge := atFrame(a.winW-1, a.winH/2)
	now := atAt
	screen := ebiten.NewImage(a.winW, a.winH)
	defer screen.Dispose()
	frame := func() []byte {
		t.Helper()
		now = now.Add(100 * time.Millisecond)
		a.step(edge, now)
		a.Draw(screen)
		vals, known := frameValues(v)
		return fmt.Appendf(nil, "%v %v %v %v", v.Camera().X, v.Camera().Y, vals, known)
	}
	if before := frame(); bytes.Equal(before, frame()) {
		t.Fatalf("setup: the edge did not move the map (camera %v,%v)", v.Camera().X, v.Camera().Y)
	}
	esc := edge
	esc.Escape = true
	a.step(esc, now)
	if a.Screen() != ScreenGameMenu {
		t.Fatalf("setup: Escape landed on %v, want the game menu", a.Screen())
	}
	before := frame()
	for range 3 {
		if !bytes.Equal(before, frame()) {
			t.Fatalf("the frame under the open game menu changed between ticks (camera %v,%v)", v.Camera().X, v.Camera().Y)
		}
	}
}
