package game

import (
	"strconv"

	"againrom/pkg/data"
	"againrom/pkg/mod"
)

// itemsNewThing is the items page's button that adds a finished thing.
const itemsNewThing = "new.thing"

// thingBaseRow keeps the install rows a thing may be made of.
func thingBaseRow(it installItem) bool { return !it.empty }

// thingRows are the fields only a finished thing has; the reader judges their
// bounds.
func thingRows() []fieldRow[mod.ItemRow] {
	rows := []fieldRow[mod.ItemRow]{
		itemPick("base", "pair.item", "thing.base.help", func(r *mod.ItemRow) *string { return &r.Base }, func(_ *mod.ItemRow, it installItem) bool { return thingBaseRow(it) }, true),
		itemTierRow(), itemMaterialRow(),
		{key: "bonus", word: "thing.bonus", show: func(at *itemRowAt) shown { return at.typed(at.r.Bonus) }, set: func(at *itemRowAt) error { at.r.Bonus = at.value; return nil }},
		{key: "spell", word: "thing.spell", show: func(at *itemRowAt) shown { return at.typed(at.r.Spell) }, set: func(at *itemRowAt) error {
			r := at.r
			if r.Spell = at.value; r.Spell == "" {
				r.Power, r.Chance = 0, 0
			} else if r.Power == 0 {
				r.Power = 1
			}
			return nil
		}},
	}
	// A thing's numbers, which 0 leaves unset.
	for _, n := range []struct {
		field, word string
		of          func(*mod.ItemRow) *int32
	}{{"power", "thing.power", func(r *mod.ItemRow) *int32 { return &r.Power }}, {"chance", "thing.chance", func(r *mod.ItemRow) *int32 { return &r.Chance }},
		{"price", "price", itemPrice}, {"number", "thing.number", func(r *mod.ItemRow) *int32 { return &r.Place }}} {
		rows = append(rows, fieldRow[mod.ItemRow]{key: n.field, word: n.word, help: "thing." + n.field + ".help", show: func(at *itemRowAt) shown {
			if v := *n.of(at.r); v != 0 {
				return at.number(int64(v))
			}
			return at.typed("")
		}, set: func(at *itemRowAt) error {
			v := int64(0)
			if at.value != "" {
				var err error
				if v, err = strconv.ParseInt(at.value, 10, 32); err != nil {
					return wordErr("editor.items.err.number", at.label(), at.value)
				}
			}
			*n.of(at.r) = int32(v)
			return nil
		}})
	}
	return rows
}

// newThingEdit adds a thing made of the first weapon of the install, or of
// its first item, with that item's first tier and material and no magic.
func (s *mapInspectionEdits) newThingEdit(at *pageAt) error {
	x, d, sets := s.inspector, &at.d.Items, at.d.Strings
	var base installItem
	for _, it := range at.install() {
		if thingBaseRow(it) && (base.name == "" || base.table != "weapon" && it.table == "weapon") {
			base = it
		}
	}
	t := x.contextBase().table
	if base.name == "" || t == nil {
		return wordErr("editor.tables.none")
	}
	key := mod.RecordKey("thing", func(k string) bool { return ownItem(*d, k) })
	nameKey := makeTextKey(sets, "item."+key)
	for _, l := range textLanguages() {
		sets[l][nameKey] = x.word("editor.items.thing.name")
	}
	code := data.ItemCode(base.code)
	d.Rows = append(d.Rows, mod.ItemRow{Kind: mod.ItemThing, Key: key, NameKey: nameKey, Base: base.name,
		Tier: t.Shapes.EntryName(code.C()), Material: t.Materials.EntryName(code.A())})
	s.chooseItemBase("thing:"+key, 0)
	return nil
}
