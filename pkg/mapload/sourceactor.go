package mapload

import (
	"encoding/binary"
	"math"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/sim"
)

// BindSourceDerive installs a stateless arithmetic rule. It captures no table,
// actor, session or presentation object. Rebinding a native world is therefore
// independent of the App instance that originally imported its SAV.
func BindSourceDerive(w *sim.World) { w.BindSourceDerive(deriveSourceActor) }

// BindSourceItemDefinition resolves the original class-selected saved row.
// Native persistence retains these reached values, so a native producer is
// self-contained and never silently reads an appearance-code row instead.
func BindSourceItemDefinition(item sim.ItemInstance, t *Table) sim.ItemInstance {
	bindWeaponRow(&item.SourceEquipment, t)
	return LiftItemNumbers(SettleCapacity(item, t), t)
}

// LiftItemNumbers gives an item read from a record its whole numbers and
// weight: the record of a number past its field holds the field's end, and the
// item's row holds the number.
func LiftItemNumbers(item sim.ItemInstance, t *Table) sim.ItemInstance {
	s, end := &item.SourceEquipment, item.WeightPresent && item.Weight == math.MaxInt16
	if class := s.Class != 0 && s.Class <= sim.SourceShield && s.Wide == ([sim.ItemNumbers]int32{}); class || end {
		made := SourceConstructedItem(sim.ItemInstance{Code: item.Code, Own: item.Own}, t)
		row := made.SourceEquipment
		if end && row.Class != 0 {
			item.Weight = max(item.Weight, made.Weight)
		}
		for n, v := range row.Wide {
			if n := sim.ItemNumber(n); v != 0 && class && row.Class == s.Class {
				if whole := *s; whole.Number(n) == row.Held(n) {
					s.SetNumber(n, v)
				}
			}
		}
	}
	return item
}

func bindWeaponRow(s *sim.SourceEquipment, t *Table) {
	if s.Class != sim.SourceWeapon || t == nil || t.Weapons == nil || int(s.DefinitionRow) >= t.Weapons.Len() {
		return
	}
	p := t.Weapons.EntryParams(int(s.DefinitionRow))
	if len(p) > 15 {
		s.Definition = sim.SourceWeaponDefinition{Present: true, AttackType: p[5], Hands: p[14], Charge: p[12], Relax: p[13], Suitable: p[15]}
	}
}

func deriveSourceActor(s sim.SourceActor, accumulator int32, r sim.Rules) (sim.SourceActor, error) {
	h := SourceHumanState(s, accumulator)
	h = h.WithRules(r)
	n, err := h.Derive()
	if err != nil {
		return s, err
	}
	n.Attack = trainingCapAttack(n.Attack, r.SkillCap())
	return humanSourceWithRuntime(n, s), nil
}

// trainingCapAttack holds a derived attack block in the domain the source
// block keeps and a SAVE writes: each skill level at most the training cap,
// and the to-hit and damage base without the terms the active skill adds
// above it. The live actor takes the lifted levels and terms back when the
// block is published (liftEffectiveSkills), as it does on LOAD, so a derive
// and a SAVE then LOAD leave one source block.
func trainingCapAttack(a data.HumanAttack, trainingCap int32) data.HumanAttack {
	for j := 1; j < len(a.Skill); j++ {
		level := int32(int16(a.Skill[j]))
		if level <= trainingCap {
			continue
		}
		if int(a.Active) == j {
			a.ToHit = intmath.Add32(a.ToHit, -sourceSkillToHitPerLevel*(level-trainingCap))
			a.DamageBase = intmath.Add32(a.DamageBase, trainingCap/sourceSkillDamageDivisor-level/sourceSkillDamageDivisor)
		}
		a.Skill[j] = uint16(trainingCap)
	}
	return a
}

// The active skill's terms in the attack block: three times the level joins
// the to-hit and a fifth of it the damage base.
const (
	sourceSkillToHitPerLevel = 3
	sourceSkillDamageDivisor = 5
)

func humanSourceWithRuntime(h data.HumanState, prior sim.SourceActor) sim.SourceActor {
	out := HumanSourceActor(h, prior.Class)
	out.Reach, out.AttackCharge, out.AttackRelax, out.EquipmentRuntimePresent = prior.Reach, prior.AttackCharge, prior.AttackRelax, prior.EquipmentRuntimePresent
	return out
}

// humanNumbers are h's whole numbers in the order of sim.SourceNumber.
func humanNumbers(h *data.HumanState) [sim.SourceNumbers]*int32 {
	m := &h.Modifier
	return [...]*int32{&h.Body, &h.Reaction, &h.Mind, &h.Spirit, &h.Capacity, &h.Health, &h.HealthMax, &h.Mana, &h.ManaMax, &h.ManaFloor,
		&h.Attack.ToHit, &h.Attack.DamageBase, &h.Attack.DamageSpread, &h.Defence.Defence, &h.Defence.Absorption,
		&m.StatCap[0], &m.StatCap[1], &m.StatCap[2], &m.StatCap[3],
		&m.Capacity, &m.HealthMax, &m.HealthRegeneration, &m.ManaMax, &m.ManaRegeneration,
		&m.Attack.ToHit, &m.Attack.DamageBase, &m.Attack.DamageSpread, &m.Defence.Defence, &m.Defence.Absorption, &h.Weight, &h.Load}
}

func SourceHumanState(s sim.SourceActor, accumulator int32) data.HumanState {
	v, b := s.Stats, s.Modifier
	h := data.HumanState{Speed: v[4], HealthPeriod: v[10], ManaPeriod: v[13],
		Attack: data.ReadHumanAttack(s.Attack[:]), Base: data.ReadHumanAttack(s.Base[:]), Defence: data.ReadHumanDefence(s.Defence[:]), SkillXP: s.SkillXP, Experience: s.Experience, Sight: s.Sight, TypeID: s.TypeID, MoverSpeed: s.MoverSpeed, Fighter: s.Fighter, HasSpellbook: s.HasSpellbook, HasOwner: s.HasOwner, ManaReservePercent: s.ManaReservePercent, InventoryWeight: accumulator,
		Modifier: data.HumanModifier{Speed: binary.LittleEndian.Uint16(b[4:]), Sight: binary.LittleEndian.Uint16(b[16:]), Attack: data.ReadHumanAttack(b[18:42]), Defence: data.ReadHumanDefence(b[42:64])}}
	for n, p := range humanNumbers(&h) {
		*p = s.Number(sim.SourceNumber(n))
	}
	return h
}

func HumanSourceActor(h data.HumanState, class uint8) sim.SourceActor {
	s := sim.SourceActor{Class: class, Stats: [14]uint16{4: h.Speed, 10: h.HealthPeriod, 13: h.ManaPeriod},
		Attack: h.Attack.Bytes(), Base: h.Base.Bytes(), Defence: h.Defence.Bytes(), SkillXP: h.SkillXP, Experience: h.Experience, Sight: h.Sight, TypeID: h.TypeID, MoverSpeed: h.MoverSpeed, Fighter: h.Fighter, HasSpellbook: h.HasSpellbook, HasOwner: h.HasOwner, ManaReservePercent: h.ManaReservePercent}
	b, m := &s.Modifier, h.Modifier
	binary.LittleEndian.PutUint16(b[4:], m.Speed)
	binary.LittleEndian.PutUint16(b[16:], m.Sight)
	m.Attack.Put(b[18:42])
	m.Defence.Put(b[42:64])
	for n, p := range humanNumbers(&h) {
		s.SetNumber(sim.SourceNumber(n), *p)
	}
	return s
}
