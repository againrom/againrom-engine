package ui

import (
	"encoding/json"
	"image"
	"testing"

	"againrom/pkg/editormcp"
)

// fillProbe is a brush host that offers 7 look-alike tiles for class 2 and
// one for any other class.
type fillProbe struct{ *brushProbe }

func (fillProbe) BrushVariants(class int) int {
	if class == 2 {
		return 7
	}
	return 1
}

// BrushVariantSwatch answers a picture as wide as the variant's number.
func (fillProbe) BrushVariantSwatch(_ int, f BrushFill) *image.RGBA {
	return image.NewRGBA(image.Rect(0, 0, f.Variant+1, 1))
}

func fillEditor(t *testing.T) (*MapEditor, *brushProbe) {
	t.Helper()
	e, p := brushEditor(t)
	e.doc.Edits = fillProbe{p}
	_ = e.Key("terrain")
	e.ShowCell(image.Pt(30, 30))
	standAside(t, e)
	return e, p
}

// The brush window shows the centre fill row, its buttons choose pattern,
// random or a variant, the choice goes with the stroke, and it is kept while
// the terrain changes (a variant held inside the terrain's own).
func TestBrushWindowFillRowChoosesTheCentreFill(t *testing.T) {
	e, p := fillEditor(t)
	s, _ := e.listSpec()
	if len(s.Rows) != 4 || s.Rows[2].Label != "Centre" || s.Rows[2].Value != "Random" || s.Rows[3].Value != "Any ground" {
		t.Fatalf("brush list rows %+v", s.Rows)
	}
	stroke := func() BrushStroke {
		drag(e, image.Pt(30, 30))
		return p.strokes[len(p.strokes)-1]
	}
	if f := stroke().Fill; f.Mode != BrushFillRandom {
		t.Fatalf("a fresh brush strokes with %+v, not random", f)
	}
	pressBrushButton(t, e, 2, 0)
	if s, _ = e.listSpec(); s.Rows[2].Value != "Pattern" {
		t.Fatalf("fill row reads %q after Pattern", s.Rows[2].Value)
	}
	if f := stroke().Fill; f != (BrushFill{}) {
		t.Fatalf("Pattern strokes with %+v", f)
	}
	pressBrushButton(t, e, 2, 1)
	if s, _ = e.listSpec(); s.Rows[2].Value != "Random" {
		t.Fatalf("fill row reads %q after Random", s.Rows[2].Value)
	}
	if f := stroke().Fill; f.Mode != BrushFillRandom {
		t.Fatalf("stroke fill %+v, want random", f)
	}
	pressBrushButton(t, e, 2, 3)
	pressBrushButton(t, e, 2, 3)
	if s, _ = e.listSpec(); s.Rows[2].Value != "Variant 2 of 7" {
		t.Fatalf("fill row reads %q", s.Rows[2].Value)
	}
	if f := stroke().Fill; f != (BrushFill{Mode: BrushFillVariant, Variant: 1}) {
		t.Fatalf("stroke fill %+v, want variant 2", f)
	}
	if s, _ = e.listSpec(); s.ListPicture == nil || s.ListPicture.Bounds().Dx() != 2 {
		t.Fatalf("the preview under variant 2 is %v, not the host's variant swatch", s.ListPicture)
	}
	pressBrushButton(t, e, 2, 1)
	if s, _ = e.listSpec(); s.ListPicture != nil && s.ListPicture.Bounds().Dy() == 1 {
		t.Fatal("the random fill's preview shows a variant swatch")
	}
	pressBrushButton(t, e, 2, 3)
	pressBrushButton(t, e, 2, 3)
	pressBrushButton(t, e, 2, 2)
	pressBrushButton(t, e, 2, 2)
	if s, _ = e.listSpec(); s.Rows[2].Value != "Variant 7 of 7" {
		t.Fatalf("minus from the first variant reads %q", s.Rows[2].Value)
	}
	_ = e.Key("down") // the next terrain has one tile: nothing to choose, no fill row
	if s, _ = e.listSpec(); len(s.Rows) != 3 || s.Grid != nil {
		t.Fatalf("a one-tile terrain shows rows %+v", s.Rows)
	}
	if f := stroke().Fill; f != (BrushFill{}) {
		t.Fatalf("one-tile terrain strokes with %+v", f)
	}
	_ = e.Key("up")
	if s, _ = e.listSpec(); len(s.Rows) != 4 || s.Rows[2].Value != "Variant 7 of 7" {
		t.Fatalf("back on the seven-tile terrain rows %+v", s.Rows)
	}
	pressBrushButton(t, e, 2, 0)
	if f := stroke().Fill; f != (BrushFill{}) {
		t.Fatalf("Pattern strokes with %+v", f)
	}
}

