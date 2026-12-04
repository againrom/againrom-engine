package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/sim"
	"encoding/binary"
)

// BindSourceDerive installs a stateless arithmetic rule. It captures no table,
// actor, session or presentation object. Rebinding a native world is therefore
// independent of the App instance that originally imported its SAV.
func BindSourceDerive(w *sim.World) { w.BindSourceDerive(deriveSourceActor) }

// BindSourceItemDefinition resolves the original class-selected saved row.
// Native persistence retains these reached values, so a native producer is
// self-contained and never silently reads an appearance-code row instead.
func BindSourceItemDefinition(item sim.ItemInstance, t *Table) sim.ItemInstance {
	s := &item.SourceEquipment
	if s.Class != sim.SourceWeapon || t == nil || t.Weapons == nil || int(s.DefinitionRow) >= t.Weapons.Len() {
		return item
	}
	p := t.Weapons.EntryParams(int(s.DefinitionRow))
	if len(p) > 15 {
		s.Definition = sim.SourceWeaponDefinition{Present: true, AttackType: p[5], Hands: p[14], Charge: p[12], Relax: p[13], Suitable: p[15]}
	}
	return item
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
			a.ToHit -= uint16(sourceSkillToHitPerLevel * (level - trainingCap))
			a.DamageBase -= uint8(level/sourceSkillDamageDivisor - trainingCap/sourceSkillDamageDivisor)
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

func SourceHumanState(s sim.SourceActor, accumulator int32) data.HumanState {
	v := s.Stats
	h := data.HumanState{Body: v[0], Reaction: v[1], Mind: v[2], Spirit: v[3], Speed: v[4], Weight: v[5], Load: v[6], Capacity: v[7], Health: v[8], HealthMax: v[9], HealthPeriod: v[10], Mana: v[11], ManaMax: v[12], ManaPeriod: v[13],
		Attack: data.ReadHumanAttack(s.Attack[:]), Base: data.ReadHumanAttack(s.Base[:]), Defence: data.ReadHumanDefence(s.Defence[:]), SkillXP: s.SkillXP, Experience: s.Experience, ManaFloor: s.ManaFloor, Sight: s.Sight, TypeID: s.TypeID, MoverSpeed: s.MoverSpeed, Fighter: s.Fighter, HasSpellbook: s.HasSpellbook, HasOwner: s.HasOwner, ManaReservePercent: s.ManaReservePercent, InventoryWeight: accumulator}
	b := s.Modifier
	for i := range h.Modifier.StatCap {
		h.Modifier.StatCap[i] = int8(b[i])
	}
	m := &h.Modifier
	m.Speed, m.Capacity, m.HealthMax, m.HealthRegeneration = binary.LittleEndian.Uint16(b[4:]), binary.LittleEndian.Uint16(b[6:]), binary.LittleEndian.Uint16(b[8:]), binary.LittleEndian.Uint16(b[10:])
	m.ManaMax, m.ManaRegeneration, m.Sight = binary.LittleEndian.Uint16(b[12:]), binary.LittleEndian.Uint16(b[14:]), binary.LittleEndian.Uint16(b[16:])
	m.Attack = data.ReadHumanAttack(b[18:42])
	m.Defence = data.ReadHumanDefence(b[42:64])
	return h
}

func HumanSourceActor(h data.HumanState, class uint8) sim.SourceActor {
	s := sim.SourceActor{Class: class, Stats: [14]uint16{h.Body, h.Reaction, h.Mind, h.Spirit, h.Speed, h.Weight, h.Load, h.Capacity, h.Health, h.HealthMax, h.HealthPeriod, h.Mana, h.ManaMax, h.ManaPeriod},
		Attack: h.Attack.Bytes(), Base: h.Base.Bytes(), Defence: h.Defence.Bytes(), SkillXP: h.SkillXP, Experience: h.Experience, ManaFloor: h.ManaFloor, Sight: h.Sight, TypeID: h.TypeID, MoverSpeed: h.MoverSpeed, Fighter: h.Fighter, HasSpellbook: h.HasSpellbook, HasOwner: h.HasOwner, ManaReservePercent: h.ManaReservePercent}
	b := &s.Modifier
	m := h.Modifier
	for i, v := range m.StatCap {
		b[i] = byte(v)
	}
	for i, v := range []uint16{m.Speed, m.Capacity, m.HealthMax, m.HealthRegeneration, m.ManaMax, m.ManaRegeneration, m.Sight} {
		binary.LittleEndian.PutUint16(b[4+2*i:], v)
	}
	a, d := m.Attack.Bytes(), m.Defence.Bytes()
	copy(b[18:42], a[:])
	copy(b[42:64], d[:])
	return s
}
