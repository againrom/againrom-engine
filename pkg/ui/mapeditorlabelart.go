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

// labelArts holds the pictures of the map's labels, and the text of the ones
// the last frame drew.
type labelArts struct {
	made    map[labelLook]*labelArt
	frame   uint64
	log     pixelLog
	placed  []placedLabel
	cover   *image.Alpha
	calls   []text.DrawCall // every glyph, where the frame shows it
	window  []text.DrawCall // the glyphs the window draws after the scaler
	overlay textOverlay
}

// placedLabel is one drawn label: what it covers, and its span of calls.
type placedLabel struct {
	clip  image.Rectangle
	calls [2]int
}

// labelOnMap reports a label the map area holds: it follows the camera as a
// picture of its own, under every window. Another one may lie over the bars
// and is drawn with the chrome.
func (e *MapEditor) labelOnMap(l mapLabel) bool {
	return l.edge == labelClip || l.rect.Intersect(e.mapArea()) == l.rect
}

// chromeLabelRows are the labels the chrome draws: all, or those not on the
// map.
func (e *MapEditor) chromeLabelRows(all bool) []mapLabel {
	rows := e.mapLabelRows()
	if all {
		return rows
	}
	return slices.DeleteFunc(rows, e.labelOnMap)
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
// which is drawn next and covers them. chrome is that chrome's picture.
func (e *MapEditor) drawLabelArt(screen *ebiten.Image, chrome *image.RGBA) {
	a := &e.labelArts
	a.frame++
	a.calls, a.window, a.placed = a.calls[:0], a.window[:0], a.placed[:0]
	atWindow := e.textAtWindow()
	a.log.reset(screen.Bounds())
	for _, l := range e.mapLabelRows() {
		if !e.labelOnMap(l) {
			continue
		}
		t := e.labelArtOf(l)
		t.seen = a.frame
		a.log.over(t.pic, l.rect.Min)
		var op ebiten.DrawImageOptions
		op.GeoM.Translate(float64(l.rect.Min.X), float64(l.rect.Min.Y))
		screen.DrawImage(t.art, &op)
		if t.text != nil && !atWindow {
			screen.DrawImage(t.text, &op)
		}
		from := len(a.calls)
		for _, c := range t.calls {
			c.X, c.Y, c.Clip = c.X+l.rect.Min.X, c.Y+l.rect.Min.Y, c.Clip.Add(l.rect.Min)
			a.calls = append(a.calls, c)
		}
		a.placed = append(a.placed, placedLabel{e.labelClipOf(l), [2]int{from, len(a.calls)}})
	}
	if atWindow {
		a.showing(chrome)
	}
	a.log.over(chrome, image.Point{})
	a.log.end()
	if len(a.calls) > 0 {
		e.textLayers = append(e.textLayers, textLayer{a.calls, screen.Bounds(), &a.log})
	}
	if len(a.made) > labelArtMost {
		for k, t := range a.made {
			if t.seen != a.frame {
				disposeLayerImage(t.art)
				if t.text != nil {
					disposeLayerImage(t.text)
				}
				delete(a.made, k)
			}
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
	for i := len(a.placed) - 1; i >= 0; i-- {
		p := a.placed[i]
		for _, c := range a.calls[p.calls[0]:p.calls[1]] {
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
