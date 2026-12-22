package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/bits"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

// PassArm is the set of reasons a cell is closed to a ground mover, as bits
// of the host's world derivation; the document's PassArms names each bit.
type PassArm uint8

// PassArmRow is one arm of the host's table: its bit, the word ID the status
// line names it by, and whether it is the border arm the border view dims.
type PassArmRow struct {
	Arm    PassArm
	Word   string
	Border bool
}

// PassValueRow is one value of the document's PassValues: the move kinds it
// closes (bit k-1 for kind k) and the word the status line names it by.
type PassValueRow struct {
	Value, Kinds uint8
	Word         string
}

// PassBrushRow is one row of the passability brush's list: the stroke value
// it paints and its word.
type PassBrushRow struct {
	Value int
	Word  string
}

// passBrushPlain are the rows of a document that names none: the first sets
// the impassable flag, the second clears it.
var passBrushPlain = []PassBrushRow{{Value: 1, Word: "editor.brush.block"}, {Value: 0, Word: "editor.brush.unblock"}}

// passBrushRows are the passability brush's rows for the open document.
func (e *MapEditor) passBrushRows() []PassBrushRow {
	if e.doc != nil && len(e.doc.PassBrush) > 0 {
		return e.doc.PassBrush
	}
	return passBrushPlain
}

type passCell struct {
	arms PassArm
	fill color.RGBA
	word string
	raw  *uint8
}

func (e *MapEditor) passCellAt(cell image.Point) passCell {
	d := e.doc
	arms := e.passArmAt(cell)
	if len(d.PassValues) == d.Width*d.Height && cell.X >= 0 && cell.Y >= 0 && cell.X < d.Width && cell.Y < d.Height {
		value := &d.PassValues[cell.Y*d.Width+cell.X]
		for _, r := range d.PassValueRows {
			if r.Value == *value {
				return passCell{arms: arms, fill: passKindFills[bits.OnesCount8(r.Kinds&7)], word: r.Word}
			}
		}
		return passCell{arms: arms, fill: passRawFill, word: "editor.pass.value.raw", raw: value}
	}
	if arms != 0 {
		return passCell{arms: arms, fill: passClosedFill}
	}
	return passCell{fill: passOpenFill, word: "editor.pass.open"}
}

// passArmWords are the words of the arms in arms, in the table's order.
func (e *MapEditor) passArmWords(arms PassArm) []string {
	var out []string
	for _, r := range e.doc.PassArms {
		if arms&r.Arm != 0 {
			out = append(out, e.word(r.Word))
		}
	}
	return out
}

// borderArm is the bit of the document's border arm; zero when it names none.
func (e *MapEditor) borderArm() PassArm {
	for _, r := range e.doc.PassArms {
		if r.Border {
			return r.Arm
		}
	}
	return 0
}

// The passability view's two fills, straight alpha: an open cell is washed
// white, a closed one red, both light enough for the art to read through. The
// border view dims the map's border cells and draws a line where the playable
// cells begin.
var (
	passOpenFill   = color.RGBA{0xff, 0xff, 0xff, 0x40}
	passClosedFill = color.RGBA{0xe0, 0x20, 0x20, 0x60}
	borderFill     = color.RGBA{0x00, 0x00, 0x00, 0x70}
	borderEdge     = color.RGBA{0xff, 0x70, 0x30, 0xff}
)

// passabilityShown reports whether the map carries the passability fills:
// the Layers menu's switch is on or the passability brush owns the canvas.
func (e *MapEditor) passabilityShown() bool {
	if e.doc == nil || len(e.doc.Passability) != e.doc.Width*e.doc.Height || len(e.doc.Passability) == 0 {
		return false
	}
	return e.view.passability || e.brushActive() && e.shownBrush().list == brushListPassability
}

// borderShown reports whether the map carries the border view: the Layers
// menu's switch is on, which it is until the user turns it off. The border
// cells are those the host's world closes by its border arm.
func (e *MapEditor) borderShown() bool {
	if e.doc == nil || len(e.doc.Passability) != e.doc.Width*e.doc.Height || len(e.doc.Passability) == 0 {
		return false
	}
	return !e.view.hideBorder
}

