package game

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"sync/atomic"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// BrushTerrains lists the terrains the window can paint, from the model's
// palette, each with a swatch of its base word from the install's tiles.
func (s *mapInspectionEdits) BrushTerrains() []ui.BrushTerrain {
	swatches := s.inspector.terrainSwatches()
	out := make([]ui.BrushTerrain, len(mapedit.Palette))
	for i, p := range mapedit.Palette {
		out[i] = ui.BrushTerrain{Class: int(p.Class), Name: p.Name, Swatch: swatches[i]}
	}
	return append(out, modBrushTerrains(s.inspector.table, s.inspector.tiles, plainText)...)
}

// terrainSwatches is one picture per Palette row: the cell its base word
// draws from the installed tileset, nil where the install lacks it. They are
// drawn once and kept.
func (x *MapInspector) terrainSwatches() []*image.RGBA {
	if x.swatches != nil {
		return x.swatches
	}
	x.swatches = make([]*image.RGBA, len(mapedit.Palette))
	for i, p := range mapedit.Palette {
		x.swatches[i] = swatchOf(x.tiles, p.Word)
	}
	return x.swatches
}

// swatchOf is the cell tile word w draws from tiles; nil where tiles lack it.
func swatchOf(tiles *terrain.Tileset, w uint16) *image.RGBA {
	ref := terrain.Resolve(w)
	cell := tiles.Slot(ref.Slot).SubCell(ref.Sub)
	if cell == nil {
		return nil
	}
	pic := image.NewRGBA(cell.Bounds())
	draw.Draw(pic, pic.Bounds(), cell, cell.Bounds().Min, draw.Src)
	return pic
}

func (row *editRow) inspectPassability(d *ui.InspectionDocument, m *alm.Map, t *mapload.Table) {
	arms := row.marks.GroundArms(m, t)
	d.Passability = make([]ui.PassArm, len(arms))
	for i, a := range arms {
		d.Passability[i] = ui.PassArm(a)
	}
	for _, r := range row.marks.Rows {
		d.PassArms = append(d.PassArms, ui.PassArmRow{Arm: ui.PassArm(r.Arm), Word: r.Word, Border: r.Arm == mapload.GroundBorder})
	}
	for _, r := range row.marks.PlaneValueRows {
		d.PassValueRows = append(d.PassValueRows, ui.PassValueRow{Value: r.Value, Kinds: r.Kinds, Word: r.Word})
	}
	if len(row.marks.PlaneValueRows) > 0 {
		d.PassValues = make([]uint8, len(arms))
		for i, a := range arms {
			d.PassValues[i] = row.marks.MarkValue(a)
		}
	}
	d.PassNote, d.PassClosed, d.PassBrush = row.passNoteWord, row.passClosedWord, row.passBrush
}

// BrushObjects lists the rows of the objects list: the clear row, then each
// class the installed registry names and the game can draw, by placement
// byte. A row with a scenery word returns a new list of the rows whose code
// is 0 or whose name is not "": a class with no name is a burning picture,
// and the second game's list shows no raw number. The other game's classes the
// open mod can take follow them.
func (s *mapInspectionEdits) BrushObjects() []ui.BrushObject {
	if s.row().sceneryLabel == "" {
		return s.withOtherObjects(s.inspector.objectRows)
	}
	rows := make([]ui.BrushObject, 0, len(s.inspector.objectRows))
	for _, r := range s.inspector.objectRows {
		if r.Code == 0 || r.Name != "" {
			rows = append(rows, r)
		}
	}
	return s.withOtherObjects(rows)
}

