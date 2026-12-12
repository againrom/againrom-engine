package mapedit

import (
	"encoding/binary"
	"fmt"
	"math"

	"againrom/pkg/formats/alm"
)

// stockRule is what a format says about one owner kind's stock: the kind of
// the stock record, its length, where it names its owner, and how the owner's
// id is read. The owner's link and cell offsets come from the owner's section row.
type stockRule struct {
	stock Kind
	// size is the length of a new stock record.
	size func(e *Editor) int
	// owner is the offset in the stock record of the owner's id word.
	owner int
	// id reads the id of the owner record at an absolute offset; false: the
	// record is not an owner.
	id       func(e *Editor, at int, row *section) (uint32, bool)
	notOwner string
	// check refuses an owner before the stock is placed; nil: none.
	check func(e *Editor, index int) error
}

// unitStockRule is a unit's stock: a loot record that names the unit's id and
// that the unit's link word points at.
var unitStockRule = stockRule{stock: KindLoot, size: (*Editor).lootHead, owner: alm.LootOwner,
	id: func(e *Editor, at int, row *section) (uint32, bool) {
		return uint32(binary.LittleEndian.Uint16(e.data[at+row.stockID:])), true
	},
	check: func(e *Editor, index int) error {
		stock, err := e.UnitStock(index)
		if err != nil {
			return err
		}
		if stock >= 0 {
			return fmt.Errorf("mapedit: unit %d already has stock %d", index, stock)
		}
		return nil
	},
}

// shopStockRule is a Shop's stock: the type-11b entry that names the Shop by
// its sign-extended identity (R2-ENGINE-2110).
var shopStockRule = stockRule{stock: KindShopStock, size: func(*Editor) int { return alm.SecondType11B }, notOwner: "a Shop",
	id: func(e *Editor, at int, _ *section) (uint32, bool) {
		if !alm.IsShopKind(uint32(byte(e.u32(at + alm.ObjectKind)))) {
			return 0, false
		}
		return alm.ShopStockID(binary.LittleEndian.Uint16(e.data[at+alm.ObjectIdentity:])), true
	},
}

// innOfferRule is an Inn's offer record: the type-11a entry that names the Inn
// by its sign-extended identity, as a Shop's stock entry does (R2-ASSET-132).
var innOfferRule = stockRule{stock: KindInnOffer, size: func(*Editor) int { return alm.SecondType11A }, notOwner: "an Inn",
	id: func(e *Editor, at int, _ *section) (uint32, bool) {
		if !alm.IsInnKind(uint32(byte(e.u32(at + alm.ObjectKind)))) {
			return 0, false
		}
		return alm.ShopStockID(binary.LittleEndian.Uint16(e.data[at+alm.ObjectIdentity:])), true
	},
}

// firstStocks are the owners a format without its own stock rows gives a
// stock: a unit.
var firstStocks = map[Kind][]stockRule{KindUnit: {unitStockRule}}

// AddStock makes the stock of owner record index of kind owner, by the first
// rule the map's format row gives that kind whose owner test the record
// passes; the first rule reports the refusal when none does.
func (e *Editor) AddStock(owner Kind, index int) (int, error) {
	stocks := firstStocks
	if row, ok := formatRows[e.locate().format]; ok && row.stocks != nil {
		stocks = row.stocks
	}
	rules, ok := stocks[owner]
	if !ok {
		return -1, fmt.Errorf("mapedit: a %s has no stock in this map's format", sectionName(owner))
	}
	rule := rules[0]
	if w, err := e.walkIndex(owner, "add stock to", index); err == nil {
		at, _ := w.at(index)
		for _, r := range rules {
			if _, ok := r.id(e, at, w.sec); ok {
				rule = r
				break
			}
		}
	}
	return e.addStock(owner, rule, index)
}

