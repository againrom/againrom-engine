package ui

import (
	"image"
	"image/draw"
	"slices"

	"againrom/pkg/render/text"
	"github.com/hajimehoshi/ebiten/v2"
)

// labelArtMost bounds the label pictures kept that no label shows now.
const labelArtMost = 1024

// labelLook names all a map label's picture is drawn from: the row at the
// origin, so a moved camera draws the same picture elsewhere, and the part of
// it the map area shows.
type labelLook struct {
	row     mapLabel
	clip    image.Rectangle
	font    *editorFace
	encoder int
	smooth  bool
}

// labelArt is one label's picture: with its glyphs, as uploaded without
// them, the glyphs, and the glyphs smoothed at scale 1.
type labelArt struct {
	pic       *image.RGBA
	art, text *ebiten.Image
	calls     []text.DrawCall
	seen      uint64
}

// labelArts holds the pictures of the map's labels, and which of them stand
// where in the last frame: gen is the placing of the labels they are of.
type labelArts struct {
	made    map[labelLook]*labelArt
	gen     uint64
	tiles   tileBatch
	placed  []placedLabel
	glyphs  int // the count of the placed labels' glyphs
	cover   *image.Alpha
	window  []text.DrawCall // the glyphs the window draws after the scaler
	shown   [2]uint64       // the placing and the chrome window is of
	overlay textOverlay
}

// placedLabel is one drawn label: its picture, its corner and what it covers.
type placedLabel struct {
	*labelArt
	at   image.Point
	clip image.Rectangle
}

// glyphs are the label's glyphs where the frame shows them.
func (p *placedLabel) glyphs(yield func(text.DrawCall) bool) {
	for _, c := range p.calls {
		c.X, c.Y, c.Clip = c.X+p.at.X, c.Y+p.at.Y, c.Clip.Add(p.at)
		if !yield(c) {
			return
		}
	}
}

// labelOnMap reports a label the map area holds: it follows the camera as a
// picture of its own, under every window. Another one may lie over the bars
// and is drawn with the chrome.
func labelOnMap(l mapLabel, area image.Rectangle) bool {
	return l.edge == labelClip || l.rect.Intersect(area) == l.rect
}

// chromeLabelRows are the labels the chrome draws: all, or those not on the
// map.
func (e *MapEditor) chromeLabelRows(all bool) []mapLabel {
	if k := e.labelsOf(); !all {
		return k.chrome
	}
	return e.labels.painted
}

func (e *MapEditor) labelArtOf(l mapLabel) *labelArt {
	a := &e.labelArts
	k := labelLook{row: mapLabel{text: l.text, ink: l.ink, border: l.border, padding: l.padding, edge: l.edge, rect: l.rect.Sub(l.rect.Min)},
		clip: e.labelClipOf(l).Sub(l.rect.Min), font: e.bodyFont(), encoder: e.hostTextSets, smooth: e.textSmoothingEnabled}
	if t := a.made[k]; t != nil {
		return t
	}
	size := l.rect.Size()
	t := &labelArt{}
	var blit *image.RGBA
	t.pic, blit, t.calls = glyphPicture(k.smooth, func() *image.RGBA {
		pic := image.NewRGBA(k.row.rect)
		drawMapLabel(pic, k.font, k.row, k.clip)
		return pic
	})
	t.calls = slices.DeleteFunc(t.calls, text.DrawCall.Covers)
	ensureLayerImage(&t.art, size).WritePixels(blit.Pix)
	if len(t.calls) > 0 {
		over := image.NewRGBA(k.row.rect)
		e.labelArts.overlay.cache.Composite(over, t.calls, 1, 0, 0)
		ensureLayerImage(&t.text, size).WritePixels(over.Pix)
	}
	if a.made == nil {
		a.made = map[labelLook]*labelArt{}
	}
	a.made[k] = t
	return t
}

