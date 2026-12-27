package game

import (
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
	"againrom/pkg/words"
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
		{key: "spell", word: "thing.spell", show: func(at *itemRowAt) shown {
			held, spells := thingSpells(at)
			return at.choice(held, spells...)
		}, set: func(at *itemRowAt) error {
			r := at.r
			_, spells := thingSpells(at)
			n, err := strconv.ParseInt(at.value, 10, 64)
			i := slices.IndexFunc(spells, func(c ui.InspectionChoice) bool { return c.Value == n })
			if err != nil || i < 0 {
				return at.gone
			}
			if r.Spell = spells[i].Also; r.Spell == "" {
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
		limit       int64
		of          func(*mod.ItemRow) *int32
	}{{"power", "thing.power", mod.MaxCastPower, func(r *mod.ItemRow) *int32 { return &r.Power }}, {"chance", "thing.chance", mod.MaxCastChance, func(r *mod.ItemRow) *int32 { return &r.Chance }},
		{"price", "price", itemNumberMax("price"), itemPrice}, {"number", "thing.number", mod.ThingNumbers, func(r *mod.ItemRow) *int32 { return &r.Place }}} {
		rows = append(rows, fieldRow[mod.ItemRow]{key: n.field, word: n.word, help: "thing." + n.field + ".help", show: func(at *itemRowAt) shown {
			if v := *n.of(at.r); v != 0 {
				return withBounds(at.number(int64(v)), 1, n.limit)
			}
			return withBounds(at.typed(""), 1, n.limit)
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
	d, sets := &at.d.Items, at.d.Strings
	var base installItem
	for _, it := range at.install() {
		if thingBaseRow(it) && (base.name == "" || base.table != "weapon" && it.table == "weapon") {
			base = it
		}
	}
	t := at.tables()
	if base.name == "" || t == nil {
		return wordErr("editor.tables.none")
	}
	key := mod.RecordKey("thing", func(k string) bool { return ownItem(*d, k) })
	nameKey := makeTextKey(sets, "item."+key)
	for _, l := range textLanguages() {
		sets[l][nameKey] = words.For(l).Text("editor.items.thing.name")
	}
	code := data.ItemCode(base.code)
	d.Rows = append(d.Rows, mod.ItemRow{Kind: mod.ItemThing, Key: key, NameKey: nameKey, Base: base.name,
		Tier: t.Shapes.EntryName(code.C()), Material: t.Materials.EntryName(code.A())})
	s.chooseItemBase("thing:"+key, 0)
	return nil
}

// thingSpells are the spells a thing may cast, none first, each by the name
// the game shows with the name the items file writes beside it, and the value
// of the row's own. A spell the file names that the game lacks stays listed.
func thingSpells(at *itemRowAt) (int64, []ui.InspectionChoice) {
	x, held := at.x, int64(0)
	out := []ui.InspectionChoice{x.wordChoice(0, "editor.param.nospell")}
	for id := 1; id < rules.SpellNumberLimit; id++ {
		p, _ := rules.GameSpellOf(at.spellGame(), id)
		if p.Name == "" || rules.SpellBrought(at.spellGame(), id) && x.table.BroughtSpellName(id) == "" {
			continue
		}
		name := strings.ReplaceAll(p.Name, "_", " ")
		if at.r.Spell != "" && rules.SpellKey(at.r.Spell) == rules.SpellKey(p.Name) {
			held, name = int64(id), at.r.Spell
		}
		c := x.textChoice(int64(id), x.spellLabel(x.table, p.Name, id))
		c.Also = name
		out = append(out, c)
	}
	if at.r.Spell != "" && held == 0 {
		held = -1
		c := x.textChoice(held, at.r.Spell)
		c.Also = at.r.Spell
		out = append(out, c)
	}
	return held, out
}
