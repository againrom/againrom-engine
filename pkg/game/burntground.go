package game

import (
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// A Fire Ball's burst sets fire to the 3 by 3 block around its cell on one
// call of its driver and blackens it on a later one, whatever the blast's
// spread, but for water that no object covers (MAGIC-948, ANIM-103).
const burstBurnRadius = 1

// burntGround is the client's own memory of the fires (MAGIC-629): no SAVE
// holds it, so a LOAD shows the World's scorched cells alone.
type burntGround struct {
	// marks is the cells the bursts blackened, held the World's new cells whose
	// burst has not blackened them yet, seen the World's cells at the last tick.
	marks, held, seen []uint16
	// noted is false until the first tick.
	noted bool
}

// noteBurntGround marks what the bursts light and blacken in this tick.
func (mw *mapWorld) noteBurntGround() {
	var m *alm.Map
	if mw.mission != nil && mw.mission.state != nil {
		m = mw.mission.state.Map
	}
	b, scorched := &mw.burnt, mw.world.ScorchedCells()
	var waits []uint16
	for _, p := range mw.world.SavedProjectiles().Items {
		row := rules.PictureCapabilityOf(mw.world.SpellGame(), p.Picture)
		if row.BurnPhase == 0 || p.ActionPhase > row.BurnPhase {
			continue
		}
		blacken := p.ActionPhase == row.BurnPhase
		block := burstBlock(p.X/256, p.Y/256, mw.world.Bounds(), !b.noted, blacken)
		switch {
		case blacken:
			for _, key := range block {
				if !bareWater(m, int(key&255), int(key>>8)) {
					b.marks = insertCell(b.marks, key)
				}
			}
			continue
		case p.ActionPhase == row.FirePhase && mw.view != nil:
			mw.view.BurnCellsAt(block, uint64(mw.world.Tick()))
		}
		for _, key := range block {
			waits = insertCell(waits, key)
		}
	}
	var held []uint16
	for _, key := range waits {
		_, was := slices.BinarySearch(b.seen, key)
		if _, is := slices.BinarySearch(scorched, key); is && (slices.Contains(b.held, key) || b.noted && !was) {
			held = append(held, key)
		}
	}
	b.held, b.seen, b.noted = held, scorched, true
}

// burstBlock is the cells of the map a burst at cell (cx, cy) covers.
func burstBlock(cx, cy int32, size sim.Bounds, first, blacken bool) []uint16 {
	var out []uint16
	if first {
		cx, cy = 0, 0
		// After LOAD the tile offset of (-1,1) is width-1 (MAGIC-909).
		if blacken && size.Width > 2 && size.Width <= 256 {
			out = append(out, uint16(size.Width-1))
		}
	}
	for y := max(cy-burstBurnRadius, 0); y <= min(cy+burstBurnRadius, size.Height-1, 255); y++ {
		for x := max(cx-burstBurnRadius, 0); x <= min(cx+burstBurnRadius, size.Width-1, 255); x++ {
			out = append(out, uint16(y<<8|x))
		}
	}
	return out
}

// bareWater reports a water cell of m without an object.
func bareWater(m *alm.Map, x, y int) bool {
	if m == nil {
		return false
	}
	i := y*m.Width + x
	return i < len(m.Tiles) && terrain.IsWaterGroup(int(m.Tiles[i]>>6&0x7f)) && (i >= len(m.Overlay) || m.Overlay[i] == 0)
}

func insertCell(cells []uint16, key uint16) []uint16 {
	if at, found := slices.BinarySearch(cells, key); !found {
		return slices.Insert(cells, at, key)
	}
	return cells
}

// blackenedCells is every cell drawn burnt, in packed-cell order: the World's
// scorched cells, but for those a burst has yet to blacken, and its marks.
func (mw *mapWorld) blackenedCells() []uint16 {
	cells := slices.DeleteFunc(mw.world.ScorchedCells(), func(key uint16) bool {
		_, held := slices.BinarySearch(mw.burnt.held, key)
		return held
	})
	for _, key := range mw.burnt.marks {
		cells = insertCell(cells, key)
	}
	return cells
}
