package secondshop

import (
	"againrom/pkg/data"
	"againrom/pkg/shopstock"
)

// ShownPrice is the price a shop cell and its total show. An item with no
// effects shows the install's item record, unless a mod prices its row or its
// pair, adds its material or changes the price factor of its tier or material:
// then it shows what the deal takes.
func (t Tables) ShownPrice(it Item) int32 {
	key, ok := t.NameKey(it)
	if c := t.equipment(it.Table); c != nil && (data.PairOf(c, it.Row, it.Class, it.Material).Price != nil || rowRepriced(c, it.Row) || data.OwnNumber(it.Material) != 0 || repriced(t.Shapes, it.Class) || repriced(t.Materials, it.Material)) {
		return it.Price
	}
	if ok && len(it.Effects) == 0 {
		if int(key>>8)&0xf == partMagic && t.MagicItems != nil {
			return param(t.MagicItems, int(key&0xff), colMagic)
		}
		if r, found := t.ItemRecords[key]; found && r.HasPrice {
			return int32(r.Price)
		}
	}
	return it.Price
}

// rowRepriced reports that a mod changed the price of the install's row of c.
func rowRepriced(c Collection, row int) bool {
	o, ok := c.(*data.RowOverlay)
	if !ok || row >= o.BaseLen() {
		return false
	}
	p := o.Base().EntryParams(row)
	return len(p) > colPrice && p[colPrice] != param(c, row, colPrice)
}

// repriced reports that a mod changed the price factor of entry i of c, a tier
// or material table.
func repriced(c Collection, i int) bool {
	own, ok := c.(data.ScaleTable)
	if !ok {
		return false
	}
	install, ok := data.InstallScale(own).(Collection)
	return ok && factor(install, i, factorPrice) != factor(c, i, factorPrice)
}

func (t Tables) ShownFlag(it Item) bool {
	key, _ := t.NameKey(it)
	if it.Table == Book {
		key = itemID(0, partMagic, 0, bookRow|it.Spell)
		if t.TemplateCode != nil {
			key = t.TemplateCode(key)
		}
	}
	return t.ItemRecords[key].Flags&2 != 0
}

func (t Tables) ShownKind(it Item) int {
	if it.Table == Book {
		return partMagic
	}
	key, _ := t.NameKey(it)
	return int(key>>8) & 0xf
}

// shownGroup is a weapon's group; ShelfOrder asks it for no other kind.
func (t Tables) shownGroup(it Item) int {
	return data.WeaponShelfGroup(it.Row, param(t.Weapons, it.Row, colAttack))
}

// Sort orders a received shelf. Magic lists keep equal items in their input
// order because their server sort reads unknown stack slots (DIV-4328).
func (t Tables) Sort(list []Item) {
	t.shownOrder(list).Sort(list)
}

func (t Tables) Order(list []Item) []int { return t.shownOrder(list).Indices(list) }

func (t Tables) shownOrder(list []Item) shopstock.ShelfOrder[Item] {
	known := true
	for _, it := range list {
		if it.Table == Magic || it.Table == Book {
			known = false
			break
		}
	}
	return shopstock.ShelfOrder[Item]{Flag: t.ShownFlag, Kind: t.ShownKind, Group: t.shownGroup,
		Price: func(it Item) int64 { return int64(t.ShownPrice(it)) }, CRT: known}
}
