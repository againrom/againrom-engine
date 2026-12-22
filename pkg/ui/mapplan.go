package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/camera"
)

// cellPlan is the kept map's cells in world pixels, as drawTiles draws them
// at the world's origin and zoom 1, four vertices a cell, each cell planned
// when a frame first shows it: a camera move only transforms corners. key is
// the digest it was planned under, gen the sheet its texels stand in.
type cellPlan struct {
	key     uint64
	gen     int
	batch   *tileBatch
	quads   []ebiten.Vertex
	have    []bool
	planned int
	missing []image.Point
	at      int
	failed  bool // a cell the sheet cannot hold: the cells are drawn unplanned
}

// DrawTriangles plans the cell at p.at.
func (p *cellPlan) DrawTriangles(vertices []ebiten.Vertex, _ []uint16, img *ebiten.Image, options *ebiten.DrawTrianglesOptions) {
	shift, ok := image.Point{}, p.batch.plainNearest(options) && len(vertices) == 4
	if ok {
		shift, ok = p.batch.slot(img)
	}
	if !ok {
		p.failed = true
		return
	}
	p.have[p.at] = true
	p.planned++
	for i, w := range vertices {
		w.SrcX += float32(shift.X)
		w.SrcY += float32(shift.Y)
		w.ColorR *= w.ColorA
		w.ColorG *= w.ColorA
		w.ColorB *= w.ColorA
		p.quads[4*p.at+i] = w
	}
}

// unitCamera is the viewer's camera at zoom 1 showing the world rectangle r.
func (v *Viewer) unitCamera(r image.Rectangle) camera.Camera {
	c := *v.cam
	c.Zoom, c.X, c.Y, c.ViewW, c.ViewH = 1, float64(r.Min.X), float64(r.Min.Y), r.Dx(), r.Dy()
	return c
}

// gatherCells gathers the shown cells from the plan, in drawTerrainCells'
// order; false when they cannot be planned.
func (v *Viewer) gatherCells() bool {
	k := &v.mapKeep
	p, b := &k.cells, &k.tiles
	if _, bounded := v.renderCellRect(); bounded {
		return false // the drawn margin follows the camera
	}
	b.ready()
	if n := v.grid.Width * v.grid.Height; p.key != k.cellsKey || p.gen != b.gen || len(p.have) != n {
		if len(p.have) != n {
			p.have, p.quads = make([]bool, n), make([]ebiten.Vertex, 4*n)
		}
		clear(p.have)
		p.key, p.gen, p.batch, p.planned, p.failed = k.cellsKey, b.gen, b, 0, false
	}
	if p.failed {
		return false
	}
	p.missing = p.missing[:0]
	if p.planned < len(p.have) {
		v.forEachDrawnTile(func(tx, ty int) {
			if !p.have[ty*v.grid.Width+tx] {
				p.missing = append(p.missing, image.Pt(tx, ty))
			}
		})
	}
	if len(p.missing) > 0 {
		v.underCamera(v.unitCamera(image.Rectangle{}), func() {
			v.drawTiles(p, v.Mode() == ModeDisplaced, func(fn func(tx, ty int)) {
				for _, c := range p.missing {
					p.at = c.Y*v.grid.Width + c.X
					fn(c.X, c.Y)
				}
			}, 1)
		})
		p.failed = p.failed || p.gen != b.gen
		if p.failed {
			return false
		}
	}
	cam := *v.cam
	v.forEachDrawnTile(func(tx, ty int) {
		at := 4 * (ty*v.grid.Width + tx)
		n := len(b.verts)
		b.verts = append(b.verts, p.quads[at:at+4]...)
		for i := n; i < n+4; i++ {
			w := &b.verts[i]
			x, y := cam.WorldToScreen(float64(w.DstX), float64(w.DstY))
			w.DstX, w.DstY = float32(x), float32(y)
		}
	})
	b.corners(len(b.verts)/4, cellSplit)
	return true
}

// artPlan is the kept map's art in world pixels: drawArt's own draws, in its
// order, under a camera at zoom 1 over the world rectangle scope. It is the
// target drawArt draws the plan into. A camera move inside scope transforms
// and culls the draws and plans none again. ground is where the terrain
// leaves no pixel empty.
type artPlan struct {
	key    uint64
	gen    int
	batch  *tileBatch
	scope  image.Rectangle
	ground image.Rectangle
	cast   image.Rectangle // the world rectangle of the shadow being drawn
	quads  []artQuad
	failed bool // a draw no quad can stand for: the art is drawn unplanned
}

// artQuad is one picture of the art: its place in the sheet, its matrix at
// zoom 1 without its world place x, y, and the world rectangle it is culled
// on.
type artQuad struct {
	src   image.Rectangle
	geo   ebiten.GeoM
	x, y  float64
	cull  screenRect
	ink   [4]float32
	blend ebiten.Blend
}

