package ui

import (
	"image"
	"image/color"
	"math"

	"againrom/pkg/render/camera"
	"againrom/pkg/render/terrain"
)

// DIV-1281, AI-MINIMAP-062

var minimapBox = image.Pt(200, 200)

// The minimap's own authored colours (spec D-4).
//
// minimapFill and minimapBorder echo AuthoredReadoutLayout's own palette
// (readout.go) rather than inventing a third one, so every authored box in
// this window reads as one family.
//
// minimapLocalColor and minimapOtherColor are deliberately far apart in
// hue — green against red — so the one dot that means "you" is legible even
// as a single pixel, which is the smallest a mark can be drawn at (plan
// R-3's sampled mode, over a large map).
var (
	minimapFill   = color.RGBA{R: 0x10, G: 0x12, B: 0x18, A: 0xff}
	minimapBorder = color.RGBA{R: 0x8a, G: 0x74, B: 0x46, A: 0xff}

	minimapLocalColor = color.RGBA{R: 0x40, G: 0xff, B: 0x40, A: 0xff}
	minimapOtherColor = color.RGBA{R: 0xff, G: 0x40, B: 0x40, A: 0xff}

	minimapUnseenColor = color.RGBA{A: 0xff}

	// minimapLootColor marks a ground sack. It is amber, apart from the local
	// green, the other red and the white view outline.
	minimapLootColor = color.RGBA{R: 0xff, G: 0xc8, B: 0x20, A: 0xff}

	// minimapViewColor outlines what the camera can see: the original's
	// white, as its first-mission shot draws it.
	minimapViewColor = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
)

// minimapMark is one coloured rectangle on the minimap. Loot marks a ground
// sack and takes precedence over Local. The composer draws Under marks first,
// then loot marks, then the rest, so a sack shows over a structure and a unit
// standing on a sack shows the unit's colour. Size is the extent in cells,
// zero meaning one cell. A nonzero Colour is the mark's own colour; a zero one
// takes the symbolic local, other or loot colour.
type minimapMark struct {
	Cell   image.Point
	Local  bool
	Loot   bool
	Under  bool
	Size   image.Point
	Colour color.RGBA
}

// minimapPlan is the data one minimap picture is composed from: the cell
// grid, the colour of each output pixel, the marks and the camera outline.
// minimapProducePlan is its one producer, composeMinimapPlan the one builder
// of its picture.
type minimapPlan struct {
	cols, rows int
	// pixel is the colour of output pixel at, which shows cell (col, row).
	// A zero alpha leaves the pixel transparent.
	pixel func(col, row int, at image.Point) color.RGBA
	marks []minimapMark
	// view is the outlined cell range and edges the output pixels its outline
	// encloses at scale num/den in a picture of size.
	view       image.Rectangle
	viewColour color.RGBA
	edges      func(view image.Rectangle, num, den int, size image.Point) image.Rectangle
}

// minimapRules is everything that differs between the minimap pictures a
// viewer can draw. minimapProducePlan reads it for every picture; a rule is a
// value called for every instance, so neither picture has a path of its own.
type minimapRules struct {
	// sample is the terrain colour of a cell's tile word, shade the cell's
	// brightness on it, and source what the two read beside the grid and the
	// tileset: the built colours are kept until it changes.
	sample func(word uint16, col, row int) color.RGBA
	shade  func(c color.RGBA, col, row int) color.RGBA
	source minimapColourSource
	// fog is the colour pixel at of the box shows for grid cell (col, row),
	// whose terrain colour is t.
	fog func(t color.RGBA, col, row int, at image.Point) color.RGBA
	// marks is which marks the picture shows and in which colours.
	marks minimapMarkRules
	// outline is the outlined cell range from the camera's cells and the
	// window; edges is the plan's.
	outline func(view, win image.Rectangle) image.Rectangle
	edges   func(view image.Rectangle, num, den int, size image.Point) image.Rectangle
	// origin is where a picture of size stands in the installed box, whose
	// left seam is seam wide.
	origin func(size image.Point, seam int) image.Point
	// repaint is the counter difference below which the last picture stays.
	repaint int32
}

// minimapColourSource names the lookup and the level plane terrain colours
// were built from; nil for a rule that reads none.
type minimapColourSource struct {
	lookup *image.RGBA
	levels *uint8
}

// minimapMarkRules is the gates and colours one mark walk reads.
type minimapMarkRules struct {
	// colour is an owner's mark colour, false for an owner with no mark. A
	// zero colour takes the composer's own local or other colour.
	colour func(owner uint32) (color.RGBA, bool)
	// unit and structure report whether one gets a mark.
	unit      func(e MapEntity) bool
	structure func(s MapStructure) bool
	// unitSize is the extent a unit mark asks for; zero is the mark's own cell.
	unitSize image.Point
}

