package game

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// A pasted unit or building belongs to the player it was copied from, on the
// same map opened again and on another map, whatever his slot there is. A map
// without him refuses the paste by his name.
func TestPasteKeepsThePlayerAndNotHisSlot(t *testing.T) {
	const owner = "New Player 3"
	for _, game := range []struct {
		name string
		x    *MapInspector
		raw  []byte
	}{
		{"first", formHost(groupEditor(t, groupMap(t, 3))).inspector, groupMap(t, 3)},
		{"second", secondTestInspector(t), secondFixtureMap()},
	} {
		t.Run(game.name, func(t *testing.T) {
			open := func(raw []byte, source string) *mapInspectionEdits {
				t.Helper()
				d, err := game.x.inspect(raw, source)
				if err != nil {
					t.Fatal(err)
				}
				return d.Edits.(*mapInspectionEdits)
			}
			m := open(game.raw, "one.alm").model
			for m.Count(mapedit.KindPlayer) < 3 {
				rec, err := m.NewPlayerRecord()
				if err == nil {
					_, err = m.Place(mapedit.KindPlayer, rec)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			for _, k := range []mapedit.Kind{mapedit.KindUnit, mapedit.KindStructure} {
				for i := range m.Count(k) {
					if err := m.SetField(k, i, "owner", 3); err != nil {
						t.Fatal(err)
					}
				}
			}
			raw := m.Bytes()
			named := func(second, third string) []byte {
				t.Helper()
				other := open(raw, "other.alm").model
				for i, name := range map[int]string{1: second, 2: third} {
					if err := other.SetTextField(mapedit.KindPlayer, i, "name", name); err != nil {
						t.Fatal(err)
					}
				}
				return other.Bytes()
			}

			again := open(raw, "one.alm")
			if _, err := again.Delete(ui.KindPlayer, 1); err != nil {
				t.Fatal(err)
			}
			moved := open(named(owner, "Neighbour"), "other.alm")
			without := open(named("Neighbour", "Stranger"), "without.alm")
			for _, c := range []struct {
				ref ui.RecordRef
				to  image.Point
			}{
				{ui.RecordRef{Kind: ui.KindUnit, Index: 0}, image.Pt(10, 20)},
				{ui.RecordRef{Kind: ui.KindStructure, Index: 0}, image.Pt(19, 10)},
			} {
				clip, _, err := open(raw, "one.alm").CopyRecords([]ui.RecordRef{c.ref})
				if err != nil {
					t.Fatal(err)
				}
				for name, h := range map[string]*mapInspectionEdits{"opened again": again, "another map": moved} {
					edit, err := h.PasteRecords(clip, c.to)
					if err != nil || len(edit.Selected) != 1 {
						t.Fatalf("%s, %v: %v, %v", name, c.ref, edit.Refusals, err)
					}
					if got, err := h.model.FieldValue(editKinds[c.ref.Kind], edit.Selected[0].Index, "owner"); err != nil || got != 2 {
						t.Errorf("%s, %v: the copy is of player %d, want 2, %q: %v", name, c.ref, got, owner, err)
					}
				}
				before := without.model.Bytes()
				if _, err := without.PasteRecords(clip, c.to); err == nil || !strings.Contains(err.Error(), owner) || !bytes.Equal(before, without.model.Bytes()) {
					t.Errorf("%v pasted on a map without %q: %v", c.ref, owner, err)
				}
			}
		})
	}
}
