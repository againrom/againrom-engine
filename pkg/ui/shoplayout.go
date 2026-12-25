package ui

import "image"

// ShopLayout is the shop page's geometry and the panels it shows. The page is
// one kind for both games; each game's shop is a value of this type, and the
// view names the value it is drawn with.
//
// The grids keep their counts (a 2x3 shelf grid, two strips of five) and
// their 80x80 cells; a layout moves their first cells, the arrows, the
// buttons, the shelf hit rectangles and the merchant.
type ShopLayout struct {
	// The regions: the shelf grid, the table strip, the pack strip and the
	// button panel.
	Shelf, Table, Pack, Buttons image.Rectangle

	// The top-left corner of each grid's first cell.
	ShelfCell, TableCell, PackCell image.Point

	// The shelf grid's two scroll arrows and the pack strip's two corners.
	ArrowUp, ArrowDown, PackLeft, PackRight image.Rectangle

	// ShelfPick is where shelf i is clicked; Merchant is where the merchant
	// answers his hover.
	ShelfPick [4]image.Rectangle
	Merchant  image.Rectangle

	// ShelfClosed is the place of shelf i while the room does not offer it: a
	// hover reads its caption there and no press chooses it (R2-ENGINE-259).
	ShelfClosed [4]image.Rectangle

	// ShelfCaption is the main text line the hover over shelf i's category
	// reads: the line that names what the category holds.
	ShelfCaption [4]int

	// Button is the four command buttons, top to bottom.
	Button [4]image.Rectangle

	// Room and Frame are where the room picture and its frame are drawn.
	Room, Frame image.Point

	// Message is the line the page's last answer is printed on.
	Message image.Rectangle

	// Character is the borrowed character panel: the member's figure and
	// doll, the picker and the mode corner. Book is the spell book the panel's
	// corner opens over the table strip; it needs Character.
	Character, Book bool

	// ShelfAtPress opens a shelf of the room picture at the press (TOWN-478,
	// SHOP-407).
	ShelfAtPress bool

	// BookOffset moves the open book from the table strip's corner.
	BookOffset image.Point

	// HeldItemRegions makes the held object's cross follow the view's four
	// regions and the object's stamp, not the character panel alone.
	HeldItemRegions bool

	// NoWear keeps the panel's doll out of the drags: its items answer a
	// hover, and no drag takes an item off it or puts one on it.
	NoWear bool

	// TableScroll lets the wheel turn the table strip one place at a time,
	// for a deal whose table holds more places than the strip shows.
	TableScroll bool

	// LabelOffset and ValueOffset move each command button's label and value
	// lines from their shared bands. CentreCaptions centres each line on its
	// plaque's midpoint instead of its band's left inset.
	LabelOffset    [4]image.Point
	ValueOffset    [4]image.Point
	CentreCaptions bool

	// CutCorners leaves the two corners beside the narrow part of the first
	// and last button without an answer (R2-ENGINE-6089).
	CutCorners bool

	// UndoWide is a further place, from its corner, where the first button
	// takes a press.
	UndoWide image.Rectangle
}

// The height of a button's narrow part and the widths its left and right
// corners lack.
const shopCutH, shopCutLeft, shopCutRight = 20, 21, 24

// buttonParts is where command button i, whose rectangle is r, takes a press.
func (l *ShopLayout) buttonParts(i int, r image.Rectangle) []image.Rectangle {
	if !l.CutCorners || i != 0 && i != len(l.Button)-1 {
		if i == 0 && !l.UndoWide.Empty() {
			return []image.Rectangle{r, l.UndoWide.Add(r.Min)}
		}
		return []image.Rectangle{r}
	}
	wide, narrow := r, r
	narrow.Min.X, narrow.Max.X = r.Min.X+shopCutLeft, r.Max.X-shopCutRight
	if i == 0 {
		wide.Min.Y += shopCutH
		narrow.Max.Y = wide.Min.Y
	} else {
		wide.Max.Y -= shopCutH
		narrow.Min.Y = wide.Max.Y
	}
	return []image.Rectangle{wide, narrow}
}

