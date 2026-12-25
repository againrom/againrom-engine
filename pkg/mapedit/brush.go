package mapedit

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/intmath"
)

// Plane names the grid layer a brush writes.
type Plane uint8

const (
	PlaneTile       Plane = iota + 1 // type 1, 16-bit tile words
	PlaneHeight                      // type 2, one height byte per cell
	PlaneObject                      // type 3, one static-object class code per cell
	PlaneImpassable                  // type 1, bit 13 of each tile word alone
	PlaneStructure
)

// BrushShape names the cells a brush covers around a centre.
type BrushShape uint8

const (
	BrushCircle BrushShape = iota // the cells within the radius of the centre
	BrushSquare                   // the cells within the radius on both axes: a square of side 2*radius+1
)

// Falloff names how a brush's effect fades from its centre to its rim.
type Falloff uint8

const (
	FalloffNone   Falloff = iota // every cell of the brush takes the full effect
	FalloffCosine                // the effect follows a quarter cosine wave to zero one cell past the radius
)

// Brush is the one operation the grid planes share, as data. On the tile plane
// Value is the terrain class the brush cells take (a Palette entry's Class);
// on the height plane Value is the signed height change at the centre; on the
// object plane Value is the class code every brush cell takes, 0 clearing it;
// on the impassable plane Value 1 sets and 0 clears the tile word's bit 13,
// and the format's ClearsObjects clears the cell's type-3 byte too.
// Radius and Shape give the cells around each centre (walk). A stroke is a
// Brush and the centres the pointer visited.
type Brush struct {
	Plane   Plane
	Value   int
	Radius  int
	Shape   BrushShape
	Falloff Falloff
	// Fill chooses the words of the tile plane's centre cells; the zero value
	// is the position pattern.
	Fill Fill
	// Words, on the tile plane, are the words of the mod tile group Value
	// names (GroupBrush) when the group blends over nothing: the stroke
	// paints whole cells, each taking one of them by Fill, with no corner
	// transitions.
	Words []uint16
	// Blends, on the tile plane, are the mod groups that blend over an
	// install class or hold a water group's joint with other water. The
	// stroke reads and writes their cells by the corner
	// rule, and a Value naming one of them (GroupBrush, no Words) paints its
	// class with transitions, its underlay between it and a class no strip
	// joins to it.
	Blends []GroupBlend
	// Replace, on the tile plane, is the terrain kinds a stroke may change:
	// a covered cell whose word KindOf reads as another kind is not painted,
	// and only the corner rule's fix-up of the painted cells reaches it. nil
	// replaces every kind. KindOf nil reads kinds by the stroke's classifier;
	// a forest stroke reads the water of a mod group's cell through it.
	Replace []uint8
	KindOf  func(uint16) uint8
	// Scatter, when it names classes, makes an object stroke plant or thin a
	// mix instead of writing Value.
	Scatter Scatter
	// Set, on the height plane, makes the stroke set a height instead of
	// adding one: Value is the height (0..127) the first centre takes, and the
	// cells within the radius blend toward it by cosine from their own height
	// (TERR-251). The brush is a circle of radius at least 1.
	Set bool
	// Flat, with Set, makes every cell the brush covers around every centre
	// take Value, with no blend, in the brush's own shape and radius; the row
	// step is then bounded as an added height's is.
	Flat bool
	// Relative, with Set and Flat, makes Value the change from the height of
	// the first centre's cell: the stroke levels its path at that height
	// plus Value, clamped to 0..127.
	Relative bool
	// Once, on the height plane without Set, adds the change to each cell
	// the stroke covers once, however many centres cover it.
	Once       bool
	Rectangles RectangleBrush
	// Band is the edge ring, in cells, the brush writes no cell of. Paint
	// and the whole-map heights take it from the map's format (Band).
	Band int
}

