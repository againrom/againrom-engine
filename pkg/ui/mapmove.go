package ui

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/render/camera"
)

// keptView is what the kept pictures of the map show: the digest of the
// cells, the art, the marks and the camera without its place, and that place.
type keptView struct {
	key  uint64
	x, y float64
	lit  uint64 // the unit the pointer lights (litUnit)
}

func (v *Viewer) keptView() keptView {
	k, cam := &v.mapKeep, *v.cam
	cam.X, cam.Y = 0, 0
	var d chromeDigest
	return keptView{d.sum(k.cellsKey, k.artKey, k.overKey, k.over != nil, cam), v.cam.X, v.cam.Y, k.lit}
}

// bandMargin is how far past a band, in screen pixels, what it draws is
// gathered: a mark's stroke reaches past its cell.
const bandMargin = 3

// bandCamera is the camera over the part of the view being drawn: the
// viewer's own, or one over the band and its margin.
func (v *Viewer) bandCamera() camera.Camera {
	cam, r := *v.cam, v.mapKeep.band
	if r.Empty() {
		return cam
	}
	r = r.Inset(-bandMargin).Intersect(image.Rect(0, 0, cam.ViewW, cam.ViewH))
	cam.X, cam.Y = cam.ScreenToWorld(float64(r.Min.X), float64(r.Min.Y))
	cam.ViewW, cam.ViewH = r.Dx(), r.Dy()
	return cam
}

// moveKept draws the map onto dst when only the camera's place changed, by
// whole screen pixels, or the unit the pointer lights: the kept pictures are
// moved and only the strips the move uncovers and that unit are drawn. false
// when something else changed, the move is not whole or uncovers over half
// of the view.
func (v *Viewer) moveKept(dst *ebiten.Image, layerKey, markedKey uint64) bool {
	k, now, view := &v.mapKeep, v.keptView(), image.Rect(0, 0, v.cam.ViewW, v.cam.ViewH)
	if _, bounded := v.renderCellRect(); bounded || k.shown.key != now.key || dst.Bounds() != view {
		return false
	}
	zoom := v.cam.DrawnZoom()
	fx, fy := (k.shown.x-now.x)*zoom, (k.shown.y-now.y)*zoom
	by := image.Pt(int(math.Round(fx)), int(math.Round(fy)))
	if math.Abs(fx-float64(by.X)) > 1e-6 || math.Abs(fy-float64(by.Y)) > 1e-6 {
		return false
	}
	stay := view.Add(by).Intersect(view)
	if 2*stay.Dx()*stay.Dy() < view.Dx()*view.Dy() {
		return false
	}
	var bands []image.Rectangle
	for _, r := range [...]image.Rectangle{
		{Min: view.Min, Max: image.Pt(view.Max.X, stay.Min.Y)},
		{Min: image.Pt(view.Min.X, stay.Max.Y), Max: view.Max},
		{Min: image.Pt(view.Min.X, stay.Min.Y), Max: image.Pt(stay.Min.X, stay.Max.Y)},
		{Min: image.Pt(stay.Max.X, stay.Min.Y), Max: image.Pt(view.Max.X, stay.Max.Y)},
	} {
		if !r.Empty() {
			bands = append(bands, r)
		}
	}
	moved, art := by != image.Point{}, bands
	if k.shown.lit != now.lit {
		if k.art.key != k.artKey || k.art.gen != k.tiles.gen || k.art.failed {
			return false
		}
		for _, id := range [...]uint64{k.shown.lit, now.lit} {
			if r := k.art.bodyRect(id, v.cam).Intersect(view); !r.Empty() {
				art = append(art, r)
			}
		}
	}
	defer func() { k.band = image.Rectangle{} }()
	// move renews p under key: under is the picture below, whose strips draw
	// adds to.
	move := func(p, under *keptPicture, key uint64, bands []image.Rectangle, draw func(strip *ebiten.Image) bool) bool {
		spare := ensureLayerImage(&k.spare, view.Size())
		if spare == nil || p.img == nil || p.img.Bounds() != view {
			return false
		}
		spare.Clear()
		var o ebiten.DrawImageOptions
		o.GeoM.Translate(float64(by.X), float64(by.Y))
		spare.DrawImage(p.img, &o)
		for _, k.band = range bands {
			strip := spare.SubImage(k.band).(*ebiten.Image)
			strip.Clear()
			if under != nil {
				strip.DrawImage(under.img, nil)
			}
			if !draw(strip) {
				return false
			}
		}
		p.img, k.spare, p.key = spare, p.img, key
		return true
	}
	if moved && !move(&k.terrain, nil, k.terrainKey, bands, func(strip *ebiten.Image) bool {
		k.tiles.gather(strip)
		ok := v.gatherCells()
		k.tiles.flush()
		return ok
	}) || !move(&k.layer, &k.terrain, layerKey, art, v.gatherArt) {
		return false
	}
	if moved {
		v.terrainDraws++
	}
	v.mapDraws++
	last := &k.layer
	if k.over != nil {
		k.overDrawn = true
		last = &k.marked
		if !move(last, &k.layer, markedKey, art, func(strip *ebiten.Image) bool { k.over(strip); return true }) {
			return false
		}
	}
	k.shown = now
	dst.DrawImage(last.img, nil)
	return true
}
