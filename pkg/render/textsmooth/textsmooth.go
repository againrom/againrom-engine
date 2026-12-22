// Package textsmooth draws captured text.DrawCall values as an overlay at
// output resolution, in place of the baked native glyphs a nearest upscale
// stair-steps (DIV-1385). Art is untouched.
//
// Coverage and premultiplied colour use a Mitchell-Netravali bicubic kernel
// (B=C=1/3), with no contrast remap. The .16a class uses its encoded alpha
// ramp; .16 shades remain opaque. Compositing uses the destination's colour
// space, matching the live GPU blend rather than linear light (DIV-1386).
package textsmooth

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sync"

	"againrom/pkg/render/text"
)

// mitchellB, mitchellC parameterize the resize kernel: Mitchell-Netravali.
const (
	mitchellB = 1.0 / 3.0
	mitchellC = 1.0 / 3.0
)

// kernel is the Mitchell-Netravali cubic convolution filter, zero outside
// [-2, 2].
func kernel(x float64) float64 {
	if x < 0 {
		x = -x
	}
	b, c := mitchellB, mitchellC
	switch {
	case x < 1:
		return ((12-9*b-6*c)*x*x*x + (-18+12*b+6*c)*x*x + (6 - 2*b)) / 6
	case x < 2:
		return ((-b-6*c)*x*x*x + (6*b+30*c)*x*x + (-12*b-48*c)*x + (8*b + 24*c)) / 6
	default:
		return 0
	}
}