// minimapRulesFor is the rule value of the picture the viewer draws.
func (v *Viewer) minimapRulesFor() minimapRules {
	if v.minimapOriginalActive() {
		return v.minimapInstalledRules()
	}
	return v.minimapSymbolicRules()
}

// minimapProducePlan is the one producer of a minimap plan: the rule value's
// colours, fog, marks and outline, moved to g's window. A one-cell mark
// outside the window is dropped; a mark with its own Size is kept and clipped
// by the composer. Windowing, mark translation and the outline are written
// here once.
func (v *Viewer) minimapProducePlan(g minimapGeom) minimapPlan {
	r := v.minimapRulesFor()
	colours := v.minimapTerrainColours(r)
	cols, offset := v.grid.Width, g.Content.Min.Sub(g.Box.Min)
	win := image.Rectangle{Min: g.Origin, Max: g.Origin.Add(image.Pt(g.Cols, g.Rows))}
	var marks []minimapMark
	for _, m := range v.minimapPlanMarks(r.marks) {
		if m.Size == (image.Point{}) && !m.Cell.In(win) {
			continue
		}
		m.Cell = m.Cell.Sub(g.Origin)
		marks = append(marks, m)
	}
	return minimapPlan{
		cols: g.Cols, rows: g.Rows,
		pixel: func(col, row int, at image.Point) color.RGBA {
			gc, gr := col+g.Origin.X, row+g.Origin.Y
			return r.fog(colours[gr*cols+gc], gc, gr, offset.Add(at))
		},
		marks:      marks,
		view:       r.outline(v.minimapViewCells(), win).Sub(g.Origin),
		viewColour: minimapViewColor,
		edges:      r.edges,
	}
}

// minimapSymbolicRules is the picture of a viewer with no paint data: the
// sampled tile colours with each cell's own fog, the crystal showing through
// an unseen cell, one mark per living or restorable unit, composed every frame
// and centred in the box. A tile's colour is the one pixel at its sub-cell's
// centre; a tile with no picture has terrain.PlaceholderColor. A whole-map
// window keeps the camera's cells unclipped.
func (v *Viewer) minimapSymbolicRules() minimapRules {
	crystal := v.dialogFrame != nil && v.dialogFrame.Minimap != nil
	whole := image.Rect(0, 0, v.grid.Width, v.grid.Height)
	return minimapRules{
		sample: func(word uint16, col, row int) color.RGBA {
			ref := v.resolveCell(word, col, row)
			img := v.set.Slot(ref.Slot).SubCell(ref.Sub)
			if img == nil {
				return terrain.PlaceholderColor
			}
			b := img.Bounds()
			return paletteRGBA(img, b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2)
		},
		shade: func(c color.RGBA, _, _ int) color.RGBA { return c },
		fog: func(t color.RGBA, col, row int, _ image.Point) color.RGBA {
			state := v.fogAt(col, row)
			if v.minimapHeld {
				state = FogUnseen
			}
			return minimapSymbolicPixel(t, state, crystal)
		},
		marks: minimapMarkRules{
			colour: func(uint32) (color.RGBA, bool) { return color.RGBA{}, true },
			unit: func(e MapEntity) bool {
				inGrid := e.Cell.X >= 0 && e.Cell.Y >= 0 && e.Cell.X < v.grid.Width && e.Cell.Y < v.grid.Height
				return inGrid && (e.Life == LifeAlive || e.Restorable) &&
					v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y)
			},
			structure: func(MapStructure) bool { return false },
		},
		outline: func(view, win image.Rectangle) image.Rectangle {
			if win == whole {
				return view
			}
			return view.Intersect(win)
		},
		edges: minimapViewBlocks,
		origin: func(size image.Point, seam int) image.Point {
			return image.Pt(16+(128-size.X)/2-seam/2, 18+(128-size.Y)/2)
		},
	}
}

// minimapSymbolicPixel is one cell's colour under its fog state. An unseen
// cell over the crystal background is transparent, so the crystal shows.
func minimapSymbolicPixel(t color.RGBA, state uint8, crystal bool) color.RGBA {
	if crystal && state == FogUnseen {
		return color.RGBA{}
	}
	switch state {
	case FogVisible:
		return t
	case FogExplored:
		return color.RGBA{R: t.R / 2, G: t.G / 2, B: t.B / 2, A: t.A}
	default: // FogUnseen, and any value none of the plane's writers can produce
		return minimapUnseenColor
	}
}

