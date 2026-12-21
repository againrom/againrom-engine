package ui

// A walking unit's draw cell is the ORIGINAL game's: per axis, on its fine
// position pos in 1/256-cell units, ((TileSize<<7) + pos - 0x80) >> 8,
// recomputed every tick (entityDrawCell in artorder.go). For a 1x1 unit a
// southward crossing therefore draws on the cell it leaves until its
// travelled offset reaches 128 and covers the destination row from then on;
// a northward crossing still draws on the row it leaves through offset 127
// (tied with the sack, drawn above it) and flips off it at offset 129. The
// old "later of the two rows" rule put a southward mover on the
// destination row for the whole crossing and a northward one behind the
// sack it left for the whole crossing.
//
// Both fixtures are bare 4x4 flat grids with an identity-adjacent camera,
// mirroring sacks_test.go's own sackIdentityViewer. No game data is read, no
// install is touched and no window opens.

import (
	"image"
	"testing"

	"againrom/pkg/render/terrain"
)

// depthMoveViewer is sackIdentityViewer's own shape, rebuilt here so this
// file owns its fixture end to end rather than reaching into another one.
func depthMoveViewer(t *testing.T) *Viewer {
	t.Helper()
	v := newViewer(t, grid(4, 4))
	layoutViewport(v, 4*terrain.CellSize, 4*terrain.CellSize)
	return v
}

// TestAMovingUnitStaysAboveTheSackItLeaves: a sack sits at (1,2); a unit
// stands at (1,1) carrying Step (0,-1), a northward 6-tick step off the
// sack's row at its first tick (Transit 5, offset 42). The original's draw
// cell is still the sack's own row (2), so DepthTie puts the unit after the
// sack in the merge (drawn later, on top). This is the defect it protects:
// a unit stepping off a sack is not drawn behind it.
func TestAMovingUnitStaysAboveTheSackItLeaves(t *testing.T) {
	v := depthMoveViewer(t)
	v.SetSackFrames([]*terrain.StaticFrame{sackFrame(4, 4)})
	v.SetSacks([]MapSack{{Cell: image.Pt(1, 2), FrameIndex: 0}})

	art := entityArtA()
	v.SetEntities([]MapEntity{
		{ID: 1, Cell: image.Pt(1, 1), Step: image.Pt(0, -1), Transit: 5, TransitSpan: 6, Art: art, Frame: art.Frames[0], Life: LifeAlive},
	})

	v.planeSprites()
	if len(v.depthOrder) != 2 {
		t.Fatalf("depthOrder has %d entries, want 2 (one sack, one unit)", len(v.depthOrder))
	}
	if v.depthOrder[0].Kind != terrain.PlaneSack || v.depthOrder[1].Kind != terrain.PlaneEntity {
		t.Fatalf("draw order = %v, want sack then unit — a unit mid-step off a sack's cell must still "+
			"draw above it", v.depthOrder)
	}
}

