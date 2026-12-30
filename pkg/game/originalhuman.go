package game

import (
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
	a.Kept, b.Kept = withoutKillValue(a.Kept), withoutKillValue(b.Kept)
	return reflect.DeepEqual(a, b)
}

func equalCurrentCityTrainingMember(a, b mapload.PartyMember) bool {
	if a.Weapon != nil && b.Weapon != nil && a.Weapon.Code != 0 && a.Weapon.Code == b.Weapon.Code &&
		mapload.CodeOf(mapload.MemberItemEquipment(a, nil)[0]) == a.Weapon.Code {
		actual, expected := *a.Weapon, *b.Weapon
		actual.Name, expected.Name = "", ""
		a.Weapon, b.Weapon = &actual, &expected
	}
	return equalTrainingMember(a, b)
}

func cityHumanState(c sav.CityCharacter, source sav.CityHuman) data.HumanState {
	f := source.Fields
	return mapload.SourceHumanState(sim.SourceActor{Class: 2, Stats: c.Stats, ManaFloor: f.ManaFloor, Sight: f.Sight,
		Attack: f.Attack, Base: f.Base, Defence: f.Defence, Modifier: f.Modifier,
		SkillXP: c.SkillXP, Experience: c.Experience, MoverSpeed: f.MoverSpeed,
		Fighter: source.Fighter, HasSpellbook: source.HasSpellbook, TypeID: source.TypeID,
		HasOwner: source.HasOwner, ManaReservePercent: source.ManaReservePercent}, source.InventoryWeight)
}

func cityHumanUpdate(c sav.CityCharacter, h data.HumanState) sav.CityCharacterUpdate {
	u := originalCityBaselineUpdate(c)
	s := mapload.HumanSourceActor(h, 2)
	u.Stats, u.SkillLevels, u.SkillXP, u.Experience = s.Stats, h.Attack.Skill, h.SkillXP, h.Experience
	u.Human = &sav.CityHumanFields{ManaFloor: s.ManaFloor, Sight: h.Sight, MoverSpeed: h.MoverSpeed,
		Attack: s.Attack, Base: s.Base, Defence: s.Defence, Modifier: s.Modifier}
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
func (t *townScreen) originalCityLesson(slot int, member *mapload.PartyMember, amount int32) (schoolLesson, string, bool) {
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
		candidate, price, err := mapload.TrainSourceParty(*member, slot, amount, mapload.TableRules(t.in.Table))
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
		step, count := int32(1), amount
		if amount < 0 {
			step, count = -1, -amount
		}
		if len(b.training)+int(count) > maxCityTraining {
			return schoolLesson{}, "SAV training history exceeds the save bound", true
		}
		next := h
		for range count {
			next, err = next.WithRules(mapload.TableRules(t.in.Table)).Train(slot, step)
			if err != nil {
				return schoolLesson{}, err.Error(), true
			}
			if err := next.ProjectionError(); err != nil {
				return schoolLesson{}, err.Error(), true
			}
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
			for range count {
				b.training = append(b.training, uint8(int32(slot)*step))
			}
		}}, "", true
	}
	return schoolLesson{}, "", false
}

func trainingHumanState(m mapload.PartyMember) (data.HumanState, bool) {
	if mapload.HasSourceActor(m) {
		h, _, ok := currentCityHuman(m)
		return h, ok
	}
	return m.OriginalHumanState()
}

func memberSchoolPrice(m mapload.PartyMember, slot int) int {
	if h, ok := trainingHumanState(m); ok {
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
// retained entry basis.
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