func composeMinimapPlan(p minimapPlan, box image.Point) *image.RGBA {
	cols, rows := p.cols, p.rows
	if cols <= 0 || rows <= 0 || box.X <= 0 || box.Y <= 0 {
		return image.NewRGBA(image.Rectangle{})
	}

	num, den := minimapScale(cols, rows, box)
	size := minimapPixelExtent(cols, rows, num, den)
	img := image.NewRGBA(image.Rectangle{Max: size})
	if num >= den {
		// Per-cell pixel bounds, not a uniform block: minimapCellPixel(cols, ..)
		// lands exactly on the box's own extent on the constraining axis (R-3,
		// owner), and every cell's own [start, end) width is at most one pixel
		// away from every other's.
		for row := 0; row < rows; row++ {
			y0, y1 := minimapCellPixel(row, num, den), minimapCellPixel(row+1, num, den)
			for col := 0; col < cols; col++ {
				x0, x1 := minimapCellPixel(col, num, den), minimapCellPixel(col+1, num, den)
				for y := y0; y < y1; y++ {
					for x := x0; x < x1; x++ {
						img.SetRGBA(x, y, p.pixel(col, row, image.Pt(x, y)))
					}
				}
			}
		}
	} else {
		// Sample each output pixel through the same rational scale the geometry
		// and click path use. An integer source-cell step can leave both axes
		// short of the available box when either map dimension exceeds it.
		for y := 0; y < size.Y; y++ {
			row := min(rows-1, y*den/num)
			for x := 0; x < size.X; x++ {
				col := min(cols-1, x*den/num)
				img.SetRGBA(x, y, p.pixel(col, row, image.Pt(x, y)))
			}
		}
	}

	b := img.Bounds()
	for pass := range 3 {
		for _, m := range p.marks {
			if (pass == 0) != m.Under || (pass == 1) != (m.Loot && !m.Under) {
				continue
			}
			r := minimapMarkRect(m, cols, rows, num, den, b)
			if r.Empty() {
				continue
			}
			c := m.Colour
			if c.A == 0 {
				c = minimapOtherColor
				if m.Loot {
					c = minimapLootColor
				} else if m.Local {
					c = minimapLocalColor
				}
			}
			fillBlock(img, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), c)
		}
	}

	strokeMinimapView(img, p.edges(p.view, num, den, size), p.viewColour)
	return img
}

// minimapMarkRect is the pixel rectangle, inside a composed picture of bounds
// b, that mark m fills. A one-cell mark fills its cell's own block when a cell
// spans at least one pixel, otherwise the one sampled pixel naming it, and a
// one-cell mark outside the grid or the picture has an empty rectangle. A mark
// with its own Size spans that many cells scaled with the picture; below one
// pixel per cell its extents stay unscaled pixels, the original's
// negative-scale branch (MISSION-085). Such a mark may start outside the grid
// and is clipped to b.
func minimapMarkRect(m minimapMark, cols, rows, num, den int, b image.Rectangle) image.Rectangle {
	cell := m.Cell
	if m.Size != (image.Point{}) {
		x, y := minimapCellPixel(cell.X, num, den), minimapCellPixel(cell.Y, num, den)
		if num >= den {
			return image.Rect(x, y, minimapCellPixel(cell.X+m.Size.X, num, den), minimapCellPixel(cell.Y+m.Size.Y, num, den)).Intersect(b)
		}
		return image.Rect(x, y, x+m.Size.X, y+m.Size.Y).Intersect(b)
	}
	if cell.X < 0 || cell.Y < 0 || cell.X >= cols || cell.Y >= rows {
		return image.Rectangle{}
	}
	x, y := min(b.Max.X-1, minimapCellPixel(cell.X, num, den)), min(b.Max.Y-1, minimapCellPixel(cell.Y, num, den))
	if x < b.Min.X || y < b.Min.Y || x >= b.Max.X || y >= b.Max.Y {
		return image.Rectangle{}
	}
	if num >= den {
		return image.Rect(x, y, minimapCellPixel(cell.X+1, num, den), minimapCellPixel(cell.Y+1, num, den)).Intersect(b)
	}
	return image.Rect(x, y, x+1, y+1)
}