// The Terrain window's variants grid shows the terrain's tiles twice: a
// click in the Paint with row makes that tile the fill and the preview, a
// click in the Random from row marks it for the random fill of that terrain
// alone; the mask row's Only water goes with the stroke. The paint tool takes
// the same variant, pool and mask, and refuses a pool or mask out of range.
func TestTerrainVariantGridPicksMarksAndMasks(t *testing.T) {
	e, p := fillEditor(t)
	stroke := func() BrushStroke {
		drag(e, image.Pt(30, 30))
		return p.strokes[len(p.strokes)-1]
	}
	click := func(n int) {
		t.Helper()
		r, ok := e.controlPlaceGridCellRect(n)
		if !ok {
			t.Fatalf("no variants grid cell %d", n)
		}
		passClick(e, r)
	}
	s, _ := e.listSpec()
	if g := s.Grid; g == nil || len(g.Cells) != 14 || len(g.RowHeads) != 2 || g.RowHeads[0] != "Paint with" || g.RowHeads[1] != "Random from" ||
		g.Cells[3].Icon.Bounds().Dx() != 4 || g.Cells[10].Icon.Bounds().Dx() != 4 {
		t.Fatalf("variants grid %+v", s.Grid)
	}
	click(3)
	if s, _ = e.listSpec(); s.Rows[2].Value != "Variant 4 of 7" || !s.Grid.Cells[3].Pressed || s.ListPicture.Bounds().Dx() != 4 {
		t.Fatalf("after a click on tile 4: fill %q, preview %v", s.Rows[2].Value, s.ListPicture.Bounds())
	}
	if f := stroke().Fill; f != (BrushFill{Mode: BrushFillVariant, Variant: 3}) {
		t.Fatalf("stroke fill %+v, want variant 4", f)
	}
	click(7 + 1)
	click(7 + 4)
	click(7 + 6)
	click(7 + 6)
	if s, _ = e.listSpec(); s.Rows[2].Value != "Random" || !s.Grid.Cells[8].Ticked || !s.Grid.Cells[11].Ticked || s.Grid.Cells[13].Ticked {
		t.Fatalf("after marking tiles 2 and 5: fill %q, grid %+v", s.Rows[2].Value, s.Grid.Cells)
	}
	if f := stroke(); f.Fill != (BrushFill{Mode: BrushFillRandom, Pool: 1<<1 | 1<<4}) || f.Mask != BrushMaskAll {
		t.Fatalf("stroke %+v, want random from tiles 2 and 5 over any ground", f)
	}
	pressBrushButton(t, e, 3, 1)
	if s, _ = e.listSpec(); s.Rows[3].Value != "Only water" {
		t.Fatalf("mask row reads %q", s.Rows[3].Value)
	}
	if f := stroke(); f.Mask != BrushMaskWater {
		t.Fatalf("stroke mask %v, want only water", f.Mask)
	}
	e.brush.pools[5] = 1 // another terrain's marks do not reach this one
	if f := stroke().Fill; f.Pool != 1<<1|1<<4 {
		t.Fatalf("pool %b", f.Pool)
	}

	mcp := newMCPPipe(t, e)
	n := len(p.strokes)
	if r := mcp.tool(t, "paint", map[string]any{"plane": "terrain", "value": 2, "cells": [][]int{{30, 30}}, "fill": "random", "pool": []int{0, 6},
		"mask": "water"}); r.IsError || len(p.strokes) != n+1 {
		t.Fatalf("paint with pool and mask: %+v", r)
	}
	if got := p.strokes[n]; got.Fill != (BrushFill{Mode: BrushFillRandom, Pool: 1 | 1<<6}) || got.Mask != BrushMaskWater {
		t.Fatalf("tool stroke %+v", got)
	}
	for _, bad := range []map[string]any{
		{"plane": "terrain", "value": 2, "cells": [][]int{{30, 30}}, "fill": "random", "pool": []int{7}},
		{"plane": "terrain", "value": 2, "cells": [][]int{{30, 30}}, "mask": "lava"},
		{"plane": "height", "value": 2, "cells": [][]int{{30, 30}}, "mask": "water"},
	} {
		var r editormcp.Result
		if b := mcp.request(t, "tools/call", map[string]any{"name": "paint", "arguments": bad}); json.Unmarshal(b, &r) != nil || !r.IsError || len(p.strokes) != n+1 {
			t.Fatalf("paint %v accepted: %s", bad, b)
		}
	}
}

// A host without tile variants shows no fill row, and the height brush shows
// none either: its third row is the strength.
func TestBrushWindowHasNoFillRowWithoutVariants(t *testing.T) {
	e, _ := brushEditor(t)
	_ = e.Key("terrain")
	if s, _ := e.listSpec(); len(s.Rows) != 3 || s.Grid != nil {
		t.Fatalf("rows %+v", s.Rows)
	}
	e2, _ := fillEditor(t)
	_ = e2.Key("height")
	if s, _ := e2.listSpec(); len(s.Rows) != 3 || s.Rows[2].Label != "Strength" {
		t.Fatalf("height brush rows %+v", s.Rows)
	}
}
