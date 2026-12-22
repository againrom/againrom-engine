package sim

// stackUnitWeight is the weight of one unit of st, as containerWeight
// counts it.
func (w *World) stackUnitWeight(st ItemStack) int32 {
	if st.WeightPresent {
		return int32(st.Weight)
	}
	return w.itemWeightOf(st.Code)
}

// mergeLiveCount adds add units to element k of actor i's container and keeps
// the low 16 bits of the sum, as both games store a live stack's count. When
// that count wraps, the pack weight still grows by the unit weight times the
// whole incoming count (ITEM-286, R2-ENGINE-4568), so the difference between
// the full sum and the stored count is added to the accumulator here; the
// enclosing load mutation adds the stored delta.
func (w *World) mergeLiveCount(i, k int, add uint32) {
	st := &w.carried[i][k]
	full := uint64(st.Count) + uint64(add)
	st.Count = uint32(uint16(full))
	if full == uint64(st.Count) || !w.entities[i].ActorLoad.Present {
		return
	}
	w.entities[i].ActorLoad.Accumulator += int32(uint64(uint32(w.stackUnitWeight(*st))) * (full - uint64(st.Count)))
}