// minimapViewBlocks is the output blocks of the cells of view, kept inside
// the picture: never thinner than one pixel, and with its far edges rounded
// up where a cell is smaller than a pixel. An empty range has none.
func minimapViewBlocks(view image.Rectangle, num, den int, size image.Point) image.Rectangle {
	if view.Empty() {
		return image.Rectangle{}
	}
	x0, y0 := min(size.X-1, minimapCellPixel(view.Min.X, num, den)), min(size.Y-1, minimapCellPixel(view.Min.Y, num, den))
	x1, y1 := minimapCellPixel(view.Max.X, num, den), minimapCellPixel(view.Max.Y, num, den)
	if num < den {
		x1, y1 = min(size.X, ceilDiv(view.Max.X*num, den)), min(size.Y, ceilDiv(view.Max.Y*num, den))
	}
	return image.Rect(x0, y0, max(x1, x0+1), max(y1, y0+1))
}

// strokeMinimapView draws the one-pixel inner outline of r over the marks. A
// pixel outside the picture is dropped; an edge is never moved onto the
// picture's border.
func strokeMinimapView(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	if r.Empty() {
		return
	}
	fillBlock(img, r.Min.X, r.Min.Y, r.Dx(), 1, c)
	fillBlock(img, r.Min.X, r.Max.Y-1, r.Dx(), 1, c)
	fillBlock(img, r.Min.X, r.Min.Y, 1, r.Dy(), c)
	fillBlock(img, r.Max.X-1, r.Min.Y, 1, r.Dy(), c)
}

// DIV-1281
func minimapScale(cols, rows int, box image.Point) (num, den int) {
	if cols <= 0 || rows <= 0 || box.X <= 0 || box.Y <= 0 {
		return 0, 0
	}
	num, den = box.X, cols
	if int64(box.Y)*int64(cols) < int64(box.X)*int64(rows) {
		num, den = box.Y, rows
	}
	return num, den
}

func minimapPixelExtent(cols, rows, num, den int) image.Point {
	return image.Pt(max(1, minimapCellPixel(cols, num, den)), max(1, minimapCellPixel(rows, num, den)))
}

// minimapCellPixel is minimapScale's own boundary rule (den > 0): the output
// pixel where cell index at begins. The same multiply-then-floor-divide rule
// keeps the limiting axis exact at both ends without accumulated rounding.
func minimapCellPixel(at, num, den int) int {
	if den <= 0 {
		return 0
	}
	return at * num / den
}

// fillBlock paints a w x h solid rectangle at (x,y), clipped to img's own
// bounds — the terrain fill and the mark fill in composeMinimap share it
// rather than each writing its own nested loop.
func fillBlock(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	for dy := 0; dy < h; dy++ {
		py := y + dy
		if py < b.Min.Y || py >= b.Max.Y {
			continue
		}
		for dx := 0; dx < w; dx++ {
			px := x + dx
			if px < b.Min.X || px >= b.Max.X {
				continue
			}
			img.SetRGBA(px, py, c)
		}
	}
}

// ceilDiv gives the exclusive pixel boundary of a downscaled cell range.
func ceilDiv(a, b int) int {
	if b <= 0 {
		return a
	}
	return (a + b - 1) / b
}

// minimapTerrainColours is one colour per grid cell, row-major: a mod group's
// own colour where the cell's tile word names one (MinimapPaint.GroupColours),
// the rule's sample otherwise, each through the rule's shade. The grid and the
// tileset never change under a viewer, so the build stays until the rule's
// source does.
func (v *Viewer) minimapTerrainColours(r minimapRules) []color.RGBA {
	if v.minimapColours != nil && v.minimapColourSource == r.source {
		return v.minimapColours
	}
	cols, rows := v.grid.Width, v.grid.Height
	out := make([]color.RGBA, cols*rows)
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			word := v.tileWord(col, row)
			c, ok := v.minimapGroupColour(word)
			if !ok {
				c = r.sample(word, col, row)
			}
			out[row*cols+col] = r.shade(c, col, row)
		}
	}
	v.minimapColours, v.minimapColourSource = out, r.source
	return out
}

// minimapGroupColour is the colour of a mod tile group the word names; false
// for a word of no mod group and a viewer with no paint.
func (v *Viewer) minimapGroupColour(word uint16) (color.RGBA, bool) {
	p := v.minimapOriginal.paint
	if p == nil {
		return color.RGBA{}, false
	}
	g := int(word&terrain.TileGroupBits) >> 6
	if g >= len(p.GroupColours) || p.GroupColours[g].A == 0 {
		return color.RGBA{}, false
	}
	return p.GroupColours[g], true
}

