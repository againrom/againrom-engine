package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"againrom/pkg/render/text"
)

// The shop screen (second round).
//
// THIS FILE HOLDS THE GEOMETRY AND NOTHING ELSE ABOUT THE TRADE. Every
// rectangle below is decoded — SHOP-SCREEN-030 for the five regions,
// SHOP-SCREEN-031 for the three cell formulas, SHOP-SCREEN-033 for the two
// arrows, SHOP-SCREEN-034 for the four shelf rectangles in the room picture
// and SHOP-SCREEN-035 for the four buttons. What an item costs, whether the
// purse covers it and which shelf it came off are all decided on the far
// side of the seam and arrive here as a picture, a number and a small
// enumeration, exactly as ChargenPresentation already crosses it.
//
// THE SCREEN IS COMPOSED INTO AN *image.RGBA AND UPLOADED ONCE. Every control
// is resolvable and every pixel is composable with no window and no archive, so
// the whole of this file is reachable from a test on a machine with no game
// installed (golden rule 2).

// The frame the whole screen occupies. Six regions tile it: the five the shop
// view builds and the character panel it borrows (SHOP-FIGURE-041).
const (
	shopScreenW = 640
	shopScreenH = 480
)

// The five regions the shop view builds, left, top, right, bottom
// (SHOP-SCREEN-030).
var (
	shopShelfRegion    = image.Rect(0, 0, 164, 303)
	shopMerchantRegion = image.Rect(164, 0, 480, 303)
	shopTableRegion    = image.Rect(0, 303, 480, 390)
	shopPackRegion     = image.Rect(0, 390, 480, 480)
	shopButtonRegion   = TownWideUpperRegion

	// shopCharRegion is the sixth region: the mission screen's own character
	// panel, offset by 640 - width and re-parented to the shop view for the
	// visit (SHOP-FIGURE-041). Its rect is (0,238,160,480) at the main frame
	// plus the literal 0x280.
	shopCharRegion = TownCharacterRegion

	// The composed figure and SlotMask retain their 160x240 source coordinate
	// system. The shared shell paints all of townCharacterFigure's 240
	// rows; the doll description still subtracts this source origin before
	// asking the mask, then restricts the answer to what was painted.
	shopFigureRect = image.Rect(480, 240, 640, 480)

	// The party picker's two 32x32 rects, panel-relative (1,205,33,237) and
	// (119,205,151,237), which at the shipped 640x480 are these
	// (SHOP-PICKER-043). The left one posts the previous member, the right one
	// the next; both wrap.
	shopPickerPrevRect    = townCharacterPrev
	shopPickerNextRect    = townCharacterNext
	shopCharacterModeRect = townCharacterMode
)

// The cell grid. Every cell is 80x80 and the three grids differ only in their
// origins and their shapes (SHOP-SCREEN-031).
const (
	shopCellSize  = 80
	shopShelfCols = 2
	shopShelfRows = 3
	shopShelfN    = shopShelfCols * shopShelfRows
	shopStripN    = 5
)

// The price figure on a plaque (ITEM-PRICETAG-144, MISSION-MSGLINE-056):
// shopPriceRightInset is how far left of the cell's right edge the figure's pen
// ends, shopPriceTop how far below the cell's top its glyph cells start, and
// shopPriceShadow how far right and down the flat shadow behind it stands.
const (
	shopPriceRightInset = 6
	shopPriceTop        = 1
	shopPriceShadow     = 1
)

// shopPriceInk is the colour whose text.Shade ramp is the grid's price ramp:
// level k is (185k/15, 159k/15, 73k/15). The shadow is the text renderer's own
// flat colour, messageShadowColor.
var shopPriceInk = color.RGBA{R: 185, G: 159, B: 73, A: 255}

// The two scroll arrows on the shelf grid (SHOP-SCREEN-033).
var (
	shopArrowUpRect   = image.Rect(46, 0, 118, 32)
	shopArrowDownRect = image.Rect(46, 271, 118, 303)
	shopPackLeftRect  = image.Rect(0, 391, 32, 479)
	shopPackRightRect = image.Rect(432, 391, 464, 479)
)

// The merchant panel carries TWO four-rect arrays and they are not the same
// (SHOP-SHELF-047, which corrects SHOP-SCREEN-034): one is where a shelf is
// clicked, the other is where its animation is drawn. Both are indexed by the
// same i, and the shipped animation folder for i is `4 - i`.
//
// UNTIL THIS ROUND THIS BUILD USED THE DRAW RECTS AS HIT RECTS, listed in the
// reverse of the index order, which is exactly the consumer error the
// retraction of SHOP-SCREEN-034 names: four click regions on the shelf art
// rather than on the larger room areas, opening the wrong shelf for three of
// the four clicks that did register.
var shopShelfPickRects = [4]image.Rectangle{
	image.Rect(354, 110, 459, 295),
	image.Rect(169, 110, 274, 295),
	image.Rect(314, 5, 454, 105),
	image.Rect(172, 5, 314, 105),
}

// shopShelfDrawRects is where shelf i's own animation is drawn, index for index
// with the hit rects above (SHOP-SHELF-047). The town description draws each
// rack here at its own natural size; the chosen shelf is also marked here.
var shopShelfDrawRects = [4]image.Rectangle{
	image.Rect(353, 108, 433, 220),
	image.Rect(197, 108, 277, 220),
	image.Rect(313, 20, 445, 108),
	image.Rect(201, 20, 313, 108),
}

// shopMerchantRect is where the merchant himself stands: his sprite is drawn at
// (panel.left + 113, panel.top + 112) and measures 76x176 (SHOP-MERCHANT-046),
// so he occupies (277,112)-(353,288). The four shelf hit rects leave that column
// free — they stop at x 274 and resume at x 354 — so he shares no pixel with a
// pressable rectangle. A press on him does nothing (TOWN-478); the rectangle
// serves his hover tooltip.
var shopMerchantRect = image.Rect(277, 112, 353, 288)

// The four command buttons, top to bottom (SHOP-SCREEN-035, R2-ENGINE-4640).
// Each carries one number and one command: purse, buy total, sell total, and
// the projected purse after those trades (owner-directed, DIV-170).
var shopButtonRects = [4]image.Rectangle{
	image.Rect(494, 15, 614, 67),
	image.Rect(483, 67, 623, 113),
	image.Rect(483, 114, 623, 160),
	image.Rect(494, 160, 614, 212),
}

// ShopButtonRect answers one command button's screen rectangle. Exported for
// cmd/buttonframecheck (1017), which correlates each shipped button bitmap
// against shopmenu.bmp and compares the winner with this rectangle, offset by
// shopButtonRegion.Min (TownWideUpperRegion.Min, already exported).
func ShopButtonRect(i int) image.Rectangle {
	if i < 0 || i >= len(shopButtonRects) {
		return image.Rectangle{}
	}
	return shopButtonRects[i]
}

// Where the merchant's room picture is drawn inside its region, and where the
// room frame is drawn (SHOP-SCREEN-032: ShopMain.bmp at (169, 8), ShopFrame.256
// at the panel's own origin).
var (
	shopRoomOrigin  = image.Pt(169, 8)
	shopFrameOrigin = image.Pt(164, 0)
)

// ShopCellAt is cell i of one grid, in frame coordinates (SHOP-SCREEN-031).
func ShopShelfCellRect(i int) image.Rectangle { return firstShopLayout.ShelfCellRect(i) }

func ShopTableCellRect(i int) image.Rectangle { return firstShopLayout.TableCellRect(i) }

func ShopPackCellRect(i int) image.Rectangle { return firstShopLayout.PackCellRect(i) }

// ShopCellBack is which cell background a cell takes (SHOP-SCREEN-036, whose
// per-hero usability arm 0162 added).
type ShopCellBack uint8

