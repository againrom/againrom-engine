package sim

import "encoding/binary"

// heldCastFormVersion carries the weapon-spell pair a begun AttackCasting
// swing keeps when its weapon changes under it (ANIM-775). A World holding
// none writes no form and keeps its bytes.
const heldCastFormVersion byte = 172

// heldCastRows writes each entity's held pair while its cast runs.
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

// holdWeaponCast keeps the old weapon-spell pair of a begun cast when an
// equipment change replaces it with a different pair (ANIM-775). A second
// change keeps the first held pair.
func (e *Entity) holdWeaponCast(nextSpell uint16, nextLevel int32) {
	if e.AttackPhase != AttackCasting || e.HeldCastSpell != 0 {
		return
	}
	if e.WeaponSpell == 0 || !isMage(*e) || e.WeaponSpell == nextSpell && e.WeaponSpellLevel == nextLevel {
		return
	}
	e.HeldCastSpell, e.HeldCastLevel = e.WeaponSpell, e.WeaponSpellLevel
}

// heldCastRule answers the weapon spell a begun AttackCasting swing holds.
func (w *World) heldCastRule(e Entity) (SpellRule, bool) {
	if e.AttackPhase != AttackCasting || e.HeldCastSpell == 0 {
		return SpellRule{}, false
	}
	rule, ok := w.findSpell(uint32(e.HeldCastSpell))
	if !ok || spellArmOf(rule.arm()).weapon == weaponKillingBlow {
		return SpellRule{}, false
	}
	return rule, true
}

// castPower is the power a begun staff cast uses: its held level while a pair
// is held, else the worn weapon's (ANIM-775).
func (e Entity) castPower() int32 {
	if e.AttackPhase == AttackCasting && e.HeldCastSpell != 0 {
		return e.HeldCastLevel
	}
	return e.WeaponSpellLevel
}

// clearHeldCast drops the pair held for a begun cast.
func (e *Entity) clearHeldCast() { e.HeldCastSpell, e.HeldCastLevel = 0, 0 }