// minimapPlanMarks is the one mark walk, in grid cells: nothing while the
// content is held, loot dots (DIV-2954), the structures the rule admits, drawn
// under them, and the units it admits (MISSION-085). A structure's extents are
// its class's TileWidth and TileHeight, or its own Size for a VariableSize
// class (the wooden bridges). A unit is also subject to the fog walk gate: a
// unit of another owner needs its own cell visible. The symbolic
// rule keeps a fallen unit's mark only while Heal can still raise it,
// so a body past that floor does not stay green under fog.
func (v *Viewer) minimapPlanMarks(r minimapMarkRules) []minimapMark {
	if v.minimapHeld {
		return nil
	}
	out := v.minimapLootMarks()
	for _, s := range v.structureStates {
		c, ok := r.colour(s.Owner)
		if !ok || !r.structure(s) {
			continue
		}
		var size image.Point
		if v.structureSet != nil && int(s.Kind) < len(v.structureSet.Classes) {
			if cls := v.structureSet.Classes[s.Kind]; cls != nil {
				size = image.Pt(cls.TileWidth, cls.TileHeight)
				if cls.VariableSize {
					size = s.Size
				}
			}
		}
		if size.X <= 0 || size.Y <= 0 {
			continue
		}
		out = append(out, minimapMark{Cell: s.Cell, Size: size, Colour: c, Local: s.Owner == v.localOwner, Under: true})
	}
	for _, e := range v.entities {
		c, ok := r.colour(e.Owner)
		if !ok || !r.unit(e) {
			continue
		}
		out = append(out, minimapMark{Cell: e.Cell, Size: r.unitSize, Colour: c, Local: e.Owner == v.localOwner})
	}
	return out
}

// minimapLootMarks is one loot mark per ground sack the mission map draws now:
// the cell is inside the grid, in sight (fogGateSack) and the sack's frame
// resolves, the three tests sackLayer applies. It is empty when the option is
// off. Unlike a unit, a sack under fog the map hides is never marked.
func (v *Viewer) minimapLootMarks() []minimapMark {
	if v.graphics.HideLootDots {
		return nil
	}
	var out []minimapMark
	for _, s := range v.sacks {
		if s.Cell.X < 0 || s.Cell.Y < 0 || s.Cell.X >= v.grid.Width || s.Cell.Y >= v.grid.Height {
			continue
		}
		if !v.fogGateSack(s.Cell.X, s.Cell.Y) {
			continue
		}
		if s.FrameIndex < 0 || s.FrameIndex >= len(v.sackFrames) || v.sackFrames[s.FrameIndex] == nil {
			continue
		}
		out = append(out, minimapMark{Cell: s.Cell, Loot: true})
	}
	return out
}

// authoredMinimapCorner is where the minimap docks: TOP RIGHT, the one
// corner of the window's four that neither the readout (top left,
// readout.go's AuthoredReadoutLayout: "THE CORNER IS THE OTHER ONE") nor the
// unit panel (bottom left, panel.go's own default) already occupies. Bottom
// right is free too; nothing but this project's own choice picks between the
// two, and top right is taken because it is the readout's own diagonal
// opposite, leaving the two informational boxes (readout, this one) on one
// diagonal and the interactive one (the unit panel) alone on the other. That
// choice happens to agree with the decoded right column (`SESS-VIEW-028`)
// being on the same side, which is a coincidence and not a reading of any
// claim: nothing published names a corner for id 5.
//
// THE MARGIN IS (0, 0), NOT (12, 12), SINCE ROUND 2. The mission's own right
// column runs flush to the frame's top and right edges (hud.go's
// `rightColumnBox`, this file's header); a corner offset here put the
// minimap 12 pixels inside both where `SHOP-FIGURE-041`'s id 5 has nothing
// between its own rect and either edge. `panelOrigin` with `PanelTopRight`
// and a zero margin lands the box's right edge on `area.X` and its top edge
// on 0, which is what flush means for this corner.
//
// It is a package-level value and not rebuilt per frame, mirroring
// AuthoredReadoutLayout's own field values without that function's reason
// to hand out a fresh copy each call: nothing here is a row slice another
// viewer could mutate through, so there is nothing a shared value could
// leak.
var authoredMinimapCorner = PanelLayout{Corner: PanelTopRight, Margin: image.Pt(0, 0)}

