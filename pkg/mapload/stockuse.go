package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// StockUse is a game's rule for an owned item whose word marks it for use; an
// item the rule does not admit goes to the bag. The zero value is the first
// game's: a person wears any piece, a creature none.
type StockUse struct {
	// Suited: a person wears only what suits his class (R2-ENGINE-2155).
	Suited bool
	// CreatureShield: a creature wears a shield and uses nothing else
	// (R2-ENGINE-4569). One whose own weapon takes both hands keeps the
	// shield in its bag (DIV-4208).
	CreatureShield bool
}

func (t *Table) stockUse() StockUse {
	if t == nil {
		return StockUse{}
	}
	return t.StockUse
}

// admits is the slot and use of a marked item on unit e; slot and displace
// are the item's own.
func (u StockUse) admits(e sim.Entity, mage bool, item sim.ItemInstance, slot, displace int, marked bool, t *Table) (int, bool) {
	switch {
	case !marked:
		return slot, false
	case !e.Humanoid && u.CreatureShield:
		return slot, slot == cellShield+1 && displace == 0
	case !e.Humanoid:
		return 0, true
	case u.Suited && slot > 0:
		allowed, _ := data.AllowsItem(data.ItemCode(item.Code), mage, t.Weapons, t.Shields, t.Armors)
		return slot, allowed
	}
	return slot, true
}

// wornArmour is the defence and absorption worn pieces add to the unit that
// wears them, whatever its class (ITEM-ARMFOLD-033, R2-ENGINE-4569).
func wornArmour(worn [sim.EquipSlots]sim.ItemInstance, t *Table) data.EquipMod {
	return data.FoldWear(equipmentFromSlots(itemEquipmentCodes(worn)), t.Shapes, t.Materials, t.Shields, t.Armors)
}