const (
	// ShopBackEmpty is backinvg.bmp: no item in the cell.
	ShopBackEmpty ShopCellBack = iota
	// ShopBackItem is backinv.bmp: an item the cell can hold.
	ShopBackItem
	// ShopBackAffordable is backinvs.bmp: a shelf item the purse covers.
	ShopBackAffordable

	// ShopBackUnusable is backinvg.bmp again: an item the shown party member's
	// class cannot use. The ORIGINAL DRAWS THE SAME PICTURE HERE AS FOR AN
	// EMPTY CELL, which is why the state is separate rather than folded onto
	// ShopBackEmpty: Occupied is derived from this field, and every click,
	// price plaque and count on the screen is gated on it, so an unusable item
	// folded onto the empty state would have stopped being buyable, sellable
	// and clickable as well as grey.
	ShopBackUnusable
)

// ShopCell is one 80x80 place of one grid, as this package draws it.
//
// Price IS ALREADY THE FIGURE TO PRINT. The halving on the player's side is the
// far side's arithmetic (SHOP-SCREEN-037), not this package's. THE PLAQUE IS
// NOT CHOSEN FROM IT but from PlaquePrice, the stored price, of which the
// player's side prints half.
type ShopCell struct {
	Icon  *image.RGBA
	Count uint32
	Price int32

	// PlaquePrice is the unit price the item carries, the number whose decimal
	// digit count selects the plaque on both sides of the deal
	// (SHOP-SCREEN-037). Price is this number on the merchant's side and
	// (PlaquePrice+1)/2 on the player's.
	PlaquePrice int32

	Back ShopCellBack

	// Star is ITEM-STARFLAG-096's display bit after the item-owning tier has
	// applied the Potion exception. StarPhase belongs to this visible grid
	// slot for the current paint, not to the item. Held cursors and SlotIcon
	// intentionally carry neither field (ITEM-STARSURF-097).
	Star      bool
	StarPhase uint32

	// Money marks the money element: the cell whose own +0x6 is 0xffff in the
	// original, whose quantity is re-read from the campaign's gold, and which
	// draws backinv.bmp with the coin sprite over it (SHOP-SCREEN-036 arm a,
	// SHOP-MONEY-048). Balance holds the full amount behind Count.
	// It is read signed: MoneySigned draws a purse below zero with its minus
	// (R2-ENGINE-3574), else that cell shows the coin alone (SHOP-250).
	Money       bool
	MoneySigned bool
	Balance     int64

	// Mine selects which of the two plaque families the price is drawn on:
	// costm on the player's side, costs on the merchant's.
	Mine bool

	// Unpriced is a cell that is no deal: it draws no plaque and no figure. An
	// Inn reward cell is one.
	Unpriced bool

	// Selected brightens the cell's green back, as the original lights a
	// clicked Inn reward cell (R2-ENGINE-3903, DIV-6350).
	Selected bool

	// Info is the characteristics hover, and it is this build's own addition to
	// a screen the original draws no item text on.
	Info []string

	// Text is the item's name, a word or two a line, drawn in the cell when
	// the item has no picture.
	Text []string

	// Emptied is a shelf cell whose whole item was taken: it is drawn empty
	// and has no caption (R2-ENGINE-6083).
	Emptied bool
}

// Occupied reports whether the cell holds an item. An empty cell draws NOTHING
// AT ALL — its grid's own picture shows through — and no click on it moves
// anything.
//
// AN UNUSABLE CELL IS OCCUPIED. It is drawn on the empty cell's own picture
// but it holds an item, and the shop sells, buys and moves it exactly as
// before: the class rule reaches the background and nothing else, on the
// original's own reading, where the purchase path never consults it.
func (c ShopCell) Occupied() bool { return c.Back != ShopBackEmpty }

// ShopScreenArt is every picture the screen paints with, resolved from one
// install and handed over whole.
//
// EVERY FIELD MAY BE NIL. A picture that would not read leaves its own region
// unpainted and changes nothing else, which is what makes the screen composable
// with no install at all.
type ShopScreenArt struct {
	Book      *BottomHUDArt
	Shelf     *image.RGBA // interface/shopinv.bmp, 164x303
	Table     *image.RGBA // interface/shoptable.bmp, 472x87
	Room      *image.RGBA // interface/shopanim/shopmain.bmp, 288x288
	Frame     *image.RGBA // interface/shopframe.256, 316x303
	Menu      *image.RGBA // interface/shopmenu.bmp, 176x238
	Arrow     [4]*image.RGBA
	PackArrow [4]*image.RGBA
	// Pack is the pack strip's own picture, drawn under its places; an empty
	// place then shows it instead of backinvg.bmp. Nil fills the strip flat.
	Pack *image.RGBA
	// PackCap is the strip's resting left and right corner: the frame's own
	// edge columns, which an arrow overlays while the strip can turn that way.
	PackCap [2]*image.RGBA
	Button  [4]*image.RGBA

	// Back is indexed by ShopCellBack: backinvg, backinv, backinvs, and
	// backinvg again for the unusable state.
	Back [4]*image.RGBA

	// Plaque is the two families of seven, [0] costs (the merchant's side),
	// [1] costm (the player's), one per decimal digit count 1..7.
	Plaque [2][7]*image.RGBA

	// Coin is graphics\interface\money\money.16a frame 0, one 80x80 frame —
	// the same size as a cell and as backinv.bmp (SHOP-MONEY-048). It carries
	// a per-pixel level and composites over the background already in the
	// cell.
	Coin *image.RGBA

	// Scene is the shop interior's racks and merchant by the town
	// description's entry names. The game's room page draws them.
	Scene map[string][]image.Image
}

