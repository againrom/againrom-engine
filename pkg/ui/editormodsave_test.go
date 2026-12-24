package ui

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"
)

// The mod window's save state line wraps inside the window at each size: a
// long state takes several rows, and every row stays on the screen.
func TestModSaveStateLineHasFocusedLayoutProperties(t *testing.T) {
	for _, size := range modPageSizes {
		e := modesWordsEditor(t, "workspace", "en", size)
		_ = e.Key("package")
		e.modStatus = strings.Repeat("The save into the mod failed because the folder is read-only. ", 6)
		modPageProperties(t, e, image.Rect(0, 0, size.X, size.Y), fmt.Sprint(size))
	}
}

// modSaveEdits is a host that saves into a mod named target.
type modSaveEdits struct {
	editorTextEdits
	target string
	saves  int // of the map alone
	whole  int // of the whole mod
	err    error
}

func (p *modSaveEdits) ModTarget() string { return p.target }
func (p *modSaveEdits) SaveIntoMod() (string, error) {
	p.whole++
	return "mods/x/mission/en/map.alm", p.err
}

func (p *modSaveEdits) SaveMapInMod() (string, error) {
	p.saves++
	if p.err != nil {
		return "", p.err
	}
	return "mods/x/mission/en/map.alm", nil
}

func modSaveEditor(t *testing.T, edits *modSaveEdits) *MapEditor {
	t.Helper()
	doc := &InspectionDocument{Viewer: litViewer(t), Source: "scenario/20.alm", Edits: edits}
	e := NewMapEditor(nil, nil, func(string) (*InspectionDocument, error) { return doc, nil })
	if err := e.Open("scenario/20.alm"); err != nil {
		t.Fatal(err)
	}
	return e
}

// Save of a map of a mod writes the map alone, Save mod the whole mod; a map
// of no mod has no Save mod.
func TestSaveGoesIntoTheModTheHostNames(t *testing.T) {
	edits := &modSaveEdits{target: "x"}
	e := modSaveEditor(t, edits)
	if got := e.saveHelp(); got != "Ctrl+Z / Ctrl+Y / Ctrl+S: save into mod x" {
		t.Fatalf("help %q", got)
	}
	if err := e.Key("saveas"); err != nil {
		t.Fatal(err)
	}
	if edits.saves != 1 || edits.writes != 0 || e.prompt.open() || e.doc.Source != "mods/x/mission/en/map.alm" || e.message != "" {
		t.Fatalf("saves %d writes %d path %v source %q message %q", edits.saves, edits.writes, e.prompt.open(), e.doc.Source, e.message)
	}
	if err := e.Key("savemod"); err != nil || edits.whole != 1 || edits.saves != 1 {
		t.Fatalf("Save mod: %v, whole %d, map %d", err, edits.whole, edits.saves)
	}
	edits.err = errors.New(`no mission of mod "x" names this map`)
	if err := e.Key("saveas"); err == nil || e.message != edits.err.Error() || e.doc.Source != "mods/x/mission/en/map.alm" {
		t.Fatalf("refusal: %v, message %q", err, e.message)
	}
}

func TestSaveAsAsksForAPathWithoutAMod(t *testing.T) {
	edits := &modSaveEdits{}
	e := modSaveEditor(t, edits)
	if got := e.saveHelp(); got != "Ctrl+Z / Ctrl+Y / Ctrl+S" {
		t.Fatalf("help %q", got)
	}
	if err := e.Key("saveas"); err != nil {
		t.Fatal(err)
	}
	if edits.saves != 0 || e.prompt.kind != promptSave {
		t.Fatalf("saves %d path %v save %v", edits.saves, e.prompt.open(), e.prompt.kind == promptSave)
	}
}