// inBorder reports whether the host's world closes cell by its border arm.
func (e *MapEditor) inBorder(cell image.Point) bool {
	return e.passArmAt(cell)&e.borderArm() != 0
}

// fillKind is which fills the map's cells carry.
type fillKind int

const (
	fillPassability fillKind = iota
	fillBorder
)

// cellFills is what the fills and the border line draw on each cell of one
// document, worked out the first time a frame shows the cell. ink is 0 for a
// cell not worked out, 1 for one with no fill, else the place in inks plus 2;
// edge holds edgeKnown and a bit for each side the border line runs on.
type cellFills struct {
	doc     uint64
	ink     []uint8
	edge    []uint8
	inks    []color.RGBA
	corners []fillCorner
	plan    fillPlan // the last plan, kept for its memory
}

const edgeKnown = 1 << 4

// fillCorner is the vertex one ink already has at a mesh corner: the
// corner's row plus one and the vertex's index.
type fillCorner struct{ row, at uint32 }

// cellFills is the open document's fills of kind.
func (e *MapEditor) cellFills(kind fillKind) *cellFills {
	f, n := &e.fills[kind], e.doc.Width*e.doc.Height
	if gen := e.docGeneration(); f.doc != gen || len(f.ink) != n {
		if len(f.ink) != n {
			f.ink, f.edge = make([]uint8, n), make([]uint8, n)
		}
		clear(f.ink)
		clear(f.edge)
		f.doc, f.inks = gen, f.inks[:0]
	}
	return f
}

// eachFill calls fn with each drawn cell that carries a fill of kind and the
// fill's place in inks, in the terrain pass's order.
func (e *MapEditor) eachFill(kind fillKind, fn func(col, row, ink int)) {
	f, w, h := e.cellFills(kind), e.doc.Width, e.doc.Height
	e.doc.Viewer.forEachDrawnTile(func(col, row int) {
		if col < 0 || row < 0 || col >= w || row >= h {
			return
		}
		at := &f.ink[row*w+col]
		if *at == 0 {
			fill, ok := borderFill, true
			if cell := image.Pt(col, row); kind == fillPassability {
				fill = e.passCellAt(cell).fill
			} else {
				ok = e.inBorder(cell)
			}
			if *at = 1; ok {
				k := slices.Index(f.inks, fill)
				if k < 0 {
					k = len(f.inks)
					f.inks = append(f.inks, fill)
				}
				*at = uint8(k + 2)
			}
		}
		if *at > 1 {
			fn(col, row, int(*at)-2)
		}
	})
}

// borderLines is the line between the border and the playable cells: each
// drawn edge of a playable cell whose neighbour is a border cell.
func (e *MapEditor) borderLines() []editorLine {
	if !e.borderShown() {
		return nil
	}
	v, f, w := e.doc.Viewer, e.cellFills(fillBorder), e.doc.Width
	var out []editorLine
	v.forEachDrawnTile(func(col, row int) {
		cell := image.Pt(col, row)
		if col < 0 || row < 0 || col >= w || row >= e.doc.Height {
			return
		}
		sides := &f.edge[row*w+col]
		if *sides == 0 {
			*sides = edgeKnown
			for k := range cellSides {
				if !e.inBorder(cell) && e.inBorder(cell.Add(cellSides[k])) {
					*sides |= 1 << k
				}
			}
		}
		if *sides == edgeKnown {
			return
		}
		verts := v.cellSpace().vertices(v.cam, col, row)
		for k, edge := range [4][2]int{{0, 1}, {1, 3}, {3, 2}, {2, 0}} {
			if *sides&(1<<k) == 0 {
				continue
			}
			a, b := verts[edge[0]], verts[edge[1]]
			out = append(out, editorLine{a.DstX, a.DstY, b.DstX, b.DstY, borderEdge})
		}
	})
	return out
}

// BorderCell reports whether the border view dims cell, for a headless
// driver.
func (e *MapEditor) BorderCell(cell image.Point) bool {
	return e.borderShown() && !e.passabilityShown() && e.inBorder(cell)
}

// FilledCell reports whether the passability fill closes cell, for a headless
// driver.
func (e *MapEditor) FilledCell(cell image.Point) bool {
	return e.passabilityShown() && e.passArmAt(cell) != 0
}

