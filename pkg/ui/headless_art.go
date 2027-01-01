package ui

import (
	"fmt"
	"image"
	"image/color"

	"againrom/pkg/render/terrain"
	"github.com/hajimehoshi/ebiten/v2"
)

// HeadlessArtDraw records an actual drawArt submission and its uploaded source
// pixels. It is a draw-call witness, not GPU readback or a complete map frame.
type HeadlessArtDraw struct {
	Kind       string
	Frame      *terrain.StaticFrame
	Effect     *terrain.EffectFrame
	Pixels     *image.RGBA
	Geometry   ebiten.GeoM
	ColorScale ebiten.ColorScale
	Filter     ebiten.Filter
	Shading    int
	Density    int // the side of one pixel of the picture on the map's composition
}

type headlessArtTarget struct {
	v     *Viewer
	draws []HeadlessArtDraw
	err   error
}

func (r *headlessArtTarget) DrawImage(img *ebiten.Image, op *ebiten.DrawImageOptions) {
	d := HeadlessArtDraw{Geometry: op.GeoM, ColorScale: op.ColorScale, Filter: op.Filter, Density: r.v.composedDensity()}
	for f, tex := range r.v.effectImages {
		if tex.img == img {
			d.Kind, d.Effect, d.Pixels = "effect", f, f.Tinted(r.v.effectTint)
		}
	}
	for f, tex := range r.v.shadowMasks {
		if tex.img == img {
			d.Kind, d.Frame, d.Pixels = "shadow", f, terrain.ShadowMask(f)
		}
	}
	for key, tex := range r.v.staticImages {
		if tex.img == img {
			d.Kind, d.Frame, d.Pixels = "sprite", key.frame, headlessSpritePixels(key)
			d.Shading = key.row
		}
	}
	for key, tex := range r.v.stoneImages {
		if tex.img == img {
			d.Kind, d.Frame, d.Pixels = "stone", key.frame, headlessSpritePixels(key)
			d.Shading = key.row
		}
	}
	for key, tex := range r.v.sackOutlineImages {
		if tex.img == img {
			d.Kind, d.Frame, d.Pixels = "outline", key.sprite.frame, sackOutlinePixels(headlessSpritePixels(key.sprite), key.width)
		}
	}
	if d.Pixels == nil {
		r.err = fmt.Errorf("headless art: unidentified production texture")
	}
	r.draws = append(r.draws, d)
}

// drawDenseSprite records a dense sprite placed and lit as its vertices say,
// its colours those of terrain.SpriteRGBA.
func (r *headlessArtTarget) drawDenseSprite(s staticScreenRect, img *ebiten.Image, verts [4]ebiten.Vertex, op *ebiten.DrawImageOptions) {
	for key, tex := range r.v.denseSprites {
		if tex.img != img {
			continue
		}
		light := verts[0]
		kind, grey := "sprite", light.Custom3 < 0
		if grey {
			kind, light.Custom3 = "stone", -light.Custom3
		}
		if s.Effect != nil {
			kind = "effect"
		}
		d := HeadlessArtDraw{Kind: kind, Frame: s.Frame, Effect: s.Effect, Pixels: key.pixels(), ColorScale: op.ColorScale, Filter: op.Filter,
			Shading: terrain.SpriteRowCount - int(light.Custom3), Density: r.v.composedDensity() / key.density}
		tint := [3]uint8{uint8(light.Custom0), uint8(light.Custom1), uint8(light.Custom2)}
		for i := 0; i < len(d.Pixels.Pix); i += 4 {
			if px := d.Pixels.Pix[i : i+4]; px[3] != 0 {
				c := terrain.SpriteRGBA(color.RGBA{R: px[0], G: px[1], B: px[2], A: px[3]}, tint, d.Shading, grey)
				px[0], px[1], px[2] = c.R, c.G, c.B
			}
		}
		w, h := float64(d.Pixels.Rect.Dx()), float64(d.Pixels.Rect.Dy())
		d.Geometry.SetElement(0, 0, float64(verts[1].DstX-verts[0].DstX)/w)
		d.Geometry.SetElement(1, 1, float64(verts[2].DstY-verts[0].DstY)/h)
		d.Geometry.Translate(float64(verts[0].DstX), float64(verts[0].DstY))
		r.draws = append(r.draws, d)
		return
	}
	r.err = fmt.Errorf("headless art: unidentified dense texture")
}

func headlessSpritePixels(key spriteTextureKey) *image.RGBA {
	if key.row == spriteUnlit {
		return key.frame.RGBA()
	}
	return key.frame.RGBALit(key.tint, key.row)
}

// HeadlessArtDraws runs the production art painter against a recorder. Unknown
// textures fail explicitly; terrain, overlay, shroud and HUD are not composed.
func (v *Viewer) HeadlessArtDraws() ([]HeadlessArtDraw, error) {
	r := headlessArtTarget{v: v}
	v.drawArt(&r)
	return r.draws, r.err
}