// addStock is the one stock adder: it appends the stock record the rule
// describes for the owner at index, refuses an owner that already has one,
// and fills the owner's link word when the rule has one.
func (e *Editor) addStock(owner Kind, rule stockRule, index int) (int, error) {
	if rule.check != nil {
		if err := rule.check(e, index); err != nil {
			return -1, err
		}
	}
	owners, err := e.walkIndex(owner, "add stock to", index)
	if err != nil {
		return -1, err
	}
	at, _ := owners.at(index)
	row := owners.sec
	id, ok := rule.id(e, at, row)
	if !ok {
		return -1, fmt.Errorf("mapedit: %s %d is not %s", row.name, index, rule.notOwner)
	}
	for _, offset := range row.stockLinks {
		if e.u32(at+offset) != 0 {
			return -1, fmt.Errorf("mapedit: %s %d already links a loot record", row.name, index)
		}
	}
	w, err := e.placementSection(rule.stock, "add stock")
	if err != nil {
		return -1, err
	}
	for i := 0; i < w.n(); i++ {
		if p, _ := w.at(i); e.u32(p+rule.owner) == id {
			return -1, fmt.Errorf("mapedit: %s %d already has stock %d", row.name, index, i)
		}
	}
	rec := make([]byte, rule.size(e))
	binary.LittleEndian.PutUint32(rec[rule.owner:], id)
	if row.stockCell {
		copy(rec[alm.LootX:alm.LootX+8], e.data[at+alm.UnitX:at+alm.UnitX+8])
	}
	i, ed := e.appendRecordParts(w, rec)
	for _, offset := range row.stockLinks {
		var link [4]byte
		binary.LittleEndian.PutUint32(link[:], uint32(i+1))
		ed = append(ed, replace(at+offset, e.data[at+offset:at+offset+4], link[:]))
	}
	e.apply(ed)
	return i, nil
}

// shopStockSection is the row of the type-11b entries, which sit between the
// 11a and 11c arrays of the type-11 record, counted by the type-0 word after
// the 11a count.
func shopStockSection() *section {
	return &section{name: "shop stock", typeID: alm.SecondTypeLists, count: alm.SecondMeta11Count + 4, create: true,
		layout:   shopStockLayout,
		length:   func(_ *Editor, b []byte) int { return fixedLength(b, alm.SecondType11B) },
		cellless: func([]byte) bool { return true },
		fields:   func(*Editor, []byte) []Field { return shopStockFields },
		locked:   func(_ int, f Field) bool { return f.Key == "shop" },
	}
}

func shopStockLayout(e *Editor, _ span) (arrayLayout, error) {
	f := e.locate()
	_, counts, _, err := e.secondLists(f)
	if err != nil {
		return arrayLayout{}, err
	}
	return arrayLayout{countAt: f.required(alm.TypeMeta).abs(alm.SecondMeta11Count + 4), first: counts[0] * alm.SecondType11A,
		n: counts[1], after: counts[2] * alm.SecondType11C}, nil
}

// shopStockFields are the Shop id, which names the entry's owner, and the five
// words of each of the four categories (R2-ASSET-131).
var shopStockFields = func() []Field {
	out := []Field{{Key: "shop", Label: "Shop id (the type-4 identity)", Offset: 0, Width: 4, Min: 0, Max: math.MaxUint32}}
	words := []struct {
		key, label string
		max        int64
	}{
		{"mask", "mask", math.MaxUint32},
		{"minprice", "minimum price", math.MaxInt32},
		{"maxprice", "maximum price", math.MaxInt32},
		{"draws", "draws", math.MaxInt32},
		{"quantity", "quantity bound", math.MaxInt32},
	}
	for c := 0; c < alm.ShopStockCategories; c++ {
		for k, w := range words {
			out = append(out, Field{Key: fmt.Sprintf("%s%d", w.key, c+1), Label: fmt.Sprintf("Category %d %s", c+1, w.label),
				Offset: alm.ShopStockWords[k] + 4*c, Width: 4, Min: 0, Max: w.max})
		}
	}
	return out
}()
