package game

import (
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
)

// A Fire Ball's burst blackens the 3 by 3 block around its cell on the call its
// picture's row names, whatever the blast's spread, but for water that no
// object covers (ANIM-103).
const burstBurnRadius = 1

// noteBurntGround adds the blocks the bursts blacken in this tick. The marks
// are the client's own: no SAVE holds one, so a LOAD shows the World's
// scorched cells alone (MAGIC-629).
func (mw *mapWorld) noteBurntGround() {
	size := mw.world.Bounds()
	var m *alm.Map
	if mw.mission != nil && mw.mission.state != nil {
		m = mw.mission.state.Map
	}
	for _, p := range mw.world.SavedProjectiles().Items {
		if phase := rules.PictureCapabilityOf(mw.world.SpellGame(), p.Picture).BurnPhase; phase != 0 && p.ActionPhase == phase {
			cx, cy := p.X/256, p.Y/256
			for y := max(cy-burstBurnRadius, 0); y <= min(cy+burstBurnRadius, size.Height-1, 255); y++ {
				for x := max(cx-burstBurnRadius, 0); x <= min(cx+burstBurnRadius, size.Width-1, 255); x++ {
					if !bareWater(m, int(x), int(y)) {
						mw.burnt = insertCell(mw.burnt, uint16(y<<8|x))
					}
				}
			}
		}
	}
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
// scorched cells and the bursts' marks.
func (mw *mapWorld) blackenedCells() []uint16 {
	cells := mw.world.ScorchedCells()
	for _, key := range mw.burnt {
		cells = insertCell(cells, key)
	}
	return cells
}
