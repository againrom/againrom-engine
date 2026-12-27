package mapload

import (
	"encoding/binary"
	"reflect"

	"againrom/pkg/sim"
)

// NativeCarryHistory distinguishes an observed absence from an unobserved
// constructor input. Its bytes and availability belong to the last live actor.
type NativeCarryHistory struct {
	Basis sim.NativeActorBasis
	Class sim.NativeClass
}

func CaptureNativeCarryHistory(e sim.Entity) *NativeCarryHistory {
	if e.ActorLoad.Source.Class != 0 {
		return nil
	}
	return &NativeCarryHistory{Basis: e.NativeBasis, Class: e.NativeClass}
}

func carriedNativeHistory(p PartyMember, basis *sim.NativeActorBasis, class *sim.NativeClass) {
	if p.Carry != nil && p.Carry.NativeHistory != nil {
		*basis = p.Carry.NativeHistory.Basis
		*class = p.Carry.NativeHistory.Class
	}
}

func updateNativePartyHistory(before PartyMember, p *PartyMember, t *Table, derive bool) {
	if before.Carry == nil || before.Carry.NativeHistory == nil || p.Carry == nil {
		return
	}
	history := *before.Carry.NativeHistory
	if p.Carry.NativeHistory != nil {
		history = *p.Carry.NativeHistory
	}
	old, next := MemberItemEquipment(before, t), MemberItemEquipment(*p, t)
	d, _, _ := PartyDisplayWithTable(before, t)
	// A replacement lands before the item it displaces from the opposite hand.
	extra := sim.PositionSlots(before.Positions, p.Positions)
	for _, removals := range []bool{false, true} {
		for slot, item := range sim.Worn(&next, extra...) {
			var was sim.ItemInstance
			if slot < sim.EquipSlots {
				was = old[slot]
			} else {
				was = sim.Positioned(before.Positions, slot+1)
			}
			if reflect.DeepEqual(was, item) || item.Empty() != removals {
				continue
			}
			history.Basis = sim.UpdateNativeEquipmentChangeBasis(history.Basis, SourceConstructedItem(was, t), SourceConstructedItem(item, t), d.Skill[0], true, history.Class, buildRules(t))
		}
	}
	if derive {
		d, _, _ := PartyDisplayWithTable(*p, t)
		if p.Hero.Body != before.Hero.Body {
			history.Basis = history.Basis.WithBody(d.Body)
		}
		if history.Basis.BasePresent {
			for slot := 1; slot < len(p.Hero.Skill); slot++ {
				at := 2 + 2*slot
				binary.LittleEndian.PutUint16(history.Basis.Base[at:], uint16(p.Hero.Skill[slot]))
				history.Basis.BaseKnown |= uint32(3) << at
			}
		}
		if history.Basis.ModifierPresent {
			history.Basis = history.Basis.WithModifierWord(10, d.HealthRegeneration).WithModifierWord(14, d.ManaRegeneration)
		}
	}
	p.Carry.NativeHistory = &history
}
