package ui

import (
	"image"
	"image/color"
	"image/draw"
	"iter"
	"slices"
	"unicode/utf8"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/terrain"
)

type mapLabelSource uint8

const (
	labelTrigger mapLabelSource = 1 << iota
	labelRecord
	labelGroup
	labelHeight
	labelHeightGesture
	labelResize
)

type labelPopup uint8

const (
	labelPopupNone labelPopup = iota
	labelPopupOmit
	labelPopupLeft
)

type labelEdge uint8

const (
	labelInside labelEdge = iota
	labelClip
	labelUnbounded
)

type mapLabel struct {
	source          mapLabelSource
	index           int
	anchor, offset  image.Point
	above, centered bool
	text            string
	padding         image.Point
	ink, border     color.RGBA
	popup           labelPopup
	edge            labelEdge
	collides        mapLabelSource
	moveDown        bool
	stopAtBottom    bool
	maxTextWidth    int
	layer           int
	rect            image.Rectangle
}

// labelsKey names all the map's labels are placed from. state is the digest
// of the windows' rectangles and the marked group.
type labelsKey struct {
	generation uint64
	viewer     *Viewer
	proj       *terrain.Projection
	mode       Mode
	x, y, zoom float64
	view       image.Point
	place      frame.Placement
	area       image.Rectangle
	font       *editorFace
	encoder    int
	smooth     bool
	shows      editorView
	catalog    bool
	trigger    int
	dragged    int // 1 + the record a drag moved to cell, 0 for none
	cell       image.Point
	gesture    bool
	at         image.Point
	target     int
	resize     bool
	size       image.Point
	state      uint64
}

// labelsKeep is the map's labels as placed last: in dependency order, in the
// order they paint, and of those the ones on the map and the ones the chrome
// draws. gen changes with every placing.
type labelsKeep struct {
	key                            labelsKey
	held                           bool
	gen                            uint64
	placed, painted, onMap, chrome []mapLabel
	near                           labelGrid
}

// labelsOf is the map's labels, placed again only when something they are
// placed from changed.
func (e *MapEditor) labelsOf() *labelsKeep {
	k := &e.labels
	popups := e.popupRects()
	key := e.labelsNow(popups)
	if k.held && k.key == key {
		return k
	}
	k.key, k.held = key, true
	k.gen++
	k.placed = e.mapLabels(popups)
	k.painted = slices.Clone(k.placed)
	slices.SortStableFunc(k.painted, func(a, b mapLabel) int { return a.layer - b.layer })
	k.onMap, k.chrome = nil, nil
	for _, l := range k.painted {
		if labelOnMap(l, key.area) {
			k.onMap = append(k.onMap, l)
		} else {
			k.chrome = append(k.chrome, l)
		}
	}
	return k
}

func (e *MapEditor) labelsNow(popups []image.Rectangle) labelsKey {
	key := labelsKey{generation: e.docGeneration(), area: e.mapArea(), font: e.bodyFont(), encoder: e.hostTextSets,
		smooth: e.textSmoothingEnabled, shows: e.view, catalog: e.catalog, trigger: e.selectedTrigger()}
	if e.doc != nil {
		v := e.doc.Viewer
		key.viewer, key.proj, key.mode, key.place = v, v.proj, v.Mode(), v.place
		key.x, key.y, key.zoom, key.view = v.cam.X, v.cam.Y, v.cam.Zoom, image.Pt(v.cam.ViewW, v.cam.ViewH)
	}
	if d := e.recordDrag; d != nil && d.moved {
		key.dragged, key.cell = d.record+1, d.cell
	}
	if g := e.brush.set; g != nil && e.brush.down {
		key.gesture, key.at, key.target = true, g.pointer, g.target
	}
	if d := e.mapResizeDrag; d != nil {
		key.resize, key.size = true, image.Pt(d.width, d.height)
	}
	var d chromeDigest
	key.state = d.sum(popups, e.groupSel)
	return key
}

// labelGrid finds the placed labels near a rectangle: their indices by the
// squares of the map area they lie on. A label past the area's edge stands in
// the edge's squares.
type labelGrid struct {
	area    image.Rectangle
	cols    int
	rows    int
	squares [][]int32
}

const labelSquareW, labelSquareH = 64, 32

func (g *labelGrid) reset(area image.Rectangle) {
	g.area, g.cols, g.rows = area, max(1, area.Dx()/labelSquareW+1), max(1, area.Dy()/labelSquareH+1)
	if n := g.cols * g.rows; cap(g.squares) < n {
		g.squares = make([][]int32, n)
	} else {
		g.squares = g.squares[:n]
	}
	for i := range g.squares {
		g.squares[i] = g.squares[i][:0]
	}
}

// span is the squares r lies on, its last column and row included.
func (g *labelGrid) span(r image.Rectangle) (x0, y0, x1, y1 int) {
	at := func(v, side, n int) int { return max(0, min(n-1, v/side)) }
	r = r.Sub(g.area.Min)
	return at(r.Min.X, labelSquareW, g.cols), at(r.Min.Y, labelSquareH, g.rows),
		at(r.Max.X, labelSquareW, g.cols), at(r.Max.Y, labelSquareH, g.rows)
}

