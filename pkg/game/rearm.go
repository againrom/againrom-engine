package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// characterDerive pairs one canonical actor id with the loader inputs the
// simulation byte form intentionally does not duplicate. The slice is sorted
// by id when installed, so simultaneous raises are folded in a stable order.
type characterDerive struct {
	id     sim.EntityID
	member mapload.PartyMember
	table  *mapload.Table
}

type derivedSkillState struct {
	levels   [data.SkillSlots]int32
	training sim.NativeTraining
}

func (mw *mapWorld) installCharacterDerivations(ms *Mission, t *mapload.Table) {
	seen := make(map[sim.EntityID]bool)
	n := len(ms.Party)
	if len(ms.Start.IDs) < n {
		n = len(ms.Start.IDs)
	}
	for i := 0; i < n; i++ {
		id := ms.Start.IDs[i]
		mw.derives = append(mw.derives, characterDerive{id: id, member: ms.Party[i], table: t})
		seen[id] = true
	}
	for id, member := range ms.Start.Roster {
		if !seen[id] {
			mw.derives = append(mw.derives, characterDerive{id: id, member: member, table: t})
		}
	}
	slices.SortFunc(mw.derives, func(a, b characterDerive) int {
		switch {
		case a.id < b.id:
			return -1
		case a.id > b.id:
			return 1
		default:
			return 0
		}
	})
	mw.derivedSkills = make(map[sim.EntityID]derivedSkillState, len(mw.derives))
	mw.skillBonus = make(map[sim.EntityID][data.SkillSlots]int32, len(mw.derives))
	mw.derivedPotions = make(map[sim.EntityID][4]int32, len(mw.derives))
	mw.lying = map[sim.EntityID]bool{}
	for _, c := range mw.derives {
		if e, ok := mw.entity(c.id); ok {
			mw.noteLying(e)
			mw.derivedSkills[c.id] = derivedSkillState{e.Skill, e.NativeTraining}
			mw.derivedPotions[c.id] = e.PotionStats
			if items, ok := mw.world.EquippedItems(c.id); ok && e.ActorLoad.Source.Class == 0 {
				bonus := mapload.EquippedSkillBonus(items, c.member.Profile.Fighter, mw.activeLayers(c.id)...)
				mw.skillBonus[c.id] = bonus
				// A save holds the levels the original writes, base plus bonus
				// held to the original cap. The level above it is derived
				// here, and the first post-step recompute carries it into the
				// combat block.
				if levels, lifted := liftedSkills(e.Skill, c.member.Hero.Skill, bonus, mw.world.Rules()); lifted && mw.world.SetSkillLevels(c.id, levels) {
					mw.derivedSkills[c.id] = derivedSkillState{}
				}
				mw.seedItemSpeed(c, e, items)
			}
			if e.ActorLoad.Source.Class != 0 {
				mw.refreshSourceCharacter(e)
			} else if e.PotionStats != ([4]int32{}) {
				// A native mission retains its entry PartyMember and stores
				// earned gains in the world. Seed the first visible sheet from
				// both without running SetDerived or reapplying the potion.
				p := c.member
				p.Hero = mapload.PotionHero(p.Hero, e.PotionStats)
				mw.chars[c.id] = partyPanelSubject(p, c.table).Char
			}
		}
	}
}

// recomputeRaisedSkills folds canonical awards into each live derived sheet.
func (mw *mapWorld) recomputeRaisedSkills() {
	for n := range mw.derives {
		mw.recomputeCharacter(&mw.derives[n], false)
	}
}

// recomputeDerived re-derives actor id now (R2-ENGINE-300).
func (mw *mapWorld) recomputeDerived(id sim.EntityID) {
	for n := range mw.derives {
		if mw.derives[n].id == id {
			mw.recomputeCharacter(&mw.derives[n], true)
		}
	}
}

// noteLying keeps mw.lying of e and reports a character raised since the last
// call: his defence was halved at the fall and doubled at the rise, and the
// derive makes it whole (UNIT-351, R2-ENGINE-2213).
func (mw *mapWorld) noteLying(e sim.Entity) (raised bool) {
	if !e.Alive() {
		if mw.lying == nil {
			mw.lying = map[sim.EntityID]bool{}
		}
		mw.lying[e.ID] = true
		return false
	}
	raised = mw.lying[e.ID]
	delete(mw.lying, e.ID)
	return raised
}

