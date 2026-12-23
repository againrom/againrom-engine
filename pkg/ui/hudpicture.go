package ui

import (
	"image"
	"reflect"

	"againrom/pkg/render/text"

	"github.com/hajimehoshi/ebiten/v2"
)

// hudPicture is a composed picture a frame presents until its key changes:
// the key it was composed from, the picture and its glyphs, and the texture
// it is drawn from. The zero value holds none.
type hudPicture[K any] struct {
	key    K
	pic    *image.RGBA
	glyphs []text.DrawCall
	// blit is pic without its glyphs where the overlay draws them
	// (glyphPicture), else nil.
	blit *image.RGBA
	// fresh says pic has not reached img yet. img is one texture for the
	// owner's life, reallocated only when the picture changes size.
	fresh bool
	img   *ebiten.Image
	// builds counts the compositions.
	builds int
}

// hudComposer composes a picture: the picture, its blit and its glyphs.
type hudComposer func() (pic, blit *image.RGBA, calls []text.DrawCall)

// recorded is the composer of a picture whose glyphs stay in its texture.
func recorded(compose func() *image.RGBA) hudComposer {
	return func() (pic, _ *image.RGBA, calls []text.DrawCall) {
		calls = text.RecordStream(func() { pic = compose() })
		return pic, nil, calls
	}
}

// refresh composes the picture again when key differs from the one it was
// composed from. The picture and its fresh flag change together, so a new
// picture is never presented under the texture of the last one.
func (h *hudPicture[K]) refresh(key K, compose hudComposer) *image.RGBA {
	if h.pic == nil || !reflect.DeepEqual(key, h.key) {
		h.pic, h.blit, h.glyphs = compose()
		h.fresh = true
		h.builds++
	}
	h.key = key
	return h.pic
}

// present is refresh for a picture drawn at its own size: its glyphs join the
// open text capture on every frame, not only the one that composed it.
func (h *hudPicture[K]) present(key K, compose hudComposer) *image.RGBA {
	pic := h.refresh(key, compose)
	if pic != nil {
		text.Append(h.glyphs, 0, 0)
	}
	return pic
}

// layer places the picture under the column blit name column.
func (h *hudPicture[K]) layer(column string) hudLayer {
	return hudLayer{img: &h.img, fresh: &h.fresh, blit: &h.blit, column: column}
}
