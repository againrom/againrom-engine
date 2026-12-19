package ui

import (
	"image"

	"againrom/pkg/random"
)

// The item-cell star trail is a presentation layer. ITEM-STARPIX-098 gives
// the CRT recurrence and the complete point kernel. Seeded mode starts the
// grids at state zero (DIV-497); original mode starts them at seed 1, where
// the four grids take draws 1..8192 (SESS-083). The recurrence, coordinate
// range, phase lookup and colour remain decoded.
const (
	itemStarPointCount = 1024
	itemStarPointMask  = itemStarPointCount - 1
)

type itemStarField struct {
	points [itemStarPointCount]image.Point
}

// Four grids are enough for the complete measured production population:
// mission pack, shop shelf, shop table and shop shown-member pack. Keeping
// one table per grid preserves ITEM-STARPIX-098's constructor ownership.
var itemStarFields = itemStarGrids(0, nil)

// itemStarGrids builds the four grids in order from one stream at seed. before,
// when set, takes the start-up draws that precede the grids from that stream.
func itemStarGrids(seed uint32, before func(*random.MSVC)) [4]itemStarField {
	var fields [4]itemStarField
	r := random.MSVC{State: seed}
	if before != nil {
		before(&r)
	}
	for i := range fields {
		fields[i] = makeItemStarField(&r)
	}
	return fields
}

// SetOriginalItemStars builds the grids from the original's start seed when
// on, and from the seeded mode's state zero otherwise.
func SetOriginalItemStars(on bool) {
	SetOriginalItemStarsAfter(on, nil)
}

// SetOriginalItemStarsAfter is SetOriginalItemStars where, in original mode,
// before first takes the start-up draws that precede the grids (the default
// hall of fame's, DIV-2735). Seeded mode ignores before.
func SetOriginalItemStarsAfter(on bool, before func(*random.MSVC)) {
	seed := uint32(0)
	if on {
		seed = random.OriginalStartSeed
	} else {
		before = nil
	}
	itemStarFields = itemStarGrids(seed, before)
}

func makeItemStarField(r *random.MSVC) itemStarField {
	var field itemStarField
	for i := range field.points {
		x := int(r.Rand()/0x1ff) + 8
		y := int(r.Rand()/0x1ff) + 8
		field.points[i] = image.Pt(x, y)
	}
	return field
}

var itemStarAlpha = [...]uint8{63, 127, 191, 255, 191, 127, 63}

// drawItemStarTrail paints the seven-age RGB (255,0,255) trail at an item
// picture origin. phase introduces one centre every two increments. During
// startup only centres already introduced are present; afterwards seven age
// buckets remain. The only clip is dst.Bounds: the shop passes its full frame,
// matching ITEM-STARCOMP-100's renderer-global half-open clip, and no caller
// adds a per-cell clip. The authored mission bar's narrower intermediate target
// is the disclosed DIV-498 debt.
func drawItemStarTrail(dst *image.RGBA, origin image.Point, phase uint32, field *itemStarField) {
	if dst == nil || field == nil {
		return
	}
	head := int(phase >> 1)
	ages := len(itemStarAlpha)
	if head+1 < ages {
		ages = head + 1
	}
	for age := 0; age < ages; age++ {
		point := field.points[(head-age)&itemStarPointMask].Add(origin)
		drawItemStarKernel(dst, point, itemStarAlpha[age])
	}
}

// drawItemStarKernel is ITEM-STARPIX-098's thirteen pixels: centre, four
// axial neighbours at distance one, four at distance two, and four diagonals.
func drawItemStarKernel(dst *image.RGBA, centre image.Point, alpha uint8) {
	paintItemStarPixel(dst, centre, alpha)
	a1, a2, ad := uint8(uint16(alpha)*3/4), alpha/2, alpha/4
	for _, d := range []image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		paintItemStarPixel(dst, centre.Add(d), a1)
		paintItemStarPixel(dst, centre.Add(image.Pt(d.X*2, d.Y*2)), a2)
	}
	for _, d := range []image.Point{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
		paintItemStarPixel(dst, centre.Add(d), ad)
	}
}

// paintItemStarPixel source-overs premultiplied magenta onto one destination
// pixel. A fully bright centre is exactly RGBA(255,0,255,255).
func paintItemStarPixel(dst *image.RGBA, p image.Point, alpha uint8) {
	if alpha == 0 || !p.In(dst.Bounds()) {
		return
	}
	off := dst.PixOffset(p.X, p.Y)
	a, inv := uint32(alpha), uint32(0xff-alpha)
	dst.Pix[off+0] = uint8(a + uint32(dst.Pix[off+0])*inv/0xff)
	dst.Pix[off+1] = uint8(uint32(dst.Pix[off+1]) * inv / 0xff)
	dst.Pix[off+2] = uint8(a + uint32(dst.Pix[off+2])*inv/0xff)
	dst.Pix[off+3] = uint8(a + uint32(dst.Pix[off+3])*inv/0xff)
}

// shiftItemStarPhases applies ITEM-STARPHASE-099's asymmetric visible-slot
// scroll. Forward/down moves old slot i+1 into i and clears the new final
// slot. Back/up moves old slot i into i+1 while slot zero remains unchanged.
func shiftItemStarPhases(phases []uint32, delta int) {
	for ; delta > 0; delta-- {
		if len(phases) == 0 {
			return
		}
		copy(phases, phases[1:])
		phases[len(phases)-1] = 0
	}
	for ; delta < 0; delta++ {
		for i := len(phases) - 1; i > 0; i-- {
			phases[i] = phases[i-1]
		}
	}
}