// ShopScreenView is the whole screen's state for one frame.
type ShopScreenView struct {
	// Layout is the page's geometry and panels; nil is the first game's.
	Layout        *ShopLayout
	SuppressHover bool // App paints the shared delayed overlay after widening.
	Shelf         [shopShelfN]ShopCell
	Table         [shopStripN]ShopCell
	Pack          [shopStripN]ShopCell
	// Scene is the shop's composed interior; nil draws none.
	Scene RoomScene

	// Purse, Buy, Sell and Total are the four numbers printed in button order.
	// Total is Purse + Sell - Buy, including a negative projected balance.
	Purse, Buy, Sell, Total int64

	// Live is whether each button's command can run. A button that is not live
	// is drawn unlit and its click moves nothing.
	Live  [4]bool
	Press ShopControl

	// Shelf selection: which of the four room rectangles is chosen, -1 for
	// none, and what the chosen one is called.
	Chosen    int
	ShelfName string
	// ShelfOffset and PackOffset let the paint-owned star phase arrays apply
	// the decoded asymmetric scroll without learning item identity.
	ShelfOffset int
	PackOffset  int
	// ShelfBack and ShelfForward are whether the shelf can turn up or down.
	// With ShelfGems a scroll gem that cannot is drawn dark; without it that
	// arrow is not drawn, and the other lights under the pointer
	// (R2-ENGINE-6082).
	ShelfGems               bool
	ShelfBack, ShelfForward bool
	// TableOffset is the first table place the strip shows.
	TableOffset int
	// PackBack and PackForward say whether the strip can turn that way; a
	// corner that cannot shows its resting cap instead of the arrow.
	PackBack, PackForward bool

	// The character panel (SHOP-FIGURE-041 … SHOP-PICKER-043): the shown
	// member composed in his own equipment as a 160x240 canvas, his index in
	// the roster and the roster's size. The panel shows the same
	// member whose container the bottom strip is bound to; one press of the
	// picker moves both.
	Figure       *image.RGBA
	Member       int
	MemberCount  int
	Character    TownCharacterView
	Book         bool
	Spells       []SpellEntry
	SpellCatalog bool
	// BookPage is the open book's page; TownBookPages says how many it has.
	BookPage int

	// SlotMask and SlotInfo are the shown member's own doll, restated for the
	// shop's own figure (1005 round 2, `SHOP-FIGURE-041`, `SHOP-FIGURE-042`):
	// SlotMask is the mask composeInventorySubject built beside Figure — nil
	// whenever Figure carries none, on SlotMask.At's own nil handling — and
	// SlotInfo[n] is the characteristics of whatever equipment slot n+1 (1-based,
	// SlotMask's own numbering) holds, itemInfoLines' own line set, the shelf
	// and pack cells' own Info field restated per slot instead of per cell.
	// SlotMask stands substituted for the SUPPRESSED mask while a doll drag
	// on this member is armed (`ShopScreen`'s own suppression arm below).
	SlotMask *SlotMask
	SlotInfo [PanelWornSlots][]string

	OrdinaryDollMask *SlotMask

	// SlotIcon[n] is slot n+1's own item picture, the doll's own counterpart of
	// ShopCell.Icon (round-2 adversarial review, item 2): the shop's own drag
	// machine reads this once, at the moment a doll-origin drag first crosses
	// itemLift, exactly as command.go's own dragIcon reads invSubject.Slots[idx]
	// — the icon a released gesture carries on the cursor is the SAME picture
	// the worn box already draws for that slot, never a second load of its own.
	SlotIcon [PanelWornSlots]*image.RGBA
	Extra    []WornCell
	SlotHeld [PanelWornSlots]bool

	// Msg is the front-end's own last line, filled by this package before the
	// screen is composed: it is the answer to the press that just happened and
	// belongs to the flow, not to the shop.
	Msg string

	// TipPanel is the bordered tip widget for this room (1018 spec behaviour
	// 5, superseding the bare-text `Tip` field this replaces): SHOP-TIP-045's
	// own node loaded whole, never split into the game's own text-table
	// lines. A zero TipPanelView draws nothing (TipPanelView.Showing).
	TipPanel TipPanelView

	Art  *ShopScreenArt
	Font *text.Font
	// PriceFont is the grid painter's font2, the card font: it draws the
	// grouped figure on a price plaque (ITEM-PRICETAG-144) and every quantity
	// and purse (SHOP-106). The mission font does not fit the plaques.
	// Nil falls back to Font.
	PriceFont *text.Font

	// Words carries the four button captions this build resolves from the
	// install (SHOP-050): ShopUndo, ShopBuy, ShopSell and ShopExit, in button
	// order. The caller always sets this from the front end's own resolved
	// word set (AuthoredWords or an install's own line), so the four fields
	// are never empty; a zero-value ShopScreenView built by hand (a test)
	// draws no caption, which is that test's own choice.
	Words Words

	// ButtonStyle is the game's room button captions; nil keeps the first
	// game's. BuyDebit shows the pending buy below zero, the gold it takes.
	ButtonStyle *RoomButtonStyle
	BuyDebit    bool
}

// ShopControlKind names one family of clickable rectangle on the screen.
type ShopControlKind uint8

const (
	ShopControlNone ShopControlKind = iota
	// ShopControlButton is one of the four command buttons, index 0..3.
	ShopControlButton
	// ShopControlArrowUp and ShopControlArrowDown scroll the shelf grid.
	ShopControlArrowUp
	ShopControlArrowDown
	// ShopControlShelfCell, ShopControlTableCell and ShopControlPackCell are
	// one cell of the named grid.
	ShopControlShelfCell
	ShopControlTableCell
	ShopControlPackCell
	// ShopControlShelfPick is one of the four shelf rectangles in the room
	// picture, index 0..3.
	ShopControlShelfPick
	// ShopControlMerchant is the merchant himself. He answers the hover
	// tooltip only: the original tests no press on him (TOWN-478), so a press
	// on him is not dispatched.
	ShopControlMerchant
	// ShopControlPickerPrev and ShopControlPickerNext are the character
	// panel's own two 32x32 rects (SHOP-PICKER-043). They step the shown
	// member, and the same press rebinds the bottom strip to his container.
	ShopControlPickerPrev
	ShopControlPickerNext
	ShopControlCharacterMode
	ShopControlBook
	// ShopControlSpell is an occupied or empty cell of the opened spellbook.
	// It casts nothing: the shop reuses the book for reading and hover
	// information, and a press turns the page of a book of more than one.
	ShopControlSpell
	// ShopControlDoll is a slot of the shown member's own figure, Index the
	// zero-based slot dollSlotAt answers over shopDollHover — dollHover's own
	// indexing (pkg/ui/inventory.go), restated for the shop's figure (1005
	// round 2). It names both a drag ORIGIN (a worn item) and a drag
	// DESTINATION (equip here); ShopControlAt never answers it — the doll is
	// not one of the geometry's three grids — so a caller that wants it
	// asks shopDollHover itself, which shopGridControlAt below does first.
	ShopControlDoll
	ShopControlPackLeft
	ShopControlPackRight
	// ShopControlMenu is the undrawn menu corner of a shop on a map: a click
	// sounds and opens nothing (TOWN-355, MENU-ESC-010).
	ShopControlMenu
)

// ShopControl is one control, named by its family and its index within it.
//
// Shift is the grid cells' quantity modifier (owner, DIV-046, DIV-047):
// without it one unit of the cell's stack moves, with it the whole
// stack; a pack click without it wears or uses the unit. ShopClick reads it on a shelf, table or pack cell and ShopDrag on
// such an origin; every other control ignores it. ShopControlAt never sets it
// — it is a hit test with no notion of a held key — so the caller fills it in
// from a click's release frame, or from a drag's lift.
type ShopControl struct {
	Kind  ShopControlKind
	Index int
	Shift bool
}

// ShopControlAt is which control the point stands on.
//
// THE ORDER IS FIXED AND IT MATTERS IN ONE PLACE: the button panel and the
// merchant's room overlap in x 464..480, and the panel is tested first because
// its buttons are drawn over that strip. Everywhere else the families are
// disjoint, so the order is only a convention.
//
// A POINT IN THE GAP BETWEEN TWO CELLS IS A MISS. The three grids are tested
// cell by cell rather than by their regions, so the two-pixel gutters the cell
// formulas leave hit nothing (spec AC-11).
func ShopControlAt(p image.Point) (ShopControl, bool) {
	return firstShopLayout.controlAt(p, TownCharacterView{})
}

// controlAt is ShopControlAt on this layout with the character panel's
// corners on pane's own rectangle. A panel the layout does not show answers no
// control.
func (l *ShopLayout) controlAt(p image.Point, pane TownCharacterView) (ShopControl, bool) {
	return l.controls(pane).hit(p)
}

// shopPackRightHitW is the right strip edge's click width: the 32 pixel arrow
// and the 16 past it to the strip's end (SHOP-112).
const shopPackRightHitW = 48

// shopStripEdge is the click area of a strip arrow drawn at art: w wide and
// one row past the picture above and below, the strip's full 90 (SHOP-112).
func shopStripEdge(art image.Rectangle, w int) image.Rectangle {
	if art.Empty() {
		return art
	}
	return image.Rect(art.Min.X, art.Min.Y-1, art.Min.X+w, art.Max.Y+1)
}