// Paint applies one stroke to the model as one edit.
func (s *mapInspectionEdits) Paint(op ui.BrushStroke) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	rule, ok := s.model.PlaneRule(brushPlanes[op.Plane].Plane)
	if !ok {
		return nil, s.refuse()
	}
	if rule.Values != nil && (!slices.Contains(rule.Values, op.Value) || len(op.Forest.Kinds) > 0) {
		return nil, wordErr(rule.Refusal)
	}
	if op.Plane == ui.BrushPlaneObjects {
		for i, code := range append([]int{op.Value}, op.Forest.Kinds...) {
			if !slices.ContainsFunc(s.BrushObjects(), func(r ui.BrushObject) bool { return r.Code == code }) || i > 0 && code == 0 {
				return nil, wordErr("editor.err.notclass", code)
			}
		}
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		op := op
		if op.Plane == ui.BrushPlaneObjects {
			var ok bool
			var err error
			if op, ok, err = s.placedObjects(op); err != nil || !ok {
				return false, err
			}
		}
		changed, err := paintStroke(m, op, s.inspector.table)
		if band := (*mapedit.BandError)(nil); errors.As(err, &band) {
			return false, wordErr("editor.err.brushband", band.Band)
		}
		return changed, err
	})
}

// BrushObjectIcon is the picture of an object class the forest grid shows:
// its frame from the installed sprites, or the other game's for a class of
// it the mod has not taken, nil where the install has none.
func (s *mapInspectionEdits) BrushObjectIcon(code int) *image.RGBA {
	set := s.inspector.statics
	if b, other := otherObjectKind.class(int64(code)); other {
		if v, ok := s.otherHeld(otherObjectKind)[int64(code)]; ok && set != nil && v > 0 && v < int64(len(set.Classes)) && set.Classes[v] != nil {
			code = int(v)
		} else {
			set, _, _ = s.otherGameObjects()
			code = b
		}
	}
	if set != nil && code > 0 && code < len(set.Classes) && set.Classes[code] != nil && set.Classes[code].Frame != nil {
		return set.Classes[code].Frame.RGBA()
	}
	return nil
}

// terrainFillBrush is the terrain brush's words and fill for terrain class
// value under the window's fill: the one builder both the stroke and the
// preview read. found is false for a mod group the table does not hold or
// that has no frame.
func terrainFillBrush(table *mapload.Table, value int, fill ui.BrushFill) (b mapedit.Brush, found bool) {
	b = mapedit.Brush{Plane: mapedit.PlaneTile, Value: value, Fill: mapedit.Fill{Mode: brushFills[fill.Mode], Variant: fill.Variant, Pool: fill.Pool},
		Blends: groupBlends(table)}
	g, isGroup := mapedit.BrushGroup(value)
	if !isGroup {
		return b, true
	}
	row, ok := table.ModTerrainGroup(g)
	if !ok {
		return b, false
	}
	if row.Secondary != 0 {
		// A blended group paints by the corner rule, as an install terrain.
		return b, true
	}
	b.Words = groupWords(row)
	return b, len(b.Words) > 0
}

// BrushVariantSwatch is the cell the stroke paints at a centre cell for a
// chosen variant of terrain class: the word terrainFillBrush's fill gives,
// drawn from the install's tiles. nil for any other fill.
func (s *mapInspectionEdits) BrushVariantSwatch(class int, fill ui.BrushFill) *image.RGBA {
	if fill.Mode != ui.BrushFillVariant {
		return nil
	}
	b, found := terrainFillBrush(s.inspector.table, class, fill)
	if !found {
		return nil
	}
	w, ok := b.FillWord(0, 0)
	if !ok {
		return nil
	}
	return swatchOf(s.inspector.tiles, w)
}

// BrushVariants is how many look-alike tiles the terrain class has.
func (s *mapInspectionEdits) BrushVariants(class int) int {
	if g, ok := mapedit.BrushGroup(class); ok {
		row, _ := s.inspector.table.ModTerrainGroup(g)
		if row.Secondary != 0 {
			return len(mapedit.Variants(mapedit.GroupClass(g), groupBlends(s.inspector.table)...))
		}
		return len(groupWords(row))
	}
	return len(mapedit.Variants(uint8(class)))
}

// strokes counts the random fills of this process, so two strokes in one clock
// tick still take different seeds.
var strokes atomic.Uint64

// strokeSeed is the seed of one random fill: the session clock's reading and
// the stroke's number, so no two strokes of a process share an interior.
// Tests replace it.
var strokeSeed = func() uint64 { return clockSessionSeed() + strokes.Add(1) }

