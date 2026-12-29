package ui

import (
	"image"

	"againrom/pkg/render/text"
)

type TownPack struct {
	Pack                  [shopStripN]ShopCell
	PackOffset            int
	PackBack, PackForward bool
}

// The purse takes one place of its own.
func TownPackMax(stacks int) int {
	return packMaxScroll(stacks+1, len(TownPack{}.Pack))
}

type TownPackLayout struct {
	Pack                image.Rectangle
	PackCell            image.Point
	PackLeft, PackRight image.Rectangle
	RightHitWidth       int
}

func (l TownPackLayout) PackCellRect(i int) image.Rectangle {
	return packCellBox(l.PackCell, i)
}

func (l TownPackLayout) packCells() controlLayout {
	rows := make(controlLayout, len(TownPack{}.Pack))
	for i := range rows {
		rows[i] = controlRow{id: i, rect: l.PackCellRect(i)}
	}
	return rows
}

// Only the pictures light up. A click also reaches the rim and the right rest.
func (l TownPackLayout) corners() controlLayout {
	return controlLayout{{id: 0, rect: l.PackLeft}, {id: 1, rect: l.PackRight}}
}

func (l TownPackLayout) packEdges() controlLayout {
	edges := l.corners()
	edges[0].rect = packEdge(edges[0].rect, l.PackLeft.Dx())
	edges[1].rect = packEdge(edges[1].rect, l.RightHitWidth)
	return edges
}

func packEdge(art image.Rectangle, w int) image.Rectangle {
	if art.Empty() {
		return art
	}
	return image.Rect(art.Min.X, art.Min.Y-1, art.Min.X+w, art.Max.Y+1)
}

type TownPackView struct {
	*TownPack
	Layout          TownPackLayout
	Art             *ShopScreenArt
	Font, PriceFont *text.Font
}

func (v TownPackView) drawGround(dst *image.RGBA) {
	if v.Art != nil {
		drawPicture(dst, v.Art.Pack, v.Layout.Pack.Min, dst.Bounds(), pictureOver)
	}
}

func (v TownPackView) drawCorners(dst *image.RGBA, hover image.Point, hasHover bool) {
	if v.Art == nil {
		return
	}
	corners := v.Layout.corners()
	for i, c := range corners {
		drawPicture(dst, v.Art.PackCap[i], c.rect.Min, dst.Bounds(), pictureOver)
	}
	for i, on := range [2]bool{v.PackBack, v.PackForward} {
		if on {
			drawPackArrow(dst, v.Art.PackArrow, i, corners[i].rect.Min, hasHover && corners.holds(i, hover))
		}
	}
}

// A second row can interleave its cells with the pack for overlapping trails.
func (v TownPackView) drawCells(dst *image.RGBA, before func(int)) {
	for i, r := range v.Layout.packCells() {
		if before != nil {
			before(i)
		}
		drawShopCell(dst, v.Art, v.Font, v.PriceFont, v.Pack[i], r.rect, true, &itemStarFields[3])
	}
}

func packTipSlot(step int, money bool) int {
	switch {
	case step < 0:
		return 54
	case step > 0:
		return 55
	case money:
		return 74
	}
	return 58
}