// Remap clamps one resized coverage value to a legal coverage: the bicubic
// kernel's negative lobes can overshoot either end.
func Remap(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// Coverage reads .16a levels as (level+1)/16 alpha. The .16 class uses
// paintedness alone: its levels shade opaque strokes, not their coverage.
func Coverage(g *text.Glyph) []float64 {
	return coverage(g, false)
}

func coverage(g *text.Glyph, flat bool) []float64 {
	if g == nil || g.Width <= 0 || g.Height <= 0 {
		return nil
	}
	out := make([]float64, g.Width*g.Height)
	n := min(len(g.Pixels), len(out))
	for i := 0; i < n; i++ {
		if g.Pixels[i].Painted {
			out[i] = 1
			if g.CoverageLevels && !flat {
				out[i] = float64(min(g.Pixels[i].Level, text.MaxLevel)+1) / (text.MaxLevel + 1)
			}
		}
	}
	return out
}

// shadeFields premultiplies ink by coverage before resizing. Alpha glyphs
// retain the caller's ink; opaque glyphs retain Draw's shades. Flat draws
// keep unshaded ink and full coverage on every painted cell.
func shadeFields(g *text.Glyph, c color.RGBA, flat bool, tint color.RGBA) [3][]float64 {
	var out [3][]float64
	for k := range out {
		out[k] = make([]float64, g.Width*g.Height)
	}
	n := min(len(g.Pixels), g.Width*g.Height)
	for i := 0; i < n; i++ {
		p := g.Pixels[i]
		if !p.Painted {
			continue
		}
		s := text.DrawCall{Color: c, Flat: flat, Tint: tint}.ShownColor(p.Level)
		cov := 1.0
		if g.CoverageLevels && !flat {
			s = text.Tinted(tint, c)
			cov = float64(min(p.Level, text.MaxLevel)+1) / (text.MaxLevel + 1)
		}
		out[0][i], out[1][i], out[2][i] = float64(s.R)*cov, float64(s.G)*cov, float64(s.B)*cov
	}
	return out
}

// tap is one resampled output position: up to four source indices and the
// (already normalised) weight the kernel gives each.
type tap struct {
	idx [4]int
	w   [4]float64
}

// taps builds one 1D resampling plan per output position, srcN -> dstN, with
// every source sample clamped to [0, srcN) — the glyph's own cell has no
// more data past its edge, so a kernel radius that reaches past it repeats
// the edge sample rather than reading black or reading another glyph.
// Weights are normalised so a resize of a constant field reproduces that
// same constant exactly, including at a clamped edge. An axis that keeps its
// size takes each sample unchanged.
func taps(srcN, dstN int) []tap {
	out := make([]tap, dstN)
	if srcN <= 0 || dstN <= 0 {
		return out
	}
	if srcN == dstN {
		for d := range out {
			out[d] = tap{idx: [4]int{d, d, d, d}, w: [4]float64{1}}
		}
		return out
	}
	scale := float64(srcN) / float64(dstN)
	for d := 0; d < dstN; d++ {
		center := (float64(d)+0.5)*scale - 0.5
		base := int(math.Floor(center)) - 1
		var t tap
		sum := 0.0
		for k := 0; k < 4; k++ {
			s := base + k
			w := kernel(center - float64(s))
			if s < 0 {
				s = 0
			}
			if s >= srcN {
				s = srcN - 1
			}
			t.idx[k] = s
			t.w[k] = w
			sum += w
		}
		if sum != 0 {
			for k := range t.w {
				t.w[k] /= sum
			}
		}
		out[d] = t
	}
	return out
}

// Resize resamples src (srcW x srcH, row-major) to dstW x dstH with the
// Mitchell-Netravali kernel above, separably: a horizontal pass then a
// vertical one. It answers nil for a non-positive size on either side, or a
// source shorter than srcW*srcH.
func Resize(src []float64, srcW, srcH, dstW, dstH int) []float64 {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 || len(src) < srcW*srcH {
		return nil
	}
	xTaps := taps(srcW, dstW)
	yTaps := taps(srcH, dstH)

	mid := make([]float64, dstW*srcH)
	for y := 0; y < srcH; y++ {
		row := src[y*srcW : y*srcW+srcW]
		for x := 0; x < dstW; x++ {
			t := xTaps[x]
			v := row[t.idx[0]]*t.w[0] + row[t.idx[1]]*t.w[1] + row[t.idx[2]]*t.w[2] + row[t.idx[3]]*t.w[3]
			mid[y*dstW+x] = v
		}
	}

	out := make([]float64, dstW*dstH)
	for x := 0; x < dstW; x++ {
		for y := 0; y < dstH; y++ {
			t := yTaps[y]
			v := mid[t.idx[0]*dstW+x]*t.w[0] + mid[t.idx[1]*dstW+x]*t.w[1] +
				mid[t.idx[2]*dstW+x]*t.w[2] + mid[t.idx[3]*dstW+x]*t.w[3]
			out[y*dstW+x] = v
		}
	}
	return out
}

// TargetRect is one glyph's output rectangle. Its four edges are rounded, not
// its width and height, so adjacent glyphs touch at a non-integer scale.
func TargetRect(nativeX, nativeY, nativeW, nativeH int, scale, originX, originY float64) image.Rectangle {
	left := int(math.Round(originX + float64(nativeX)*scale))
	top := int(math.Round(originY + float64(nativeY)*scale))
	right := int(math.Round(originX + float64(nativeX+nativeW)*scale))
	bottom := int(math.Round(originY + float64(nativeY+nativeH)*scale))
	return image.Rect(left, top, right, bottom)
}

// Composite draws every call in calls onto dst, already at output
// resolution: each glyph's coverage is resized to its own
// TargetRect, then alpha-composited over dst in the caller's own colour and
// alpha. scale/originX/originY are the affine transform the art was upscaled
// and placed with, so a glyph lands where its native pixels would have.
//
// dst is a transparent overlay buffer, or one already holding earlier glyphs
// of the frame; it is never the background art, which the screen blend of
// dst supplies (the package doc gives the colour space).
func Composite(dst *image.RGBA, calls []text.DrawCall, scale, originX, originY float64) {
	composite(dst, calls, scale, originX, originY, nil, nil)
}

// Cache keeps each glyph's resampled output across frames: a pure function of
// the glyph, its colour and its target size. The zero value is ready to use.
type Cache struct {
	plans   map[planKey][]planDot
	rasters map[planKey]rasterEntry
}

type rasterEntry struct {
	colours []color.RGBA
	plan    []planDot
}

// cacheLimit bounds the plans a Cache holds; past it the cache starts over
// rather than grow without bound on a screen that keeps changing size.
const cacheLimit = 2048

type planKey struct {
	g      *text.Glyph
	c      color.RGBA
	flat   bool
	tint   color.RGBA
	w, h   int
	raster uint64
}

// planDot is one output pixel a glyph's resample paints, at its offset
// inside the glyph's own target rectangle.
type planDot struct {
	col, row int
	c        color.RGBA
	alpha    float64
}

// Composite is the package Composite through the cache. It answers the
// bounding rectangle of every target rectangle it painted, clipped to dst:
// no pixel outside it changed.
func (c *Cache) Composite(dst *image.RGBA, calls []text.DrawCall, scale, originX, originY float64) image.Rectangle {
	if c.plans == nil || len(c.plans) > cacheLimit {
		c.plans = make(map[planKey][]planDot)
	}
	if c.rasters == nil || len(c.rasters) > cacheLimit {
		c.rasters = make(map[planKey]rasterEntry)
	}
	return composite(dst, calls, scale, originX, originY, c.plans, c.rasters)
}

func colourHash(cs []color.RGBA) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range cs {
		h = (h ^ uint64(c.R)) * 1099511628211
		h = (h ^ uint64(c.G)) * 1099511628211
		h = (h ^ uint64(c.B)) * 1099511628211
		h = (h ^ uint64(c.A)) * 1099511628211
	}
	return h
}

func composite(dst *image.RGBA, calls []text.DrawCall, scale, originX, originY float64, plans map[planKey][]planDot, rasters map[planKey]rasterEntry) image.Rectangle {
	var dirty image.Rectangle
	if dst == nil {
		return dirty
	}
	for _, call := range calls {
		g := call.Glyph
		if g == nil || g.Width <= 0 || g.Height <= 0 {
			continue
		}
		size := call.Size()
		rect := TargetRect(call.X, call.Y, size.X, size.Y, scale, originX, originY)
		dw, dh := rect.Dx(), rect.Dy()
		if dw <= 0 || dh <= 0 {
			continue
		}
		// A glyph drawn into a clipped image paints only the cells inside the
		// clip, so its overlay stops at the same edge.
		limit := rect
		if !call.Clip.Empty() {
			limit = rect.Intersect(TargetRect(call.Clip.Min.X, call.Clip.Min.Y, call.Clip.Dx(), call.Clip.Dy(), scale, originX, originY))
		}
		key := planKey{g, call.Color, call.Flat, call.Tint, dw, dh, 0}
		plan, ok := plans[key]
		if len(call.RasterColors) > 0 {
			if rasters == nil {
				plan = rasterPlan(call, dw, dh)
			} else {
				rkey := planKey{g, call.Color, true, call.Tint, dw, dh, colourHash(call.RasterColors)}
				if e, held := rasters[rkey]; held && slices.Equal(e.colours, call.RasterColors) {
					plan = e.plan
				} else {
					plan = rasterPlan(call, dw, dh)
					rasters[rkey] = rasterEntry{colours: slices.Clone(call.RasterColors), plan: plan}
				}
			}
		} else if !ok {
			plan = resamplePlan(g, call.Color, call.Flat, call.Tint, dw, dh)
			if plans != nil {
				plans[key] = plan
			}
		}
		for _, d := range plan {
			x, y := rect.Min.X+d.col, rect.Min.Y+d.row
			if limit != rect && !image.Pt(x, y).In(limit) {
				continue
			}
			if call.Mask != nil {
				if n := sourceCell(call, x, y, scale, originX, originY); n < 0 || !call.Mask[n] {
					continue
				}
			}
			blendPixel(dst, x, y, d.c, d.alpha)
		}
		if len(plan) > 0 {
			dirty = dirty.Union(limit.Intersect(dst.Bounds()))
		}
	}
	return dirty
}

