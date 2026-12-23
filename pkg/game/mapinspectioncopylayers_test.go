package game

import (
	"image"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// A clip kept to some layers pastes those layers alone: each chosen cell
// plane comes from the box, and every plane not chosen stays as the target
// held it.
func TestHostAreaCopyOfChosenLayersPastesOnlyThose(t *testing.T) {
	for _, chosen := range []ui.CopyLayers{ui.CopyObjects, ui.CopyHeights} {
		s := openNewHost(t, "new/48x48")
		if _, err := s.change(func(m *mapedit.Editor) (bool, error) {
			for x := 4; x < 12; x += 2 {
				for _, plane := range []mapedit.GridLayer{mapedit.GridOverlay, mapedit.GridAltitude} {
					if err := m.SetCell(mapedit.GridRaw, plane, x, 6, uint16(x)); err != nil {
						return false, err
					}
				}
			}
			return true, nil
		}); err != nil {
			t.Fatal(err)
		}
		box := image.Rect(3, 4, 13, 9)
		full, _, err := s.CopyArea(nil, box)
		if err != nil {
			t.Fatal(err)
		}
		clip := full.(ui.InspectionClipLayers).Only(chosen)
		if got := clip.(ui.InspectionClipLayers).Layers(); got != chosen {
			t.Fatalf("the clip keeps %b, want %b", got, chosen)
		}
		src, _ := s.model.Map()
		if _, err := s.PasteRecords(clip, image.Pt(30, 20)); err != nil {
			t.Fatal(err)
		}
		now, _ := s.model.Map()
		differs := map[string]bool{}
		for y := 0; y < box.Dy(); y++ {
			for x := 0; x < box.Dx(); x++ {
				from, to := (box.Min.Y+y)*48+box.Min.X+x, (20+y)*48+30+x
				planes := []struct {
					name           string
					layer          ui.CopyLayers
					was, box, then int
				}{
					{"heights", ui.CopyHeights, int(src.Altitudes[to]), int(src.Altitudes[from]), int(now.Altitudes[to])},
					{"objects", ui.CopyObjects, int(src.Overlay[to]), int(src.Overlay[from]), int(now.Overlay[to])},
					{"tiles", ui.CopyTiles, int(src.Tiles[to]), int(src.Tiles[from]), int(now.Tiles[to])},
				}
				for _, p := range planes {
					want := p.was
					if chosen&p.layer != 0 {
						want = p.box
					}
					if p.then != want {
						t.Fatalf("%b: %s of cell (%d,%d) is %d, want %d", chosen, p.name, x, y, p.then, want)
					}
					differs[p.name] = differs[p.name] || p.was != p.box
				}
			}
		}
		if !differs["heights"] || !differs["objects"] {
			t.Fatalf("the box and the target hold the same planes %v; the paste proves nothing", differs)
		}
	}
}
