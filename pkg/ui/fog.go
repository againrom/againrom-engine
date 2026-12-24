package ui

import "againrom/pkg/render/terrain"

// The fog states a cell holds, per participant (spec Terms "Fog state").
// FogLit is the raw pair 01, in sight but never explored. The engine's own
// writers never produce it; the plane keeps it so the cast cursor's aggregate
// reads the raw bits. Every other reader sees it through fogAt as FogUnseen,
// the original's default shroud level for that pair.
const (
	FogUnseen   uint8 = 0
	FogExplored uint8 = 1
	FogVisible  uint8 = 2
	FogLit      uint8 = 3
)

// fogPairBits is the high pair of a tile word for one plane state: 0x8000 is
// the explored bit, 0x4000 the in-sight bit.
func fogPairBits(state uint8) uint16 {
	switch state {
	case FogVisible:
		return 0xc000
	case FogExplored:
		return 0x8000
	case FogLit:
		return 0x4000
	}
	return 0
}

// fogQuadBits is the OR of the raw pairs at cell (col,row)'s four corners.
func (v *Viewer) fogQuadBits(col, row int) uint16 {
	return fogPairBits(v.rawFogAt(col, row)) | fogPairBits(v.rawFogAt(col+1, row)) |
		fogPairBits(v.rawFogAt(col, row+1)) | fogPairBits(v.rawFogAt(col+1, row+1))
}

// SetFog projects an ordinary fog sample without changing its backing slice.
// Cheat exploration and transient visibility live only in the client plane.
func (v *Viewer) SetFog(plane []byte, cols, rows int) {
	v.hover.valid = false
	v.cheatFogSource = plane
	if len(v.cheatExplored) != 0 {
		plane = append([]byte(nil), plane...)
		for i := 0; i < min(len(plane), len(v.cheatExplored)); i++ {
			if v.cheatExplored[i] != 0 && v.cheatVisible {
				plane[i] = FogVisible
			} else if v.cheatExplored[i] != 0 && plane[i] == FogUnseen {
				plane[i] = FogExplored
			} else if v.cheatExplored[i] != 0 && plane[i] == FogLit {
				plane[i] = FogVisible
			}
		}
	}
	v.fogPlane, v.fogCols, v.fogRows = plane, cols, rows
}

func (v *Viewer) SetCheatMapReveal(on bool) {
	v.fogReveal = on
	if !on {
		return
	}
	v.cheatVisible = true
	v.cheatExplored = make([]byte, len(v.fogPlane))
	for i := range v.cheatExplored {
		v.cheatExplored[i] = 1
	}
	v.SetFog(v.cheatFogSource, v.fogCols, v.fogRows)
}

func (v *Viewer) RefreshCheatFog() {
	if !v.fogReveal && v.cheatVisible {
		v.cheatVisible = false
		v.SetFog(v.cheatFogSource, v.fogCols, v.fogRows)
	}
}

// fogAt applies reveal, then reads a bounded cell in the client plane.
// An empty plane is fog-free; cells outside a nonempty plane are unseen. The
// raw pair 01 reads as unseen here, as the shroud classifier reads it.
func (v *Viewer) fogAt(col, row int) uint8 {
	if s := v.rawFogAt(col, row); s != FogLit {
		return s
	}
	return FogUnseen
}

// rawFogAt is the plane's state with the raw pair 01 kept as FogLit.
func (v *Viewer) rawFogAt(col, row int) uint8 {
	if v.fogReveal {
		return FogVisible
	}
	if len(v.fogPlane) == 0 {
		return FogVisible
	}
	if col < 0 || row < 0 || col >= v.fogCols || row >= v.fogRows {
		return FogUnseen
	}
	i := row*v.fogCols + col
	if i < 0 || i >= len(v.fogPlane) {
		return FogUnseen
	}
	return v.fogPlane[i]
}

var fogScaleTable = [3]float32{
	FogUnseen:   0,
	FogExplored: 0.5,
	FogVisible:  1,
}

// fogScale is the shroud factor for one fog state (AC-8): 1 for visible, one
// half for explored, 0 for unseen.
//
// THE BOUNDS GUARD IS DEFENSIVE, not reachable through fogAt: the plane's
// only writer (pkg/game, 0118 T3) produces no byte outside 0..2, and fogAt
// returns only FogUnseen, FogExplored, FogVisible, one of the plane's own
// stored bytes, or nothing but those three constants.
func fogScale(state uint8) float32 {
	if int(state) >= len(fogScaleTable) {
		return 0
	}
	return fogScaleTable[state]
}

// fogLevel is the shroud level of one fog state: 0 visible, 8 explored, 16
// unseen (TERR-FOG-084).
func fogLevel(state uint8) uint8 {
	return uint8(16 - 16*fogScale(state))
}

