package ui

import (
	"image"
	"image/color"
	"testing"
)

func TestCharacterPaneCrossesTheWeaponsInTheBookCorner(t *testing.T) {
	v := missionPaneViewer(t).characterPaneView(true)
	book := color.RGBA{R: 192, G: 140, B: 12, A: 255}
	v.CornerArt.BookClosed = solidPic(28, 32, book)
	icon := image.NewRGBA(image.Rect(0, 0, 64, 40))
	for n := range 24 {
		for x := max(0, n-2); x <= min(23, n+2); x++ {
			icon.SetRGBA(x+12, n+4, color.RGBA{R: 180, G: 180, B: 180, A: 255})
		}
	}
	v.CornerArt.SetWeaponIcons(icon, icon)
	render := func(weapons, open bool) *image.RGBA {
		v.WeaponSets, v.BookOpen = weapons, open
		img := image.NewRGBA(v.PaneRect)
		drawCharacterPaneCorners(img, v)
		return img
	}
	closed, opened, plain := render(true, false), render(true, true), render(false, false)
	for _, x := range []int{5, 20} {
		x += v.PaneRect.Min.X
		c, o := closed.RGBAAt(x, 10), opened.RGBAAt(x, 6)
		if c.G == 0 || c.R <= c.G || c.R >= o.R || plain.RGBAAt(x, 10) != book {
			t.Fatalf("x=%d closed=%v open=%v book=%v", x, c, o, plain.RGBAAt(x, 10))
		}
	}
}
