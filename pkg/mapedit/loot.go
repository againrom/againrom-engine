package mapedit

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"againrom/pkg/formats/alm"
)

func (e *Editor) lootHead() int {
	if e.u32(alm.FileFormatVersion) >= alm.LootWideHeadVersion {
		return alm.LootHeadWide
	}
	return alm.LootHeadShort
}

func lootLength(e *Editor, b []byte) int {
	head := e.lootHead()
	if len(b) < head {
		return -1
	}
	n := uint64(binary.LittleEndian.Uint32(b[alm.LootCount:]))
	if n > uint64(len(b)-head)/alm.LootElementSize {
		return -1
	}
	return head + int(n)*alm.LootElementSize
}

// GroundSack builds one type-8 ground record in this map's head width: owner
// 0, the cell words x and y, no gold, and one element holding item with a
// zero second word and no type-9 link.
func (e *Editor) GroundSack(x, y uint32, item uint16) []byte {
	head := e.lootHead()
	rec := make([]byte, head+alm.LootElementSize)
	binary.LittleEndian.PutUint32(rec[alm.LootCount:], 1)
	binary.LittleEndian.PutUint32(rec[alm.LootX:], x)
	binary.LittleEndian.PutUint32(rec[alm.LootY:], y)
	binary.LittleEndian.PutUint16(rec[head:], item)
	return rec
}

// sackWords are the field of a sack's word 0x10 and the label of an item's
// word 4.
type sackWords struct {
	head Field
	use  string
}

var sackGold = Field{Key: "gold", Label: "editor.plain.gold", Offset: alm.LootGold, Width: 4, Min: 0, Max: math.MaxInt32}

// firstSackWords and secondSackWords are each game's words, keyed by whether a
// unit owns the sack. A unit's own record's gold is what the unit drops
// (DIV-4946). In the second game a ground sack is placed with word 0x10 as its
// gold and an owned sack's is not read (R2-ENGINE-2912); an owned item's word
// chooses the hand or the bag, a ground item's is not read (R2-ENGINE-1803).
var (
	firstSackWords = map[bool]sackWords{
		false: {head: sackGold, use: "editor.plain.dispatch"},
		true:  {head: sackGold, use: "editor.plain.dispatch"},
	}
	secondSackWords = map[bool]sackWords{
		false: {head: sackGold, use: "editor.second.item.ground"},
		true: {head: Field{Key: "field10", Label: "editor.second.sack.owned10", Offset: alm.LootGold, Width: 4, Min: 0, Max: math.MaxUint32},
			use: "editor.second.item.hand"},
	}
)

// lootFields are the settable fields of a type-8 sack record: word 0x10, on a
// record with the wide head, then one item row per element, the rows that
// append, insert and duplicate an element, and each item's word and recipe
// link. An item row set to 0 removes its element.
func lootFields(owned map[bool]sackWords) func(*Editor, []byte) []Field {
	return func(e *Editor, rec []byte) []Field {
		var out []Field
		head := e.lootHead()
		words := owned[binary.LittleEndian.Uint32(rec[alm.LootOwner:]) != 0]
		if head == alm.LootHeadWide {
			out = append(out, words.head)
		}
		item := func(key, label string, offset int) Field {
			return Field{Key: key, Label: label, Offset: offset, Width: 2, Min: 0, Max: math.MaxUint16, Check: CheckItemCode,
				Element: alm.LootElementSize, Counter: alm.LootCount}
		}
		n := (len(rec) - head) / alm.LootElementSize
		for k := 0; k < n; k++ {
			out = append(out, item(fmt.Sprintf("item%d", k+1), "editor.plain.item", head+k*alm.LootElementSize))
		}
		first := item("prependitem", "Insert first item code", head)
		first.Min, first.Insert = 1, true
		out = append(out, item("additem", "editor.plain.additem", len(rec)), first)
		for k := 0; k < n; k++ {
			at := head + k*alm.LootElementSize
			out = append(out,
				Field{Key: fmt.Sprintf("duplicate%d", k+1), Label: fmt.Sprintf("Duplicate item %d", k+1),
					Offset: len(rec), Width: 2, Min: 0, Max: 1, Element: alm.LootElementSize, Counter: alm.LootCount, CopyOffset: at},
				Field{Key: fmt.Sprintf("use%d", k+1), Label: words.use,
					Offset: at + alm.LootElementField04, Width: 2, Min: 0, Max: math.MaxUint16},
				Field{Key: fmt.Sprintf("recipe%d", k+1), Label: "editor.plain.recipe",
					Offset: at + alm.LootElementMarker, Width: 4, Min: 0, Max: math.MaxUint32, Check: CheckItemRecipe})
		}
		return out
	}
}