// PlaneRule is one brush plane's row on a format: the stroke values the plane
// takes (nil any), the word of the refusal of another value, and the edge ring
// in cells the plane's brush leaves. ClearsObjects, on the impassable plane,
// makes the stroke also write 0 into the type-3 byte of every cell it covers.
type PlaneRule struct {
	Values        []int
	Refusal       string
	Band          int
	ClearsObjects bool
	// Minimum, when set, replaces the smallest rectangle a structure brush
	// stamps and stores.
	Minimum image.Point
	// Click, when set, is the rectangle a single click of a radius 0 brush
	// stamps, apart from the least a drag keeps (R2-ENGINE-5502).
	Click image.Point
}

// PlaneRule returns the row of plane p on this map's format. A format with no
// table takes every plane with any value; otherwise false for a plane it names
// no row for.
func (e *Editor) PlaneRule(p Plane) (PlaneRule, bool) {
	t := formatRows[e.format].planes
	if t == nil {
		return PlaneRule{}, true
	}
	r, ok := t[p]
	return r, ok
}

// Band is the edge ring a brush of plane p leaves on this map, from the
// plane's row on the format.
func (e *Editor) Band(p Plane) int {
	return formatRows[e.format].planes[p].Band
}

// BandError refuses a stroke that covers no cell inside the edge ring the
// map's format keeps.
type BandError struct{ Band int }

func (b *BandError) Error() string {
	return fmt.Sprintf("mapedit: the stroke covers no cell inside the %d-cell edge ring", b.Band)
}

// Scatter is the forest form of an object stroke. Each covered cell is drawn
// once: a planting stroke gives an open cell one of Classes, each equally
// likely, at Share per cent; a thinning stroke (Thin) clears a cell holding
// one of Classes at Share per cent and leaves every other cell. A cell is open
// when its type-3 byte is 0, its tile index is not in the water range
// (TERR-PASS-049), the classifier does not call it Road (TERR-PASS-050) and
// Fenced, the host's per-cell structure footprint (TERR-STRUCT-068), does not
// hold it. Draw answers a number in 0..n-1; the caller owns the source.
type Scatter struct {
	Classes []int
	Share   int
	Thin    bool
	Draw    func(n int) int
	Fenced  []bool
}

// Cell is a grid position.
type Cell struct{ X, Y int }

// Limits of a stroke. Heights are the 0..alm.MaxHeight the format holds; a row step
// above rowStep between a cell and the one below it is bounded after a height
// stroke; MaxRadius and maxCentres keep one call's work bounded.
const (
	rowStep    = 31
	MaxRadius  = 16
	maxCentres = 1 << 16
)

// cosineWeight is the fall-off in sixty-fourths at eight steps from the centre
// to one cell past the radius.
var cosineWeight = [9]int{64, 63, 59, 53, 45, 36, 24, 12, 0}

// weight is the share of the brush's effect, in sixty-fourths, at squared
// distance d2 from the centre of a brush of radius r.
func weight(f Falloff, d2, r int) int {
	if f != FalloffCosine {
		return 64
	}
	k := 0
	for scaled := 64 * d2 / ((r + 1) * (r + 1)); (k+1)*(k+1) <= scaled && k < 8; {
		k++
	}
	return cosineWeight[k]
}

// effective is b as it covers cells: a height-setting brush that blends is a
// circle of radius at least 1 (TERR-251).
func (b Brush) effective() Brush {
	if b.Set && !b.Flat && b.Plane == PlaneHeight {
		b.Shape, b.Radius = BrushCircle, max(b.Radius, 1)
	}
	return b
}

