package sim

import "encoding/binary"

// heldCastFormVersion carries the pair an older save holds beside a staff
// swing. No rule reads or makes one (ANIM-789); it goes when the swing ends.
const heldCastFormVersion byte = 172

var heldCastRows = entityFact{version: heldCastFormVersion, what: "held cast spell", size: entityIndexLen + 6,
	held: func(w *World, i int) bool {
		e := &w.entities[i]
		return e.AttackPhase == AttackCasting && e.HeldCastSpell != 0
	},
	put: func(e *Entity, b []byte) []byte {
		b = binary.LittleEndian.AppendUint16(b, e.HeldCastSpell)
		return binary.LittleEndian.AppendUint32(b, uint32(e.HeldCastLevel))
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		e.HeldCastSpell = binary.LittleEndian.Uint16(row)
		e.HeldCastLevel = int32(binary.LittleEndian.Uint32(row[2:]))
		return e.AttackPhase == AttackCasting && e.HeldCastSpell != 0
	},
}.section()

func (e *Entity) clearHeldCast() { e.HeldCastSpell, e.HeldCastLevel = 0, 0 }