// controls is the layout's controls in controlAt's order, the character
// panel's corners on pane's own rectangle.
func (l *ShopLayout) controls(pane TownCharacterView) controlSet[ShopControl] {
	var s controlSet[ShopControl]
	s.add(ShopControl{Kind: ShopControlPackLeft}, shopStripEdge(l.PackLeft, l.PackLeft.Dx()), false)
	s.add(ShopControl{Kind: ShopControlPackRight}, shopStripEdge(l.PackRight, shopPackRightHitW), false)
	for i, r := range l.Button {
		for _, part := range l.buttonParts(i, r) {
			s.add(ShopControl{Kind: ShopControlButton, Index: i}, part, false)
		}
	}
	s.add(ShopControl{Kind: ShopControlArrowUp}, l.ArrowUp, false)
	s.add(ShopControl{Kind: ShopControlArrowDown}, l.ArrowDown, false)
	for i := 0; i < shopShelfN; i++ {
		s.add(ShopControl{Kind: ShopControlShelfCell, Index: i}, l.ShelfCellRect(i), false)
	}
	for i := 0; i < shopStripN; i++ {
		s.add(ShopControl{Kind: ShopControlTableCell, Index: i}, l.TableCellRect(i), false)
		s.add(ShopControl{Kind: ShopControlPackCell, Index: i}, l.PackCellRect(i), false)
	}
	if l.Character {
		r := pane.paneRect()
		s.add(ShopControl{Kind: ShopControlPickerPrev}, CharacterPaneCornerRect(r, CharacterPanePrev), false)
		s.add(ShopControl{Kind: ShopControlPickerNext}, CharacterPaneCornerRect(r, CharacterPaneNext), false)
		s.add(ShopControl{Kind: ShopControlCharacterMode}, CharacterPaneCornerRect(r, CharacterPaneMode), false)
		if l.Book && !pane.NoBook && CharacterPaneCornerLive(false, CharacterPaneShop, CharacterPaneBook) {
			s.add(ShopControl{Kind: ShopControlBook}, CharacterPaneCornerRect(r, CharacterPaneBook), false)
		}
		if CharacterPaneCornerLive(false, pane.paneSession(), CharacterPaneMenu) {
			s.add(ShopControl{Kind: ShopControlMenu}, CharacterPaneCornerRect(r, CharacterPaneMenu), false)
		}
	}
	s.add(ShopControl{Kind: ShopControlMerchant}, l.Merchant, false)
	for i, r := range l.ShelfPick {
		s.add(ShopControl{Kind: ShopControlShelfPick, Index: i}, r, false)
	}
	return s
}

// shopDollHover describes the shown member's own VISIBLE figure over mask —
// dollHover's own description (pkg/ui/inventory.go), restated for the shared
// town character region. The source and mask use shopFigureRect's 160x240
// coordinates without centring; DrawTownCharacterRegion paints all 240 rows.
// A layout with no character panel describes no doll.
//
// THE ANSWER OF dollSlotAt OVER IT IS ZERO-BASED (0..11), dollHover's own
// indexing (1005 round 2).
//
// The pane bounds, Book and the bottom controls refuse before the mask read.
// The newly visible feet between those controls remain interactive. The
// statistics sheet takes the tip away and leaves the press.
func shopDollHover(v ShopScreenView, mask *SlotMask) DollHover {
	d := DollHover{}
	if v.layout().Character {
		d = characterPaneDollHover(shopCharacterView(v), mask, v.SlotInfo)
	}
	d.Tip, d.NoTip = shopHoverTip(v), v.Character.Statistics
	return d
}

// shopDollArea is the area the shop's doll answers in, whether or not the
// figure marks a slot there right now.
func shopDollArea(v ShopScreenView) image.Rectangle {
	return characterPaneDollHover(shopCharacterView(v), nil, [PanelWornSlots][]string{}).Clip
}

// shopHoverTip is how the shop shows the characteristics of what the pointer
// is over: the doll's worn slots, and the three grids that share its tip.
func shopHoverTip(v ShopScreenView) DollTip {
	return DollTip{Kind: tooltipText, Beside: true,
		Key: fmt.Sprintf("shop-item/%d/%d/%d/%d/%d", shopCharacterView(v).Subject.ID, v.Chosen, v.PackOffset, v.ShelfOffset, v.TableOffset)}
}

// shopPaneTakesItemAt reports whether a drag released at p lands on the
// character pane, which takes a dragged item over its whole rectangle. The
// held item is tested before every corner, so no corner claims the release,
// and the figure's own pixels are not required (TOWN-348). The mission's
// heldItemBox is the same question.
func shopPaneTakesItemAt(v ShopScreenView, p image.Point) bool {
	return shopRegionAt(v, p) == shopRegionPanel
}

// shopItemRegion is which of the view's four item regions a point is in.
type shopItemRegion uint8

const (
	shopRegionNone shopItemRegion = iota
	shopRegionShelf
	shopRegionTable
	shopRegionPack
	shopRegionPanel
)

// shopRegionAt names the shelf grid, table, pack or character panel p is in,
// the four regions the shop view's point handler tests (SHOP-194); the panel
// is tested first.
func shopRegionAt(v ShopScreenView, p image.Point) shopItemRegion {
	l := v.layout()
	rows := make(controlLayout, 0, 4)
	if l.Character && !l.NoWear {
		rows = append(rows, controlRow{id: int(shopRegionPanel), rect: shopCharacterView(v).paneRect()})
	}
	rows = append(rows, controlRow{id: int(shopRegionPack), rect: l.Pack},
		controlRow{id: int(shopRegionTable), rect: l.Table}, controlRow{id: int(shopRegionShelf), rect: l.Shelf})
	if r, ok := rows.hit(p); ok {
		return shopItemRegion(r.id)
	}
	return shopRegionNone
}

// shopCharacterView is the one projection ComposeShopScreen paints and the
// shop doll hit path reads. The fallback preserves callers predating the
// shared-shell view without creating a second figure or font selection rule.
func shopCharacterView(v ShopScreenView) TownCharacterView {
	character := v.Character
	if !character.HasSubject && v.Figure != nil {
		character = TownCharacterView{HasSubject: true, Figure: v.Figure,
			Member: v.Member, MemberCount: v.MemberCount, Font: v.Font, CardFont: v.Character.CardFont}
	}
	character.Goods = WornGoods{}
	if !v.layout().NoWear {
		character.Goods = WornGoods{v.SlotIcon, v.SlotInfo, v.Extra}
	}
	return character
}

// shopGridControlAt is ShopControlAt widened with the doll (1005 round 2):
// the drag machine's own hit test, for both an origin and a destination,
// over the four surfaces the shop's own drag gestures name — the doll, the
// shelf grid, the pack strip and the table. THE DOLL IS TESTED FIRST, because
// townCharacterFigure sits entirely inside the merchant's room picture and
// over no grid cell at all, so the order carries no ambiguity to
// resolve; ShopControlAt's own arms are reused unchanged for the other three,
// and every OTHER kind ShopControlAt might answer — a button, an arrow, the
// picker, the merchant, a room rectangle — answers a miss here, because none
// of them is a drag surface this story's gestures use. Statistics mode
// removes the doll and keeps the three grids, so the doll is the one arm
// below that misses there.
func shopGridControlAt(v ShopScreenView, p image.Point) (ShopControl, bool) {
	if !v.Character.Statistics && !v.layout().NoWear {
		if slot, ok := dollSlotAt(shopDollHover(v, v.SlotMask), p); ok && slot >= 0 && (slot >= len(v.SlotHeld) || !v.SlotHeld[slot]) {
			return ShopControl{Kind: ShopControlDoll, Index: slot}, true
		}
	}
	if v.bookOpen() && overShopCounter(v, p) {
		return ShopControl{}, false
	}
	if c, ok := v.layout().controlAt(p, shopCharacterView(v)); ok {
		switch c.Kind {
		case ShopControlShelfCell, ShopControlPackCell, ShopControlTableCell:
			return c, true
		}
	}
	return ShopControl{}, false
}

// shopStripAt reports a release over the pack strip, its arrows and the rests
// between its cells included.
func shopStripAt(v ShopScreenView, p image.Point) bool {
	kind, ok := v.layout().strips().hit(p)
	c, on := v.layout().controlAt(p, shopCharacterView(v))
	return ok && kind == ShopControlPackCell || on && (c.Kind == ShopControlPackLeft || c.Kind == ShopControlPackRight)
}

// shopDropControlAt is shopGridControlAt for a release: the whole counter and
// the whole pack strip take a thing, and Index -1 is off every cell
// (SHOP-204).
func shopDropControlAt(v ShopScreenView, p image.Point) (ShopControl, bool) {
	if c, ok := shopGridControlAt(v, p); ok {
		return c, true
	}
	if overShopCounter(v, p) && !v.bookOpen() {
		return ShopControl{Kind: ShopControlTableCell, Index: -1}, true
	}
	if shopStripAt(v, p) {
		return ShopControl{Kind: ShopControlPackCell, Index: -1}, true
	}
	return ShopControl{}, false
}

