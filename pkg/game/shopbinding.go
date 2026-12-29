package game

import (
	"image"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// shopBinding is one row of what the shop page is bound to: the deal it
// trades with, the pack the strip shows, how its racks, cells and prices read,
// how a gesture settles, and the room that shows it. A game, and a mission
// visit over the town's row, are rows; bindShop is the one binder.
type shopBinding struct {
	// adopt readies the town host the row's room stands in.
	adopt func()
	// drunk lists, in a mission's Shop page only, the attribute potions drunk
	// since the last commit to the world; detached copies of the page share it.
	drunk *[]sim.ItemInstance
	// fresh drops the page's presentation state with the binding.
	fresh    bool
	dragGold bool
	// dealOf selects the deal of a session. The customers are the session's
	// Carried party. A city transaction runs them over its candidate
	// session. goods is the holder of the goods the deal moves.
	dealOf func(*CampaignSession) *Shop
	goods  func(*shopController) dealGoods
	// bag is the pack of the member the panel shows, which the strip shows
	// and the deal trades with, and bagUnit the form an item takes on
	// entering it; a nil row, or a nil answer, is the member's own pack,
	// which takes its items as they are unless packRead and packWrite give
	// the form the row's goods take there: the units the pack shows, and the
	// pack after it holds the shown units items.
	bag     func(s *CampaignSession, member int) *[]sim.ItemInstance
	bagUnit func(sim.ItemInstance) sim.ItemInstance
	// packOwner is the member whose insert index the pack of member goes by;
	// a nil row, or a nil answer, is the member himself.
	packOwner func(s *CampaignSession, member int) *mapload.PartyMember
	packRead  func(s *CampaignSession, member int) []sim.ItemInstance
	packWrite func(s *CampaignSession, member int, items []sim.ItemInstance, refresh bool) bool
	// racks answers the room's four racks now and rackLabel names rack i.
	racks     func() [4]shopRack
	rackLabel func(i int) string
	// value prices a customer's item put on the table.
	value      func(sim.ItemInstance) int32
	shownPrice func(sim.ItemInstance) int32
	// packUnits bounds the units the customer's pack and his offered places
	// hold together, what the game's SAVE writes; zero is no bound.
	packUnits   int
	undoBagSize func(*CampaignSession) int
	// label names an item as a cell's text, for a page with no item
	// pictures; it answers no text for a page that has pictures.
	label func(sim.ItemInstance) []string
	// described is the form of an item a cell's caption describes.
	described func(sim.ItemInstance) sim.ItemInstance
	useScroll bool
	// settle runs one gesture and commits what it changed to the place the
	// customer's goods live. wornFixed refuses every gesture that touches
	// the doll.
	settle    func(act func() ui.TownAction) ui.TownAction
	wornFixed bool
	speech    shopSpeechRules
	// doll is the doll a trigger gave the customer in the mission the page
	// stands over; nil in a town, where a member keeps his own.
	doll func() int32
	// host is the room the page stands in.
	host shopHost
}

// missionDoll is doll's answer, 0 for a member's own doll.
func (b *shopBinding) missionDoll() int32 {
	if b.doll == nil {
		return 0
	}
	return b.doll()
}

// bindShop binds the page to row.
func (t *townScreen) bindShop(row shopBinding) {
	row.adopt()
	if row.fresh {
		t.shopController = shopController{sess: t.sess, in: t.in}
	}
	t.row = row
	t.shop = row.host
}

// hostShopRow is the row the host's rules choose for the town's shop room.
func (t *townScreen) hostShopRow() shopBinding {
	return t.townShopProfile().binding(t)
}

// chapterShopRow is the first game's town room as the page's row: the
// session's own deal, the fixed racks and the table's prices.
func (t *townScreen) chapterShopRow() shopBinding {
	return shopBinding{
		adopt:     func() {},
		speech:    firstShopSpeech,
		dealOf:    func(s *CampaignSession) *Shop { return s.Shop },
		goods:     cityDealGoods,
		bagUnit:   sim.ItemInstance.Clone,
		racks:     func() [4]shopRack { return shopRoomShelves },
		rackLabel: func(i int) string { return shopRoomShelfName(i, t.in.Table) },
		value:     t.tableItemValue,
		label:     func(sim.ItemInstance) []string { return nil },
		described: func(in sim.ItemInstance) sim.ItemInstance { return in },
		useScroll: true,
		settle:    func(act func() ui.TownAction) ui.TownAction { return act() },
		host: shopHost{
			shown: func() bool { return t.room == roomShop },
			sound: t.shopRoomSound,
			scene: t.shopPage,
			events: [shopKeeperEvents]string{shopKeeperBought: "merchant-yes", shopKeeperRefused: "merchant-no",
				shopKeeperSold: "merchant-yes", shopKeeperRack: "rack"},
			speak: t.shopItemResponse,
			fresh: t.nextParty,
			dress: func(v *ui.ShopScreenView) {
				v.Art = t.shopArt()
				v.Scene = t.roomView("shop")
				v.TipPanel = t.roomTipView("shop")
				v.Character, _, _ = t.heroPane(t.chapterPane("shop"))
				v.ButtonStyle = t.in.roomButtonStyle(t.townDescription())
			},
			face: func(i int) (*image.RGBA, *ui.SlotMask, [sim.EquipSlots][]string) {
				mask, info := t.shopDollHover(i)
				return t.shopFigure(i), mask, info
			},
			pane: func() *town.PaneSpec { return t.chapterPane("shop") },
			stepped: func(from, to mapload.PartyMember) {
				t.clearSchoolSelection()
				t.retargetSchoolColumn(from.Mage, to.Mage)
			},
			stats: func() { t.townStats = !t.townStats },
			leave: t.Back,
			faces: t.shopFaces,
			page: func() *town.ShopSpec {
				if d := t.townDescription(); d != nil && d.Room("shop") != nil {
					return d.Room("shop").Shop
				}
				return nil
			},
			covered: func() bool { return t.room == roomTalk && t.dialogueBuilding == TownShop },
		},
	}
}