// recomputeCharacter skips an unchanged sheet unless force or a rise.
func (mw *mapWorld) recomputeCharacter(c *characterDerive, force bool) {
	member := c.member
	if current := mw.missionPartyMember(c.id); current != nil {
		member.Hero = current.Hero
	}
	heroChanged := member.Hero != c.member.Hero
	e, ok := mw.entity(c.id)
	if ok && e.ActorLoad.Source.Class != 0 {
		mw.refreshSourceCharacter(e)
		mw.derivedSkills[c.id], mw.derivedPotions[c.id] = derivedSkillState{e.Skill, e.NativeTraining}, e.PotionStats
		return
	}
	force = ok && mw.noteLying(e) || force
	if !ok || !force && !heroChanged && (derivedSkillState{e.Skill, e.NativeTraining}) == mw.derivedSkills[c.id] && e.PotionStats == mw.derivedPotions[c.id] {
		return
	}
	items, ok := mw.world.EquippedItems(c.id)
	if !ok {
		return
	}
	if !force && !heroChanged && (mw.world.NativeTrainingNeedsProducer(c.id) || e.NativeTraining.Present) && e.PotionStats == mw.derivedPotions[c.id] &&
		e.NativeTraining == mw.derivedSkills[c.id].training && mapload.EquippedSkillBonus(items, c.member.Profile.Fighter, mw.activeLayers(c.id)...) == mw.skillBonus[c.id] {
		mw.derivedSkills[c.id] = derivedSkillState{e.Skill, e.NativeTraining}
		return
	}
	eq := mapload.EquipmentOf(items)
	// Read the current member's weapon latch; entry derivation inputs are
	// frozen and cannot record a later equip, unequip or sale.
	// A person outside the party has only this record of a weapon taken off.
	everEquipped := mw.resolveWeaponMaterialized(mw.missionPartyMember(c.id), eq) || c.member.WeaponMaterialized
	previous, on := items, mw.activeLayers(c.id)
	if id, ok := mw.trackedMember(); ok && c.id == id {
		previous, on = mw.invEquipmentItems, mw.invLayers
	}
	sheet, ok := mw.deriveSheet(c, e, member, items, previous, on, everEquipped)
	if !ok {
		return
	}
	d, loadout, hero, spellID := sheet.d, sheet.loadout, sheet.hero, sheet.spellID
	if !mw.world.SetDerived(c.id, simDerivedBlock(d, spellID, e.WeaponSpellSource)) {
		return
	}
	c.member.Hero = member.Hero
	reportOriginalProfileRetirement(mw.world, e)
	mw.settleSkillBonus(c.id, loadout.Mod.SkillBonus)
	mw.derivedSkills[c.id] = derivedSkillState{d.Skill, e.NativeTraining}
	mw.derivedPotions[c.id] = e.PotionStats
	mw.world.SetPotionHeadroom(c.id, mapload.PotionHeadroom(hero, c.member.Profile, loadout.Rules))
	mw.projectDerivedCharacter(c.id, d)
}

// derivedSheet is one actor's live derived sheet with the inputs it came from.
type derivedSheet struct {
	d       data.Derived
	loadout data.Loadout
	hero    data.Hero
	spellID uint16
}

// deriveSheet is the one producer of a native actor's derived sheet from its
// worn items. A rearm applies it; the install of the derivations reads the
// item part of the speed modifier from it for an actor that has not rearmed.
func (mw *mapWorld) deriveSheet(c *characterDerive, e sim.Entity, member mapload.PartyMember, items, previous [sim.EquipSlots]sim.ItemInstance, on []sim.Position, everEquipped bool) (derivedSheet, bool) {
	loadout, ok := mapload.ResolveItemLoadout(items, c.member.Weapon, everEquipped, c.table)
	if !ok {
		return derivedSheet{}, false
	}
	loadout.RotationSpeed = mapload.RotationSpeedBase(c.member.Hired(), c.member.HiredRotationSpeed, c.member.Class, c.table)
	mapload.ApplyItemEffects(c.table, &loadout, items, c.member.Profile.Fighter, mw.activeLayers(c.id)...)
	mapload.ApplyModifierBlock(&loadout, e.NativeBasis)
	mapload.ApplyKeptSecondaryDamage(&loadout, e, previous, items, on, mw.activeLayers(c.id))
	mapload.AddPositions(&loadout, mw.activeLayers(c.id), c.table)
	hero := mapload.PotionHero(member.Hero, e.PotionStats)
	hero.Skill = e.TrainedSkills(mw.skillBonus[c.id])
	d := hero.RecomputeWithSkillXP(c.member.Profile, loadout, e.SkillXP)
	if e.Humanoid {
		d.RotationSpeed = rules.HumanTurnRate(d.Speed)
	}
	d.Combat.SecondBase, d.Combat.SecondSpread = mapload.SecondPair(e)
	spellID, _ := mapload.SpellIDByToken(c.table, d.Combat.SpellName)
	if e.WeaponSpellSource == sim.WeaponSpellInnate || e.WeaponSpellSource == sim.WeaponSpellLegacy {
		spellID = e.WeaponSpell
		d.Combat.SpellPower = e.WeaponSpellLevel
	}
	return derivedSheet{d, loadout, hero, spellID}, true
}

