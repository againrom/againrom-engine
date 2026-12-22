package text

import (
	"image"
	"image/color"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// DrawCall holds a glyph, its native position and ink for the output overlay.
//
// Under holds, for a rasterised draw, the destination pixel each glyph cell
// replaced, indexed like Glyph.Pixels; an unpainted or clipped cell holds the
// zero colour. It lets the overlay verify that a glyph survived into the final
// frame and put back what the glyph covered. A skip-raster draw leaves it nil.
type DrawCall struct {
	// RasterColors retains exact glyph cells after a nonlinear frame remap.
	RasterColors []color.RGBA
	Glyph        *Glyph
	X, Y         int
	Color        color.RGBA
	Under        []color.RGBA
	// Flat marks a DrawFlat call: every painted cell holds Color itself,
	// whatever its level.
	Flat bool
	// Clip is the bounds of the image the glyph was drawn into. A cell
	// outside it was never painted. The zero rectangle means no clip.
	Clip image.Rectangle
	// Mask, when set, marks the cells of the glyph the overlay may draw,
	// indexed like Glyph.Pixels: a false cell is covered by a later picture.
	// Only the overlay's own decision sets it.
	Mask []bool
	// Tint is a translucent colour, premultiplied, that a later draw laid over
	// every cell of the glyph: a disabled row's dim. The zero colour means
	// none. A composer sets it through TintSince; the overlay's decision adds
	// the tint of any draw it finds over a glyph, so on a call it kept Tint is
	// the whole of it.
	Tint color.RGBA
	// Erased marks a glyph drawn on a picture that is presented without it,
	// over content the frame does not model: a line of text on a transparent
	// picture laid over the world. There is no raster of it in the frame to
	// erase, and the cells the overlay may draw are the ones no later picture
	// covers.
	Erased bool
	// SourceOver marks a draw whose cells mix into what lay under them: with
	// Flat, Color drawn over the cell by its own alpha; without, a coverage
	// glyph's ink mixed in at the cell's level (DrawOver).
	SourceOver bool
	// Scale draws the glyph that many times its size from (X, Y), each cell
	// a Scale by Scale block of the destination: a glyph of a picture blitted
	// scaled. 0 and 1 are the glyph's own size, and a record leaves them out.
	Scale int `json:",omitempty"`
	// Art, on a cover, is the picture drawn with its corner at (X, Y): only
	// its opaque pixels cover. A cover without one covers all of Clip.
	Art image.Image `json:"-"`
}

// Times is the call's scale, 1 for a glyph at its own size.
func (c DrawCall) Times() int { return max(1, c.Scale) }

// Cell is the destination pixel at the top left of glyph cell n.
func (c DrawCall) Cell(n int) image.Point {
	k, w := c.Times(), c.Glyph.Width
	return image.Pt(c.X+n%w*k, c.Y+n/w*k)
}

// Size is the destination size the glyph covers.
func (c DrawCall) Size() image.Point {
	if c.Glyph == nil {
		return image.Point{}
	}
	return image.Pt(c.Glyph.Width, c.Glyph.Height).Mul(c.Times())
}

// CellColor is the colour the call paints on a cell of the given level.
func (c DrawCall) CellColor(level uint8) color.RGBA {
	if c.Flat {
		return c.Color
	}
	return Shade(c.Color, level)
}

// ShownColor is the colour a cell of the given level holds in the frame: the
// colour the call painted, under the call's tint.
func (c DrawCall) ShownColor(level uint8) color.RGBA {
	return Tinted(c.Tint, c.CellColor(level))
}

func (c DrawCall) NativeColor(level uint8, cell int) color.RGBA {
	if cell >= 0 && cell < len(c.RasterColors) {
		return Tinted(c.Tint, c.RasterColors[cell])
	}
	ink := c.CellColor(level)
	if c.SourceOver && cell >= 0 && cell < len(c.Under) {
		if c.Flat {
			ink = Tinted(ink, c.Under[cell])
		} else {
			ink = Mix(c.Under[cell], c.Color, level)
		}
	}
	return Tinted(c.Tint, ink)
}

func DrawGlyphOver(dst *image.RGBA, g *Glyph, x, y int, c color.RGBA) {
	if dst == nil || g == nil || g.Width <= 0 {
		return
	}
	auditGlyph(g, capturing)
	if capturing {
		captured = append(captured, DrawCall{Glyph: g, X: x, Y: y, Color: c,
			Under: recordUnder(dst, g, x, y), Clip: dst.Bounds(), Flat: true, SourceOver: true})
		if skipRaster {
			return
		}
	}
	for n, p := range g.Pixels {
		at := image.Pt(x+n%g.Width, y+n/g.Width)
		if p.Painted && at.In(dst.Bounds()) {
			dst.SetRGBA(at.X, at.Y, Tinted(c, dst.RGBAAt(at.X, at.Y)))
		}
	}
}

// Cover records that an opaque picture was drawn over r of dst: a call with no
// glyph whose Clip is the covered rectangle. It moves with the glyphs recorded
// around it, so what it covers is every glyph recorded before it. It does
// nothing outside a capture window.
func Cover(dst *image.RGBA, r image.Rectangle, art image.Image, at image.Point) {
	if r = r.Intersect(dst.Bounds()); capturing && !r.Empty() {
		captured = append(captured, DrawCall{X: at.X, Y: at.Y, Clip: r, Art: art})
	}
}

// Covers reports a call Cover recorded.
func (c DrawCall) Covers() bool { return c.Glyph == nil && !c.Clip.Empty() }

// Glyphs counts the calls that are glyphs, not covers.
func Glyphs(calls []DrawCall) int {
	n := 0
	for i := range calls {
		if !calls[i].Covers() {
			n++
		}
	}
	return n
}

// MarkErased flags every call in calls as Erased and answers calls.
func MarkErased(calls []DrawCall) []DrawCall {
	for i := range calls {
		calls[i].Erased = true
	}
	return calls
}

// Tinted is c with the translucent colour t drawn over it, both
// premultiplied, by the source-over arithmetic of image/draw's solid fill.
func Tinted(t, c color.RGBA) color.RGBA {
	if t == (color.RGBA{}) {
		return c
	}
	const m = 1<<16 - 1
	a := (m - uint32(t.A)*0x101) * 0x101
	over := func(d, s uint8) uint8 { return uint8((uint32(d)*a/m + uint32(s)*0x101) >> 8) }
	return color.RGBA{R: over(c.R, t.R), G: over(c.G, t.G), B: over(c.B, t.B), A: over(c.A, t.A)}
}

// TintSince records that the translucent colour c was drawn over within, after
// the glyphs captured since start. Every such glyph whose painted cells all lie
// in within takes it as a tint; the others are left as they are. It does
// nothing outside a capture window.
func TintSince(start int, within image.Rectangle, c color.RGBA) {
	if !capturing || c.A == 0 || c.A == 255 {
		return
	}
	for i := max(start, 0); i < len(captured); i++ {
		call := &captured[i]
		g := call.Glyph
		if g == nil || g.Width <= 0 {
			continue
		}
		inside := true
		for n, p := range g.Pixels {
			if !p.Painted {
				continue
			}
			at := call.Cell(n)
			if !call.Clip.Empty() && !at.In(call.Clip) {
				continue
			}
			if !at.In(within) {
				inside = false
				break
			}
		}
		if inside {
			call.Tint = Tinted(c, call.Tint)
		}
	}
}

// Underlay lays what every glyph captured since start recorded as lying under
// it over what backdrop holds at the same cells. A composer that paints its
// text on a transparent layer and lays the layer over its background
// afterwards calls it before the layer goes down: the glyph then sits on the
// background, and the recorded cell is the one to put back, not the empty cell
// of the layer. A face over its own shadow keeps the shadow beneath it. It
// does nothing outside a capture window.
func Underlay(start int, backdrop *image.RGBA) {
	if !capturing || backdrop == nil {
		return
	}
	b := backdrop.Bounds()
	for i := max(start, 0); i < len(captured); i++ {
		call := &captured[i]
		g := call.Glyph
		if g == nil || g.Width <= 0 || len(call.Under) != len(g.Pixels) {
			continue
		}
		for n, p := range g.Pixels {
			if !p.Painted {
				continue
			}
			if at := call.Cell(n); at.In(b) {
				call.Under[n] = Tinted(call.Under[n], backdrop.RGBAAt(at.X, at.Y))
			}
		}
	}
}

var (
	capturing  bool
	skipRaster bool
	captured   []DrawCall
)

// ResetCapture clears every previously captured glyph and turns capture off.
// The presentation layer calls it once at the start of a frame it means to
// smooth; SetCapture/StopCapture then toggle recording within that frame
// without losing an earlier window's own captured glyphs, which is what lets
// two separately composed sub-pictures in the same frame each open and close
// their own capture window and still land in one ordered list.
func ResetCapture() {
	capturing = false
	skipRaster = false
	captured = captured[:0]
}

// SetCapture starts recording every following Draw call into Captured, tree-
// wide, until StopCapture. skip additionally suppresses the raster itself:
// Draw records the call and paints nothing, which is what lets a composer's
// own background render come back with every glyph pixel removed and
// nothing else changed, at zero call-site cost — the round-1/round-2
// prototype's own recorder/skip-raster hook, made permanent.
//
// It is a package-level switch and not a parameter Draw takes, which is what
// keeps every production call site unedited; the presentation layer is the
// only caller, and every call site not standing inside a capture window
// (nothing does, by default) draws exactly as it always has.
func SetCapture(skip bool) {
	capturing = true
	skipRaster = skip
}

// StopCapture ends capture and restores Draw's ordinary behaviour: paint
// every pixel, record nothing. It is safe to call when capture is already
// off, and it does not clear Captured — ResetCapture does that, once, at the
// start of the frame.
func StopCapture() {
	capturing = false
	skipRaster = false
}

// Captured is every glyph Draw has recorded since the last ResetCapture, in
// call order.
func Captured() []DrawCall { return glyphs(captured) }

// Stream is Captured with the covers among the glyphs, for a settling; the
// indexes CapturedLen answers are its own.
func Stream() []DrawCall { return captured }

// glyphs is calls without its covers.
func glyphs(calls []DrawCall) []DrawCall {
	if !slices.ContainsFunc(calls, DrawCall.Covers) {
		return calls
	}
	return slices.DeleteFunc(slices.Clone(calls), DrawCall.Covers)
}

// CapturedLen is len(Captured()), read before composing a detached
// sub-picture so its own glyphs can be found again after it returns.
func CapturedLen() int { return len(captured) }

// ShiftCaptured adds (dx, dy) to every captured entry at index start or
// later. A caller that composes a picture on its own small canvas and pastes
// it onto a destination at a computed offset — the tavern/school dialogue
// modal, the wide detached dialogue, a hover tooltip, the mission character
// panel — records start := CapturedLen() before composing the picture, then
// calls this once with the SAME offset it already computes to paste the
// picture's own pixels, so the captured glyphs land in the destination's own
// coordinate space exactly where the pasted pixels do.
func ShiftCaptured(start, dx, dy int) {
	if start < 0 {
		start = 0
	}
	for i := start; i < len(captured); i++ {
		captured[i].X += dx
		captured[i].Y += dy
		captured[i].Clip = captured[i].Clip.Add(image.Pt(dx, dy))
	}
}

// ScaleCaptured moves the calls recorded since start from a picture onto
// the frame it is blitted to, k times its size with its corner at at: each
// call's place and clip scale by k and shift by at, its clip cut to within,
// and its glyph draws k times its size. A call left no cell inside within is
// dropped.
func ScaleCaptured(start int, at image.Point, k int, within image.Rectangle) {
	kept := max(start, 0)
	for i := kept; i < len(captured); i++ {
		c := captured[i]
		size := c.Size().Mul(k)
		c.X, c.Y = at.X+c.X*k, at.Y+c.Y*k
		clip := image.Rect(c.X, c.Y, c.X+size.X, c.Y+size.Y)
		if !c.Clip.Empty() {
			clip = image.Rect(c.Clip.Min.X*k, c.Clip.Min.Y*k, c.Clip.Max.X*k, c.Clip.Max.Y*k).Add(at)
		}
		c.Clip, c.Scale = clip.Intersect(within), k*c.Times()
		if !c.Clip.Empty() {
			captured[kept] = c
			kept++
		}
	}
	captured = captured[:kept]
}

// Capturing reports whether a capture window is open.
func Capturing() bool { return capturing }

// Record runs draw inside its own rasterising capture window and returns the
// glyphs it placed, restoring the caller's window afterwards. A composer whose
// picture outlives the frame keeps these beside the picture and hands them to
// Append each frame the picture is presented, so its text is smoothed on
// every frame, not only the one that drew it.
func Record(draw func()) []DrawCall { return glyphs(RecordStream(draw)) }

// RecordStream is Record with the covers among the glyphs.
func RecordStream(draw func()) []DrawCall {
	wasCapturing, wasSkip, outer := capturing, skipRaster, captured
	captured = nil
	capturing, skipRaster = true, false
	draw()
	own := captured
	captured, capturing, skipRaster = outer, wasCapturing, wasSkip
	return own
}

// Append adds calls to the open capture window, shifted by (dx, dy). It does
// nothing when no window is open.
func Append(calls []DrawCall, dx, dy int) {
	if !capturing {
		return
	}
	for _, c := range calls {
		c.X += dx
		c.Y += dy
		c.Clip = c.Clip.Add(image.Pt(dx, dy))
		captured = append(captured, c)
	}
}

// cellBlock is what is left of the block cells cuts its slices from.
var cellBlock []color.RGBA

// cells is a zeroed slice of n colours of its own, cut from a larger block: a
// frame records thousands of glyphs.
func cells(n int) []color.RGBA {
	const block = 1 << 14
	if n > block/8 {
		return make([]color.RGBA, n)
	}
	if n > len(cellBlock) {
		cellBlock = make([]color.RGBA, block)
	}
	c := cellBlock[:n:n]
	cellBlock = cellBlock[n:]
	return c
}

// recordUnder snapshots the destination cells g will replace at (x, y).
func recordUnder(dst *image.RGBA, g *Glyph, x, y int) []color.RGBA {
	under := cells(len(g.Pixels))
	if g.Width <= 0 {
		return under
	}
	b := dst.Rect
	for row := 0; row*g.Width < len(g.Pixels); row++ {
		at := y + row
		if at < b.Min.Y || at >= b.Max.Y {
			continue
		}
		first := row * g.Width
		for i, p := range g.Pixels[first:min(first+g.Width, len(g.Pixels))] {
			if px := x + i; p.Painted && px >= b.Min.X && px < b.Max.X {
				o := dst.PixOffset(px, at)
				s := dst.Pix[o : o+4 : o+4]
				under[first+i] = color.RGBA{R: s[0], G: s[1], B: s[2], A: s[3]}
			}
		}
	}
	return under
}

// Audit is what StartAudit counts: every glyph Draw or DrawFlat painted at
// least one cell of, by whether a capture window recorded it. A test reads it
// to find a route that paints text no window sees.
type Audit struct {
	// Captured counts glyphs a capture window recorded.
	Captured int
	// Uncaptured counts glyphs painted with no window recording them, and
	// Sites names the two innermost callers outside this package of each.
	Uncaptured int
	Sites      map[string]int
}

var audit *Audit

// StartAudit begins counting from zero. It costs one nil test per glyph while
// off and is meant for tests and diagnostics.
func StartAudit() { audit = &Audit{Sites: map[string]int{}} }

// StopAudit ends counting and answers what it counted since StartAudit; it is
// the zero Audit when none was started.
func StopAudit() Audit {
	a := audit
	audit = nil
	if a == nil {
		return Audit{}
	}
	return *a
}

// inked reports whether g paints at least one cell.
func (g *Glyph) inked() bool {
	for _, p := range g.Pixels {
		if p.Painted {
			return true
		}
	}
	return false
}

// auditGlyph counts one placed glyph, recorded or not.
func auditGlyph(g *Glyph, recorded bool) {
	if audit == nil || !g.inked() {
		return
	}
	if recorded {
		audit.Captured++
		return
	}
	audit.Uncaptured++
	audit.Sites[callerSites()]++
}

// callerSites names the two innermost frames outside this package as
// "function:line <- function:line".
func callerSites() string {
	var pcs [16]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs[:])])
	var route []string
	for len(route) < 2 {
		fr, more := frames.Next()
		if fr.Function != "" && !strings.Contains(fr.Function, "pkg/render/text.") {
			route = append(route, fr.Function[strings.LastIndex(fr.Function, "/")+1:]+":"+strconv.Itoa(fr.Line))
		}
		if !more {
			break
		}
	}
	return strings.Join(route, " <- ")
}