// SetFogReveal changes the temporary display override without editing fog.
func (v *Viewer) SetFogReveal(on bool) { v.fogReveal = on }

// ToggleFogReveal flips the reveal and reports the state it left it in —
// ToggleGrid's and ToggleReadout's own shape, applied to the reveal.
func (v *Viewer) ToggleFogReveal() bool {
	v.fogReveal = !v.fogReveal
	return v.fogReveal
}

// FogRevealed reports whether the reveal is on now.
func (v *Viewer) FogRevealed() bool { return v.fogReveal }

// seesOwner reports whether the local participant sees owner's things as his
// own: owner is the local participant's, or sightShared says owner shares
// his sight with him. Zero never shares.
func (v *Viewer) seesOwner(owner uint32) bool {
	return owner == v.localOwner || (owner != 0 && v.sightShared != nil && v.sightShared(owner))
}

// fogGateEntity reports whether a unit at (col,row) owned by owner may be
// drawn now: one the local participant sees as his own is drawn whatever its
// cell answers — command reads the same comparison for the arming gate
// (command.go's canArmAttack) — and every other only while its cell is in sight.
func (v *Viewer) fogGateEntity(owner uint32, col, row int) bool {
	return v.seesOwner(owner) || v.cellInSight(col, row)
}

// fogGateSack reports whether a ground sack at (col,row) may be drawn now: it
// belongs to nobody, so only its cell answers.
func (v *Viewer) fogGateSack(col, row int) bool {
	return v.cellInSight(col, row)
}

// cellInSight is the one test of a cell in current sight, for what stands on
// it and for a cast (TERR-DRAWGATE-171, R2-ENGINE-5376, TERR-CLICK-262). The
// plane holds one state per lattice vertex. The raw pairs of the cell's four
// corners are ORed and only 0xc000 passes, so an explored corner beside a lit
// one passes without any corner holding both bits. DIV-3324.
func (v *Viewer) cellInSight(col, row int) bool {
	return v.fogQuadBits(col, row) == fogPairBits(FogVisible)
}

// fogGateGround reports whether a structure or a static object at (col,row)
// may be drawn now (spec D-5): anything but FogUnseen. A building or a tree
// stays drawn once its cell has been explored, even when nothing stands
// there to see it right now — the disclosed divergence from a unit or a
// sack, both of which need the cell visible THIS INSTANT.
func (v *Viewer) fogGateGround(col, row int) bool {
	return v.fogAt(col, row) != FogUnseen
}

// fogGateStatic reports whether a static object is drawn: while any shroud
// corner under its picture is not black, in the columns from one left of its
// cell to two right and the rows from the picture's top to one below its foot
// (TERR-SPR-141). A placement with no picture answers by its own cell.
func (v *Viewer) fogGateStatic(s cellSpace, p terrain.StaticPlacement) bool {
	rect := p.Rect()
	if v.fogReveal || len(v.fogPlane) == 0 || rect.Empty() {
		return v.fogGateGround(p.Cell.X, p.Cell.Y)
	}
	for col := max(p.Cell.X-1, 0); col <= min(p.Cell.X+2, v.fogCols-1); col++ {
		y := func(row int) float64 {
			_, wy := s.corner(col, row)
			return wy
		}
		row := min(max(p.Cell.Y, 0), v.fogRows-1)
		for row > 0 && y(row) > float64(rect.Min.Y) {
			row--
		}
		for row < v.fogRows-1 && y(row+1) <= float64(rect.Min.Y) {
			row++
		}
		for ; row < v.fogRows; row++ {
			if v.fogAt(col, row) != FogUnseen {
				return true
			}
			if y(row) > float64(rect.Max.Y) {
				break
			}
		}
	}
	return false
}

// fogGateStaticPlacements drops the placements fogGateStatic hides, leaving
// every survivor's order and identity untouched. It returns places itself, the
// same slice, when nothing is dropped: staticPlacements promises its caller the
// builder's own slice then.
func (v *Viewer) fogGateStaticPlacements(places []terrain.StaticPlacement) []terrain.StaticPlacement {
	space := v.cellSpace()
	first := -1
	for i, p := range places {
		if !v.fogGateStatic(space, p) {
			first = i
			break
		}
	}
	if first < 0 {
		return places
	}
	out := append(make([]terrain.StaticPlacement, 0, len(places)-1), places[:first]...)
	for _, p := range places[first+1:] {
		if v.fogGateStatic(space, p) {
			out = append(out, p)
		}
	}
	return out
}

// Structure fragments may reach an explored pixel while their ground cell is
// unseen. Keep the sheet pieces for camera culling and depth ordering; the
// final shroud clips their pixels against the projected terrain frontier.
func (v *Viewer) fogGateStructurePlacements(places []terrain.StructurePlacement) []terrain.StructurePlacement {
	return places
}
