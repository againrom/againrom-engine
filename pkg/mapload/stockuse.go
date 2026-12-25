package mapload

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// StockUse is a game's rule for an owned item whose word marks it for use; an
// item the rule does not admit goes to the bag. The zero value is the first
// game's: a person wears any piece and a creature a shield (ITEM-364).
type StockUse struct {
	// Suited: a person wears only what suits his class (R2-ENGINE-2155).
	Suited bool
	// CreatureShieldOnly: a creature uses nothing but a shield; any other
	// marked item goes to its bag (R2-ENGINE-4569).
	CreatureShieldOnly bool
}

func (t *Table) stockUse() StockUse {
	if t == nil {
		return StockUse{}
	}
	return t.StockUse
}

// suits reports whether a person of a class, mage or not, may wear item; a
// piece whose row cannot be read is not refused.
func (u StockUse) suits(mage bool, item sim.ItemInstance, t *Table) bool {
	if !u.Suited {
		return true
	}
	allowed, _ := data.AllowsItem(CodeOf(item), mage, t.Weapons, t.Shields, t.Armors)
	return allowed
}

// rowWearer is who puts on a row's cells. A person wears what suits his class
// (R2-ENGINE-7423); a creature, and a member a mod dresses, any piece.
type rowWearer uint8

const (
	anyWearer rowWearer = iota
	fighterWearer
	mageWearer
)

func personWearer(mage bool) rowWearer {
	if mage {
		return mageWearer
	}
	return fighterWearer
}

func (r rowWearer) wears(item sim.ItemInstance, t *Table) bool {
	return r == anyWearer || t.stockUse().suits(r == mageWearer, item, t)
}

// admits is the slot and use of a marked item on unit e; slot is the item's
// own.
func (u StockUse) admits(e sim.Entity, mage bool, item sim.ItemInstance, slot int, marked bool, t *Table) (int, bool) {
	switch {
	case !marked:
		return slot, false
	case !e.Humanoid && slot == cellShield+1:
		return slot, true
	case !e.Humanoid:
		return 0, !u.CreatureShieldOnly
	case slot > 0:
		return slot, u.suits(mage, item, t)
	}
	return slot, true
}

// WearArmour answers a change of worn armour or shield that derives nobody
// anew: neither piece holds an effect, the weapon stays and the whole load
// quotient does not move with either piece. The pieces' defence and
// absorption join the wearer's own numbers, so what a map authored on a
// placed person lasts (UNIT-351, ITEM-ARMFOLD-033). It reports false, and
// writes nothing, for every change that derives.
func WearArmour(w *sim.World, id sim.EntityID, previous, items [sim.EquipSlots]sim.ItemInstance, t *Table) bool {
	e, ok := w.Entity(id)
	if !ok || t == nil || !e.Humanoid || !e.Alive() || e.ActorLoad.Source.Class != 0 ||
		e.CurrentProfileBasis != sim.ProfileNative {
		return false
	}
	changed, plain := plainArmourChange(previous, items)
	if !plain || w.LoadStepsWith(id, changed...) {
		return false
	}
	before, after := wornArmour(previous, t), wornArmour(items, t)
	w.AddArmourBlock(id, after.Defence-before.Defence, after.Absorption-before.Absorption)
	return true
}

// plainArmourChange is the pieces a change of worn armour or shield takes off
// and puts on. It is false when the weapon or a piece with an effect changes,
// which derives (HERO-251), and when nothing does.
func plainArmourChange(previous, items [sim.EquipSlots]sim.ItemInstance) ([]sim.ItemInstance, bool) {
	if !ItemRecipeEqual(previous[cellWeapon], items[cellWeapon]) {
		return nil, false
	}
	var changed []sim.ItemInstance
	for slot := range items {
		if ItemRecipeEqual(previous[slot], items[slot]) {
			continue
		}
		if len(previous[slot].Effects)+len(items[slot].Effects) != 0 {
			return nil, false
		}
		changed = append(changed, previous[slot], items[slot])
	}
	return changed, len(changed) != 0
}

// WearDerives reports a change of worn items that derives their wearer: the
// weapon or a piece with an effect (HERO-251, R2-ENGINE-2719).
func WearDerives(before, after [sim.EquipSlots]sim.ItemInstance) bool {
	_, plain := plainArmourChange(before, after)
	return !plain && !slices.EqualFunc(before[:], after[:], ItemRecipeEqual)
}

// wornArmour is the defence and absorption worn pieces add to the unit that
// wears them, whatever its class (ITEM-ARMFOLD-033, R2-ENGINE-4569).
func wornArmour(worn [sim.EquipSlots]sim.ItemInstance, t *Table) data.EquipMod {
	return data.FoldWear(EquipmentOf(worn), t.Shapes, t.Materials, t.Shields, t.Armors)
}