// walk calls fn for each cell the brush covers around c that lies on the
// grid, in row order, with its squared distance from c: the Euclidean one for
// a circle, the larger axis distance for a square. The fall-off reads that
// distance, so a square brush fades by rings of squares.
func (b Brush) walk(c Cell, w, h int, fn func(x, y, d2 int)) {
	b = b.effective()
	r := b.Radius
	if b.Plane == PlaneStructure {
		size := image.Pt(max(2*r+1, b.Rectangles.Minimum.X), max(2*r+1, b.Rectangles.Minimum.Y))
		x0, y0 := max(0, min(c.X-size.X/2, w-size.X)), max(0, min(c.Y-(size.Y-1)/2, h-size.Y))
		for y := y0; y < min(h, y0+size.Y); y++ {
			for x := x0; x < min(w, x0+size.X); x++ {
				fn(x, y, 0)
			}
		}
		return
	}
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			d2 := dx*dx + dy*dy
			if b.Shape == BrushSquare {
				d2 = max(dx*dx, dy*dy)
			}
			if x, y := c.X+dx, c.Y+dy; d2 <= r*r && x >= b.Band && y >= b.Band && x < w-b.Band && y < h-b.Band {
				fn(x, y, d2)
			}
		}
	}
}

// GridSize is the map's width and height in cells.
func (e *Editor) GridSize() (w, h int) {
	meta := e.locate().required(alm.TypeMeta)
	return int(e.u32(meta.abs(alm.MetaWidth))), int(e.u32(meta.abs(alm.MetaHeight)))
}

// Footprint is every cell of a w x h grid a stroke of b through the centres
// at covers, each once, in row order. A height-setting brush that blends
// covers its effective circle around the first centre alone, as heights
// writes it.
func (b Brush) Footprint(at []Cell, w, h int) []Cell {
	b = b.effective()
	if b.Set && !b.Flat && b.Plane == PlaneHeight && len(at) > 1 {
		at = at[:1]
	}
	in := map[Cell]bool{}
	var out []Cell
	for _, c := range at {
		b.walk(c, w, h, func(x, y, _ int) {
			if cell := (Cell{x, y}); !in[cell] {
				in[cell] = true
				out = append(out, cell)
			}
		})
	}
	slices.SortFunc(out, func(a, b Cell) int { return cmp.Or(a.Y-b.Y, a.X-b.X) })
	return out
}

// Paint applies one stroke as one edit and reports whether it changed a byte.
// A stroke that changes nothing records nothing; a rejected one writes nothing.
//
// A tile stroke gives every brush cell the class and rewrites the cells whose
// corners that moves (TileFix); a cell still showing its corners keeps its
// word. The plane then takes the save normalisation (ALM-SAVE-238): the top
// eight rows take the last cell's word when the stroke touched either, and
// the type-0 tile-group mask is recomputed. A height stroke adds the brush's change, faded by its
// fall-off, clamps to 0..127 and bounds the row step at 31 (TERR-245). class
// is the classifier a tile stroke reads classes with.
func (e *Editor) Paint(b Brush, at []Cell, class func(uint16) uint8) (bool, error) {
	f := e.locate()
	meta := f.required(alm.TypeMeta)
	w, h := int(e.u32(meta.abs(alm.MetaWidth))), int(e.u32(meta.abs(alm.MetaHeight)))
	switch {
	case len(at) == 0 || len(at) > maxCentres:
		return false, fmt.Errorf("mapedit: a stroke needs between 1 and %d cells", maxCentres)
	case b.Radius < 0 || b.Radius > MaxRadius:
		return false, fmt.Errorf("mapedit: brush radius %d is outside 0..%d", b.Radius, MaxRadius)
	case b.Shape != BrushCircle && b.Shape != BrushSquare:
		return false, fmt.Errorf("mapedit: no brush shape %d", b.Shape)
	}
	for _, c := range at {
		if c.X < 0 || c.Y < 0 || c.X >= w || c.Y >= h {
			return false, fmt.Errorf("mapedit: stroke cell (%d,%d) is outside the %dx%d grid", c.X, c.Y, w, h)
		}
	}
	if b.Band = e.Band(b.Plane); b.Band > 0 && len(b.Footprint(at, w, h)) == 0 {
		return false, &BandError{Band: b.Band}
	}
	var ed edit
	switch b.Plane {
	case PlaneTile:
		if class == nil {
			return false, fmt.Errorf("mapedit: a tile stroke needs a classifier")
		}
		var err error
		if ed, err = e.tileStroke(f, b, at, w, h, class); err != nil {
			return false, err
		}
	case PlaneHeight:
		ed = e.heightStroke(f, b, at, w, h)
	case PlaneObject:
		var err error
		if len(b.Scatter.Classes) > 0 {
			if class == nil {
				return false, fmt.Errorf("mapedit: a forest stroke needs a classifier")
			}
			ed, err = e.scatterStroke(f, b, at, w, h, class)
		} else {
			ed, err = e.objectStroke(f, b, at, w, h)
		}
		if err != nil {
			return false, err
		}
	case PlaneImpassable:
		var err error
		if ed, err = e.impassableStroke(f, b, at, w, h); err != nil {
			return false, err
		}
	case PlaneStructure:
		var err error
		if ed, err = e.rectangleStroke(b, at, w, h); err != nil {
			return false, err
		}
	default:
		return false, fmt.Errorf("mapedit: no grid plane %d", b.Plane)
	}
	if len(ed) == 0 {
		return false, nil
	}
	e.apply(ed)
	return true, nil
}

