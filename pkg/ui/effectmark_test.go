package ui

import (
	"image"
	"image/color"
	"testing"

	"againrom/pkg/render/terrain"
)

// markSheet is a one-frame effect sheet with a known size and centring pair, so
// every literal below is the position expression's own arithmetic and not the
// art's.
func markSheet() *terrain.EffectSheet {
	f := &terrain.EffectFrame{Width: 8, Height: 8,
		Pixels: make([]color.RGBA, 64)}
	return &terrain.EffectSheet{Frames: []*terrain.EffectFrame{f}, Phases: 1, CenterX: 4, CenterY: 4}
}

// TestTheTwoMarkPassesSplitAroundTheActorSprite — MAGIC-MARK-059: the unit draw
// walks the record array twice, once before the actor's own sprite drawing only
// records with `depth > 0` and once after drawing only the rest. The band this
// package builds must therefore carry a positive-depth mark BEFORE the entity's
// sprite and a non-positive one AFTER it, in one ordered list.
func TestTheTwoMarkPassesSplitAroundTheActorSprite(t *testing.T) {
	v := identityViewer(t, cliffGrid(), cliffW*terrain.CellSize, cliffCanvasH)
	sheet := markSheet()
	e := withFrame(image.Pt(0, 1), entityArtA())
	e.Marks = []UnitMark{
		{Sheet: sheet, Mark: terrain.EffectMark{DX: 1, DY: -20, Depth: 5}},  // behind
		{Sheet: sheet, Mark: terrain.EffectMark{DX: 2, DY: -20, Depth: 0}},  // in front
		{Sheet: sheet, Mark: terrain.EffectMark{DX: 3, DY: -20, Depth: -7}}, // in front
	}
	v.SetEntities([]MapEntity{e})

	band := v.planeSprites()
	if len(band) != 4 {
		t.Fatalf("the band holds %d entries, want 4 — one back mark, the sprite, two front marks\ngot %+v", len(band), band)
	}
	if band[0].Effect == nil || band[0].Frame != nil {
		t.Errorf("band[0] = %+v, want the depth>0 mark before the sprite", band[0])
	}
	if band[1].Frame == nil || band[1].Effect != nil {
		t.Errorf("band[1] = %+v, want the actor's own sprite", band[1])
	}
	for i := 2; i < 4; i++ {
		if band[i].Effect == nil || band[i].Frame != nil {
			t.Errorf("band[%d] = %+v, want a depth<=0 mark after the sprite", i, band[i])
		}
	}

	// And the position is the claim's: the actor's own cell anchor, plus dx and
	// dy, minus depth, minus the sheet's two centring halves — over the SAME
	// relief lift the actor's own sprite takes, read off the projection here
	// rather than restated, so the mark and the actor cannot part on a slope.
	anchorX := 0*terrain.CellSize + terrain.CellSize/2
	anchorY := 1*terrain.CellSize + terrain.CellSize/2 - v.proj.AnchorHeight(0, 1) - v.proj.MinV
	want := screenRect{X: float64(anchorX + 1 - 4), Y: float64(anchorY - 20 - 5 - 4), W: 8, H: 8}
	if band[0].screenRect != want {
		t.Errorf("the back mark landed at %+v, want %+v", band[0].screenRect, want)
	}
}

// TestAnEntityWithNoMarksDrawsExactlyWhatItDidBefore — the band an unmarked
// entity produces is the one it produced before this story, so no frame of a
// mission without a marking effect changes.
func TestAnEntityWithNoMarksDrawsExactlyWhatItDidBefore(t *testing.T) {
	v := identityViewer(t, cliffGrid(), cliffW*terrain.CellSize, cliffCanvasH)
	v.SetEntities([]MapEntity{withFrame(image.Pt(0, 1), entityArtA())})
	band := v.planeSprites()
	if len(band) != 1 || band[0].Effect != nil {
		t.Fatalf("an unmarked entity produced %+v, want its sprite alone", band)
	}
}

// TestAMarkWhoseSheetCannotAnswerDrawsNothing — a nil sheet and a phase the
// sheet does not hold are the two refusals a spell object already takes, and a
// mark takes them the same way rather than drawing a placeholder.
func TestAMarkWhoseSheetCannotAnswerDrawsNothing(t *testing.T) {
	v := identityViewer(t, cliffGrid(), cliffW*terrain.CellSize, cliffCanvasH)
	e := withFrame(image.Pt(0, 1), entityArtA())
	e.Marks = []UnitMark{
		{Mark: terrain.EffectMark{Depth: 5}},
		{Sheet: markSheet(), Mark: terrain.EffectMark{Depth: 5, Phase: 9}},
	}
	v.SetEntities([]MapEntity{e})
	if band := v.planeSprites(); len(band) != 1 || band[0].Effect != nil {
		t.Fatalf("two unresolvable marks produced %+v, want the sprite alone", band)
	}
}

