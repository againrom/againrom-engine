package game

import (
	"fmt"
	"image"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The events the shop room raises for its scene's actors (R2-ENGINE-269): a
// changed category with its number, a buy the gold covers, a buy it does not,
// and a sale that credits gold.
const (
	secondShopCategoryChanged = "category-changed"
	secondShopBought          = "bought"
	secondShopRefused         = "refused"
	secondShopSold            = "sold"
)

// secondShopEvents are the events the second game's shop rooms raise.
var secondShopEvents = []string{secondShopCategoryChanged, secondShopBought, secondShopRefused, secondShopSold}

// secondShopOpen is the room entry: the deal starts empty, the stock is drawn
// when it must be (R2-ENGINE-266) and category 0 is listed (R2-SESSION-206).
func secondShopOpen(t *townScreen, _ string) {
	c := t.state()
	tables, ok := secondShopTables(t.in.Table)
	if !ok {
		return
	}
	stream := t.draws.stream(random.ShopStock)
	c.adoptLegacyHero(tables)
	c.shop.stockMultiplier, c.shop.tbl = t.switches.townInstall(t.in).stockMultiplier, t.in.Table
	c.shop.goods = t.modGoods()
	for i, good := range c.shop.goods {
		item, ok := secondshop.FromInstance(secondshop.Unit(good.Instance()))
		if !ok {
			continue
		}
		if shelf, ok := secondShopItem(tables, item); ok {
			c.shop.goods[i] = shelf
		}
	}
	c.shop.enter(tables, c.shopRecord(), stream.Raw, c.heroBag(), c.heroMember().PackAt())
	c.shop.shelveGoods()
	t.shopChosen, t.shopShelf = c.shop.category, ShopShelf(c.shop.category)
	t.shelfBase, t.tableBase, t.shopMember = 0, 0, 0
	t.packBase = t.packPlace(t.shopPartyMember(t.shopMemberIndex()))
}

// leaveSecondShop ends the deal on leaving the room: the units on the table
// go back to the pack of the member the page shows, the emptied entries drop.
func (t *townScreen) leaveSecondShop() {
	c := t.state()
	if t.row.dealOf != nil {
		t.pickTableClear()
	}
	t.settleSecondTable()
	c.shop.leave(c.heroBag(), c.heroMember().PackAt())
}

// settleSecondTable sends every place on the table home: the player's units
// to the pack of the member the page shows, the merchant's to their shelves.
// A pack that refuses the units leaves them for the shop's own undo, which
// puts them in the hero's bag, so no unit is lost.
func (t *townScreen) settleSecondTable() {
	c := t.state()
	if c == nil || len(c.shop.Table()) == 0 {
		return
	}
	if t.row.dealOf != nil {
		t.shopClear()
	}
	c.shop.undo(c.heroBag(), c.heroMember().PackAt())
}

// secondDefaultTownDescription is the description the second game's
// composed town rooms start from when a screen carries no description of
// its own: the description the second game's town row names.
func secondDefaultTownDescription() *town.Description {
	return secondBook().description(chapterTown, townHooksDestinations)
}

// bankShopRow is the composed town's shop room as the one shop page's row: the
// second campaign's deal and bag, the campaign party as the customers whose
// doll the pane shows, the room's art, scene and rectangles from
// the town description and its keeper events (R2-ENGINE-269); the room's
// pane spec adds the character panel and its book (dressShop).
func (t *townScreen) bankShopRow() shopBinding {
	return shopBinding{
		adopt: func() {
			if t.adapter == nil {
				t.adapter = destinationTownCampaign{t}
				t.defaults = secondDefaultTownDescription()
			}
		},
		fresh:    true,
		dragGold: true,
		speech:   secondShopSpeech,
		dealOf: func(s *CampaignSession) *Shop {
			c := secondOf(s)
			if c == nil {
				return nil
			}
			return &c.shop
		},
		goods: unitDealGoods,
		bag: func(s *CampaignSession, member int) *[]sim.ItemInstance {
			c := secondOf(s)
			if c == nil {
				return new([]sim.ItemInstance)
			}
			if hero := secondHeroIndex(s.Carried); hero >= 0 && member != hero {
				return nil
			}
			return c.heroBag()
		},
		packOwner: func(s *CampaignSession, member int) *mapload.PartyMember {
			c, hero := secondOf(s), secondHeroIndex(s.Carried)
			if c == nil || hero >= 0 && member != hero {
				return nil
			}
			return c.heroMember()
		},
		bagUnit: secondshop.Unit,
		packRead: func(s *CampaignSession, member int) []sim.ItemInstance {
			return secondPartyItems.over(s, t.in.Table).shopView(member)
		},
		packWrite: func(s *CampaignSession, member int, items []sim.ItemInstance, refresh bool) bool {
			return secondPartyItems.over(s, t.in.Table).writeShopView(member, items, refresh)
		},
		racks: t.shopRacks,
		rackLabel: func(i int) string {
			if racks := t.shopRacks(); i >= 0 && i < len(racks) {
				return racks[i].name
			}
			return ""
		},
		packUnits: maxSecondBagUnits,
		undoBagSize: func(s *CampaignSession) int {
			if c := secondOf(s); c != nil && len(c.party) != 0 {
				return len(*c.heroBag())
			}
			return 0
		},
		value: func(in sim.ItemInstance) int32 { return in.Price },
		shownPrice: func(in sim.ItemInstance) int32 {
			it, ok := secondshop.FromInstance(in)
			if !ok {
				return in.Price
			}
			tables, _ := secondShopTables(t.in.Table)
			return tables.ShownPrice(it)
		},
		// A cell's caption describes the item as a mission holds it: a
		// scroll with its spell, a potion with its payload (R2-ENGINE-711,
		// R2-ENGINE-712).
		described: func(in sim.ItemInstance) sim.ItemInstance {
			return secondPartyItems.missionForm(in, t.in.Table)
		},
		settle: func(act func() ui.TownAction) ui.TownAction { return act() },
		label: func(in sim.ItemInstance) []string {
			return t.shopItemName(bagIdentity(shopItemFromInstance(in, 1)))
		},
		host: shopHost{
			shown: t.bankShopShown,
			sound: t.shownRoomSound,
			scene: t.shopScene,
			speak: t.shopItemResponse,
			events: [shopKeeperEvents]string{shopKeeperBought: secondShopBought, shopKeeperRefused: secondShopRefused,
				shopKeeperSold: secondShopSold, shopKeeperRack: secondShopCategoryChanged},
			dress: t.dressShop,
			leave: func() bool {
				d, room, ok := t.composedRoom()
				if ok {
					t.scene(d, d.Square.Name).LeaveRoom(room)
				}
				return ok
			},
			chose: func(i int) {
				if c := t.state(); c != nil {
					c.shop.choose(i)
				}
			},
			stats: func() { t.townStats = !t.townStats },
			face:  t.heroFaceView,
			faces: func(entrySource, []mapload.PartyMember, *image.RGBA, map[int]*image.RGBA) {
				if t.composed != nil {
					t.composed.hero = nil
				}
			},
			page: func() *town.ShopSpec {
				if d, room, ok := t.composedRoom(); ok && d.Room(room) != nil {
					return d.Room(room).Shop
				}
				return nil
			},
			pane: func() *town.PaneSpec {
				if d, room, ok := t.composedRoom(); ok && d.Room(room) != nil {
					return d.Room(room).Pane
				}
				return nil
			},
		},
	}
}

// secondOf is a session's second campaign, nil without one.
func secondOf(s *CampaignSession) *secondCampaign {
	if s.Town == nil {
		return nil
	}
	return s.Town.second
}

// AtTownShop reports whether the composed town's shop room is shown. The
// page's chosen rack follows the deal's category, which a LOAD restores.
func (t *townScreen) bankShopShown() bool {
	c := t.state()
	if c == nil || c.room != secondTownShop {
		return false
	}
	if _, _, ok := t.composedRoom(); !ok {
		return false
	}
	if t.shopChosen != c.shop.category {
		t.shopChosen, t.shopShelf, t.shelfBase = c.shop.category, ShopShelf(c.shop.category), 0
	}
	return true
}

// shopScene is the shown shop room's scene, nil when none is shown.
func (t *townScreen) shopScene() *town.Scene {
	d, room, ok := t.composedRoom()
	if !ok {
		return nil
	}
	return t.scene(d, room)
}

// shopRacks are the four categories as the page's racks: rack k shows
// category k, and a category whose shelf button has a condition is stocked
// only while it holds (R2-ENGINE-259). Their names are not published.
func (t *townScreen) shopRacks() [4]shopRack {
	var racks [4]shopRack
	for k := range racks {
		racks[k] = shopRack{ShopShelf(k), t.shelfOpen(k), ""}
	}
	return racks
}

// shelfOpen reports whether category k exists in the shown room.
func (t *townScreen) shelfOpen(k int) bool {
	d, room, ok := t.composedRoom()
	if !ok {
		return true
	}
	if b := shopButton(d.Room(room), fmt.Sprintf("shelf/%d", k)); b != nil {
		return t.scene(d, room).ButtonShown(*b)
	}
	return true
}

// shopButton is the room's button named name, nil without one.
func shopButton(r *town.RoomSpec, name string) *town.ButtonSpec {
	if r == nil {
		return nil
	}
	for i := range r.Buttons {
		if r.Buttons[i].Name == name {
			return &r.Buttons[i]
		}
	}
	return nil
}

// dressShop fills the room's parts of a frame: the town's shop art
// (R2-ENGINE-249), its scene's interior, and the first layout with the
// town's category and keeper rectangles (R2-ENGINE-354, R2-ENGINE-5836); a closed
// category has no rectangle; the room's shop rules move the plaque captions
// to the anchors of R2-ENGINE-2672 and R2-ENGINE-4640.
// A room with a pane spec shows the character
// panel (R2-SESSION-204, R2-SESSION-217).
func (t *townScreen) dressShop(v *ui.ShopScreenView) {
	l := ui.FirstShopLayout()
	l.ShelfAtPress = false // the second game's shelf press is not read
	l.Character, l.Book, l.CutCorners = false, false, true
	v.Layout = &l
	d, room, ok := t.composedRoom()
	if !ok {
		return
	}
	r := d.Room(room)
	v.ButtonStyle = t.in.roomButtonStyle(d)
	v.BuyDebit = d.RoomButtons != nil && d.RoomButtons.BuyDebit
	racks := t.shopRacks()
	for k := range l.ShelfPick {
		l.ShelfPick[k], l.ShelfClosed[k] = image.Rectangle{}, image.Rectangle{}
		b := shopButton(r, fmt.Sprintf("shelf/%d", k))
		if b != nil && racks[k].stocked {
			l.ShelfPick[k] = b.Rect.Rectangle()
		} else if b != nil {
			l.ShelfClosed[k] = b.Rect.Rectangle()
		}
		if b != nil && b.Caption != nil {
			l.ShelfCaption[k] = *b.Caption
		}
	}
	if b := shopButton(r, "merchant"); b != nil {
		l.Merchant = b.Rect.Rectangle()
	}
	if s := r.Shop; s != nil {
		for i, o := range s.LabelOffset {
			l.LabelOffset[i] = o.Pt()
		}
		for i, o := range s.ValueOffset {
			l.ValueOffset[i] = o.Pt()
		}
		l.CentreCaptions = s.CentreCaptions
	}
	if p := r.Pane; p != nil {
		// The pane and its doll are the campaign party's, the shop's
		// customers; the strip is the campaign's bag.
		l.Character, l.Book, l.BookOffset = true, p.Book, p.BookOffset.Pt()
		hero, mask, info := t.heroPane(p)
		v.Character = hero
		v.Figure, v.SlotMask, v.OrdinaryDollMask, v.SlotInfo = hero.Figure, mask, mask, info
	}
	v.Art = t.shopRoomArt(d, room)
	v.Scene = t.roomView(room)
	v.TipPanel = t.roomTipView(room)
}

// shopRoomArt is the pictures the shop page of room paints with, made on first
// use. The pane's book draws on the mission bar's book art, as the first
// game's shop does.
func (t *townScreen) shopRoomArt(d *town.Description, room string) *ui.ShopScreenArt {
	a := t.roomArt(d, room)
	if a.shop == nil {
		a.shop = shopArtOf(a.page)
		a.shop.Book = t.in.BottomHUDArt.Value()
	}
	return a.shop
}

// shopItemRows are the resolver's row tables of the shop's item tables.
var shopItemRows = map[secondshop.Kind]mapload.ItemRowTable{secondshop.Armor: mapload.ItemRowArmor,
	secondshop.Shield: mapload.ItemRowShield, secondshop.Weapon: mapload.ItemRowWeapon,
	secondshop.Magic: mapload.ItemRowMagic, secondshop.Book: mapload.ItemRowBook}

// shopItemRowsOf are the resolver's rows of a shop item.
func shopItemRowsOf(it secondshop.Item) *mapload.ItemRows {
	return &mapload.ItemRows{Table: shopItemRows[it.Table],
		Row: it.Row, Material: it.Material, Class: it.Class, Spell: it.Spell}
}

// bagItemRows are the rows a second-game bag code reads as, or nil when it
// names no shop item.
func bagItemRows(code uint16) *mapload.ItemRows {
	if it, ok := secondshop.ItemOfID(code); ok {
		return shopItemRowsOf(it)
	}
	return nil
}

// shopItemName is an item's caption lines, its name first (R2-ENGINE-712): the
// resolver's name for its rows, keyed in the shipped item-name table by the
// shop's name key; then a castspell effect's spell and level. A book is its
// name alone.
func (t *townScreen) shopItemName(it secondshop.Item) []string {
	tab := t.in.Table
	if in := it.Instance(); mapload.ItemFace(tab, in) != mapload.CodeOf(in) {
		return []string{itemName(mapload.ItemFace(tab, in), tab)}
	}
	s := mapload.ItemSubject{Keyless: true, Rows: shopItemRowsOf(it)}
	if tables, ok := secondShopTables(tab); ok {
		if key, ok := tables.NameKey(it); ok {
			s.Code, s.Keyless = data.WideCode(key, data.OwnNumber(it.Material)), false
		}
	}
	parts := mapload.ResolveItemName(tab, s).Lines
	if tab == nil || it.Table == secondshop.Book {
		return parts
	}
	if spell, level, ok := it.Instance().CastSpell(); ok && level > 0 {
		name := ""
		if tab.Spells != nil && int(spell) < tab.Spells.Len() {
			name = tab.Spells.EntryName(int(spell))
		}
		parts = append(parts, fmt.Sprintf("%s %d", name, level))
	}
	return parts
}
