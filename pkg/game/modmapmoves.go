package game

import (
	"maps"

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

// usesForeignKey reports whether any statement of inSet names a key whose
// owner (first stater in load order) is outside inSet.
func usesForeignKey[R any](rows []R, modOf, keyOf func(R) string, inSet map[string]bool) bool {
	owner := map[string]string{}
	for _, r := range rows {
		m, k := modOf(r), keyOf(r)
		if _, ok := owner[k]; !ok {
			owner[k] = m
		}
		if inSet[m] && !inSet[owner[k]] {
			return true
		}
	}
	return false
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

// itemSwitchedOffOutside reports whether a mod outside inSet switches off an
// added item row whose owner is inside inSet.
func itemSwitchedOffOutside(d mod.ItemData, owner map[string]string, inSet map[string]bool) bool {
	for _, c := range d.Changes {
		if c.Off != nil && *c.Off {
			if own, ok := owner[c.Item]; ok && inSet[own] && !inSet[c.Mod] {
				return true
			}
		}
	}
	return false
}

// classMoves maps each class id of inSet's rows from its number in inSet to
// its number in all rows, using modClassIDs for both.
func classMoves[R any](rows []R, modOf func(R) string, ordinals func([]R) map[string]int,
	first int, noun string, behaviour bool, inSet map[string]bool) map[int]int {
	if len(rows) == 0 {
		return nil
	}
	var sub []R
	for _, r := range rows {
		if inSet[modOf(r)] {
			sub = append(sub, r)
		}
	}
	if len(sub) == 0 {
		return nil
	}
	allOrd := ordinals(rows)
	allIDs, err := modClassIDs(first, len(allOrd), noun, behaviour)
	if err != nil {
		return nil
	}
	setOrd := ordinals(sub)
	setIDs, err := modClassIDs(first, len(setOrd), noun, behaviour)
	if err != nil {
		return nil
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
	return out
}

func itemFirstNumbers(codes []mapload.ModItemCode) map[mapload.ModItemCounter]int {
	first := map[mapload.ModItemCounter]int{}
	for _, e := range codes {
		if _, ok := first[e.Counter]; !ok {
			first[e.Counter] = int(alm.ItemIndex(e.Code))
		}
	}
	return first
}

func itemMovesFor(codes []mapload.ModItemCode, first map[mapload.ModItemCounter]int, inSet map[string]bool) map[alm.ItemKey]alm.ItemKey {
	if len(codes) == 0 {
		return nil
	}
	next := maps.Clone(first)
	var out map[alm.ItemKey]alm.ItemKey
	for _, e := range codes {
		if !inSet[e.Mod] {
			continue
		}
		whole := alm.ItemKeyOf(e.Code)
		var setIndex uint8
		switch e.Counter {
		case mapload.ModItemCounterCarried:
			n := next[e.Counter]
			code, ok := nextTreasureCode(&n)
			if !ok {
				continue
			}
			next[e.Counter] = n
			setIndex = alm.ItemIndex(uint16(code))
		default:
			setIndex = uint8(next[e.Counter])
			next[e.Counter]++
		}
		from := alm.ItemKey{Class: whole.Class, Index: setIndex}
		if from != whole {
			if out == nil {
				out = map[alm.ItemKey]alm.ItemKey{}
			}
			out[from] = whole
		}
	}
	return out
}

// modMapMoves builds, per mod id, the map moves from each mod's requires set
// to the whole set across creatures, structures and recorded item allocations.
func (f *FrontEnd) modMapMoves(d mod.Data, items []mapload.ModItemCode) map[string]alm.Moves {
	firstUnit, _, hasUnits := creatureClassKind.open(f)
	firstStruct, _, hasStructs := structureClassKind.open(f)
	firstItem := itemFirstNumbers(items)
	itemStmts, itemOwner := itemStatements(d.Items)

	mods := map[string]bool{}
	for _, id := range d.Missions.MapMods() {
		mods[id] = true
	}
	for _, c := range d.Creatures.Creatures {
		mods[c.Mod] = true
	}
	for _, s := range d.Structures.Structures {
		mods[s.Mod] = true
	}
	for _, e := range items {
		mods[e.Mod] = true
	}

	out := map[string]alm.Moves{}
	for id := range mods {
		inSet := modSet(id, d.Missions.Requires)
		if usesForeignKey(d.Creatures.Creatures, func(c mod.Creature) string { return c.Mod }, func(c mod.Creature) string { return c.Key }, inSet) ||
			usesForeignKey(d.Structures.Structures, func(s mod.Structure) string { return s.Mod }, func(s mod.Structure) string { return s.Key }, inSet) ||
			usesForeignKey(itemStmts, func(s keyStatement) string { return s.mod }, func(s keyStatement) string { return s.key }, inSet) ||
			itemSwitchedOffOutside(d.Items, itemOwner, inSet) {
			continue
		}
		var mv alm.Moves
		if hasUnits {
			mv.Units = classMoves(d.Creatures.Creatures,
				func(c mod.Creature) string { return c.Mod },
				func(rows []mod.Creature) map[string]int { return mod.CreatureIDs(mod.CreatureData{Creatures: rows}) },
				firstUnit, creatureClassKind.noun, creatureClassKind.behaviour, inSet)
		}
		if hasStructs {
			mv.Structures = classMoves(d.Structures.Structures,
				func(s mod.Structure) string { return s.Mod },
				func(rows []mod.Structure) map[string]int {
					return mod.StructureIDs(mod.StructureData{Structures: rows})
				},
				firstStruct, structureClassKind.noun, structureClassKind.behaviour, inSet)
		}
		mv.Items = itemMovesFor(items, firstItem, inSet)
		if !mv.Empty() {
			out[id] = mv
		}
	}
	return out
}

// mapsOfOwnContent is the missions of d with each mod's maps translated from
// its requires set's numbers to the whole set's numbers in one pass.
func (f *FrontEnd) mapsOfOwnContent(d mod.Data) mod.MissionData {
	var items []mapload.ModItemCode
	if f.Table != nil {
		items = f.Table.Mods.ItemCodes
	}
	moves := f.modMapMoves(d, items)
	if len(moves) == 0 {
		if f.Table != nil {
			f.Table.Mods.MovedStructures = nil
		}
		return d.Missions
	}
	var movedTo map[uint16]bool
	out := d.Missions.WithMapBytes(func(modID string, b []byte) []byte {
		mv := moves[modID]
		if mv.Empty() {
			return b
		}
		format := alm.FormatOf(b)
		if f.Archives != nil {
			format = alm.FormatNamed(f.Archives.Game().Edition().MapFormat)
		}
		// A map that does not open is refused by the mission's own check.
		doc, err := alm.OpenDocument(b, format)
		if err == nil && doc.Move(mv) == nil {
			for _, to := range mv.Structures {
				if movedTo == nil {
					movedTo = map[uint16]bool{}
				}
				movedTo[uint16(to)] = true
			}
			return doc.Write()
		}
		return b
	})
	if f.Table != nil {
		f.Table.Mods.MovedStructures = movedTo
	}
	return out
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
		mapClass := uint16(uint8(objects[st.ID].Kind))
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
