package sim

// reachSource names the position a strike distance reads for each body.
type reachSource uint8

const (
	// reachFinePoint is the fine point of the position record, so a unit
	// between tiles counts where its last step left it.
	reachFinePoint reachSource = iota
	// reachCellCorner is the cell anchor itself, the position a structure has.
	reachCellCorner
)

// The position source each caller of the strike distance reads. Only the strike
// reads it: the blow and the shot, at the fine point (AI-1539, AI-997,
// R2-ENGINE-5462, R2-ENGINE-2210). Every other reach question reads the edge
// gap, targetEdgeDistance (AI-PURSUE-040, R2-ENGINE-1106).
const (
	blowReachSource      = reachFinePoint
	flightReachSource    = reachFinePoint
	structureReachSource = reachCellCorner
)

// strikeDistanceFrom is the one strike distance: 1 for bodies that touch, one
// more per cell of gap (HERO-REACH-025), measured between the two bodies at the
// position the source names. w is read only for the fine point.
func strikeDistanceFrom(src reachSource, w *World, a, t Entity) int32 {
	as, ts := footprintSide(a.TokenSize), footprintSide(t.TokenSize)
	ax, ay := reachPoint(src, w, a)
	tx, ty := reachPoint(src, w, t)
	dx, dy := ax-tx, ay-ty
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return strikeDistanceUnits(max(dx, dy), as, ts)
}

// reachPoint is a body's position in 1/256 cell units under a source.
func reachPoint(src reachSource, w *World, e Entity) (int64, int64) {
	if src == reachFinePoint {
		return w.moverFinePoint(e)
	}
	return int64(e.X) << 8, int64(e.Y) << 8
}

// strikeDistanceUnits turns a centre distance in 1/256 cell units into the
// strike distance: the footprint term is 0 at one cell each.
func strikeDistanceUnits(units int64, as, ts int32) int32 {
	d := units - (((int64(as) + int64(ts)) << 7) - 0x100)
	if d <= 0x180 {
		return 1
	}
	d = (d + 0x40) >> 8
	if d > 2147483647 {
		return 2147483647
	}
	return int32(d)
}
