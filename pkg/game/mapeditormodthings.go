package game

import (
	"strconv"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// itemsNewThing is the items page's button that adds a finished thing.
const itemsNewThing = "new.thing"

// thingBaseRow keeps the install rows a thing may be made of.
func thingBaseRow(it installItem) bool { return !it.empty }

// thingNumber is one of a thing's numbers, which 0 leaves unset.
type thingNumber struct {
	field, word string
	of          func(*mod.ItemRow) *int32
}

var thingNumbers = []thingNumber{
	{"power", "editor.items.thing.power", func(r *mod.ItemRow) *int32 { return &r.Power }},
	{"chance", "editor.items.thing.chance", func(r *mod.ItemRow) *int32 { return &r.Chance }},
	{"price", "editor.items.price", func(r *mod.ItemRow) *int32 { return &r.Price }},
	{"number", "editor.items.thing.number", func(r *mod.ItemRow) *int32 { return &r.Place }},
}

// thingFields are the fields of the thing r on the items page; own are the
// mod's rows a thing may be made of beside the install's.
func (s *mapInspectionEdits) thingFields(r mod.ItemRow, install []installItem, own []mod.ItemRow) []ui.InspectionField {
	x := s.inspector
	k := "thing." + r.Key + "."
	out := []ui.InspectionField{s.itemChoice(k+"base", x.word("editor.items.pair.item"), x.word("editor.items.thing.base.help"), r.Base, install, thingBaseRow, own, false)}
	if t := x.contextBase().table; t != nil {
		tier, _ := s.scaleChoice(k+"tier", x.word("editor.items.pair.tier"), x.word("editor.items.pair.tier.help"), "tier", t.Shapes, data.ShopShapes, r.Tier)
		material, _ := s.scaleChoice(k+"material", x.word("editor.items.pair.material"), x.word("editor.items.pair.material.help"), "material", t.Materials, data.ShopMaterials, r.Material)
		out = append(out, tier, material)
	}
	text := func(field, word, value string) {
		f := workspaceText(k+field, x.word(word), value)
		f.Meaning = x.word("editor.items.thing." + field + ".help")
		out = append(out, f)
	}
	text("bonus", "editor.items.thing.bonus", r.Bonus)
	text("spell", "editor.items.thing.spell", r.Spell)
	for _, n := range thingNumbers {
		value := ""
		if v := *n.of(&r); v != 0 {
			value = strconv.Itoa(int(v))
		}
		text(n.field, n.word, value)
	}
	return out
}

// setThingField sets one field of a thing; the reader judges its bounds.
func (x *MapInspector) setThingField(r *mod.ItemRow, field, value string, _ []installItem, pick func(int) (int, error), gone error) error {
	scale := func(dst *string, sc data.ScaleTable, n int) error {
		i, err := pick(n)
		if err != nil || sc == nil || i >= sc.Len() {
			return gone
		}
		*dst = sc.EntryName(i)
		return nil
	}
	t := x.contextBase().table
	switch {
	case field == "tier" && t != nil:
		return scale(&r.Tier, t.Shapes, data.ShopShapes)
	case field == "material" && t != nil:
		return scale(&r.Material, t.Materials, data.ShopMaterials)
	case field == "bonus":
		r.Bonus = value
		return nil
	case field == "spell":
		r.Spell = value
		if value == "" {
			r.Power, r.Chance = 0, 0
		} else if r.Power == 0 {
			r.Power = 1
		}
		return nil
	}
	for _, n := range thingNumbers {
		if n.field != field {
			continue
		}
		v := int64(0)
		if value != "" {
			var err error
			if v, err = strconv.ParseInt(value, 10, 32); err != nil {
				return wordErr("editor.items.err.number", x.word(n.word), value)
			}
		}
		*n.of(r) = int32(v)
		return nil
	}
	return gone
}

// newThingEdit adds a thing made of the first weapon of the install, or of
// its first item, with that item's first tier and material and no magic.
func (s *mapInspectionEdits) newThingEdit(install []installItem) func(*mod.ItemData, map[string]mod.Strings) error {
	x := s.inspector
	return func(d *mod.ItemData, sets map[string]mod.Strings) error {
		var base installItem
		for _, it := range install {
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
}
