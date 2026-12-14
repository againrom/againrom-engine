package sim

// selfMarkClear is the part of a diplomacy byte that keeps an owner's units
// out of the map build's Self mark: bits 0..2 (R2-ENGINE-535).
const selfMarkClear = 7

// MarkSelfDiplomacy is the map build's Self loop, marking the units the
// profile's selfMarkRule names (R2-ENGINE-535, R2-ENGINE-4044). runs is
// Session +0x74, the map's type-0 dword 0x84 above 1; self is the first
// Player whose name is exactly Self, 0 for none.
func (w *World) MarkSelfDiplomacy(runs bool, self uint32) {
	if !runs || self == 0 {
		return
	}
	selfMarks[w.game.selfMark](w, self)
}

// selfMarkRule is which units the map build's Self loop marks.
type selfMarkRule uint8

const (
	selfMarkNone selfMarkRule = iota
	selfMarkComputerUnits
)

// selfMarks: the first game marks no unit. The second marks every unit of a
// computer owner (owner +0x2c not 0, read as the participant word the type-10
// pass also reads) whose diplomacy byte toward self has bits 0..2 clear, with
// the reward mark Summon and Animate Dead also store.
var selfMarks = [...]func(w *World, self uint32){
	selfMarkNone:          func(*World, uint32) {},
	selfMarkComputerUnits: (*World).markComputerSelf,
}

func (w *World) markComputerSelf(self uint32) {
	for i := range w.entities {
		e := &w.entities[i]
		if owned, human := w.slotControl(e.Owner); !owned || human || w.relations.Byte(e.Owner, self)&selfMarkClear != 0 {
			continue
		}
		e.SuppressRewards = true
	}
}
