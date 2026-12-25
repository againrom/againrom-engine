package sim

import "encoding/binary"

// NativeStrideCompatible qualifies a serialized crossing by all retained
// operands of the native rated-step law. It does not identify who wrote the
// SAV, or establish that an original boundary callback ran. DIV-1189 lets this
// exact shape finish its accepted stride and hand the remaining dynamic route
// to the existing native mover. Other original crossings retain their named
// callback guard and original diagonal-boundary policy.
func (m SavedActorMotion) NativeStrideCompatible() bool {
	word := func(at int) uint16 { return binary.LittleEndian.Uint16(m.Mover[at:]) }
	s, total, elapsed, ok := m.strideOperands()
	from, to := unpackCell(word(0xa6)), unpackCell(word(0x80))
	if from == to {
		// Up to the border both words name the next cell (MOVE-641).
		from = unpackCell(m.Position.Cell)
	}
	// A pursuer's step stands alone in its near list beside the static one.
	lists := len(m.StaticRoute) == 0 && len(m.DynamicRoute) != 0 || len(m.DynamicRoute) == 1
	if !ok || m.ActorAction != 1 || !lists || m.DynamicRoute[0] != word(0x80) ||
		pendingSavedMotionTurn(m) || m.Mover[0x9d] != 0 || m.Mover[0xa4] != 0 {
		return false
	}
	s.FromX, s.FromY, s.ToX, s.ToY = from.x, from.y, to.x, to.y
	if s.committed(int32(elapsed), int32(total)) {
		from = to
	}
	return m.strideHolds(s, from, total, elapsed)
}

// strideOperands is the crossing the mover block's rate, direction and signed
// axes state, without its two cells, and its total and elapsed counts. ok is
// false when the record is not inside a crossing.
func (m SavedActorMotion) strideOperands() (s NativeStride, total, elapsed uint16, ok bool) {
	word := func(at int) uint16 { return binary.LittleEndian.Uint16(m.Mover[at:]) }
	total, elapsed = word(0xaa), word(0xac)
	s = NativeStride{Present: true, Rate: uint8(word(0xa8)), StepX: int8(m.Mover[0xb0]), StepY: int8(m.Mover[0xb1]),
		Direction: uint8(word(0xae))}
	return s, total, elapsed, m.Position.Cell == m.Position.PackedCell && total != 0 && elapsed != 0 && elapsed < total &&
		word(0xa8) <= 255 && word(0xae) < directions
}

// strideHolds reports whether crossing s of an actor filed at cell at keeps
// the native endpoint, direction, rate, axis and duration invariants, without
// a new count of equipment or terrain speed, and gives m's fine position.
func (m SavedActorMotion) strideHolds(s NativeStride, at cell, total, elapsed uint16) bool {
	e := Entity{X: at.x, Y: at.y, HP: 1, MaxHP: 1, Transit: total - elapsed, TransitTotal: total, Stride: s}
	if strideFault(e) != nil {
		return false
	}
	x, y := s.finePoint(int32(elapsed), int32(total))
	return x == int32(m.Position.Cell&255)*256+int32(m.Position.FineX) &&
		y == int32(m.Position.Cell>>8)*256+int32(m.Position.FineY)
}