// overShopCounter reports p over the shop's counter, its rim included.
func overShopCounter(v ShopScreenView, p image.Point) bool { return p.In(v.layout().Table) }

// shopScreenControlAt applies the current presentation mode to the shop's
// geometry. The book corner draws and answers in both modes:
// characterPaneCornerDrawn's Book gate is `s&3 != 0`, unconditional on
// Statistics.
func shopScreenControlAt(v ShopScreenView, p image.Point) (ShopControl, bool) {
	if v.bookOpen() && overShopCounter(v, p) {
		i := -1
		if _, n, ok := shopSpellEntryAt(v, p); ok {
			i = n
		}
		return ShopControl{Kind: ShopControlSpell, Index: i}, true
	}
	return v.layout().controlAt(p, shopCharacterView(v))
}

// The same inspection book serves all three city rooms.
func drawTownBook(dst *image.RGBA, v ShopScreenView) {
	if !v.bookOpen() {
		return
	}
	art, bar := (*BottomHUDArt)(nil), shopTableRegion
	if v.Art != nil && v.Art.Book != nil && v.SpellCatalog {
		art, bar = v.Art.Book, image.Rect(0, 0, 480, 85)
	}
	book := composeSpellBar(art, v.Font, v.Spells[v.townBookFirst():], 0, bar, shopSpellColumns(), 0)
	at := shopTableRegion.Min.Add(v.layout().BookOffset)
	drawPicture(dst, book, at, dst.Bounds(), pictureOver)
}

// shopSpellColumns is the columns of one town book page, the installed
// atlas's, for the installed ground and the font ground alike.
func shopSpellColumns() int {
	return bookColumns
}

// TownBookPages is how many pages the town book of n positions takes: the
// book's columns, bookColumnsOf, in pages of the table strip's columns. A
// page is the installed two rows of 12, so positions 25 to 28 are page 2.
func TownBookPages(n int) int {
	cols := shopSpellColumns()
	return (bookColumnsOf(n) + cols - 1) / cols
}

// townBookFirst is the index of the first position the open page shows; a
// page past the book's last shows the last.
func (v ShopScreenView) townBookFirst() int {
	page := min(max(v.BookPage, 0), TownBookPages(len(v.Spells))-1)
	return min(page*shopSpellColumns()*bookRows, len(v.Spells))
}

// shopSpellEntryAt is the position under p on the open page and its index
// in the whole book.
func shopSpellEntryAt(v ShopScreenView, p image.Point) (SpellEntry, int, bool) {
	if !v.bookOpen() {
		return SpellEntry{}, 0, false
	}
	first := v.townBookFirst()
	var rows controlLayout
	for i, r := range bookCellRects(shopTableRegion.Add(v.layout().BookOffset), shopSpellColumns()) {
		if first+i < len(v.Spells) {
			rows = append(rows, controlRow{id: first + i, rect: r})
		}
	}
	if r, ok := rows.hit(p); ok {
		return v.Spells[r.id], r.id, true
	}
	return SpellEntry{}, 0, false
}

// shopClickActs reports whether a click on c, the second of a double click or
// not, crosses the seam. A pack or trade-table cell answers a double click, as
// the original's grids do (MENU-145, SHOP-226, R2-ENGINE-5012), or a click with
// Shift held (DIV-047); a single click on one moves nothing. The rest answer
// each click; a scroll arrow acts at the press, not here.
func shopClickActs(c ShopControl, double bool) bool {
	return c.Kind != ShopControlPackCell && c.Kind != ShopControlTableCell || c.Shift || double
}

// shopReleaseIsOrigin answers whether release point p names the exact cell a
// drag began on — app.go's own tremor guard, "the release is judged
// against its own origin, not the picture currently on screen" (round-2
// adversarial review, tenth pass, counterexample 1).
//
// A DOLL ORIGIN IS READ AGAINST OrdinaryDollMask, NEVER SlotMask. Once this
// drag has crossed itemLift, `ShopSuppressDoll` (this member's own per-frame
// push) has already recomposed SlotMask with the origin's own slot cleared,
// so `shopGridControlAt`'s own `shopDollHover(v, v.SlotMask)` can never
// answer the origin's own index again for as long as the drag stays armed —
// a release back on the exact pixel the press began on found no slot there
// at all, and the whole gesture (`ShopClick` AND `ShopDrag` alike) was
// silently dropped: the shop's own restatement of the mission's counterexample
// 1. The origin's identity does not change because the drawn picture did;
// OrdinaryDollMask is the mask in force before the drag suppressed anything,
// which is the question this asks.
//
// A NON-DOLL ORIGIN needs no such widening: shelf, pack and table cells carry
// no suppression, so shopGridControlAt's ordinary (possibly doll-suppressed,
// but that is irrelevant off the doll) read already answers correctly.
// bookOpen reports whether the spell book covers the table strip: the view
// asks for it and the layout and the pane have the book.
func (v ShopScreenView) bookOpen() bool { return v.Book && v.bookControl() }

// bookControl reports whether the shop has a book control: the layout has
// the panel and the pane has the book corner.
func (v ShopScreenView) bookControl() bool {
	return v.layout().Character && v.layout().Book && !shopCharacterView(v).NoBook
}

func shopReleaseIsOrigin(v ShopScreenView, origin ShopControl, p image.Point) bool {
	if origin.Kind == ShopControlDoll {
		slot, ok := dollSlotAt(shopDollHover(v, v.OrdinaryDollMask), p)
		return ok && slot == origin.Index
	}
	dest, ok := shopGridControlAt(v, p)
	return ok && dest == origin
}

// ShopWheelRegion names which scrolling region the pointer stands in, so the
// wheel turns what is under it rather than always the same grid (owner,
// docs/divergences DIV-005).
type ShopWheelRegion uint8

const (
	// ShopWheelNone is a pointer over nothing that scrolls. The wheel then
	// moves nothing at all, which is what "the region under the cursor" means
	// where that region has no rows.
	ShopWheelNone ShopWheelRegion = iota
	// ShopWheelShelf is the merchant's rack, top left. It pages by whole rows
	// of two, which is the arrows' own step (SHOP-SCREEN-033).
	ShopWheelShelf
	// ShopWheelPack is the shown member's container, along the bottom. It
	// moves by one place.
	ShopWheelPack
	// ShopWheelTable is the table strip of a layout whose table scrolls. It
	// moves by one place.
	ShopWheelTable
)

// ShopWheelAt is which region the point stands in on the first game's page.
// Its table does not scroll: it holds five places and no more, and the
// original gives it no scroll base at all (SHOP-SCREEN-033).
func ShopWheelAt(p image.Point) ShopWheelRegion { return firstShopLayout.WheelAt(p) }

// ShopHoverLines is the characteristics of the item under the point, and
// whether there is one. It answers only the three grids; every other control
// has no item to describe.
func ShopHoverLines(v ShopScreenView, p image.Point) ([]string, bool) {
	if spell, _, ok := shopSpellEntryAt(v, p); ok {
		// The same availability bit tooltipTarget's own spellbook branch
		// requires (TEXT-HOVERTEXT-052): the Book toggle reuses this popup
		// (DIV-118), so a cell the shown member cannot cast states nothing
		// here either.
		if spell.Unavailable {
			return nil, false
		}
		if len(spell.Info) > 0 {
			return spell.Info, true
		}
		if spell.Name != "" {
			return []string{spell.Name}, true
		}
		return nil, false
	}
	if doll := shopDollHover(v, v.SlotMask); !doll.NoTip {
		if slot, ok := dollSlotAt(doll, p); ok {
			return doll.Lines(slot)
		}
	}
	c, ok := shopScreenControlAt(v, p)
	if !ok {
		return nil, false
	}
	var cell ShopCell
	switch c.Kind {
	case ShopControlShelfCell:
		cell = v.Shelf[c.Index]
	case ShopControlTableCell:
		if v.bookOpen() {
			return nil, false
		}
		cell = v.Table[c.Index]
	case ShopControlPackCell:
		cell = v.Pack[c.Index]
	default:
		return nil, false
	}
	if !cell.Occupied() || len(cell.Info) == 0 {
		return nil, false
	}
	return cell.Info, true
}

