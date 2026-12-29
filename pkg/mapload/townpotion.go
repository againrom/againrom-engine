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
	// The fallback drop cell lies in 30..99, so the blank map covers it.
	m, local := scratchMap(128, t)
	w, st, err := StartMission(m, local, DifficultyNormal, []PartyMember{next})
	if err != nil || len(st.IDs) != 1 {
		return p, fmt.Errorf("party: town potion world: %v", err)
	}
	held, _ := w.CarriedStacks(st.IDs[0])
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
	if !w.UseCarriedPotion(st.IDs[0], index) {
		return p, fmt.Errorf("party: town potion refused")
	}
	got := CarryParty([]PartyMember{next}, w, st.IDs)[0]
	out := clonePartyMember(p)
	out.Hero, out.PotionEffect = got.Hero, got.PotionEffect
	// The use derives him and computes his kill value.
	user, _ := w.Entity(st.IDs[0])
	out.changeKept(func(k *KeptActor) {
		k.HealthMax, k.ManaMax = 0, 0
		if user.Humanoid {
			k.KillValue, k.KillValueHeld = user.XPValue, true
		}
	})
	if out.Carry != nil && got.Carry != nil {
		if out.Carry.NativeHistory != nil {
			out.Carry.NativeHistory = got.Carry.NativeHistory
		}
		if out.Carry.LiveLoad != nil && got.Carry.LiveLoad != nil && got.Carry.LiveLoad.Inventory.Source.Class == 2 {
			out.Carry.LiveLoad = got.Carry.LiveLoad
			out.keepTownPools(user.HP, user.MaxHP, user.Mana, user.MaxMana)
			return out, nil
		}
	}
	out.deriveTownPools(p, t, user.HP, user.Mana)
	return out, nil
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