// minimapPresent is the picture to draw this frame and where its top-left
// corner goes, or false for a frame that draws no minimap at all —
// readoutPresent's own shape (readout.go), minus the font gate: the
// minimap needs no glyph, so a viewer holding no font still shows one.
//
// The last composed picture stays while the presentation counter has moved
// fewer than the rule's repaint steps since it was painted and no repaint key
// changed (MISSION-087).
//
// THE BORDER IS PAINTED HERE, ONE PIXEL BEYOND composeMinimap's OWN
// BOUNDS, and deliberately NOT inside that function: composeMinimap's
// pixels are exactly what the fog and scale tests assert on, cell by cell,
// and a border painted over its outermost row and column would make pixel
// (0,0) sometimes a fog answer and sometimes a border colour depending on
// which test asked. Framing it out here keeps that function's contract to
// "cells and marks, nothing else" while still giving the box the same
// bordered look the readout and the panel have, reusing the kit's panel
// frame rather than re-deriving it.
func (v *Viewer) minimapPresent() (*image.RGBA, image.Point, bool) {
	g, ok := v.minimapGeometry()
	if !ok {
		return nil, image.Point{}, false
	}
	st := &v.minimapOriginal
	key := minimapRepaintKey{
		box: g.Box, content: g.Content, view: v.minimapViewCells(),
		reveal: v.fogReveal, hideLoot: v.graphics.HideLootDots,
		frame: v.dialogFrame, paint: st.paint, held: v.minimapHeld,
	}
	count := v.anim.Count()
	diff := int32(count - st.count)
	if diff < 0 {
		diff = -diff
	}
	if st.painted && st.key == key && diff < v.minimapRulesFor().repaint {
		return st.pic, st.at, st.pic != nil
	}
	pic, at, ok := v.minimapCompose(g)
	st.pic, st.at, st.key, st.count, st.painted = pic, at, key, count, true
	return pic, at, ok
}

// minimapCompose composes the framed minimap for g now, with no repaint gate.
func (v *Viewer) minimapCompose(g minimapGeom) (*image.RGBA, image.Point, bool) {
	content := composeMinimapPlan(v.minimapProducePlan(g), g.extent)
	cb := content.Bounds()
	if cb.Empty() {
		return nil, image.Point{}, false
	}

	box := g.Box.Size()
	seam := 0
	if v.dialogFrame != nil && v.dialogFrame.Minimap != nil && v.dialogFrame.MinimapSeam != nil {
		seam = v.dialogFrame.MinimapSeam.Bounds().Dx()
	}
	pic := image.NewRGBA(image.Rect(0, 0, box.X+seam, box.Y))
	if v.dialogFrame != nil && v.dialogFrame.Minimap != nil {
		if seam > 0 {
			drawPicture(pic, v.dialogFrame.MinimapSeam, image.Point{}, pic.Bounds(), pictureKeyBlack)
		}
		drawPicture(pic, v.dialogFrame.Minimap, image.Pt(seam, 0), pic.Bounds(), pictureKeyBlack)
	} else {
		drawFrame(pic, panelFrame(image.Rectangle{Max: box}, minimapFill, minimapBorder))
	}
	// The content's offset INSIDE the box, which is g.Content taken back to the
	// box's own origin: one pixel down from the border, and horizontally
	// centred in whatever the frame's width came out as.
	off := g.Content.Min.Sub(g.Box.Min).Add(image.Pt(seam, 0))
	for y := 0; y < cb.Dy(); y++ {
		for x := 0; x < cb.Dx(); x++ {
			c := content.RGBAAt(cb.Min.X+x, cb.Min.Y+y)
			if c.A != 0 {
				pic.SetRGBA(off.X+x, off.Y+y, c)
			}
		}
	}
	return pic, g.Box.Min.Sub(image.Pt(seam, 0)), true
}

// minimapWindow is the cells the minimap draws: the walkable area, without the
// engine's blocked outer margin. A map with no margin draws whole.
func (v *Viewer) minimapWindow() image.Rectangle {
	if r, ok := v.playableCellRect(); ok && !r.Empty() {
		return r
	}
	return image.Rect(0, 0, v.grid.Width, v.grid.Height)
}

// minimapViewCells is the cell range of the minimap's view frame, Min
// inclusive and Max exclusive: the view's span in whole cells (27 by 24 at
// 1024x768, fewer rows under a bottom panel) from the cell at the view's
// top-left. It is not clipped to the playable area; the picture drops pixels
// outside it.
func (v *Viewer) minimapViewCells() image.Rectangle {
	cols, rows := v.cam.TileSpan()
	origin := 0.0
	if v.Mode() == ModeDisplaced {
		origin = float64(v.proj.MinV)
	}
	col0 := int(math.Floor(v.cam.X / camera.CellSize))
	row0 := int(math.Floor((v.cam.Y + origin) / camera.CellSize))
	if cells, bounded := v.renderCellRect(); bounded {
		col0 = max(col0, cells.Min.X)
		row0 = max(row0, cells.Min.Y)
	}
	col0, row0 = max(col0, 0), max(row0, 0)
	return image.Rect(col0, row0, col0+cols, row0+rows)
}

