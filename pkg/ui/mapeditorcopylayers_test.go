package ui

import (
	"image"
	"os"
	"strings"
	"testing"
)

// The copy window's choice with "don't show again" ticked is kept in the
// editor's profile: the next editor reading that profile copies the kept
// layers on Ctrl+C at once, and the Tools menu's window shows the window
// again once the box is unticked.
func TestCopyWindowKeepsTheChoiceItWasToldNotToShow(t *testing.T) {
	e, h, _ := terrainEditor(t)
	var saved []byte
	e.SetPanelProfile(nil, os.ErrNotExist, func(b []byte) error { saved = b; return nil })
	e.ShowCell(image.Pt(10, 10))
	boxDrag(e, image.Pt(8, 8), image.Pt(12, 11))
	_ = e.Key("copy")
	if e.prompt.kind != promptCopyLayers || e.selection.clip != nil {
		t.Fatalf("Ctrl+C on a box opened prompt %d with clip %v", e.prompt.kind, e.selection.clip)
	}
	shown := e.prompt.layers.shown()
	for i, l := range shown {
		if l.layer == CopyHeights {
			e.copyLayersSwitch(i)
		}
	}
	e.copyLayersSwitch(len(shown))
	_ = e.Key("enter")
	if e.prompt.open() || e.selection.clip == nil || !strings.HasPrefix(h.calls.lines[len(h.calls.lines)-1], "CopyArea") {
		t.Fatalf("Copy left prompt %d, clip %v, calls %q", e.prompt.kind, e.selection.clip, h.calls.lines)
	}
	if p := readPanelProfile(saved, nil); p.copySkip != CopyHeights || !p.copyQuiet {
		t.Fatalf("the profile keeps skip %b quiet %v: %s", p.copySkip, p.copyQuiet, saved)
	}

	next, nh, _ := terrainEditor(t)
	next.SetPanelProfile(saved, nil, func(b []byte) error { saved = b; return nil })
	next.ShowCell(image.Pt(10, 10))
	boxDrag(next, image.Pt(8, 8), image.Pt(12, 11))
	_ = next.Key("copy")
	if next.prompt.open() || next.selection.clip == nil || next.copyChoice() != CopyAll&^CopyHeights {
		t.Fatalf("the kept choice asked again: prompt %d, clip %v, calls %q", next.prompt.kind, next.selection.clip, nh.calls.lines)
	}
	next.menuAct(copyLayersKey)
	if next.prompt.kind != promptCopyLayers || !next.prompt.layers.quiet {
		t.Fatalf("the Tools menu row opened prompt %d", next.prompt.kind)
	}
	next.copyLayersSwitch(len(next.prompt.layers.shown()))
	_ = next.Key("enter")
	if p := readPanelProfile(saved, nil); next.copyQuiet || p.copyQuiet || p.copySkip != CopyHeights {
		t.Fatalf("Save kept quiet %v, profile %s", next.copyQuiet, saved)
	}
}
