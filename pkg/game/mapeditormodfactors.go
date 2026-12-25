package game

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// itemsFactorsKey is the items page's choice of the material or tier whose
// factors it shows; the choice writes nothing.
const itemsFactorsKey = "factors"

// itemsNewMaterialKey is the items page's button that adds a material.
const itemsNewMaterialKey = "new.factor"

type factorAt = recordAt[mod.FactorRow]

// factorEntry is a material or a tier of the game on the items page: the id
// the page's keys name it by, its scale and place there, and its shown words.
type factorEntry struct {
	id, label string
	key       mod.FactorKey
	scale     data.ScaleTable
	place     int
}

// ownMaterialID is the id of the entry of the material key a mod adds.
func ownMaterialID(key string) string { return mod.MaterialFactors + "-own-" + key }

// factorEntries are the materials of t, itemTables of the draft, in the order
// the editor lists materials (materialOrder), then its tiers.
func (x *MapInspector) factorEntries(t *mapload.Table) []factorEntry {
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
			e := factorEntry{id: axis + "-" + cmp.Or(data.RowKey(name), strconv.Itoa(i)), key: mod.FactorKey{Scale: axis, Name: name}, scale: sc, place: i}
			if axis == mod.MaterialFactors {
				if e.label = x.materialText(t, i); data.OwnNumber(i) != 0 {
					e.id = ownMaterialID(name)
				}
			} else {
				e.label = x.scaleText(axis, sc, i)
			}
			e.label = fmt.Sprintf(x.word("editor.items.factor."+axis), e.label)
			out = append(out, e)
		}
	}
	add(mod.MaterialFactors, t.Materials, materialOrder(t.Materials))
	if t.Shapes != nil {
		var tiers []int
		for i := range min(maxTiers, t.Shapes.Len()) {
			tiers = append(tiers, i)
		}
		add(mod.TierFactors, t.Shapes, tiers)
	}
	return out
}

func (at *fieldAt) factorEntries() []factorEntry {
	return once(at, "factors", func() []factorEntry { return at.x.factorEntries(at.tables()) })
}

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
	pageKind: pageKind{name: "factor", ids: func(s *mapInspectionEdits, d mod.Data) []string {
		var ids []string
		for _, e := range s.inspector.factorEntries(s.inspector.itemTables(d)) {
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
		i := slices.IndexFunc(*held, func(r mod.FactorRow) bool {
			k := r.Key()
			return k.Scale == e.key.Scale && data.SameName(k.Name, e.key.Name)
		})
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

// newOwnMaterial adds a material of the mod: a free key, the page's word for
// one in every language, and the base the game counts most items by.
func newOwnMaterial(at *pageAt) error {
	t := at.x.contextBase().table
	if t == nil || t.Materials == nil {
		return wordErr("editor.tables.none")
	}
	key := mod.RecordKey(mod.MaterialFactors, func(k string) bool { return materialPlace(at.tables().Materials, k) >= 0 || ownItem(at.d.Items, k) })
	r := mod.FactorRow{Added: key, Base: t.Materials.EntryName(data.ModItemMaterial), NameKey: makeTextKey(at.d.Strings, "material."+key)}
	r.SetField("name")
	r.SetField("base")
	for _, l := range textLanguages() {
		at.d.Strings[l][r.NameKey] = words.For(l).Text("editor.items.factor.new")
	}
	at.d.Factors.Rows = append(at.d.Factors.Rows, r)
	at.s.factor = ownMaterialID(key)
	return nil
}

// materialUsers are the records of the mod that name the material it adds
// under key, single pairs apart: a finished thing, the gear of a mission row's
// party or adjusted character and of a character row, and a shop row's things.
func materialUsers(at *factorAt, key string) ([]string, error) {
	var users []string
	add := func(names []string, place string) {
		if mod.NamesMaterial(names, key) && !slices.Contains(users, place) {
			users = append(users, place)
		}
	}
	for _, r := range at.d.Items.Of(mod.ItemThing) {
		if data.SameName(r.Material, key) {
			users = append(users, itemPlaceName(r.Name, r.Key))
		}
	}
	if at.project == nil {
		return users, nil
	}
	for _, m := range at.project.Missions {
		place := mod.MissionsFile + " " + m.RowID()
		for _, g := range m.Party {
			add(g.Names(), place)
		}
		for _, a := range m.Adjust {
			add(a.Names(), place)
		}
	}
	for _, r := range at.project.Towns {
		add(r.Row.Things, fmt.Sprintf(at.x.word("editor.globals.use.offer"), mod.TownsFile, r.Table, r.Key()))
	}
	held, err := at.s.heldRows(at.project, at.s.itemNames, mod.CharactersFile)
	if err != nil {
		return nil, err
	}
	for _, r := range held.Characters.Rows {
		add(r.Names(), mod.CharactersFile+" "+cmp.Or(r.Key, r.Target))
	}
	return users, nil
}

// removeOwnMaterial takes a material out of the mod with the material records
// that name it; one another record names stays (materialUsers).
func removeOwnMaterial(at *factorAt) error {
	key := at.r.Added
	users, err := materialUsers(at, key)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		e, _ := at.factorEntry(at.id)
		return wordErr("editor.items.err.used", e.label, strings.Join(users, ", "))
	}
	at.d.Items.Rows = slices.DeleteFunc(at.d.Items.Rows, func(r mod.ItemRow) bool { return r.Kind == mod.ItemMaterial && data.SameName(r.Material, key) })
	at.d.Factors.Rows = slices.DeleteFunc(at.d.Factors.Rows, func(r mod.FactorRow) bool { return r.Added == key })
	return nil
}

// ownFactorRows are the word and the base of a material the mod adds, before
// its factors, and removeFactorRow its removal, after them.
func ownFactorRows() []fieldRow[mod.FactorRow] {
	added := func(r *mod.FactorRow) bool { return r.Added != "" }
	base := scaleRow("base", "factor.base", func(t *mapload.Table) data.ScaleTable { return t.Materials }, func(r *mod.FactorRow) *string { return &r.Base },
		func(sc data.ScaleTable) []int {
			return slices.DeleteFunc(materialOrder(sc), func(i int) bool { return data.OwnNumber(i) != 0 || sc.EntryName(i) == "" })
		}, (*MapInspector).materialText)
	base.when = added
	return []fieldRow[mod.FactorRow]{
		{key: "name.", word: "factor.name", when: added, show: func(at *factorAt) shown {
			return at.langs(func(l string) string { return at.d.Strings[l][at.r.NameKey] })
		}, set: func(at *factorAt) error {
			return at.itemNameText(keyText{sets: at.d.Strings, key: &at.r.NameKey, base: "material." + at.r.Added}.set)
		}},
		base,
	}
}

func removeFactorRow() fieldRow[mod.FactorRow] {
	return fieldRow[mod.FactorRow]{key: "remove", when: func(r *mod.FactorRow) bool { return r.Added != "" }, show: (*factorAt).action, set: removeOwnMaterial}
}

func factorRows() []fieldRow[mod.FactorRow] {
	rows := ownFactorRows()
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
	return append(rows, removeFactorRow())
}