// projectDerivedCharacter copies a native actor's derived sheet into the
// panel's character.
func (mw *mapWorld) projectDerivedCharacter(id sim.EntityID, d data.Derived) {
	ch, found := mw.chars[id]
	if !found {
		return
	}
	ch.Body, ch.Reaction, ch.Mind, ch.Spirit = int(d.Body), int(d.Reaction), int(d.Mind), int(d.Spirit)
	ch.Experience, ch.Sight = int(d.Experience), int(d.Sight)
	ch.Sight256 = data.SightWord(d.Mind, d.Reaction, d.Sight)
	for i := range ch.Skills {
		ch.Skills[i] = int(d.Skill[i])
	}
	for i := range ch.Protection {
		ch.Protection[i], ch.Resistance[i] = int(d.Protection[i]), int(d.Resistance[i])
	}
	mw.chars[id] = ch
}

// memberGear is the part of member's record a rearm reads.
func memberGear(member mapload.PartyMember, table *mapload.Table) invPartyGear {
	return invPartyGear{hero: member.Hero, profile: member.Profile, startWeapon: mapload.MemberRearmWeapon(member, table), table: table,
		class: member.Class, hired: member.Hired(), hiredRotationSpeed: member.HiredRotationSpeed}
}

// wearArmour answers a change of armour or shield alone that derives nobody
// anew (mapload.WearArmour) and brings id's panel character up to date.
func (mw *mapWorld) wearArmour(id sim.EntityID, p invPartyGear, everEquipped bool, previous [sim.EquipSlots]sim.ItemInstance) bool {
	items, ok := mw.world.EquippedItems(id)
	if !ok || !mapload.WearArmour(mw.world, id, previous, items, p.table) {
		return false
	}
	mw.refreshWornCharacter(id, p, everEquipped)
	return true
}

// rearmWorn derives id's numbers from what he wears now and writes them to the
// World and to his panel character, the weapon's name included. previous is
// what he wore before, on in added positions, which decide whether the live elemental damage stays.
func (mw *mapWorld) rearmWorn(id sim.EntityID, p invPartyGear, everEquipped bool, previous [sim.EquipSlots]sim.ItemInstance, on []sim.Position) bool {
	hero := p.hero
	if e, held := mw.entity(id); held {
		hero.Skill = e.TrainedSkills(mw.skillBonus[id])
	}
	w, wrote := RearmWithLayers(mw.world, id, hero, p.profile, p.startWeapon, everEquipped, p.table,
		mapload.RotationSpeedBase(p.hired, p.hiredRotationSpeed, p.class, p.table), mw.activeLayers(id), &previous, on)
	if !wrote {
		return false
	}
	items, _ := mw.world.EquippedItems(id)
	mw.settleSkillBonus(id, mapload.EquippedSkillBonus(items, p.profile.Fighter, mw.activeLayers(id)...))
	mw.refreshWornCharacter(id, p, everEquipped)
	// A nil weapon is a bare hand and clears the name.
	if char, ok := mw.chars[id]; ok {
		char.Weapon = ""
		if w != nil {
			char.Weapon = w.Name
		}
		mw.chars[id] = char
	}
	return true
}

// refreshWornCharacter re-derives a rearmed unit's panel character from the
// items he now wears, so a statistic an item raises or lowers reaches the
// sheet at the equip and not only at the next skill raise.
func (mw *mapWorld) refreshWornCharacter(id sim.EntityID, p invPartyGear, everEquipped bool) {
	e, ok := mw.entity(id)
	if !ok || e.ActorLoad.Source.Class != 0 {
		return
	}
	items, ok := mw.world.EquippedItems(id)
	if !ok {
		return
	}
	loadout, ok := mapload.ResolveItemLoadout(items, p.startWeapon, everEquipped, p.table)
	if !ok {
		return
	}
	loadout.RotationSpeed = mapload.RotationSpeedBase(p.hired, p.hiredRotationSpeed, p.class, p.table)
	mapload.ApplyItemEffects(p.table, &loadout, items, p.profile.Fighter, mw.activeLayers(id)...)
	mapload.ApplyModifierBlock(&loadout, e.NativeBasis)
	mapload.AddPositions(&loadout, mw.activeLayers(id), p.table)
	hero := mapload.PotionHero(p.hero, e.PotionStats)
	hero.Skill = e.TrainedSkills(mw.skillBonus[id])
	mw.projectDerivedCharacter(id, hero.RecomputeWithSkillXP(p.profile, loadout, e.SkillXP))
}

