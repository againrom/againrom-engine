package mapedit

import (
	"math"

	"againrom/pkg/formats/alm"
)

// innOfferSection is the row of the type-11a entries, the first array of the
// type-11 record, counted by the type-0 word at SecondMeta11Count.
func innOfferSection() *section {
	return &section{name: "inn offer", typeID: alm.SecondTypeLists, count: alm.SecondMeta11Count, create: true,
		layout:   innOfferLayout,
		length:   func(_ *Editor, b []byte) int { return fixedLength(b, alm.SecondType11A) },
		cellless: func([]byte) bool { return true },
		fields:   func(*Editor, []byte) []Field { return innOfferFields },
		locked:   func(_ int, f Field) bool { return f.Key == "inn" || f.Key == "flags" },
	}
}

func innOfferLayout(e *Editor, _ span) (arrayLayout, error) {
	f := e.locate()
	_, counts, _, err := e.secondLists(f)
	if err != nil {
		return arrayLayout{}, err
	}
	return arrayLayout{countAt: f.required(alm.TypeMeta).abs(alm.SecondMeta11Count), first: 0,
		n: counts[0], after: counts[1]*alm.SecondType11B + counts[2]*alm.SecondType11C}, nil
}

// innOfferFields are the Inn id, which names the entry's owner, the flag word
// as it stands, one row per flag bit the offer generator reads, and the item
// word read when bit 2 is set (R2-ENGINE-536, R2-ASSET-132). The bits 1, 8
// and 0x80 and the word at +0x0a have no stated reader and show only in the
// raw flag word.
var innOfferFields = []Field{
	{Key: "inn", Label: "Inn id (the type-4 identity)", Offset: 0, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "flags", Label: "Flag word (raw)", Offset: 4, Width: 4, Min: 0, Max: math.MaxUint32},
	{Key: "itemoffer", Label: "Offers the quest for the item below", Offset: 4, Width: 4, Min: 0, Max: 1, Bit: 0x02},
	{Key: "block7", Label: "Offers quests of the escort block", Offset: 4, Width: 4, Min: 0, Max: 1, Bit: 0x04},
	{Key: "lowclasses", Label: "Offers quests of classes below 0x40", Offset: 4, Width: 4, Min: 0, Max: 1, Bit: 0x10},
	{Key: "classes40", Label: "Offers quests of classes 0x40 to 0x51 and 0x67 to 0x6a", Offset: 4, Width: 4, Min: 0, Max: 1, Bit: 0x20},
	{Key: "classes52", Label: "Offers quests of the 0x52 class range", Offset: 4, Width: 4, Min: 0, Max: 1, Bit: 0x40},
	{Key: "item", Label: "Item id of the item quest", Offset: 8, Width: 2, Min: 0, Max: math.MaxUint16},
}
