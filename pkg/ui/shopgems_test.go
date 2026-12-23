package ui

import (
	"image"
	"testing"
)

// The shelf's two scroll gems follow the grid when the page asks for it: a gem
// whose way the shelf cannot turn is drawn from the dark picture. Without the
// request that arrow is not drawn, and the other lights under the pointer.
func TestShelfGemsGoDarkWhereTheShelfCannotTurn(t *testing.T) {
	art := &ShopScreenArt{}
	for i := range art.Arrow {
		pic := image.NewRGBA(image.Rect(0, 0, 72, 32))
		for p := 0; p+3 < len(pic.Pix); p += 4 {
			pic.Pix[p], pic.Pix[p+1], pic.Pix[p+2], pic.Pix[p+3] = uint8(10*(i+1)), 0, 0, 0xff
		}
		art.Arrow[i] = pic
	}
	up, down := shopArrowUpRect.Min.Add(image.Pt(36, 16)), shopArrowDownRect.Min.Add(image.Pt(36, 16))
	for _, tc := range []struct {
		name         string
		gems, bk, fw bool
		wantUp       uint8
		wantDown     uint8
	}{
		{"first page", true, false, true, 30, 20},
		{"middle page", true, true, true, 10, 20},
		{"last page", true, true, false, 10, 40},
		{"arrows, nothing scrolls", false, false, false, shopScreenFill.R, shopScreenFill.R},
		{"arrows, pointer on the upper", false, true, true, 10, 40},
	} {
		v := ShopScreenView{Chosen: -1, Art: art, ShelfGems: tc.gems, ShelfBack: tc.bk, ShelfForward: tc.fw}
		pic := ComposeShopScreen(v, up, !tc.gems, nil, false)
		if got := pic.RGBAAt(up.X, up.Y); got.R != tc.wantUp {
			t.Errorf("%s: top gem %v, want red %d", tc.name, got, tc.wantUp)
		}
		if got := pic.RGBAAt(down.X, down.Y); got.R != tc.wantDown {
			t.Errorf("%s: bottom gem %v, want red %d", tc.name, got, tc.wantDown)
		}
	}
}