// drawLabelArt draws the labels on the map onto screen, below the chrome,
// which is drawn next and covers them. chrome is that chrome's picture and
// chromeGen its settled number, 0 for none.
func (e *MapEditor) drawLabelArt(screen *ebiten.Image, chrome *image.RGBA, chromeGen uint64) {
	a := &e.labelArts
	if k := e.labelsOf(); a.gen != k.gen {
		a.gen, a.placed, a.glyphs = k.gen, a.placed[:0], 0
		for _, l := range k.onMap {
			t := e.labelArtOf(l)
			t.seen = a.gen
			a.placed = append(a.placed, placedLabel{t, l.rect.Min, e.labelClipOf(l)})
			a.glyphs += len(t.calls)
		}
		a.trim()
	}
	atWindow := e.textAtWindow()
	if atWindow && (chromeGen == 0 || a.shown != [2]uint64{a.gen, chromeGen}) {
		a.showing(chrome)
		a.shown = [2]uint64{a.gen, chromeGen}
	} else if !atWindow {
		a.window, a.shown = a.window[:0], [2]uint64{}
	}
	if len(a.placed) == 0 {
		return
	}
	b := &a.tiles
	b.gather(screen)
	for i := range a.placed {
		p := &a.placed[i]
		b.put(p.art, p.at)
		if p.text != nil && !atWindow {
			b.put(p.text, p.at)
		}
	}
	b.flush()
	if a.glyphs > 0 {
		bounds := screen.Bounds()
		e.textLayers = append(e.textLayers, textLayer{late: func() textLayer { return a.layer(bounds, chrome) }})
	}
}

// layer is the labels' text as a layer of the frame, chrome over it.
func (a *labelArts) layer(bounds image.Rectangle, chrome *image.RGBA) textLayer {
	log := &pixelLog{}
	log.reset(bounds)
	calls := make([]text.DrawCall, 0, a.glyphs)
	for i := range a.placed {
		p := &a.placed[i]
		log.over(p.pic, p.at)
		calls = slices.AppendSeq(calls, p.glyphs)
	}
	log.over(chrome, image.Point{})
	log.end()
	return textLayer{calls: calls, bounds: bounds, log: log}
}

// trim drops the pictures no label shows now once too many are kept.
func (a *labelArts) trim() {
	if len(a.made) <= labelArtMost {
		return
	}
	for k, t := range a.made {
		if t.seen != a.gen {
			disposeLayerImage(t.art)
			if t.text != nil {
				disposeLayerImage(t.text)
			}
			delete(a.made, k)
		}
	}
}

// showing gathers into window the glyphs the finished frame shows, without
// the cells chrome or a label drawn later covers.
func (a *labelArts) showing(chrome *image.RGBA) {
	if a.cover == nil || a.cover.Rect != chrome.Rect {
		a.cover = image.NewAlpha(chrome.Rect)
	}
	clear(a.cover.Pix)
	a.window = a.window[:0]
	for i := len(a.placed) - 1; i >= 0; i-- {
		p := &a.placed[i]
		for c := range p.glyphs {
			if a.uncover(&c, chrome) {
				a.window = append(a.window, c)
			}
		}
		draw.Draw(a.cover, p.clip, image.Opaque, image.Point{}, draw.Src)
	}
}

// uncover masks the covered cells of c, and answers false when none shows.
func (a *labelArts) uncover(c *text.DrawCall, chrome *image.RGBA) bool {
	shown := 0
	masked := false
	for i, p := range c.Glyph.Pixels {
		if !p.Painted || c.Mask != nil && !c.Mask[i] {
			continue
		}
		at := image.Pt(c.X+i%c.Glyph.Width, c.Y+i/c.Glyph.Width)
		if chrome.RGBAAt(at.X, at.Y).A != 255 && a.cover.AlphaAt(at.X, at.Y).A == 0 {
			shown++
			continue
		}
		if !masked {
			masked = true
			mask := make([]bool, len(c.Glyph.Pixels))
			for k := range mask {
				mask[k] = c.Mask == nil || c.Mask[k]
			}
			c.Mask = mask
		}
		c.Mask[i] = false
	}
	return shown > 0
}