// minimapGeom is where the minimap is, in window pixels, and under which scale
// rule (0140). Box is the whole framed box — what a click is tested against —
// and Content is the terrain area inside it, which is where a click means a
// cell. The two differ by the border and by however much padding the frame took
// to reach the unit panel's width.
type minimapGeom struct {
	Box        image.Rectangle
	Content    image.Rectangle
	Cols, Rows int
	// Origin is the grid cell at the window's top-left: the minimap draws only
	// the cells of minimapWindow, and Cols and Rows are that window's size.
	Origin image.Point
	// Num/Den is the common rational scale for drawing, marks, the camera
	// outline and click mapping, including when one cell is smaller than a pixel.
	Num, Den int

	// extent is the box handed to composeMinimap: the largest terrain area, in
	// pixels, this geometry allows. It is carried so the composer and the hit
	// test cannot be given different ones.
	extent image.Point
}

// minimapGeometry is the whole of where the minimap lands and how it maps to
// cells, computed once and read by BOTH the picture and the hit test (0140).
//
// THE TERRAIN IS CENTRED IN THE FRAME. Its common rational scale fills the
// limiting axis, even for a map larger than the 128-pixel content square. The
// other axis keeps its proportional margin. When installed crystal art adds a
// left seam, the terrain is centred across the complete art, not only its
// 160-pixel right piece.
//
// The current frame bounds the square; both mission heights have room for
// its full 158 pixels. Picture, hit test and click capture use this geometry.
//
// AN EMPTY GRID OR NO ROOM AT ALL ANSWERS false, and every
// caller — the picture, the hit test and the click capture — is off together.
func (v *Viewer) minimapGeometry() (minimapGeom, bool) {
	win := v.minimapWindow()
	cols, rows := win.Dx(), win.Dy()
	if cols <= 0 || rows <= 0 {
		return minimapGeom{}, false
	}
	if v.dialogFrame != nil && v.dialogFrame.Minimap != nil && v.frameW >= 320 && v.frameH >= 316 {
		box, ok := rightColumnBox(image.Pt(v.frameW, v.frameH), 0, hudMinimapReserve)
		if !ok {
			return minimapGeom{}, false
		}
		extent := image.Pt(128, 128)
		num, den := minimapScale(cols, rows, extent)
		contentSize := minimapPixelExtent(cols, rows, num, den)
		// The tighter axis reaches the full 128 and has no margin; the other
		// keeps the margin its own proportion earns (owner).
		seam := 0
		if v.dialogFrame.MinimapSeam != nil {
			seam = v.dialogFrame.MinimapSeam.Bounds().Dx()
		}
		at := box.Min.Add(v.minimapRulesFor().origin(contentSize, seam))
		return minimapGeom{Box: box, Content: image.Rectangle{Min: at, Max: at.Add(contentSize)}, Cols: cols, Rows: rows, Origin: win.Min, Num: num, Den: den, extent: extent}, true
	}

	m := authoredMinimapCorner.Margin
	area := image.Pt(v.frameW, v.frameH)

	// THE VIEW IS THE FIRST BOUND, and it is here rather than left to
	// panelOrigin because this box is now a CLICK SURFACE and not only a
	// picture. panelOrigin's own doc says a box too large for the area "lands
	// where the corner puts it and runs off the far edges", which for something
	// drawn is a cosmetic overflow — but a minimap wider than the window hangs
	// off the LEFT edge and swallows presses across the whole map, and a player
	// would find his clicks doing nothing with no box visibly under them.
	// An area with no room for a minimap at all has none.
	maxW, maxH := area.X-2*m.X, area.Y-2*m.Y

	// AND NEVER MORE THAN HALF THE FRAME ON EITHER AXIS. Fitting inside the
	// frame is not the same as being a corner ornament: this bound exists for
	// a frame size this package never ships (the shipped 1024x768 leaves
	// 512x384 here, well clear of the 158-pixel square `hudMinimapReserve`
	// actually bounds the box to below), and it is kept so a future frame
	// size cannot silently give the minimap most of the screen.
	if h := area.X / 2; h < maxW {
		maxW = h
	}
	if h := area.Y / 2; h < maxH {
		maxH = h
	}
	if maxW <= 2 || maxH <= 2 {
		return minimapGeom{}, false
	}

	// ONE SIDE, used for both axes — which is the whole of "always square".
	// hudMinimapReserve (158), NOT sidebarWidth (160): see this function's
	// own header for why the two parted ways at round 2.
	box := hudMinimapReserve
	if box > maxW {
		box = maxW
	}
	if box > maxH {
		box = maxH
	}
	// THE UNIT PANEL IS NOT CONSULTED AT ALL, which is the coupling the owner
	// complained about ("I can see it grow after I pick a hero") staying
	// gone: the column reserves this box's own square and hangs everything
	// else below it (hud.go's hudMinimapReserve), so the bound is the
	// reservation and the reservation is a constant — nothing a selection
	// does can reach it. What gives instead, in a frame too short for the
	// whole column, is the doll and the worn box — they refuse rather than
	// climb over the control panel, and hud.go's hudFloorY is where that is
	// decided.
	if box <= 2 {
		return minimapGeom{}, false
	}

	// The terrain's own square, inside the border.
	extent := image.Pt(box-2, box-2)
	num, den := minimapScale(cols, rows, extent)
	contentSize := minimapPixelExtent(cols, rows, num, den)
	cw, ch := contentSize.X, contentSize.Y
	if cw <= 0 || ch <= 0 {
		return minimapGeom{}, false
	}

	// THE FRAME IS THE SQUARE, never the picture's own extent: a map drawn
	// smaller than the square leaves a margin rather than shrinking the box. As
	// above, the constraining axis's own cw or ch now equals the square's own
	// extent exactly, so its own centring term is 0 and only the OTHER,
	// proportionally smaller axis still carries a margin (owner).
	at := panelOrigin(authoredMinimapCorner, area, image.Pt(box, box))
	contentAt := image.Pt(at.X+(box-cw)/2, at.Y+(box-ch)/2)
	return minimapGeom{
		Box:     image.Rectangle{Min: at, Max: at.Add(image.Pt(box, box))},
		Content: image.Rectangle{Min: contentAt, Max: contentAt.Add(image.Pt(cw, ch))},
		Cols:    cols, Rows: rows, Origin: win.Min,
		Num: num, Den: den,
		extent: extent,
	}, true
}

