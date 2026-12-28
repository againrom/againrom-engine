package sim

import "againrom/pkg/rules"

// UnitRule is a row of the item identity rule: the fields a crossing of an
// item between a shop, a bag, a party pack, the city holdings or a saved
// form compares to call two items one unit. SameUnit answers every row.
type UnitRule uint8

const (
	// UnitStack keeps the whole persisted cell: saved object, code, kind,
	// price, count, weight, equipment operands, effects and native record.
	// Two instances compare as cells of one unit each.
	UnitStack UnitRule = iota + 1
	// UnitDeal keeps the kind and the item (ItemEqual); the saved object and
	// the price are left out.
	UnitDeal
	// UnitItem keeps the item alone (ItemEqual): the saved object, and the
	// price and kind outside a potion, are left out. A shelf compares
	// without price (DIV-322).
	UnitItem
	// UnitPriced keeps the item and its price; the saved object is left out.
	UnitPriced
	// UnitPricedObject keeps the saved object, the price and the item.
	// Distinct saved objects stay apart even when all their values agree.
	UnitPricedObject
	// UnitObject keeps the saved object alone.
	UnitObject
	// UnitMerge is a new container merge: items that stack join by code
	// (ITEM-MERGE-129), but only where the ordered effects agree, and of two
	// potions the stored price (DIV-369); a price of 0 is unstated and agrees
	// with any. Others compare as before (DIV-1473).
	UnitMerge
	// UnitMergeScrolls is UnitMerge where a scroll stacks by code as a potion
	// does, whatever its price and spell power (R2-ENGINE-402).
	UnitMergeScrolls
	// UnitLoaded is a restored container: price and saved fields are compared.
	UnitLoaded
	// UnitWorn keeps the item across worn changes, a Weapon's owned Spell
	// left out: TakeOffWorn deletes it and WearWorn builds it again, so the
	// Weapon taken off is the one worn before.
	UnitWorn
	// UnitForm keeps the fields a mission form carries: code, kind, price
	// and effects in order. Weight, equipment operands, saved object and
	// native record are left out.
	UnitForm
)

// MergeUnit is the container merge row of game's stackable types: type 3 in
// the first (ITEM-STACK-003), types 3 and 4 in the second (R2-ENGINE-5020).
func MergeUnit(game rules.SpellGame) UnitRule {
	if game == rules.SpellGameSecond {
		return UnitMergeScrolls
	}
	return UnitMerge
}

// ItemUnit is a value a crossing compares: one instance or one stack cell.
type ItemUnit interface{ ItemInstance | ItemStack }

// SameUnit reports whether a and b are one item unit under rule.
func SameUnit[T ItemUnit](a, b T, rule UnitRule) bool {
	x, y := unitCell(a), unitCell(b)
	switch rule {
	case UnitStack:
		return StackStateEqual(x, y)
	case UnitObject:
		return x.ObjectID == y.ObjectID
	case UnitForm:
		return x.Code == y.Code && x.Own == y.Own && x.Kind == y.Kind && x.Price == y.Price && itemEffectsEqual(x.Effects, y.Effects)
	}
	i, j := x.view(), y.view()
	switch rule {
	case UnitDeal:
		i.ObjectID, i.Price, j.ObjectID, j.Price = 0, 0, 0, 0
		return i.Kind == j.Kind && ItemEqual(i, j)
	case UnitItem:
		return ItemEqual(i, j)
	case UnitPriced:
		return i.Price == j.Price && ItemEqual(i, j)
	case UnitPricedObject:
		return i.ObjectID == j.ObjectID && i.Price == j.Price && ItemEqual(i, j)
	case UnitMerge, UnitMergeScrolls:
		if i.kit != j.kit {
			return false
		}
		i.WeightPresent, i.Weight, i.SourceEquipment = false, 0, SourceEquipment{}
		j.WeightPresent, j.Weight, j.SourceEquipment = false, 0, SourceEquipment{}
		if scrolls := rule == UnitMergeScrolls; stacks(i, scrolls) && stacks(j, scrolls) {
			return i.Code == j.Code && i.Own == j.Own && i.innMarked == j.innMarked && !stacksApart(i, j)
		}
		return ItemEqual(i, j) && i.Price == j.Price && nativeItemMergeEqual(i.NativeRecord, j.NativeRecord)
	case UnitLoaded:
		return i.kit == j.kit && ItemEqual(i, j) && i.Price == j.Price && i.Kind == j.Kind && nativeItemMergeEqual(i.NativeRecord, j.NativeRecord)
	case UnitWorn:
		i.SourceEquipment.Spell, j.SourceEquipment.Spell = SourceItemSpell{}, SourceItemSpell{}
		return ItemEqual(i, j)
	}
	panic("sim: unknown item unit rule")
}

// stacksApart reports two items that stack and differ in the ordered effects
// or, a potion among them, in the stated price. The original joins them and
// keeps the held one's; here no stored value is lost through stacking
// (DIV-369).
func stacksApart(a, b ItemInstance) bool {
	return !itemEffectsEqual(a.Effects, b.Effects) ||
		(a.Kind == 3 || b.Kind == 3) && a.Price != b.Price && a.Price != 0 && b.Price != 0
}

// TakeStatedPrice gives a potion that states no price the price of one that
// joins it.
func (i *ItemInstance) TakeStatedPrice(price int32) {
	if i.Kind == 3 && i.Price == 0 {
		i.Price = price
	}
}

// stacks is the original's stackable test (ITEM-STACK-003); scrolls adds the
// second game's type 4 (R2-ENGINE-402).
func stacks(a ItemInstance, scrolls bool) bool {
	return a.Kind == 3 || scrolls && a.Kind == 4 || !a.HasEnchantment()
}

// Empty reports a cell that holds nothing: no item value and no count, the
// null position of a saved pack.
func (s ItemStack) Empty() bool { return s.Count == 0 && s.view().Empty() }

// unitCell is v as a cell. An instance is a cell of one unit. It shares v's
// slices and record. SameUnit reads them and writes neither.
func unitCell[T ItemUnit](v T) ItemStack {
	switch v := any(v).(type) {
	case ItemStack:
		return v
	case ItemInstance:
		return ItemStack{ItemInstance: v, Count: 1}
	}
	panic("sim: unknown item unit")
}

// view is the cell's item sharing its slices and record, for reading only.
func (s ItemStack) view() ItemInstance {
	return s.ItemInstance
}
