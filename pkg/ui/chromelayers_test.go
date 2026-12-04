package ui

import (
	"image"
	"testing"
)

// A part drawn after the object window answers for the region it paints:
// the canvas path is the region path, with no list kept beside the layers.
func TestChromeLayerOverCanvasIsItsRegion(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	e.selected = 0
	e.openObjectRecord(0, false)
	s, _, ok := e.objectSpec()
	if !ok {
		t.Fatal("the object window has no spec")
	}
	win := layoutPopup(s, e.font, e.bodyFont()).Rect
	if e.chromeOverCanvas(win) {
		t.Fatal("a part lies over the object window with none open")
	}
	e.prompt = editorPrompt{kind: promptWorkspace, scope: "pages", path: "First"}
	ps, ok := e.promptSpec()
	if !ok {
		t.Fatal("the prompt has no spec")
	}
	pr := layoutPopup(ps, e.font, e.bodyFont()).Rect
	if !e.chromeOverCanvas(pr) {
		t.Fatal("the prompt window is not reported over its own region")
	}
	if clear := image.Rect(0, 0, 1, 1); e.chromeOverCanvas(clear) {
		t.Fatal("the prompt window is reported over a region it leaves clear")
	}
	e.prompt = editorPrompt{}
	e.carry = &popupCarry{moved: true}
	if !e.chromeOverCanvas(win) {
		t.Fatal("a moved carry is not reported over the object window")
	}
}