// The colours of everything this build paints that no shipped picture covers:
// the unpainted background, the authored corner and the text on both. They are
// inventory.go's own two, reused rather than a third palette invented for one
// more framed box over the same kind of screen.
var (
	shopScreenFill = color.RGBA{R: 0x08, G: 0x09, B: 0x0c, A: 0xff}
	shopTextColor  = color.RGBA{R: 0xe8, G: 0xdc, B: 0xc0, A: 0xff}
	shopDimColor   = color.RGBA{R: 0x70, G: 0x68, B: 0x58, A: 0xff}
	shopMarkColor  = color.RGBA{R: 0xff, G: 0xd0, B: 0x60, A: 0xff}

	// shopShadowColor is what a line drawn straight onto the room picture is
	// offset by one pixel in, so it reads against the floor without a box
	// behind it.
	shopShadowColor = color.RGBA{R: 0x08, G: 0x06, B: 0x04, A: 0xff}
)

// shopPlaqueIndex is which of the seven plaques a stored unit price takes: its
// decimal digit count minus one, clamped to the seventh (SHOP-SCREEN-037).
//
// IT IS A DIGIT COUNT AND NOT A LOGARITHM. The original computes
// floor(log10(price)) in the x87 unit over a value the price clamp holds to
// seven digits, which over that domain is exactly this count; and this package
// may not use floats (the determinism wall's own habit, kept here because an
// integer answer exists).
//
// A PRICE OF 0 OR LESS TAKES THE FIRST PLAQUE. log10 has no value there, and
// the x87 integer-indefinite result the original converts has the low dword 0
// (ITEM-PRICETAG-144, derived): the loop below never runs for such a price.
func shopPlaqueIndex(price int32) int {
	d := 0
	for n := price / 10; n > 0; n /= 10 {
		d++
	}
	if d > 6 {
		d = 6
	}
	return d
}

// drawShopQuantity paints a quantity or purse left-aligned in the ramp over a
// flat shadow. The caller passes font2, the grid painter's font (SHOP-106).
func drawShopQuantity(dst *image.RGBA, font *text.Font, count int64, r image.Rectangle) {
	digits := GroupDigits(count)
	x, y := r.Min.X+10, r.Max.Y-15
	font.DrawFlat(dst, digits, x+shopPriceShadow, y+shopPriceShadow, messageShadowColor)
	font.Draw(dst, digits, x, y, shopPriceInk)
}

// drawShopCell paints one cell: background, picture, quantity, plaque.
//
// A CELL WITH NO ELEMENT PAINTS NOTHING (ShopCell.Occupied's own doc). The
// money element paints backinv.bmp and the coin over it and carries no icon and
// no plaque (SHOP-SCREEN-036 arm a, SHOP-MONEY-048).
//
// EVERY OTHER ELEMENT PAINTS ITS PLAQUE AND FIGURE WHATEVER THE PRICE'S SIGN.
// The original's painter skips only the money element and a quantity of 0
// (ITEM-PRICETAG-144), so a price of 0 or -1 draws the first plaque and its
// number like any other.
func drawShopCell(dst *image.RGBA, art *ShopScreenArt, font, priceFont *text.Font, cell ShopCell, r image.Rectangle, fixedPlaces bool, field *itemStarField) {
	if !cell.Occupied() && !cell.Money && fixedPlaces && art != nil && art.Pack == nil {
		// A CONTAINER'S PLACE IS AN ELEMENT OF QUANTITY ZERO, which is
		// SHOP-SCREEN-036 arm b and draws backinvg.bmp. Only the bottom strip
		// is a container: the shelf grid is a list that scrolls and the table
		// is five places on a painted table, and both of those have their own
		// picture under them. The strip's own region has none — the view fills
		// it flat (SHOP-VIEW-044) — so its places are what makes it read as a
		// row of cells rather than a black band.
		drawPicture(dst, art.Back[ShopBackEmpty], r.Min, dst.Bounds(), pictureOver)
		return
	}
	// The grid painter draws quantity and price in one font, font2 (SHOP-106).
	// Font is the fallback when no font2 resolved.
	if priceFont == nil {
		priceFont = font
	}
	if cell.Money {
		if art != nil {
			drawPicture(dst, art.Back[ShopBackItem], r.Min, dst.Bounds(), pictureOver)
			lightShopCell(dst, r, cell.Selected)
			drawPicture(dst, art.Coin, r.Min, dst.Bounds(), pictureOver)
		}
		if priceFont != nil {
			n := cell.Balance
			if n == 0 {
				n = int64(int32(cell.Count))
			}
			if n > 1 || n < 0 && cell.MoneySigned {
				drawShopQuantity(dst, priceFont, n, r)
			}
		}
		return
	}
	if !cell.Occupied() {
		return
	}
	// Shop order is background, base icon, name, trail, quantity, then the later
	// price layers (ITEM-STARCOMP-100). The +1 y origin is the measured shop
	// painter's own placement; drawItemStarTrail applies only the global clip.
	layers := itemCellLayers{
		Back: func() {
			if art != nil && int(cell.Back) < len(art.Back) {
				drawPicture(dst, art.Back[cell.Back], r.Min, dst.Bounds(), pictureOver)
			}
			lightShopCell(dst, r, cell.Selected)
		},
	}
	if cell.Icon != nil {
		layers.Picture = func() {
			b := cell.Icon.Bounds()
			drawPicture(dst, cell.Icon, image.Pt(r.Min.X+(shopCellSize-b.Dx())/2, r.Min.Y+(shopCellSize-b.Dy())/2), dst.Bounds(), pictureOver)
		}
	}
	if cell.Icon == nil && font != nil {
		layers.Label = func() { drawShopCellText(dst, font, cell.Text, r) }
	}
	if cell.Star && cell.Icon != nil {
		layers.Trail = func() { drawItemStarTrail(dst, image.Pt(r.Min.X, r.Min.Y+1), cell.StarPhase, field) }
	}
	if cell.Count > 1 && priceFont != nil {
		layers.Quantity = func() { drawShopQuantity(dst, priceFont, int64(cell.Count), r) }
	}
	if !cell.Unpriced {
		layers.Plaque = func() { drawShopPlaque(dst, art, priceFont, cell, r) }
	}
	paintItemCell(layers)
}

// ShopCellSide is the side of one cell in pixels.
const ShopCellSide = shopCellSize

// ShopCellPicture is cell alone on a ShopCellSide square, painted as the shop's
// grids paint it, so a page that shows items in cells of its own takes the
// shop's size, frame, picture scale and quantity corner.
func ShopCellPicture(art *ShopScreenArt, font, priceFont *text.Font, cell ShopCell) *image.RGBA {
	pic := image.NewRGBA(image.Rect(0, 0, ShopCellSide, ShopCellSide))
	drawShopCell(pic, art, font, priceFont, cell, pic.Bounds(), false, &itemStarFields[1])
	return pic
}

// drawShopPlaque paints the price plaque and the figure on it (SHOP-SCREEN-037,
// ITEM-PRICETAG-144): the plaque family is the side of the deal, the plaque
// within the family is the digit count of the stored price, which is not the
// figure's on the player's side, and the bitmap is right-aligned to the cell's
// right edge. The figure is painted after the plaque, right-aligned
// so that its pen ends shopPriceRightInset pixels left of the cell's right edge,
// one pixel below the cell's top, in the gold ramp over a flat shadow one pixel
// right and down, as the text renderer draws every line.
// shopTextLine is one name line's height in a text cell; the lines stand
// centred between the price plaque and the quantity.
const shopTextLine = 14

