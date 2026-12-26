package main

import (
	"image"
	"runtime"
	"slices"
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
	// size is the window's in device pixels and in points. still counts the
	// frames it has kept: the front page is drawn again at the window's own
	// pixels once a drag of its edge rests.
	size  widgetkit.WindowSize
	still int
	title string // the window's, as last set
	// roomy is set once the window was given room for a page of lists, room is
	// its size there: it is not asked again while it keeps that size.
	room  image.Point
	roomy bool
}

// desktop is the window system the starter ends in: the call that gives the
// window its icon and the call that runs it. A test replaces both.
var desktop = struct {
	setIcon func([]image.Image)
	run     func(ebiten.Game) error
	tell    func(title, text string) error
}{setIcon: widgetkit.SetWindowIcon, run: ebiten.RunGame}

// starterWindow is the window as it opens: the front page one and a half times
// its size, or what the screen has room for. The window resizes and maximizes.
// The page scales to fit the available client area.
var starterWindow = widgetkit.WindowRow{W: frontW * 3 / 2, H: frontH * 3 / 2, MinW: frontW, MinH: frontH, Resizable: true}

// artWait is how long the window waits for the pictures of the front page
// before it opens without them.
const artWait = 400 * time.Millisecond

func runWindow(a *app) error {
	if a.deps.pathDialog == nil {
		a.deps.pathDialog = pathdialog.Show
	}
	w := &window{a: a, repeat: backspaceRepeat}
	w.name()
	widgetkit.ApplyWindowRow(starterWindow)
	ebiten.SetTPS(30)
	ebiten.SetRunnableOnUnfocused(true)
	desktop.setIcon(appicon.Images(appicon.Starter))
	for late := time.Now().Add(artWait); a.front.reading > 0 && time.Now().Before(late); a.poll() {
		time.Sleep(time.Millisecond)
	}
	return desktop.run(w)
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
	w.fitPage()
	a.point(w.cursor())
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
		if ebiten.IsKeyPressed(ebiten.KeyShift) && a.view == viewFront {
			a.stepFront(-1)
		} else {
			a.tab()
		}
	}
	for by, keys := range map[int][]ebiten.Key{1: {ebiten.KeyArrowDown, ebiten.KeyArrowRight}, -1: {ebiten.KeyArrowUp, ebiten.KeyArrowLeft}} {
		if slices.ContainsFunc(keys, inpututil.IsKeyJustPressed) {
			a.stepFront(by)
		}
	}
	w.name()
	if a.closing {
		return ebiten.Termination
	}
	w.place()
	w.makeRoom()
	return nil
}

// name puts the title of the window into the starter's language.
func (w *window) name() {
	if title := w.a.t(cWindowTitle, w.a.starterVersion); title != w.title {
		w.title = title
		ebiten.SetWindowTitle(title)
	}
}

// place fits the shown page into the window.
func (w *window) place() {
	pageW, pageH := w.a.pageSize()
	w.scale, w.off = widgetkit.FitContent(w.size.Device.X, w.size.Device.Y, pageW, pageH, w.size.Scale)
}

// fitPage gives the front page the window's own pixels once its size rests.
func (w *window) fitPage() {
	if w.a.front.face.size == w.size.Device || w.size.Device == (image.Point{}) {
		w.still = 0
		return
	}
	if w.still++; w.still > 4 || w.img == nil {
		w.a.front.face.setSize(w.size.Device)
		w.a.dirty = true
	}
}

// makeRoom enlarges a window too small for a page of lists and fields, which
// is drawn in dots of one size, as far as the screen allows. The front page
// fills whatever the window is.
func (w *window) makeRoom() {
	if w.a.view == viewFront {
		w.roomy = w.roomy && w.size.Points == w.room
		return
	}
	small := w.size.Points.X < winW || w.size.Points.Y < winH
	if w.room = w.size.Points; w.roomy || !small || ebiten.IsWindowMaximized() || ebiten.IsFullscreen() {
		w.roomy = true
		return
	}
	w.roomy = true
	row := starterWindow
	row.W, row.H = max(w.size.Points.X, winW), max(w.size.Points.Y, winH)
	widgetkit.ApplyWindowRow(row)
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
	if w.a.takeDirty() || w.img == nil {
		pic := w.a.render()
		if w.img == nil || w.img.Bounds().Size() != pic.Rect.Size() {
			w.img = ebiten.NewImage(pic.Rect.Dx(), pic.Rect.Dy())
		}
		w.img.WritePixels(pic.Pix)
	}
	var op ebiten.DrawImageOptions
	scale, off := w.scale, w.off
	if w.a.view == viewFront {
		// The picture is the window's: another size only while an edge is dragged.
		size := w.img.Bounds().Size()
		scale, off = widgetkit.FitContent(screen.Bounds().Dx(), screen.Bounds().Dy(), size.X, size.Y, 1)
	}
	if scale > 0 && scale != 1 {
		op.GeoM.Scale(scale, scale)
		op.Filter = ebiten.FilterLinear
	}
	op.GeoM.Translate(float64(off.X), float64(off.Y))
	screen.DrawImage(w.img, &op)
}

func (w *window) Layout(int, int) (int, int) { return w.a.pageSize() }

// LayoutF answers the window's device pixels and keeps their scale.
func (w *window) LayoutF(outsideW, outsideH float64) (float64, float64) {
	if size := widgetkit.WindowPixels(outsideW, outsideH, widgetkit.MonitorDeviceScale()); size != w.size {
		w.size, w.still = size, 0
	}
	w.place()
	return w.size.LayoutF()
}

func (w *window) cursor() image.Point {
	x, y := ebiten.CursorPosition()
	return image.Pt(widgetkit.PointOfFit(x, y, w.scale, w.off))
}