func (v *Viewer) minimapCaptures(x, y int) bool {
	g, ok := v.minimapGeometry()
	if !ok {
		return false
	}
	if r, ok := rightColumnBox(image.Pt(v.frameW, v.frameH), 0, hudMinimapReserve); ok {
		if v.dialogFrame != nil && v.dialogFrame.Minimap != nil && v.dialogFrame.MinimapSeam != nil {
			r.Min.X -= v.dialogFrame.MinimapSeam.Bounds().Dx()
		}
		return image.Pt(x, y).In(r)
	}
	return image.Pt(x, y).In(g.Box)
}

// minimapCellAt is the cell the window pixel (x, y) names on the minimap, or
// false when that pixel names none (0140).
//
// IT IS minimapScale's OWN ARITHMETIC RUN BACKWARDS, through the geometry both
// it and the picture were built from, so "the cell under the cursor" and "the
// cell drawn there" are one answer.
//
// A PIXEL INSIDE THE BOX BUT OUTSIDE THE TERRAIN ANSWERS false — the border and
// the centring padding. minimapCaptures still swallows such a press; this
// function is what decides whether it MEANS anything, and the two questions are
// deliberately separate.
//
// THE ANSWER IS CLAMPED INTO THE GRID. Integer division of a pixel at the
// content's own last row by the rational scale can land exactly on cols or
// rows. The answer is pulled back into the grid.
func (v *Viewer) minimapCellAt(x, y int) (image.Point, bool) {
	g, ok := v.minimapGeometry()
	if !ok {
		return image.Point{}, false
	}
	p := image.Pt(x, y)
	if !p.In(g.Content) {
		return image.Point{}, false
	}
	dx, dy := x-g.Content.Min.X, y-g.Content.Min.Y

	// Reverse the same scale that sampled or expanded the content pixel.
	cell := func(pixel int) int {
		if g.Num >= g.Den {
			return ceilDiv((pixel+1)*g.Den, g.Num) - 1
		}
		return pixel * g.Den / g.Num
	}
	col, row := cell(dx), cell(dy)
	if col >= g.Cols {
		col = g.Cols - 1
	}
	if row >= g.Rows {
		row = g.Rows - 1
	}
	if col < 0 || row < 0 {
		return image.Point{}, false
	}
	return image.Pt(col, row).Add(g.Origin), true
}

// CenterOnMinimapPixel centres the view on the cell the window pixel (x, y)
// names on the minimap, and reports whether it did (0140, owner: "clicking any
// point of the map moves it — that is the centring").
//
// THE CLAMP IS THE CAMERA'S OWN.
func (v *Viewer) CenterOnMinimapPixel(x, y int) bool {
	cell, ok := v.minimapCellAt(x, y)
	if !ok {
		return false
	}
	v.cam.CenterOn(v.cellWorldCentre(cell))
	return true
}
