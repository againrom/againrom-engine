package game

import (
	"encoding/binary"
	"encoding/json"
	"fmt"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

type currentCityPartyPolicy struct {
	ClassWire          uint16
	Class              int32
	SuppressCorpseLoot bool
	BookMode           uint8
	LegacyBookWire     *[32]byte `json:",omitempty"`
	ExtraSpells        uint32
	OrderedStacks      bool
	Load               *currentCityLoadPolicy     `json:",omitempty"`
	Potion             *sim.ActiveEffect          `json:",omitempty"`
	NativeHistory      *currentPartyNativeHistory `json:",omitempty"`
	Numbers            []sim.ActorNumericResidue  `json:",omitempty"`
	// KillValueKept says the record's T1C is the member's kill value. An
	// older SAVE wrote other bytes there, and his experience gives the value.
	KillValueKept bool `json:",omitempty"`
	// Command is the second game's command block the member's mission left.
	Command []byte `json:",omitempty"`
	// VictimKinds is the member's list of the kinds he killed last (DIV-4840).
	VictimKinds []sim.VictimKindCount `json:",omitempty"`
}

type currentCityLoadPolicy struct {
	SourceClass             uint8
	EquipmentRuntimePresent bool
	MovementPresent         bool
	SpeedWire               int16
	SpeedLift               int64
}

type currentPartyHoldingLocation struct {
	Slot      uint8
	Inventory uint32
}

func projectCurrentCityParty(doc *sav.DocumentData, party []mapload.PartyMember, actors []archiveIndex, a *currentActionData, table *mapload.Table) error {
	if len(party) != len(actors) {
		return fmt.Errorf("current city party lacks complete bindings")
	}
	records, err := sav.ReadDocumentCharacters(*doc, actors)
	if err != nil {
		return err
	}
	for i, member := range party {
		c := records[i]
		p, err := captureOrdinaryPartyMember(sim.EntityID(i), member, c, table)
		if err != nil {
			return err
		}
		a.Party = append(a.Party, p)
		a.Bindings = append(a.Bindings, currentActionBinding{ID: p.Entity, Object: actors[i]})
	}
	markWideItems(doc.Objects, a.Ownership, table)
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return sav.SetNativeActions(&doc.State, b)
}

func captureOrdinaryPartyMember(id sim.EntityID, member mapload.PartyMember, c sav.DocumentCharacter, table *mapload.Table) (currentPartyMember, error) {
	p := captureCurrentParty(id, member)
	p.ordinary = &c
	// The records hold his pack by cells, and a LOAD reads it so.
	p.HandSets = memberHandSets(member, stackedUnits(cityMemberStacks(member, table)))
	p.Policy = capturePartyPolicy(member, c, table)
	p.City = &currentCityPartyPolicy{ClassWire: c.Character.Basis.Human.TypeID, Class: member.Class,
		SuppressCorpseLoot: member.SuppressCorpseLoot, BookMode: uint8(member.Book.State),
		ExtraSpells: member.KnownSpells & ^uint32(0x1ffffffe), Potion: member.PotionEffect, KillValueKept: true}
	if member.Kept != nil {
		p.City.Command, p.City.VictimKinds = member.Kept.Command, member.Kept.VictimKinds
	}
	if member.Book.State == sim.BookLegacy {
		anchor := sim.BookValueAnchor(importedSpellbook(c.Character.HasSpellbook, c.Character.Spells), c.Character.KnownSpells())
		p.City.LegacyBookWire = &anchor
	}
	native := true
	if _, ok := member.OriginalHumanState(); ok {
		native = false
	}
	if member.Carry != nil {
		p.City.OrderedStacks = member.Carry.OrderedStacks != nil
		if load := member.Carry.LiveLoad; load != nil {
			native = load.Inventory.Source.Class != 2
			p.City.Load = &currentCityLoadPolicy{SourceClass: load.Inventory.Source.Class,
				EquipmentRuntimePresent: load.Inventory.Source.EquipmentRuntimePresent, MovementPresent: load.Movement.Present,
				SpeedWire: c.Character.LoadState.Speed, SpeedLift: int64(load.Speed) - int64(c.Character.LoadState.Speed)}
		}
	}
	var err error
	p.City.NativeHistory, err = capturePartyNativeHistory(member)
	if err != nil {
		return currentPartyMember{}, err
	}
	p.Base, err = capturePartyBase(member.Hero, c.Character, native, [4]int32{})
	if err != nil {
		return currentPartyMember{}, err
	}
	p.City.Numbers, err = memberNumbers(member, c.Character.Class == "Unit", table)
	if err != nil {
		return currentPartyMember{}, err
	}
	p.Weapon = captureNamedPartyWeapon(member, cityMemberEquipment(member, table)[0])
	if member.OriginalHuman != nil {
		p.Human = &currentPartyHuman{Retired: member.OriginalHuman.Retired}
	}
	if c.Character.Class != "Unit" {
		p.Name = nil
	}
	p.Member, p.WeaponName, p.OriginalWeaponName = nil, nil, nil
	return p, nil
}

func restoreCurrentCityParty(doc *sav.DocumentData, a *currentActionData, table *mapload.Table, topology ...**cityObjectTopology) ([]mapload.PartyMember, []sav.Character, bool, error) {
	if a == nil || a.Party == nil {
		return nil, nil, false, nil
	}
	if doc == nil || doc.World != nil || len(doc.Objects) > sav.MaxArchiveIndex || len(a.Party) > len(doc.Objects) || len(a.Party) == 0 || len(a.Roster) != 0 {
		return nil, nil, false, fmt.Errorf("invalid current city member population")
	}
	if err := bindCurrentPartyRecords(a, doc); err != nil {
		return nil, nil, false, err
	}
	var actors []cityActorObjectBinding
	for _, member := range a.Party {
		for _, binding := range a.Bindings {
			if !binding.Structure && !binding.Missing && binding.ID == member.Entity {
				actors = append(actors, cityActorObjectBinding{Object: binding.Object, PartyID: string(member.ID)})
			}
		}
	}
	var graph *cityObjectTopology
	// A town file states the city's objects only where the town held them.
	if a.Town == nil || a.Inventory != nil {
		var err error
		if graph, err = captureCurrentCityTopology(doc, a, actors); err != nil {
			return nil, nil, false, err
		}
	}
	items := map[archiveIndex]sim.ItemStack{}
	for _, row := range a.Ownership {
		if row.Object == 0 || row.Kind != 1 || row.Item != nil || row.Effect != nil || row.Spell != nil || row.Sack != nil {
			return nil, nil, false, fmt.Errorf("current city item has no ordinary binding")
		}
		if _, duplicate := items[row.Object]; duplicate {
			return nil, nil, false, fmt.Errorf("current city item repeats its binding")
		}
		item, err := readCurrentItem(doc, row, table)
		if err != nil {
			return nil, nil, false, err
		}
		items[row.Object] = item.Value
	}
	var party []mapload.PartyMember
	var chars []sav.Character
	seen := map[string]bool{}
	for _, p := range a.Party {
		if p.Member != nil || p.Policy == nil || p.Base == nil || p.City == nil || p.ordinary == nil || p.City.BookMode > uint8(sim.BookNativeAbsent) {
			return nil, nil, false, fmt.Errorf("incomplete current city member policy")
		}
		state, err := currentCityPartyState(doc, a, p, items, table)
		if err != nil {
			return nil, nil, false, err
		}
		member, err := p.restoreFromState(state, table)
		if err != nil {
			return nil, nil, false, err
		}
		if member.ID == "" || seen[member.ID] {
			return nil, nil, false, fmt.Errorf("current city member has absent or repeated identity")
		}
		seen[member.ID] = true
		if !p.City.KillValueKept {
			var xp [data.SkillSlots]int32
			for i := range xp {
				xp[i] = int32(p.ordinary.Character.SkillXP[i])
			}
			p.ordinary.Character.Town.Fields["T1C"] = binary.LittleEndian.AppendUint32(nil, uint32(sim.HumanExperienceValue(xp)))
		}
		if len(p.City.Command) != 0 {
			p.ordinary.Character.Town.Command = p.City.Command
		}
		if len(p.City.VictimKinds) != 0 {
			member.Kept = &mapload.KeptActor{VictimKinds: p.City.VictimKinds}
		}
		party, chars = append(party, member), append(chars, p.ordinary.Character)
	}
	if len(topology) != 0 && topology[0] != nil {
		*topology[0] = graph
	}
	return party, chars, true, nil
}

func currentCityPartyState(doc *sav.DocumentData, a *currentActionData, p currentPartyMember, items map[archiveIndex]sim.ItemStack, table *mapload.Table) (*currentPartyState, error) {
	var actor archiveIndex
	for _, binding := range a.Bindings {
		if !binding.Structure && binding.ID == p.Entity && !binding.Missing {
			actor = binding.Object
		}
	}
	state, err := currentOrdinaryPartyState(doc, actor, p, p.City, items, table)
	if err == nil && state.Potion == nil {
		state.Potion = townPotionRecord(doc, actor, table)
	}
	return state, err
}

func currentOrdinaryPartyState(doc *sav.DocumentData, actor archiveIndex, p currentPartyMember, policy *currentCityPartyPolicy, items map[archiveIndex]sim.ItemStack, table *mapload.Table, locations ...[]currentPartyHoldingLocation) (*currentPartyState, error) {
	if p.ordinary == nil || p.Base == nil || policy == nil || policy.BookMode > uint8(sim.BookNativeAbsent) {
		return nil, fmt.Errorf("incomplete ordinary party state")
	}
	c := p.ordinary.Character
	state := &currentPartyState{Class: int32(c.Basis.Human.TypeID), SuppressCorpseLoot: policy.SuppressCorpseLoot,
		KnownSpells: c.KnownSpells(), Book: importedSpellbook(c.HasSpellbook, c.Spells),
		Native: p.Base.Native, Saved: restoredSaved(c, &RestoredParty{}), Potion: policy.Potion}
	// Templates lift the unsigned word separately.
	if p.City != nil && c.Class != "Unit" {
		state.Saved.Mana = int32(int16(c.Stat(sav.StatMana)))
	}
	if policy.ClassWire == c.Basis.Human.TypeID {
		state.Class = policy.Class
	}
	var err error
	state.Book, state.KnownSpells, err = sim.RestoreBookMode(state.Book, state.KnownSpells, sim.BookState(policy.BookMode), policy.LegacyBookWire, policy.ExtraSpells)
	if err != nil {
		return nil, err
	}
	for i, xp := range c.SkillXP {
		state.SkillXP[i] = int32(xp)
	}
	if policy.Load != nil {
		state.Load = originalActorLoad(c.LoadState, int32(c.LoadState.Speed))
		if state.Load == nil || policy.Load.SourceClass > 2 {
			return nil, fmt.Errorf("invalid current city load policy")
		}
		if policy.Load.SourceClass != 0 {
			state.Load.Inventory.Source = originalActorBasis(c.Basis, table)
			for _, x := range policy.Numbers {
				if err := state.Load.Inventory.Source.RestoreNumber(x); err != nil {
					return nil, err
				}
			}
			state.Load.Capacity = state.Load.Inventory.Source.Number(sim.NumberCapacity)
			if policy.Load.SourceClass != state.Load.Inventory.Source.Class {
				return nil, fmt.Errorf("current city load class differs from ordinary actor")
			}
			state.Load.Inventory.Source.EquipmentRuntimePresent = policy.Load.EquipmentRuntimePresent
		}
		if policy.Load.SpeedLift < -1<<31-int64(policy.Load.SpeedWire) || policy.Load.SpeedLift > 1<<31-1-int64(policy.Load.SpeedWire) {
			return nil, fmt.Errorf("current city speed operand exceeds native width")
		}
		if policy.Load.SpeedWire == c.LoadState.Speed {
			state.Load.Speed = int32(int64(c.LoadState.Speed) + policy.Load.SpeedLift)
		}
		if policy.Load.MovementPresent {
			state.Load.Movement.NativeSpeed = state.Load.Speed
		} else {
			state.Load.Movement = sim.HumanMovement{}
		}
	}
	if len(policy.Numbers) != 0 {
		basis := originalActorBasis(c.Basis, table)
		for _, x := range policy.Numbers {
			if err := basis.RestoreNumber(x); err != nil {
				return nil, err
			}
		}
		for n, pool := range map[sim.SourceNumber]*int32{sim.NumberHealth: &state.Saved.HP, sim.NumberHealthMax: &state.Saved.MaxHP,
			sim.NumberMana: &state.Saved.Mana, sim.NumberManaMax: &state.Saved.MaxMana} {
			if basis.Wide[n] != 0 {
				*pool = basis.Number(n)
			}
		}
		if load := state.Load; load != nil {
			if basis.Wide[sim.NumberOwnWeight] != 0 {
				load.Inventory.OwnWeight = basis.Number(sim.NumberOwnWeight)
			}
			if basis.Wide[sim.NumberLoad] != 0 {
				load.Load = basis.Number(sim.NumberLoad)
				if load.Movement.Present {
					load.Movement.Load = load.Load
				}
			}
		}
	}
	if actor == 0 || int(actor) > len(doc.Objects) {
		return nil, fmt.Errorf("current city member lost ordinary actor")
	}
	r := &doc.Objects[actor-1]
	source := uint8(0)
	if state.Load != nil {
		source = state.Load.Inventory.Source.Class
	}
	state.NativeHistory, err = policy.NativeHistory.restore(r, source, c.Basis.Human.Fighter)
	if err != nil {
		return nil, err
	}
	item := func(ref archiveIndex) (sim.ItemStack, error) {
		if ref == 0 {
			return sim.ItemStack{}, nil
		}
		if v, ok := items[ref]; ok {
			return v.Clone(), nil
		}
		return sim.ItemStack{}, fmt.Errorf("current city holding lacks bound item %d", ref)
	}
	equipment, _ := readSavEquipment(r, cityPartyEquipment, savedObjectRefsGetter(r))
	for slot := range sim.Worn(&state.Equipment) {
		if !equipment.Located[slot] {
			continue
		}
		v, err := item(equipment.Refs[slot])
		if err != nil {
			return nil, err
		}
		state.Equipment[slot] = v.Instance()
	}
	refs, _ := savedObjectRefs(r, "Inventory")
	equipped := map[uint32]bool{}
	if len(locations) != 0 {
		seen := map[uint8]bool{}
		for _, location := range locations[0] {
			if r.Class != "Unit" || location.Slot < 2 || int(location.Slot) >= sim.EquipSlots || uint64(location.Inventory) >= uint64(len(refs)) || seen[location.Slot] || equipped[location.Inventory] {
				return nil, fmt.Errorf("invalid current Unit equipment location")
			}
			seen[location.Slot], equipped[location.Inventory] = true, true
			v, err := item(refs[location.Inventory])
			if err != nil || v.Count != 1 {
				return nil, fmt.Errorf("invalid current Unit equipment item: %v", err)
			}
			state.Equipment[location.Slot] = v.Instance()
		}
	}
	if policy.OrderedStacks || p.City != nil {
		state.Stacks = make([]sim.ItemStack, 0, len(refs))
	}
	var effects uint64
	for ordinal, ref := range refs {
		if equipped[uint32(ordinal)] {
			continue
		}
		v, err := item(ref)
		if err != nil {
			return nil, err
		}
		effects += uint64(v.Count) * uint64(len(v.Effects))
		if uint64(len(state.Items))+uint64(v.Count) > sim.MaxOriginalHoldingValues || effects > sav.MaxSaveData/8 {
			return nil, fmt.Errorf("current city pack exceeds native item bound")
		}
		for count := v.Count; count > 0; count-- {
			state.Items = append(state.Items, v.Instance())
		}
		if state.Stacks != nil {
			state.Stacks = append(state.Stacks, v)
		}
	}
	if !policy.OrderedStacks && state.Stacks != nil && !needsPackRecords(state.Items, len(state.Stacks)) {
		state.Stacks = nil
	}
	return state, nil
}

func needsPackRecords(items []sim.ItemInstance, records int) bool {
	return len(items) > records && len(sim.FoldItems(items)) != records
}

func townPotionRecord(doc *sav.DocumentData, actor archiveIndex, table *mapload.Table) *sim.ActiveEffect {
	if actor == 0 || int(actor) > len(doc.Objects) {
		return nil
	}
	refs, _ := savedObjectRefs(&doc.Objects[actor-1], "Effects")
	for _, ref := range refs {
		if ref == 0 || int(ref) > len(doc.Objects) {
			continue
		}
		value, err := savedEffectRecord(&doc.Objects[ref-1])
		if err != nil || value.E0C != 0 {
			continue
		}
		effect, err := originalActorEffect(mapload.SpellGameOf(table), value, 0)
		if err == nil && effect.Remaining > 0 {
			return &effect
		}
	}
	return nil
}
