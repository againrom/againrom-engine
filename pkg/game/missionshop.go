package game

import (
	"slices"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// missionShopState is a mission's Shop: the party member whose Shop structure
// use waits for the page, and the stock the mission's visits trade with. The
// stock is a copy of the town's current stock taken at the first visit, or the
// stock the town would draw when the session holds none (DIV-4218).
type missionShopState struct {
	structure sim.StructureID
	customer  sim.EntityID
	waiting   bool
	class     sim.VisitClass
	town      int
	stock     *Shop
	stocks    map[sim.StructureID]*Shop
	// pending is each session Shop's refill counter (Shop +8): the tick
	// raises it, the pending refill clears it.
	pending map[sim.StructureID]int32
	open    bool
	inside  []sim.EntityID
}

// shopTickPeriod is the whole-tick (Session +0) period of the session Shop
// tick: 180 world passes, 2880 sub-ticks, about three minutes at the second
// game's 62 ms sub-tick (R2-ENGINE-4238, R2-ENGINE-778).
const shopTickPeriod = 180

// tickShops is the session Shop tick, run when a step ran the world pass: at
// each whole-tick multiple of the period every Shop structure's stock holds a
// pending refill, which runs at once unless the Shop is open (R2-ENGINE-4238).
func (mw *mapWorld) tickShops() {
	if mw == nil || mw.world == nil || mw.mission == nil || !mw.mission.buildings.visits || len(mw.shop.stocks) == 0 {
		return
	}
	full, ran := mw.world.WorldPassJustRan()
	if !ran || int32(full)%shopTickPeriod != 0 {
		return
	}
	for id := range mw.shop.stocks {
		if mw.shop.pending == nil {
			mw.shop.pending = map[sim.StructureID]int32{}
		}
		mw.shop.pending[id]++
	}
	mw.refillShops(full)
}

// refillShops is the session Shop pending refill: a stock with a pending
// count redraws all four shelves from its record unless a customer is at the
// Shop or an open deal holds the stock; the count then clears, otherwise it
// stays. The draw is seeded from the stock, the structure and the tick.
func (mw *mapWorld) refillShops(full uint32) {
	for id, shop := range mw.shop.stocks {
		if shop == nil || mw.shop.pending[id] <= 0 || (mw.shop.open || mw.shop.waiting) && mw.shop.structure == id {
			continue
		}
		if shop.policy == nil || shop.policy.arrivalRefill == nil {
			continue
		}
		seed := shopExtraRollSeed(shop.drawSeed ^ int64(id)<<32 ^ int64(full))
		if shop.policy.arrivalRefill(shop, shopArrival{draw: seededShopDraw(seed), tables: shop.tables, table: shop.tbl, multiplier: shop.stockMultiplier, location: shop.location}) {
			mw.shop.pending[id] = 0
		}
	}
}

func (s *missionShopState) shopStock(perStructure bool) *Shop {
	if perStructure {
		return s.stocks[s.structure]
	}
	return s.stock
}

func (s *missionShopState) setShopStock(perStructure bool, structure sim.StructureID, shop *Shop) {
	if perStructure {
		if s.stocks == nil {
			s.stocks = map[sim.StructureID]*Shop{}
		}
		s.stocks[structure] = shop
		return
	}
	s.stock = shop
}

// keepStock stores the visit's shelves: per Shop structure on a session map,
// one stock otherwise.
func (v *missionShopVisit) keepStock(shop *Shop) {
	v.live.shop.setShopStock(v.rule != nil && !v.rule.campaign, v.building.Structure, shop)
}

type worldAdmission struct {
	w *sim.World
	s sim.Structure
}

func (a worldAdmission) Usable() bool { return a.w.StructureUsable(a.s) }

func (mw *mapWorld) observeVisits(visits []sim.BuildingVisit) {
	if mw == nil || mw.mission == nil {
		return
	}
	for _, v := range visits {
		mw.shop.inside = append(mw.shop.inside, v.Entity)
		if mw.managedMember(v.Entity) < 0 {
			continue
		}
		mw.noteReturnCell(v.Entity)
		if mw.view != nil {
			mw.shop.customer, mw.shop.waiting, mw.shop.class, mw.shop.town = v.Entity, true, v.Class, v.Town
			mw.shop.structure = v.Structure
			mw.view.RaiseCover(ui.CoverShop)
		}
	}
}

func (mw *mapWorld) settleVisits() {
	s := &mw.shop
	if len(s.inside) == 0 {
		return
	}
	coming := s.waiting && mw.view != nil && mw.view.CoverRaised(ui.CoverShop)
	if !s.open && !coming {
		s.waiting = false
		for _, id := range s.inside {
			mw.pending = append(mw.pending, sim.LeaveBuilding(id))
		}
		s.inside = nil
	}
}

// observeShopUses raises the Shop page for a Shop structure use by a member
// of the party the mission opened with.
func (mw *mapWorld) observeShopUses(uses []sim.StructureUse) {
	if mw == nil || mw.mission == nil || mw.view == nil {
		return
	}
	for _, u := range uses {
		if mw.managedMember(u.Entity) >= 0 {
			mw.noteReturnCell(u.Entity)
			mw.shop.customer, mw.shop.waiting, mw.shop.class = u.Entity, true, sim.VisitShop
			mw.view.RaiseCover(ui.CoverShop)
		}
	}
}

// missionShopVisit is the Shop page shown over a mission: the town screen as
// it stood before, the mission's world, and the customer's pack as the page
// trades with it.
type missionShopVisit struct {
	building  sim.BuildingVisit
	questText lineText
	saved     townScreen
	live      *mapWorld
	hero      sim.EntityID
	owner     uint32
	room      string
	rule      *visitRule
	pack      *[]sim.ItemInstance
	end       func()
	// inn is the inn mode whose profile the visit's Inn page reads, empty
	// for the town host's; a session map's Inn names innSessionMode, whose
	// page lists the Inn's quest cards. given is the card marked GIVEN, -1
	// for none, and giveUp the held quest's mark taken off (R2-ENGINE-3731).
	// about is the text of the About quest box open over the page, empty
	// for none.
	inn    town.InnMode
	given  int
	giveUp bool
	about  string
}

type visitRule struct {
	rooms    map[sim.VisitClass]string
	campaign bool
	stock    func(t *townScreen) *Shop
	seat     func(n *CampaignSession, stock *Shop, town int, pack []sim.ItemInstance) (*[]sim.ItemInstance, func())
	view     func(table *mapload.Table, unit sim.ItemInstance) (sim.ItemInstance, bool)
	world    func(table *mapload.Table, unit sim.ItemInstance) sim.ItemInstance
	table    func(s *Shop, p ShopPlace) []sim.ItemInstance
}

func (r *visitRule) viewOf(table *mapload.Table, u sim.ItemInstance) (sim.ItemInstance, bool) {
	return r.view(table, u)
}

func (r *visitRule) worldOf(table *mapload.Table, u sim.ItemInstance) sim.ItemInstance {
	return r.world(table, u)
}

func (r *visitRule) placeUnits(s *Shop, p ShopPlace) []sim.ItemInstance {
	return r.table(s, p)
}

func sameItemView(_ *mapload.Table, u sim.ItemInstance) (sim.ItemInstance, bool) { return u, true }

func sameItemWorld(_ *mapload.Table, u sim.ItemInstance) sim.ItemInstance { return u }

func stackUnits(_ *Shop, p ShopPlace) []sim.ItemInstance {
	var out []sim.ItemInstance
	for n := int32(0); n < p.ShopItem.Count; n++ {
		out = append(out, p.ShopItem.Instance())
	}
	return out
}

var chapterVisits = visitRule{
	rooms:    map[sim.VisitClass]string{sim.VisitShop: "shop"},
	campaign: true,
	view:     sameItemView,
	world:    sameItemWorld,
	table:    stackUnits,
	stock: func(t *townScreen) *Shop {
		if t.sess.Shop != nil {
			return cloneShopMutation(t.sess.Shop)
		}
		return t.sess.Town.newShop(t.switches.townInstall(t.in))
	},
	seat: func(n *CampaignSession, stock *Shop, _ int, pack []sim.ItemInstance) (*[]sim.ItemInstance, func()) {
		n.Shop = stock
		return &pack, func() {}
	},
}

// OpenMissionShop shows the town's Shop room for the waiting customer. The
// room runs over a session of its own: the town's state with the customer's
// purse as its gold and the customer as its party, and the mission's stock as
// its deal. The town is not open in it, so no offer speaks and no save is
// admitted while the page shows.
func (t *townScreen) OpenMissionShop() bool {
	if t == nil || t.visit != nil || t.sess == nil || t.sess.live == nil {
		return false
	}
	mw := t.sess.live
	if t.sess.Town == nil {
		mw.shop.waiting = false
		return false
	}
	rule := &t.townShopProfile().visits
	room := rule.rooms[mw.shop.class]
	if room == "" || mw.world == nil || mw.mission == nil || !mw.shop.waiting ||
		!rule.campaign && !mw.mission.buildings.visits && mw.shop.class != sim.VisitInn {
		return false
	}
	mw.shop.waiting = false
	hero := mw.shop.customer
	k := mw.managedMember(hero)
	e, alive := mw.world.Entity(hero)
	if mw.shop.class == sim.VisitInn && mw.mission.buildings.visits && alive {
		t.openQuestInn(mw, hero, e.Owner)
	}
	items, held := mw.world.CarriedItems(hero)
	if k < 0 || !alive || !e.Alive() || !held {
		return false
	}
	perStructure := !rule.campaign
	stock := mw.shop.shopStock(perStructure)
	if stock == nil {
		if stock = rule.stock(t); stock == nil {
			return false
		}
		stock.inputEpoch = new(byte)
		mw.shop.setShopStock(perStructure, mw.shop.structure, stock)
	}
	owner := uint32(e.Owner)
	v := &missionShopVisit{saved: *t, live: mw, hero: hero, owner: owner, room: room, rule: rule, given: -1}
	if mw.shop.class == sim.VisitInn && mw.mission.buildings.visits {
		v.inn = innSessionMode
	}
	v.building = sim.BuildingVisit{Entity: hero, Structure: mw.shop.structure, Class: mw.shop.class, Town: mw.shop.town}
	if v.building.Class == sim.VisitInn {
		v.building.OpenInn(mw.world, mw.innPrivilege(owner))
		var src entrySource
		if t.in.Archives != nil && t.in.Archives.Containers != nil {
			src = t.in.Archives.Containers
		}
		v.questText = installText(src, questTextSource.at(), t.in.textCode())
	}
	n := *t.sess
	town := *t.sess.Town
	town.cityObjects, town.open, town.gold = nil, false, purseGold(mw.world.Purse(owner))
	n.Town = &town
	n.Carried = mapload.CarryParty(mw.mission.party[k:k+1], mw.world, []sim.EntityID{hero})
	n.originalCity = nil
	var pack []sim.ItemInstance
	for _, it := range items {
		if u, ok := rule.viewOf(t.in.Table, it); ok {
			pack = append(pack, u.Clone())
		}
	}
	v.pack, v.end = rule.seat(&n, stock, mw.shop.town, pack)
	t.visit, t.sess = v, &n
	row := t.hostShopRow()
	row.bag = func(*CampaignSession, int) *[]sim.ItemInstance { return v.pack }
	row.settle = t.settleMissionDeal
	row.wornFixed = !mw.mission.buildings.visits || mw.shop.class != sim.VisitShop
	row.host.leave = t.Back
	t.bindShop(row)
	t.shopMember = 0
	if sv := t.squareView(); sv != nil {
		sv.EnterRoom(room)
	}
	if t.roomName() != room {
		t.dropMissionShop()
		return false
	}
	mw.shop.open = true
	return true
}

// MissionShopOpen reports whether the Shop page shows over a mission.
func (t *townScreen) MissionShopOpen() bool { return t != nil && t.visit != nil }

func (v *missionShopVisit) chooseInn(request uint32) bool {
	created, ok := v.building.ChooseInn(v.live.world, request)
	if !ok {
		return false
	}
	v.live.rememberCreatedActors(created)
	v.live.refreshPack()
	v.live.push()
	v.live.mission.buildings.dealt(v.live)
	return true
}

// closeMissionShop leaves the Shop room: its exit steps return the table,
// what the visit traded is committed, and the town screen stands as it stood
// before. The mission's pace restarts from the frame it resumes on.
func (t *townScreen) closeMissionShop() bool {
	v := t.visit
	t.squareView().ExitRoom(v.room)
	if v.building.Class != sim.VisitInn {
		t.commitMissionDeal(v)
	}
	t.takeMarkedQuest()
	t.dropMissionShop()
	v.live.last = time.Time{}
	return true
}

// dropMissionShop restores the town screen the visit stood over.
func (t *townScreen) dropMissionShop() {
	v := t.visit
	if v == nil {
		return
	}
	if t.row.dealOf != nil {
		v.keepStock(t.deal())
	}
	v.live.shop.open = false
	if v.live.world != nil {
		full, _ := v.live.world.WorldPassJustRan()
		v.live.refillShops(full)
	}
	if v.end != nil {
		v.end()
	}
	t.destroyRoomAudio()
	*t = v.saved
	t.roomAudio, t.audioRoom = nil, ""
}

// settleMissionDeal runs one Shop gesture and commits what it changed to the
// mission's world. A deal the world refuses leaves the page as it stood.
func (t *townScreen) settleMissionDeal(act func() ui.TownAction) ui.TownAction {
	v := t.visit
	shop, bag, gold := cloneShopMutation(t.deal()), cloneItemInstances(*v.pack), t.sess.Town.gold
	party := mapload.CloneParty(t.sess.Carried)
	a := act()
	if t.visit != v {
		return a
	}
	if !t.commitMissionDeal(v) {
		*t.deal(), *v.pack, t.sess.Town.gold, t.sess.Carried = *shop, bag, gold, party
		t.composeShopFaces()
		v.keepStock(t.deal())
		return ui.TownAction{}
	}
	return a
}

// commitMissionDeal makes the customer's pack and purse in the world what the
// page holds for him: his pack and his places on the table. It is one
// TradeCarried call, or none when nothing changed.
func (t *townScreen) commitMissionDeal(v *missionShopVisit) bool {
	mw := v.live
	deal := t.deal()
	v.keepStock(deal)
	held := cloneItemInstances(*v.pack)
	for _, p := range deal.Table() {
		if p.Mine {
			held = append(held, v.rule.placeUnits(deal, p)...)
		}
	}
	taken, ok := t.commitMissionWorn(v)
	if !ok {
		return false
	}
	stacks, ok := mw.world.CarriedStacks(v.hero)
	if !ok {
		return false
	}
	sold, bought := shopDealDiff(stacks, held, taken, v.rule, t.in.Table, t.row.bagUnit)
	purse, _ := purseWord(t.sess.Town.gold)
	if len(sold) == 0 && len(bought) == 0 && purse == mw.world.Purse(v.owner) {
		return true
	}
	if !mw.world.TradeCarried(v.hero, sold, bought, purse) {
		return false
	}
	*v.pack = slices.DeleteFunc(*v.pack, func(u sim.ItemInstance) bool {
		_, shown := v.rule.viewOf(t.in.Table, v.rule.worldOf(t.in.Table, u))
		return !shown
	})
	mw.refreshPack()
	mw.push()
	mw.mission.buildings.dealt(mw)
	return true
}

// commitMissionWorn makes the customer's body in the world what the page
// shows: each slot whose page item differs from the world's is put on from the
// world's pack, or taken off. An item the page wears that the world holds
// nowhere was bought straight onto the body and joins the pack in the same
// WearCarried call. It runs before the pack is settled, so the pack diff sees
// only real trades.
func (t *townScreen) commitMissionWorn(v *missionShopVisit) (taken []sim.ItemInstance, ok bool) {
	world := v.live.world
	have, haveOK := world.EquippedItems(v.hero)
	stacks, packed := world.CarriedStacks(v.hero)
	page := t.shopWornItemSlots(0)
	if !haveOK || !packed || page == nil {
		return nil, false
	}
	avail := make([]uint32, len(stacks))
	for k, s := range stacks {
		avail[k] = s.Count
	}
	var steps []sim.WearStep
	var bought []sim.ItemStack
	for slot := 1; slot <= sim.EquipSlots; slot++ {
		want, now := page[slot-1], have[slot-1]
		if want.Empty() && now.Empty() || !want.Empty() && !now.Empty() && sim.SameUnit(want, now, sim.UnitDeal) {
			continue
		}
		if want.Empty() {
			if !slices.ContainsFunc(page[:], func(o sim.ItemInstance) bool { return !o.Empty() && sim.SameUnit(o, now, sim.UnitDeal) }) {
				steps = append(steps, sim.WearStep{Slot: slot, Off: true})
				taken = append(taken, now)
			}
			continue
		}
		if !now.Empty() {
			taken = append(taken, now)
		}
		if k := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return sim.SameUnit(want, s.Instance(), sim.UnitDeal) }); k < 0 || avail[k] == 0 {
			bought = append(bought, newWorldUnit(want))
		} else {
			avail[k]--
		}
		displace := 0
		for other := 1; other <= sim.EquipSlots && displace == 0; other++ {
			if other != slot && page[other-1].Empty() && !have[other-1].Empty() {
				displace = other
				taken = append(taken, have[other-1])
			}
		}
		steps = append(steps, sim.WearStep{Item: want, Slot: slot, Displace: displace})
	}
	if len(steps) == 0 {
		return nil, true
	}
	return taken, world.WearCarried(v.hero, bought, steps)
}

