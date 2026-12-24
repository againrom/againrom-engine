package widgetkit

import (
	"errors"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// linuxClipboard reads the X11 CLIPBOARD selection, which XWayland shares with a
// Wayland desktop. A write stays in the process: serving the selection needs an
// event loop. So a read answers the written text until the desktop's own changes.
type linuxClipboard struct {
	mu              sync.Mutex
	system          func() (string, error)
	own, ownAgainst string
	wrote           bool
}

func (c *linuxClipboard) read() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.system()
	if c.wrote && (err != nil || s == c.ownAgainst) {
		return c.own, nil
	}
	c.wrote = false
	return s, err
}

func (c *linuxClipboard) write(s string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ownAgainst, _ = c.system()
	c.own, c.wrote = s, true
	return nil
}

var processClipboard = linuxClipboard{system: readX11Clipboard}

func (systemEditorClipboard) Read() (string, error) { return processClipboard.read() }
func (systemEditorClipboard) Write(s string) error  { return processClipboard.write(s) }

const (
	x11SelectionNotify = 31
	x11ClipboardWait   = 500 * time.Millisecond
	// x11ClipboardWords bounds the text taken, in 32-bit words.
	x11ClipboardWords = 1 << 16
)

// readX11Clipboard asks the selection's owner for UTF-8 text through libX11, on
// a connection of its own. No owner is an empty clipboard.
func readX11Clipboard() (string, error) {
	lib, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return "", err
	}
	var (
		openDisplay  func(name uintptr) uintptr
		closeDisplay func(d uintptr) int32
		rootWindow   func(d uintptr) uintptr
		newWindow    func(d, parent uintptr, x, y int32, w, h, border uint32, borderPixel, background uintptr) uintptr
		destroy      func(d, w uintptr) int32
		atom         func(d uintptr, name string, onlyIfExists int32) uintptr
		owner        func(d, selection uintptr) uintptr
		convert      func(d, selection, target, property, requestor, when uintptr) int32
		check        func(d, w uintptr, kind int32, event *[24]uintptr) int32
		property     func(d, w, prop uintptr, offset, length int, remove int32, want uintptr, kind *uintptr, format *int32, count, after *uintptr, data **byte) int32
		free         func(p *byte) int32
	)
	for name, fn := range map[string]any{
		"XOpenDisplay": &openDisplay, "XCloseDisplay": &closeDisplay, "XDefaultRootWindow": &rootWindow,
		"XCreateSimpleWindow": &newWindow, "XDestroyWindow": &destroy, "XInternAtom": &atom,
		"XGetSelectionOwner": &owner, "XConvertSelection": &convert, "XCheckTypedWindowEvent": &check,
		"XGetWindowProperty": &property, "XFree": &free,
	} {
		purego.RegisterLibFunc(fn, lib, name)
	}
	d := openDisplay(0)
	if d == 0 {
		return "", errors.New("read clipboard: no X display")
	}
	defer closeDisplay(d)
	selection, text := atom(d, "CLIPBOARD", 0), atom(d, "UTF8_STRING", 0)
	if owner(d, selection) == 0 {
		return "", nil
	}
	w := newWindow(d, rootWindow(d), 0, 0, 1, 1, 0, 0, 0)
	defer destroy(d, w)
	convert(d, selection, text, atom(d, "AGAINROM_PASTE", 0), w, 0)
	// An XSelectionEvent's words: the type first, the property eighth.
	var event [24]uintptr
	for deadline := time.Now().Add(x11ClipboardWait); check(d, w, x11SelectionNotify, &event) == 0; {
		if time.Now().After(deadline) {
			return "", errors.New("read clipboard: the owner did not answer")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if event[7] == 0 {
		return "", nil
	}
	var kind, count, after uintptr
	var format int32
	var data *byte
	if property(d, w, event[7], 0, x11ClipboardWords, 1, 0, &kind, &format, &count, &after, &data) != 0 || data == nil {
		return "", errors.New("read clipboard: no data")
	}
	defer free(data)
	if kind != text || format != 8 {
		return "", errors.New("read clipboard: the answer is not plain text")
	}
	return string(unsafe.Slice(data, int(count))), nil
}
