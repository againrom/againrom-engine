package game

import (
	"encoding/binary"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

const nativeCityManaReserve = 95

// cityHumanSource is the data a city Human record is written from. Every save
// form that writes a Human names its source here; write is the one writer.
// The zero source is the member's own derived state: a retained source basis
// that differs from it and a timed potion, which the record has no field for,
// are written as the current derived state; the save never refuses
// (DIV-6679).
type cityHumanSource struct {
	// town is the member as a town record holds it: its current class-2 load
	// or retained Human state before a derived one, the carried skill
	// experience and load, and the validated native history bytes.
	town bool
	// live is the returned mission actor. Its pools, combat words and runtime
	// words are maintained state and overwrite the derived ones; pools past
	// the record's width are clamped (DIV-6679).
	live *sim.Entity
	// load is a source actor load written as it stands.
	load *sim.ActorLoadSnapshot
}

// write fills the Human fields of unit for member from the source. A source
// with no runtime words takes reach and attack times from the derived combat.
func (s cityHumanSource) write(unit *sav.CityUnitData, member mapload.PartyMember, table *mapload.Table) error {
	if s.town || s.live != nil {
		member = currentCityMember(member, table)
	}
	h, runtime, err := s.state(member, table, *unit)
	if err != nil {
		return err
	}
	if err := nativeCityApplyHumanState(unit, member, h); err != nil {
		return err
	}
	if runtime == nil {
		d, _, _ := mapload.PartyDisplayWithTable(member, table)
		unit.Scalar2[34], unit.Scalar2[39], unit.Scalar2[40] = byte(d.Combat.Reach), byte(d.Combat.AttackChargeTime), byte(d.Combat.AttackRelaxTime)
	} else {
		unit.Scalar2[28], unit.Scalar2[29] = runtime.HealthHundredths, runtime.ManaHundredths
		unit.Scalar2[34], unit.Scalar2[39], unit.Scalar2[40] = runtime.Reach, runtime.AttackCharge, runtime.AttackRelax
	}
	// currentCityMember kept the native history only where it validates.
	if c := member.Carry; s.town && c != nil && c.NativeHistory != nil {
		h := c.NativeHistory
		for n := range h.Basis.Base {
			if h.Basis.BaseByteKnown(n) {
				unit.Raw114[n] = h.Basis.Base[n]
			}
		}
		for n := range h.Basis.Modifier {
			if h.Basis.ModifierByteKnown(n) {
				unit.RawD4[n] = h.Basis.Modifier[n]
			}
		}
		if h.Basis.BodyKnown {
			binary.LittleEndian.PutUint16(unit.Scalar2, h.Basis.Body)
		}
		if h.Class.Present {
			unit.Scalar1[3] &^= 4
			if !h.Class.Fighter {
				unit.Scalar1[3] |= 4
			}
		}
	}
	return nil
}

// state is the Human state and runtime words of member from the source.
func (s cityHumanSource) state(member mapload.PartyMember, table *mapload.Table, unit sav.CityUnitData) (data.HumanState, *sav.CityHumanRuntime, error) {
	switch {
	case s.load != nil:
		load, source := s.load, s.load.Inventory.Source
		h := mapload.SourceHumanState(source, load.Inventory.Accumulator)
		h.Speed, h.Weight, h.Load, h.Capacity = uint16(load.Speed), uint16(load.Inventory.OwnWeight), uint16(load.Load), uint16(load.Capacity)
		if load.Movement.Present {
			h.Speed = uint16(load.Movement.RawSpeed)
		}
		return h, &sav.CityHumanRuntime{Reach: source.Reach, AttackCharge: source.AttackCharge, AttackRelax: source.AttackRelax,
			HealthHundredths: load.HealthHundredths, ManaHundredths: load.ManaHundredths}, nil
	case s.live != nil:
		e := *s.live
		loadout := mapload.PartyLoadout(member, table)
		equipped := mapload.MemberItemEquipment(member, table)
		carried := mapload.MemberCarriedItems(member, table)
		mapload.NormalizeShieldLoadout(&equipped, &carried, table)
		mapload.ApplyItemEffects(&loadout, equipped, member.Profile.Fighter)
		xp := e.SkillXP
		if member.Carry != nil {
			xp = member.Carry.SkillXP
		}
		d := member.Hero.RecomputeWithSkillXP(member.Profile, loadout, xp)
		h, err := nativeCityHumanFromDerived(member, table, unit, d, d.HealthMax, d.ManaMax)
		if err != nil {
			return data.HumanState{}, nil, err
		}
		// XP awards can leave the live pools different from the next derive
		// result; keep both the current values and the genuine future derive
		// inputs without manufacturing a modifier.
		pool := func(v int32) uint16 { return uint16(min(max(v, 0), 65535)) }
		h.Health, h.HealthMax, h.Mana, h.ManaMax = pool(e.HP), pool(e.MaxHP), pool(e.Mana), pool(e.MaxMana)
		h.HealthPeriod, h.ManaPeriod = uint16(e.HealthRegenPeriod), uint16(e.ManaRegenPeriod)
		h.Attack.SecondBase, h.Attack.SecondSpread = e.SecondBase, e.SecondSpread
		if current := currentCityLoad(member); current != nil {
			h.Weight, h.InventoryWeight, h.Load, h.Capacity = uint16(current.Inventory.OwnWeight), current.Inventory.Accumulator, uint16(int16(current.Load)), uint16(int16(current.Capacity))
			if current.Movement.Present {
				h.Speed = uint16(current.Movement.RawSpeed)
			}
		}
		h.Attack.ToHit, h.Defence.Defence, h.Defence.Absorption = uint16(e.ToHit), uint16(e.Defence), uint16(e.Absorption)
		for i, v := range e.Skill {
			h.Attack.Skill[i] = uint16(v)
		}
		return h, &sav.CityHumanRuntime{Reach: e.Reach, AttackCharge: uint8(e.AttackCharge), AttackRelax: uint8(e.AttackRelax),
			HealthHundredths: e.HealthHundredths, ManaHundredths: e.ManaHundredths}, nil
	case !s.town:
		d, hp, mp := mapload.PartyDisplayWithTable(member, table)
		h, err := nativeCityHumanFromDerived(member, table, unit, d, hp, mp)
		return h, nil, err
	}
	var h data.HumanState
	var runtime *sav.CityHumanRuntime
	if current, currentRuntime, ok := currentCityHuman(member); ok {
		h, runtime = current, currentRuntime
	} else if current, ok := member.OriginalHumanState(); ok {
		h = current
	} else {
		d, hp, mp := mapload.PartyDisplayWithTable(member, table)
		var err error
		h, err = nativeCityHumanFromDerived(member, table, unit, d, hp, mp)
		if err != nil {
			return data.HumanState{}, nil, err
		}
		if member.Carry != nil && !mapload.TableRules(table).UsesSchoolPoolExperience() {
			h.Experience = 0
			for _, xp := range member.Carry.SkillXP {
				h.Experience += uint32(xp)
			}
		}
	}
	h.HasSpellbook = member.Book.WirePresent(member.KnownSpells)
	if member.Carry != nil {
		for i, xp := range member.Carry.SkillXP {
			h.SkillXP[i] = uint32(xp)
		}
	}
	if member.Carry != nil && member.Carry.LiveLoad != nil {
		load := member.Carry.LiveLoad
		h.Weight, h.Load, h.Capacity = uint16(load.Inventory.OwnWeight), uint16(load.Load), uint16(load.Capacity)
		h.Speed = uint16(load.Speed)
		if load.Movement.Present {
			h.Speed = uint16(load.Movement.RawSpeed)
		}
		if runtime == nil {
			runtime = &sav.CityHumanRuntime{HealthHundredths: load.HealthHundredths, ManaHundredths: load.ManaHundredths}
			d, _, _ := mapload.PartyDisplayWithTable(member, table)
			runtime.Reach, runtime.AttackCharge, runtime.AttackRelax = byte(d.Combat.Reach), byte(d.Combat.AttackChargeTime), byte(d.Combat.AttackRelaxTime)
		}
	}
	return h, runtime, nil
}

// snapshotHumanField is a Human field a save takes from the loaded document
// because the engine does not model it.
type snapshotHumanField struct{ Field, Reason string }

// snapshotHumanFields is the whole list of Human fields a save still takes
// from the loaded document. Every other field the engine models is written
// from the current state; the retained document state is used for the whole
// record only while every modelled field still equals it
// (PartyMember.OriginalHumanState).
var snapshotHumanFields = []snapshotHumanField{
	{"Attack.Tail", "opaque words of the attack block with no decoded meaning"},
	{"Base.Tail", "opaque words of the base block with no decoded meaning"},
	{"Modifier.Attack.Tail", "opaque words of the modifier attack block with no decoded meaning"},
	{"TypeID", "definition identity, never changed in play"},
	{"ManaReservePercent", "per-player setting owned by the loaded owner record"},
}

// Opaque tails have identity ownership, independent of the retained arithmetic
// guard. A current actor load supersedes the member basis, including zero bytes.
func currentCityHumanTails(member mapload.PartyMember) ([3][2]byte, bool) {
	if h, _, ok := currentCityHuman(member); ok {
		return [3][2]byte{h.Attack.Tail, h.Base.Tail, h.Modifier.Attack.Tail}, true
	}
	if h := member.OriginalHuman; h != nil && h.Version == 1 && member.ID != "" && h.PartyID == member.ID {
		return [3][2]byte{h.State.Attack.Tail, h.State.Base.Tail, h.State.Modifier.Attack.Tail}, true
	}
	return [3][2]byte{}, false
}

func nativeCityHumanFromDerived(member mapload.PartyMember, table *mapload.Table, unit sav.CityUnitData, d data.Derived, hp, mp int32) (data.HumanState, error) {
	periods := data.UnitDefaults()
	// SAV-HUMEQUIP-447
	h := data.HumanState{Body: uint16(d.Body), Reaction: uint16(d.Reaction), Mind: uint16(d.Mind), Spirit: uint16(d.Spirit),
		Health: uint16(hp), HealthMax: uint16(d.HealthMax), Mana: uint16(mp), ManaMax: uint16(d.ManaMax),
		HealthPeriod: uint16(periods.HealthRegenPeriod), ManaPeriod: uint16(periods.ManaRegenPeriod),
		Speed: uint16(d.Speed), Capacity: uint16(d.Capacity), Fighter: member.Profile.Fighter, HasSpellbook: unit.SpellbookFlag != 0,
		TypeID: binary.LittleEndian.Uint16(unit.Token[17:]), HasOwner: true, ManaReservePercent: nativeCityManaReserve,
		InventoryWeight: int32(unit.ContainerTails[1]), Experience: uint32(d.Experience)}
	if member.Saved != nil {
		h.Health, h.HealthMax = uint16(member.Saved.HP), uint16(member.Saved.MaxHP)
		h.Mana, h.ManaMax = uint16(member.Saved.Mana), uint16(member.Saved.MaxMana)
		h.HealthPeriod, h.ManaPeriod = uint16(member.Saved.HealthRegenPeriod), uint16(member.Saved.ManaRegenPeriod)
	}
	// ManaReservePercent is a per-Player setting, not a per-Human one
	// (sav/actorgraph.go: "a.Character.Basis.Human.ManaReservePercent =
	// a.Owner.PlayerF58"); nativeCityManaReserve above is only the right
	// value for an actor with no established basis to inherit it from yet.
	// A member who already carries one — CarryParty's own Carry.LiveLoad,
	// set once a mission has actually run — keeps the SAME value gameplay
	// already established, the same way member.Saved above already
	// overrides the two regen periods.
	if member.Carry != nil && member.Carry.LiveLoad != nil {
		h.ManaReservePercent = member.Carry.LiveLoad.Inventory.Source.ManaReservePercent
	}
	for _, item := range mapload.MemberItemEquipment(member, table) {
		if item.Code != 0 {
			h.Weight += uint16(mapload.SourceConstructedItem(item, table).Weight)
		}
	}
	loadout := mapload.PartyLoadout(member, table)
	mapload.ApplyItemEffects(&loadout, mapload.MemberItemEquipment(member, table), h.Fighter)
	for i, v := range []int32{loadout.Mod.Body, loadout.Mod.Reaction, loadout.Mod.Mind, loadout.Mod.Spirit} {
		h.Modifier.StatCap[i] = int8(v)
	}
	for i := range h.Attack.Skill {
		h.Attack.Skill[i] = uint16(d.Skill[i])
		if i != 0 {
			h.Base.Skill[i] = uint16(member.Hero.Skill[i])
		}
		h.Modifier.Attack.Skill[i] = uint16(loadout.Mod.SkillBonus[i])
		h.SkillXP[i] = uint32(d.SkillXP[i])
	}
	c := d.Combat
	h.Attack.ToHit, h.Attack.DamageBase, h.Attack.DamageSpread, h.Attack.Active = uint16(c.ToHit), uint8(c.DamageBase), uint8(c.DamageSpread), uint8(c.SkillSlot)
	h.Attack.SecondBase, h.Attack.SecondSpread = c.SecondBase, c.SecondSpread
	h.Attack.ElementalBase, h.Attack.ElementalSpread = c.SecondaryDamage.Base, c.SecondaryDamage.Spread
	if h.Attack.ElementalBase != 0 || h.Attack.ElementalSpread != 0 {
		for i, selector := range data.ElementalSelectorOrder {
			if selector == c.SecondaryDamage.Selector {
				h.Attack.ElementalKind = uint8(i + 1)
			}
		}
	}
	h.Defence.Defence, h.Defence.Absorption = uint16(c.Defence), uint16(c.Absorption)
	for i := range d.Protection {
		h.Defence.Protection[i+1], h.Defence.Resistance[i+1] = uint16(d.Protection[i]), uint8(d.Resistance[i])
	}
	// Keep the actual equipment/effect contributions and maintained skills.
	// Derive below checks this basis; it does not invent a modifier by
	// subtracting two final projections or reconstruct source history.
	weapon := data.FoldWeapon(data.Combat{}, loadout.Weapon, member.Hero.Skill[0])
	m := &h.Modifier
	m.Speed = uint16(loadout.Mod.Speed)
	m.HealthMax, m.ManaMax = uint16(loadout.Mod.HealthMax), uint16(loadout.Mod.ManaMax)
	m.Sight = uint16(loadout.Mod.Sight * 256)
	m.HealthRegeneration, m.ManaRegeneration = uint16(d.HealthRegeneration), uint16(d.ManaRegeneration)
	m.Attack.ToHit = uint16(loadout.Mod.ToHit + weapon.ToHit)
	m.Attack.DamageBase, m.Attack.DamageSpread = uint8(loadout.Mod.DamageBase+weapon.DamageBase), uint8(loadout.Mod.DamageSpread+weapon.DamageSpread)
	m.Attack.SecondBase, m.Attack.SecondSpread = h.Attack.SecondBase, h.Attack.SecondSpread
	m.Attack.ElementalBase, m.Attack.ElementalSpread, m.Attack.ElementalKind = h.Attack.ElementalBase, h.Attack.ElementalSpread, h.Attack.ElementalKind
	m.Defence.Defence, m.Defence.Absorption = uint16(loadout.Mod.Defence+weapon.Defence), uint16(loadout.Mod.Absorption+weapon.Absorption)
	for i := range loadout.Mod.Protection {
		m.Defence.Protection[i+1] = uint16(loadout.Mod.Protection[i])
		m.Defence.Resistance[i+1] = uint8(loadout.Mod.Resistance[i])
	}
	if tails, present := currentCityHumanTails(member); present {
		h.Attack.Tail, h.Base.Tail, h.Modifier.Attack.Tail = tails[0], tails[1], tails[2]
	}
	next, err := h.WithRules(mapload.TableRules(table)).Derive()
	if err != nil {
		// The built basis words stay; only the derived words are left as built
		// (DIV-6679).
		return h, nil
	}
	// Stored combat and pool words remain current even outside the clamps a
	// later derive applies. SAVE must not normalize them or refuse the state.
	// These stored values include original load penalties and the fractional
	// sight word. The native preview exposes their unladen/integer forms.
	h.Speed, h.Load, h.Sight, h.ManaFloor, h.MoverSpeed = next.Speed, next.Load, next.Sight, next.ManaFloor, next.MoverSpeed
	return h, nil
}

func nativeCityApplyHumanState(unit *sav.CityUnitData, member mapload.PartyMember, h data.HumanState) error {
	_, face := memberFigure(member)
	if face < 1 || face > 127 {
		// The record's face is seven bits; a face outside them is written as
		// the first face, the one a member without a face is drawn with
		// (DIV-6689).
		face = 1
	}
	unit.Scalar1[2] = byte(face)
	binary.LittleEndian.PutUint16(unit.Token[17:], h.TypeID)
	if h.TypeID < 0x1a && data.FigureDir(member.FigureDir).Female() {
		unit.Scalar1[2] |= 0x80 // UNIT-PICT-035's separate table-Human arm.
	}
	if !h.Fighter {
		unit.Scalar1[3] |= 6 // HERO-HP-071; the drawable class uses TypeID.
	}
	if h.HasSpellbook {
		unit.Scalar1[3] |= 2 // UNIT-SPELL-007's independent book allocation bit.
	}
	u := cityHumanUpdate(sav.CityCharacter{}, h)
	for i, v := range u.Stats {
		binary.LittleEndian.PutUint16(unit.Scalar2[i*2:], v)
	}
	for i, v := range u.SkillXP {
		binary.LittleEndian.PutUint32(unit.XP[i*4:], v)
	}
	binary.LittleEndian.PutUint32(unit.Scalar2[35:], u.Experience)
	copy(unit.RawA6, u.Human.Attack[:])
	copy(unit.Raw114, u.Human.Base[:])
	copy(unit.RawBE, u.Human.Defence[:])
	copy(unit.RawD4, u.Human.Modifier[:])
	binary.LittleEndian.PutUint16(unit.Scalar2[30:], h.ManaFloor)
	binary.LittleEndian.PutUint16(unit.Scalar2[32:], h.Sight)
	sim.EditMoverHead(unit.Raw154, func(m *sim.MoverHead) { m.Rate = h.MoverSpeed })
	return nil
}

func nativeCityDiary(table *mapload.Table) sav.CityDiaryData {
	n := 0
	if table != nil && table.Units != nil {
		n = table.Units.Len()
	}
	d := sav.CityDiaryData{DWords: make([]uint32, n), Words: make([]uint16, n), Reference: nativeCityPlayerIdentity}
	for i := range d.Words {
		d.Words[i] = 0x400 // SAV-667's fresh constructor defaults.
	}
	return d
}
