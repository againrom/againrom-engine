package sim

import (
	"encoding/binary"
	"slices"
)

// A held Spray still owes its rays at release. The pair ends with the swing.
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

func (w *World) sprayAtStart(e Entity) bool {
	if e.AttackPhase != AttackCasting || !e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit || e.HeldCastSpell != 0 {
		return false
	}
	rule, ok := w.weaponSpell(e)
	return ok && laidAtInstall(rule)
}

// Before the start was marked in saves, a ray born with the swing
// already carried its release.
func (w *World) swingHasRay(e Entity) bool {
	elapsed, known := w.WindUpElapsed(e.ID)
	return slices.ContainsFunc(w.deliveries, func(d spellDelivery) bool {
		return d.HasCaster && d.Caster == e.ID && d.Rule.ID == e.WeaponSpell &&
			(!known || w.tick-d.BirthTick == uint64(elapsed))
	})
}