func (g *labelGrid) add(i int, r image.Rectangle) {
	x0, y0, x1, y1 := g.span(r)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			g.squares[y*g.cols+x] = append(g.squares[y*g.cols+x], int32(i))
		}
	}
}

// near yields the labels added in the squares r reaches, some more than once.
func (g *labelGrid) near(r image.Rectangle) iter.Seq[int32] {
	return func(yield func(int32) bool) {
		x0, y0, x1, y1 := g.span(r)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				for _, i := range g.squares[y*g.cols+x] {
					if !yield(i) {
						return
					}
				}
			}
		}
	}
}

// mapLabels places source rows in dependency order. Painting uses each
// row's layer instead: heights, records, triggers, then group badges.
func (e *MapEditor) mapLabels(popups []image.Rectangle) []mapLabel {
	if e.modMode() {
		return nil
	}
	rows := e.triggerLabelRows()
	rows = append(rows, e.markerLabelRows()...)
	rows = append(rows, e.groupLabelRows()...)
	rows = append(rows, e.heightLabelRows()...)
	rows = append(rows, e.resizeLabelRows()...)
	if len(rows) == 0 {
		return nil
	}
	f, area := e.bodyFont(), e.mapArea()
	grid := &e.labels.near
	grid.reset(area)
	out := make([]mapLabel, 0, len(rows))
	taken := func(r image.Rectangle, sources mapLabelSource) bool {
		for i := range grid.near(r) {
			if sources&out[i].source != 0 && r.Overlaps(out[i].rect) {
				return true
			}
		}
		return false
	}
	for _, l := range rows {
		if l.maxTextWidth > 0 {
			l.text = editorClip(f, l.text, l.maxTextWidth)
		}
		w, h := 2*l.padding.X, fontHeight(f, 15)+2*l.padding.Y
		if f != nil {
			w += f.Advance(l.text)
		}
		at := l.anchor.Add(l.offset)
		if l.above {
			at.Y -= h
		}
		if l.centered {
			at.X -= w / 2
		}
		r := image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
		if l.popup == labelPopupLeft {
			for _, p := range popups {
				if p.Overlaps(r) && r.Min.X < p.Min.X {
					r = r.Sub(image.Pt(r.Max.X-p.Min.X, 0))
				}
			}
		}
		collision := false
		for (!l.stopAtBottom || r.Min.Y < area.Max.Y) && taken(r, l.collides) {
			if !l.moveDown {
				collision = true
				break
			}
			r = r.Add(image.Pt(0, h))
		}
		covered := false
		if l.popup != labelPopupNone {
			for _, p := range popups {
				covered = covered || p.Overlaps(r)
			}
		}
		if collision || covered || l.edge == labelInside && !r.In(area) || l.edge == labelClip && !r.Overlaps(area) {
			continue
		}
		l.rect = r
		grid.add(len(out), r)
		out = append(out, l)
	}
	return out
}

func (e *MapEditor) labelsPlaced() []mapLabel { return e.labelsOf().placed }

func (e *MapEditor) mapLabelsOf(source mapLabelSource) []mapLabel {
	var out []mapLabel
	for _, l := range e.labelsPlaced() {
		if l.source == source {
			out = append(out, l)
		}
	}
	return out
}

// mapLabelRows are the map's labels in the order they paint: by layer.
func (e *MapEditor) mapLabelRows() []mapLabel { return e.labelsOf().painted }

func (e *MapEditor) drawMapLabels(pic *image.RGBA) {
	e.drawMapLabelsOf(pic, e.mapLabelRows())
}

// drawMapLabelsOf paints the map's labels rows, as mapLabelRows ordered them.
func (e *MapEditor) drawMapLabelsOf(pic *image.RGBA, labels []mapLabel) {
	for _, l := range labels {
		drawMapLabel(pic, e.bodyFont(), l, e.labelClipOf(l))
	}
}

// labelClipOf is the part of placed label l that shows.
func (e *MapEditor) labelClipOf(l mapLabel) image.Rectangle {
	if l.edge == labelClip {
		return l.rect.Intersect(e.mapArea())
	}
	return l.rect
}

// drawMapLabel paints label l at its rectangle, cut to clip.
func drawMapLabel(pic *image.RGBA, f *editorFace, l mapLabel, clip image.Rectangle) {
	draw.Draw(pic, clip, image.NewUniform(editorInk), image.Point{}, draw.Src)
	if l.border.A != 0 {
		drawFrame(pic, panelFrame(l.rect, editorInk, l.border))
	}
	if f == nil {
		return
	}
	x, y := l.rect.Min.X+l.padding.X, l.rect.Min.Y+l.padding.Y
	label := l.text
	if l.edge == labelClip {
		if y < clip.Min.Y || y+f.Height() > clip.Max.Y {
			return
		}
		for len(label) > 0 && x < clip.Min.X {
			_, n := utf8.DecodeRuneInString(label)
			x += f.Advance(label[:n])
			label = label[n:]
		}
		label = editorClip(f, label, clip.Max.X-x)
	}
	f.Draw(pic.SubImage(clip).(*image.RGBA), label, x, y, l.ink)
}
