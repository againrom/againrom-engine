package game

import (
	"image"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// TestTownSeatClockKeepsEachSeatsFrame holds the first game's inn seats to
// their step: the selected cell steps once more than 125 ms have passed, a new
// selection restarts nothing, and the cell it leaves keeps its frame.
func TestTownSeatClockKeepsEachSeatsFrame(t *testing.T) {
	f := shellFrontEnd()
	now := time.Unix(100, 0)
	f.TownAnimationNow = func() time.Time { return now }
	art := &ui.TownTavernArt{}
	for i := range art.UnitFrames {
		for range 3 {
			art.UnitFrames[i] = append(art.UnitFrames[i], image.NewRGBA(image.Rect(0, 0, 48, 64)))
		}
		art.Units[i] = art.UnitFrames[i][0]
	}
	f.TownTavernArt = resolved(art, nil)
	s := f.townUI
	s.room = roomTavern
	s.TavernInteriorActive(true)
	if cells := s.tavernSurfaceCells(); len(cells) < 2 || len(cells[0].Frames) != 3 || len(cells[1].Frames) != 3 {
		t.Fatalf("the fixture's roster has %d cells", len(cells))
	}
	step := func(ms int) (int, int) {
		now = now.Add(time.Duration(ms) * time.Millisecond)
		s.AdvanceTownSurfaceAnimation()
		cells := s.TownSurface().Cells
		return cells[0].Frame, cells[1].Frame
	}
	pick := func(i int) {
		s.TownSurfaceClick(ui.TownSurfaceControl{Kind: ui.TownSurfaceControlCell, Index: i}, false)
	}
	pick(0)
	a, b := step(1000)
	if x, y := step(125); x != a || y != b {
		t.Fatalf("125 ms: frames %d,%d after %d,%d", x, y, a, b)
	}
	if x, y := step(1); x != a+1 || y != b {
		t.Fatalf("126 ms: frames %d,%d after %d,%d", x, y, a, b)
	}
	step(60)
	pick(1)
	if x, y := step(66); x != a+1 || y != b+1 {
		t.Fatalf("after a new selection: frames %d,%d, want %d,%d", x, y, a+1, b+1)
	}
}