// replaces reports whether a tile stroke of b may paint a cell showing word
// w, class being the stroke's classifier.
func (b Brush) replaces(w uint16, class func(uint16) uint8) bool {
	if len(b.Replace) == 0 {
		return true
	}
	if b.KindOf != nil {
		class = b.KindOf
	}
	return slices.Contains(b.Replace, class(w))
}

func (e *Editor) tileStroke(f frame, b Brush, at []Cell, w, h int, class func(uint16) uint8) (edit, error) {
	if len(b.Words) > 0 {
		return e.groupStroke(f, b, at, w, h, class)
	}
	rule, err := ruleOf(b.Blends)
	if err != nil {
		return nil, err
	}
	c := uint8(b.Value)
	known := false
	for _, p := range Palette {
		known = known || p.Class == c && b.Value == int(c)
	}
	if g, ok := BrushGroup(b.Value); ok {
		c, known = GroupClass(g), rule.blends(g)
	}
	if !known {
		return nil, fmt.Errorf("mapedit: %d is not a paintable terrain class", b.Value)
	}
	span := f.required(alm.TypeTiles)
	old := e.tileWords(span, w*h)
	painted := make([]bool, len(old))
	var cells []int
	for _, cell := range at {
		b.walk(cell, w, h, func(x, y, _ int) {
			if i := y*w + x; !painted[i] && b.replaces(old[i], class) {
				painted[i] = true
				cells = append(cells, i)
			}
		})
	}
	next := append([]uint16(nil), old...)
	stroke := func(waterFirst bool) ([]TileChange, int) {
		fix := NewTileFix(old, w, h, class)
		fix.Fill, fix.rule, fix.waterFirst = b.Fill, rule, waterFirst
		out := fix.Paint(cells, c)
		return out, len(fix.moved)
	}
	changes, moved := stroke(false)
	if rule.waterGroupClass(c) {
		// A water group that meets land and water at one corner has to give
		// one of them the whole edge it lies along; the stroke keeps the
		// way that writes fewer corners.
		if other, n := stroke(true); n < moved {
			changes = other
		}
	}
	for _, ch := range changes {
		next[ch.Cell] = ch.Word
	}
	return e.tileEdit(f, w, old, next, painted), nil
}

