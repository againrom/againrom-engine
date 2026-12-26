package main

import (
	"image"
	"image/color"
	"image/draw"
)

func fill(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// render draws the whole window.
func (a *app) render() *image.RGBA {
	img := a.ground()
	for _, it := range a.layout() {
		a.draw(img, it)
	}
	return img
}
