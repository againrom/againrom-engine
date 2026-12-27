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
	// frames it has kept: the page is drawn again at the window's own pixels
	// once a drag of its edge rests.
	size  widgetkit.WindowSize
	still int
	title string // the window's, as last set
	warm  bool   // the click was made ready
	// pointed is where the pointer was when its shape was last asked for.
	pointed image.Point
	shape   pointerShape
}

// desktop is the window system the starter ends in: the call that gives the
// window its icon and the call that runs it. A test replaces both.
var desktop = struct {
	setIcon func([]image.Image)
	run     func(ebiten.Game) error
	tell    func(title, text string) error
}{setIcon: widgetkit.SetWindowIcon, run: ebiten.RunGame}

// starterWindow is the window as it opens: a page one and a half times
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
	if a.deps.click == nil {
		a.deps.click = newClicker()
	}
	w := &window{a: a, repeat: backspaceRepeat}
	w.name()
	widgetkit.ApplyWindowRow(starterWindow)
	ebiten.SetTPS(30)
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetWindowClosingHandled(true)
	desktop.setIcon(appicon.Images(appicon.Starter))
	for late := time.Now().Add(artWait); a.front.reading > 0 && time.Now().Before(late); a.poll() {
		time.Sleep(time.Millisecond)
	}
	return desktop.run(w)
}

// pressKey is a key that presses the choice reached.
type pressKey struct {
	key ebiten.Key
	by  pressBy
}

var pressKeys = []pressKey{{ebiten.KeyEnter, byEnter}, {ebiten.KeyNumpadEnter, byEnter}, {ebiten.KeySpace, bySpace}}

// backspaceRepeat is the launcher's row of the key repeat: Backspace alone,
// again after half a second and then fifteen times a second.
var backspaceRepeat = heldkey.Repeat{
	Keys: []ebiten.Key{ebiten.KeyBackspace},
	Read: func() (delay, interval time.Duration) { return time.Second / 2, time.Second / 15 },
}

func (w *window) Update() error {
	a := w.a
	if ebiten.IsWindowBeingClosed() && a.mayClose() {
		return ebiten.Termination
	}
	_, erase := w.repeat.Next(time.Now())
	a.setFocused(ebiten.IsFocused())
	if w.blockDialogInput(starterInputHeld()) {
		return nil
	}
	a.poll()
	if !w.warm {
		w.warm = true
		a.warmSound()
	}
	w.fitPage()
	a.point(w.cursor())
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		a.press(w.cursor())
	}
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		a.release(w.cursor())
	}
	if a.folderDialogResults != nil {
		return nil
	}
	if _, dy := ebiten.Wheel(); dy != 0 {
		a.wheel(widgetkit.LauncherList.WheelStep(widgetkit.Notches(dy)))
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
	for _, k := range pressKeys {
		if inpututil.IsKeyJustPressed(k.key) {
			a.keyDown(k.by)
		}
	}
	for _, by := range []pressBy{byEnter, bySpace} {
		if !slices.ContainsFunc(pressKeys, func(k pressKey) bool { return k.by == by && ebiten.IsKeyPressed(k.key) }) {
			a.keyUp(by)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.escape()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			a.step(-1)
		} else {
			a.step(1)
		}
	}
	for by, keys := range map[int][]ebiten.Key{1: {ebiten.KeyArrowDown, ebiten.KeyArrowRight}, -1: {ebiten.KeyArrowUp, ebiten.KeyArrowLeft}} {
		if a.focus == fNone && slices.ContainsFunc(keys, inpututil.IsKeyJustPressed) {
			a.step(by)
		}
	}
	for by, key := range map[int]ebiten.Key{1: ebiten.KeyPageDown, -1: ebiten.KeyPageUp} {
		if inpututil.IsKeyJustPressed(key) {
			a.page(by)
		}
	}
	w.shapePointer()
	w.name()
	if a.closing {
		return ebiten.Termination
	}
	w.place()
	return nil
}

var cursorShapes = [...]ebiten.CursorShapeType{
	shapeArrow: ebiten.CursorShapeDefault, shapeHand: ebiten.CursorShapePointer, shapeCaret: ebiten.CursorShapeText,
}

// shapePointer gives the pointer the shape of what is under it.
func (w *window) shapePointer() {
	p := w.cursor()
	if p == w.pointed && !w.a.dirty {
		return
	}
	w.pointed = p
	if s := w.a.shapeAt(p); s != w.shape {
		w.shape = s
		ebiten.SetCursorShape(cursorShapes[s])
	}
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
	w.scale, w.off = widgetkit.FitContent(w.size.Device.X, w.size.Device.Y, frontW, frontH, w.size.Scale)
}

// fitPage gives the page the window's own pixels once its size rests.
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
	// The picture is the window's: another size only while an edge is dragged.
	size := w.img.Bounds().Size()
	scale, off := widgetkit.FitContent(screen.Bounds().Dx(), screen.Bounds().Dy(), size.X, size.Y, 1)
	if scale > 0 && scale != 1 {
		op.GeoM.Scale(scale, scale)
		op.Filter = ebiten.FilterLinear
	}
	op.GeoM.Translate(float64(off.X), float64(off.Y))
	screen.DrawImage(w.img, &op)
}

func (w *window) Layout(int, int) (int, int) { return frontW, frontH }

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
