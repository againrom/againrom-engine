package ui

import (
	"image"
	"strings"
	"testing"
)

// The terrain page's "no grounds yet" note stands only while the page's grid
// holds no ground of the mod, whichever ground is chosen.
func TestTerrainEmptyNoteIsAbsentWhenTheModHasGrounds(t *testing.T) {
	e, _ := selectedTextEditor(t, panelFont(), image.Pt(1920, 1080))
	for i, r := range modPageWords {
		if r.name == "terrain" {
			e.modPage = i
		}
	}
	note := strings.Fields(e.plainWord("editor.terrain.empty"))[0]
	has := func(caps map[int64]string) bool {
		e.obj.fields = []InspectionField{{Key: "grounds", Grid: true, Captions: caps}}
		s := popupSpec{Width: 900}
		var links []int
		e.modListRows(&s, &links, func(int, string, bool) int { return 0 })
		for _, r := range s.Rows {
			if strings.Contains(r.Label, note) {
				return true
			}
		}
		return false
	}
	if !has(nil) {
		t.Error("no mod ground: the note is missing")
	}
	if has(map[int64]string{1: "Swamp"}) {
		t.Error("a mod ground is held: the note still shows")
	}
}