// brushFills maps the window's fill modes to the model's.
var brushFills = map[ui.BrushFillMode]mapedit.FillMode{
	ui.BrushFillPattern: mapedit.FillPattern,
	ui.BrushFillRandom:  mapedit.FillRandom,
	ui.BrushFillVariant: mapedit.FillVariant,
}

// brushMasks are the terrain kinds a stroke under each of the window's
// masks may replace; the window's All mask is not listed and replaces any.
var brushMasks = map[ui.BrushMask][]uint8{
	ui.BrushMaskWater: {mapedit.ClassWater},
}

// brushPlanes maps the window's plane to the model's, with the fall-off the
// plane's brush takes.
var brushPlanes = map[ui.BrushPlane]mapedit.Brush{
	ui.BrushPlaneTerrain:     {Plane: mapedit.PlaneTile},
	ui.BrushPlaneHeight:      {Plane: mapedit.PlaneHeight, Falloff: mapedit.FalloffCosine},
	ui.BrushPlaneObjects:     {Plane: mapedit.PlaneObject},
	ui.BrushPlanePassability: {Plane: mapedit.PlaneImpassable},
	ui.BrushPlaneBridge: {Plane: mapedit.PlaneStructure, Rectangles: mapedit.RectangleBrush{
		Kind: alm.ObjectExtKind, Owner: 1, Minimum: image.Pt(3, 2), MaxSpan: 255,
		Delete: func(m *mapedit.Editor, i int) error { return deleteObject(m, mapedit.KindStructure, i) },
	}},
}

func brushForStroke(m *mapedit.Editor, op ui.BrushStroke) (mapedit.Brush, bool) {
	b, ok := brushPlanes[op.Plane]
	b.Value, b.Radius, b.Shape, b.Set, b.Flat = op.Value, op.Radius, brushShapes[op.Shape], op.Set, op.Flat
	if rule, _ := m.PlaneRule(b.Plane); rule.Minimum != (image.Point{}) {
		b.Rectangles.Minimum = rule.Minimum
	}
	return b, ok
}

// paintStroke runs a window stroke on the model as one brush of its plane. A
// Raise or Lower stroke's mode is data on the height brush: Step adds the
// change once to each covered cell with no fall-off, Level is the flat set
// at the pressed cell's height plus the change, Smooth the cosine add. A
// forest stroke draws from a fresh seeded source and is fenced off the cells
// the table's structure footprints attach; a nil table fences none.
func paintStroke(m *mapedit.Editor, op ui.BrushStroke, table *mapload.Table) (bool, error) {
	b, ok := brushForStroke(m, op)
	if !ok {
		return false, fmt.Errorf("no brush plane %d", op.Plane)
	}
	if op.Plane == ui.BrushPlaneHeight && !op.Set {
		switch op.Mode {
		case ui.HeightModeStep:
			b.Falloff, b.Once = mapedit.FalloffNone, true
		case ui.HeightModeLevel:
			b.Set, b.Flat, b.Relative = true, true, true
		}
	}
	if op.Plane == ui.BrushPlaneBridge {
		doc, err := m.Map()
		if err != nil {
			return false, err
		}
		other := *doc
		other.Objects = nil
		for i, o := range doc.Objects {
			kind, err := m.StructureKind(i)
			if err != nil {
				return false, err
			}
			if kind != b.Rectangles.Kind {
				other.Objects = append(other.Objects, o)
			}
		}
		b.Rectangles.Fenced = mapload.StructureCells(&other, table)
	}
	if op.Plane == ui.BrushPlaneObjects && len(op.Forest.Kinds) > 0 {
		var fenced []bool
		if !op.Forest.Thin {
			doc, err := m.Map()
			if err != nil {
				return false, err
			}
			fenced = forestFence(doc, table)
		}
		b.Scatter = mapedit.Scatter{Classes: op.Forest.Kinds, Share: op.Forest.Share, Thin: op.Forest.Thin,
			Draw: random.NewGo(int64(strokeSeed())).Intn, Fenced: fenced}
		b.KindOf = table.TileClass
	}
	if op.Plane == ui.BrushPlaneTerrain {
		tb, found := terrainFillBrush(table, op.Value, op.Fill)
		if !found {
			g, _ := mapedit.BrushGroup(op.Value)
			return false, wordErr("editor.err.terraingroup", g)
		}
		b.Words, b.Fill, b.Blends = tb.Words, tb.Fill, tb.Blends
		b.Replace, b.KindOf = brushMasks[op.Mask], table.TileClass
		if b.Fill.Mode == mapedit.FillRandom {
			b.Fill.Draw = random.NewGo(int64(strokeSeed())).Intn
		}
	}
	return m.Paint(b, strokeCells(op), mapload.TileClass)
}

