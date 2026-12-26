package main

import (
	"image"
	"runtime"
	"time"

	"againrom/internal/appicon"
	"againrom/pkg/pathdialog"
	"againrom/pkg/ui/heldkey"
	"againrom/pkg/ui/widgetkit"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// window shows an app in an Ebitengine window. The app draws itself into an
// RGBA image; the window uploads that image when it changes.
type window struct {
	a                  *app
	img                *ebiten.Image
	dialogInputRelease bool
	repeat             heldkey.Repeat
	// scale is the device scale the last LayoutF set; 0 before the first.
	scale float64
	// off is where the picture's corner lies in device pixels; the picture is
	// centred when the window is larger than it.
	off image.Point
}

// desktop is the window system the starter ends in: the call that gives the
// window its icon and the call that runs it. A test replaces both.
var desktop = struct {
	setIcon func([]image.Image)
	run     func(ebiten.Game) error
	tell    func(title, text string) error
}{setIcon: widgetkit.SetWindowIcon, run: ebiten.RunGame}

// starterWindow is the size the starter's layout is drawn for. The window resizes
// and maximizes. The picture scales to fit the available client area.
var starterWindow = widgetkit.WindowRow{W: winW, H: winH, MinW: winW, MinH: winH, Resizable: true}

func runWindow(a *app) error {
	if a.deps.pathDialog == nil {
		a.deps.pathDialog = pathdialog.Show
	}
	ebiten.SetWindowTitle(a.t(cWindowTitle, a.starterVersion))
	widgetkit.ApplyWindowRow(starterWindow)
	ebiten.SetTPS(30)
	ebiten.SetRunnableOnUnfocused(true)
	desktop.setIcon(appicon.Images(appicon.Starter))
	return desktop.run(&window{a: a, repeat: backspaceRepeat, img: ebiten.NewImage(winW, winH)})
}

// backspaceRepeat is the launcher's row of the key repeat: Backspace alone,
// again after half a second and then fifteen times a second.
var backspaceRepeat = heldkey.Repeat{
	Keys: []ebiten.Key{ebiten.KeyBackspace},
	Read: func() (delay, interval time.Duration) { return time.Second / 2, time.Second / 15 },
}

func (w *window) Update() error {
	a := w.a
	_, erase := w.repeat.Next(time.Now())
	a.setFocused(ebiten.IsFocused())
	if w.blockDialogInput(starterInputHeld()) {
		return nil
	}
	a.poll()
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		a.click(w.cursor())
		if a.folderDialogResults != nil {
			return nil
		}
	}
	if _, dy := ebiten.Wheel(); dy != 0 {
		a.wheel(w.cursor(), widgetkit.LauncherList.WheelStep(widgetkit.Notches(dy)))
	}
	ctrl := heldkey.Command(runtime.GOOS, heldkey.Pressed)
	switch {
	case ctrl && inpututil.IsKeyJustPressed(ebiten.KeyV):
		a.pasteText()
	case !ctrl:
		a.typed(string(ebiten.AppendInputChars(nil)))
	}
	if erase || inpututil.IsKeyJustPressed(ebiten.KeyBackspace) {
		a.backspace()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter) {
		a.enter()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.escape()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		a.tab()
	}
	if a.closing {
		return ebiten.Termination
	}
	return nil
}

func (w *window) blockDialogInput(held bool) bool {
	if w.a.pollFolderDialog() {
		w.dialogInputRelease = true
		return true
	}
	if w.dialogInputRelease {
		w.dialogInputRelease = held
		return true
	}
	return false
}

func starterInputHeld() bool {
	return len(heldkey.AppendPressed(nil)) != 0 ||
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) ||
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) ||
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle)
}

func (w *window) Draw(screen *ebiten.Image) {
	if w.a.takeDirty() {
		w.img.WritePixels(w.a.render().Pix)
	}
	var op ebiten.DrawImageOptions
	if w.scale > 0 && w.scale != 1 {
		op.GeoM.Scale(w.scale, w.scale)
		op.Filter = ebiten.FilterLinear
	}
	op.GeoM.Translate(float64(w.off.X), float64(w.off.Y))
	screen.DrawImage(w.img, &op)
}

func (w *window) Layout(int, int) (int, int) { return winW, winH }

// LayoutF answers the window's device pixels and keeps their scale.
func (w *window) LayoutF(outsideW, outsideH float64) (float64, float64) {
	s := widgetkit.WindowPixels(outsideW, outsideH, widgetkit.MonitorDeviceScale())
	w.scale, w.off = widgetkit.FitContent(s.Device.X, s.Device.Y, winW, winH, s.Scale)
	return s.LayoutF()
}

func (w *window) cursor() image.Point {
	x, y := ebiten.CursorPosition()
	return image.Pt(widgetkit.PointOfFit(x, y, w.scale, w.off))
}