// tileEdit is the one writer of the tile plane: the edit that turns old into
// next after the save normalisation (ALM-SAVE-238). When next differs from
// old in the top eight rows or the last cell, the top eight rows take the
// last cell's word, each keeping its own bit 13 unless cleared marks it (nil
// marks none); then the type-0 tile-group mask is recomputed. next is
// normalised in place.
func (e *Editor) tileEdit(f frame, w int, old, next []uint16, cleared []bool) edit {
	span, meta := f.required(alm.TypeTiles), f.required(alm.TypeMeta)
	last := len(next) - 1
	touched := next[last] != old[last]
	for i := 0; i < 8*w && i < len(next) && !touched; i++ {
		touched = next[i] != old[i]
	}
	if touched {
		for i := 0; i < 8*w && i < len(next); i++ {
			next[i] = next[last] &^ alm.TileImpassable
			if cleared == nil || !cleared[i] {
				next[i] |= old[i] & alm.TileImpassable
			}
		}
	}
	ed := e.wordRuns(span, old, next)
	if len(ed) == 0 {
		return nil
	}
	at := meta.abs(alm.MetaBitmask)
	mask := alm.SavedTileGroupMask(e.format, e.u32(at), next)
	if e.u32(at) != mask {
		var img [4]byte
		binary.LittleEndian.PutUint32(img[:], mask)
		ed = append(ed, replace(at, e.data[at:at+4], img[:]))
	}
	return ed
}

// tileWords is the tile plane of n cells as it stands.
func (e *Editor) tileWords(span span, n int) []uint16 {
	out := make([]uint16, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint16(e.data[span.abs(2*i):])
	}
	return out
}

// wordRuns is the edit that turns the 16-bit plane at span from old into
// next: one part per run of changed cells.
func (e *Editor) wordRuns(span span, old, next []uint16) edit {
	var ed edit
	var cell [2]byte
	for i := 0; i < len(next); {
		if next[i] == old[i] {
			i++
			continue
		}
		j := i
		var run []byte
		for ; j < len(next) && next[j] != old[j]; j++ {
			binary.LittleEndian.PutUint16(cell[:], next[j])
			run = append(run, cell[:]...)
		}
		at := span.abs(2 * i)
		ed = append(ed, replace(at, e.data[at:at+2*(j-i)], run))
		i = j
	}
	return ed
}

// byteRuns is the edit that turns the byte plane at span from old into next:
// one part per run of changed cells.
func byteRuns(span span, old, next []byte) edit {
	var ed edit
	for i := 0; i < len(next); {
		if next[i] == old[i] {
			i++
			continue
		}
		j := i
		for ; j < len(next) && next[j] != old[j]; j++ {
		}
		ed = append(ed, replace(span.abs(i), old[i:j], next[i:j]))
		i = j
	}
	return ed
}

func (e *Editor) heightStroke(f frame, b Brush, at []Cell, w, h int) edit {
	span := f.required(alm.TypeAltitude)
	old := append([]byte(nil), e.data[span.payloadOff:span.payloadOff+w*h]...)
	return byteRuns(span, old, b.heights(old, at, w, h))
}

// heights is the height plane old after a stroke of b through the centres at:
// the change, faded by the fall-off, clamped to 0..127, then the row step
// bounded at 31 (TERR-245). old is not changed.
func (b Brush) heights(old []byte, at []Cell, w, h int) []byte {
	b = b.effective()
	next := append([]byte(nil), old...)
	in := make([]bool, len(old))
	if b.Set && b.Flat {
		v := b.Value
		if b.Relative {
			v += int(old[at[0].Y*w+at[0].X])
		}
		target := byte(min(max(v, 0), alm.MaxHeight))
		for _, c := range at {
			b.walk(c, w, h, func(x, y, _ int) { next[y*w+x], in[y*w+x] = target, true })
		}
		boundRows(next, in, at[0].Y, w)
		return next
	}
	if b.Set {
		// The first centre takes the target; each other cell within the radius
		// blends from its own height toward it by the cosine of its distance
		// (TERR-251), truncated to a byte.
		target := min(max(b.Value, 0), alm.MaxHeight)
		b.walk(at[0], w, h, func(x, y, d2 int) {
			i := y*w + x
			if d2 == 0 {
				next[i] = byte(target)
				return
			}
			d := math.Sqrt(float64(d2))
			v := float64(old[i]) + float64(target-int(old[i]))*math.Cos(d*3.1415926/float64(2*b.Radius))
			next[i] = byte(min(max(int(v), 0), alm.MaxHeight))
		})
		boundSetRows(next, at[0], b.Radius, b.Band, w, h)
		return next
	}
	b.addHeights(next, in, at, w, h)
	boundRows(next, in, at[0].Y, w)
	return next
}

