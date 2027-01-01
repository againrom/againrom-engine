package sim

import (
	"slices"

	"againrom/pkg/intmath"
	"againrom/pkg/shopstock"
)

// InnEnchantData supplies fresh capacity and effect costs and ceilings (R2-ENGINE-3890).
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

func EnchantLeft(fresh int32, effects []ItemEffect, rowOf func(uint8) (shopstock.EffectRow, bool)) int64 {
	left := int64(fresh)
	for _, e := range effects {
		row, _ := rowOf(e.Kind)
		left -= row.Points(e.Operand)
	}
	return left
}

func (piece *ItemInstance) RaiseEffect(at int, row shopstock.EffectRow, amount, left int64, fresh int32, overshoot bool) {
	e := &piece.Effects[at]
	e.Operand = row.Raise(e.Operand, uint32(amount))
	if !overshoot {
		left -= amount * int64(row.Cost)
		piece.LoadedWord = piece.LoadedWord.WithCapacity(intmath.Clamp32(left)).Settled(fresh)
	}
}

// innEnchantCopy raises the first effect of each eligible piece, then draws
// one copy and returns its slot (R2-ENGINE-3890). reward is the clamped R.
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
		if !w.build.InnEnchantOvershoot {
			level = EnchantLeft(fresh, worn.Effects, data.row)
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
		piece.RaiseEffect(0, row, a, level, fresh, w.build.InnEnchantOvershoot)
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
	// The equip builds a Weapon's Spell from its Effects.
	if !w.takeOffWorn(i, slot, &piece) {
		return true
	}
	was := slices.Clone(w.carried[i])
	if !w.WearCarried(e.ID, []ItemStack{StackItem(piece, 1)}, []WearStep{{Item: piece, Slot: slot}}) {
		return true
	}
	// A piece taken off is found by what the pack gained: a Weapon leaves its
	// Spell behind.
	destroy := func(was []ItemStack) {
		if k := gainedCell(was, w.carried[i]); k >= 0 {
			w.TradeCarried(e.ID, []int{k}, nil, w.Balance(e.Owner))
		}
	}
	destroy(was)
	if w.innEnchantMarks() && !marked {
		was = slices.Clone(w.carried[i])
		if w.WearCarried(e.ID, nil, []WearStep{{Off: true, Slot: slot}}) {
			destroy(was)
		}
	}
	return true
}
