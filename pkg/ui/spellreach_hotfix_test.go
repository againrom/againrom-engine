package ui

import (
	"image"
	"testing"
)

func TestBookPointSpellKeepsClickedGroundUnderCreature(t *testing.T) {
	a := spellbookTestApp(t)
	mapAtScaleOne(a)
	v := a.flow.viewer
	v.SetEntities([]MapEntity{
		{ID: 5, Cell: image.Pt(3, 3), Life: LifeAlive},
		{ID: 9, Cell: image.Pt(7, 3), Life: LifeAlive},
	})
	v.Camera().X, v.Camera().Y = 0, 0
	v.Camera().Clamp()
	v.sel = selection{5}
	for _, point := range []bool{true, false} {
		book := []SpellEntry{{ID: 2, Name: "Fire Ball", PointTarget: point}}
		v.cancelMapCommand()
		v.selectedSpell, v.spellArmed = 0, false
		if !v.hudShown(hudPanelBook) {
			v.toggleHudPanel(hudPanelBook)
		}
		v.sel = selection{5}
		v.SetSpellbook(5, book)
		bx, by := sbEntryPoint(t, v, book, 0)
		sbClick(v, bx, by)
		x, y := cellPoint(v, 7, 3)
		col, row, inside := v.groundCellAt(float64(x), float64(y))
		orders, ok := tapAt(v, x, y)
		if !ok || len(orders) != 1 || orders[0].kind != orderKindCast || orders[0].spell != 2 {
			t.Fatalf("point=%t: orders=%+v selected=%d armed=%t cursor=%s ground=%d,%d,%t", point, orders, v.selectedSpell, v.spellArmed, v.gestureCursorAt(x, y), col, row, inside)
		}
		o := orders[0]
		if point && (!o.cell || o.victim != 0 || o.x != 7 || o.y != 3) {
			t.Fatalf("point spell attached to creature: %+v", o)
		}
		if !point && (o.cell || o.victim != 9) {
			t.Fatalf("unit spell lost creature target: %+v", o)
		}
	}

	// AI-1306 / AI-1283: first-game book target table (entry 1 vs entry 0)
	// over bare ground, own unit, hostile unit, and structure hits.
	v.SetLocalOwner(1)
	v.SetEntities([]MapEntity{
		{ID: 5, Owner: 1, Cell: image.Pt(3, 3), Life: LifeAlive, CastCapable: true, PlayerCharacter: true},
		{ID: 6, Owner: 1, Cell: image.Pt(5, 3), Life: LifeAlive},
		{ID: 9, Owner: 2, Hostile: true, Cell: image.Pt(7, 3), Life: LifeAlive},
	})
	v.SetSacks([]MapSack{{Cell: image.Pt(10, 8)}})
	v.sel = selection{5}
	book := []SpellEntry{
		{ID: 1, Name: "Fire Arrow", BookUnitTarget: true},
		{ID: 2, Name: "Fire Ball", PointTarget: true},
	}
	v.SetSpellbook(5, book)
	if !v.hudShown(hudPanelBook) {
		v.toggleHudPanel(hudPanelBook)
	}
	gx, gy := cellPoint(v, 10, 8)
	ox, oy := cellPoint(v, 5, 3)
	hx, hy := cellPoint(v, 7, 3)

	// Entry 1: move over bare ground (and structure), cast over own/hostile units.
	bx, by := sbEntryPoint(t, v, book, 0)
	sbClick(v, bx, by)
	if got := v.gestureCursorAt(gx, gy); got != "move" {
		t.Fatalf("entry 1 over bare ground: cursor %q, want move", got)
	}
	if ords, ok := tapAt(v, gx, gy); !ok || len(ords) != 1 || ords[0].kind != orderKindMove {
		t.Fatalf("entry 1 click on bare ground: ok=%v orders=%+v, want move", ok, ords)
	}
	for _, tc := range []struct {
		name   string
		x, y   int
		victim uint32
	}{{"own unit", ox, oy, 6}, {"hostile unit", hx, hy, 9}} {
		if got := v.gestureCursorAt(tc.x, tc.y); got != "cast" {
			t.Fatalf("entry 1 over %s: cursor %q, want cast", tc.name, got)
		}
		if ords, ok := tapAt(v, tc.x, tc.y); !ok || len(ords) != 1 || ords[0].kind != orderKindCast || ords[0].cell || ords[0].victim != tc.victim || ords[0].spell != 1 {
			t.Fatalf("entry 1 click on %s: ok=%v orders=%+v, want actor cast on %d", tc.name, ok, ords, tc.victim)
		}
	}
	// Direct cast-arm dispatch (AI-1283): entry 1 with no hit emits no order;
	// a non-unit hit (structure) emits the point order.
	_, _, ords, ok := decide(v.sel, v.entities, v.groundCellAt, v.entityPickRect, v.localOwner, gesture{
		cursor: "cast", tap: true, spell: 1, unitCast: true, x: gx, y: gy,
	})
	if ok || len(ords) != 0 {
		t.Fatalf("entry 1 cast arm with no hit: ok=%v orders=%+v, want none", ok, ords)
	}
	_, _, ords, ok = decide(v.sel, v.entities, v.groundCellAt, v.entityPickRect, v.localOwner, gesture{
		cursor: "cast", tap: true, spell: 1, unitCast: true,
		hit: InspectionSubject{Kind: InspectionStructure, ID: 42}, x: gx, y: gy,
	})
	if !ok || len(ords) != 1 || ords[0].kind != orderKindCast || !ords[0].cell || ords[0].spell != 1 {
		t.Fatalf("entry 1 cast arm with non-unit hit: ok=%v orders=%+v, want point cast", ok, ords)
	}

	// Entry 0: cast cursor and point order over bare ground, own unit and hostile unit.
	bx, by = sbEntryPoint(t, v, book, 1)
	sbClick(v, bx, by)
	for _, tc := range []struct {
		name     string
		x, y     int
		col, row int
	}{{"bare ground", gx, gy, 10, 8}, {"own unit", ox, oy, 5, 3}, {"hostile unit", hx, hy, 7, 3}} {
		if got := v.gestureCursorAt(tc.x, tc.y); got != "cast" {
			t.Fatalf("entry 0 over %s: cursor %q, want cast", tc.name, got)
		}
		if ords, ok := tapAt(v, tc.x, tc.y); !ok || len(ords) != 1 || ords[0].kind != orderKindCast || !ords[0].cell || ords[0].x != tc.col || ords[0].y != tc.row || ords[0].spell != 2 {
			t.Fatalf("entry 0 click on %s: ok=%v orders=%+v, want point cast at %d,%d", tc.name, ok, ords, tc.col, tc.row)
		}
	}
}