// boundSetRows bounds the row step at 31 around the centre c of a
// height-setting stroke (TERR-251): the cells with |dx| < |dy| out to four
// rows past the radius are changed, so the centre keeps its target. Above c
// the upper cell rises to the cell below it less 31; below c the lower cell
// falls to the cell above it plus 31; both run away from c.
func boundSetRows(next []byte, c Cell, radius, band, w, h int) {
	x0, x1 := max(band, c.X-radius), min(w-band, c.X+radius+1)
	above, below := max(band, c.Y-radius-4), min(h-band, c.Y+radius+5)
	for y := min(c.Y-1, h-band-1); y >= above; y-- {
		for x := x0; x < x1; x++ {
			if i := y*w + x; intmath.Abs(x-c.X) < c.Y-y && int(next[i+w])-int(next[i]) > rowStep {
				next[i] = next[i+w] - rowStep
			}
		}
	}
	for y := max(c.Y+1, band); y < below; y++ {
		for x := x0; x < x1; x++ {
			if i := y*w + x; intmath.Abs(x-c.X) < y-c.Y && int(next[i])-int(next[i-w]) > rowStep {
				next[i] = next[i-w] + rowStep
			}
		}
	}
}

// addHeights adds the brush's change, faded by its fall-off, to next at every
// cell the brush covers around the centres at, and marks those cells in in.
// With Once a cell already marked takes no further change.
func (b Brush) addHeights(next []byte, in []bool, at []Cell, w, h int) {
	for _, cell := range at {
		b.walk(cell, w, h, func(x, y, d2 int) {
			i := y*w + x
			if b.Once && in[i] {
				return
			}
			in[i] = true
			v := int(next[i]) + b.Value*weight(b.Falloff, d2, b.Radius)/64
			next[i] = byte(min(max(v, 0), alm.MaxHeight))
		})
	}
}

// boundRows bounds the row step at 31 in next among the cells marked in in
// (TERR-245), for a stroke whose first cell is in row anchor.
func boundRows(next []byte, in []bool, anchor, w int) {
	// Above the stroke's first cell the step is bounded by raising the upper
	// cell, bottom to top; every remaining step is bounded by lowering the
	// lower cell, top to bottom (TERR-245).
	for i := len(next) - w - 1; i >= 0; i-- {
		if in[i] && i/w < anchor && int(next[i+w])-int(next[i]) > rowStep {
			next[i] = next[i+w] - rowStep
		}
	}
	for i := 0; i+w < len(next); i++ {
		if in[i+w] && int(next[i+w])-int(next[i]) > rowStep {
			next[i+w] = next[i] + rowStep
		}
	}
}

// objectStroke writes the class code (0..255) into every brush cell.
// Which codes name a class is the host's knowledge (the object registry); the
// model refuses a code a byte cannot hold and a map with no type-3 record.
func (e *Editor) objectStroke(f frame, b Brush, at []Cell, w, h int) (edit, error) {
	if b.Value < 0 || b.Value > 255 {
		return nil, fmt.Errorf("mapedit: %d is not an object class code", b.Value)
	}
	span, err := f.optional("paint objects", alm.TypeOverlay)
	if err != nil {
		return nil, err
	}
	old := append([]byte(nil), e.data[span.payloadOff:span.payloadOff+w*h]...)
	next := append([]byte(nil), old...)
	for _, cell := range at {
		b.walk(cell, w, h, func(x, y, _ int) { next[y*w+x] = byte(b.Value) })
	}
	return byteRuns(span, old, next), nil
}