// sourceCell is the index in the glyph's Pixels of the cell output pixel
// (x, y) sits over: the frame cell its centre shows, not the resample's, whose
// rounded rectangle moves an edge by part of a pixel. It is -1 where that puts
// the pixel past the glyph.
func sourceCell(call text.DrawCall, x, y int, scale, originX, originY float64) int {
	g, k := call.Glyph, float64(call.Times())
	col := int(math.Floor(((float64(x)+0.5-originX)/scale - float64(call.X)) / k))
	row := int(math.Floor(((float64(y)+0.5-originY)/scale - float64(call.Y)) / k))
	if col < 0 || row < 0 || col >= g.Width || row >= g.Height {
		return -1
	}
	return row*g.Width + col
}

// resamplePlan is one glyph's resample at dw x dh: every output pixel it
// paints, in the row-major order Composite blends them.
func resamplePlan(g *text.Glyph, c color.RGBA, flat bool, tint color.RGBA, dw, dh int) []planDot {
	resized := Resize(coverage(g, flat), g.Width, g.Height, dw, dh)
	if resized == nil {
		return nil
	}
	fields := shadeFields(g, c, flat, tint)
	return resampleFields(g, c, dw, dh, resized, fields)
}

func rasterPlan(call text.DrawCall, dw, dh int) []planDot {
	g := call.Glyph
	fields := shadeFields(g, call.Color, true, call.Tint)
	for n, p := range g.Pixels {
		if p.Painted && n < len(call.RasterColors) {
			c := call.NativeColor(p.Level, n)
			fields[0][n], fields[1][n], fields[2][n] = float64(c.R), float64(c.G), float64(c.B)
		}
	}
	return resampleFields(g, color.RGBA{A: 255}, dw, dh, Resize(coverage(g, true), g.Width, g.Height, dw, dh), fields)
}

func resampleFields(g *text.Glyph, c color.RGBA, dw, dh int, resized []float64, fields [3][]float64) []planDot {
	var shade [3][]float64
	for k := range fields {
		shade[k] = Resize(fields[k], g.Width, g.Height, dw, dh)
	}
	alphaScale := float64(c.A) / 255
	if alphaScale <= 0 {
		return nil
	}
	var plan []planDot
	for row := 0; row < dh; row++ {
		for col := 0; col < dw; col++ {
			cov := resized[row*dw+col]
			v := Remap(cov)
			if v <= 0 || cov <= 0 {
				continue
			}
			pc := c
			ch := func(k int) uint8 {
				return uint8(math.Round(math.Max(0, math.Min(255, shade[k][row*dw+col]/cov))))
			}
			pc.R, pc.G, pc.B = ch(0), ch(1), ch(2)
			plan = append(plan, planDot{col: col, row: row, c: pc, alpha: v * alphaScale})
		}
	}
	return plan
}

// blendPixel writes c over dst's existing pixel at (x, y) with straight
// alpha alpha, clamped to dst's own bounds. It is the one place a pixel is
// written, so a test can pin its exact arithmetic once.
func blendPixel(dst *image.RGBA, x, y int, c color.RGBA, alpha float64) {
	b := dst.Bounds()
	if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
		return
	}
	if alpha >= 1 {
		i := dst.PixOffset(x, y)
		dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = c.R, c.G, c.B, 255
		return
	}
	i := dst.PixOffset(x, y)
	inv := 1 - alpha
	dst.Pix[i] = uint8(float64(c.R)*alpha + float64(dst.Pix[i])*inv)
	dst.Pix[i+1] = uint8(float64(c.G)*alpha + float64(dst.Pix[i+1])*inv)
	dst.Pix[i+2] = uint8(float64(c.B)*alpha + float64(dst.Pix[i+2])*inv)
	dst.Pix[i+3] = uint8(255*alpha + float64(dst.Pix[i+3])*inv)
}

// Settle keeps only the captured glyphs that survived into frame, the final
// native composite, and erases their baked raster so the overlay can repaint
// them. A glyph survives when every painted cell inside frame still holds the
// colour Draw wrote, or a later kept glyph that replaced that colour, and
// every cell it replaced was opaque. A glyph a later picture covered, one
// drawn onto a picture that was never pasted, or one shifted to the wrong
// place fails the test and stays baked, pixel-exact. Of identical
// draws the last is kept. frame is modified in place.
func Settle(frame *image.RGBA, calls []text.DrawCall) []text.DrawCall {
	_, kept := Judge(frame, calls)
	Erase(frame, kept)
	return kept
}

