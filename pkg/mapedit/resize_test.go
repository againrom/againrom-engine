package mapedit_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
)

var resizeFormats = []alm.Format{alm.FirstFormat, alm.SecondFormat}

// resizeFixture is a 32 x 32 map of format f with heights and objects that
// differ by cell, a unit, a structure, a ground sack, a trap with a source
// and a target cell, a drop zone at 24,20 and, on the second game's map, a
// music area.
func resizeFixture(t *testing.T, f alm.Format) *mapedit.Editor {
	t.Helper()
	e, err := mapedit.NewMap(alm.NewMapSpec{Width: 32, Height: 32, Tile: 0x11, Altitude: 64, Format: f})
	if err != nil {
		t.Fatal(err)
	}
	p := mapedit.Patch{W: 32, H: 32, Tiles: make([]uint16, 32*32), Heights: make([]byte, 32*32), Objects: make([]byte, 32*32)}
	for i := range p.Tiles {
		p.Tiles[i], p.Heights[i] = 0x11, byte(i%97)
		if i%5 == 0 {
			p.Objects[i] = 1
		}
	}
	if _, err := e.PastePatch(p, mapedit.Cell{}); err != nil {
		t.Fatal(err)
	}
	const x, y = 12<<8 | 128, 13<<8 | 64
	var unit []byte
	// The second game's new map has no unit record: this is its first.
	if unit, err = e.NewUnit(mapedit.UnitGiven{X: x, Y: y, Owner: 2, Keys: [2]uint32{27, 3}}); err != nil {
		t.Fatal(err)
	}
	structure, err := e.NewStructureRecord(20<<8|128, 9<<8|128, 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	places := []struct {
		k   mapedit.Kind
		rec []byte
	}{{mapedit.KindUnit, unit}, {mapedit.KindStructure, structure}, {mapedit.KindLoot, e.GroundSack(14<<8|128, 15<<8|128, 257)}, {mapedit.KindEnchantment, castRecord(3)}}
	if f == alm.SecondFormat {
		area := make([]byte, alm.SecondMusicSize)
		for i, v := range []int32{10, 11, 4, -1, -1, -1, -1} {
			binary.LittleEndian.PutUint32(area[4*i:], uint32(v))
		}
		places = append(places, struct {
			k   mapedit.Kind
			rec []byte
		}{mapedit.KindMusicArea, area})
	}
	for _, pl := range places {
		if _, err := e.Place(pl.k, pl.rec); err != nil {
			t.Fatal(pl.k, err)
		}
	}
	if _, err := e.AddDropZone(24, 20); err != nil {
		t.Fatal(err)
	}
	if f == alm.SecondFormat {
		// A condition that stores no slot types, on the profile that reads an
		// untyped slot as a plain number: its row reads the two slots as the
		// cell the terrain check names.
		check, err := mapedit.NewScriptNode("Untyped cell", 14, 900, mapedit.ScriptParam{Value: 5}, mapedit.ScriptParam{Value: 6})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Place(mapedit.KindCondition, check); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// resizeCells is every cell word of the fixture's records, with the step one
// cell moves it: a fixed-point position word moves by 256, a cell field by 1.
func resizeCells(t *testing.T, e *mapedit.Editor) map[string][2]int64 {
	t.Helper()
	out := map[string][2]int64{}
	pos := func(name string, k mapedit.Kind) {
		x, y, err := e.Position(k, 0)
		if err != nil {
			t.Fatal(name, err)
		}
		out[name+".x"], out[name+".y"] = [2]int64{int64(x), 256}, [2]int64{int64(y), 256}
	}
	field := func(name string, k mapedit.Kind, i int, key string) {
		v, err := e.FieldValue(k, i, key)
		if err != nil {
			t.Fatal(name, err)
		}
		out[name] = [2]int64{v, 1}
	}
	pos("unit", mapedit.KindUnit)
	pos("structure", mapedit.KindStructure)
	pos("sack", mapedit.KindLoot)
	pos("trap", mapedit.KindEnchantment)
	for _, key := range []string{"sourcex", "sourcey", "targetx", "targety"} {
		field("trap."+key, mapedit.KindEnchantment, 0, key)
	}
	drop := e.Count(mapedit.KindAction) - 1
	field("drop.x", mapedit.KindAction, drop, "value0")
	field("drop.y", mapedit.KindAction, drop, "value1")
	if e.Format() == alm.SecondFormat {
		pos("music", mapedit.KindMusicArea)
		untyped := e.Count(mapedit.KindCondition) - 1
		field("untyped.x", mapedit.KindCondition, untyped, "value0")
		field("untyped.y", mapedit.KindCondition, untyped, "value1")
	}
	return out
}

// planes reloads e's bytes through a new session and the game's map reader.
func resizeReload(t *testing.T, e *mapedit.Editor) *alm.Map {
	t.Helper()
	again, err := mapedit.New(e.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	m, err := again.Map()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// A grow with each of the nine anchors puts the old cells and every record,
// trap cell, script cell and music area where the anchor moves them, fills
// the new cells with the new map's height and no object, reloads through
// the map reader and the terrain build at the new size, and is one undo.
func TestResizeGrowsWithEachAnchorAndMovesEveryCell(t *testing.T) {
	var costs [11]byte
	costs[0] = 255
	for _, f := range resizeFormats {
		base := resizeFixture(t, f)
		old := resizeReload(t, base)
		for anchor := range 9 {
			e := base.Clone()
			before, cells := e.Bytes(), resizeCells(t, e)
			ax, ay := anchor%3, anchor/3
			rep, err := e.Resize(mapedit.Resize{Width: 40, Height: 48, Anchor: mapedit.Anchor{X: ax, Y: ay}})
			if err != nil {
				t.Fatal(f, anchor, err)
			}
			dx, dy := 8*ax/2, 16*ay/2
			if rep.Offset != (mapedit.Cell{X: dx, Y: dy}) || len(rep.Removed) != 0 {
				t.Fatalf("format %d anchor %d: report %+v", f, anchor, rep)
			}
			if (dx != 0 || dy != 0) != (len(rep.Moved) > 0) {
				t.Fatalf("format %d anchor %d moved %v", f, anchor, rep.Moved)
			}
			for name, c := range resizeCells(t, e) {
				d := int64(dx)
				if name[len(name)-1] == 'y' {
					d = int64(dy)
				}
				if want := cells[name][0] + d*cells[name][1]; c[0] != want {
					t.Errorf("format %d anchor %d: %s is %d, want %d", f, anchor, name, c[0], want)
				}
			}
			m := resizeReload(t, e)
			if m.Width != 40 || m.Height != 48 {
				t.Fatalf("format %d anchor %d reloads %d x %d", f, anchor, m.Width, m.Height)
			}
			if _, err := mapload.OriginalTerrainPlanes(m, costs); err != nil {
				t.Fatalf("format %d anchor %d: the terrain build refuses the map: %v", f, anchor, err)
			}
			for y := range 48 {
				for x := range 40 {
					i, ox, oy := y*40+x, x-dx, y-dy
					switch {
					case ox >= 0 && oy >= 0 && ox < 32 && oy < 32:
						if j := oy*32 + ox; m.Altitudes[i] != old.Altitudes[j] || m.Overlay[i] != old.Overlay[j] {
							t.Fatalf("format %d anchor %d: cell %d,%d holds %d/%d, the old cell %d/%d", f, anchor, x, y, m.Altitudes[i], m.Overlay[i], old.Altitudes[j], old.Overlay[j])
						}
					case ox < 0 || oy < 0 || ox >= 32 || oy >= 32:
						if m.Altitudes[i] != 64 || m.Overlay[i] != 0 || y >= 8 && m.Tiles[i] != 0x11 {
							t.Fatalf("format %d anchor %d: new cell %d,%d holds %#x/%d/%d", f, anchor, x, y, m.Tiles[i], m.Altitudes[i], m.Overlay[i])
						}
					}
				}
			}
			if !e.Undo() || !bytes.Equal(before, e.Bytes()) {
				t.Fatalf("format %d anchor %d: one undo does not restore the map", f, anchor)
			}
		}
	}
}

func TestResizeShrinkDropsSceneryKeysWithThePlane(t *testing.T) {
	for _, f := range resizeFormats {
		e, err := mapedit.NewMap(alm.NewMapSpec{Width: 256, Height: 256, Tile: 0x11, Altitude: 64, Format: f})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []int{20, 200} {
			if err := e.SetCell(mapedit.GridRaw, mapedit.GridOverlay, x, x, 1); err != nil {
				t.Fatal(err)
			}
		}
		key := e.SceneryKey(200*256 + 200)
		if key == 0 {
			t.Fatal("no scenery at the cropped cell")
		}
		m := e.Clone()
		cut := mapedit.Resize{Width: 80, Height: 80}
		rep, err := m.Resize(cut)
		var out *mapedit.ResizeOutsideError
		if !errors.As(err, &out) || len(rep.Outside) != 1 || !slices.Equal(out.Items, rep.Outside) ||
			rep.Outside[0].Kind != mapedit.KindScenery || rep.Outside[0].Index != 200*256+200 || !bytes.Equal(m.Bytes(), e.Bytes()) {
			t.Fatalf("format %d: scenery cut reports %+v (%v)", f, rep, err)
		}
		cut.Crop = true
		if got, err := m.Resize(cut); err != nil || !slices.Equal(got.Removed, rep.Outside) || len(got.Outside) != 0 {
			t.Fatalf("format %d: accepted cut reports %+v (%v)", f, got, err)
		}
		if kept := m.SceneryKey(20*80 + 20); kept == 0 || kept == key {
			t.Fatalf("format %d: retained cell has key %d, cropped key %d", f, kept, key)
		}
		if !m.Undo() || m.SceneryKey(200*256+200) != key || !bytes.Equal(m.Bytes(), e.Bytes()) {
			t.Fatalf("format %d: undo lost the original scenery", f)
		}
		if _, err := m.Resize(mapedit.Resize{Width: 201, Height: 201}); err != nil {
			t.Fatalf("format %d: cutting empty ground refused: %v", f, err)
		}
	}
}

// A shrink that leaves a record or a script cell outside is refused naming
// each, and changes nothing; with crop each is removed, listed, and the
// resize with the removals is one undo.
func TestResizeShrinkRefusesNamingWhatFallsOutsideAndCropRemovesIt(t *testing.T) {
	for _, f := range resizeFormats {
		e := resizeFixture(t, f)
		before, actions := e.Bytes(), e.Count(mapedit.KindAction)
		want := []string{"structure 0 at 20,9", "action 0 at 24,20"}
		want = append(want, sceneryOutside(t, e, image.Rect(0, 0, 16, 16))...)
		_, err := e.Resize(mapedit.Resize{Width: 16, Height: 16})
		var out *mapedit.ResizeOutsideError
		if !errors.As(err, &out) || !slices.Equal(itemNames(out.Items), want) {
			t.Fatalf("format %d: a shrink answers %v", f, err)
		}
		if !bytes.Equal(before, e.Bytes()) || e.CanRedo() {
			t.Fatalf("format %d: a refused shrink changed the map", f)
		}
		rep, err := e.Resize(mapedit.Resize{Width: 16, Height: 16, Crop: true})
		if err != nil {
			t.Fatal(f, err)
		}
		if !slices.Equal(itemNames(rep.Removed), want) || e.Count(mapedit.KindStructure) != 0 || e.Count(mapedit.KindAction) != actions-1 {
			t.Fatalf("format %d: crop removed %v", f, rep.Removed)
		}
		if m := resizeReload(t, e); m.Width != 16 || m.Height != 16 {
			t.Fatalf("format %d: crop reloads %d x %d", f, m.Width, m.Height)
		}
		if !e.Undo() || !bytes.Equal(before, e.Bytes()) {
			t.Fatalf("format %d: one undo does not restore the cropped map", f)
		}
	}
}

// Removed is every record the removals of a crop took: here the structure's
// removal also takes the sack, which stays on the map.
func TestResizeCropNamesEveryRecordItRemoves(t *testing.T) {
	for _, f := range resizeFormats {
		e := resizeFixture(t, f)
		before := e.Bytes()
		remove := func(k mapedit.Kind, i int) error {
			if k == mapedit.KindStructure {
				if err := e.Delete(mapedit.KindLoot, 0); err != nil {
					return err
				}
			}
			return e.Delete(k, i)
		}
		want := []string{"structure 0 at 20,9", "sack 0 at 14,15", "action 0 at 24,20"}
		want = append(want, sceneryOutside(t, e, image.Rect(0, 0, 16, 16))...)
		rep, err := e.Resize(mapedit.Resize{Width: 16, Height: 16, Crop: true, Remove: remove})
		if err != nil {
			t.Fatal(f, err)
		}
		if !slices.Equal(itemNames(rep.Removed), want) || e.Count(mapedit.KindLoot) != 0 {
			t.Fatalf("format %d: crop names %v, want %v", f, itemNames(rep.Removed), want)
		}
		if !e.Undo() || !bytes.Equal(before, e.Bytes()) {
			t.Fatalf("format %d: one undo does not restore the cropped map", f)
		}
	}

	e, _ := secondOpen(t, secondPlacedMap())
	if err := e.SetField(mapedit.KindStructure, 0, "kind", 0x43); err != nil {
		t.Fatal(err)
	}
	if err := e.Move(mapedit.KindStructure, 0, 26<<8|128, 12<<8|128); err != nil {
		t.Fatal(err)
	}
	before := e.Bytes()
	rep, err := e.Resize(mapedit.Resize{Width: 24, Height: 32, Crop: true})
	if err != nil {
		t.Fatal(err)
	}
	offer := mapedit.ResizeItem{Kind: mapedit.KindInnOffer, Name: "inn offer", Index: 0, Cellless: true}
	if m := secondReload(t, e); len(m.Objects) != 0 || m.Meta.Count11[0] != 0 || !slices.Contains(rep.Removed, offer) {
		t.Fatalf("crop leaves %d structures and %d offers, reports %v", len(m.Objects), m.Meta.Count11[0], rep.Removed)
	}
	if !e.Undo() || !bytes.Equal(before, e.Bytes()) {
		t.Fatal("one undo did not restore the inn and its offer")
	}
}

func sceneryOutside(t *testing.T, e *mapedit.Editor, kept image.Rectangle) []string {
	t.Helper()
	m := resizeReload(t, e)
	var names []string
	for i, b := range m.Overlay {
		x, y := i%m.Width, i/m.Width
		if b != 0 && !image.Pt(x, y).In(kept) {
			names = append(names, fmt.Sprintf("scenery %d at %d,%d", i, x, y))
		}
	}
	return names
}

func itemNames(items []mapedit.ResizeItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.String()
	}
	return out
}

// A side outside 8..256, the sides the game's terrain build takes, is
// refused with the bounds and changes nothing; 256 is taken.
func TestResizeRefusesASideTheGameDoesNotTake(t *testing.T) {
	for _, f := range resizeFormats {
		e := resizeFixture(t, f)
		before := e.Bytes()
		for _, s := range [][2]int{{7, 32}, {32, 257}, {0, 0}} {
			_, err := e.Resize(mapedit.Resize{Width: s[0], Height: s[1]})
			var side *mapedit.ResizeSideError
			if !errors.As(err, &side) || !bytes.Equal(before, e.Bytes()) {
				t.Fatalf("format %d: %d x %d answers %v", f, s[0], s[1], err)
			}
		}
		if _, err := e.Resize(mapedit.Resize{Width: alm.MaxSide, Height: alm.MaxSide}); err != nil {
			t.Fatalf("format %d: %d x %d refused: %v", f, alm.MaxSide, alm.MaxSide, err)
		}
	}
}