// forestFence is the per-cell plane a planting stroke keeps clear: the cells
// the table's structure footprints attach (none for a nil table), the
// party's drop cells and the cells units stand on, the cells the map report
// checks for a blocked drop or unit.
func forestFence(doc *alm.Map, table *mapload.Table) []bool {
	var fenced []bool
	if table != nil {
		fenced = mapload.StructureCells(doc, table)
	}
	if len(fenced) != int(doc.Width)*int(doc.Height) {
		fenced = make([]bool, int(doc.Width)*int(doc.Height))
	}
	fence := func(cell image.Point) {
		if cell.In(image.Rect(0, 0, int(doc.Width), int(doc.Height))) {
			fenced[cell.Y*int(doc.Width)+cell.X] = true
		}
	}
	for _, d := range mapload.DropCells(doc) {
		fence(image.Pt(int(d.X), int(d.Y)))
	}
	for _, u := range doc.Units {
		fence(unitCell(u))
	}
	return fenced
}

// brushShapes is the model's shape of each window shape.
var brushShapes = map[ui.BrushShape]mapedit.BrushShape{ui.BrushCircle: mapedit.BrushCircle, ui.BrushSquare: mapedit.BrushSquare}

func strokeCells(op ui.BrushStroke) []mapedit.Cell {
	cells := make([]mapedit.Cell, len(op.Cells))
	for i, c := range op.Cells {
		cells[i] = mapedit.Cell{X: c.X, Y: c.Y}
	}
	return cells
}

// BrushCells is every cell of the map a stroke touches, each once: the
// model's own brush walk, so the marker shows what Paint writes.
func (s *mapInspectionEdits) BrushCells(op ui.BrushStroke) []image.Point {
	b, ok := brushForStroke(s.model, op)
	if !ok {
		return nil
	}
	var out []image.Point
	for _, c := range s.model.StrokeFootprint(b, strokeCells(op)) {
		out = append(out, image.Pt(c.X, c.Y))
	}
	return out
}

// BrushMaxRadius is the largest radius the model takes.
func (s *mapInspectionEdits) BrushMaxRadius() int { return mapedit.MaxRadius }

// objectBrushRows builds the objects list: the clear row, then every class of
// the object registry the game can draw (a class with a frame), in placement
// byte order, named by its DescText. A mod class the catalog does not hold
// takes its own name and palette; the install's classes are built unchanged.
func objectBrushRows(catalog *ObjectCatalog, set *terrain.StaticSet) []ui.BrushObject {
	rows := []ui.BrushObject{{Code: 0}}
	if set == nil {
		return rows
	}
	for b := 1; b <= 0xff; b++ {
		c := set.Classes[b]
		if c == nil || c.Frame == nil {
			continue
		}
		name := ""
		palette, _ := editorPalette(objectPaletteInput(nil))
		installed := false
		if catalog != nil {
			if oc, ok := catalog.ByCode(byte(b)); ok {
				name = catalog.Name(byte(b))
				palette, _ = editorPalette(objectPaletteInput(oc))
				installed = true
			}
		}
		if !installed && c.Name != "" {
			name = c.Name
			palette, _ = editorPalette(paletteInput{Tree: c.Tree})
		}
		rows = append(rows, ui.BrushObject{Code: b, Name: name, Palette: palette})
	}
	return rows
}
