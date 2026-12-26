package main

import (
	"runtime"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/ui/widgetkit"
)

// skipWindowSystemOffMainThread skips a test that reaches the window system on
// macOS, where the window system starts only on the main thread and a test
// runs on another; the starter itself calls it from main.
func skipWindowSystemOffMainThread(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS starts the window system only on the main thread")
	}
}

func TestStarterWindowRowHoldsItsForm(t *testing.T) {
	skipWindowSystemOffMainThread(t)
	if want := (widgetkit.WindowRow{W: 960, H: 720, MinW: 640, MinH: 480, Resizable: true}); starterWindow != want {
		t.Fatalf("starterWindow = %+v, want %+v", starterWindow, want)
	}
	w, h := ebiten.WindowSize()
	minW, minH, maxW, maxH := ebiten.WindowSizeLimits()
	resizing := ebiten.WindowResizingMode()
	t.Cleanup(func() {
		ebiten.SetWindowSizeLimits(minW, minH, maxW, maxH)
		ebiten.SetWindowSize(w, h)
		ebiten.SetWindowResizingMode(resizing)
	})
	widgetkit.ApplyWindowRow(starterWindow)
	gw, gh := ebiten.WindowSize()
	if mw, mh, _, _ := ebiten.WindowSizeLimits(); gw < mw || gh < mh || gw > starterWindow.W || gh > starterWindow.H {
		t.Errorf("window %dx%d, minimum %dx%d, want the fitted starter size", gw, gh, mw, mh)
	}
	if got := ebiten.WindowResizingMode(); got != ebiten.WindowResizingModeEnabled {
		t.Errorf("resizing mode %v, want enabled", got)
	}
}
