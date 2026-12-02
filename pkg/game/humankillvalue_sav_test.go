package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSaveWritesHumanKillValueFromCurrentState(t *testing.T) {
	o := newGroupFront(t, -1)
	app := o.App("human kill value save")
	originals, first := t.TempDir(), SaveStore{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(originals, "game1115.sav"), newGroupLiteral(t, o, false), 0600); err != nil {
		t.Fatal(err)
	}
	save, list, load := o.SaveSeams(first, OriginalStore{Dir: originals}, nil)
	app.SetSaveSeams(save, list, load)
	groundAppLoad(t, app, list, "game1115.sav")
	var held []uint32
	for _, e := range o.live.world.Entities() {
		if e.Humanoid {
			held = append(held, uint32(e.XPValue))
		}
	}
	doc, _, _ := menuSavedDocument(t, o, app, originals)
	var saved []uint32
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Human" {
			continue
		}
		v, err := savedStructureValue(r, "T1C")
		if err != nil {
			t.Fatal(err)
		}
		saved = append(saved, v)
	}
	slices.Sort(held)
	slices.Sort(saved)
	if !slices.Contains(held, 15) || !slices.Equal(held, saved) {
		t.Fatalf("Humans hold kill values %v, the SAVE writes T1C %v", held, saved)
	}
}