func TestPointSpellClickCastsWithOneCornerInSight(t *testing.T) {
	a := spellbookTestApp(t)
	mapAtScaleOne(a)
	v := a.flow.viewer
	v.SetEntities([]MapEntity{{ID: 5, Cell: image.Pt(3, 3), Life: LifeAlive}})
	v.Camera().X, v.Camera().Y = 0, 0
	v.Camera().Clamp()
	v.sel = selection{5}
	for _, spell := range []uint32{2, 26} {
		v.SetSpellbook(5, []SpellEntry{{ID: spell, PointTarget: true}})
		v.selectedSpell = spell
		v.armSpell()
		for corner := -2; corner < 4; corner++ {
			plane := make([]byte, 16*16)
			if corner != -2 {
				for i := range plane {
					plane[i] = FogExplored
				}
			}
			if corner >= 0 {
				p := [4]image.Point{{7, 3}, {8, 3}, {7, 4}, {8, 4}}[corner]
				plane[p.Y*16+p.X] = FogVisible
			}
			v.SetFog(plane, 16, 16)
			x, y := cellPoint(v, 7, 3)
			orders, ok := tapAt(v, x, y)
			if !ok || len(orders) != 1 {
				t.Fatalf("spell=%d corner=%d: orders=%+v ok=%t", spell, corner, orders, ok)
			}
			if cast := orders[0].kind == orderKindCast && orders[0].cell; cast != (corner >= 0) {
				t.Fatalf("spell=%d corner=%d: got %+v, want a cast at the cell only with a corner in sight", spell, corner, orders[0])
			}
			if v.selectedSpell != spell || !v.spellArmed {
				t.Fatal("the click cleared the armed spell")
			}
		}
	}
}