// TestAMovingUnitDrawCellFollowsTheOriginal is the tick-by-tick table: a
// sack sits at (1,2). For the southward 6-tick step onto its cell (unit
// Cell (1,2), Step (0,1), TransitSpan 6, Transit 5..0; offsets 42, 84, 127,
// 170, 213, 256) ticks 1..3 (offsets up to 127) still draw on row 1, so the
// unit draws BEHIND the sack; ticks 4..6 (offsets from 170) draw on row 2,
// the sack's own row, so the tie puts the unit ABOVE it. The northward
// counterpart (Cell (1,1), Step (0,-1)) ties on row 2, above the sack it
// leaves, through tick 3 (offset 127) and flips off at offset 129 (tick 4,
// offset 170), where row 1 draws behind the sack. entityDrawCell is also
// asserted directly, including a TileSize 2 unit, which draws on Cell+1 on
// both axes.
func TestAMovingUnitDrawCellFollowsTheOriginal(t *testing.T) {
	art := entityArtA()
	for _, tc := range []struct {
		name  string
		cell  image.Point
		step  image.Point
		owed  int
		above bool
	}{
		{"south tick 1 offset 42", image.Pt(1, 2), image.Pt(0, 1), 5, false},
		{"south tick 2 offset 84", image.Pt(1, 2), image.Pt(0, 1), 4, false},
		{"south tick 3 offset 127", image.Pt(1, 2), image.Pt(0, 1), 3, false},
		{"south tick 4 offset 170", image.Pt(1, 2), image.Pt(0, 1), 2, true},
		{"south tick 5 offset 213", image.Pt(1, 2), image.Pt(0, 1), 1, true},
		{"south tick 6 offset 256", image.Pt(1, 2), image.Pt(0, 1), 0, true},
		{"north tick 1 offset 42", image.Pt(1, 1), image.Pt(0, -1), 5, true},
		{"north tick 2 offset 84", image.Pt(1, 1), image.Pt(0, -1), 4, true},
		{"north tick 3 offset 127", image.Pt(1, 1), image.Pt(0, -1), 3, true},
		{"north tick 4 offset 170", image.Pt(1, 1), image.Pt(0, -1), 2, false},
		{"north tick 5 offset 213", image.Pt(1, 1), image.Pt(0, -1), 1, false},
		{"north tick 6 offset 256", image.Pt(1, 1), image.Pt(0, -1), 0, false},
	} {
		v := depthMoveViewer(t)
		v.SetSackFrames([]*terrain.StaticFrame{sackFrame(4, 4)})
		v.SetSacks([]MapSack{{Cell: image.Pt(1, 2), FrameIndex: 0}})
		v.SetEntities([]MapEntity{
			{ID: 1, Cell: tc.cell, Step: tc.step, Transit: tc.owed, TransitSpan: 6, Art: art, Frame: art.Frames[0], Life: LifeAlive},
		})
		v.planeSprites()
		if len(v.depthOrder) != 2 {
			t.Fatalf("%s: depthOrder has %d entries, want 2 (one sack, one unit)", tc.name, len(v.depthOrder))
		}
		first, second := v.depthOrder[0].Kind, v.depthOrder[1].Kind
		if tc.above && (first != terrain.PlaneSack || second != terrain.PlaneEntity) {
			t.Fatalf("%s: draw order = %v, want sack then unit", tc.name, v.depthOrder)
		}
		if !tc.above && (first != terrain.PlaneEntity || second != terrain.PlaneSack) {
			t.Fatalf("%s: draw order = %v, want unit then sack (unit behind)", tc.name, v.depthOrder)
		}
	}

	for _, tc := range []struct {
		name string
		e    MapEntity
		want image.Point
	}{
		{"1x1 south offset 127 stays behind", MapEntity{Cell: image.Pt(1, 2), Step: image.Pt(0, 1), Transit: 3, TransitSpan: 6}, image.Pt(1, 1)},
		{"1x1 south offset 170 covers", MapEntity{Cell: image.Pt(1, 2), Step: image.Pt(0, 1), Transit: 2, TransitSpan: 6}, image.Pt(1, 2)},
		{"1x1 north offset 127 ties", MapEntity{Cell: image.Pt(1, 1), Step: image.Pt(0, -1), Transit: 3, TransitSpan: 6}, image.Pt(1, 2)},
		{"1x1 north offset 170 leaves", MapEntity{Cell: image.Pt(1, 1), Step: image.Pt(0, -1), Transit: 2, TransitSpan: 6}, image.Pt(1, 1)},
		{"TileSize 2 stationary", MapEntity{Cell: image.Pt(2, 3), TokenSize: 2}, image.Pt(3, 4)},
		{"TileSize 2 first tick", MapEntity{Cell: image.Pt(2, 4), Step: image.Pt(0, 1), Transit: 5, TransitSpan: 6, TokenSize: 2}, image.Pt(3, 4)},
		{"TileSize 2 last tick", MapEntity{Cell: image.Pt(2, 4), Step: image.Pt(0, 1), Transit: 0, TransitSpan: 6, TokenSize: 2}, image.Pt(3, 5)},
		{"fine position", MapEntity{Cell: image.Pt(2, 4), FinePosition: true, FineX: 128, FineY: 200}, image.Pt(2, 4)},
	} {
		if got := entityDrawCell(tc.e); got != tc.want {
			t.Errorf("%s: entityDrawCell = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAMovingUnitStaysAboveTheSackSideways is the sideways case: a sack
// sits at (2,1); a unit at (2,1) — the destination — carries Step (1,0), a
// step onto that cell from (1,1) that never changes row. Both rows the
// crossing spans are already equal, so the original's draw cell is the
// sack's own cell throughout and the ordinary same-row tie (0111 DepthTie)
// alone must still put the unit above the sack.
func TestAMovingUnitStaysAboveTheSackSideways(t *testing.T) {
	v := depthMoveViewer(t)
	v.SetSackFrames([]*terrain.StaticFrame{sackFrame(4, 4)})
	v.SetSacks([]MapSack{{Cell: image.Pt(2, 1), FrameIndex: 0}})

	art := entityArtA()
	v.SetEntities([]MapEntity{
		{ID: 1, Cell: image.Pt(2, 1), Step: image.Pt(1, 0), Art: art, Frame: art.Frames[0], Life: LifeAlive},
	})

	v.planeSprites()
	if len(v.depthOrder) != 2 {
		t.Fatalf("depthOrder has %d entries, want 2 (one sack, one unit)", len(v.depthOrder))
	}
	if v.depthOrder[0].Kind != terrain.PlaneSack || v.depthOrder[1].Kind != terrain.PlaneEntity {
		t.Fatalf("draw order = %v, want sack then unit — a unit crossing sideways on a sack's row must "+
			"draw above it", v.depthOrder)
	}
}

// TestAStationaryUnitAboveTheSackIsUnchanged is the fixture above with Step
// left zero: the regression guard that the draw-cell change touches only a
// transiting entity's row, not an idle one's — 0111's own stationary
// behaviour must survive unmoved.
func TestAStationaryUnitAboveTheSackIsUnchanged(t *testing.T) {
	v := depthMoveViewer(t)
	v.SetSackFrames([]*terrain.StaticFrame{sackFrame(4, 4)})
	v.SetSacks([]MapSack{{Cell: image.Pt(1, 2), FrameIndex: 0}})

	art := entityArtA()
	v.SetEntities([]MapEntity{
		{ID: 1, Cell: image.Pt(1, 2), Art: art, Frame: art.Frames[0], Life: LifeAlive},
	})

	v.planeSprites()
	if len(v.depthOrder) != 2 {
		t.Fatalf("depthOrder has %d entries, want 2 (one sack, one unit)", len(v.depthOrder))
	}
	if v.depthOrder[0].Kind != terrain.PlaneSack || v.depthOrder[1].Kind != terrain.PlaneEntity {
		t.Fatalf("draw order = %v, want sack then unit — a stationary unit on a sack's cell draws above it",
			v.depthOrder)
	}
}

// TestAMovingUnitStaysAboveTheCorpseItLeaves: the owner named corpses beside
// sacks. A corpse is a dead entity in the SAME stream as a living, moving
// one (DepthTie — overlay.go: only LifeDead takes TieCorpse), so the
// draw-cell tie is read by rowOrder's ordinary same-stream sort here, not
// by a second rule for a second stream. The corpse is entity 1 at (1,2);
// the moving unit is entity 2 at the first tick of a northward 6-tick step
// off that same cell (Transit 5, offset 42, still the corpse's row).
func TestAMovingUnitStaysAboveTheCorpseItLeaves(t *testing.T) {
	v := depthMoveViewer(t)
	art := entityArtA()
	v.SetEntities([]MapEntity{
		{ID: 1, Cell: image.Pt(1, 2), Art: art, Frame: art.Frames[0], Life: LifeDead},
		{ID: 2, Cell: image.Pt(1, 1), Step: image.Pt(0, -1), Transit: 5, TransitSpan: 6, Art: art, Frame: art.Frames[0], Life: LifeAlive},
	})

	sprites, _, _ := v.entityLayer()
	if len(sprites) != 2 {
		t.Fatalf("entityLayer() resolved %d sprites, want 2", len(sprites))
	}
	if sprites[0].DepthTie != terrain.TieCorpse || sprites[1].DepthTie != terrain.TieUnit {
		t.Fatalf("sprite DepthTie = [%v %v], want [TieCorpse TieUnit] — fixture does not discriminate",
			sprites[0].DepthTie, sprites[1].DepthTie)
	}

	v.planeSprites()
	if len(v.depthOrder) != 2 {
		t.Fatalf("depthOrder has %d entries, want 2 (the corpse and the moving unit)", len(v.depthOrder))
	}
	if v.depthOrder[0].Kind != terrain.PlaneEntity || v.depthOrder[0].Index != 0 ||
		v.depthOrder[1].Kind != terrain.PlaneEntity || v.depthOrder[1].Index != 1 {
		t.Fatalf("draw order = %v, want the corpse (index 0) then the moving unit (index 1) — a unit mid-step "+
			"off a corpse's cell must still draw above it", v.depthOrder)
	}
}
