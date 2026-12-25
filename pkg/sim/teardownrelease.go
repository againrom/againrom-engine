package sim

// releaseAtTeardown frees the body's footprint: by the step's slot walk where
// the World holds slots, else by recomputing every cell (MOVE-089, MOVE-096).
// The other cell of the step it fell in opens too (MOVE-641).
func (w *World) releaseAtTeardown(i int) {
	e := w.entities[i]
	if e.OffMap {
		return
	}
	w.releaseFelledStep(i)
	if w.holdsPresenceSlots() {
		w.leavePresenceCells(i)
		return
	}
	side := footprintSide(e.TokenSize)
	cells := make([]cell, 0, side*side)
	eachFootprintCell(e.TokenSize, e.X, e.Y, edgeKeepAll, func(cx, cy int32) bool {
		cells = append(cells, cell{x: cx, y: cy})
		return true
	})
	w.recomputeAreaCosts(cells...)
}