// The lit cell's back is the plain back scaled by shopLitNum/shopLitDen per
// channel, the ratio measured between the original's selected reward cell and
// its unselected ones (about 1.55 on the dark pixels and on the frame).
const (
	shopLitNum = 31
	shopLitDen = 20
)

// lightShopCell brightens the green back of r when lit, keeping its hue.
func lightShopCell(dst *image.RGBA, r image.Rectangle, lit bool) {
	if !lit {
		return
	}
	r = r.Intersect(dst.Bounds())
	scale := func(v uint8) uint8 { return uint8(min(int(v)*shopLitNum/shopLitDen, 255)) }
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if c := dst.RGBAAt(x, y); c.A != 0 {
				dst.SetRGBA(x, y, color.RGBA{scale(c.R), scale(c.G), scale(c.B), c.A})
			}
		}
	}
}

// drawShopCellText draws a text cell's name lines.
func drawShopCellText(dst *image.RGBA, font *text.Font, lines []string, r image.Rectangle) {
	top := r.Min.Y + (r.Dy()-shopTextLine*len(lines))/2
	for n, line := range lines {
		y := top + n*shopTextLine
		DrawTownCaption(dst, font, line, image.Rect(r.Min.X+2, y, r.Max.X-2, y+shopTextLine))
	}
}

func drawShopPlaque(dst *image.RGBA, art *ShopScreenArt, font *text.Font, cell ShopCell, r image.Rectangle) {
	if pic := shopPlaquePicture(art, cell); pic != nil {
		drawPicture(dst, pic, image.Pt(r.Max.X-pic.Bounds().Dx(), r.Min.Y+1), dst.Bounds(), pictureOver)
	}
	if font == nil {
		return
	}
	_, figure := ShopPricePlacement(art, font, cell, r)
	digits := GroupDigits(int64(cell.Price))
	font.DrawFlat(dst, digits, figure.Min.X+shopPriceShadow, figure.Min.Y+shopPriceShadow, messageShadowColor)
	font.Draw(dst, digits, figure.Min.X, figure.Min.Y, shopPriceInk)
}

func shopPlaquePicture(art *ShopScreenArt, cell ShopCell) *image.RGBA {
	if art == nil {
		return nil
	}
	side := 0
	if cell.Mine {
		side = 1
	}
	return art.Plaque[side][shopPlaqueIndex(cell.PlaquePrice)]
}

// ShopPricePlacement is where a priced cell in r draws its plaque's ink and
// its grouped figure in font, in screen coordinates. The figure box begins at
// the text's draw origin, which lies the text's advance left of the pen's end
// (ITEM-PRICETAG-144), and holds every pixel the text paints; its shadow stands
// shopPriceShadow further right and down. The figure box is empty when font is
// nil.
func ShopPricePlacement(art *ShopScreenArt, font *text.Font, cell ShopCell, r image.Rectangle) (ink, figure image.Rectangle) {
	if pic := shopPlaquePicture(art, cell); pic != nil {
		ink = opaqueBounds(pic).Add(image.Pt(r.Max.X-pic.Bounds().Dx(), r.Min.Y+1))
	}
	if font == nil {
		return ink, image.Rectangle{}
	}
	digits := GroupDigits(int64(cell.Price))
	tw, th := font.Measure(digits)
	x, y := r.Max.X-shopPriceRightInset-font.Advance(digits), r.Min.Y+shopPriceTop
	return ink, image.Rect(x, y, x+tw, y+th)
}

// opaqueBounds is the smallest rectangle holding every pixel of pic that is not
// wholly transparent, in pic's own coordinates. An entirely transparent picture
// answers the empty rectangle.
func opaqueBounds(pic *image.RGBA) image.Rectangle {
	if pic == nil {
		return image.Rectangle{}
	}
	b := pic.Bounds()
	out := image.Rectangle{Min: b.Max, Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if pic.RGBAAt(x, y).A == 0 {
				continue
			}
			if x < out.Min.X {
				out.Min.X = x
			}
			if y < out.Min.Y {
				out.Min.Y = y
			}
			if x >= out.Max.X {
				out.Max.X = x + 1
			}
			if y >= out.Max.Y {
				out.Max.Y = y + 1
			}
		}
	}
	if out.Empty() {
		return image.Rectangle{}
	}
	return out
}

// outline draws a one-pixel rectangle, which is how this build marks the chosen
// shelf and the live button under the pointer. Nothing decoded says how the
// original marks either.
func outline(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	if dst == nil || r.Empty() {
		return
	}
	for x := r.Min.X; x < r.Max.X; x++ {
		dst.SetRGBA(x, r.Min.Y, c)
		dst.SetRGBA(x, r.Max.Y-1, c)
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		dst.SetRGBA(r.Min.X, y, c)
		dst.SetRGBA(r.Max.X-1, y, c)
	}
}

// ComposeShopScreen paints the whole 640x480 screen.
//
// hover is where the pointer stands and whether it is on the screen at all;
// the characteristics box is drawn beside it.
func ComposeShopScreen(v ShopScreenView, hover image.Point, hasHover bool, dragIcon *image.RGBA, hasDrag bool) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, shopScreenW, shopScreenH))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: shopScreenFill}, image.Point{}, draw.Src)
	art, l := v.Art, v.layout()

	if art != nil {
		drawPicture(dst, art.Shelf, l.Shelf.Min, dst.Bounds(), pictureOver)
		drawPicture(dst, art.Room, l.Room, dst.Bounds(), pictureOver)
		drawPicture(dst, art.Frame, l.Frame, dst.Bounds(), pictureOver)
		drawPicture(dst, art.Table, l.Table.Min, dst.Bounds(), pictureOver)
		drawPicture(dst, art.Pack, l.Pack.Min, dst.Bounds(), pictureOver)
		// The buttons cover the last 16 columns of the room (R2-ENGINE-7032).
		if v.Scene != nil {
			v.Scene.Paint(dst, "interior")
		}
	}
	panel := shopButtonPanel(v, hover, hasHover)
	panel.drawBody(dst)
	panel.drawButtons(dst, v.ButtonStyle.font(v.Font))
	if art != nil {
		for i, on := range [2]bool{v.ShelfBack, v.ShelfForward} {
			r := [2]image.Rectangle{l.ArrowUp, l.ArrowDown}[i]
			// ShopArrow1 and 2 are the lit pictures, 3 and 4 the dark ones.
			n := i
			switch {
			case v.ShelfGems && !on, !v.ShelfGems && on && !(hasHover && hover.In(r)):
				n += 2
			case !v.ShelfGems && !on:
				continue
			}
			drawPicture(dst, art.Arrow[n], r.Min, dst.Bounds(), pictureOver)
		}
		drawPicture(dst, art.PackCap[0], l.PackLeft.Min, dst.Bounds(), pictureOver)
		drawPicture(dst, art.PackCap[1], l.PackRight.Min, dst.Bounds(), pictureOver)
		for i, on := range [2]bool{v.PackBack, v.PackForward} {
			r := [2]image.Rectangle{l.PackLeft, l.PackRight}[i]
			if on {
				n := i
				if hasHover && hover.In(r) {
					n += 2
				}
				drawPicture(dst, art.PackArrow[n], image.Pt(r.Min.X, r.Min.Y+packArrowDY), dst.Bounds(), pictureOver)
			}
		}
	}
	for i := 0; i < shopShelfN; i++ {
		drawShopCell(dst, art, v.Font, v.PriceFont, v.Shelf[i], l.ShelfCellRect(i), false, &itemStarFields[1])
	}
	for i := 0; i < shopStripN; i++ {
		if !v.bookOpen() {
			drawShopCell(dst, art, v.Font, v.PriceFont, v.Table[i], l.TableCellRect(i), false, &itemStarFields[2])
		}
		drawShopCell(dst, art, v.Font, v.PriceFont, v.Pack[i], l.PackCellRect(i), true, &itemStarFields[3])
	}
	drawTownBook(dst, v)

	// THE DOLL/STATS TOGGLE CHANGES ONLY THE CHARACTER PANE (owner, hotfix: the
	// toggle just toggles the doll and the stats). ComposeShopScreen called
	// drawTownStatisticsSurface here until that report, which filled
	// TownContentRegion, the whole 480x480 left of the screen, with the shell's
	// near-black panel colour and left only the 160-wide character column
	// drawn. 1022 spec B6 moved the statistics card out of that region and into
	// the character pane, and removed the same blanking from the tavern and the
	// school (ComposeTownSurface's own note), but left the shop's own grids
	// suppressed. The shelf, pack, table, buttons, merchant and room art now
	// draw identically in both modes. DrawTownCharacterRegion below is the only
	// thing the mode reaches. DIV-193.
	//
	// The upper widget's second paint went with it: art.Menu and the four
	// button bitmaps are drawn once above, and the repeat here existed only
	// to restore the x=464..480 overlap the blanking had covered.
	character := shopCharacterView(v)

	if l.Character {
		DrawTownCharacterRegion(dst, character)
	}
	if !character.Statistics {
		drawShopMessage(dst, v)
	}

	if hasHover && !v.SuppressHover {
		if lines, ok := ShopHoverLines(v, hover); ok {
			shopHoverTip(v).DrawBeside(dst, v.Font, lines, hover)
		}
	}

	if hasDrag && dragIcon != nil && hasHover {
		b := dragIcon.Bounds()
		drawPicture(dst, dragIcon, image.Pt(hover.X-b.Dx()/2, hover.Y-b.Dy()/2), dst.Bounds(), pictureOver)
	}

	// The tip panel draws LAST, over everything this function has drawn
	// above including the statistics surface's own content and any drag
	// icon (1018 spec behaviour 1, "draws over the screen's other content
	// and takes input before it") — the opposite of the retired drawShopTip,
	// which the room's furniture blits and a statistics view could both
	// paint over with no gate of their own.
	ComposeTipPanel(dst, v.TipPanel)
	return dst
}