// passArmAt is the arms closing cell, zero for an open cell.
func (e *MapEditor) passArmAt(cell image.Point) PassArm {
	if cell.X < 0 || cell.Y < 0 || cell.X >= e.doc.Width || cell.Y >= e.doc.Height {
		return 0
	}
	return e.doc.Passability[cell.Y*e.doc.Width+cell.X]
}

// hoverPassability is the status line's word for the hovered cell while the
// fills are shown: open, or closed and by which arms.
func (e *MapEditor) hoverPassability() (string, bool) {
	if !e.hoverOK || !e.passabilityShown() {
		return "", false
	}
	cell := e.passCellAt(e.hoverCell)
	var parts []string
	if cell.word != "" {
		text := e.word(cell.word)
		if cell.raw != nil {
			text = fmt.Sprintf(text, *cell.raw)
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	if cell.arms != 0 {
		word := e.doc.PassClosed
		if word == "" {
			word = "editor.pass.closed"
		}
		parts = append(parts, fmt.Sprintf(e.word(word), strings.Join(e.passArmWords(cell.arms), ", ")))
	}
	return strings.Join(parts, "; "), true
}

// hoverHeight is the status line's height of the hovered cell while the
// height brush owns the canvas.
func (e *MapEditor) hoverHeight() (string, bool) {
	if g := e.brush.set; g != nil && e.brush.down {
		return fmt.Sprintf(e.word("editor.height.target"), g.base-e.heightZero(), g.target-e.heightZero()), true
	}
	if !e.hoverOK || !e.brushActive() || e.shownBrush().list != brushListHeight {
		return "", false
	}
	h, ok := e.cellHeightAt(e.hoverCell)
	if !ok {
		return "", false
	}
	if e.brush.sampled && e.brush.down {
		return fmt.Sprintf(e.word("editor.height.target"), h-e.heightZero(), e.brush.sample-e.heightZero()), true
	}
	if target, ok := e.levelTarget(); ok {
		return fmt.Sprintf(e.word("editor.height.target"), h-e.heightZero(), target-e.heightZero()), true
	}
	return fmt.Sprintf(e.word("editor.height.cell"), h-e.heightZero()), true
}

// cellHeightAt is the stored height of map cell c, if the map holds one.
func (e *MapEditor) cellHeightAt(c image.Point) (int, bool) {
	alt := e.doc.Viewer.grid.Altitudes
	i := c.Y*e.doc.Width + c.X
	if i < 0 || i >= len(alt) {
		return 0, false
	}
	return int(alt[i]), true
}

// cellHeight is the stored height of map cell c, 0 when the map holds none.
func (e *MapEditor) cellHeight(c image.Point) int {
	h, _ := e.cellHeightAt(c)
	return h
}

// drawPassability fills the cells on the GPU canvas, over the map's art and
// under every editor line. The fills are drawn at every zoom: at the
// smallest a cell is a few pixels, and its colour still reads where the
// grid's outline would not, so the cost is held down by drawing them in one
// call.
func (e *MapEditor) drawPassability(dst *ebiten.Image) {
	if p := e.planFills(); len(p.index) > 0 {
		dst.DrawTriangles32(p.verts, p.index, e.whiteInk(), &ebiten.DrawTrianglesOptions{})
	}
}

// whiteInk is one white pixel, the picture of every flat fill and line.
func (e *MapEditor) whiteInk() *ebiten.Image {
	if e.passInk == nil {
		e.passInk = ebiten.NewImage(1, 1)
		e.passInk.Fill(color.White)
	}
	return e.passInk
}

// fillPlan is the drawn cells' fills as triangles, six indices a cell, each
// cell split as quadIndices splits it. Neighbours of one colour share the
// vertices of their common corners.
type fillPlan struct {
	verts []ebiten.Vertex
	index []uint32
}

// planFills plans the fills the map carries: the passability view's, or else
// the border view's.
func (e *MapEditor) planFills() fillPlan {
	kind := fillBorder
	if e.passabilityShown() {
		kind = fillPassability
	} else if !e.borderShown() {
		return fillPlan{}
	}
	v, f := e.doc.Viewer, e.cellFills(kind)
	space, wide := v.cellSpace(), e.doc.Width+1
	clear(f.corners)
	verts, index := f.plan.verts[:0], f.plan.index[:0]
	corner := func(col, row, ink int) uint32 {
		at := (2*ink+row&1)*wide + col
		for at >= len(f.corners) {
			f.corners = append(f.corners, make([]fillCorner, 2*wide)...)
		}
		s := &f.corners[at]
		if s.row != uint32(row)+1 {
			x, y := v.cam.WorldToScreen(space.corner(col, row))
			c := f.inks[ink]
			s.row, s.at = uint32(row)+1, uint32(len(verts))
			verts = append(verts, ebiten.Vertex{DstX: float32(x), DstY: float32(y), SrcX: 0.5, SrcY: 0.5,
				ColorR: float32(c.R) / 255, ColorG: float32(c.G) / 255, ColorB: float32(c.B) / 255, ColorA: float32(c.A) / 255})
		}
		return s.at
	}
	e.eachFill(kind, func(col, row, ink int) {
		at := [4]uint32{corner(col, row, ink), corner(col+1, row, ink), corner(col, row+1, ink), corner(col+1, row+1, ink)}
		for _, k := range quadIndices {
			index = append(index, at[k])
		}
	})
	f.plan = fillPlan{verts, index}
	return f.plan
}

// paintPassability is drawPassability on the CPU frame: each cell's two
// triangles, quadIndices' split, blended over canvas at pixel centres.
func (e *MapEditor) paintPassability(canvas *image.RGBA) {
	plan := e.planFills()
	for at := 0; at < len(plan.index); at += len(quadIndices) {
		var p [4][2]float64
		var c0 ebiten.Vertex
		for i, k := range quadIndices {
			c0 = plan.verts[plan.index[at+i]]
			p[k] = [2]float64{float64(c0.DstX), float64(c0.DstY)}
		}
		channel := func(f float32) uint8 { return uint8(f*255 + 0.5) }
		fill := color.RGBA{channel(c0.ColorR), channel(c0.ColorG), channel(c0.ColorB), channel(c0.ColorA)}
		lo := image.Pt(int(math.Floor(min(p[0][0], p[1][0], p[2][0], p[3][0]))), int(math.Floor(min(p[0][1], p[1][1], p[2][1], p[3][1]))))
		hi := image.Pt(int(math.Ceil(max(p[0][0], p[1][0], p[2][0], p[3][0]))), int(math.Ceil(max(p[0][1], p[1][1], p[2][1], p[3][1]))))
		box := image.Rectangle{Min: lo, Max: hi}.Intersect(canvas.Bounds())
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				c := [2]float64{float64(x) + 0.5, float64(y) + 0.5}
				if inTriangle(c, p[quadIndices[0]], p[quadIndices[1]], p[quadIndices[2]]) || inTriangle(c, p[quadIndices[3]], p[quadIndices[4]], p[quadIndices[5]]) {
					canvas.SetRGBA(x, y, blendOver(canvas.RGBAAt(x, y), fill))
				}
			}
		}
	}
}

