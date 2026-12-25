package sim

import "math"

// stackUnitWeight is the weight of one unit of st, as containerWeight
// counts it.
func (w *World) stackUnitWeight(st ItemStack) int32 {
	if st.WeightPresent {
		return st.Weight
	}
	return w.itemWeightOf(st.Code)
}

// mergeLiveCount adds add units to element k of actor i's container. Both games
// keep the low 16 bits of the sum (ITEM-286, R2-ENGINE-4568); here a count past
// them stands, by owner ruling, and a save writes it as several records. The
// enclosing load mutation adds the weight.
func (w *World) mergeLiveCount(i, k int, in ItemStack) {
	st := &w.carried[i][k]
	st.Count = uint32(min(uint64(st.Count)+uint64(in.Count), math.MaxUint32))
	st.TakeStatedPrice(in.Price)
}
