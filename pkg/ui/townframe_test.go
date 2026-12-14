package ui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestTownLayersNameWhatTheCPUFrameSkips pins the town set: the room with its
// children (TOWN-618), the widened frame, the boxes over it, then the window
// steps, and a reason beside every step the CPU frame leaves out.
func TestTownLayersNameWhatTheCPUFrameSkips(t *testing.T) {
	want := []string{"room", "widen", "dialogue", "game menu", "tooltip", "canvas to window", "pointer"}
	var got, skipped []string
	placed := false
	for _, l := range townLayers {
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
		if l.editor {
			t.Errorf("%s: the town frame has no editor step", l.name)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("townLayers = %q, want %q", got, want)
	}
	if want := []string{"canvas to window", "pointer"}; !slices.Equal(skipped, want) {
		t.Fatalf("CPU skips %q, want %q", skipped, want)
	}
}

// TestBothExecutorsWalkTheTownUnderAnOpenMenu runs App.Draw and the headless
// frame over a recording copy of the town set with the game menu open over a
// town: the window runs every step once in order, the CPU every step that has
// a cpu, and the game menu step of each stands on the same menu plan.
func TestBothExecutorsWalkTheTownUnderAnOpenMenu(t *testing.T) {
	orig := townLayers
	t.Cleanup(func() { townLayers = orig })
	a := newTestApp(t, appRows(3), okLoader(t))
	a.SetTown(&stubTown{rows: []TownRow{{Text: "the square", Choosable: true}}})
	a.flow.showTown("")
	a.flow.openGameMenu(ScreenTown)
	if a.Screen() != ScreenGameMenu || a.flow.mapShowing() {
		t.Fatalf("setup: screen %v, map showing %v", a.Screen(), a.flow.mapShowing())
	}
	var window, cpu, all, composed []string
	var windowPlan, cpuPlan gameMenuPlan
	var windowOK, cpuOK bool
	rec := make([]townLayer, len(orig))
	for i, l := range orig {
		r := l
		r.window = func(a *App, screen *ebiten.Image, f *townWindowPass) {
			window = append(window, l.name)
			if l.name == "game menu" {
				windowPlan, windowOK = a.planGameMenu(f.present.Bounds(), menuOnWideCanvas)
			}
			l.window(a, screen, f)
		}
		if l.cpu != nil {
			r.cpu = func(a *App, f *townCPUPass) error {
				cpu = append(cpu, l.name)
				if l.name == "game menu" {
					cpuPlan, cpuOK = a.planGameMenu(f.wide.Bounds(), menuOnWideCanvas)
				}
				return l.cpu(a, f)
			}
			composed = append(composed, l.name)
		}
		all = append(all, l.name)
		rec[i] = r
	}
	townLayers = rec
	a.Draw(ebiten.NewImage(a.winW, a.winH))
	if _, _, err := a.headlessFrame(false); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(window, all) {
		t.Errorf("window ran %q, want %q", window, all)
	}
	if !slices.Equal(cpu, composed) {
		t.Errorf("CPU ran %q, want %q", cpu, composed)
	}
	if !windowOK || !cpuOK || !windowPlan.dimmed || len(windowPlan.blits.blits) == 0 {
		t.Fatalf("menu plan: window %v, CPU %v, dimmed %v, %d blits", windowOK, cpuOK, windowPlan.dimmed, len(windowPlan.blits.blits))
	}
	if !reflect.DeepEqual(windowPlan, cpuPlan) {
		t.Fatalf("the window's menu plan %+v differs from the CPU's %+v", windowPlan, cpuPlan)
	}
}
