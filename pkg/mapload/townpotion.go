package mapload

import (
	"fmt"
	"reflect"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// TownPotionMember uses the mission operation without advancing its clock.
func TownPotionMember(p PartyMember, item sim.ItemInstance, t *Table) (PartyMember, error) {
	next := clonePartyMember(p)
	stacks := sim.FoldItems(MemberCarriedItems(next, t))
	if next.Carry != nil && next.Carry.OrderedStacks != nil {
		stacks = append([]sim.ItemStack(nil), next.Carry.OrderedStacks...)
	}
	stacks = append(stacks, sim.StackItem(item, 1))
	if err := UpdatePartyLoadOrdered(p, &next, t, true, false, stacks); err != nil {
		return p, err
	}
	w, id, err := townActor(next, t)
	if err != nil {
		return p, err
	}
	held, _ := w.CarriedStacks(id)
	index := -1
	for i := len(held) - 1; i >= 0; i-- {
		if reflect.DeepEqual(held[i].Instance(), item) {
			index = i
			break
		}
	}
	if index < 0 {
		return p, fmt.Errorf("party: town potion not in the pack")
	}
	if !w.UseCarriedPotion(id, index) {
		return p, fmt.Errorf("party: town potion refused")
	}
	return townActorResult(p, next, t, w, id, true), nil
}

func townActor(p PartyMember, t *Table, mission ...ScriptCompiler) (*sim.World, sim.EntityID, error) {
	// The fallback drop cell lies in 30..99, so the blank map covers it.
	m, local := scratchMap(128, t)
	var w *sim.World
	var st Start
	var err error
	if len(mission) == 0 {
		w, st, err = StartMission(m, local, DifficultyNormal, []PartyMember{p})
	} else {
		// An empty program selects the mission's skill award profile.
		var s *sim.Script
		s, err = mission[0].build(nil, nil, nil)
		if err == nil {
			w, st, err = StartMissionScripted(m, local, DifficultyNormal, []PartyMember{p}, s)
		}
	}
	if err != nil || len(st.IDs) != 1 {
		return nil, 0, fmt.Errorf("party: town potion world: %v", err)
	}
	return w, st.IDs[0], nil
}

func townActorResult(p, next PartyMember, t *Table, w *sim.World, id sim.EntityID, potion bool) PartyMember {
	got := CarryParty([]PartyMember{next}, w, []sim.EntityID{id})[0]
	out := clonePartyMember(p)
	out.Hero, out.PotionEffect = got.Hero, got.PotionEffect
	// The use derives him and computes his kill value.
	user, _ := w.Entity(id)
	if potion {
		out.changeKept(func(k *KeptActor) {
			k.HealthMax, k.ManaMax = 0, 0
			if user.Humanoid {
				k.KillValue, k.KillValueHeld = user.XPValue, true
			}
		})
	} else if !HasSourceActor(out) {
		return got
	}
	if out.Carry != nil && got.Carry != nil {
		if out.Carry.NativeHistory != nil {
			out.Carry.NativeHistory = got.Carry.NativeHistory
		}
		if out.Carry.LiveLoad != nil && got.Carry.LiveLoad != nil && got.Carry.LiveLoad.Inventory.Source.Class == 2 {
			out.Carry.LiveLoad = got.Carry.LiveLoad
			s := got.Carry.LiveLoad.Inventory.Source
			if !potion {
				out.applyHumanValues(SourceHumanState(s, got.Carry.LiveLoad.Inventory.Accumulator))
			} else {
				out.keepTownPools(user.HP, user.MaxHP, user.Mana, user.MaxMana)
			}
			return out
		}
	}
	if potion {
		out.deriveTownPools(p, t, user.HP, user.Mana)
	}
	return out
}

// A retained Human takes his own modifiers into the same actor as a carried Human.
func (p *PartyMember) MaterializeHuman() {
	if HasSourceActor(*p) {
		return
	}
	h, ok := p.OriginalHumanState()
	if !ok {
		return
	}
	at := p.PackAt()
	load := sim.ActorLoadSnapshot{Inventory: sim.ActorLoad{Present: true, ContainerPresent: true}}
	if p.Carry.LiveLoad != nil {
		load = *p.Carry.LiveLoad
		load.SpeedModifier = 0
	}
	load.Inventory.Source.Class = 2
	p.Carry.LiveLoad = &load
	p.Carry.NativeHistory = nil
	p.StorePackAt(at)
	if p.Carry.OrderedStacks == nil {
		p.Carry.OrderedStacks = sim.FoldItems(MemberCarriedItems(*p, nil))
	}
	applyHumanLoad(p, h)
}

func ChangeTownActor(p PartyMember, t *Table, potion bool, change func(*sim.World, sim.EntityID) bool, mission ...ScriptCompiler) (PartyMember, error) {
	next := clonePartyMember(p)
	next.MaterializeHuman()
	if next.Saved != nil {
		next.Saved.Cell = Cell{}
	}
	w, id, err := townActor(next, t, mission...)
	if err != nil {
		return p, err
	}
	if !change(w, id) {
		return p, fmt.Errorf("party: actor refused change")
	}
	out := townActorResult(next, next, t, w, id, potion)
	if out.Saved != nil && p.Saved != nil {
		out.Saved.Cell = p.Saved.Cell
	}
	out.bindCurrentHuman()
	return out, ValidatePartyLoad(out)
}

func (p *PartyMember) bindCurrentHuman() {
	if HasSourceActor(*p) && p.OriginalHuman != nil {
		s := p.Carry.LiveLoad.Inventory
		p.OriginalHuman = BindOriginalHuman(*p, SourceHumanState(s.Source, s.Accumulator))
	}
}

func (p *PartyMember) ChangeTownPool(e sim.Entity, kind uint8, amount int32) bool {
	p.MaterializeHuman()
	if HasSourceActor(*p) {
		e.ActorLoad = p.Carry.LiveLoad.Inventory
	}
	if !e.ChangePool(kind, amount) {
		return false
	}
	if HasSourceActor(*p) {
		load := *p.Carry.LiveLoad
		load.Inventory = e.ActorLoad
		p.Carry.LiveLoad = &load
		p.bindCurrentHuman()
		if e.ActorLoad.Source.Class == 2 {
			p.mirrorPools(e.HP, e.MaxHP, e.Mana, e.MaxMana)
			return true
		}
	}

	p.keepTownPools(e.HP, e.MaxHP, e.Mana, e.MaxMana)
	return true
}

// Keep the current pools on a new native derive. A Human carries its own pairs.
func (p *PartyMember) KeepTownPools(t *Table, hp, mana int32) {
	if HasSourceActor(*p) {
		return
	}
	if _, ok := p.OriginalHumanState(); ok {
		return
	}
	p.dropKeptPools()
	d, health, magic := PartySpawnWithTable(*p, t)
	if d.HealthMax <= 0 {
		d.HealthMax = health
	}
	if d.ManaMax <= 0 {
		d.ManaMax = magic
	}
	e := sim.Entity{HP: hp, Mana: mana}
	e.SetDerivedPools(d.HealthMax, d.ManaMax)
	p.keepTownPools(e.HP, e.MaxHP, e.Mana, e.MaxMana)
}

// A larger maximum leaves the pool where it was (TOWN-1014).
func (p *PartyMember) deriveTownPools(before PartyMember, t *Table, hp, mana int32) {
	_, oldHP, oldMana := PartySpawnWithTable(before, t)
	_, maxHP, maxMana := PartySpawnWithTable(*p, t)
	if s := before.Saved; s != nil {
		if maxHP == oldHP {
			maxHP = s.MaxHP
		}
		if maxMana == oldMana {
			maxMana = s.MaxMana
		}
	}
	p.keepTownPools(min(hp, maxHP), maxHP, min(mana, maxMana), maxMana)
}

func (p *PartyMember) keepTownPools(hp, maxHP, mana, maxMana int32) {
	var s Saved
	if p.Saved != nil {
		s = *p.Saved
	} else {
		if hp == maxHP && mana == maxMana {
			return
		}
		d := data.UnitDefaults()
		s.HealthRegenPeriod, s.ManaRegenPeriod = d.HealthRegenPeriod, d.ManaRegenPeriod
	}
	s.HP, s.MaxHP, s.Mana, s.MaxMana = hp, maxHP, mana, maxMana
	p.Saved = &s
}