// Verdict is what a cell oracle knows about one cell of the final frame
// against the colour a glyph painted there.
type Verdict uint8

const (
	// Differs: the cell certainly holds another colour.
	Differs Verdict = iota
	// Matches: the cell certainly holds exactly that colour.
	Matches
	// Unknown: the oracle cannot tell.
	Unknown
)

// Fate is what Explain settled for one captured call.
type Fate uint8

const (
	// Kept: every painted cell inside the frame and the call's clip shows the
	// glyph, on its own or directly beneath a later kept glyph, or the cells
	// that do not are covered by a later picture and left out of Mask. The
	// overlay redraws it.
	Kept Fate = iota
	// Blank: the glyph paints no cell.
	Blank
	// Repeat: a later call, a kept one, draws the same glyph at the same place
	// in the same colour.
	Repeat
	// Hidden: no painted cell inside the frame and the clip shows the glyph.
	Hidden
	// Translucent: a painted cell replaced a cell that was not opaque and
	// the colour beneath is not known, so the raster cannot be put back. It
	// stays baked.
	Translucent
	// Undecided: the oracle cannot tell whether the glyph shows.
	Undecided
	// Unrecorded: the call holds no record of the cells it replaced.
	Unrecorded
	// Cover: the call is an opaque picture over the calls before it.
	Cover
)

// String names the fate.
func (f Fate) String() string {
	switch f {
	case Kept:
		return "kept"
	case Blank:
		return "blank"
	case Repeat:
		return "repeat"
	case Hidden:
		return "hidden"
	case Translucent:
		return "translucent"
	case Undecided:
		return "undecided"
	case Unrecorded:
		return "unrecorded"
	case Cover:
		return "cover"
	}
	return "unknown"
}

// Outcome is Explain's answer for one call: its fate and, for a kept call,
// the call as the overlay draws it. The kept call carries an Under record
// resolved over the colour beneath wherever the glyph replaced a translucent
// cell, and a Mask when a later picture covers part of it.
type Outcome struct {
	Fate Fate
	Call text.DrawCall
}

// Oracle is how Explain reads the final frame. A nil field is a question the
// oracle cannot answer, and a glyph that depends on it stays baked.
type Oracle struct {
	// Cell answers whether cell (x, y) holds want.
	Cell func(x, y int, want color.RGBA) Verdict
	// Below answers the colour a cell held just before the draw that put want
	// on it, when it can tell. A glyph drawn onto a picture that is not opaque
	// there needs it: a kept glyph of that kind carries an Under record
	// resolved over that colour, so putting it back leaves the cell as the
	// frame would hold it without the glyph.
	Below func(x, y int, want color.RGBA) (color.RGBA, bool)
	// Tint answers the translucent colour drawn over the cell since the draw
	// that put want on it: Matches when want was the last opaque draw there and
	// every later draw is a translucent one the oracle knows (the colour is
	// zero when there is none), Differs when the last opaque draw there is
	// another colour, Unknown otherwise. It is how a dimmed glyph is told from
	// a covered one.
	Tint func(x, y int, want color.RGBA) (color.RGBA, Verdict)
}

// Decide is Settle's own selection over any cell oracle instead of a frame
// read back from the GPU. It answers certain false when some glyph's
// survival hangs on a cell the oracle cannot tell and no other cell of that
// glyph already rules it out: only the real frame can settle that glyph.
func Decide(calls []text.DrawCall, bounds image.Rectangle, cell func(x, y int, want color.RGBA) Verdict) (kept []text.DrawCall, certain bool) {
	return DecideWith(calls, bounds, Oracle{Cell: cell})
}

// DecideWith is Decide over a full oracle.
func DecideWith(calls []text.DrawCall, bounds image.Rectangle, o Oracle) (kept []text.DrawCall, certain bool) {
	out, certain := Explain(calls, bounds, o)
	kept = make([]text.DrawCall, 0, len(calls))
	for _, r := range out {
		if r.Fate == Kept {
			kept = append(kept, r.Call)
		}
	}
	return kept, certain
}

// Cell states Explain reads a glyph's cells into.
const (
	cellNone uint8 = iota
	cellShown
	cellCovered
	cellUnsure
	cellVeiled
)

// holds answers whether cell (x, y) holds want under dim, the translucent
// colour the glyph being judged is dimmed by (zero for none).
func (o Oracle) holds(dim color.RGBA, x, y int, want color.RGBA) Verdict {
	if dim == (color.RGBA{}) || o.Tint == nil {
		return o.Cell(x, y, want)
	}
	t, v := o.Tint(x, y, want)
	if v == Matches && t != dim {
		return Differs
	}
	return v
}

// dimOf finds the translucent colour a later draw laid over the call's
// glyph, from the first cell the oracle can explain by one. It answers zero
// for a glyph whose first decisive cell holds its own colour. A cell a later
// kept glyph painted tells nothing of the draws over this one.
func (o Oracle) dimOf(call text.DrawCall, clip image.Rectangle, above *owners) color.RGBA {
	if o.Tint == nil {
		return color.RGBA{}
	}
	for n, p := range call.Glyph.Pixels {
		if !p.Painted {
			continue
		}
		at := call.Cell(n)
		if !at.In(clip) || above.has(at) {
			continue
		}
		want := call.NativeColor(p.Level, n)
		if o.Cell(at.X, at.Y, want) == Matches {
			return color.RGBA{}
		}
		if t, v := o.Tint(at.X, at.Y, want); v == Matches {
			return t
		}
	}
	return color.RGBA{}
}

