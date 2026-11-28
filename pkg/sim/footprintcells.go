package sim

// footprintEdge is the map-edge rule of one footprint walk: either every cell
// of the square is visited wherever it lies, or the cells outside the bounds
// are skipped.
type footprintEdge struct {
	clipped bool
	bounds  Bounds
}

// edgeKeepAll visits every cell of the footprint, on the map or not. A caller
// that must refuse or ignore an off-map cell decides inside its visit.
var edgeKeepAll = footprintEdge{}

// edgeClipTo skips the cells of the footprint that lie outside b.
func edgeClipTo(b Bounds) footprintEdge { return footprintEdge{clipped: true, bounds: b} }

// eachFootprintCell is the one walk over the square footprint of the given
// side anchored at (x, y): row by row from the anchor row, each row from the
// anchor column. It stops at the first visit that answers false and reports
// whether the walk ran to the end. Every wide-unit cell rule goes through it.
func eachFootprintCell(side uint8, x, y int32, edge footprintEdge, visit func(cx, cy int32) bool) bool {
	n := footprintSide(side)
	for dy := int32(0); dy < n; dy++ {
		for dx := int32(0); dx < n; dx++ {
			cx, cy := x+dx, y+dy
			if edge.clipped {
				if _, ok := cellIndexIn(edge.bounds, cx, cy); !ok {
					continue
				}
			}
			if !visit(cx, cy) {
				return false
			}
		}
	}
	return true
}