func TestTargetMarksUseCurrentFinePoseAndBothActorPasses(t *testing.T) {
	v := identityViewer(t, cliffGrid(), cliffW*terrain.CellSize, cliffCanvasH)
	e := withFrame(image.Pt(0, 1), entityArtA())
	e.Marks = []UnitMark{
		{Sheet: markSheet(), Mark: terrain.EffectMark{DX: 3, DY: -12, Depth: 5, Record: terrain.MarkKind(6)}},
		{Sheet: markSheet(), Mark: terrain.EffectMark{DX: -2, DY: -18, Depth: -4, Record: terrain.MarkKind(11)}},
	}
	back, front := v.entityMarkRects(e)
	if len(back) != 1 || len(front) != 1 {
		t.Fatal("target kinds did not enter both actor passes")
	}
	e.FinePosition, e.FineX, e.FineY = true, 192, 64
	movedBack, movedFront := v.entityMarkRects(e)
	shift := float64(terrain.CellSize / 4)
	// The marks rise with the ground under the moved centre (TERR-327).
	rise := float64(v.unitRise(e.Cell, image.Pt(terrain.CellSize/4, -terrain.CellSize/4)) - v.unitRise(e.Cell, image.Point{}))
	for _, pair := range [][2]staticScreenRect{{back[0], movedBack[0]}, {front[0], movedFront[0]}} {
		if pair[1].X-pair[0].X != shift || pair[1].Y-pair[0].Y != -shift-rise {
			t.Fatal("target mark used an old cell anchor instead of current fine pose", pair)
		}
	}
	v.SetEntities([]MapEntity{e})
	band := v.planeSprites()
	if len(band) != 3 || band[0].Effect == nil || band[1].Frame == nil || band[2].Effect == nil {
		t.Fatal("target mark passes did not surround the current actor", band)
	}
}

func TestMarksAndNumeralsShareALargeUnitsBodyAnchor(t *testing.T) {
	for _, side := range []int{1, 2, 3} {
		for _, relief := range []bool{false, true} {
			art := entityArtA()
			art.TileSize = side
			e := withFrame(shiftSpriteCell, art)
			e.ID, e.TokenSize, e.HP, e.MaxHP = 1, side, 50, 100
			e.FinePosition, e.FineX, e.FineY = true, 192, 64
			e.Marks = []UnitMark{
				{Sheet: markSheet(), Mark: terrain.EffectMark{DX: 7, DY: -12, Depth: 5}},
				{Sheet: markSheet(), Mark: terrain.EffectMark{DX: -3, DY: -24, Depth: -4}},
			}
			v := shiftViewer(t, relief, []MapEntity{e}, 0, 0)
			sprites, _, _ := v.entityLayer()
			if len(sprites) != 1 {
				t.Fatal("body absent")
			}
			body := sprites[0].Ground()
			want := image.Pt(e.Cell.X*32+side*16+8, e.Cell.Y*32+side*16-8+shiftLift(shiftProjection(), relief, e.Cell))
			want.Y -= v.unitRise(e.Cell, image.Pt(side*16-8, side*16-24))
			if body != want {
				t.Fatalf("side %d relief %v body %v, want %v", side, relief, body, want)
			}
			back, front := v.entityMarkRects(e)
			if len(back) != 1 || len(front) != 1 {
				t.Fatal("mark passes absent")
			}
			for i, r := range []staticScreenRect{back[0], front[0]} {
				m := e.Marks[i]
				x, y := v.cam.ScreenToWorld(r.X, r.Y)
				anchor := image.Pt(int(x)-m.Mark.DX+m.Sheet.CenterX, int(y)-m.Mark.DY+m.Mark.Depth+m.Sheet.CenterY)
				if anchor != body {
					t.Fatalf("side %d relief %v mark %d anchor %v, body %v", side, relief, i, anchor, body)
				}
			}
			off := image.Pt(-16, -48)
			v.numerals = []damageNumeral{{victim: e.ID, off: off, pic: image.NewRGBA(image.Rect(0, 0, 4, 6))}}
			placed := v.numeralPlacements()
			x, y := v.cam.WorldToScreen(float64(body.X+off.X), float64(body.Y+16+off.Y))
			if len(placed) != 1 || placed[0].At != image.Pt(int(x), int(y)) {
				t.Fatalf("side %d relief %v numeral left the body anchor: %+v", side, relief, placed)
			}
		}
	}
}