// cell reads the block a glyph cell paints into its state: covered when one
// of its pixels is, else unsure or veiled when one is, else shown.
func (o Oracle) cell(r image.Rectangle, dim, want color.RGBA, above *owners) uint8 {
	state := cellShown
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			v, owned := above.shows(o, x, y, dim, want)
			if !owned {
				v = o.holds(dim, x, y, want)
			}
			switch {
			case v == Differs:
				return cellCovered
			case v == Unknown && owned && state == cellShown:
				state = cellVeiled
			case v == Unknown && !owned:
				state = cellUnsure
			}
		}
	}
	return state
}

// Explain settles every call and answers its outcome, in call order.
//
// Calls are read latest first. A glyph drawn earlier than a kept glyph may
// have a cell that the later glyph painted over: a flat shadow under its
// face, or a neighbour's cell that overlaps its own. The frame holds the later
// ink there whether or not a picture came between the two, so that cell is
// judged by what the later glyph replaced: it shows the earlier glyph only
// when that is the earlier glyph's own colour. When the record cannot tell,
// the cell is veiled and goes with the rest of the glyph.
//
// A colour cannot tell a covered cell when the cover has the glyph's own, so a
// cell under a recorded cover, or under a later glyph that was itself covered
// there, is covered whatever it holds.
//
// A glyph some of whose cells a later picture covers is kept with a Mask of
// the cells that show. A cell the oracle cannot tell, on such a glyph, is
// left out of the Mask rather than sending the frame to a readback.
//
// A glyph a translucent draw dimmed, after the glyph was drawn, is kept with
// the dim as its Tint and the cells it replaced dimmed the same way.
func Explain(calls []text.DrawCall, bounds image.Rectangle, o Oracle) (out []Outcome, certain bool) {
	type key struct {
		g    *text.Glyph
		x, y int
		c    color.RGBA
		flat bool
		tint color.RGBA
		over bool
		k    int
	}
	out = make([]Outcome, len(calls))
	seen := make(map[key]int, len(calls))
	certain = true
	above := owners{area: bounds}
	covers := reach(calls)
	defer above.end()
	var states []uint8
	var shades []color.RGBA
	for i := len(calls) - 1; i >= 0; i-- {
		call := calls[i]
		g := call.Glyph
		if call.Covers() {
			out[i].Fate = Cover
			last := len(covers) - 1
			above.cover(call, covers[last])
			covers = covers[:last]
			continue
		}
		if g == nil || g.Width <= 0 || (!call.Erased && len(call.Under) != len(g.Pixels)) {
			out[i].Fate = Unrecorded
			continue
		}
		id := key{g, call.X, call.Y, call.Color, call.Flat, call.Tint, call.SourceOver, call.Times()}
		twin, twice := seen[id]
		twice = twice && out[twin].Fate == Kept
		seen[id] = i
		clip := clipOf(call, bounds)
		dim := o.dimOf(call, clip, &above)
		shade, times := inksOf(&call), call.Times()
		shades = slices.Grow(shades[:0], len(g.Pixels))[:len(g.Pixels)]
		states = slices.Grow(states[:0], len(g.Pixels))[:len(g.Pixels)]
		clear(states)
		inked, translucent := false, false
		var count [cellVeiled + 1]int
		// A cover on the glyph or beside it.
		edge := above.touches(image.Rectangle{Min: call.Cell(0), Max: call.Cell(0).Add(call.Size())}.Inset(-1))
		var resolved []color.RGBA
		for n, p := range g.Pixels {
			if !p.Painted {
				if edge && above.buried(call.Cell(n), times) {
					states[n] = cellCovered
				}
				continue
			}
			inked = true
			at := image.Pt(call.X+n%g.Width*times, call.Y+n/g.Width*times)
			if !at.In(clip) {
				continue
			}
			want := shade.at(p.Level, n)
			shades[n] = want
			if !call.Erased && call.Under[n].A != 255 {
				if v, owned := above.shows(o, at.X, at.Y, dim, want); owned && v == Differs {
					states[n] = cellCovered
					count[cellCovered]++
					continue
				}
				if call.Tint != (color.RGBA{}) || dim != (color.RGBA{}) {
					translucent = true
					break
				}
				beneath, ok := resolveUnder(call.Under[n], at, want, &above, o.Below)
				if !ok {
					translucent = true
					break
				}
				if resolved == nil {
					resolved = slices.Clone(call.Under)
				}
				resolved[n] = beneath
				states[n] = cellShown
				count[cellShown]++
				continue
			}
			r := image.Rectangle{Min: at, Max: at.Add(image.Pt(times, times))}
			if times > 1 {
				r = r.Intersect(clip)
			}
			state := o.cell(r, dim, want, &above)
			if state == cellUnsure && call.Erased {
				// An erased glyph has no raster for a readback to find, so a
				// cell nothing is known to cover counts as showing.
				state = cellShown
			}
			states[n] = state
			count[state]++
		}
		if count[cellCovered] == 0 {
			count[cellShown] += count[cellVeiled]
		} else {
			count[cellUnsure] += count[cellVeiled]
		}
		shown, covered, unsure := count[cellShown], count[cellCovered], count[cellUnsure]
		switch {
		case !inked:
			out[i].Fate = Blank
		case shown+covered+unsure == 0 && !translucent:
			out[i].Fate = Hidden
		case translucent:
			out[i].Fate = Translucent
		case shown == 0 && (covered > 0 || unsure == 0):
			out[i].Fate = Hidden
		case covered == 0 && unsure > 0:
			out[i].Fate = Undecided
			certain = false
		default:
			kept := call
			kept.Under = orElse(resolved, call.Under)
			if covered > 0 || unsure > 0 || edge {
				kept.Mask = maskOf(g, states)
			}
			if total := text.Tinted(dim, call.Tint); total != (color.RGBA{}) {
				kept.Tint = total
				if len(call.Under) == len(g.Pixels) {
					kept.Under = dimmed(g, call.Under, total)
				}
			}
			out[i].Fate, out[i].Call = Kept, kept
			if kept.Tint != call.Tint {
				shades = shades[:0]
			}
			above.add(&kept, shades)
			if !twice {
				break
			}
			if later := &out[twin]; hides(later.Call, kept, clip, clipOf(later.Call, bounds)) {
				later.Call.Under = kept.Under
				out[i], seen[id] = Outcome{Fate: Repeat}, twin
			}
		}
		if count[cellCovered] > 0 {
			for n, p := range g.Pixels {
				if p.Painted && states[n] == cellCovered {
					above.bury(block(&call, n, clip))
				}
			}
		}
	}
	return out, certain
}

