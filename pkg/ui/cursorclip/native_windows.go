package cursorclip

import (
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	cursorUser32    = windows.NewLazySystemDLL("user32.dll")
	cursorGetClient = cursorUser32.NewProc("GetClientRect")
	cursorToScreen  = cursorUser32.NewProc("ClientToScreen")
	cursorIsIconic  = cursorUser32.NewProc("IsIconic")
	cursorClip      = cursorUser32.NewProc("ClipCursor")
	cursorGetClip   = cursorUser32.NewProc("GetClipCursor")
	cursorMetrics   = cursorUser32.NewProc("GetSystemMetrics")
)

// YUp says the client rectangle's Y grows upwards.
const YUp = false

type System struct {
	window windows.HWND
	// start is the pointer's limit at the game's start, once read is set.
	start cursorRect
	read  bool
}

type cursorPoint struct{ X, Y int32 }
type cursorRect struct{ Left, Top, Right, Bottom int32 }

// Start remembers the limit the pointer had when the game started, which a
// release gives back (MENU-542, R2-ENGINE-6030). Later calls do nothing.
func (n *System) Start(func(func())) {
	if !n.read {
		n.read = true
		cursorGetClip.Call(uintptr(unsafe.Pointer(&n.start)))
	}
}

// before is the limit Start read on the screens of now; nil where that is
// all of them or nothing.
func (n *System) before() *cursorRect {
	metric := func(index uintptr) int {
		v, _, _ := cursorMetrics.Call(index)
		return int(int32(v))
	}
	const left, top, width, height = 76, 77, 78, 79 // the virtual screen
	x, y := metric(left), metric(top)
	screens := image.Rect(x, y, x+metric(width), y+metric(height))
	r := image.Rect(int(n.start.Left), int(n.start.Top), int(n.start.Right), int(n.start.Bottom)).Intersect(screens)
	if r.Empty() || r == screens {
		return nil
	}
	return &cursorRect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
}

func (n *System) Rectangle() (image.Rectangle, bool) {
	w := windows.GetForegroundWindow()
	var process uint32
	if w == 0 {
		return image.Rectangle{}, false
	}
	if _, err := windows.GetWindowThreadProcessId(w, &process); err != nil || process != windows.GetCurrentProcessId() {
		return image.Rectangle{}, false
	}
	if iconic, _, _ := cursorIsIconic.Call(uintptr(w)); iconic != 0 {
		return image.Rectangle{}, false
	}
	var class [64]uint16
	if _, err := windows.GetClassName(w, &class[0], int32(len(class))); err != nil || windows.UTF16ToString(class[:]) != "GLFW30" {
		return image.Rectangle{}, false
	}
	var r cursorRect
	if ok, _, _ := cursorGetClient.Call(uintptr(w), uintptr(unsafe.Pointer(&r))); ok == 0 {
		return image.Rectangle{}, false
	}
	lo, hi := cursorPoint{r.Left, r.Top}, cursorPoint{r.Right, r.Bottom}
	if ok, _, _ := cursorToScreen.Call(uintptr(w), uintptr(unsafe.Pointer(&lo))); ok == 0 {
		return image.Rectangle{}, false
	}
	if ok, _, _ := cursorToScreen.Call(uintptr(w), uintptr(unsafe.Pointer(&hi))); ok == 0 {
		return image.Rectangle{}, false
	}
	n.window = w
	return image.Rect(int(lo.X), int(lo.Y), int(hi.X), int(hi.Y)), windows.GetForegroundWindow() == w
}

// Clip keeps the pointer in r. Nil frees it: to the limit it had before the
// game while the window has the focus, else wholly.
func (n *System) Clip(r *image.Rectangle) bool {
	var target *cursorRect
	if r != nil {
		if windows.GetForegroundWindow() != n.window {
			return false
		}
		target = &cursorRect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	} else if windows.GetForegroundWindow() == n.window {
		target = n.before()
	}
	ok, _, _ := cursorClip.Call(uintptr(unsafe.Pointer(target)))
	return ok != 0
}