// firstShopLayout is the first game's page (SHOP-SCREEN-030 … 035,
// SHOP-SHELF-047, SHOP-MERCHANT-046, SHOP-FIGURE-041).
var firstShopLayout = ShopLayout{
	Shelf: shopShelfRegion, Table: shopTableRegion, Pack: shopPackRegion, Buttons: shopButtonRegion,
	ShelfCell: image.Pt(1, 31), TableCell: image.Pt(32, 303), PackCell: image.Pt(32, 395),
	ArrowUp: shopArrowUpRect, ArrowDown: shopArrowDownRect, PackLeft: shopPackLeftRect, PackRight: shopPackRightRect,
	ShelfPick: shopShelfPickRects, Merchant: shopMerchantRect, Button: shopButtonRects,
	Room: shopRoomOrigin, Frame: shopFrameOrigin, Message: shopMessageRect,
	Character: true, Book: true, HeldItemRegions: true, ShelfAtPress: true,
	UndoWide:     image.Rect(0, 20, 141, 52), // (494,35)-(635,67), SHOP-SCREEN-035
	ShelfCaption: [4]int{62, 63, 64, 65},
}

// FirstShopLayout answers the first game's page geometry, every panel shown.
func FirstShopLayout() ShopLayout { return firstShopLayout }

// layout is the geometry the view is drawn with: its own, else the first
// game's.
func (v ShopScreenView) layout() *ShopLayout {
	if v.Layout != nil {
		return v.Layout
	}
	return &firstShopLayout
}

// ShelfCellRect is cell i of the shelf grid, two columns.
func (l *ShopLayout) ShelfCellRect(i int) image.Rectangle {
	col, row := i%shopShelfCols, i/shopShelfCols
	return shopCellAt(l.ShelfCell.Add(image.Pt(shopCellSize*col, shopCellSize*row)))
}

// TableCellRect is cell i of the table strip.
func (l *ShopLayout) TableCellRect(i int) image.Rectangle {
	return shopCellAt(l.TableCell.Add(image.Pt(shopCellSize*i, 0)))
}

// PackCellRect is cell i of the pack strip.
func (l *ShopLayout) PackCellRect(i int) image.Rectangle {
	return shopCellAt(l.PackCell.Add(image.Pt(shopCellSize*i, 0)))
}

func shopCellAt(p image.Point) image.Rectangle {
	return image.Rectangle{Min: p, Max: p.Add(image.Pt(shopCellSize, shopCellSize))}
}

// strips are the three strips, each named by the kind of its cells.
func (l *ShopLayout) strips() controlSet[ShopControlKind] {
	var s controlSet[ShopControlKind]
	s.add(ShopControlShelfCell, l.Shelf, false)
	s.add(ShopControlPackCell, l.Pack, false)
	s.add(ShopControlTableCell, l.Table, false)
	return s
}

// closedShelves is the places of the shelves the room does not offer.
func (l *ShopLayout) closedShelves() controlSet[ShopControl] {
	var s controlSet[ShopControl]
	for i, r := range l.ShelfClosed {
		s.add(ShopControl{Kind: ShopControlShelfPick, Index: i}, r, false)
	}
	return s
}

// WheelAt answers which grid a wheel turn at p scrolls.
func (l *ShopLayout) WheelAt(p image.Point) ShopWheelRegion {
	kind, ok := l.strips().hit(p)
	switch {
	case ok && kind == ShopControlShelfCell:
		return ShopWheelShelf
	case ok && kind == ShopControlPackCell:
		return ShopWheelPack
	case ok && kind == ShopControlTableCell && l.TableScroll:
		return ShopWheelTable
	}
	return ShopWheelNone
}