// reach is, for each cover among calls in turn, the part of it that can hide
// a glyph drawn before it.
func reach(calls []text.DrawCall) (out []image.Rectangle) {
	var drawn image.Rectangle
	for i := range calls {
		if calls[i].Covers() {
			out = append(out, calls[i].Clip.Intersect(drawn))
		} else {
			drawn = drawn.Union(Extent(calls[i]).Inset(-1))
		}
	}
	return out
}

// hides reports whether later, the same glyph at the same place as first,
// paints every cell first shows in the same colours, whatever was drawn between
// the two: drawing later alone, over what first replaced, is drawing both. A
// glyph that mixes into what lies under it does so only over the same cells.
func hides(later, first text.DrawCall, clip, laterClip image.Rectangle) bool {
	if later.Erased != first.Erased || later.Tint != first.Tint || !clip.In(laterClip) ||
		!slices.Equal(later.Mask, first.Mask) || !slices.Equal(later.RasterColors, first.RasterColors) {
		return false
	}
	return !first.SourceOver || first.Erased && slices.Equal(later.Under, first.Under)
}

// dimmed is under with the translucent colour t drawn over every cell the
// glyph paints: what the frame holds there without the glyph, once a dim
// covers it.
func dimmed(g *text.Glyph, under []color.RGBA, t color.RGBA) []color.RGBA {
	out := make([]color.RGBA, len(under))
	for n, p := range g.Pixels {
		if p.Painted {
			out[n] = text.Tinted(t, under[n])
		}
	}
	return out
}

// orElse is resolved when there is one, and fallback otherwise.
func orElse(resolved, fallback []color.RGBA) []color.RGBA {
	if resolved != nil {
		return resolved
	}
	return fallback
}

// maskOf is the cells of g an overlay may draw, given how each cell fared:
// a painted cell that shows, and an unpainted cell no covered cell touches,
// so that the resampled edge of the glyph does not bleed onto the picture
// that covers it.
func maskOf(g *text.Glyph, states []uint8) []bool {
	mask := make([]bool, len(g.Pixels))
	for n := range mask {
		if g.Pixels[n].Painted {
			mask[n] = states[n] == cellShown
			continue
		}
		mask[n] = states[n] != cellCovered
		x, y := n%g.Width, n/g.Width
		for dy := -1; dy <= 1 && mask[n]; dy++ {
			for dx := -1; dx <= 1; dx++ {
				nx, ny := x+dx, y+dy
				if nx < 0 || ny < 0 || nx >= g.Width || ny >= g.Height {
					continue
				}
				if m := ny*g.Width + nx; g.Pixels[m].Painted && states[m] != cellNone && states[m] != cellShown {
					mask[n] = false
					break
				}
			}
		}
	}
	return mask
}

// resolveUnder answers what a cell holds without the glyph that painted it,
// for a cell that replaced a translucent one: the replaced cell over what lay
// beneath the draw that put the glyph, or the kept glyph on top of it, there.
// It fails when the beneath colour is not known exactly or the result is not
// opaque, since the eraser can only put back an opaque cell.
func resolveUnder(under color.RGBA, at image.Point, want color.RGBA, above *owners, below func(x, y int, want color.RGBA) (color.RGBA, bool)) (color.RGBA, bool) {
	if below == nil {
		return color.RGBA{}, false
	}
	beneath, ok := below(at.X, at.Y, want)
	if !ok {
		over, has := above.ink(at)
		if !has {
			return color.RGBA{}, false
		}
		if beneath, ok = below(at.X, at.Y, over); !ok {
			return color.RGBA{}, false
		}
	}
	r, ok := composeOver(under, beneath)
	if !ok || r.A != 255 {
		return color.RGBA{}, false
	}
	return r, true
}

