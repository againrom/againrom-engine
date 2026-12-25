package sim

import "encoding/binary"

// A unit felled in a step keeps both cells of it closed until its body is torn
// down, raised or taken away (MOVE-641, R2-ENGINE-7570). The body holds it as
// a stride without a rate and without a transit, and heldCell answers for it
// as for a running step, so every reader of the unit plane sees both cells.

// felledStride is the step a body holds from one cell to the next, or none
// when the two are not neighbours.
func felledStride(from, to cell) NativeStride {
	if from.chebyshevTo(to) != 1 {
		return NativeStride{}
	}
	return NativeStride{Present: true, FromX: from.x, FromY: from.y, ToX: to.x, ToY: to.y,
		Direction: uint8(dirOfSigns[signIndex(to.y-from.y)][signIndex(to.x-from.x)])}
}

func (s NativeStride) felled() bool {
	return s.Present && s.Rate == 0 && s.StepX == 0 && s.StepY == 0
}

// felledStride is the step c's words name for a body on cell here: +0x80
// before the border is the next cell, +0xa6 after it the old one.
func (c stepClaim) felledStride(here cell) NativeStride {
	switch {
	case c.held&1 != 0 && c.at[0] != here:
		return felledStride(here, c.at[0])
	case c.held&2 != 0 && c.at[1] != here:
		return felledStride(c.at[1], here)
	}
	return NativeStride{}
}

// stepAtFall is the step unit i holds as it falls: the one it is in, or the
// one it has claimed and still turns to (MOVE-219).
func (w *World) stepAtFall(i int) NativeStride {
	e := &w.entities[i]
	if e.OffMap {
		return NativeStride{}
	}
	if e.Stride.felled() {
		return e.Stride
	}
	if e.stepping() {
		return felledStride(cell{e.Stride.FromX, e.Stride.FromY}, cell{e.Stride.ToX, e.Stride.ToY})
	}
	if m := w.motionFor(e.ID); m != nil && m.Current {
		return w.claimOf(i).felledStride(cellOf(e))
	}
	if at, ok := e.listedStep(); ok {
		return felledStride(cellOf(e), at)
	}
	return NativeStride{}
}

// restoredStepAtFall is stepAtFall for a body a LOAD brings: its mover's own
// words name the step.
func (w *World) restoredStepAtFall(i int) NativeStride {
	e := &w.entities[i]
	s := w.stepAtFall(i)
	if m := w.motionFor(e.ID); !s.Present && !e.OffMap && m != nil && m.Current {
		s = moverStepClaim(e, m).felledStride(cellOf(e))
	}
	return s
}

// recordedFelledStride is the step a second-game mover names for a body on
// cell here: +0x80 is the other cell, and +0x06 the one the step enters
// (R2-ENGINE-7570).
func recordedFelledStride(here cell, m *[MoverLen]byte) NativeStride {
	claim := moverClaim(m)
	if claim == 0 {
		return NativeStride{}
	}
	if binary.LittleEndian.Uint16(m[0x06:]) == packedCell(here.x, here.y) {
		return felledStride(unpackCell(claim), here)
	}
	return felledStride(here, unpackCell(claim))
}

// recordedFelledStep is ProjectRecordedWalk for a body: false where it holds
// no step, else m with the cells recordedFelledStride reads and the step's
// first cell at +0x70.
func (w *World) recordedFelledStep(e Entity, m SavedActorMotion) (SavedActorMotion, bool) {
	other, held := e.heldCell()
	if !held || !e.Stride.felled() {
		return m, false
	}
	body, err := w.ProjectActorMotion(e, m, nil, false)
	if err != nil {
		return m, false
	}
	putMoverTarget(&body.Mover, packedCell(e.Stride.FromX, e.Stride.FromY))
	putStepClaim(&body.Mover, packedCell(other.x, other.y))
	return body, true
}

// holdFelledStep gives body i the step s and closes its other cell in the
// words and the plane a SAVE writes.
func (w *World) holdFelledStep(i int, s NativeStride) {
	if !s.Present {
		return
	}
	e := &w.entities[i]
	e.Stride = s
	at, held := e.heldCell()
	if !held {
		return
	}
	if m := w.motionFor(e.ID); m != nil {
		putFelledStep(&m.Mover, s, at)
	}
	if w.savedCellPlanes != nil {
		w.markFelledClaim(w.savedCellPlanes, i)
		w.refreshSavedPlaneBlocks()
	}
}

// markFelledClaim raises the claim bit on planes over the other cell of the
// step body i holds.
func (w *World) markFelledClaim(planes *SavedCellPlanes, i int) {
	e := &w.entities[i]
	at, held := e.heldCell()
	if !held || !e.Stride.felled() {
		return
	}
	eachFootprintCell(e.TokenSize, at.x, at.y, edgeClipTo(w.bounds), func(x, y int32) bool {
		if key, ok := savedPlaneKey(x, y); ok {
			planes.Dynamic[key] |= 0x40 << e.Domain.layer()
		}
		return true
	})
}

// releaseFelledStep opens the other cell of the step body i holds. A body
// raised after the border opens it too, where the first game leaves it closed
// with no owner (DIV-7568).
func (w *World) releaseFelledStep(i int) {
	e := &w.entities[i]
	if !e.Stride.felled() {
		return
	}
	at := e.Stride.otherCell(cellOf(e))
	e.clearStride()
	if m := w.motionFor(e.ID); m != nil {
		putStepClaim(&m.Mover, 0)
		putStrideOrigin(&m.Mover, 0)
	}
	w.lowerClaimBits(i, at)
}
