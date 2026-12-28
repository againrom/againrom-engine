package game

import (
	"fmt"
	"image"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The shop screen's own state and the view it hands across the seam (second
// round).
//
// THE SCREEN OWNS NO TRADE STATE. Which shelf is chosen and how far the two
// grids have been scrolled are presentation, and they live on the town screen
// beside the conversation's own; the shelves, the table and the purse are the
// model's and are read through Shop exactly as the row list read them.

// shopNoShelf is shopChosen's value while no shelf has been clicked, which is
// the state the room is entered in (SHOP-SCREEN-034: view+0x132 is 0x64, outside
// the four, until a shelf is opened).
const shopNoShelf = -1

// shopShelfCols is how many columns the shelf grid has, and so how many cells
// one scroll step moves (SHOP-SCREEN-031's two columns of three, and
// SHOP-SCREEN-033's doubled step). It is spelt here as well as in pkg/ui
// because the two tiers may not share a constant: one owns the geometry, the
// other owns the scroll base.
const shopShelfCols = 2

// shopRoomShelves pairs each of the four rectangles in the merchant's room with
// the shelf this build stocks behind it.
//
// WHICH RECTANGLE HOLDS WHICH KIND IS NOT DECODED. SHOP-SHELF-047 gives four
// hit rectangles and says nothing about their contents.
//
// THE INDEX IS THE HIT RECT'S INDEX (SHOP-SHELF-047), which is not the order
// the four rectangles are stored in and not the order they are drawn in. Hit
// rect 0 is the room's lower right, 1 the lower left, 2 the upper right and 3
// the upper left; the shipped animation folder for i is `4 - i`. The pairing
// below is read off the shipped room picture by what is drawn inside each
// rectangle: consumables upper left, magic upper right, weapons lower left,
// armour lower right. The owner-directed fourth shelf currently contains
// books; scrolls and potions remain outside its model.
// shopRack is a rack of the room: the shelf it shows, whether it is stocked
// and its name.
type shopRack struct {
	shelf   ShopShelf
	stocked bool
	name    string
}

var shopRoomShelves = [4]shopRack{
	{ShelfArmour, true, "armour"},
	{ShelfWeapons, true, "weapons"},
	{ShelfMagic, true, "magic"},
	{ShelfBooks, true, ""},
}

func shopRoomShelfName(room int, table *mapload.Table) string {
	if room < 0 || room >= len(shopRoomShelves) {
		return ""
	}
	if shopRoomShelves[room].shelf == ShelfBooks {
		return shopBookLabel(table)
	}
	return shopRoomShelves[room].name
}

// Open the first stocked shelf on entry: armour, weapons, magic, then books.
func (t *shopController) openStockedShopShelf() {
	t.shopChosen, t.shopShelf, t.shelfBase = shopNoShelf, ShelfArmour, 0
	for i, room := range t.rack() {
		if room.stocked && len(t.deal().Shelf(room.shelf)) > 0 {
			t.shopChosen, t.shopShelf = i, room.shelf
			return
		}
	}
}

func (t *shopController) shelfGrid() (string, []ShopItem) {
	if t.shopChosen < 0 || t.shopChosen >= len(t.rack()) {
		return "", nil
	}
	room, name := t.rack()[t.shopChosen], t.rackName(t.shopChosen)
	if !room.stocked || t.shopCovered() {
		return name, nil
	}
	return name, t.deal().Shelf(room.shelf)
}

// AtTownShop is on townscreen.go; ShopScreen and ShopClick complete the seam.

func (t *shopController) ShopScreen() ui.ShopScreenView {
	v := ui.ShopScreenView{Chosen: shopNoShelf}
	if t == nil {
		return v
	}
	v.Font = t.in.Font.Value()
	v.PriceFont = t.in.missionCardFont()
	v.Words = t.in.Words

	shop := t.deal()
	funds := int64(t.sess.Town.Gold())
	purse := t.displayPurse(funds)
	buy, sell := t.shownShopTotals()
	v.Purse, v.Buy, v.Sell = purse, buy, sell
	// The Exit plaque is the sum of the three plaques (R2-ENGINE-568).
	v.Total = purse + sell - buy

	// Buy and Sell accept a press even on an empty table. The transaction
	// owns affordability checks and the empty-table no-op.
	table := shop.Table()
	v.Live = [4]bool{len(table) > 0, true, true, true}

	// The shelf grid. Nothing is shown until a rectangle in the room has been
	// clicked, which is the original's own no-shelf-open state.
	v.Chosen = t.shopChosen
	v.ShelfOffset = t.shelfBase
	v.ShelfGems = t.pageRules().ShelfGems
	v.ShelfBack, v.ShelfForward = t.shelfBase > 0, t.shelfCanTurnForward()
	stacks := t.shopPackStacks()
	t.packBase = min(t.packBase, packScrollOf(len(stacks)))
	v.PackOffset = t.packBase
	v.PackBack, v.PackForward = t.packBase > 0, t.packBase < packScrollOf(len(stacks))
	var items []ShopItem
	v.ShelfName, items = t.shelfGrid()
	for i := range v.Shelf {
		k := t.shelfBase + i
		if k < 0 || k >= len(items) || sim.EmptyShopPlace(items[k].Count) {
			v.Shelf[i].Emptied = k >= 0 && k < len(items)
			continue
		}
		v.Shelf[i] = t.labelled(t.shopShelfCell(items[k], intmath.Clamp32(funds)), items[k].Instance())
	}

	t.tableBase = min(max(t.tableBase, 0), t.tableScrollMax())
	v.TableOffset = t.tableBase
	for i := range v.Table {
		if k := t.tableBase + i; k < len(table) {
			v.Table[i] = t.labelled(t.shopPlaceCell(table[k]), table[k].ShopItem.Instance())
		}
	}

	// THE BOTTOM STRIP IS THE SHOWN MEMBER'S OWN CONTAINER, not a party-wide
	// one (SHOP-PICKER-043), and one of its elements is the money element: an
	// element whose own +0x6 is 0xffff, whose quantity is re-read from the
	// campaign's gold and which draws the coin over backinv.bmp
	// (SHOP-SCREEN-036 arm a, SHOP-MONEY-048). It scrolls with the list, so it
	// leaves the strip when the strip is turned past it. It is the list's
	// first element, or its last where the room's rules say so (packStack).
	moneyCell := -1
	for i := 0; i < len(v.Pack); i++ {
		k := t.packStackOf(i, len(stacks))
		switch {
		case k == -1:
			moneyCell = i
			v.Pack[i] = ui.ShopCell{Money: true, MoneySigned: t.pageRules().MoneySigned, Count: sim.PurseWord(purse), Balance: purse}
		case k >= 0 && k < len(stacks):
			v.Pack[i] = t.labelled(t.shopPackCell(stacks[k]), stacks[k].Instance())
		}
	}

	party := t.shopParty()
	v.Member, v.MemberCount = townPickerPosition(party, t.shopMemberIndex())
	if i := t.shopMemberIndex(); i < len(party) {
		v.Figure = t.shopFigure(i)
		if i < len(t.shopFigureMasks) {
			v.SlotMask = t.shopFigureMasks[i]
			// OrdinaryDollMask NEVER TAKES THE SUPPRESSED SUBSTITUTION BELOW (round-2
			// adversarial review, tenth pass, counterexample 1): shopReleaseIsOrigin
			// (pkg/ui) reads this to ask whether a release names the drag's own
			// origin slot, a question the suppressed mask can never answer true for
			// that slot once the drag has armed.
			v.OrdinaryDollMask = t.shopFigureMasks[i]
		}
		v.Extra = t.in.positionCells(party[i], t.shopItemIcon)
		for n := range sim.Worn(&v.SlotInfo) {
			if item, ok := t.shopEquippedItem(i, n+1); ok && !item.Empty() {
				v.SlotHeld[n] = t.shopSlotHeld(n + 1)
				v.SlotInfo[n] = itemInstanceInfoLines(item, t.in.Table, t.in.Words)
				v.SlotIcon[n] = t.shopItemIcon(item)
			}
		}
		// The suppressed picture stands in for the ordinary one only for the
		// member the drag lifts a slot off, and only once refreshShopDrag has
		// composed one. It is applied after the room's dress step below, which
		// may set the figure and mask and would otherwise draw the item back.
		// A picker step does not recompose the faces, so the member guard
		// below is reachable through ShopSuppressDoll then shopStepMember
		// (TestShopScreenNeverSubstitutesAnotherMembersSuppressedFigure).
	}
	if t.shop.dress != nil {
		t.shop.dress(&v)
	}
	if t.row.dragGold && moneyCell >= 0 && v.Art != nil {
		v.Pack[moneyCell].Icon = v.Art.Coin
	}
	if i := t.shopMemberIndex(); i < len(party) && i == t.shopSuppressMember && t.shopSuppressSlot != 0 && t.shopSuppressFigure != nil {
		v.Figure = t.shopSuppressFigure
		v.SlotMask = t.shopSuppressMask
	}
	// The drag preview changes only the picture. heroPane resolves
	// canonical statistics and equipment, so copying the suppressed figure
	// into that view makes the doll look unequipped while its numbers remain
	// unchanged until ShopDrag actually commits the move.
	v.Character.Figure = v.Figure
	t.fillTownBook(&v)
	return v
}

func (t *shopController) fillTownBook(v *ui.ShopScreenView) {
	party := t.shopParty()
	v.Book = t.shopBook
	if v.Book {
		v.Spells, v.SpellCatalog = t.townBookEntries(party)
		v.BookPage = t.shopBookPage
	}
}

// townBookEntries is the shown member's book, every position of it.
func (t *shopController) townBookEntries(party []mapload.PartyMember) ([]ui.SpellEntry, bool) {
	if len(party) == 0 {
		return nil, false
	}
	member := party[t.shopMemberIndex()]
	d, _, _ := mapload.PartySpawnWithTable(member, t.in.Table)
	e := sim.Entity{KnownSpells: member.KnownSpells, Book: member.Book, Mind: d.Mind, Spirit: d.Spirit,
		Skill: d.Skill, SkillXP: d.SkillXP}
	names := spellNamesFrom(t.in.Table, t.in.Words.SpellBookNames)
	ground := spellBookRows(t.in.Table)
	rows := spellBookOrder(t.in.Table, ground)
	spells, catalog := selectedSpellbook(mapload.SpellGameOf(t.in.Table), mapload.TableRules(t.in.Table), []sim.Entity{e}, mapload.SpellRules(t.in.Table), names, t.in.Words, t.shopSpellIcon, rows)
	if catalog {
		markMovedSpells(spells, rows, ground, modSpellIcons(t.in.Table))
		return spells, true
	}
	return spellbookOf(mapload.SpellGameOf(t.in.Table), mapload.TableRules(t.in.Table), e, mapload.SpellRules(t.in.Table), names, t.in.Words, t.shopSpellIcon, spellBookRows(t.in.Table)), false
}

// turnTownBook shows page of the open book and names it on the message line;
// a book of one page says nothing, as before.
func (t *shopController) turnTownBook(page int) ui.TownAction {
	spells, _ := t.townBookEntries(t.shopParty())
	pages := ui.TownBookPages(len(spells))
	t.shopBookPage = page % pages
	if pages < 2 {
		return ui.TownAction{}
	}
	return ui.TownAction{Msg: fmt.Sprintf(t.in.Words.Engine.Text("town.book.page"), t.shopBookPage+1, pages)}
}

// shopEquippedCode is member i's own code in equipment slot n (1..12),
// shopWornSlots' own read restated as a value rather than a pointer, so
// ShopScreen's own SlotInfo loop above can build itemInfoLines' own
// characteristics for whatever the doll — the ordinary one, not the
// suppressed picture — currently wears.
//
// SLOT 1 GOES THROUGH shopSlot1Code (round-2 adversarial review,
// counterexample 1), not the raw array alone: composeShopFaces already draws
// slot 1 with member.Weapon's own fallback whenever the array itself reads
// empty, and this was the one reader that disagreed with the picture —
// SlotInfo and SlotIcon both answered nothing for a slot the figure and mask
// both named, so a shop doll drawn wearing a weapon through the fallback had
// no hover text and no drag icon over that slot.
func (t *shopController) shopEquippedCode(i, n int) (data.ItemCode, bool) {
	item, ok := t.shopEquippedItem(i, n)
	return mapload.CodeOf(item), ok
}

func (t *shopController) shopEquippedItem(i, n int) (sim.ItemInstance, bool) {
	if n > sim.EquipSlots {
		if p := t.shopPartyMember(i); p != nil {
			x := sim.Positioned(p.Positions, n)
			return x, !x.Empty()
		}
	}
	if n < 1 || n > sim.EquipSlots {
		return sim.ItemInstance{}, false
	}
	worn := t.shopWornItemSlots(i)
	if worn == nil {
		return sim.ItemInstance{}, false
	}
	item := worn[n-1].Clone()
	if n == 1 && item.Empty() {
		if code, ok := t.shopWeaponFallbackCode(i); ok {
			item = mapload.MakeItem(code, t.in.Table)
		}
	}
	return item, true
}

// speechOf says whether the gesture that begins takes a ware from the shelf to
// the counter, clicked or dropped: the merchant of the second game speaks of
// such a ware alone (R2-ENGINE-6084). The returned call ends the gesture.
func (t *shopController) speechOf(ware bool) func() {
	previous := t.speechTableRelease
	t.speechTableRelease = ware
	return func() { t.speechTableRelease = previous }
}

// ShopDrag uses the existing shop surfaces and transaction adapters. Pack
// pairs share the simulation's quantity and merge decision. Trade staging
// passes the release's Shift modifier to its existing one/whole operation.
// A miss or same-cell release leaves every item at its origin.
func (t *shopController) ShopDrag(from, to ui.ShopControl) ui.TownAction {
	if !t.shownRoom() || t.purse.lifting || t.row.wornFixed && (from.Kind == ui.ShopControlDoll || to.Kind == ui.ShopControlDoll) {
		return ui.TownAction{}
	}
	defer t.speechOf(from.Kind == ui.ShopControlShelfCell && to.Kind == ui.ShopControlTableCell)()
	onFigure := from.Kind == ui.ShopControlDoll || to.Kind == ui.ShopControlDoll
	before, sell := t.shopTableUnits(), t.shopDragStages(from, to.Kind)
	at, base := t.tableDrop(to), t.tableBase
	a := t.shopTableSounds(from.Kind == ui.ShopControlTableCell && !onFigure, onFigure, func() ui.TownAction { return t.shopDrag(from, to, at...) })
	if len(at) != 0 {
		// The lot stands under the pointer, so the strip stays.
		t.tableBase = base
	}
	if sell && t.shopTableUnits() <= before {
		// The table took nothing: the item is back at its origin (SHOP-309).
		t.play("drop-refused")
	}
	return a
}

func (t *shopController) displayPurse(funds int64) int64 {
	if t.purse.base != funds {
		t.purse.base, t.purse.extra, t.purse.held = funds, 0, 0
	}
	return funds + t.purse.extra
}

func (t *shopController) purseCell(c ui.ShopControl) bool {
	return t.row.dragGold && c.Kind == ui.ShopControlPackCell && t.packStack(c.Index) == -1
}

// ShopLift sounds the pick of a drag as it takes a place off the table, and
// the drop, with the keeper's response, when the drag ends and the table is as
// it was: the thing went back (SHOP-116, SHOP-SOUND-135, R2-ENGINE-6084).
func (t *shopController) ShopLift(from ui.ShopControl, up bool) {
	if t.sess == nil || t.deal() == nil {
		return
	}
	shop := t.deal()
	lifted := shop.lifted
	shop.lifted = nil
	if !up && t.purse.lifting {
		t.purse.extra += t.purse.held
		t.purse.lifting, t.purse.held = false, 0
		return
	}
	if !t.shownRoom() {
		return
	}
	if up && t.purseCell(from) {
		amount := t.displayPurse(int64(t.sess.Town.Gold()))
		if !from.Shift {
			amount = min(amount, 1)
		}
		t.purse.held, t.purse.lifting = amount, true
		return
	}
	table := shop.Table()
	if !up {
		if lifted != nil && slices.EqualFunc(lifted, table, shopSamePlace) {
			t.say(lifted[shop.liftedAt].ShopItem, lifted[shop.liftedAt].Mine)
			t.play("table-drop")
		}
		return
	}
	if at := t.tableBase + from.Index; from.Kind == ui.ShopControlTableCell && at >= 0 && at < len(table) {
		shop.lifted, shop.liftedAt = slices.Clone(table), at
		t.play("table-pick")
	}
}

// shopDragStages reports whether a drag from a cell to a grid carries an item
// to the trade table; an empty cell carries none.
func (t *shopController) shopDragStages(from ui.ShopControl, to ui.ShopControlKind) bool {
	switch from.Kind {
	case ui.ShopControlDoll:
		return to == ui.ShopControlTableCell || to == ui.ShopControlShelfCell
	case ui.ShopControlPackCell:
		i := t.packStack(from.Index)
		return (to == ui.ShopControlTableCell || to == ui.ShopControlShelfCell) && i >= 0 && i < len(t.shopPackStacks())
	case ui.ShopControlShelfCell:
		if t.shopChosen < 0 || t.shopChosen >= len(t.rack()) || !t.rack()[t.shopChosen].stocked {
			return false
		}
		shelf := t.deal().Shelf(t.rack()[t.shopChosen].shelf)
		return (to == ui.ShopControlTableCell || to == ui.ShopControlPackCell) && t.shelfBase+from.Index < len(shelf) && !sim.EmptyShopPlace(shelf[t.shelfBase+from.Index].Count)
	}
	return false
}

// shopTableSounds runs one shop gesture with the trade table's sounds: a
// pick from the table requests its pick sound before the take, which stands
// when the take refuses; a gesture that puts units on the table requests its
// drop sound after them (SHOP-SOUND-135). A gesture that ends or starts on
// the figure (onFigure) requests the figure's sound instead of the table's:
// doll-on when the shown member wears more or other items after it, doll-off
// when he wears fewer. A drag's pick sounded when it lifted (ShopLift).
func (t *shopController) shopTableSounds(pick, onFigure bool, act func() ui.TownAction) ui.TownAction {
	if pick && (t.deal() == nil || t.deal().lifted == nil) {
		t.play("table-pick")
	}
	before, places := t.shopTableUnits(), t.shopTablePlaces()
	member, wornBefore := t.shopMemberIndex(), t.shopWornSnapshot()
	positions := func() []sim.Position {
		if t.shownRoom() && t.sess != nil {
			if m := t.shopPartyMember(member); m != nil {
				return m.Positions
			}
		}
		return nil
	}
	previous := positions()
	a := t.row.settle(act)
	if !pick && !onFigure && t.shopTableUnits() > before {
		t.play("table-drop")
	}
	if wornAfter := t.shopWornSnapshot(); t.shopMemberIndex() == member {
		shopDollSounds.play(decideDollChange(wornBefore, wornAfter, shopDollSounds.mixed, previous, positions()), t.play, func(string) {})
	}
	if t.shopTablePlaces() > places {
		// A new place shows: the strip turns to the last one.
		t.tableBase = t.tableScrollMax()
	}
	return a
}

// shopWornSnapshot is what the shown member wears now, as the figure shows it.
func (t *shopController) shopWornSnapshot() (out [sim.EquipSlots]sim.ItemInstance) {
	if !t.shownRoom() || t.sess == nil {
		return out
	}
	i := t.shopMemberIndex()
	for at := range sim.Worn(&out) {
		if item, ok := t.shopEquippedItem(i, at+1); ok && !item.Empty() {
			out[at] = item
		}
	}
	return out
}

func (t *shopController) shopTablePlaces() int {
	if t.sess == nil || t.deal() == nil {
		return 0
	}
	return len(t.deal().Table())
}

func (t *shopController) shopTableUnits() int64 {
	if t.sess == nil || t.deal() == nil {
		return 0
	}
	var n int64
	for _, p := range t.deal().Table() {
		n += int64(p.ShopItem.Count)
	}
	return n
}

// ShopPress requests the press sounds of the shop's buttons and arrows:
// Undo on button 0, Out on button 3, Scroll on the shelf and backpack
// arrows (SHOP-SOUND-136, SHOP-SOUND-138). Buttons 1 and 2 request nothing
// on the press.
func (t *shopController) ShopPress(c ui.ShopControl) {
	if !t.shownRoom() {
		return
	}
	switch c.Kind {
	case ui.ShopControlButton:
		if c.Index == 0 || c.Index == 3 {
			t.play(fmt.Sprintf("button-press-%d", c.Index))
		}
	case ui.ShopControlArrowUp, ui.ShopControlArrowDown:
		t.play("shelf-arrow")
	case ui.ShopControlPackLeft, ui.ShopControlPackRight:
		t.play("pack-arrow")
	}
}

func (t *shopController) shopDrag(from, to ui.ShopControl, at ...int) ui.TownAction {
	switch {
	case from.Kind == ui.ShopControlPackCell && to.Kind == ui.ShopControlPackCell:
		return t.shopMoveWithinPack(t.packStack(from.Index), t.packDropStack(to.Index), from.Shift)
	case from.Kind == ui.ShopControlPackCell && to.Kind == ui.ShopControlDoll:
		return t.shopEquipFromPack(from.Index)
	case from.Kind == ui.ShopControlShelfCell && to.Kind == ui.ShopControlDoll:
		// Shelf stamp: the release returns it (SHOP-098).
		return ui.TownAction{}
	case from.Kind == ui.ShopControlDoll && to.Kind == ui.ShopControlPackCell:
		return t.shopUnequipDoll(from.Index+1, t.packDropStack(to.Index))
	case from.Kind == ui.ShopControlDoll && (to.Kind == ui.ShopControlShelfCell || to.Kind == ui.ShopControlTableCell):
		return t.shopUnequipToTable(from.Index+1, at...)
	case from.Kind == ui.ShopControlPackCell && (to.Kind == ui.ShopControlTableCell || to.Kind == ui.ShopControlShelfCell):
		// A shelf's stock is the server's, so an own item released over it is
		// laid on the table, as on the table itself (ITEM-CMD-007).
		return t.shopFromPack(t.packStack(from.Index), from.Shift, at...)
	case from.Kind == ui.ShopControlShelfCell && (to.Kind == ui.ShopControlTableCell || to.Kind == ui.ShopControlPackCell):
		// A ware released over the pack is laid on the table too: it enters the
		// pack with the purchase alone.
		return t.shopClickShelfCell(from.Index, from.Shift, at...)
	case from.Kind == ui.ShopControlTableCell && (to.Kind == ui.ShopControlPackCell || to.Kind == ui.ShopControlShelfCell):
		return t.shopOffTable(t.tableBase+from.Index, from.Shift)
	case from.Kind == ui.ShopControlTableCell && to.Kind == ui.ShopControlDoll:
		// A merchant-owned place keeps its shelf stamp and stays (DIV-1668).
		i := t.tableBase + from.Index
		if table := t.deal().Table(); i < 0 || i >= len(table) || !table[i].Mine {
			return ui.TownAction{}
		}
		return t.shopEquipFromTable(i)
	}
	return ui.TownAction{}
}

// ShopSuppressDoll is the shop's own per-frame push (1005 round 2,
// world.go's own refreshDollDrag): slot is 1-based, 0 for none, and a call
// naming the same slot already in force costs one compare and no recompose,
// refreshDollDrag's own guard restated.
func (t *shopController) ShopSuppressDoll(slot int) {
	if !t.shownRoom() {
		return
	}
	t.refreshShopDrag(slot)
}

// refreshShopDrag is ShopSuppressDoll's own act: it recomposes the shown
// member's figure with slot's code cleared, caches it, and does nothing at
// all where the slot named has not changed since the last call.
//
// THE EQUIPMENT IT COMPOSES FROM MUST MATCH composeShopFaces' OWN BUILD
// (round-2 adversarial review, item 4): the `member.Weapon` slot-1 fallback
// below is composeShopFaces' own line, restated. Its absence was a
// divergence between the ordinary figure (built with the fallback) and the
// suppressed one (built without it) for any member whose worn set leaves
// slot 1 empty and who carries a weapon anyway — `rosterTemplate`
// (pkg/mapload/spawn.go) builds exactly such a companion. A drag on any
// OTHER slot of that member would have suppressed a figure missing the
// weapon layer the ordinary figure still shows, the disagreement
// between a hit test and a drawn pixel.
func (t *shopController) refreshShopDrag(want int) {
	if want == t.shopSuppressSlot {
		return
	}
	t.shopSuppressSlot = want
	if want == 0 {
		t.shopSuppressFigure, t.shopSuppressMask = nil, nil
		return
	}
	i := t.shopMemberIndex()
	party := t.shopParty()
	if i < 0 || i >= len(party) {
		return
	}
	t.shopSuppressMember = i
	// The lifted figure is composed by the builder that composes the ordinary
	// one, with the slot cleared, so the two cannot disagree on fallback weapon,
	// layers or body.
	member := party[i]
	composed := t.in.composeMemberFace(&member, uint32(i+1), func() (data.ItemCode, bool) { return t.shopWeaponFallbackCode(i) }, want, t.row.missionDoll())
	t.shopSuppressFigure, t.shopSuppressMask = composed.Figure, composed.SlotMask
}

// shopMemberIndex is which member the character panel shows and whose container
// the bottom strip is bound to. It is clamped to the roster on every read, so a
// party that shrank between two frames cannot leave it pointing past the end,
// and it never rests on a tavern hire while the party holds anyone else
// (townPickerIndex). A detached holder is the stored member as it is.
func (t *shopController) shopMemberIndex() int {
	party := t.shopParty()
	if t.detachedHolder && t.shopMember >= 0 && t.shopMember < len(party) {
		return t.shopMember
	}
	return townPickerIndex(party, t.shopMember)
}

// clampTownMember keeps the one town-wide character selection valid after a
// roster mutation. The historical field name predates the shared shell; the
// value now deliberately survives movement between every town room.
func (t *shopController) clampTownMember() {
	if t == nil {
		return
	}
	t.shopMember = t.shopMemberIndex()
}

// shopStepMember moves the picker by one, wrapping at both ends
// (SHOP-PICKER-043: next resets to 0 at the roster's upper bound, previous takes
// the last index when already at 0). The roster is the members a picker stands
// on, so a tavern hire in the party is stepped over (townPickerMembers).
//
// ONE PRESS MOVES THE FIGURE AND THE STRIP TOGETHER, which is the original's own
// single routine: it binds the backpack grid to the new member's own container
// and marks the figure for recomposition in the same eight steps. Here that is
// the index, the place the new member's strip stood at, and the composed
// figure taken from the cache the room filled on the way in.
func (t *shopController) shopStepMember(step int) ui.TownAction {
	return t.stepMemberOver(t.shopParty(), step)
}

// stepMemberOver is shopStepMember over the party a picker shows: the shop's
// customers, or a room pane's party, which is the campaign's.
func (t *shopController) stepMemberOver(party []mapload.PartyMember, step int) ui.TownAction {
	roster := townPickerMembers(party)
	n := len(roster)
	if n <= 1 {
		return ui.TownAction{}
	}
	previous := townPickerIndex(party, t.shopMember)
	at := slices.Index(roster, previous)
	if at < 0 {
		at = 0
	}
	to := (at + step%n + n) % n
	i := roster[to]
	t.shopMember = i
	t.packBase = t.packPlace()
	if t.shop.stepped != nil {
		t.shop.stepped(party[previous], party[i])
	}
	name := party[i].Name
	if name == "" {
		name = fmt.Sprintf("member %d", to+1)
	}
	return ui.TownInfo(fmt.Sprintf("showing %s", name))
}

// shopDollHover is member i's doll slot map and the item information lines of
// each slot the member wears: the lines the shop's own SlotInfo carries, for a
// screen that shows the same doll without the shop's drag.
//
// IT READS THE PARTY AND CHANGES NOTHING. shopEquippedItem fills the member's
// worn items from the worn codes it finds unfilled, which is right in the
// shop's own paint and wrong in a room whose paint must leave the town's saved
// state alone, so the worn items are resolved here on a copy.
func (t *shopController) shopDollHover(i int) (*ui.SlotMask, [sim.EquipSlots][]string) {
	var info [sim.EquipSlots][]string
	if i < 0 || i >= len(t.shopFigureMasks) {
		return nil, info
	}
	m := t.shopPartyMember(i)
	if m == nil {
		return t.shopFigureMasks[i], info
	}
	return t.shopFigureMasks[i], t.in.wornItemLines(*m, func() (data.ItemCode, bool) { return t.shopWeaponFallbackCode(i) })
}

func (in *InstallResources) positionCells(m mapload.PartyMember, icon func(sim.ItemInstance) *image.RGBA) []ui.WornCell {
	var out []ui.WornCell
	for _, p := range m.Positions {
		out = append(out, ui.WornCell{Slot: p.Slot, Icon: icon(p.Item), Info: itemInstanceInfoLines(p.Item, in.Table, in.Words)})
	}
	return out
}

// wornGoods are the small cells of m's figure, info the text of his twelve
// slots; fallback is wornItemLines'.
func (t *shopController) wornGoods(m mapload.PartyMember, info [sim.EquipSlots][]string, fallback func() (data.ItemCode, bool)) ui.WornGoods {
	if len(m.Positions) == 0 {
		return ui.WornGoods{}
	}
	g := ui.WornGoods{Info: info, Extra: t.in.positionCells(m, t.shopItemIcon)}
	items := mapload.MemberItemEquipment(m, t.in.Table)
	if items[0].Empty() && fallback != nil {
		if code, ok := fallback(); ok {
			items[0] = mapload.MakeItem(code, t.in.Table)
		}
	}
	for i, item := range sim.Worn(&items) {
		if !item.Empty() {
			g.Icon[i] = t.shopItemIcon(item)
		}
	}
	return g
}

// wornItemLines is the item information lines of each slot m wears, read
// from his worn items, else his worn codes; fallback is his slot-1 code while
// slot 1 is empty.
func (in *InstallResources) wornItemLines(m mapload.PartyMember, fallback func() (data.ItemCode, bool)) [sim.EquipSlots][]string {
	var info [sim.EquipSlots][]string
	var items [sim.EquipSlots]sim.ItemInstance
	if m.Carry != nil {
		items = m.Carry.EquippedItems
		if itemEquipmentEmptyGame(items) {
			for k, code := range sim.Worn(&m.Carry.Equipped) {
				items[k] = sim.PlainItem(code)
			}
		}
	} else {
		items = m.WornItems
		if itemEquipmentEmptyGame(items) {
			for k, code := range sim.Worn(&m.Worn) {
				items[k] = mapload.ItemInstanceFromCode(code, in.Table)
			}
		}
	}
	if items[0].Empty() && fallback != nil {
		if code, ok := fallback(); ok {
			items[0] = mapload.MakeItem(code, in.Table)
		}
	}
	for n, item := range sim.Worn(&items) {
		if !item.Empty() {
			info[n] = itemInstanceInfoLines(item, in.Table, in.Words)
		}
	}
	return info
}

// shopFigure is member i composed in his own equipment, 160x240, from the cache
// the room filled when it was entered (composeShopFaces).
//
// THE CACHE IS THE SEAM SHOP-LIMIT-049 NAMES. The original shows the SAME panel
// object in the mission screen and in the shop, and what that object carries
// across the boundary is its composition cache. This build cannot re-parent one
// widget into two screens, so what it shares instead is the composition: one
// pass over the party fills the map, and the town dialogue's own speaker figures
// and this panel both read it.
func (t *shopController) shopFigure(i int) *image.RGBA {
	if i < 0 || i >= len(t.shopFigures) {
		return nil
	}
	return t.shopFigures[i]
}

// shopUsable is the wear rule asked of the shown party member: whether the
// class he is may use the item code names.
//
// THE SHOWN MEMBER IS THE ONE THE PICKER STANDS ON. The original passes
// view+0x10c[view+0x130], the roster entry the picker steps and the backpack
// grid is bound to (SHOP-SCREEN-036, SHOP-PICKER-043); here that is the same
// index the character panel draws and the bottom strip reads.
//
// AN ITEM WHOSE ROW THIS BUILD CANNOT READ IS USABLE, on spec FR-2a's polarity:
// the column was not read, so the rule does not apply, and the cell keeps the
// background it had before this rule existed. A missing table answers the same
// way, for the same reason.
func (t *shopController) shopUsable(code data.ItemCode) bool {
	table := t.in.Table
	if table == nil {
		return true
	}
	party := t.shopParty()
	if len(party) == 0 {
		return true
	}
	return wearAdmits(table, party[t.shopMemberIndex()].Mage, code)
}

// shopCellBack is the background arm one occupied cell takes, given whether the
// shown member can use it and whether it is a shelf item the purse covers.
//
// THE AFFORDABLE ARM IS NESTED INSIDE THE USABLE ONE, which is the
// original's own order: its painter reaches backinvs.bmp only when the price
// test AND the usability test both pass, reaches backinv.bmp when usability
// alone passes, and reaches backinvg.bmp otherwise. So an unusable shelf
// item is never drawn affordable, however large the purse, by construction
// rather than by a second test.
func shopCellBack(usable, affordable bool) ui.ShopCellBack {
	switch {
	case !usable:
		return ui.ShopBackUnusable
	case affordable:
		return ui.ShopBackAffordable
	default:
		return ui.ShopBackItem
	}
}

// merchantBack is the back of a merchant's item. The second game's painter
// gives one the purse does not cover the back of one the member cannot use
// (R2-ENGINE-1356, R2-ENGINE-714).
func (t *shopController) merchantBack(code data.ItemCode, affordable bool) ui.ShopCellBack {
	back := shopCellBack(t.shopUsable(code), affordable)
	if back == ui.ShopBackItem && t.pageRules().TableShelfBack {
		return ui.ShopBackUnusable
	}
	return back
}

// placeBack is the back of a table place: a merchant's item or the player's.
func (t *shopController) placeBack(place ShopPlace, affordable bool) ui.ShopCellBack {
	if place.Mine {
		return shopCellBack(t.shopUsable(place.ShopItem.Code), affordable)
	}
	return t.merchantBack(place.ShopItem.Code, affordable)
}

// shopShelfCell is one of the merchant's items as a cell. Its background states
// whether the shown member can use it and whether the purse covers one unit of
// it (SHOP-SCREEN-036 arms c, d and e) and its plaque is the merchant's family
// at the full price (SHOP-SCREEN-037).
func (t *shopController) shopShelfCell(item ShopItem, purse int32) ui.ShopCell {
	// THE PURSE TEST IS AGAINST ONE UNIT AND NOT AGAINST THE STACK. A cell
	// can hold several units since `DIV-322`, and its background answers
	// whether the member can use it and whether the purse covers a unit of
	// it, which is what a default click buys.
	back := t.merchantBack(item.Code, item.Price > 0 && purse >= item.Price)
	instance := item.Instance()
	price, plaque := t.cellPrices(item.Code, t.shownShopPrice(instance), false)
	return ui.ShopCell{
		Icon:        t.shopItemIcon(instance),
		Count:       uint32(item.Count),
		Price:       price,
		PlaquePrice: plaque,
		Back:        back,
		Star:        tableFiles(t.in.Table).itemShowsStarTrail(instance, int64(item.Count)),
		Info:        t.itemInfo(instance),
	}
}

func (t *shopController) shownShopPrice(in sim.ItemInstance) int32 {
	if t.row.shownPrice != nil {
		return t.row.shownPrice(in)
	}
	return in.Price
}

// cellPrices are the number a cell prints for an item of the shown price and
// the price its plaque follows. The second game's client keeps a price of -1
// (R2-ENGINE-7541), the first game's by shopClientPrice.
func (t *shopController) cellPrices(code data.ItemCode, shown int32, mine bool) (price, plaque int32) {
	plaque = shown
	if t.row.shownPrice == nil {
		plaque = shopClientPrice(code, shown)
	}
	return shopGridPrice(plaque, mine), plaque
}

func (t *shopController) shownShopTotals() (buy, sell int64) {
	shop := t.deal()
	if shop == nil {
		return
	}
	rules := shop.rules()
	rules.price = func(i ShopItem) int64 { return int64(t.shownShopPrice(i.Instance())) }
	return shop.buyTotal(rules), shop.sellTotal(rules)
}

// itemInfo is the caption of a cell holding instance: the item lines of the
// form described gives it.
func (t *shopController) itemInfo(instance sim.ItemInstance) []string {
	return itemInstanceInfoLines(t.row.described(instance), t.in.Table, t.in.Words)
}

// shopClientPrice is the unit price the client's copy of an item carries, the
// number the grid chooses the item's plaque from on both sides of the deal
// (SHOP-SCREEN-037, ITEM-PRICETAG-144). The copy of a plain Item, which every
// class 14 item is, carries 0 where the stored price is the -1 sentinel
// (SHOP-MISSION-019); every other kind carries its price unchanged.
func shopClientPrice(code data.ItemCode, price int32) int32 {
	if price == -1 && code.Family() == data.ItemCarried {
		return 0
	}
	return price
}

// shopGridPrice is the number a grid cell prints for an item whose client's
// price is price, on the merchant's side or the player's (SHOP-SCREEN-037,
// ITEM-PRICETAG-144): that price, which the player's side halves to
// (price+1)/2 with the original's truncating division, so a price of 0 or -1
// prints 0 and -1250 prints -624. Nothing is clamped: a price of 0 or less is
// drawn like any other. The plaque under the number follows the client's
// price, not this figure.
func shopGridPrice(price int32, mine bool) int32 {
	if mine {
		return int32(shopHalfUp(int64(price)))
	}
	return price
}

// shopPlaceCell is one table place. The side its stamp names selects the plaque
// family and the figure: the player's side prints ceil(price/2), which is what
// the merchant pays a unit, on the plaque of the whole price (SHOP-SCREEN-037,
// SHOP-TRAY-027). The merchant's item takes the shelf's back: backinvs while
// the purse covers a unit (SHOP-SCREEN-036).
func (t *shopController) shopPlaceCell(place ShopPlace) ui.ShopCell {
	price := place.ShopItem.Price
	affordable := !place.Mine && price > 0 && int64(t.sess.Town.Gold()) >= int64(price)
	instance := place.ShopItem.Instance()
	shown, plaque := t.cellPrices(place.ShopItem.Code, t.shownShopPrice(instance), place.Mine)
	return ui.ShopCell{
		Icon:        t.shopItemIcon(instance),
		Count:       uint32(place.ShopItem.Count),
		Price:       shown,
		PlaquePrice: plaque,
		Back:        t.placeBack(place, affordable),
		Mine:        place.Mine,
		Star:        tableFiles(t.in.Table).itemShowsStarTrail(instance, int64(place.ShopItem.Count)),
		Info:        t.itemInfo(instance),
	}
}

// shopPackCell is one stack of the player's own pack, always on his side.
func (t *shopController) shopPackCell(st sim.ItemStack) ui.ShopCell {
	instance := st.Instance()
	code := mapload.CodeOf(instance)
	stored := t.shopItemValue(instance)
	shown := t.shownShopPrice(instance)
	if t.row.shownPrice == nil {
		shown = stored
	}
	price, plaque := t.cellPrices(code, shown, true)
	return ui.ShopCell{
		Icon:        t.shopItemIcon(instance),
		Count:       st.Count,
		Price:       price,
		PlaquePrice: plaque,
		Back:        shopCellBack(t.shopUsable(code), false),
		Mine:        true,
		Star:        tableFiles(t.in.Table).itemShowsStarTrail(instance, int64(st.Count)),
		Info:        t.itemInfo(instance),
	}
}

// shopItemIcon returns only the code-keyed base icon. The measured shelf,
// trade-tray and shown-member pack painters add the trail from ShopCell.Star;
// worn dolls and the held drag cursor reuse this base and remain unmarked.
func (t *shopController) shopItemIcon(item sim.ItemInstance) *image.RGBA {
	return t.shopIcon(mapload.ItemFace(t.in.Table, item))
}

// shopIcon is one item's own picture, through the inventory's own loader and
// the front end's own cache, so an item shows the same picture in the shop as
// it does in the pack.
func (t *shopController) shopIcon(code data.ItemCode) *image.RGBA {
	cache := t.shopIcons()
	if icon, tried := cache[code]; tried {
		return icon
	}
	var src entrySource
	if t.in.Archives != nil {
		src = t.in.Archives.Containers
	}
	icons, _, _ := buildInventoryPack(src, t.in.Table, []sim.ItemStack{{ItemInstance: sim.ItemInstance{Code: code.Word(), Own: code.Own()}, Count: 1}}, cache)
	if len(icons) == 0 {
		return nil
	}
	return icons[0]
}

// shopIcons is the icon cache the screen resolves through, allocated on first
// use. It is the front end's, not the frame's: a screen that rebuilt it every
// frame would re-read every picture sixty times a second.
func (t *shopController) shopIcons() map[data.ItemCode]*image.RGBA {
	if t.shopIconCache == nil {
		t.shopIconCache = map[data.ItemCode]*image.RGBA{}
	}
	return t.shopIconCache
}

// ShopClick acts on one control.
//
// A CONTROL THE MODEL REFUSES ANSWERS A REASON AND MOVES NOTHING. An index
// outside its own family is a miss, not a panic.
//
// The App sends a pack, trade-table or figure click only when it acts: a
// double click, or on a grid cell a click with Shift. The pack's double click
// drops one unit on the figure straight from the pack, where the panel's item
// action wears or uses it (MENU-145, ITEM-USE-112, R2-ENGINE-5012); an item it
// refuses stays in the pack.
func (t *shopController) ShopClick(c ui.ShopControl) ui.TownAction {
	if t == nil || t.purse.lifting {
		return ui.TownAction{}
	}
	if c.Kind == ui.ShopControlPackCell && !c.Shift {
		if t.shownRoom() && t.purseCell(c) {
			t.ShopLift(c, true)
			t.ShopLift(c, false)
			return ui.TownAction{}
		}
		return t.ShopDrag(c, ui.ShopControl{Kind: ui.ShopControlDoll})
	}
	if !t.shownRoom() || t.row.wornFixed && c.Kind == ui.ShopControlDoll {
		return ui.TownAction{}
	}
	pick := c.Kind == ui.ShopControlTableCell && !t.shopBook
	defer t.speechOf(c.Kind == ui.ShopControlShelfCell)()
	return t.shopTableSounds(pick, c.Kind == ui.ShopControlDoll, func() ui.TownAction { return t.shopClick(c) })
}

func (t *shopController) shopClick(c ui.ShopControl) ui.TownAction {
	switch c.Kind {
	case ui.ShopControlButton:
		return t.shopButton(c.Index)
	case ui.ShopControlArrowUp:
		t.scrollShelf(-1)
	case ui.ShopControlArrowDown:
		t.scrollShelf(+1)
	case ui.ShopControlPackLeft:
		t.scrollPack(-1)
	case ui.ShopControlPackRight:
		t.scrollPack(+1)
	case ui.ShopControlShelfCell:
		return t.shopClickShelfCell(c.Index, c.Shift)
	case ui.ShopControlTableCell:
		if t.shopBook || c.Index < 0 {
			return ui.TownAction{}
		}
		return t.shopOffTable(t.tableBase+c.Index, c.Shift)
	case ui.ShopControlPackCell:
		// packStack skips the money element, wherever the list holds it.
		return t.shopFromPack(t.packStack(c.Index), true)
	case ui.ShopControlShelfPick:
		return t.chooseRoomShelf(c.Index)
	case ui.ShopControlPickerPrev:
		return t.shopStepMember(-1)
	case ui.ShopControlPickerNext:
		return t.shopStepMember(+1)
	case ui.ShopControlCharacterMode:
		t.toggleStats()
	case ui.ShopControlBook:
		if !t.paneBook() {
			return ui.TownAction{}
		}
		t.shopBook = !t.shopBook
		if t.shopBook {
			return t.turnTownBook(0)
		}
	case ui.ShopControlSpell:
		// The shop's borrowed book is inspection-only: a press turns its
		// page and casts nothing. Its cells swallow the click so the trade
		// table hidden under them cannot receive it.
		if t.shopBook {
			return t.turnTownBook(t.shopBookPage + 1)
		}
		return ui.TownAction{}
	case ui.ShopControlDoll:
		// A PRESS THAT NEVER LIFTED THE ITEM is round 1's own tap-to-unequip
		// (1005 round 2, spec bullet 2), reached through the one mutation
		// door ShopClick already is rather than a second one for the doll.
		return t.shopUnequipDoll(c.Index + 1)
	case ui.ShopControlMerchant:
		// The painted merchant takes no press (TOWN-478); flow.clickShop does
		// not send one. The shop's offer opens on entry only.
		return ui.TownAction{}
	}
	return ui.TownAction{}
}

// shopKeyRows is what one shelf key moves: the key calls the shelf's step six
// times where an arrow click calls it twice (SHOP-SOUND-138).
const shopKeyRows = 3

// ShopPageKey is Page Up and Page Down on the shelf, one scroll sound a press.
func (t *shopController) ShopPageKey(down bool) {
	if !t.shownRoom() {
		return
	}
	t.play("shelf-arrow")
	if down {
		t.scrollShelf(shopKeyRows)
	} else {
		t.scrollShelf(-shopKeyRows)
	}
}

// ShopScroll turns the region the pointer stands in (owner, DIV-005). The
// rack pages by whole rows, which is the arrows' own step; the strip moves
// by one place.
func (t *shopController) ShopScroll(region ui.ShopWheelRegion, rows int) {
	if !t.shownRoom() {
		return
	}
	switch region {
	case ui.ShopWheelShelf:
		t.scrollShelf(rows)
	case ui.ShopWheelPack:
		t.scrollPack(rows)
	case ui.ShopWheelTable:
		t.tableBase = min(max(t.tableBase+rows, 0), t.tableScrollMax())
	}
}

// Undo and Exit lift every entry audibly except in RU ROM2
// (SHOP-SOUND-135, R2-ENGINE-6088).
func (t *shopController) pickTableClear() ui.TownAction {
	if !t.in.profile().QuietTableClear {
		for range t.deal().Table() {
			t.play("table-pick")
		}
	}
	return t.shopClear()
}

// shopButton runs one of the four commands (SHOP-SCREEN-035).
func (t *shopController) shopButton(i int) ui.TownAction {
	switch i {
	case 0:
		return t.pickTableClear()
	case 1:
		// Buy requests buy, or nofit when the purse is short or the pack
		// would pass its bound, and nothing for an empty purchase
		// (SHOP-SOUND-136).
		shop := t.deal()
		if shop == nil {
			return ui.TownAction{}
		}
		total := shop.buyTotal(shop.rules())
		if total == 0 {
			return t.shopBuy()
		}
		if !t.shopBuyFits() {
			t.keeper(shopKeeperRefused)
			t.refusedDeal = true
			t.play("buy-short")
			return ui.TownAction{}
		}
		t.keeper(shopKeeperBought)
		a := t.shopBuy()
		t.play("buy")
		return a
	case 2:
		// Sell requests sell after the trade only for a nonzero value.
		if t.deal().SellTotal() == 0 {
			return t.shopSell()
		}
		t.keeper(shopKeeperSold)
		a := t.shopSell()
		t.play("sell")
		return a
	case 3:
		// Clear the table, then leave. Back already clears it on the way out, so
		// leaving is the whole command. It posts no line: the original's leave
		// sends its own message and no text (SHOP-SCREEN-035).
		t.leave()
	}
	return ui.TownAction{}
}

// shopClickShelfCell puts the item in that cell on the table. whole is the
// shift+click convention, carried to shopFromShelf: a cell can hold several
// units since `DIV-322`.
func (t *shopController) shopClickShelfCell(i int, whole bool, at ...int) ui.TownAction {
	if t.shopChosen < 0 || t.shopChosen >= len(t.rack()) {
		return ui.TownAction{}
	}
	room := t.rack()[t.shopChosen]
	if !room.stocked {
		return ui.TownAction{}
	}
	t.shopShelf = room.shelf
	return t.shopFromShelf(t.shelfBase+i, whole, at...)
}

// chooseRoomShelf makes one of the four room rectangles the shown shelf. The
// grid starts at its first row, but the shelf that is open keeps its place
// (SHOP-SCREEN-034, R2-ENGINE-6080). A rack that is not stocked cannot be
// chosen.
func (t *shopController) chooseRoomShelf(i int) ui.TownAction {
	if i < 0 || i >= len(t.rack()) || !t.rack()[i].stocked || i == t.shopChosen {
		return ui.TownAction{}
	}
	t.play("rack-changed")
	t.shelfBase = 0
	t.keeper(shopKeeperRack, i)
	t.shopChosen = i
	t.shopShelf = t.rack()[i].shelf
	if t.shop.chose != nil {
		t.shop.chose(i)
	}
	return ui.TownAction{}
}

// shopCovered reports a modal dialogue over the shop page.
func (t *shopController) shopCovered() bool {
	return t.shop.covered != nil && t.shop.covered()
}

// shelfCanTurnForward is whether a further row of the open shelf lies below
// the grid's base.
func (t *shopController) shelfCanTurnForward() bool {
	if t.shopChosen < 0 || t.shopChosen >= len(t.rack()) {
		return false
	}
	room := t.rack()[t.shopChosen]
	if !room.stocked {
		return false
	}
	return clampGridBase(t.shelfBase+shopShelfCols, len(t.deal().Shelf(room.shelf))) > t.shelfBase
}

// scrollShelf moves the shelf grid by whole rows (SHOP-SCREEN-033's doubled
// step over a grid two columns wide). It stops at the last full view: near an
// end the step moves what is left, so an odd shelf ends on an odd base and
// its columns change places (SHOP-111, R2-ENGINE-6080, R2-ENGINE-6081).
func (t *shopController) scrollShelf(rows int) {
	if t.shopChosen < 0 || t.shopChosen >= len(t.rack()) {
		return
	}
	room := t.rack()[t.shopChosen]
	n := 0
	if room.stocked {
		n = len(t.deal().Shelf(room.shelf))
	}
	t.shelfBase = clampGridBase(t.shelfBase+rows*shopShelfCols, n)
}

// scrollPack moves the backpack grid by one place (spec D-9). The original's own
// control for this is not decoded; the wheel is this build's.
//
// THE LIST IS ONE LONGER THAN THE STACK COUNT because its first element is the
// money element (SHOP-SCREEN-036 arm a), which scrolls with everything else.
func (t *shopController) scrollPack(places int) {
	t.packBase = min(max(t.packBase+places, 0), t.packScrollMax())
	if m := t.shopPartyMember(t.shopMemberIndex()); m != nil && m.ID != "" {
		if t.packPlaces == nil {
			t.packPlaces = map[string]int{}
		}
		t.packPlaces[m.ID] = t.packBase
	}
}

// packPlace is the shown member's own place in the strip.
func (t *shopController) packPlace() int {
	if m := t.shopPartyMember(t.shopMemberIndex()); m != nil {
		return t.packPlaces[m.ID]
	}
	return 0
}

// tableScrollMax is the furthest the table strip turns: the last place in
// the last cell. A table of five places or fewer never turns.
func (t *shopController) tableScrollMax() int {
	return max(0, t.shopTablePlaces()-len(ui.ShopScreenView{}.Table))
}

// packScrollMax is the furthest the strip turns: the last element is in the
// last slot and nothing scrolls into empty slots. The list is the money element
// and the stacks, so five or fewer never scroll.
func (t *shopController) packScrollMax() int { return packScrollOf(len(t.shopPackStacks())) }

// packScrollOf is packScrollMax for a pack of n stacks.
func packScrollOf(n int) int { return max(0, n+1-len(ui.ShopScreenView{}.Pack)) }

// clampGridBase keeps the shelf grid's first index inside a list of n items:
// from 0 to the last full view.
func clampGridBase(base, n int) int {
	return max(0, min(base, n-len(ui.ShopScreenView{}.Shelf)))
}