// DrawImage plans one picture. A shadow keeps the canvas's alpha, which a
// picture's blend does too where the canvas is opaque: over the ground a
// shadow is black ink among the pictures and breaks no draw.
func (p *artPlan) DrawImage(img *ebiten.Image, o *ebiten.DrawImageOptions) {
	cast := p.cast
	p.cast = image.Rectangle{}
	shift, ok := p.batch.slot(img)
	if !ok || o.Filter != ebiten.FilterNearest || o.CompositeMode != 0 || !plainColorM(&o.ColorM) ||
		o.Blend != (ebiten.Blend{}) && (o.Blend != shadowBlend || cast.Empty()) {
		p.failed = true
		return
	}
	size := img.Bounds().Size()
	q := artQuad{src: img.Bounds().Add(shift), geo: o.GeoM, blend: o.Blend,
		ink: [4]float32{o.ColorScale.R(), o.ColorScale.G(), o.ColorScale.B(), o.ColorScale.A()}}
	x, y := o.GeoM.Element(0, 2), o.GeoM.Element(1, 2)
	q.geo.Translate(-x, -y)
	q.x, q.y = x+float64(p.scope.Min.X), y+float64(p.scope.Min.Y)
	q.cull = screenRect{X: q.x, Y: q.y, W: float64(size.X), H: float64(size.Y)}
	if o.GeoM.Element(0, 0) < 0 {
		q.cull.X -= q.cull.W
	}
	if o.Blend == shadowBlend {
		q.cull = screenRect{X: float64(cast.Min.X), Y: float64(cast.Min.Y), W: float64(cast.Dx()), H: float64(cast.Dy())}
		if p.ground.Union(cast) == p.ground {
			q.ink, q.blend = [4]float32{3: q.ink[3]}, ebiten.Blend{}
		}
	}
	p.quads = append(p.quads, q)
}

// plainColorM reports a colour matrix that changes no colour.
func plainColorM(m *ebiten.ColorM) bool {
	for i := range 4 {
		for j := range 5 {
			if e := m.Element(i, j); i == j && e != 1 || i != j && e != 0 {
				return false
			}
		}
	}
	return true
}

// artScopeMargin is how far past the ground, in world pixels, the whole map's
// art reaches; groundInset how far inside it a shadow's rounding stays.
const (
	artScopeMargin = 4096
	groundInset    = 8
)

// groundRect is a world rectangle the cells cover whole: the map's columns
// from the lowest point of its top edge to the highest of its bottom edge.
func (v *Viewer) groundRect() image.Rectangle {
	s, w, h := v.cellSpace(), v.grid.Width, v.grid.Height
	right, bottom := s.corner(w, h)
	r := image.Rect(0, 0, int(right), int(bottom))
	for c := 0; c <= w; c++ {
		_, top := s.corner(c, 0)
		_, bottom := s.corner(c, h)
		r.Min.Y, r.Max.Y = max(r.Min.Y, int(top)), min(r.Max.Y, int(bottom))
	}
	return r
}

// planArt plans the art that meets the world rectangle scope.
func (v *Viewer) planArt(scope image.Rectangle) {
	k := &v.mapKeep
	p, b := &k.art, &k.tiles
	v.artPlans++
	// A sheet that fills up under the plan is cleared; the second try has it
	// to itself.
	for try := 0; try < 2; try++ {
		*p = artPlan{key: k.artKey, gen: b.gen, batch: b, scope: scope, ground: v.groundRect().Inset(groundInset), quads: p.quads[:0]}
		v.underCamera(v.unitCamera(scope), func() { v.drawArt(p) })
		if p.gen == b.gen {
			return
		}
	}
	p.gen, p.failed = b.gen, true
}

// gatherArt draws drawArt's art onto dst from the plan; false when the art
// cannot be planned. New art is planned for the view alone, and for the
// whole map once the camera leaves that view.
func (v *Viewer) gatherArt(dst *ebiten.Image) bool {
	k := &v.mapKeep
	p, b := &k.art, &k.tiles
	if len(v.spellBolts) != 0 || v.sackHighlight {
		return false
	}
	b.gather(dst)
	b.ready()
	x0, y0 := v.cam.ScreenToWorld(0, 0)
	x1, y1 := v.cam.ScreenToWorld(float64(v.cam.ViewW), float64(v.cam.ViewH))
	view := image.Rect(int(x0)-2, int(y0)-2, int(x1)+2, int(y1)+2)
	if p.key != k.artKey || p.gen != b.gen {
		v.planArt(view)
	} else if !p.failed && p.scope.Union(view) != p.scope {
		v.planArt(view.Union(v.groundRect()).Inset(-artScopeMargin))
	}
	if p.failed {
		return false
	}
	for i := range p.quads {
		p.quads[i].gather(b, v.cam)
	}
	b.flush()
	return true
}

// gather gathers q as cam shows it, when it meets the view.
func (q *artQuad) gather(b *tileBatch, cam *camera.Camera) {
	x, y := cam.WorldToScreen(q.cull.X, q.cull.Y)
	if !spriteVisible(screenRect{X: x, Y: y, W: q.cull.W * cam.Zoom, H: q.cull.H * cam.Zoom}, cam) {
		return
	}
	g := q.geo
	g.Scale(cam.Zoom, cam.Zoom)
	g.Translate(cam.WorldToScreen(q.x, q.y))
	b.picture(q.src, &g, q.ink, q.blend)
}
