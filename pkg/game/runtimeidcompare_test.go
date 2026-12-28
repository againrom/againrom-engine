package game

import (
	"bytes"
	"encoding/binary"
	"reflect"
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
// The marks of adoptPlainMarks come along.
func adoptLoadedAllocator(t testing.TB, w, loaded *sim.World) *sim.World {
	t.Helper()
	adoptAllocator(w, loaded)
	adoptPlainMarks(t, w, loaded)
	return w
}

// adoptAllocator is adoptLoadedAllocator without the marks.
func adoptAllocator(w, loaded *sim.World) {
	marks := loaded.RuntimeIDMarks()
	records := make([]sim.RuntimeIDLoad, len(marks))
	for i, id := range marks {
		records[i] = sim.RuntimeIDLoad{Saved: uint32(id)}
	}
	w.RestoreRuntimeIDs(records)
	if !w.SavesBuildingCasters() {
		w.DeclareBuildingCasters(nil)
	}
}

// adoptPlainMarks gives w's pieces the Codeless mark their copies in loaded
// hold, where the item code itself states class 0 and material 0. A LOAD marks
// every record holding those zeros, and a piece that lay in no file yet has no
// mark; a SAVE writes the same record for both. The mark of a piece whose code
// states another class or material is left to the comparison.
func adoptPlainMarks(t testing.TB, w, loaded *sim.World) {
	t.Helper()
	mine, theirs := worldPieces(w), worldPieces(loaded)
	if len(mine) != len(theirs) {
		return // the comparison names the lost piece
	}
	for i, p := range mine {
		q := theirs[i]
		if p.Code == q.Code && p.Code>>5&7 == 0 && p.Code>>12 == 0 && q.LoadedWord.Codeless() {
			p.LoadedWord = p.LoadedWord.WithCodeless()
		}
	}
}

// worldPieces is every worn place and every carried cell of w, to be written.
func worldPieces(w *sim.World) (out []*sim.ItemInstance) {
	field := func(name string) unsafe.Pointer {
		return reflect.ValueOf(w).Elem().FieldByName(name).Addr().UnsafePointer()
	}
	worn := *(*[][sim.EquipSlots]sim.ItemInstance)(field("equipment"))
	for i := range worn {
		for slot := range worn[i] {
			out = append(out, &worn[i][slot])
		}
	}
	packs := *(*[][]sim.ItemStack)(field("carried"))
	for i := range packs {
		for k := range packs[i] {
			out = append(out, &packs[i][k].ItemInstance)
		}
	}
	return out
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

// beforeLaterForms peels every wrapper written since the runtime-id one
// (version 128): each ends with its span, its base version and its tag.
func beforeLaterForms(t *testing.T, form []byte) []byte {
	t.Helper()
	for len(form) > 0 && form[0] > 128 {
		end := len(form)
		if end < 47 || form[end-5] >= form[0] {
			t.Fatal("invalid later wrapper", form[0])
		}
		span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
		if span > uint64(end-9-38) {
			t.Fatal("invalid later span", form[0], span)
		}
		base := form[end-5]
		form = bytes.Clone(form[:end-9-int(span)])
		form[0] = base
	}
	return form
}
