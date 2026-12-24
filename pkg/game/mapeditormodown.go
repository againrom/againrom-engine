package game

import (
	"fmt"
	"slices"
	"strconv"

	"againrom/pkg/data"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// ownKeep is the last answer of which palette choices are the mod's, for the
// workspace and the tables it was made of.
type ownKeep struct {
	workspace *editorWorkspaceState
	table     *mapload.Table
	kinds     map[string]map[int64]ui.OwnPlace
}

// ModOwn is the choices of a palette the open mod holds a record of, each
// with the record's place in the mod; none for a map of no mod.
func (s *mapInspectionEdits) ModOwn(kind string) map[int64]ui.OwnPlace {
	if !s.InMod() || s.inspector.table == nil {
		return nil
	}
	if k := &s.ownKeep; k.kinds == nil || k.workspace != s.workspace || k.table != s.inspector.table {
		*k = ownKeep{workspace: s.workspace, table: s.inspector.table, kinds: s.modOwn()}
	}
	return s.ownKeep.kinds[kind]
}

func (s *mapInspectionEdits) modOwn() map[string]map[int64]ui.OwnPlace {
	out := map[string]map[int64]ui.OwnPlace{}
	d, err := s.projectOrOpen()
	if err != nil {
		return out
	}
	for _, o := range []struct {
		kind, scope string
		page        *pageRows
		values      func(s *mapInspectionEdits, d mod.Data, own func(v int64, key, id string))
	}{
		// A creature of the mod opens on its own page before a change of it.
		{"identity", ui.ModCreaturesScope, &creaturesRows, (*mapInspectionEdits).ownCreatures},
		{"identity", ui.ModCharactersScope, &charactersRows, (*mapInspectionEdits).ownPeople},
		{"kind", ui.ModStructuresScope, &structuresRows, (*mapInspectionEdits).ownStructures},
		{"item", ui.ModItemsScope, &itemsRows, (*mapInspectionEdits).ownItems},
		{ui.OwnTerrain, ui.ModTerrainScope, &terrainRows, (*mapInspectionEdits).ownTerrain},
		{ui.OwnObject, ui.ModObjectsScope, &objectsRows, (*mapInspectionEdits).ownObjects},
	} {
		page, err := s.pageOver(o.page, d)
		if err != nil {
			continue
		}
		if out[o.kind] == nil {
			out[o.kind] = map[int64]ui.OwnPlace{}
		}
		o.values(s, *page.d, func(v int64, key, id string) {
			if _, held := out[o.kind][v]; !held {
				out[o.kind][v] = ui.OwnPlace{Page: ui.ModPageName(o.scope), Key: key, ID: id}
			}
		})
	}
	return out
}

// ownCreatures are the mod's creatures, one copied from the other game under
// the value its palette cell has.
func (s *mapInspectionEdits) ownCreatures(d mod.Data, own func(v int64, key, id string)) {
	rows := d.Creatures.Creatures
	written := s.otherCreatureWritten(s.otherCreatures())
	for i, r := range rows {
		v, ok := s.modCreatureIdentity(rows, r.Key)
		if !ok || r.Off {
			continue
		}
		if other, copied := written[v]; copied {
			v = other
		}
		own(v, fmt.Sprintf("creature.%d", i), r.Key)
	}
}

// ownPeople are the people and the creatures the mod's character records
// change. A character the mod adds is no choice of a map: missions name it by
// its key, and the row it is built from stays the game's.
func (s *mapInspectionEdits) ownPeople(d mod.Data, own func(v int64, key, id string)) {
	x := s.inspector
	x.identityChoices(s.mission())
	for i, r := range d.Characters.Rows {
		if r.Off || r.Target == "" {
			continue
		}
		tg, _, rows := templateTargetOf(x.table, r.Target)
		for v, id := range x.identities {
			// A family of rows is a choice for each of its tiers.
			if tier := slices.Index(rows, id.Row); tier >= 0 && (id.Kind == mapload.UnitCreature) == tg.creature {
				own(v, fmt.Sprintf("character.%d", i), fmt.Sprintf("%s/%d", r.Target, tier))
			}
		}
	}
}

// ownStructures are the mod's structure classes, one copied from the other
// game under the value its palette cell has.
func (s *mapInspectionEdits) ownStructures(d mod.Data, own func(v int64, key, id string)) {
	rows, other := d.Structures.Structures, s.otherStructureRowValues(s.otherStructureChoices())
	ordinals := mod.StructureIDs(d.Structures)
	for i, r := range rows {
		if _, held := ordinals[r.Key]; !held || r.Off {
			continue
		}
		v, err := s.inspector.otherStructureRowID(rows, r.Key)
		if err != nil {
			continue
		}
		if id, copied := other[v]; copied {
			v = otherStructureValue(id)
		}
		own(v, fmt.Sprintf("structure.%d", i), r.Key)
	}
}

// ownObjects are the mod's object classes by the code a cell takes.
func (s *mapInspectionEdits) ownObjects(d mod.Data, own func(v int64, key, id string)) {
	base, ordinals := s.inspector.contextBase(), mod.ObjectIDs(d.Objects)
	if base.statics == nil {
		return
	}
	ids, err := modClassIDs(firstFreeObjectID(base.statics), len(ordinals), "objects", false)
	if err != nil {
		return
	}
	for i, r := range d.Objects.Objects {
		if ord, held := ordinals[r.Key]; held && !r.Off {
			own(int64(ids[ord]), fmt.Sprintf("object.%d", i), r.Key)
		}
	}
}

// ownTerrain are the mod's tile groups by the class the brush paints.
func (s *mapInspectionEdits) ownTerrain(d mod.Data, own func(v int64, key, id string)) {
	for _, r := range d.Terrain.Groups {
		own(int64(mapedit.GroupBrush(r.Group)), fmt.Sprintf("%s.%d", groundKind, r.Group), strconv.Itoa(r.Group))
	}
}

// ownItems are the items of the rows the mod adds and the tiers and
// materials it allows for a row.
func (s *mapInspectionEdits) ownItems(d mod.Data, own func(v int64, key, id string)) {
	t := s.inspector.table
	for _, r := range d.Items.Rows {
		if r.Key == "" {
			continue
		}
		for _, m := range mapload.RowItems(t, r.Key) {
			key, code := r.Kind.Table()+"."+r.Key, data.ItemCode(m.Code)
			own(int64(code), key, fmt.Sprintf("%s/%d", key, itemCellValue(code.C(), code.A())))
		}
	}
	for _, code := range s.inspector.modPairCodes() {
		rows := map[data.ItemFamily]data.Collection{data.ItemWeapon: t.Weapons, data.ItemShield: t.Shields, data.ItemArmour: t.Armors}[code.Family()]
		if rows == nil {
			continue
		}
		for i, m := range d.Items.Of(mod.ItemMaterial) {
			if m.Allow && m.Item == rows.EntryName(code.D()) && itemRecordCell(t, m) == itemCellValue(code.C(), code.A()) {
				own(int64(code), fmt.Sprintf("material.%d", i), fmt.Sprintf("%s/%d", m.Item, itemCellValue(code.C(), code.A())))
			}
		}
	}
}
