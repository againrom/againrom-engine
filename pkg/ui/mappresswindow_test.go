//go:build darwin && realwindow && !dialoguegpu && !terrainseamgpu && !statusbargpu

package ui

import (
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// mainThread carries a window's whole run to the process's first thread, the
// only one that may own a window here.
var mainThread = make(chan func())

func init() { runtime.LockOSThread() }

func TestMain(m *testing.M) {
	go func() { os.Exit(m.Run()) }()
	for run := range mainThread {
		run()
	}
}

// pressedMap runs the App's own update with the left button pressed on the
// middle of the map: up, held, up, held again until the window ends.
type pressedMap struct {
	*App
	frame, focused, held, kept int
	failure                    string
}

const pressWarmUp, pressHeld, pressFree, pressEnd = 30, 90, 120, 180

func (g *pressedMap) Update() error {
	g.frame++
	down := g.frame > pressWarmUp && g.frame <= pressHeld || g.frame > pressFree
	v := g.flow.viewer
	in := readAppInput(g.activeMissionKeys(), g.activePlayerKeys(), g.activeQuestCard(), keyAgain{})
	x, y, ok := v.place.FrameToWindow(image.Pt(v.cam.ViewW/2, v.cam.ViewH/2))
	if !ok {
		g.failure = "the middle of the map has no place in the window"
		return ebiten.Termination
	}
	in.Unfocused, in.CursorX, in.CursorY = false, x, y
	in.Viewer.Unfocused, in.Viewer.CursorX, in.Viewer.CursorY = false, x, y
	in.Viewer.PrimaryDown = down
	in.PrimaryPressed = g.frame == pressWarmUp+1 || g.frame == pressFree+1
	in.PrimaryReleased = g.frame == pressHeld+1
	g.step(in, time.Now())
	g.applyPointerMode(false)
	if ebiten.IsFocused() {
		g.focused++
	}
	if down {
		g.held++
		if g.pointerClip.part.Empty() {
			g.failure = "the press on the map keeps the pointer in no part of it"
			return ebiten.Termination
		}
	}
	if g.pointerClip.clipped {
		g.kept++
		if !down {
			g.failure = "the released button leaves the pointer kept in the map"
			return ebiten.Termination
		}
	}
	if g.frame >= pressEnd {
		return ebiten.Termination
	}
	return nil
}

// A left press on the map in a real window goes on: the system keeps the
// pointer in the map and the frames run. A window that stands still for a
// minute fails with the stack of every goroutine.
func TestAMapPressInARealWindowGoesOn(t *testing.T) {
	a, _ := mkOnMap(t)
	g := &pressedMap{App: a}
	done := make(chan error, 1)
	mainThread <- func() {
		w, h := monitorSize()
		configureStartupWindow(w, h, runtime.GOOS, true)
		err := ebiten.RunGame(g)
		a.pointerClip.release()
		done <- err
	}
	select {
	case err := <-done:
		t.Logf("%d frames, %d with the focus, %d with the button held, %d with the pointer kept", g.frame, g.focused, g.held, g.kept)
		if err != nil || g.failure != "" {
			t.Fatalf("the window ended with %v: %s", err, g.failure)
		}
		if g.frame != pressEnd || a.pointerClip.clipped {
			t.Fatalf("ended at frame %d of %d, pointer still kept: %t", g.frame, pressEnd, a.pointerClip.clipped)
		}
		if g.focused == g.frame && g.kept == 0 {
			t.Fatal("the window had the focus, and the pointer was never kept in the map")
		}
	case <-time.After(time.Minute):
		stacks := make([]byte, 1<<22)
		t.Fatalf("the window stands still at frame %d, the first press came at frame %d\n%s",
			g.frame, pressWarmUp+1, stacks[:runtime.Stack(stacks, true)])
	}
}
