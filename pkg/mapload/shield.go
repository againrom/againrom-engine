package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// WeaponAllowsShield reports whether a worn weapon leaves the second hand
// free for a shield: its Hands cell is not 2 (every bow and crossbow), in
// both games (ITEM-309, R2-ENGINE-2973). An incomplete synthetic table allows
// it; a complete table refuses an unresolved code.
func WeaponAllowsShield(code data.ItemCode, t *Table) bool {
	if t == nil || t.Shapes == nil || t.Materials == nil || t.Weapons == nil {
		return true
	}
	w, err := data.WeaponFromCode(code, t.Shapes, t.Materials, t.Weapons)
	if err != nil {
		return false
	}
	hands, ok := weaponHands(&w, t)
	return ok && sim.HandsLeaveShieldFree(hands)
}

// TwoHanded reports that an item worn in slot takes both hands.
func TwoHanded(slot int, code data.ItemCode, t *Table) bool {
	return slot == 1 && !WeaponAllowsShield(code, t)
}

func EquipmentDisplacement(slot int, code data.ItemCode, worn [sim.EquipSlots]sim.ItemInstance, t *Table) int {
	if slot == 1 && !worn[1].Empty() && !WeaponAllowsShield(code, t) {
		return 2
	}
	if slot == 2 && !worn[0].Empty() && !WeaponAllowsShield(CodeOf(worn[0]), t) {
		return 1
	}
	return 0
}

// NormalizeShieldLoadout moves a slot-2 shield that shares the hands with a
// weapon leaving no free hand to the same owner's unbounded container. A shield
// worn alone is valid. The complete instance is retained. It returns whether
// either collection changed.
func NormalizeShieldLoadout(worn *[sim.EquipSlots]sim.ItemInstance, carried *[]sim.ItemInstance, t *Table) bool {
	if worn == nil || carried == nil || worn[1].Empty() || worn[0].Empty() ||
		WeaponAllowsShield(CodeOf(worn[0]), t) {
		return false
	}
	*carried = append(*carried, worn[1].Clone())
	worn[1] = sim.ItemInstance{}
	return true
}

// NormalizePartyShieldLoadouts owns and normalizes a party at a construction
// or restore boundary. Returned members share no item slice with the input.
func NormalizePartyShieldLoadouts(party []PartyMember, t *Table) []PartyMember {
	out := OwnParty(party)
	for i := range out {
		NormalizePartyShieldLoadout(&out[i], t)
	}
	return out
}

// NormalizePartyShieldLoadout applies the invariant to one already-owned
// member record.
func NormalizePartyShieldLoadout(member *PartyMember, t *Table) bool {
	if member == nil {
		return false
	}
	equipped := MemberItemEquipment(*member, t)
	carried := MemberCarriedItems(*member, t)
	if !NormalizeShieldLoadout(&equipped, &carried, t) {
		return false
	}
	writePartyStock(member, equipped, carried)
	return true
}

func writePartyStock(member *PartyMember, equipped [sim.EquipSlots]sim.ItemInstance, carried []sim.ItemInstance) {
	if member == nil {
		return
	}
	var wornCodes [sim.EquipSlots]uint16
	for i := range sim.Worn(&equipped) {
		wornCodes[i] = equipped[i].Code
	}
	carriedItems := cloneItemInstances(carried)
	carriedCodes := make([]uint16, len(carriedItems))
	for i := range carriedItems {
		carriedCodes[i] = carriedItems[i].Code
	}
	if member.Carry != nil {
		member.Carry.EquippedItems = cloneItemEquipment(equipped)
		member.Carry.Equipped = wornCodes
		member.Carry.ItemInstances = carriedItems
		member.Carry.Items = carriedCodes
		return
	}
	member.WornItems = cloneItemEquipment(equipped)
	member.Worn = wornCodes
	member.CarriedItems = carriedItems
	member.Carried = carriedCodes
}
