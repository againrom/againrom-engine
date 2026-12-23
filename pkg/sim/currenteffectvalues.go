package sim

import (
	"fmt"
	"slices"
)

// EffectNumericResidue is a wide magnitude of the actor's effect number Nth,
// from 0, among those of Spell.
type EffectNumericResidue struct {
	Spell uint16
	Nth   uint16
	Wire  uint16
	Lift  int64
}

func restoreAttachedEffectWidths(w *World, values map[EntityID]ActorValues) error {
	next := slices.Clone(w.attached)
	for _, actor := range w.entities {
		rows := values[actor.ID].EffectWidths
		if len(rows) > len(next) {
			return fmt.Errorf("sim: current effect width population exceeds the effects")
		}
		seen := map[[2]uint16]bool{}
		for _, row := range rows {
			magnitude := int64(int16(row.Wire)) + row.Lift
			if !w.admitsSpellID(int(row.Spell)) || seen[[2]uint16{row.Spell, row.Nth}] || row.Lift == 0 || row.Lift < -1<<31 || row.Lift > 1<<31 || magnitude < -1<<31 || magnitude > 1<<31-1 {
				return fmt.Errorf("sim: invalid current effect magnitude lift")
			}
			seen[[2]uint16{row.Spell, row.Nth}] = true
			index := attachedIndex(next, actor.ID, row.Spell, int(row.Nth))
			if index < 0 {
				return fmt.Errorf("sim: current effect width lost its attachment")
			}
			effect := &next[index]
			if effect.Magnitude != int32(int16(effect.Magnitude)) {
				return fmt.Errorf("sim: current effect width requires ordinary magnitude")
			}
			if uint16(effect.Magnitude) == row.Wire {
				effect.Magnitude = int32(magnitude)
			}
		}
	}
	w.attached = next
	w.markAllSpeedSlowed()
	return nil
}
