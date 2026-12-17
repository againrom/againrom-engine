package sim

// stackCountRule selects how a merged stack computes its count. The zero
// value adds in 32 bits; the word rule keeps the low 16 bits of the sum.
type stackCountRule uint8

const (
	stackCountFull stackCountRule = iota
	stackCountWord
)

// mergeStackCount returns the count of a stack merged from held and add
// under rule. The full rule adds in 32 bits and wraps there. The word rule
// returns the sum modulo 65536.
func mergeStackCount(rule stackCountRule, held, add uint32) uint32 {
	sum := held + add
	if rule == stackCountWord {
		return sum & 0xffff
	}
	return sum
}

// stackUnitWeight is the weight of one unit of st, as containerWeight
// counts it.
func (w *World) stackUnitWeight(st ItemStack) int32 {
	if st.WeightPresent {
		return int32(st.Weight)
	}
	return w.itemWeightOf(st.Code)
}

// mergeLiveCount adds add units to element k of actor i's container under
// the game's count rule. When the word rule wraps the stored count, the
// pack weight still grows by the unit weight times the whole incoming count,
// so the difference between the full sum and the stored count is added to
// the accumulator here; the enclosing load mutation adds the stored delta.
func (w *World) mergeLiveCount(i, k int, add uint32) {
	st := &w.carried[i][k]
	rule := w.game.stackCount
	held := st.Count
	st.Count = mergeStackCount(rule, held, add)
	full := uint64(held) + uint64(add)
	if rule != stackCountWord || full == uint64(st.Count) || !w.entities[i].ActorLoad.Present {
		return
	}
	w.entities[i].ActorLoad.Accumulator += int32(uint64(uint32(w.stackUnitWeight(*st))) * (full - uint64(st.Count)))
}
