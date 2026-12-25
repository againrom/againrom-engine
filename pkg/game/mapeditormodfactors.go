package game

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// itemsFactorsKey is the items page's choice of the material or tier whose
// factors it shows; the choice writes nothing.
const itemsFactorsKey = "factors"

type factorAt = recordAt[mod.FactorRow]

// factorEntry is a material or a tier of the game on the items page: the id
// the page's keys name it by, its scale and place there, and its shown words.
type factorEntry struct {
	id, label string
	key       mod.FactorKey
	scale     data.ScaleTable
	place     int
}

// factorEntries are the materials of the game in the order the editor lists
// materials (materialOrder), then its tiers.
func (x *MapInspector) factorEntries() []factorEntry {
	t := x.contextBase().table
	if t == nil {
		return nil
	}
	var out []factorEntry
	add := func(axis string, sc data.ScaleTable, places []int) {
		for _, i := range places {
			name := sc.EntryName(i)
			if name == "" {
				continue
			}
			out = append(out, factorEntry{id: axis + "-" + cmp.Or(data.RowKey(name), strconv.Itoa(i)), key: mod.FactorKey{Scale: axis, Name: name},
				label: fmt.Sprintf(x.word("editor.items.factor."+axis), x.scaleText(axis, sc, i)), scale: sc, place: i})
		}
	}
	add(mod.MaterialFactors, t.Materials, materialOrder(t.Materials, data.ShopMaterials))
	if t.Shapes != nil {
		var tiers []int
		for i := range min(maxTiers, t.Shapes.Len()) {
			tiers = append(tiers, i)
		}
		add(mod.TierFactors, t.Shapes, tiers)
	}
	return out
}

func (at *fieldAt) factorEntries() []factorEntry { return once(at, "factors", at.x.factorEntries) }

// factorEntry is the entry the id names; false for none.
func (at *fieldAt) factorEntry(id string) (factorEntry, bool) {
	entries := at.factorEntries()
	if i := slices.IndexFunc(entries, func(e factorEntry) bool { return e.id == id }); i >= 0 {
		return entries[i], true
	}
	return factorEntry{}, false
}

// chosenFactor is the id of the entry the page shows: the first until one is
// chosen.
func (at *fieldAt) chosenFactor() string {
	entries := at.factorEntries()
	if _, ok := at.factorEntry(at.s.factor); ok || len(entries) == 0 {
		return at.s.factor
	}
	return entries[0].id
}

// itemFactorPick is the choice of the material or tier, itemFactors the factors
// of it: one record an entry of the game, the mod's from its first factor.
var itemFactorPick = pageOwn("editor.items.", fieldRow[mod.Data]{key: itemsFactorsKey, word: "factor.pick", show: func(at *pageAt) shown {
	entries := at.factorEntries()
	if at.every || len(entries) == 0 {
		return nil
	}
	f, chosen := at.choice(0), at.chosenFactor()
	for i, e := range entries {
		f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(i+1), e.label))
		if e.id == chosen {
			f[0].Value = int64(i + 1)
		}
	}
	return f
}, press: func(at *fieldAt) (*ui.InspectionDocument, error) {
	entries := at.factorEntries()
	n, err := at.whole(1, len(entries), at.gone)
	if err == nil {
		at.s.factor = entries[n-1].id
	}
	return nil, err
}})

var itemFactors = &recordKind[mod.FactorRow]{words: "editor.items.",
	pageKind: pageKind{name: "factor", ids: func(s *mapInspectionEdits, _ mod.Data) []string {
		var ids []string
		for _, e := range s.inspector.factorEntries() {
			ids = append(ids, e.id)
		}
		return ids
	}},
	one: func(at *fieldAt) (string, string) {
		id := at.chosenFactor()
		return id, "factor." + id + "."
	},
	head: func(at *factorAt) string {
		e, _ := at.factorEntry(at.id)
		return e.label
	},
	own: func(at *factorAt) (any, bool) { return at.r, len(at.r.Fields) > 0 },
	find: func(at *fieldAt) *mod.FactorRow {
		e, ok := at.factorEntry(at.id)
		if !ok {
			return nil
		}
		held, made := &at.d.Factors.Rows, mod.NewFactorRow(e.key)
		i := slices.IndexFunc(*held, func(r mod.FactorRow) bool { return r.Key() == e.key })
		switch {
		case i >= 0:
			return &(*held)[i]
		case at.k.w != nil:
			// The record a step sets a factor of; the page drops one left
			// with none (itemsRows.after).
			*held = append(*held, made)
			return &(*held)[len(*held)-1]
		}
		return &made
	},
	rows: factorRows(),
}

func factorRows() []fieldRow[mod.FactorRow] {
	var rows []fieldRow[mod.FactorRow]
	for i, key := range mod.ItemFactors {
		word := "pair." + key
		if i == factorDamage {
			word = "factor.damage"
		}
		rows = append(rows, fieldRow[mod.FactorRow]{key: key, word: word, show: func(at *factorAt) shown {
			value := ""
			if v, ok := at.r.Factor(i); ok {
				value = mod.DecimalText(v)
			}
			e, _ := at.factorEntry(at.id)
			f := at.inherits(value, mod.DecimalText(data.Factor(e.scale, e.place, i)))
			f[0].Meaning = at.x.word("editor.items.factor.help")
			return f
		}, set: func(at *factorAt) error {
			if at.value == "" {
				at.r.ClearFactor(i)
				return nil
			}
			v, err := strconv.ParseFloat(strings.Replace(at.value, ",", ".", 1), 64)
			if err != nil {
				return wordErr("editor.items.err.factor", at.label(), at.value)
			}
			return at.r.SetFactor(i, v)
		}})
	}
	return rows
}