// composeOver is under, premultiplied, drawn source-over beneath, when every
// channel lands on an integer.
func composeOver(under, beneath color.RGBA) (color.RGBA, bool) {
	if under.A == 0 {
		return beneath, true
	}
	if under.A == 255 {
		return under, true
	}
	inv := 255 - int(under.A)
	var out [4]uint8
	for k, pair := range [4][2]uint8{{under.R, beneath.R}, {under.G, beneath.G}, {under.B, beneath.B}, {under.A, beneath.A}} {
		add := int(pair[1]) * inv
		if add%255 != 0 {
			return color.RGBA{}, false
		}
		v := int(pair[0]) + add/255
		if v > 255 {
			v = 255
		}
		out[k] = uint8(v)
	}
	return color.RGBA{R: out[0], G: out[1], B: out[2], A: out[3]}, true
}

// clipOf is the rectangle of the frame a call can have painted.
func clipOf(call text.DrawCall, bounds image.Rectangle) image.Rectangle {
	if call.Clip.Empty() {
		return bounds
	}
	return bounds.Intersect(call.Clip)
}

// owners indexes the cells that kept glyphs paint: the ink on top of each and
// what the earliest glyph recorded there replaced, which is what the cell
// would hold without them.
type owners struct {
	area   image.Rectangle
	colour []color.RGBA
	under  []color.RGBA
	state  []uint8
	// near marks each square of nearCell pixels that holds a buried cell.
	near []bool
}

const nearCell = 16

func (o *owners) nearWide() int { return o.area.Dx()/nearCell + 1 }

// What owners knows of a cell.
const (
	ownNone uint8 = iota
	// ownKnown: under is what the glyphs there replaced.
	ownKnown
	// ownBlind: a glyph there holds no record of what it replaced.
	ownBlind
	// ownBuried: a picture covers every earlier glyph there.
	ownBuried
)

// ownerCells keeps the planes of ended owners: a window of cells is made and
// cleared for every settling otherwise.
var ownerCells sync.Pool

type ownerPlane struct {
	colour, under []color.RGBA
	state         []uint8
	near          []bool
}

// take gives o planes of n cells, none owned; a colour counts only where
// state is set.
func (o *owners) take(n int) {
	p, _ := ownerCells.Get().(*ownerPlane)
	if p == nil || cap(p.state) < n {
		p = &ownerPlane{make([]color.RGBA, n), make([]color.RGBA, n), make([]uint8, n), nil}
	}
	o.near = slices.Grow(p.near[:0], o.nearWide()*(o.area.Dy()/nearCell+1))[:o.nearWide()*(o.area.Dy()/nearCell+1)]
	clear(o.near)
	o.colour, o.under, o.state = p.colour[:n], p.under[:n], p.state[:n]
	clear(o.state)
}

// end gives the planes back.
func (o *owners) end() {
	if o.state != nil {
		ownerCells.Put(&ownerPlane{o.colour, o.under, o.state, o.near})
		*o = owners{}
	}
}

// index is p's place in the planes, -1 for a cell no kept glyph painted.
func (o *owners) index(x, y int) int {
	if o.state == nil || !image.Pt(x, y).In(o.area) {
		return -1
	}
	i := (y-o.area.Min.Y)*o.area.Dx() + x - o.area.Min.X
	if o.state[i] == ownNone {
		return -1
	}
	return i
}

