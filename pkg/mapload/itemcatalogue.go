package mapload

import (
	"fmt"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

type itemCatalogue struct {
	slots            map[string][]rules.ItemChoice
	rows             map[string]*scriptRow
	tiers, materials []rules.ItemChoice
	byTier           map[string][]rules.ItemChoice
	pairs            map[data.ItemCode]bool
}

type scriptRow struct {
	tiers, materials []rules.ItemChoice
	byTier           map[string][]rules.ItemChoice
	row              data.CatalogueRow
}

func (s *scriptWords) choices() *itemCatalogue {
	s.catalogueOnce.Do(func() { s.catalogue.load(s.table) })
	return &s.catalogue
}

func (c *itemCatalogue) load(t *Table) {
	c.slots = map[string][]rules.ItemChoice{"": nil}
	for _, slot := range mod.EquipmentSlots() {
		c.slots[slot.Name] = nil
	}
	for _, p := range mod.CommonPositions() {
		c.slots[p.Key] = nil
	}
	if t == nil || t.Materials == nil || t.Shapes == nil {
		return
	}
	for key := range t.Mods.WearPositions {
		c.slots[key] = nil
	}
	c.rows = map[string]*scriptRow{}
	c.pairs = map[data.ItemCode]bool{}
	c.byTier = map[string][]rules.ItemChoice{}
	for i := range min(t.Shapes.Len(), data.CodeShapes) {
		if name := t.Shapes.EntryName(i); name != "" {
			c.tiers = append(c.tiers, rules.ItemChoice{Axis: "tier", Word: name, Place: i})
		}
	}
	for i := range data.Materials(t.Materials) {
		if name := t.Materials.EntryName(i); name != "" {
			c.materials = append(c.materials, rules.ItemChoice{Axis: "material", Word: name, Place: i})
		}
	}
	used := map[data.PairKey]bool{}
	for _, src := range []struct {
		rows  data.Collection
		class data.ShopClass
	}{
		{t.Armors, data.ArmorShopClass}, {t.Shields, data.ShieldShopClass}, {t.Weapons, data.WeaponShopClass},
	} {
		for row := range data.CatalogueRows(src.rows, src.class) {
			key := rowKey(row.Name)
			if c.rows[key] != nil {
				continue
			}
			var first data.ItemCode
			r := &scriptRow{row: row, byTier: map[string][]rules.ItemChoice{}}
			c.rows[key] = r
			// RowPairs includes tiers beyond the shop masks.
			for shape, material := range data.RowPairs(src.rows, row.Row) {
				code := row.Code(shape, material)
				if code.D() == row.Row && code.Family().Equipment() {
					c.pairs[code] = true
				}
			}
			materials := map[int]bool{}
			for _, tier := range c.tiers {
				for _, m := range c.materials {
					code := row.Code(tier.Place, m.Place)
					if !c.pairs[code] || code.D() != row.Row {
						continue
					}
					if first == 0 {
						first = code
					}
					r.byTier[tier.Word] = append(r.byTier[tier.Word], m)
					materials[m.Place] = true
					used[data.PairKey{Shape: tier.Place, Material: m.Place}] = true
				}
				if len(r.byTier[tier.Word]) > 0 {
					r.tiers = append(r.tiers, tier)
				}
			}
			if first == 0 {
				continue
			}
			for _, m := range c.materials {
				if materials[m.Place] {
					r.materials = append(r.materials, m)
				}
			}
			entry := rules.ItemChoice{Axis: "row", Word: row.Name}
			if code := row.Code(data.ModItemShape, data.ModItemMaterial); OwnItem(t, code) {
				entry.Place = int(code)
			}
			slot := slotWord(t, first)
			c.slots[""] = append(c.slots[""], entry)
			if slot != "" {
				c.slots[slot] = append(c.slots[slot], entry)
			}
		}
	}
	for _, tier := range c.tiers {
		for _, m := range c.materials {
			if used[data.PairKey{Shape: tier.Place, Material: m.Place}] {
				c.byTier[tier.Word] = append(c.byTier[tier.Word], m)
			}
		}
	}
}

func rowKey(word string) string { return strings.ReplaceAll(word, "_", " ") }

func choiceOf(list []rules.ItemChoice, word string) (rules.ItemChoice, bool) {
	for _, entry := range list {
		if data.SameName(entry.Word, word) {
			return entry, true
		}
	}
	return rules.ItemChoice{}, false
}

func (s *scriptWords) KnownChoice(axis, word string) bool {
	c := s.choices()
	switch axis {
	case "slot":
		_, ok := c.slots[word]
		return word != "" && ok
	case "row":
		return c.rows[rowKey(word)] != nil
	case "tier":
		_, ok := choiceOf(c.tiers, word)
		return ok
	case "material":
		_, ok := choiceOf(c.materials, word)
		return ok
	}
	return false
}

func (s *scriptWords) ItemList(axis, filter, tier string) ([]rules.ItemChoice, error) {
	c := s.choices()
	if axis == "row" {
		rows, ok := c.slots[filter]
		if !ok {
			return nil, fmt.Errorf("unknown slot %q", filter)
		}
		return rows, nil
	}
	tiers, materials, byTier := c.tiers, c.materials, c.byTier
	if filter != "" {
		row := c.rows[rowKey(filter)]
		if row == nil {
			return nil, fmt.Errorf("unknown row %q", filter)
		}
		tiers, materials, byTier = row.tiers, row.materials, row.byTier
	}
	if axis == "tier" {
		return tiers, nil
	}
	if tier == "" {
		return materials, nil
	}
	entry, ok := choiceOf(c.tiers, tier)
	if !ok {
		return nil, fmt.Errorf("unknown tier %q", tier)
	}
	return byTier[entry.Word], nil
}

func (s *scriptWords) MissingPair(word string) (missing, bare bool) {
	c := s.choices()
	_, bare = c.rows[rowKey(word)]
	item, ok := itemBeforeMasks(word, s.table, rowsOnly, nil)
	if !ok || item.Empty() {
		return bare, bare
	}
	code := CodeOf(item)
	return code.Family().Equipment() && !c.pairs[code], bare
}

func (s *scriptWords) FindItem(name, tier, material string) string {
	if tier == "" && material == "" {
		if item, ok := s.Named(name); ok && !item.Empty() {
			return name
		}
		return ""
	}
	c := s.choices()
	row := c.rows[rowKey(name)]
	if row == nil {
		return ""
	}
	if tier == "" {
		tier = "Common"
	}
	if material == "" {
		material = "None"
	}
	shape, ok := choiceOf(row.tiers, tier)
	if !ok {
		return ""
	}
	m, ok := choiceOf(row.byTier[shape.Word], material)
	if !ok {
		return ""
	}
	code := row.row.Code(shape.Place, m.Place)
	base := sim.ItemInstance{Code: code.Word(), Own: code.Own()}
	for _, word := range rowItemWords(&base, s.table) {
		if item, ok := s.Named(word); ok && CodeOf(item) == code {
			return word
		}
	}
	return ""
}