// AI-1411: a hostile-only book cell (L00200 and L01567 both 1) turns the cast
// cursor to move over a unit that is not hostile, so the click walks instead of
// casting; over a hostile unit it casts, and over bare ground it walks.
func TestHostileOnlyBookSpellMovesOverANonHostileUnit(t *testing.T) {
	a := spellbookTestApp(t)
	mapAtScaleOne(a)
	v := a.flow.viewer
	v.SetLocalOwner(1)
	v.SetEntities([]MapEntity{
		{ID: 5, Owner: 1, Cell: image.Pt(3, 3), Life: LifeAlive, CastCapable: true, PlayerCharacter: true},
		{ID: 6, Owner: 1, Cell: image.Pt(5, 3), Life: LifeAlive},
		{ID: 9, Owner: 2, Hostile: true, Cell: image.Pt(7, 3), Life: LifeAlive},
	})
	v.sel = selection{5}
	book := []SpellEntry{{ID: 13, Name: "Lightning", BookUnitTarget: true, BookHostileOnly: true}}
	if !v.hudShown(hudPanelBook) {
		v.toggleHudPanel(hudPanelBook)
	}
	v.SetSpellbook(5, book)
	bx, by := sbEntryPoint(t, v, book, 0)
	sbClick(v, bx, by)
	ox, oy := cellPoint(v, 5, 3)
	hx, hy := cellPoint(v, 7, 3)
	gx, gy := cellPoint(v, 10, 8)

	if got := v.gestureCursorAt(ox, oy); got != "move" {
		t.Fatalf("hostile-only spell over own unit: cursor %q, want move", got)
	}
	if ords, ok := tapAt(v, ox, oy); !ok || len(ords) != 1 || ords[0].kind != orderKindMove || ords[0].entity != 5 || ords[0].x != 5 || ords[0].y != 3 {
		t.Fatalf("hostile-only spell click on own unit: ok=%v orders=%+v, want move", ok, ords)
	}
	if got := v.gestureCursorAt(hx, hy); got != "cast" {
		t.Fatalf("hostile-only spell over hostile unit: cursor %q, want cast", got)
	}
	if ords, ok := tapAt(v, hx, hy); !ok || len(ords) != 1 || ords[0].kind != orderKindCast || ords[0].cell || ords[0].victim != 9 || ords[0].spell != 13 {
		t.Fatalf("hostile-only spell click on hostile unit: ok=%v orders=%+v, want cast on 9", ok, ords)
	}
	if got := v.gestureCursorAt(gx, gy); got != "move" {
		t.Fatalf("hostile-only spell over bare ground: cursor %q, want move", got)
	}
	if ords, ok := tapAt(v, gx, gy); !ok || len(ords) != 1 || ords[0].kind != orderKindMove {
		t.Fatalf("hostile-only spell click on bare ground: ok=%v orders=%+v, want move", ok, ords)
	}

	// The second game: the hand over him, and the click selects him (R2-ENGINE-5941).
	v.missionScreen.Pointer.BookCastSelects = true
	if hostile, ground := v.gestureCursorAt(hx, hy), v.gestureCursorAt(gx, gy); hostile != "cast" || ground != "move" {
		t.Fatalf("second game: cursor %q over a hostile unit and %q over ground, want cast and move", hostile, ground)
	}
	if got := v.gestureCursorAt(ox, oy); got != "select" {
		t.Fatalf("second game, over own unit: cursor %q, want select", got)
	}
	if ords, _ := tapAt(v, ox, oy); len(ords) != 0 || len(v.sel) != 1 || v.sel[0] != 6 {
		t.Fatalf("second game, click on own unit: orders %+v, selection %v, want unit 6 selected", ords, v.sel)
	}
}
