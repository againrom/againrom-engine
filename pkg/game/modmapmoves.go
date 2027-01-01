package game

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

type keyStatement struct {
	mod, key string
}

// modSet returns id together with every mod it requires, directly or through
// another. load-after edges are not included.
func modSet(id string, reqs mod.Precedence) map[string]bool {
	set := map[string]bool{id: true}
	stack := []string{id}
	for len(stack) > 0 {
		m := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, dep := range reqs[m] {
			if !set[dep] {
				set[dep] = true
				stack = append(stack, dep)
			}
		}
	}
	return set
}

// The first statement of a key in load order owns it.
func keyOwners[R any](rows []R, modOf, keyOf func(R) string) map[string]string {
	owner := map[string]string{}
	for _, r := range rows {
		k := keyOf(r)
		if _, ok := owner[k]; !ok {
			owner[k] = modOf(r)
		}
	}
	return owner
}

func foreignKey[R any](rows []R, modOf, keyOf func(R) string, inSet map[string]bool) *mod.WordRefusal {
	owner := keyOwners(rows, modOf, keyOf)
	for _, r := range rows {
		m, k := modOf(r), keyOf(r)
		if inSet[m] && !inSet[owner[k]] {
			return mod.Refuse("editor.mod.warn.foreignkey",
				fmt.Errorf("%s uses key %q from %s outside the required mods", m, k, owner[k]), m, k, owner[k])
		}
	}
	return nil
}

// itemStatements returns the item statements in load order (added rows, then
// changes and materials naming an added key) and the owner of each added key.
func itemStatements(d mod.ItemData) ([]keyStatement, map[string]string) {
	owner := map[string]string{}
	var stmts []keyStatement
	for _, r := range d.Rows {
		if r.Key == "" || r.Kind == mod.ItemMaterial {
			continue
		}
		if _, ok := owner[r.Key]; !ok {
			owner[r.Key] = r.Mod
		}
		stmts = append(stmts, keyStatement{mod: r.Mod, key: r.Key})
	}
	for _, c := range d.Changes {
		if _, ok := owner[c.Item]; ok {
			stmts = append(stmts, keyStatement{mod: c.Mod, key: c.Item})
		}
	}
	for _, r := range d.Rows {
		if r.Kind == mod.ItemMaterial {
			if _, ok := owner[r.Item]; ok {
				stmts = append(stmts, keyStatement{mod: r.Mod, key: r.Item})
			}
		}
	}
	return stmts, owner
}

// materialStatements returns the rows that add a material, then those that name
// an added one by its key.
func materialStatements(d mod.Data) []keyStatement {
	var added []string
	var stmts []keyStatement
	for _, r := range d.Factors.AddedMaterials() {
		added = append(added, r.Added)
		stmts = append(stmts, keyStatement{mod: r.Mod, key: r.Added})
	}
	for _, r := range d.Factors.Rows {
		if key, ok := factorName(added, r.Material); ok {
			stmts = append(stmts, keyStatement{mod: r.Mod, key: key})
		}
	}
	for _, r := range d.Items.Rows {
		if key, ok := factorName(added, r.Material); ok {
			stmts = append(stmts, keyStatement{mod: r.Mod, key: key})
		}
	}
	return stmts
}

func itemSwitchedOffOutside(d mod.ItemData, owner map[string]string, inSet map[string]bool) *mod.WordRefusal {
	for _, c := range d.Changes {
		if c.Off != nil && *c.Off {
			if own, ok := owner[c.Item]; ok && inSet[own] && !inSet[c.Mod] {
				return mod.Refuse("editor.mod.warn.itemoff",
					fmt.Errorf("%s disables item %q from %s", c.Mod, c.Item, own), c.Mod, c.Item, own)
			}
		}
	}
	return nil
}

// ownRows are the rows of inSet in the order their mods load when inSet alone
// is enabled: by the place of the row's mod in own, a mod's own rows keeping
// their order. An empty own leaves the order of rows as it is.
func ownRows[R any](rows []R, modOf func(R) string, inSet map[string]bool, own []string) []R {
	var out []R
	for _, r := range rows {
		if inSet[modOf(r)] {
			out = append(out, r)
		}
	}
	if len(own) == 0 {
		return out
	}
	rank := make(map[string]int, len(own))
	for i, id := range own {
		rank[id] = i
	}
	place := func(r R) int {
		if i, ok := rank[modOf(r)]; ok {
			return i
		}
		return len(own)
	}
	slices.SortStableFunc(out, func(a, b R) int { return cmp.Compare(place(a), place(b)) })
	return out
}