func lootCardFields(e *Editor, rec []byte) []Field {
	out := []Field{
		{Key: "unitowner", Label: "editor.plain.owner", Offset: alm.LootOwner, Width: 4, Min: 0, Max: math.MaxUint32},
		{Key: "x", Label: "editor.card.x", Offset: alm.LootX, Width: 4, Min: 0, Max: math.MaxUint32},
		{Key: "y", Label: "editor.card.y", Offset: alm.LootY, Width: 4, Min: 0, Max: math.MaxUint32},
	}
	head := e.lootHead()
	if head == alm.LootHeadWide {
		out = append(out, Field{Key: "gold", Label: "editor.plain.gold", Offset: alm.LootGold, Width: 4, Min: 0, Max: math.MaxUint32})
	}
	out = append(out, Field{Key: "count", Label: "editor.card.items", Offset: alm.LootCount, Width: 4, Min: 0, Max: math.MaxUint32})
	n := (len(rec) - head) / alm.LootElementSize
	for k := 0; k < n; k++ {
		base := head + k*alm.LootElementSize
		out = append(out,
			Field{Key: fmt.Sprintf("item%d", k+1), Label: "editor.plain.item",
				Offset: base + alm.LootElementCode, Width: 2, Min: 0, Max: math.MaxUint16},
			Field{Key: fmt.Sprintf("use%d", k+1), Label: "editor.plain.dispatch",
				Offset: base + alm.LootElementField04, Width: 2, Min: 0, Max: math.MaxUint16},
			Field{Key: fmt.Sprintf("recipe%d", k+1), Label: "editor.plain.recipe",
				Offset: base + alm.LootElementMarker, Width: 4, Min: 0, Max: math.MaxUint32},
		)
	}
	return out
}

// AddUnitStock makes the stock of the unit at index, on a map of any format.
func (e *Editor) AddUnitStock(index int) (int, error) {
	return e.addStock(KindUnit, unitStockRule, index)
}

func (e *Editor) UnitStock(index int, allowUnowned ...bool) (int, error) {
	view, err := e.Map()
	if err != nil || index < 0 || index >= len(view.Units) {
		return -1, fmt.Errorf("mapedit: unit %d is unavailable", index)
	}
	id := uint32(view.Units[index].UnitID)
	if id == 0 {
		return -1, fmt.Errorf("mapedit: unit %d has no stock identity", index)
	}
	ambiguous := false
	for i, u := range view.Units {
		if i != index && uint32(u.UnitID) == id {
			if len(allowUnowned) == 0 || !allowUnowned[0] {
				return -1, fmt.Errorf("mapedit: unit identity %d is ambiguous", id)
			}
			ambiguous = true
		}
	}
	stocks, err := ownedStocks(view, id)
	if err != nil {
		return -1, err
	}
	stock := -1
	if len(stocks) > 1 {
		return -1, fmt.Errorf("mapedit: unit %d owns several stocks", index)
	} else if len(stocks) == 1 {
		stock = stocks[0]
	}
	if ambiguous && stock >= 0 {
		return -1, fmt.Errorf("mapedit: stocked unit identity %d is ambiguous", id)
	}
	rec, err := e.UnitRecord(index)
	if err != nil {
		return -1, err
	}
	for _, offset := range e.rowOf(KindUnit).stockLinks {
		if link := binary.LittleEndian.Uint32(rec[offset:]); stock >= 0 && link != 0 && link != uint32(stock+1) {
			return -1, fmt.Errorf("mapedit: unit %d stock link disagrees with its owned stock", index)
		}
	}
	return stock, nil
}

// ownedStocks is the loot records unit identity id owns, a linked record
// taking its unit's (alm.Map.LinkedLoot), in file order.
func ownedStocks(view *alm.Map, id uint32) ([]int, error) {
	loot, err := view.LinkedLoot()
	if err != nil {
		return nil, err
	}
	var owned []int
	for i, r := range loot.Records {
		if r.Owner == id {
			owned = append(owned, i)
		}
	}
	return owned, nil
}

// ownedStockDeletionParts removes, in the unit's own edit, every loot record
// owned by the unit's identity. When another placed unit carries the same
// identity the stock still belongs to it and stays.
func ownedStockDeletionParts(e *Editor, units walk, index int) ([]part, error) {
	if !e.locate().carries(alm.TypeLoot) {
		return nil, nil
	}
	at, _ := units.at(index)
	id := uint32(binary.LittleEndian.Uint16(e.data[at+alm.UnitID:]))
	if id == 0 || e.unitIDShared(units, index) {
		return nil, nil
	}
	loot, err := e.walkSection(KindLoot, "remove stock with a deleted unit")
	if err != nil {
		return nil, nil
	}
	view, err := e.Map()
	if err != nil {
		return nil, err
	}
	owned, err := ownedStocks(view, id)
	if err != nil || len(owned) == 0 {
		return nil, err
	}
	return e.lootRemovalParts(loot, owned, index), nil
}

