package ui

import (
	"image"
	"image/color"
	"testing"
)

// A selected reward cell keeps the green of its back and is brighter by the
// measured ratio, and a magic item's cell carries the star trail the shop's
// cells carry.
func TestLitShopCellBrightensTheGreenBackAndMagicCellsShowStars(t *testing.T) {
	back := image.NewRGBA(image.Rect(0, 0, ShopCellSide, ShopCellSide))
	for i := 0; i < len(back.Pix); i += 4 {
		copy(back.Pix[i:], []byte{20, 40, 30, 255})
	}
	art := &ShopScreenArt{}
	art.Back[ShopBackItem] = back

	plain := ShopCellPicture(art, nil, nil, ShopCell{Back: ShopBackItem, Unpriced: true, Text: []string{"A"}})
	lit := ShopCellPicture(art, nil, nil, ShopCell{Back: ShopBackItem, Unpriced: true, Text: []string{"A"}, Selected: true})
	if got, want := plain.RGBAAt(5, 5), (color.RGBA{20, 40, 30, 255}); got != want {
		t.Fatalf("plain back %v, want %v", got, want)
	}
	if got, want := lit.RGBAAt(5, 5), (color.RGBA{31, 62, 46, 255}); got != want {
		t.Fatalf("lit back %v, want the plain back x31/20 per channel %v", got, want)
	}

	icon := image.NewRGBA(image.Rect(0, 0, 8, 8))
	magic := ShopCellPicture(art, nil, nil, ShopCell{Back: ShopBackItem, Unpriced: true, Icon: icon, Star: true, StarPhase: 14})
	stars := 0
	for i := 0; i < len(magic.Pix); i += 4 {
		if magic.Pix[i] > 100 && magic.Pix[i+1] < 80 && magic.Pix[i+2] > 100 {
			stars++
		}
	}
	if stars == 0 {
		t.Fatal("a magic reward cell draws no star trail")
	}
}