// starPhases is the one star phase clock of a grid: a phase per visible
// slot, kept with the grid position it was last reconciled at, so a scroll
// moves the phases with the slots (shiftItemStarPhases) and a resize keeps what
// still fits. The shop's three grids and the mission pack bar each own one.
type starPhases struct {
	cells  []uint32
	at     int
	synced bool
}

// sync reconciles the grid to n slots at position at: a grid not yet synced
// starts clear, a resized one keeps its leading phases, and a moved one
// shifts. No slots drops the phases.
func (p *starPhases) sync(n, at int) {
	switch {
	case n <= 0:
		p.cells, p.at, p.synced = nil, at, false
	case !p.synced:
		p.restart(n, at)
	default:
		if len(p.cells) != n {
			resized := make([]uint32, n)
			copy(resized, p.cells)
			p.cells = resized
		}
		shiftItemStarPhases(p.cells, at-p.at)
		p.at = at
	}
}

// restart clears the phases of n slots standing at position at.
func (p *starPhases) restart(n, at int) {
	p.cells, p.at, p.synced = make([]uint32, n), at, true
}

// advance credits one step to each slot whose star shows, but not the omitted
// slot (the cell a single item was lifted from); omit is -1 for none.
func (p *starPhases) advance(shows func(i int) bool, omit int) {
	for i := range p.cells {
		if i != omit && shows(i) {
			p.cells[i]++
		}
	}
}

// shopStarState is the paint-owned phase array for the three measured shop
// grids. It never enters TownScreen or a save. Offsets and producer changes
// reconcile before a paint; eligible cells advance once after that paint.
type shopStarState struct {
	ready              bool
	chosen, member     int
	shelf, table, pack starPhases
}

func (s *shopStarState) reset() { *s = shopStarState{} }

func (s *shopStarState) prepare(v *ShopScreenView, origin ShopControl, dragging bool) {
	if s == nil || v == nil {
		return
	}
	if !s.ready {
		s.ready = true
		s.chosen, s.member = v.Chosen, v.Member
	}
	s.table.sync(shopStripN, v.TableOffset)
	if s.chosen != v.Chosen {
		s.shelf.restart(shopShelfN, v.ShelfOffset)
		s.chosen = v.Chosen
	} else {
		s.shelf.sync(shopShelfN, v.ShelfOffset)
	}
	if s.member != v.Member {
		s.pack.restart(shopStripN, v.PackOffset)
		s.member = v.Member
	} else {
		s.pack.sync(shopStripN, v.PackOffset)
	}
	s.copyPhases(v)
	if dragging {
		omitShopStarSingleton(v, origin)
	}
}

func (s *shopStarState) copyPhases(v *ShopScreenView) {
	for i := range v.Shelf {
		v.Shelf[i].StarPhase = s.shelf.cells[i]
	}
	for i := range v.Table {
		v.Table[i].StarPhase = s.table.cells[i]
		v.Pack[i].StarPhase = s.pack.cells[i]
	}
}

// omitShopStarSingleton empties the cell a single item was lifted from: its
// picture and star trail go, and so does its name, which the cell painter would
// otherwise draw in place of a missing picture. The cell keeps its back and
// its price figure, as the first game's vacated cell does.
func omitShopStarSingleton(v *ShopScreenView, origin ShopControl) {
	var cell *ShopCell
	switch origin.Kind {
	case ShopControlShelfCell:
		if origin.Index >= 0 && origin.Index < len(v.Shelf) {
			cell = &v.Shelf[origin.Index]
		}
	case ShopControlTableCell:
		if origin.Index >= 0 && origin.Index < len(v.Table) {
			cell = &v.Table[origin.Index]
		}
	case ShopControlPackCell:
		if origin.Index >= 0 && origin.Index < len(v.Pack) {
			cell = &v.Pack[origin.Index]
		}
	}
	if cell != nil && cell.Count <= 1 {
		cell.Icon, cell.Star, cell.Text = nil, false, nil
	}
}

// advance credits this paint before its cell painters run, then copies the
// advanced phases into the view. This is the shop-repaint-clock order in
// ITEM-STARPHASE-099; mission uses its separate tick-owned clock.
func (s *shopStarState) advance(v *ShopScreenView) {
	if s == nil || !s.ready || v == nil {
		return
	}
	shows := func(cells []ShopCell) func(int) bool {
		return func(i int) bool { return cells[i].Star && cells[i].Icon != nil }
	}
	s.shelf.advance(shows(v.Shelf[:]), -1)
	if !v.bookOpen() {
		s.table.advance(shows(v.Table[:]), -1)
	}
	s.pack.advance(shows(v.Pack[:]), -1)
	s.copyPhases(v)
}

// itemCellLayers is one item cell as the shop's grids and the mission pack bar
// build it: the layers, each a painter or nil for none. paintItemCell is the
// one order they go down in, so the cell's layering is stated once. The shop
// lays the trail before the quantity; the mission pack bar after it, which
// TrailLast says.
type itemCellLayers struct {
	Back, Picture, Label, Mark, Trail, Quantity, Plaque func()
	TrailLast                                           bool
}

// paintItemCell runs the layers: back, picture, label, mark, then trail and
// quantity in the cell's order, then the plaque.
func paintItemCell(l itemCellLayers) {
	order := []func(){l.Back, l.Picture, l.Label, l.Mark, l.Trail, l.Quantity, l.Plaque}
	if l.TrailLast {
		order[4], order[5] = l.Quantity, l.Trail
	}
	for _, paint := range order {
		if paint != nil {
			paint()
		}
	}
}