// isWater reports whether word shows water: an install word by the block
// plane's index test (TERR-PASS-049 (d)), a word of a mod group by the kind
// its row gives, which kind reads.
func isWater(word uint16, kind func(uint16) uint8) bool {
	g, _, water := wordGroup(word)
	return water || g >= firstModGroup && kind(word) == ClassWater
}

// scatterStroke plants or thins Scatter.Classes over the cells the brush
// covers, each cell once and in row order, so one source gives one result.
func (e *Editor) scatterStroke(f frame, b Brush, at []Cell, w, h int, class func(uint16) uint8) (edit, error) {
	sc := b.Scatter
	switch {
	case sc.Share < 1 || sc.Share > 100:
		return nil, fmt.Errorf("mapedit: a forest share of %d%% is outside 1..100", sc.Share)
	case sc.Draw == nil:
		return nil, fmt.Errorf("mapedit: a forest stroke needs a random source")
	case sc.Fenced != nil && len(sc.Fenced) != w*h:
		return nil, fmt.Errorf("mapedit: a structure plane of %d cells for a %dx%d grid", len(sc.Fenced), w, h)
	}
	kinds := map[int]bool{}
	for _, c := range sc.Classes {
		if c < 1 || c > 255 {
			return nil, fmt.Errorf("mapedit: %d is not an object class code a forest plants", c)
		}
		kinds[c] = true
	}
	span, err := f.optional("paint objects", alm.TypeOverlay)
	if err != nil {
		return nil, err
	}
	tiles := f.required(alm.TypeTiles)
	old := append([]byte(nil), e.data[span.payloadOff:span.payloadOff+w*h]...)
	next := append([]byte(nil), old...)
	kind := class
	if b.KindOf != nil {
		kind = b.KindOf
	}
	for _, c := range b.Footprint(at, w, h) {
		i := c.Y*w + c.X
		if sc.Thin {
			if kinds[int(old[i])] && sc.Draw(100) < sc.Share {
				next[i] = 0
			}
			continue
		}
		word := binary.LittleEndian.Uint16(e.data[tiles.abs(2*i):])
		if old[i] != 0 || isWater(word, kind) || class(word) == ClassRoad || sc.Fenced != nil && sc.Fenced[i] {
			continue
		}
		if sc.Draw(100) < sc.Share {
			next[i] = byte(sc.Classes[sc.Draw(len(sc.Classes))])
		}
	}
	return byteRuns(span, old, next), nil
}

// impassableStroke sets (Value 1) or clears (Value 0) bit 13 of the tile word
// of every brush cell (ALM-GRID-012) and writes no other bit, cell or
// record: the tile-group mask reads bits 0-9 alone, so it cannot move.
func (e *Editor) impassableStroke(f frame, b Brush, at []Cell, w, h int) (edit, error) {
	if b.Value != 0 && b.Value != 1 {
		return nil, fmt.Errorf("mapedit: %d is not an impassable flag value", b.Value)
	}
	span := f.required(alm.TypeTiles)
	old := e.tileWords(span, w*h)
	next := append([]uint16(nil), old...)
	for _, cell := range at {
		b.walk(cell, w, h, func(x, y, _ int) {
			i := y*w + x
			next[i] = old[i] &^ alm.TileImpassable
			if b.Value == 1 {
				next[i] |= alm.TileImpassable
			}
		})
	}
	ed := e.wordRuns(span, old, next)
	if !formatRows[e.format].planes[PlaneImpassable].ClearsObjects || !f.carries(alm.TypeOverlay) {
		return ed, nil
	}
	clear := b
	clear.Value = 0
	objects, err := e.objectStroke(f, clear, at, w, h)
	return append(ed, objects...), err
}
