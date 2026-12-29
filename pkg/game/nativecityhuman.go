package game

import (
	"encoding/binary"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

const nativeCityManaReserve = 95

// cityHumanSource is the data a city Human record is written from. Every save
// form that writes a Human names its source here. The zero source uses
// the current derived state. A town timer belongs to the unit effect list.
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
	// A creature's value is its row's; the formula is a Human's alone.
	creature := member.Carry != nil && member.Carry.LiveLoad != nil && member.Carry.LiveLoad.Inventory.Source.Class == 1
	if len(unit.Token) >= 29 && (s.live != nil || !creature) {
		value := member.KillValue()
		if s.live != nil {
			value = s.live.ExperienceValue()
		}
		binary.LittleEndian.PutUint32(unit.Token[25:], uint32(value))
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
			binary.LittleEndian.PutUint16(unit.Scalar2, intmath.Word(h.Basis.Body))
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
		h.Speed, h.Weight, h.Load, h.Capacity = uint16(load.Speed), load.Inventory.OwnWeight, load.Load, load.Capacity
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
		mapload.ApplyItemEffects(table, &loadout, equipped, member.Profile.Fighter, member.Positions...)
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
		h.Health, h.HealthMax, h.Mana, h.ManaMax = max(e.HP, 0), max(e.MaxHP, 0), e.Mana, max(e.MaxMana, 0)
		h.HealthPeriod, h.ManaPeriod = uint16(e.HealthRegenPeriod), uint16(e.ManaRegenPeriod)
		h.Attack.SecondBase, h.Attack.SecondSpread = e.SecondBase, e.SecondSpread
		if current := currentCityLoad(member); current != nil {
			h.Weight, h.InventoryWeight, h.Load, h.Capacity = current.Inventory.OwnWeight, current.Inventory.Accumulator, current.Load, current.Capacity
			if current.Movement.Present {
				h.Speed = uint16(current.Movement.RawSpeed)
			}
		}
		h.Attack.ToHit, h.Defence.Defence, h.Defence.Absorption = e.ToHit, e.Defence, e.Absorption
		for i, v := range e.Skill {
			h.Attack.Skill[i] = intmath.Word(v)
		}
		return h, &sav.CityHumanRuntime{Reach: e.Reach, AttackCharge: intmath.Byte(e.AttackCharge), AttackRelax: intmath.Byte(e.AttackRelax),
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
		h.Weight, h.Load, h.Capacity = load.Inventory.OwnWeight, load.Load, load.Capacity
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
	h := data.HumanState{Body: d.Body, Reaction: d.Reaction, Mind: d.Mind, Spirit: d.Spirit,
		Health: hp, HealthMax: d.HealthMax, Mana: mp, ManaMax: d.ManaMax,
		HealthPeriod: uint16(periods.HealthRegenPeriod), ManaPeriod: uint16(periods.ManaRegenPeriod),
		Speed: intmath.Word(d.Speed), Capacity: d.Capacity, Fighter: member.Profile.Fighter, HasSpellbook: unit.SpellbookFlag != 0,
		TypeID: binary.LittleEndian.Uint16(unit.Token[17:]), HasOwner: true, ManaReservePercent: nativeCityManaReserve,
		InventoryWeight: int32(unit.ContainerTails[1]), Experience: uint32(d.Experience)}
	if member.Saved != nil {
		h.Health, h.HealthMax, h.Mana, h.ManaMax = member.Saved.HP, member.Saved.MaxHP, member.Saved.Mana, member.Saved.MaxMana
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
	wornItems := mapload.MemberItemEquipment(member, table)
	for _, item := range sim.Worn(&wornItems) {
		if item.Code != 0 {
			h.Weight += mapload.SourceConstructedItem(item, table).Weight
		}
	}
	loadout := mapload.PartyLoadout(member, table)
	statCap, physical := mapload.ApplyItemEffects(table, &loadout, wornItems, h.Fighter)

	for i := range h.Attack.Skill {
		h.Attack.Skill[i] = uint16(d.Skill[i])
		if i != 0 {
			h.Base.Skill[i] = uint16(member.Hero.Skill[i])
		}
		h.Modifier.Attack.Skill[i] = uint16(loadout.Mod.SkillBonus[i])
		h.SkillXP[i] = uint32(d.SkillXP[i])
	}
	c := d.Combat
	h.Attack.ToHit, h.Attack.DamageBase, h.Attack.DamageSpread, h.Attack.Active = c.ToHit, c.DamageBase, c.DamageSpread, uint8(c.SkillSlot)
	h.Attack.SecondBase, h.Attack.SecondSpread = c.SecondBase, c.SecondSpread
	h.Attack.ElementalBase, h.Attack.ElementalSpread = c.SecondaryDamage.Base, c.SecondaryDamage.Spread
	if h.Attack.ElementalBase != 0 || h.Attack.ElementalSpread != 0 {
		for i, selector := range data.ElementalSelectorOrder {
			if selector == c.SecondaryDamage.Selector {
				h.Attack.ElementalKind = uint8(i + 1)
			}
		}
	}
	h.Defence.Defence, h.Defence.Absorption = c.Defence, c.Absorption
	for i := range d.Protection {
		h.Defence.Protection[i+1], h.Defence.Resistance[i+1] = intmath.Word(d.Protection[i]), uint8(d.Resistance[i])
	}
	// Keep the actual equipment/effect contributions and maintained skills.
	// Derive below checks this basis; it does not invent a modifier by
	// subtracting two final projections or reconstruct source history.
	m := &h.Modifier
	m.Speed = intmath.Word(loadout.Mod.Speed)
	m.Sight = uint16(loadout.Mod.Sight * 256)
	foldModifierNumbers(m, loadout, statCap, member.Hero.Skill[0])
	if dose := member.PotionEffect; dose != nil && dose.Kind == sim.EffectAbsorption {
		m.Defence.Absorption = intmath.Add32(m.Defence.Absorption, dose.Magnitude)
	}
	m.HealthRegeneration, m.ManaRegeneration = d.HealthRegeneration, d.ManaRegeneration
	m.Attack.SecondBase, m.Attack.SecondSpread = h.Attack.SecondBase, h.Attack.SecondSpread
	m.Attack.ElementalBase, m.Attack.ElementalSpread, m.Attack.ElementalKind = h.Attack.ElementalBase, h.Attack.ElementalSpread, h.Attack.ElementalKind

	m.Defence.Protection[0] = intmath.Word(physical)
	h.Defence.Protection[0] = m.Defence.Protection[0]
	for i := range loadout.Mod.Protection {
		m.Defence.Protection[i+1] = intmath.Word(loadout.Mod.Protection[i])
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

// foldModifierNumbers are the modifier's whole numbers: the sums of the worn
// items and the weapon.
func foldModifierNumbers(m *data.HumanModifier, loadout data.Loadout, statCap [4]int32, general int32) {
	mod, weapon := loadout.Mod, data.FoldWeapon(data.Combat{}, loadout.Weapon, general)
	m.StatCap = statCap
	m.HealthMax, m.ManaMax = mod.HealthMax, mod.ManaMax
	m.Attack.ToHit = intmath.Add32(mod.ToHit, weapon.ToHit)
	m.Attack.DamageBase, m.Attack.DamageSpread = intmath.Add32(mod.DamageBase, weapon.DamageBase), intmath.Add32(mod.DamageSpread, weapon.DamageSpread)
	m.Defence.Defence, m.Defence.Absorption = intmath.Add32(mod.Defence, weapon.Defence), intmath.Add32(mod.Absorption, weapon.Absorption)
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
	binary.LittleEndian.PutUint16(unit.Scalar2[30:], u.Human.ManaFloor)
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
