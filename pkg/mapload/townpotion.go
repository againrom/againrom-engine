package mapload

import (
	"fmt"
	"reflect"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// TownPotionMember is the member after an attribute potion is drunk in the
// town (DIV-1691). It holds no gain rule of its own: the mission's own
// carried-potion use runs on a one-member world and CarryParty reads the
// attributes back, so the cap, the stored form and a source-backed member's
// arithmetic are the mission's. The pack of the returned member is the
// caller's; only the attributes and, for a source-backed member, its source
// state and pools are taken from the carried result.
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
	const side = 128
	m := &alm.Map{Width: side, Height: side, Tiles: make([]uint16, side*side), Overlay: make([]uint8, side*side)}
	w, st, err := StartMission(m, t, DifficultyNormal, []PartyMember{next})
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
	out.Hero = got.Hero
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
			if out.Saved != nil {
				s := got.Carry.LiveLoad.Inventory.Source
				out.Saved.HP, out.Saved.MaxHP = s.Number(sim.NumberHealth), s.Number(sim.NumberHealthMax)
				out.Saved.Mana, out.Saved.MaxMana = s.Number(sim.NumberMana), s.Number(sim.NumberManaMax)
			}
		}
	}
	return out, nil
}
