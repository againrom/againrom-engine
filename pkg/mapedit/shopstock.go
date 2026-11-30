package mapedit

import (
	"encoding/binary"
	"fmt"
	"math"

	"againrom/pkg/formats/alm"
)

// stockAdder makes the stock of the owner record at an index and answers the
// index of the new stock record.
type stockAdder func(e *Editor, index int) (int, error)

// firstStocks are the owners the first format gives a stock: a unit.
var firstStocks = map[Kind]stockAdder{KindUnit: (*Editor).AddUnitStock}

// AddStock makes the stock of owner record index of kind owner, as the map's
// format binds one: the first game's stock is a type-8 record of a unit; the
// second game's is the type-11b entry of a Shop (R2-ENGINE-2110).
func (e *Editor) AddStock(owner Kind, index int) (int, error) {
	stocks := firstStocks
	if row, ok := formatRows[e.locate().format]; ok && row.stocks != nil {
		stocks = row.stocks
	}
	add, ok := stocks[owner]
	if !ok {
		return -1, fmt.Errorf("mapedit: a %s has no stock in this map's format", sectionName(owner))
	}
	return add(e, index)
}

// addShopStock appends the type-11b entry of the Shop at structure index. The
// pass takes the first entry of an id, so a Shop that has one is refused.
func (e *Editor) addShopStock(index int) (int, error) {
	shops, err := e.walkIndex(KindStructure, "add stock to", index)
	if err != nil {
		return -1, err
	}
	at, _ := shops.at(index)
	if !alm.IsShopKind(uint32(byte(e.u32(at + alm.ObjectKind)))) {
		return -1, fmt.Errorf("mapedit: structure %d is not a Shop", index)
	}
	id := alm.ShopStockID(binary.LittleEndian.Uint16(e.data[at+alm.ObjectIdentity:]))
	w, err := e.placementSection(KindShopStock, "add stock")
	if err != nil {
		return -1, err
	}
	for i := 0; i < w.n(); i++ {
		if p, _ := w.at(i); e.u32(p) == id {
			return -1, fmt.Errorf("mapedit: structure %d already has stock %d", index, i)
		}
	}
	rec := make([]byte, alm.SecondType11B)
	binary.LittleEndian.PutUint32(rec, id)
	i, ed := e.appendRecordParts(w, rec)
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
		at         int
		max        int64
	}{
		{"mask", "mask", 0x04, math.MaxUint32},
		{"minprice", "minimum price", 0x14, math.MaxInt32},
		{"maxprice", "maximum price", 0x24, math.MaxInt32},
		{"draws", "draws", 0x34, math.MaxInt32},
		{"quantity", "quantity bound", 0x44, math.MaxInt32},
	}
	for c := 0; c < 4; c++ {
		for _, w := range words {
			out = append(out, Field{Key: fmt.Sprintf("%s%d", w.key, c+1), Label: fmt.Sprintf("Category %d %s", c+1, w.label),
				Offset: w.at + 4*c, Width: 4, Min: 0, Max: w.max})
		}
	}
	return out
}()