// classMoves maps each class id of inSet's rows from its number in inSet to
// its number in all rows, using modClassIDs for both.
func classMoves[R any](rows []R, modOf func(R) string, ordinals func([]R) map[string]int,
	first int, noun string, behaviour bool, inSet map[string]bool, own []string) (map[int]int, error) {
	sub := ownRows(rows, modOf, inSet, own)
	if len(sub) == 0 {
		return nil, nil
	}
	allOrd := ordinals(rows)
	allIDs, err := modClassIDs(first, len(allOrd), noun, behaviour)
	if err != nil {
		return nil, err
	}
	setOrd := ordinals(sub)
	setIDs, err := modClassIDs(first, len(setOrd), noun, behaviour)
	if err != nil {
		return nil, err
	}
	var out map[int]int
	for key, n := range setOrd {
		from, to := setIDs[n], allIDs[allOrd[key]]
		if from != to {
			if out == nil {
				out = map[int]int{}
			}
			out[from] = to
		}
	}
	return out, nil
}

func itemFirstNumbers(codes []mapload.ModItemCode) modItemNumbers {
	first := modItemNumbers{}
	for _, e := range codes {
		if _, ok := first[e.Counter]; !ok {
			first[e.Counter] = int(alm.ItemIndex(e.Code))
		}
	}
	return first
}

// itemMovesFor maps each added item of inSet from the code inSet alone gives it
// to the code all rows give it. Rows are taken phase by phase, by own inside one.
func itemMovesFor(codes []mapload.ModItemCode, first modItemNumbers, inSet map[string]bool, own []string, phase map[string]int) map[alm.ItemKey]alm.ItemKey {
	if len(codes) == 0 {
		return nil
	}
	alone := ownRows(codes, func(e mapload.ModItemCode) string { return e.Mod }, inSet, own)
	slices.SortStableFunc(alone, func(a, b mapload.ModItemCode) int { return cmp.Compare(phase[a.Key], phase[b.Key]) })
	next := maps.Clone(first)
	var out map[alm.ItemKey]alm.ItemKey
	for _, e := range alone {
		row, ok := next.take(e.Counter)
		if !ok {
			// A subset of the allocated rows always fits the same counters.
			continue
		}
		whole := alm.ItemKeyOf(e.Code)
		from := alm.ItemKey{Class: whole.Class, Index: uint8(row)}
		if from != whole {
			if out == nil {
				out = map[alm.ItemKey]alm.ItemKey{}
			}
			out[from] = whole
		}
	}
	return out
}

// materialMoves maps the number of each added material of inSet from its place
// in inSet alone to its place in all rows, matched by the material's key.
func materialMoves(rows []mod.FactorRow, t *mapload.Table, inSet map[string]bool, own []string) map[uint16]uint16 {
	whole := map[string]uint16{}
	for _, m := range addedMaterials(rows, t, 0) {
		if inSet[m.row.Mod] {
			whole[m.row.Added] = uint16(m.number)
		}
	}
	var out map[uint16]uint16
	modOf := func(r mod.FactorRow) string { return r.Mod }
	for _, m := range addedMaterials(ownRows(rows, modOf, inSet, own), t, 0) {
		to, ok := whole[m.row.Added]
		from := uint16(m.number)
		if !ok || from == to {
			continue
		}
		if out == nil {
			out = map[uint16]uint16{}
		}
		out[from] = to
	}
	return out
}

type modMapPlan struct {
	alm.Moves
	issues []*mod.WordRefusal
}

func (f *FrontEnd) modMapMoves(d mod.Data, items []mapload.ModItemCode) map[string]modMapPlan {
	firstUnit, _, hasUnits := creatureClassKind.open(f)
	firstStruct, _, hasStructs := structureClassKind.open(f)
	firstObject, _, hasObjects := objectClassKind.open(f)
	firstItem := itemFirstNumbers(items)
	itemStmts, itemOwner := itemStatements(d.Items)
	var materials []mod.FactorRow
	if f.Table != nil && f.Table.Materials != nil {
		materials = d.Factors.AddedMaterials()
	}
	materialStmts := materialStatements(d)
	// The item layer numbers the things after the other added rows, and the
	// registers' folders after the things.
	phase := map[string]int{}
	for _, r := range d.Items.Of(mod.ItemThing) {
		phase[r.Key] = 1
	}
	for _, r := range d.Documents.Registers {
		phase[mapload.FolderKey(r.ID)] = 2
	}

	out := map[string]modMapPlan{}
	for _, id := range d.Missions.MapMods() {
		inSet := modSet(id, d.Missions.Requires)
		own := d.Missions.OwnOrder[id]
		issue := foreignKey(d.Creatures.Creatures, func(c mod.Creature) string { return c.Mod }, creatureClassKind.key, inSet)
		if issue == nil {
			issue = foreignKey(d.Structures.Structures, func(s mod.Structure) string { return s.Mod }, structureClassKind.key, inSet)
		}
		if issue == nil {
			issue = foreignKey(d.Objects.Objects, func(o mod.Object) string { return o.Mod }, objectClassKind.key, inSet)
		}
		for _, rows := range [][]keyStatement{itemStmts, materialStmts} {
			if issue == nil {
				issue = foreignKey(rows, func(s keyStatement) string { return s.mod }, func(s keyStatement) string { return s.key }, inSet)
			}
		}
		if issue == nil {
			issue = itemSwitchedOffOutside(d.Items, itemOwner, inSet)
		}
		if issue != nil {
			out[id] = modMapPlan{issues: []*mod.WordRefusal{issue}}
			continue
		}
		// Missing registries are refused by setModClasses before play.
		var mv modMapPlan
		var err error
		if hasUnits {
			mv.Units, err = classMoves(d.Creatures.Creatures,
				func(c mod.Creature) string { return c.Mod },
				func(rows []mod.Creature) map[string]int { return mod.CreatureIDs(mod.CreatureData{Creatures: rows}) },
				firstUnit, creatureClassKind.noun, creatureClassKind.behaviour, inSet, own)
			if err != nil {
				mv.issues = append(mv.issues, mod.Refuse("editor.mod.warn.creaturelimit", err))
			}
		}
		if hasStructs {
			mv.Structures, err = classMoves(d.Structures.Structures,
				func(s mod.Structure) string { return s.Mod },
				func(rows []mod.Structure) map[string]int {
					return mod.StructureIDs(mod.StructureData{Structures: rows})
				},
				firstStruct, structureClassKind.noun, structureClassKind.behaviour, inSet, own)
			if err != nil {
				mv.issues = append(mv.issues, mod.Refuse("editor.mod.warn.structurelimit", err))
			}
		}
		if hasObjects {
			mv.Scenery, err = classMoves(d.Objects.Objects,
				func(o mod.Object) string { return o.Mod },
				func(rows []mod.Object) map[string]int { return mod.ObjectIDs(mod.ObjectData{Objects: rows}) },
				firstObject, objectClassKind.noun, objectClassKind.behaviour, inSet, own)
			if err != nil {
				mv.issues = append(mv.issues, mod.Refuse("editor.mod.warn.objectlimit", err))
			}
		}
		mv.Items = itemMovesFor(items, firstItem, inSet, own, phase)
		mv.Materials = materialMoves(materials, f.Table, inSet, own)
		if !mv.Empty() || len(mv.issues) != 0 {
			out[id] = mv
		}
	}
	return out
}