// shopDealDiff matches the world's pack, unit by unit, against the units the
// page holds. An unmatched world unit is sold, named by its stack's index; an
// unmatched held unit is bought. A unit matches by every field the pack
// merges on but its saved object and its price, which the page's table does
// not keep.
//
// A unit the wear took off lands in the world's pack in the form it was worn
// in, which the page's pack cannot hold; the page holds it in the pack's own
// form (pageForm). Such a unit is converted: the world's unit is sold and
// the page's unit bought in its place, so the pack keeps one unit, now shown.
func shopDealDiff(stacks []sim.ItemStack, held, taken []sim.ItemInstance, rule *visitRule, table *mapload.Table, pageForm func(sim.ItemInstance) sim.ItemInstance) (sold []int, bought []sim.ItemStack) {
	used := make([]bool, len(held))
	takenUsed := make([]bool, len(taken))
	for e, s := range stacks {
		unit, shown := rule.viewOf(table, s.Instance())
		if !shown {
			for range s.Count {
				k := slices.IndexFunc(taken, func(u sim.ItemInstance) bool { return sim.SameUnit(s.Instance(), u, sim.UnitDeal) })
				for k >= 0 && takenUsed[k] {
					next := slices.IndexFunc(taken[k+1:], func(u sim.ItemInstance) bool { return sim.SameUnit(s.Instance(), u, sim.UnitDeal) })
					if next < 0 {
						k = -1
					} else {
						k += 1 + next
					}
				}
				if k < 0 {
					continue
				}
				form := pageForm(taken[k])
				j := 0
				for j < len(held) && (used[j] || !sim.SameUnit(form, held[j], sim.UnitDeal)) {
					j++
				}
				if j == len(held) {
					continue
				}
				takenUsed[k], used[j] = true, true
				sold = append(sold, e)
				bought = append(bought, newWorldUnit(rule.worldOf(table, held[j])))
			}
			continue
		}
		for range s.Count {
			j := 0
			for j < len(held) && (used[j] || !sim.SameUnit(unit, held[j], sim.UnitDeal)) {
				j++
			}
			if j == len(held) {
				sold = append(sold, e)
				continue
			}
			used[j] = true
		}
	}
	for j, h := range held {
		if !used[j] {
			bought = append(bought, newWorldUnit(rule.worldOf(table, h)))
		}
	}
	return sold, bought
}

// newWorldUnit is a unit the page puts into the world's pack: one unit that
// holds no saved object, since the world refuses a bought unit that names
// one and the unit the page took from the doll or the table still names its
// own.
func newWorldUnit(u sim.ItemInstance) sim.ItemStack {
	u.ObjectID = 0
	return sim.StackItem(u, 1)
}

func cloneItemInstances(items []sim.ItemInstance) []sim.ItemInstance {
	out := make([]sim.ItemInstance, len(items))
	for i, item := range items {
		out[i] = item.Clone()
	}
	return out
}
