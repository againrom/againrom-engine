package sim

import (
	"slices"

	"againrom/pkg/intmath"
	"againrom/pkg/shopstock"
)

// InnEnchantData is what the map's tables give the Inn's enchant reward
// (R2-ENGINE-3890): the capacity a worn piece's code starts with, and the
// effect row of a tag, whose weight C is element 0 and whose maximum M
// element 2.
type InnEnchantData struct {
	Capacity func(item ItemInstance) int32
	Row      func(tag uint8) (weight, maximum int32, ok bool)
}

// row is tag's effect row under the Inn's rules. Its StepLimit is L of
// R2-ENGINE-3890 and R2-ENGINE-4234, which skips a piece whose L is 0.
func (d InnEnchantData) row(tag uint8) (shopstock.EffectRow, bool) {
	weight, maximum, ok := d.Row(tag)
	return shopstock.InnTagRules.Row(tag, weight, 0, maximum), ok
}

// innEnchantCopy is the one copy of a worn piece with its first effect
// raised that the reward list ends in, and the slot it was copied from
// (R2-ENGINE-3890). reward is the clamped R. It returns false when the gate
// fails or no worn piece qualifies. The draw among the copies is the last
// event, as in the original.
func (w *World) innEnchantCopy(hero int, reward int64, privilege byte) (ItemInstance, uint8, bool) {
	data := w.innMap.Enchant
	if data.Capacity == nil || data.Row == nil {
		return ItemInstance{}, 0, false
	}
	trained := 0
	for s := int32(1); s <= 5; s++ {
		if w.entities[hero].Skill[s] > 75 {
			trained++
		}
	}
	if !(trained >= 4 && reward >= 1000000) && privilege <= 50 {
		return ItemInstance{}, 0, false
	}
	var copies []ItemInstance
	var slots []uint8
	id := w.entities[hero].ID
	for at, worn := range Worn(&w.equipment[hero], w.positions[id]...) {
		update := func() {
			if at < EquipSlots {
				w.equipment[hero][at] = worn
				return
			}
			list := w.Positions(id)
			for i, p := range list {
				if p.Slot == at+1 {
					list[i].Item = worn
					w.SetPositions(id, list)
					return
				}
			}
		}
		if worn.Empty() || len(worn.Effects) == 0 || worn.Kind == 3 || worn.Kind == 4 {
			continue
		}
		// The English build reads the piece's own word; the Russian one
		// counts it anew into the piece and lowers the copy's.
		fresh := data.Capacity(worn)
		level := int64(fresh)
		if own, held := worn.LoadedWord.Capacity(); held && w.build.InnEnchantOvershoot {
			level = int64(own)
		}
		for _, e := range worn.Effects {
			if w.build.InnEnchantOvershoot {
				break
			}
			row, _ := data.row(e.Kind)
			level -= row.Points(e.Operand)
		}
		if !w.build.InnEnchantOvershoot {
			worn.LoadedWord = worn.LoadedWord.WithCapacity(intmath.Clamp32(level)).Settled(fresh)
			update()
		}
		row, ok := data.row(worn.Effects[0].Kind)
		weight := int64(row.Cost)
		if !ok || level <= 0 || weight > level {
			continue
		}
		limit := row.StepLimit(worn.Effects[0].Operand, w.build.InnEnchantOvershoot)
		if limit == 0 {
			continue
		}
		a := reward * limit / 8000000
		if a == 0 {
			a = 1
		}
		a = min(a, limit)
		if weight > 0 && a*weight > level {
			a = level / weight
		}
		piece := worn.Clone()
		piece.ObjectID = 0
		piece.innMarked = false
		piece.Effects = slices.Clone(piece.Effects)
		piece.Effects[0].Operand = row.Raise(piece.Effects[0].Operand, uint32(a))
		if !w.build.InnEnchantOvershoot {
			piece.LoadedWord = piece.LoadedWord.WithCapacity(intmath.Clamp32(level - a*weight)).Settled(fresh)
		}
		if w.innEnchantMarks() {
			worn.innMarked = true
			update()
		}
		copies = append(copies, piece)
		slots = append(slots, uint8(at+1))
	}
	if len(copies) == 0 {
		return ItemInstance{}, 0, false
	}
	pick := w.uniform(int32(len(copies) - 1))
	return copies[pick], slots[pick], true
}

// innEnchantMarks is whether the build marks the Inn's worn enchant
// candidates and checks the mark on the displaced piece (R2-ENGINE-3891);
// only the Russian build does, and a zero-rule profile takes the Russian
// step.
func (w *World) innEnchantMarks() bool {
	return w.build.InnEnchantMark || !w.build.InnEnchantOvershoot
}

// innEnchant takes the enchant entry: the copy is worn in place of the piece
// in its slot through the shop's wear path, which refuses what the unit may
// not wear, and the displaced piece is destroyed. The Russian build keeps the
// copy only when the displaced piece carries the builder's mark; otherwise
// removal takes the copy off and both pieces are destroyed, leaving the slot
// empty. An empty slot or a refused equip leaves the unit as before; the list
// is spent either way (R2-ENGINE-3891).
func (w *World) innEnchant(e Entity, q InnQuest, piece ItemInstance) bool {
	i := indexOfEntity(w.entities, e.ID)
	slot := int(q.Enchant)
	if i < 0 || slot < 1 || slot > EquipSlots && w.positionRule == nil {
		return false
	}
	held := w.WornAt(e.ID, slot)
	if held.Empty() {
		return true
	}
	marked := held.innMarked
	if !w.WearCarried(e.ID, []ItemStack{StackItem(piece, 1)}, []WearStep{{Item: piece, Slot: slot}}) {
		return true
	}
	ruUnmarked := w.innEnchantMarks() && !marked
	if ruUnmarked && !w.WearCarried(e.ID, nil, []WearStep{{Off: true, Slot: slot}}) {
		return true
	}
	destroy := func(item ItemInstance) {
		for k := range w.carried[i] {
			if SameUnit(item, w.carried[i][k].Instance(), UnitDeal) {
				w.TradeCarried(e.ID, []int{k}, nil, w.Balance(e.Owner))
				return
			}
		}
	}
	destroy(held)
	if ruUnmarked {
		destroy(piece)
	}
	return true
}
