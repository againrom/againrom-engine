package cursorclip

import (
	"image"
	"runtime"
	"structs"

	"github.com/ebitengine/purego/objc"
)

var cursorConfineSelector = objc.RegisterName("setMouseConfinementRect:")

// YUp says the client rectangle's Y grows upwards.
const YUp = true

type System struct {
	window objc.ID
	// main runs a function on the main thread and returns after it.
	main func(func())
}

type cursorCocoaRect struct {
	_          structs.HostLayout
	X, Y, W, H float64
}

// onMain runs AppKit calls on the window's thread, by the window loop's own
// queue. That thread waits for the game's and serves no queue of the system
// meanwhile, so a wait for the system's main queue would never end. On the main
// thread itself, after the loop, the calls run at once.
func (n *System) onMain(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if objc.Send[bool](objc.ID(objc.GetClass("NSThread")), objc.RegisterName("isMainThread")) {
		f()
		return
	}
	if n.main != nil {
		n.main(f)
	}
}

// Start takes the window loop's way to the main thread. There is no limit to
// remember: one set here belongs to the game's window.
func (n *System) Start(main func(func())) { n.main = main }

func (n *System) Rectangle() (r image.Rectangle, focused bool) {
	n.onMain(func() {
		w := cursorCocoaWindow()
		if w == 0 {
			return
		}
		bounds := objc.Send[cursorCocoaRect](w.Send(objc.RegisterName("contentView")), objc.RegisterName("bounds"))
		if bounds.W <= 0 || bounds.H <= 0 {
			return
		}
		if n.window != w {
			n.set(nil)
			n.window = w.Send(objc.RegisterName("retain"))
		}
		r = image.Rect(int(bounds.X), int(bounds.Y), int(bounds.X+bounds.W), int(bounds.Y+bounds.H))
		focused = true
	})
	return
}

func cursorCocoaWindow() objc.ID {
	app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
	w := app.Send(objc.RegisterName("keyWindow"))
	if w == 0 || !objc.Send[bool](app, objc.RegisterName("isActive")) ||
		objc.Send[bool](w, objc.RegisterName("isMiniaturized")) ||
		!objc.Send[bool](w, objc.RegisterName("respondsToSelector:"), cursorConfineSelector) {
		return 0
	}
	return w
}

func (n *System) Clip(r *image.Rectangle) (ok bool) {
	n.onMain(func() { ok = n.set(r) })
	return
}

func (n *System) set(r *image.Rectangle) bool {
	if n.window == 0 {
		return r == nil
	}
	var bounds cursorCocoaRect
	if r != nil {
		if cursorCocoaWindow() != n.window {
			n.set(nil)
			return false
		}
		bounds = cursorCocoaRect{X: float64(r.Min.X), Y: float64(r.Min.Y), W: float64(r.Dx()), H: float64(r.Dy())}
	}
	n.window.Send(cursorConfineSelector, bounds)
	if r == nil {
		n.window.Send(objc.RegisterName("release"))
		n.window = 0
	}
	return true
}
