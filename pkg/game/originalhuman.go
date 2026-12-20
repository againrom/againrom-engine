package game

import (
	"encoding/binary"
	"reflect"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

const maxCityTraining = 4096

func equalTrainingMember(a, b mapload.PartyMember) bool {
	av := reflect.ValueOf(&a).Elem().FieldByName("Weapon" + "Materialized")
	bv := reflect.ValueOf(&b).Elem().FieldByName("Weapon" + "Materialized")
	av.SetBool(false)
	bv.SetBool(false)
	return reflect.DeepEqual(a, b)
}

func equalCurrentCityTrainingMember(a, b mapload.PartyMember) bool {
	if a.Weapon != nil && b.Weapon != nil && a.Weapon.Code != 0 && a.Weapon.Code == b.Weapon.Code &&
		mapload.MemberItemEquipment(a, nil)[0].Code == uint16(a.Weapon.Code) {
		actual, expected := *a.Weapon, *b.Weapon
		actual.Name, expected.Name = "", ""
		a.Weapon, b.Weapon = &actual, &expected
	}
	return equalTrainingMember(a, b)
}

func cityHumanState(c sav.CityCharacter, source sav.CityHuman) data.HumanState {
	s, f := c.Stats, source.Fields
	h := data.HumanState{Body: s[sav.StatBody], Reaction: s[sav.StatReaction], Mind: s[sav.StatMind], Spirit: s[sav.StatSpirit],
		Speed: s[sav.StatSpeed], Weight: s[sav.StatOwnWeight], Load: s[sav.StatLoad], Capacity: s[sav.StatCapacity],
		Health: s[sav.StatHealth], HealthMax: s[sav.StatHealthMax], HealthPeriod: s[sav.StatHealthRegen],
		Mana: s[sav.StatMana], ManaMax: s[sav.StatManaMax], ManaPeriod: s[sav.StatManaRegen], ManaFloor: f.ManaFloor, Sight: f.Sight,
		Attack: data.ReadHumanAttack(f.Attack[:]), Base: data.ReadHumanAttack(f.Base[:]), Defence: data.ReadHumanDefence(f.Defence[:]),
		SkillXP: c.SkillXP, Experience: c.Experience, MoverSpeed: f.MoverSpeed,
		Fighter: source.Fighter, HasSpellbook: source.HasSpellbook, TypeID: source.TypeID,
		InventoryWeight: source.InventoryWeight, HasOwner: source.HasOwner, ManaReservePercent: source.ManaReservePercent}
	b := f.Modifier[:]
	for i := range h.Modifier.StatCap {
		h.Modifier.StatCap[i] = int8(b[i])
	}
	h.Modifier.Speed, h.Modifier.Capacity = binary.LittleEndian.Uint16(b[4:]), binary.LittleEndian.Uint16(b[6:])
	h.Modifier.HealthMax, h.Modifier.HealthRegeneration = binary.LittleEndian.Uint16(b[8:]), binary.LittleEndian.Uint16(b[10:])
	h.Modifier.ManaMax, h.Modifier.ManaRegeneration, h.Modifier.Sight = binary.LittleEndian.Uint16(b[12:]), binary.LittleEndian.Uint16(b[14:]), binary.LittleEndian.Uint16(b[16:])
	h.Modifier.Attack, h.Modifier.Defence = data.ReadHumanAttack(b[18:42]), data.ReadHumanDefence(b[42:64])
	return h
}

func cityHumanUpdate(c sav.CityCharacter, h data.HumanState) sav.CityCharacterUpdate {
	u := originalCityBaselineUpdate(c)
	u.Stats = [sav.UnitStatWords]uint16{h.Body, h.Reaction, h.Mind, h.Spirit, h.Speed, h.Weight, h.Load, h.Capacity,
		h.Health, h.HealthMax, h.HealthPeriod, h.Mana, h.ManaMax, h.ManaPeriod}
	u.SkillLevels, u.SkillXP, u.Experience = h.Attack.Skill, h.SkillXP, h.Experience
	f := &sav.CityHumanFields{ManaFloor: h.ManaFloor, Sight: h.Sight, MoverSpeed: h.MoverSpeed}
	h.Attack.Put(f.Attack[:])
	h.Base.Put(f.Base[:])
	h.Defence.Put(f.Defence[:])
	b := f.Modifier[:]
	for i, v := range h.Modifier.StatCap {
		b[i] = byte(v)
	}
	for i, v := range []uint16{h.Modifier.Speed, h.Modifier.Capacity, h.Modifier.HealthMax, h.Modifier.HealthRegeneration, h.Modifier.ManaMax, h.Modifier.ManaRegeneration, h.Modifier.Sight} {
		binary.LittleEndian.PutUint16(b[4+2*i:], v)
	}
	h.Modifier.Attack.Put(b[18:42])
	h.Modifier.Defence.Put(b[42:64])
	u.Human = f
	return u
}

func bindCityHuman(document originalCityDocument, c sav.CityCharacter, member *mapload.PartyMember) {
	doc, ok := document.(*sav.CityProvenance)
	if !ok || member.Hired() || member.Mage && member.Book.State == sim.BookLegacy {
		return
	}
	source, err := doc.Human(c.Identity)
	if err != nil || source.Fighter == member.Mage || source.HasSpellbook != member.SpellbookPresent {
		return
	}
	h := cityHumanState(c, source)
	if h.Hero() != member.Hero || member.Carry == nil || member.Saved == nil {
		return
	}
	mapload.ApplyOriginalHuman(member, h)
}

// expectedMember replays only admitted school and completed sale operations against the
// independently reconstructed source baseline. A forged current member or
// modifier cannot authorize its own export by forging a matching baseline.
func (b originalCityBinding) expectedMember() (mapload.PartyMember, error) {
	return replayCityMember(b)
}

// originalCityLesson is the lesson of a member trained by his Human state: a
// source Human, or a retained SAV Human whose binding records the lesson.
// False leaves the member to the native level table.
func (t *townScreen) originalCityLesson(slot int, member *mapload.PartyMember) (schoolLesson, string, bool) {
	if mapload.HasSourceActor(*member) {
		h, _, ok := currentCityHuman(*member)
		if !ok {
			return schoolLesson{}, "training requires consistent current Human fields", true
		}
		if err := mapload.ValidatePartyLoad(*member); err != nil {
			return schoolLesson{}, err.Error(), true
		}
		if err := h.ProjectionError(); err != nil {
			return schoolLesson{}, err.Error(), true
		}
		candidate, price, err := mapload.TrainSourceParty(*member, slot, mapload.TableRules(t.in.Table))
		if err != nil {
			return schoolLesson{}, err.Error(), true
		}
		next, _, ok := currentCityHuman(candidate)
		if !ok {
			return schoolLesson{}, "training produced inconsistent current Human fields", true
		}
		if err := next.ProjectionError(); err != nil {
			return schoolLesson{}, err.Error(), true
		}
		if price <= 0 {
			return schoolLesson{}, "training price is outside the supported purse domain", true
		}
		if candidate.OriginalHuman != nil {
			candidate.OriginalHuman = mapload.BindOriginalHuman(candidate, next)
		}
		refreshDerivedPartyBook(&candidate, t.in.Table)
		graph, err := prepareCityTrainingBook(t.sess.originalCity, t.sess.Town.cityObjects, *member, candidate)
		if err != nil {
			return schoolLesson{}, err.Error(), true
		}
		return schoolLesson{price: int(price), learn: func() { *member, t.sess.Town.cityObjects = candidate, graph }}, "", true
	}
	if t.sess.originalCity == nil {
		return schoolLesson{}, "", false
	}
	for i := range t.sess.originalCity.bindings {
		b := &t.sess.originalCity.bindings[i]
		if b.partyID != member.ID || b.setAside {
			continue
		}
		if b.returned != nil && mapload.HasSourceActor(*member) {
			return schoolLesson{}, "", false
		}
		if b.baseline.OriginalHuman == nil {
			return schoolLesson{}, "", false
		}
		comparison := *b
		if b.salesVersion == 0 {
			comparison.sales = nil
		}
		expected, err := comparison.expectedMember()
		if err != nil {
			return schoolLesson{}, err.Error(), true
		}
		basis := mapload.CloneParty([]mapload.PartyMember{expected})[0]
		if member.OriginalHuman != nil && member.OriginalHuman.Retired {
			retained := *member.OriginalHuman
			retained.Retired = false
			if !reflect.DeepEqual(&retained, expected.OriginalHuman) {
				return schoolLesson{}, "SAV training has invalid retained Human state", true
			}
			if err := retained.State.FighterProjectionError(); err != nil {
				return schoolLesson{}, err.Error(), true
			}
			// Without current actor operands, use native school arithmetic.
			return schoolLesson{}, "", false
		}
		var cityHuman *data.HumanState
		if t.sess.Town.cityObjects != nil {
			if expected.OriginalHuman != nil {
				state := expected.OriginalHuman.State
				cityHuman = &state
			}
			if err := member.Book.Validate(member.KnownSpells); err != nil {
				return schoolLesson{}, err.Error(), true
			}
			expected.Book, expected.KnownSpells = member.Book, member.KnownSpells
			// A current-city SAV owns the materialized Human, item instances and
			// runtime mirrors. The retained import baseline still supplies the
			// identity and authored fields, but these views are reconstructed from
			// the live city graph and therefore must not be compared by pointer or
			// runtime identity here.
			expected.OriginalHuman = member.OriginalHuman
			expected.WornItems, expected.CarriedItems = member.WornItems, member.CarriedItems
			expected.Carry, expected.Saved = member.Carry, member.Saved
			expected.SpellbookRestored, expected.SpellbookPresent = member.SpellbookRestored, member.SpellbookPresent
		}
		var unchanged bool
		if t.sess.Town.cityObjects != nil {
			unchanged = equalCurrentCityTrainingMember(*member, expected)
		} else {
			unchanged = equalTrainingMember(*member, expected)
		}
		if !unchanged && member.OriginalHuman == nil {
			// Native current state, as for a retired Human.
			return schoolLesson{}, "", false
		}
		if !unchanged {
			return schoolLesson{}, "SAV training requires unchanged items and character state", true
		}
		h, ok := member.OriginalHumanState()
		if !ok && cityHuman != nil {
			h, ok = *cityHuman, true
		}
		if !ok {
			return schoolLesson{}, "SAV training has no valid Human state", true
		}
		if err := h.ProjectionError(); err != nil {
			return schoolLesson{}, err.Error(), true
		}
		price, err := h.TrainingPrice(slot)
		if err != nil {
			return schoolLesson{}, err.Error(), true
		}
		next, err := h.WithRules(mapload.TableRules(t.in.Table)).Train(slot)
		if err != nil {
			return schoolLesson{}, err.Error(), true
		}
		if err := next.ProjectionError(); err != nil {
			return schoolLesson{}, err.Error(), true
		}
		if price <= 0 {
			return schoolLesson{}, "SAV training price is outside the supported purse domain", true
		}
		if len(b.training) >= maxCityTraining {
			return schoolLesson{}, "SAV training history exceeds the save bound", true
		}
		candidate := mapload.CloneParty([]mapload.PartyMember{*member})[0]
		if candidate.Carry == nil {
			candidate.Carry = basis.Carry
		}
		if candidate.Saved == nil {
			candidate.Saved = basis.Saved
		}
		mapload.ApplyOriginalHuman(&candidate, next)
		refreshPartyBook(b.gameRules, &candidate, b.spellRules)
		graph, err := prepareCityTrainingBook(t.sess.originalCity, t.sess.Town.cityObjects, *member, candidate)
		if err != nil {
			return schoolLesson{}, err.Error(), true
		}
		return schoolLesson{price: int(price), learn: func() {
			*member = candidate
			t.sess.Town.cityObjects = graph
			b.training = append(b.training, uint8(slot))
		}}, "", true
	}
	return schoolLesson{}, "", false
}

func memberSchoolPrice(m mapload.PartyMember, slot int) int {
	if h, ok := m.OriginalHumanState(); ok {
		price, err := h.TrainingPrice(slot)
		if err == nil && price > 0 {
			return int(price)
		}
		return 0
	}
	return schoolPrice(m.Hero.Skill[slot])
}

func humanSpeedStat(e sim.Entity) int {
	return int(e.SpeedWord())
}

// The original aggregate is independent stored state, not an assertion that
// it equals the six XP slots. Keep it while those slots still match the
// retained entry basis. Later native award/rearm producers remain DIV-675.
func (mw *mapWorld) retainedHumanExperience(e sim.Entity, native int) int {
	if mw.mission == nil {
		return native
	}
	for i, id := range mw.mission.ids {
		if id != e.ID || i >= len(mw.mission.party) {
			continue
		}
		h, ok := mw.mission.party[i].OriginalHumanState()
		if !ok {
			return native
		}
		for slot, xp := range e.SkillXP {
			if uint32(xp) != h.SkillXP[slot] {
				return native
			}
		}
		return int(int32(h.Experience))
	}
	return native
}