// shopPanel is the shop's four-button composition (SHOP-SCREEN-035):
// shopmenu.bmp over TownWideUpperRegion and four plaques whose bitmaps draw
// only while pressed and hovered (TOWN-260). The four-command tavern takes it
// whole (DIV-483).
var shopPanel = panelComposition{Body: shopButtonRegion, BodyOver: true, Plaques: shopButtonRects[:],
	FitLine: true, Ink: plaqueCommandInk}

func (v *ShopScreenView) buttonLabels() [4]string {
	return [4]string{v.Words.ShopUndo, v.Words.ShopBuy, v.Words.ShopSell, v.Words.ShopExit}
}

// shopButtonPanel places each command's caption above its total.
func shopButtonPanel(v ShopScreenView, hover image.Point, hasHover bool) buttonPanel {
	var art panelArt
	if v.Art != nil {
		if v.Art.Menu != nil {
			art.Body = v.Art.Menu
		}
		art.Plaques = make([][2]image.Image, len(shopButtonRects))
		for i, pic := range v.Art.Button {
			if pic != nil {
				art.Plaques[i][1] = pic
			}
		}
	}
	labels := v.buttonLabels()
	numbers := [4]int64{v.Purse, v.Buy, v.Sell, v.Total}
	if v.BuyDebit {
		numbers[1] = -numbers[1]
	}
	l := v.layout()
	buttons := make([]panelButton, len(l.Button))
	for i, r := range l.Button {
		b := &buttons[i]
		b.Captions = []string{labels[i], GroupDigits(numbers[i])}
		if v.ButtonStyle.oneLine(i) {
			// SHOP-050: the caption and the number joined as one string.
			b.Captions = []string{labels[i] + " " + b.Captions[1]}
		}
		b.Hover = hasHover && hover.In(r)
		b.Inside, b.Disabled = b.Hover, v.ButtonStyle.disabled(v.Live[i])
		b.Pressed = v.Press == (ShopControl{Kind: ShopControlButton, Index: i})
	}
	comp := shopPanel
	comp.Body, comp.Plaques, comp.LabelShift, comp.ValueShift = l.Buttons, l.Button[:], l.LabelOffset[:], l.ValueOffset[:]
	comp.CentreCaptions = l.CentreCaptions
	comp.Ink = v.ButtonStyle.plaqueInk(comp.Ink)
	v.ButtonStyle.shift(&comp)
	return buildButtonPanel(comp, art, buttons)
}

// shopMessageRect is where the answer to the last press is written: the bottom
// of the tip widget's own rect, which is panel-relative (0,162,312,298) inside
// the merchant panel and so (164,162)-(476,298) on the frame (SHOP-TIP-045).
// The room picture's stone floor is what lies under it.
var shopMessageRect = image.Rect(169, 283, 476, 298)

// drawShopMessage writes the front end's own last line over the room's floor,
// with a one-pixel shadow rather than a box: a filled box here would be a new
// dark rectangle on a screen whose whole complaint was dark rectangles.
func drawShopMessage(dst *image.RGBA, v ShopScreenView) {
	if v.Font == nil || v.Msg == "" {
		return
	}
	s, l := v.Msg, v.layout()
	for {
		w, _ := v.Font.Measure(s)
		if w <= l.Message.Dx() || len(s) <= 1 {
			break
		}
		s = s[:len(s)-1]
	}
	w, _ := v.Font.Measure(s)
	x := l.Message.Min.X + (l.Message.Dx()-w)/2
	v.Font.Draw(dst, s, x+1, l.Message.Min.Y+1, shopShadowColor)
	v.Font.Draw(dst, s, x, l.Message.Min.Y, shopTextColor)
}

// shopTipLines splits s into lines that each measure no wider than width under
// font, breaking only between words. A run with no spaces at all, or a single
// word wider than width on its own, is returned as one line rather than cut
// mid-glyph: this build has no hyphenation rule to reproduce or author.
func shopTipLines(font *text.Font, s string, width int) []string {
	return shopTipRule.plain(lineBox{Measure: boxOf(font), Width: width}, s)
}

// drawShopChevron paints one picker rect: a framed box with a triangle pointing
// the way it steps. A picker with one member to show is drawn dim and its press
// moves nothing.
// drawShopChevron draws the prev/next control's own outline and its
// direction triangle. fill draws the outline's own opaque interior first
// (invFill), matching this function's original behaviour; a caller whose
// control now sits over shipped art passes false instead (round-2
// adversarial review, owner item: the near-black control boxes now sitting
// on shipped art — townCharacterPrev/townCharacterNext, drawn over
// DrawTownCharacterRegion's own shipped body/seam since this story, no
// longer over the authored townShellPanel fill that used to sit under
// everything there).
func drawShopChevron(dst *image.RGBA, r image.Rectangle, dir int, live, fill bool) {
	if fill {
		drawFrame(dst, panelFrame(r, invFill, invBorder))
	} else {
		drawFrame(dst, frameSpec{Kind: frameOutline, Rect: r, Border: invBorder})
	}
	c := shopDimColor
	if live {
		c = shopMarkColor
	}
	box := r.Inset(8)
	mid := (box.Min.Y + box.Max.Y) / 2
	for i := 0; i < box.Dx(); i++ {
		// i counts away from the apex, which stands at the edge the press
		// moves towards, so the triangle points the way it steps.
		x := box.Max.X - 1 - i
		if dir < 0 {
			x = box.Min.X + i
		}
		for y := mid - i/2; y <= mid+i/2; y++ {
			if image.Pt(x, y).In(box) {
				dst.SetRGBA(x, y, c)
			}
		}
	}
}