// bury marks r covered for the glyphs drawn before it.
func (o *owners) bury(r image.Rectangle) {
	if r = r.Intersect(o.area); r.Empty() {
		return
	}
	if o.state == nil {
		o.take(o.area.Dx() * o.area.Dy())
	}
	near := r.Sub(o.area.Min)
	for y := near.Min.Y / nearCell; y <= (near.Max.Y-1)/nearCell; y++ {
		for x := near.Min.X / nearCell; x <= (near.Max.X-1)/nearCell; x++ {
			o.near[y*o.nearWide()+x] = true
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		from := (y-o.area.Min.Y)*o.area.Dx() + r.Min.X - o.area.Min.X
		row := o.state[from : from+r.Dx()]
		for i := range row {
			row[i] = ownBuried
		}
	}
}

// cover buries what a recorded cover hides inside r: all of it, or the opaque
// pixels of its art.
func (o *owners) cover(call text.DrawCall, r image.Rectangle) {
	r = r.Intersect(o.area)
	if call.Art == nil || r.Empty() {
		o.bury(r)
		return
	}
	from, k := call.Art.Bounds().Min, call.Times()
	solid := func(x, y int) bool {
		_, _, _, a := call.Art.At(from.X+(x-call.X)/k, from.Y+(y-call.Y)/k).RGBA()
		return a == 0xffff
	}
	if pic, ok := call.Art.(*image.RGBA); ok {
		solid = func(x, y int) bool {
			return pic.Pix[pic.PixOffset(from.X+(x-call.X)/k, from.Y+(y-call.Y)/k)+3] == 255
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		run := r.Min.X
		for x := r.Min.X; x < r.Max.X; x++ {
			if !solid(x, y) {
				o.bury(image.Rect(run, y, x, y+1))
				run = x + 1
			}
		}
		o.bury(image.Rect(run, y, r.Max.X, y+1))
	}
}

// buried reports a cover over a pixel of the k by k block at p.
func (o *owners) buried(p image.Point, k int) bool {
	for y := p.Y; y < p.Y+k; y++ {
		for x := p.X; x < p.X+k; x++ {
			if i := o.index(x, y); i >= 0 && o.state[i] == ownBuried {
				return true
			}
		}
	}
	return false
}

// touches reports a cover on a pixel of r.
func (o *owners) touches(r image.Rectangle) bool {
	if r = r.Intersect(o.area); o.state == nil || r.Empty() {
		return false
	}
	near, found := r.Sub(o.area.Min), false
	for y := near.Min.Y / nearCell; y <= (near.Max.Y-1)/nearCell; y++ {
		for x := near.Min.X / nearCell; x <= (near.Max.X-1)/nearCell; x++ {
			found = found || o.near[y*o.nearWide()+x]
		}
	}
	if !found {
		return false
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if o.buried(image.Pt(x, y), 1) {
				return true
			}
		}
	}
	return false
}

func (o *owners) has(p image.Point) bool { return o.index(p.X, p.Y) >= 0 }

// ink is the colour the topmost kept glyph painted on p.
func (o *owners) ink(p image.Point) (color.RGBA, bool) {
	i := o.index(p.X, p.Y)
	if i < 0 {
		return color.RGBA{}, false
	}
	return o.colour[i], true
}

// add records the cells a kept glyph shows on. Glyphs are added latest first,
// so the first ink recorded for a cell is the one on top, and the last record
// of what was replaced is the one beneath them all.
// shades is NativeColor of each cell that shows, or empty.
func (o *owners) add(call *text.DrawCall, shades []color.RGBA) {
	if o.state == nil {
		o.take(o.area.Dx() * o.area.Dy())
	}
	g, k, clip, wide := call.Glyph, call.Times(), clipOf(*call, o.area), o.area.Dx()
	recorded, shade := len(call.Under) == len(g.Pixels), inksOf(call)
	put := func(i, n int, ink color.RGBA) {
		if o.state[i] == ownNone {
			o.colour[i] = ink
		}
		o.state[i] = ownBlind
		if recorded {
			o.state[i], o.under[i] = ownKnown, call.Under[n]
		}
	}
	for from := 0; from < len(g.Pixels); from += g.Width {
		y := call.Y + from/g.Width*k
		row := (y-o.area.Min.Y)*wide + call.X - o.area.Min.X
		for col, px := range g.Pixels[from:min(from+g.Width, len(g.Pixels))] {
			n := from + col
			if !px.Painted || (call.Mask != nil && !call.Mask[n]) {
				continue
			}
			at := image.Pt(call.X+col*k, y)
			if !at.In(clip) {
				continue
			}
			var ink color.RGBA
			if len(shades) > 0 {
				ink = shades[n]
			} else {
				ink = shade.at(px.Level, n)
			}
			if k == 1 {
				put(row+col, n, ink)
				continue
			}
			for dy := range min(k, clip.Max.Y-y) {
				for dx := range min(k, clip.Max.X-at.X) {
					put(row+col*k+dy*wide+dx, n, ink)
				}
			}
		}
	}
}

// shows answers, for a cell a kept glyph painted, whether want under dim lay
// there before it. A glyph drawn on a transparent picture replaced what the
// picture was laid over, which only the oracle can tell.
func (o *owners) shows(cells Oracle, x, y int, dim, want color.RGBA) (v Verdict, owned bool) {
	i := o.index(x, y)
	if i < 0 {
		return Differs, false
	}
	switch o.state[i] {
	case ownBlind:
		return Unknown, true
	case ownBuried:
		return Differs, true
	}
	under := o.under[i]
	if held := text.Tinted(dim, want); under == held {
		return Matches, true
	} else if under.A != 255 {
		if cells.Below == nil {
			return Unknown, true
		}
		beneath, ok := cells.Below(x, y, o.colour[i])
		if !ok {
			return Unknown, true
		}
		if text.Tinted(under, beneath) == held {
			return Matches, true
		}
	}
	return Differs, true
}

// Erase puts back, in frame, the cells every kept glyph painted, from what
// each replaced. Where two kept glyphs overlap the earlier one's record
// wins, because it holds what was there before either.
func Erase(frame *image.RGBA, kept []text.DrawCall) {
	b := frame.Bounds()
	for n := len(kept) - 1; n >= 0; n-- {
		call := kept[n]
		g := call.Glyph
		if call.Erased || g == nil {
			continue
		}
		clip := clipOf(call, b)
		for i, p := range g.Pixels {
			if p.Painted && (call.Mask == nil || call.Mask[i]) {
				r := block(&call, i, clip)
				for y := r.Min.Y; y < r.Max.Y; y++ {
					for x := r.Min.X; x < r.Max.X; x++ {
						frame.SetRGBA(x, y, call.Under[i])
					}
				}
			}
		}
	}
}

// inks answers NativeColor of one call's cells, working each level out once
// where the level alone decides it.
type inks struct {
	call  *text.DrawCall
	level [256]color.RGBA
	known [256]bool
	cells bool
}

func inksOf(call *text.DrawCall) inks {
	return inks{call: call, cells: call.SourceOver || len(call.RasterColors) > 0}
}

func (k *inks) at(level uint8, n int) color.RGBA {
	if k.cells {
		return k.call.NativeColor(level, n)
	}
	if !k.known[level] {
		k.level[level], k.known[level] = k.call.NativeColor(level, n), true
	}
	return k.level[level]
}

// block is the frame pixels inside clip that glyph cell n of call paints:
// one pixel, or a k by k block for a glyph drawn k times its size.
func block(call *text.DrawCall, n int, clip image.Rectangle) image.Rectangle {
	k := max(1, call.Scale)
	at := image.Pt(call.X+n%call.Glyph.Width*k, call.Y+n/call.Glyph.Width*k)
	return image.Rect(at.X, at.Y, at.X+k, at.Y+k).Intersect(clip)
}