// inTriangle reports whether c lies inside or on triangle abc, of either
// winding.
func inTriangle(c, a, b, d [2]float64) bool {
	side := func(p, q [2]float64) float64 { return (q[0]-p[0])*(c[1]-p[1]) - (q[1]-p[1])*(c[0]-p[0]) }
	s1, s2, s3 := side(a, b), side(b, d), side(d, a)
	return (s1 >= 0 && s2 >= 0 && s3 >= 0) || (s1 <= 0 && s2 <= 0 && s3 <= 0)
}

// blendOver is the straight-alpha fill c over the opaque pixel under.
func blendOver(under, c color.RGBA) color.RGBA {
	a := uint32(c.A)
	mix := func(u, f uint8) uint8 { return uint8((uint32(f)*a + uint32(u)*(255-a)) / 255) }
	return color.RGBA{mix(under.R, c.R), mix(under.G, c.G), mix(under.B, c.B), 255}
}

// StatusLine is the text of the status strip, for a headless driver.
func (e *MapEditor) StatusLine() string { return e.statusText() }

// MenuRow is the row of the bar menu menu ("file", "view", "tools") whose
// action is key, for a headless driver that presses it.
func (e *MapEditor) MenuRow(menu, key string) (int, bool) {
	for i, it := range e.menuItems(menu) {
		if it.key == key {
			return i, true
		}
	}
	return 0, false
}
