package game

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"reflect"
	"slices"
	"testing"
	"unsafe"

	"againrom/pkg/sim"
)

// adoptLoadedAllocator gives w the runtime-id bits no object carries that
// loaded holds, and returns w. A LOAD rebuilds those bits from the file it
// reads (SAV-1371), not from the World that wrote the file: a Sack
// constructor's bit and an Item's mark are the file's, so a World that picked
// up a Sack since its own LOAD holds a bit the next LOAD does not. Every other
// field of w stays, so a comparison against loaded still covers every carried
// id, and play continued from w allocates as play continued from loaded. A
// first-game LOAD also leaves no building caster (UNIT-615), so w drops its own.
func adoptLoadedAllocator(t testing.TB, w, loaded *sim.World) *sim.World {
	t.Helper()
	marks := loaded.RuntimeIDMarks()
	records := make([]sim.RuntimeIDLoad, len(marks))
	for i, id := range marks {
		records[i] = sim.RuntimeIDLoad{Saved: uint32(id)}
	}
	w.RestoreRuntimeIDs(records)
	if !w.SavesBuildingCasters() {
		w.DeclareBuildingCasters(nil)
	}
	return holdGroundRows(w, loaded)
}

// holdGroundRows is w for a comparison with loaded, the LOAD of its own SAVE: a
// World without cell planes, with the baseline row a LOAD builds for each cell
// entry of the file (SAV-CELLENTRY-582) where w has no row for the cell. A nil
// loaded gives the entries a SAVE writes now, the cells of the actors and
// Sacks. No installed game makes a World without planes. The fixture's ground
// has the engine's default cost and is open but for the map's border of eight
// cells. The played World w is not changed.
func holdGroundRows(w, loaded *sim.World) *sim.World {
	if _, planes := w.SavedCellPlanes(); planes {
		return w
	}
	var cells []uint16
	if loaded != nil {
		_, rows, _ := loaded.SavedStructures()
		for _, row := range rows {
			if !row.HasStructure {
				cells = append(cells, row.Cell)
			}
		}
	} else {
		for _, e := range w.Entities() {
			if !e.CorpseRemoved() {
				cells = append(cells, uint16(e.Y)<<8|uint16(uint8(e.X)))
			}
		}
		for _, s := range w.Sacks() {
			cells = append(cells, uint16(s.Y)<<8|uint16(uint8(s.X)))
		}
	}
	_, held, _ := w.SavedStructures()
	bounds := w.Bounds()
	for _, cell := range cells {
		static, x, y := uint8(0), int32(cell&255), int32(cell>>8)
		if x < 8 || y < 8 || x >= bounds.Width-8 || y >= bounds.Height-8 {
			static = 7
		}
		if !slices.ContainsFunc(held, func(h sim.SavedStructureCell) bool { return h.Cell == cell }) {
			held = append(held, sim.SavedStructureCell{Cell: cell, BaselineCost: 8, BaselineStatic: static})
		}
	}
	slices.SortFunc(held, func(a, b sim.SavedStructureCell) int { return cmp.Compare(a.Cell, b.Cell) })
	copied := *w
	field := reflect.ValueOf(&copied).Elem().FieldByName("savedStructureCells")
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(held))
	return &copied
}

// insertFixtureRuntimeIDs gives every on-map actor of a test-built World a
// runtime id in entity order, as mission entry gives a map's actors theirs.
// A body keeps its id until its last decay stage removes it (SAV-1370).
func insertFixtureRuntimeIDs(w *sim.World) *sim.World {
	var ids []sim.EntityID
	for _, e := range w.Entities() {
		ids = append(ids, e.ID)
	}
	w.InsertActorRuntimeIDs(ids)
	return w
}

// beforeWalkRefreshForm peels the outermost walk-refresh wrapper (version 145,
// tag WLK1: section, uint32 span, base version, tag) off a World form. Every
// older form held none, so the peel drops the section's records.
func beforeWalkRefreshForm(t *testing.T, form []byte) []byte {
	t.Helper()
	form = beforeItemSpeedForm(t, form)
	if len(form) == 0 || form[0] != 145 {
		return form
	}
	end := len(form)
	if end < 47 || string(form[end-4:]) != "WLK1" || form[end-5] >= 145 {
		t.Fatal("invalid walk-refresh wrapper")
	}
	span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
	if span > uint64(end-9-38) {
		t.Fatal("invalid walk-refresh span", span)
	}
	base := form[end-5]
	form = bytes.Clone(form[:end-9-int(span)])
	form[0] = base
	return form
}

// beforeItemSpeedForm peels the item speed wrapper (version 158, tag ISP1)
// a World holding a native Human's stored item part writes outermost.
func beforeItemSpeedForm(t *testing.T, form []byte) []byte {
	t.Helper()
	if len(form) == 0 || form[0] != 158 {
		return form
	}
	end := len(form)
	if end < 47 || string(form[end-4:]) != "ISP1" || form[end-5] >= 158 {
		t.Fatal("invalid item speed wrapper")
	}
	span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
	if span == 0 || span%8 != 0 || span > uint64(end-9-38) {
		t.Fatal("invalid item speed span", span)
	}
	base := form[end-5]
	form = bytes.Clone(form[:end-9-int(span)])
	form[0] = base
	return form
}

// beforeRuntimeIDForm peels the outer runtime-id wrapper (version 128, tag
// RID1: section, uint32 span, base version, tag) off a World form.
func beforeRuntimeIDForm(t *testing.T, form []byte) []byte {
	t.Helper()
	form = beforeDeadRankForm(t, beforeWalkRefreshForm(t, form))
	if len(form) == 0 || form[0] != 128 {
		return beforeWalkClaimForm(t, form)
	}
	end := len(form)
	if end < 47 || string(form[end-4:]) != "RID1" || form[end-5] >= 128 {
		t.Fatal("invalid runtime-id wrapper")
	}
	span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
	if span < 8 || span > uint64(end-9-38) {
		t.Fatal("invalid runtime-id span", span)
	}
	base := form[end-5]
	form = bytes.Clone(form[:end-9-int(span)])
	form[0] = base
	return beforeWalkClaimForm(t, form)
}

// formWithLoadedAllocator is adoptLoadedAllocator over two World byte forms.
func formWithLoadedAllocator(t *testing.T, form, loaded []byte) []byte {
	t.Helper()
	var w, l sim.World
	if err := w.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	if err := l.UnmarshalBinary(loaded); err != nil {
		t.Fatal(err)
	}
	out, err := adoptLoadedAllocator(t, &w, &l).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// startFixtureParts gives w what a started mission holds and a hand-built World
// lacks: the session timer and the local Player's Diary (SAV-1868, SAV-667).
func startFixtureParts(f *FrontEnd, w *sim.World) {
	w.ConstructSessionHead()
	w.SetDiaryUnits(f.Table.Units.Len(), nil)
}

// startFixtureWorld makes w, with a started mission's parts, the World of f's
// open mission.
func startFixtureWorld(t *testing.T, f *FrontEnd, w *sim.World) {
	t.Helper()
	startFixtureParts(f, w)
	f.live.world, f.live.mission.state.World = w, w
}