// liftedSkills returns the levels of a native actor with each slot that sits at
// the original clamp raised to its base plus bonus, and whether any rose.
func liftedSkills(levels, base, bonus [data.SkillSlots]int32, r sim.Rules) ([data.SkillSlots]int32, bool) {
	lifted := false
	for j := int32(data.SkillGeneral) + 1; j < data.SkillSlots; j++ {
		if levels[j] != data.SkillCap && levels[j] != r.SkillCap() {
			continue
		}
		if want := r.EffectiveSkill(base[j], bonus[j]); want > levels[j] {
			levels[j], lifted = want, true
		}
	}
	return levels, lifted
}

// settleSkillBonus records the bonus the entity's levels now include.
func (mw *mapWorld) settleSkillBonus(id sim.EntityID, bonus [data.SkillSlots]int32) {
	if mw.skillBonus == nil {
		mw.skillBonus = make(map[sim.EntityID][data.SkillSlots]int32)
	}
	mw.skillBonus[id] = bonus
}

func simDerivedBlock(d data.Derived, spellID uint16, source sim.WeaponSpellSource) sim.DerivedBlock {
	return mapload.DerivedBlock(d, spellID, source)
}

func creditedSlot(slot int32) int32 { return mapload.CreditedSlot(slot) }

func EquipTarget(c data.ItemCode, t *mapload.Table) (int, bool) {
	return mapload.EquipTarget(c, t)
}

// Rearm derives combat from the current owned items. An empty slot can use
// the starting weapon only before materialization. Source actors retain their
// own arithmetic; native actors receive the complete derived combat block.
func Rearm(w *sim.World, id sim.EntityID, h data.Hero, profile data.Profile, fallback *data.Weapon, everEquipped bool, t *mapload.Table, rotationBase int32) (*data.Weapon, bool) {
	return RearmWithLayers(w, id, h, profile, fallback, everEquipped, t, rotationBase, w.Positions(id), nil, nil)
}

// RearmWithLayers is Rearm for a character who also wears clothing layers; their
// defence and absorption join the loadout's sum.
func RearmWithLayers(w *sim.World, id sim.EntityID, h data.Hero, profile data.Profile, fallback *data.Weapon, everEquipped bool, t *mapload.Table, rotationBase int32, layers []sim.Position, previous *[sim.EquipSlots]sim.ItemInstance, on []sim.Position) (*data.Weapon, bool) {
	before, _ := w.Entity(id)
	weapon, ok := mapload.RearmWithLayers(w, id, h, profile, fallback, everEquipped, t, rotationBase, layers, mapload.InitialEquipment{Previous: previous, PreviousPositions: on})
	if ok && before.ActorLoad.Source.Class == 0 {
		reportOriginalProfileRetirement(w, before)
	}
	return weapon, ok
}

func applyRearmLoadout(w *sim.World, id sim.EntityID, h data.Hero, profile data.Profile,
	loadout data.Loadout, items [sim.EquipSlots]sim.ItemInstance, t *mapload.Table) (*data.Weapon, bool) {
	before, _ := w.Entity(id)
	weapon, ok := mapload.ApplyRearmLoadout(w, id, h, profile, loadout, items, t)
	if ok && before.ActorLoad.Source.Class == 0 {
		reportOriginalProfileRetirement(w, before)
	}
	return weapon, ok
}

// seedItemSpeed gives a native Human that has not rearmed the item part of its
// speed modifier the current loadout derives. A first-game SAV this engine
// writes carries the part and its LOAD stores it, so this stores nothing; an
// original SAV, an older one and a second-game LOAD derive it here, and the
// next rearm then carries the saved modifier, a cleared one included.
func (mw *mapWorld) seedItemSpeed(c characterDerive, e sim.Entity, items [sim.EquipSlots]sim.ItemInstance) {
	if !e.Humanoid {
		return
	}
	eq := mapload.EquipmentOf(items)
	everEquipped := c.member.WeaponMaterialized || mw.weaponFallbackSpent(eq)
	if sheet, ok := mw.deriveSheet(&c, e, c.member, items, items, mw.activeLayers(c.id), everEquipped); ok {
		mw.world.SeedItemSpeed(c.id, sheet.d.SpeedModifier)
	}
}
