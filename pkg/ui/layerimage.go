package ui

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
)

var (
	newLayerImage     = ebiten.NewImage
	disposeLayerImage = func(img *ebiten.Image) { img.Dispose() }
)

// dropLayerImage releases the texture.
func dropLayerImage(dst **ebiten.Image) {
	if *dst != nil {
		disposeLayerImage(*dst)
		*dst = nil
	}
}

// uploadLayerImage sizes *dst to pic and writes its pixels.
func uploadLayerImage(dst **ebiten.Image, pic *image.RGBA) *ebiten.Image {
	img := ensureLayerImage(dst, pic.Bounds().Size())
	img.WritePixels(pic.Pix)
	return img
}

func ensureLayerImage(dst **ebiten.Image, size image.Point) *ebiten.Image {
	if size.X <= 0 || size.Y <= 0 {
		dropLayerImage(dst)
		return nil
	}
	if *dst == nil || (*dst).Bounds().Size() != size {
		if *dst != nil {
			disposeLayerImage(*dst)
		}
		*dst = newLayerImage(size.X, size.Y)
	}
	return *dst
}
