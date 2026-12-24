package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// SourceConstructedItem fills a newly generated item through the established
// definition constructors (ITEM-SCALE-017, ITEM-LADDER-019, ITEM-ARMFILL-032).
// This is not a LOAD rebind: explicit saved weights, concrete classes, saved
// rows and current blocks always win, including a saved BaseItem's class zero.
func SourceConstructedItem(item sim.ItemInstance, t *Table) sim.ItemInstance {
	if item.WeightPresent || item.SourceEquipment.Class != 0 || t == nil {
		return item
	}
	c := data.ItemCode(item.Code)
	// Source producers must not use the native partial-table identity factor.
	if t.Shapes == nil || t.Materials == nil || c.C() >= t.Shapes.Len() || c.A() >= t.Materials.Len() ||
		len(t.Shapes.EntryDoubles(c.C())) < 9 || len(t.Materials.EntryDoubles(c.A())) < 9 {
		return item
	}
	s := sim.SourceEquipment{DefinitionRow: uint8(c.D())}
	var weight int32
	switch c.Family() {
	case data.ItemWeapon:
		v, err := data.WeaponFromCode(c, t.Shapes, t.Materials, t.Weapons)
		if err != nil || v.Code != c {
			return item
		}
		return sourceWeaponItem(item, v, t)
	case data.ItemShield:
		v, err := data.ShieldFromCode(c, t.Shapes, t.Materials, t.Shields)
		if err != nil {
			return item
		}
		s.Class, weight = sim.SourceShield, v.Weight
		s.SetNumber(sim.ItemDefence, v.Defence)
		s.SetNumber(sim.ItemAbsorption, v.Absorption)
	case data.ItemArmour:
		v, err := data.ArmorFromCode(c, t.Shapes, t.Materials, t.Armors)
		if err != nil {
			return item
		}
		s.Class, s.OwnKind, weight = sim.SourceArmor, uint8(v.Slot), v.Weight
		s.SetNumber(sim.ItemDefence, v.Defence)
		s.SetNumber(sim.ItemAbsorption, v.Absorption)
	default:
		return item
	}
	item.SourceEquipment, item.WeightPresent, item.Weight = s, true, int16(weight)
	item.Kind = 1
	if s.Class == sim.SourceWeapon {
		item.Kind = 2
	}
	return item
}

func sourceWeaponItem(item sim.ItemInstance, weapon data.Weapon, t *Table) sim.ItemInstance {
	s := sim.SourceEquipment{Class: sim.SourceWeapon, DefinitionRow: uint8(weapon.Row), OwnKind: uint8(weapon.Range)}
	s.SetNumber(sim.ItemToHit, weapon.ToHit)
	s.SetNumber(sim.ItemDamageBase, weapon.DamageBase)
	s.SetNumber(sim.ItemDamageSpread, weapon.DamageSpread)
	// ITEM-157: fresh construction initializes this triple; copy/LOAD retain it.
	s.Attack[19], s.Attack[20], s.Attack[21] = 0, 0, 0
	s.SetNumber(sim.ItemDefence, weapon.Defence)
	bindWeaponRow(&s, t)
	item.SourceEquipment = s
	if !item.SourceEquipment.Definition.Present {
		definition := sim.SourceWeaponDefinition{Present: true, AttackType: weapon.AttackType,
			Charge: weapon.ChargeTime, Relax: weapon.RelaxTime, Suitable: 1}
		if hands, ok := weaponHands(&weapon, t); ok {
			definition.Hands = hands
		}
		item.SourceEquipment.Definition = definition
	}
	item.WeightPresent, item.Weight, item.Kind = true, int16(weapon.Weight), 2
	return item
}

func sourceDefenceItem(item sim.ItemInstance, class, slot uint8, defence, absorption, weight int32) sim.ItemInstance {
	s := sim.SourceEquipment{Class: class, DefinitionRow: uint8(data.ItemCode(item.Code).D()), OwnKind: slot}
	s.SetNumber(sim.ItemDefence, defence)
	s.SetNumber(sim.ItemAbsorption, absorption)
	item.SourceEquipment, item.WeightPresent, item.Weight, item.Kind = s, true, int16(weight), 1
	return item
}

// SourceEquippedItem materialises the owned Spell child of a freshly
// equipped weapon.
func SourceEquippedItem(item sim.ItemInstance, t *Table) sim.ItemInstance {
	item = SourceConstructedItem(item, t)
	if item.SourceEquipment.Class == sim.SourceWeapon && !item.SourceEquipment.Spell.Present {
		item.SourceEquipment.Spell = EquippedWeaponSpell(item, t)
	}
	return item
}

// EquippedWeaponSpell is the Spell equipping builds from the weapon's first
// kind-41 effect (ITEM-SPELLMOVE-132). An id that names no installed spell
// builds none, and the effect stays (DIV-7365).
func EquippedWeaponSpell(item sim.ItemInstance, t *Table) sim.SourceItemSpell {
	id, _, ok := item.CastSpell()
	if !ok || id == 0 {
		return sim.SourceItemSpell{}
	}
	rules := SpellRules(t)
	if int(id) > len(rules) || rules[id-1].ID != id {
		return sim.SourceItemSpell{}
	}
	rule := rules[id-1]
	mana := max(int32(0), min(rule.ManaCost, int32(0xffff)))
	spell := sim.SourceItemSpell{Present: true, ID: uint8(id), Range: rule.MaxRange, ManaCost: uint16(mana)}
	if rule.Defensive {
		spell.Defensive = 1
	}
	return spell
}

// DeclareSourceConstructors adds integer constructor operands to the world's
// existing producer-code population. A fresh native decode needs no table or
// captured App to equip a generated item later. Missing/partial rows stay
// unavailable; failed equipment commands remain atomic rather than native.
func DeclareSourceConstructors(w *sim.World, t *Table) {
	if w == nil || t == nil {
		return
	}
	hasSource := false
	for _, e := range w.Entities() {
		hasSource = hasSource || e.ActorLoad.Source.Class != 0
	}
	if !hasSource {
		return
	}
	weights := w.ItemWeights()
	for i := range weights {
		if weights[i].Constructor.Class != 0 {
			continue
		}
		weights[i].Constructor = SourceConstructedItem(sim.PlainItem(weights[i].Code), t).SourceEquipment
	}
	_ = w.DeclareItemWeights(weights)
}