// mapsOfOwnContent is the missions of d with each mod's maps translated from
// its requires set's numbers to the whole set's numbers in one pass.
func (f *FrontEnd) mapsOfOwnContent(d mod.Data) (mod.MissionData, mod.Warnings) {
	var items []mapload.ModItemCode
	if f.Table != nil {
		items = f.Table.Mods.ItemCodes
	}
	moves := f.modMapMoves(d, items)
	if len(moves) == 0 {
		if f.Table != nil {
			f.Table.Mods.MovedStructures = nil
		}
		return d.Missions, nil
	}
	var movedTo map[uint16]bool
	var warnings mod.Warnings
	out := d.Missions.WithMapBytes(func(m mod.Mission) []byte {
		warn := func(issue *mod.WordRefusal) {
			log := itemFileError(m.Mod, m.File, m.Line, "map %s: could not remap numbers: %v", m.Map, issue)
			warnings = append(warnings, mod.Refuse("editor.mod.warn.mapnumbers", log, m.Mod, m.Map, issue))
		}
		mv, b := moves[m.Mod], m.MapBytes
		for _, issue := range mv.issues {
			warn(issue)
		}
		if mv.Empty() {
			// With identical numbers there is nothing to rewrite.
			return b
		}
		format := alm.FormatOf(b)
		if f.Archives != nil {
			format = alm.FormatNamed(f.Archives.Game().Edition().MapFormat)
		}
		doc, err := alm.OpenDocument(b, format)
		if err != nil {
			warn(mod.Refuse("editor.mod.warn.mapread", err))
			return b
		}
		if err := doc.Move(mv.Moves); err != nil {
			warn(mod.Refuse("editor.mod.warn.mapmove", err))
			return b
		}
		for _, to := range mv.Structures {
			if movedTo == nil {
				movedTo = map[uint16]bool{}
			}
			movedTo[uint16(to)] = true
		}
		return doc.Write()
	})
	if f.Table != nil {
		f.Table.Mods.MovedStructures = movedTo
	}
	return out, warnings
}

// restoreMovedStructureRecords keeps a mission save made by an older version
// drawing the structure classes its restored world holds where this load moved
// the map's class to another number.
func restoreMovedStructureRecords(ms *Mission, table *mapload.Table, v *ui.Viewer) {
	if v == nil || ms == nil || ms.Map == nil || ms.World == nil || table == nil || len(table.Mods.MovedStructures) == 0 {
		return
	}
	if _, _, present := ms.World.SavedStructures(); present {
		return
	}
	moved := table.Mods.MovedStructures
	objects := ms.Map.Objects
	var records []terrain.StructureRecord
	for _, st := range ms.World.Structures() {
		if st.Kind == 0 || uint64(st.ID) >= uint64(len(objects)) {
			continue
		}
		mapClass := uint16(uint8(objects[st.ID].LoadKind()))
		if !moved[mapClass] || st.Kind == mapClass {
			continue
		}
		if records == nil {
			records = StructureRecords(objects)
		}
		records[st.ID].Key = records[st.ID].Key&^0xff | uint32(uint8(st.Kind))
	}
	if records != nil {
		v.SetStructureRecords(records)
	}
}