// cloneUnitStockParts copies the stock the source unit's id owns, with its
// items' recipes, for the new unit rec and links it. The game gives a stock by
// that id (ITEM-270, R2-ENGINE-2345), a linked record taking its unit's
// (alm.Map.LinkedLoot), so a record the unit does not own that way is not
// copied; a stock whose copy would lose something is refused.
func cloneUnitStockParts(e *Editor, units walk, src *Editor, sunits walk, source int, rec []byte, _ bool) ([]part, error) {
	row := units.sec
	linked := false
	for _, link := range row.stockLinks {
		linked = linked || binary.LittleEndian.Uint32(rec[link:]) != 0
		binary.LittleEndian.PutUint32(rec[link:], 0)
	}
	if !src.locate().carries(alm.TypeLoot) {
		return nil, nil
	}
	loot, err := src.walkSection(KindLoot, "clone unit stock")
	if err != nil {
		if linked {
			return nil, err
		}
		return nil, nil
	}
	at, _ := sunits.at(source)
	if binary.LittleEndian.Uint16(src.data[at+row.stockID:]) == 0 {
		return nil, nil
	}
	stock, err := src.UnitStock(source, true)
	if err != nil {
		return nil, err
	}
	if stock < 0 {
		return nil, nil
	}
	p, size := loot.at(stock)
	sack := cloneBytes(src.data[p : p+size])
	binary.LittleEndian.PutUint32(sack[alm.LootOwner:], uint32(binary.LittleEndian.Uint16(rec[row.stockID:])))
	if src != e {
		if loot, err = e.placementSection(KindLoot, "clone unit stock"); err != nil {
			return nil, err
		}
		if lootLength(e, sack) != len(sack) {
			return nil, fmt.Errorf("mapedit: cannot clone unit %d: this map's sack records have another layout", source)
		}
	}
	if row.stockCell {
		copy(sack[alm.LootX:alm.LootX+8], rec[row.x:row.x+8])
	}
	extra, err := cloneStockRecipeParts(e, src, sack, false)
	if err != nil {
		return nil, err
	}
	index, ed := e.appendRecordParts(loot, sack)
	for _, link := range row.stockLinks {
		binary.LittleEndian.PutUint32(rec[link:], uint32(index)+1)
	}
	return append(ed, extra...), nil
}

// cloneSackRecipeParts copies the recipes a ground sack's items link when the
// sack comes from another map; a clone within one map shares them, and so
// does a clone from a copy of this map where the recipe still stands. A row
// with ownRecipes copies them every time.
func cloneSackRecipeParts(e *Editor, sacks walk, src *Editor, _ walk, _ int, rec []byte, copyOf bool) ([]part, error) {
	own := sacks.sec.ownRecipes
	if src == e && !own {
		return nil, nil
	}
	return cloneStockRecipeParts(e, src, rec, copyOf && !own)
}

// cloneStockRecipeParts appends to e a copy of each recipe of src that an item
// of rec links, and points the item at its copy. With share, a link whose
// recipe e holds byte for byte at the same index keeps that link.
func cloneStockRecipeParts(e, src *Editor, rec []byte, share bool) ([]part, error) {
	var recipes, from walk
	var data []byte
	count, walked := 0, false
	for p := e.lootHead() + alm.LootElementMarker; p < len(rec); p += alm.LootElementSize {
		link := binary.LittleEndian.Uint32(rec[p:])
		if link == 0 {
			continue
		}
		if !walked {
			walked = true
			var err error
			recipes, err = e.walkSection(KindEnchantment, "clone stock item recipes")
			if err != nil {
				return nil, err
			}
			from = recipes
			if src != e {
				if from, err = src.walkSection(KindEnchantment, "clone stock item recipes"); err != nil {
					return nil, err
				}
			}
		}
		if uint64(link) > uint64(from.n()) {
			return nil, fmt.Errorf("mapedit: stock item links missing recipe %d", link)
		}
		recipe := from.record(src, int(link-1))
		if !spellCellless(recipe) {
			return nil, fmt.Errorf("mapedit: stock item links coordinate-bearing recipe %d", link)
		}
		if share && src != e && uint64(link) <= uint64(recipes.n()) {
			if bytes.Equal(recipes.record(e, int(link-1)), recipe) {
				continue
			}
		}
		data = append(data, recipes.stored(recipe)...)
		count++
		binary.LittleEndian.PutUint32(rec[p:], uint32(recipes.n()+count))
	}
	if count == 0 {
		return nil, nil
	}
	_, ed := e.appendRecordsParts(recipes, data, count)
	return ed, nil
}
