package mapload

import (
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// MemberWeapon projects current equipment. Code-only values may retain an
// authored attachment; a materialized empty slot remains bare.
func MemberWeapon(p PartyMember, t *Table) *data.Weapon {
	return currentWeapon(MemberItemEquipment(p, t)[0], p.Weapon, p.WeaponMaterialized, t)
}

// MemberRearmWeapon is MemberWeapon with the starting weapon kept when it was
// taken off: a worn item of its code may name its spell.
func MemberRearmWeapon(p PartyMember, t *Table) *data.Weapon {
	return currentWeapon(MemberItemEquipment(p, t)[0], p.Weapon, false, t)
}

// WeaponDisplayName is the name of the weapon item: a mod thing's own, else
// the name saved for its code, else its code's.
func WeaponDisplayName(item sim.ItemInstance, saved string, t *Table) string {
	face := ItemFace(t, item)
	if face != data.ItemCode(item.Code) {
		saved = ""
	}
	return ItemDisplayName(t, ItemSubject{Code: face, Saved: saved, Form: ItemNameWeapon})
}

func currentWeapon(item sim.ItemInstance, fallback *data.Weapon, materialized bool, t *Table) *data.Weapon {
	if !item.Empty() {
		weapon := CurrentItemWeapon(item, t)
		if weapon != nil {
			weapon.SpellName, weapon.SpellPower = currentItemWeaponSpell(item, fallback, t)
			saved := ""
			if fallback != nil && fallback.Code == data.ItemCode(item.Code) {
				saved = fallback.Name
			}
			weapon.Name = WeaponDisplayName(item, saved, t)
		}
		return weapon
	}
	if materialized || fallback == nil {
		return nil
	}
	out := *fallback
	return &out
}

// CurrentItemWeapon projects the held object without reusing a prior weapon of
// the same code. An unavailable definition leaves this derived view absent;
// the owned item and its concrete saved fields are unchanged.
func CurrentItemWeapon(item sim.ItemInstance, t *Table) *data.Weapon {
	if item.Empty() {
		return nil
	}
	var out data.Weapon
	resolved := false
	if t != nil {
		var err error
		out, err = data.WeaponFromCode(data.ItemCode(item.Code), t.Shapes, t.Materials, t.Weapons)
		resolved = err == nil
	}
	s := item.SourceEquipment
	if s.Class == sim.SourceWeapon {
		if !s.Definition.Present {
			return nil
		}
		out.Code, out.Row = data.ItemCode(item.Code), int32(s.DefinitionRow)
		out.ToHit, out.Defence = s.Number(sim.ItemToHit), s.Number(sim.ItemDefence)
		out.DamageBase, out.DamageSpread = s.Number(sim.ItemDamageBase), s.Number(sim.ItemDamageSpread)
		out.Range = int32(s.OwnKind)
		out.AttackType, out.ChargeTime, out.RelaxTime = s.Definition.AttackType, s.Definition.Charge, s.Definition.Relax
	} else if s.Class != 0 || !resolved {
		return nil
	}
	out.Code = data.ItemCode(item.Code)
	if item.WeightPresent {
		out.Weight = int32(item.Weight)
	}
	out.SpellName, out.SpellPower = currentItemWeaponSpell(item, nil, t)
	return &out
}

// ItemWeaponSpell is the spell token and power of the item's first kind-41
// effect, and whether it has one. An id that names no installed spell has an
// empty token.
func ItemWeaponSpell(item sim.ItemInstance, t *Table) (name string, power int32, present bool) {
	id, power, present := item.CastSpell()
	if present && t != nil && t.Spells != nil && id != 0 && int(id) < t.Spells.Len() {
		name = strings.ReplaceAll(t.Spells.EntryName(int(id)), " ", "_")
	}
	return name, power, present
}

func currentItemWeaponSpell(item sim.ItemInstance, fallback *data.Weapon, t *Table) (string, int32) {
	if name, power, present := ItemWeaponSpell(item, t); present {
		return name, power
	}
	code := item.Code
	item.Code = 0
	// Only the code-only representation lacks a current attachment value.
	if code != 0 && item.Empty() && fallback != nil && fallback.Code == data.ItemCode(code) {
		return fallback.SpellName, fallback.SpellPower
	}
	return "", 0
}
