package game

import (
	"slices"
	"time"

	"againrom/pkg/formats/alm"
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
	if mw == nil || mw.world == nil || mw.mission == nil || !mw.mission.buildings.visits {
		return
	}
	full, ran := mw.world.WorldPassJustRan()
	if !ran || int32(full)%shopTickPeriod != 0 {
		return
	}
	for _, p := range mw.pagesInSlotOrder() {
		if len(p.shop.stocks) == 0 {
			continue
		}
		if p.shop.pending == nil {
			p.shop.pending = map[sim.StructureID]int32{}
		}
		for id := range p.shop.stocks {
			p.shop.pending[id]++
		}
		mw.refillPageShops(&p.shop, full)
	}
}

// refillShops is the session Shop pending refill: a stock with a pending
// count redraws all four shelves from its record unless a customer is at the
// Shop or an open deal holds the stock; the count then clears, otherwise it
// stays. The draw is seeded from the stock, the structure and the tick.
func (mw *mapWorld) refillShops(full uint32) {
	for _, p := range mw.pagesInSlotOrder() {
		mw.refillPageShops(&p.shop, full)
	}
}

func (mw *mapWorld) refillPageShops(s *missionShopState, full uint32) {
	for id, shop := range s.stocks {
		if shop == nil || s.pending[id] <= 0 || (s.open || s.waiting) && s.structure == id {
			continue
		}
		if shop.policy == nil || shop.policy.arrivalRefill == nil {
			continue
		}
		seed := shopExtraRollSeed(shop.drawSeed ^ int64(id)<<32 ^ int64(full))
		if shop.policy.arrivalRefill(shop, shopArrival{draw: seededShopDraw(seed), tables: shop.tables, table: shop.tbl, multiplier: shop.stockMultiplier, location: shop.location}) {
			s.pending[id] = 0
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
	v.live.pageFor(v.owner).shop.setShopStock(v.rule != nil && v.live.perStructure(v.rule), v.building.Structure, shop)
}

// perStructure reports whether each Shop structure keeps its own stock: on
// every session map, in either game, and in a game whose visits are not the
// campaign's.
func (mw *mapWorld) perStructure(rule *visitRule) bool {
	return !rule.campaign || mw.mission != nil && mw.mission.buildings.visits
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
		owner := mw.localSlot
		if e, ok := mw.world.Entity(v.Entity); ok && e.Owner != 0 {
			owner = e.Owner
		}
		p := mw.pageFor(owner)
		p.shop.inside = append(p.shop.inside, v.Entity)
		if mw.managedMember(v.Entity) < 0 {
			continue
		}
		mw.noteReturnCell(v.Entity)
		if mw.view != nil {
			p.shop.customer, p.shop.waiting, p.shop.class, p.shop.town = v.Entity, true, v.Class, v.Town
			p.shop.structure = v.Structure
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
			owner := mw.localSlot
			if e, ok := mw.world.Entity(u.Entity); ok && e.Owner != 0 {
				owner = e.Owner
			}
			p := mw.pageFor(owner)
			mw.noteReturnCell(u.Entity)
			p.shop.customer, p.shop.waiting, p.shop.class = u.Entity, true, sim.VisitShop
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
	screen    *townScreen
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
	inn       town.InnMode
	given     int
	givenMark questMark
	giveUp    bool
	about     string
	heroDead  bool
}

// questMark is the identity of the Inn card a page marked GIVEN, so a changed
// offer list cannot carry the mark to another card.
type questMark struct {
	Key      string
	Kind     uint8
	Subject  uint32
	Target   uint32
	Giver    uint32
	Count    uint8
	Duration uint32
	Item     uint16
	Amount   int32
}

func questMarkOf(o sim.InnOption) questMark {
	return questMark{Key: o.Key, Kind: o.Kind, Subject: o.Subject, Target: o.Target, Giver: o.Giver,
		Count: o.Count, Duration: o.Duration, Item: o.Item, Amount: o.Amount}
}

// refreshInnMarks revalidates the page's given and give-up marks against the
// world's current Inn list; a mark whose card changed is cleared.
func (v *missionShopVisit) refreshInnMarks(t *townScreen) {
	if v == nil || v.live == nil || v.live.world == nil || v.building.Class != sim.VisitInn {
		return
	}
	if _, held := v.building.InnHeld(v.live.world); !held {
		v.giveUp = false
	}
	if v.given < 0 {
		v.givenMark = questMark{}
		return
	}
	seats := t.questSeats()
	if v.given >= len(seats) || seats[v.given].quest == nil || questMarkOf(*seats[v.given].quest) != v.givenMark {
		v.given, v.givenMark = -1, questMark{}
	}
}

func (v *missionShopVisit) heroAlive() bool {
	if v == nil || v.live == nil || v.live.world == nil {
		return false
	}
	e, ok := v.live.world.Entity(v.hero)
	return ok && e.Alive()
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

// mapShopCeiling is the stock value cap of the first game's Shop structure on
// m: its signed placement word times 1000 (ALM-CLS-037, SHOP-CAP-004).
func mapShopCeiling(m *alm.Map, structure sim.StructureID) (int32, bool) {
	if m == nil || int(structure) < 0 || int(structure) >= len(m.Objects) {
		return 0, false
	}
	return int32(int16(m.Objects[structure].Field0C)) * 1000, true
}

var chapterVisits = visitRule{
	rooms:    map[sim.VisitClass]string{sim.VisitShop: "shop"},
	campaign: true,
	view:     sameItemView,
	world:    sameItemWorld,
	table:    stackUnits,
	stock: func(t *townScreen) *Shop {
		if mw := t.sess.live; mw != nil && mw.mission != nil && mw.mission.state != nil &&
			mw.mission.buildings.visits && mw.shop.class == sim.VisitShop {
			if ceiling, ok := mapShopCeiling(mw.mission.state.Map, mw.shop.structure); ok {
				return t.sess.Town.newShopAt(t.switches.townInstall(t.in), ceiling)
			}
		}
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
	perStructure := mw.perStructure(rule)
	stock := mw.shop.shopStock(perStructure)
	if stock == nil {
		if stock = rule.stock(t); stock == nil {
			return false
		}
		stock.inputEpoch = new(byte)
		mw.shop.setShopStock(perStructure, mw.shop.structure, stock)
	}
	owner := uint32(e.Owner)
	v := &missionShopVisit{saved: *t, live: mw, screen: t, hero: hero, owner: owner, room: room, rule: rule, given: -1}
	if mw.shop.class == sim.VisitInn && mw.mission.buildings.visits {
		v.inn = innSessionMode
	}
	v.building = sim.BuildingVisit{Entity: hero, Structure: mw.shop.structure, Class: mw.shop.class, Town: mw.shop.town}
	if v.building.Class == sim.VisitInn {
		mw.openInn(v.building, mw.innPrivilege(owner))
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
	row.drunk = new([]sim.ItemInstance)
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
	p := mw.pageFor(owner)
	p.shop.open = true
	p.visit = v
	return true
}

// MissionShopOpen reports whether the Shop page shows over a mission.
func (t *townScreen) MissionShopOpen() bool { return t != nil && t.visit != nil }

func (v *missionShopVisit) chooseInn(request uint32) bool {
	if !v.heroAlive() {
		return false
	}
	created, ok := v.live.chooseInn(v.building, request)
	if !ok {
		return false
	}
	v.live.rememberCreatedActors(created)
	v.live.refreshPack()
	v.live.push()
	v.live.mission.buildings.dealt(v.live)
	return true
}

// refreshPlayerPages refreshes each page whose subject changed under it from
// the world; single-player pages keep their own immediate path.
func (mw *mapWorld) refreshPlayerPages() {
	if mw == nil || mw.lockstep == nil {
		return
	}
	for _, p := range mw.pagesInSlotOrder() {
		if p.visit != nil {
			mw.refreshShopVisit(p)
		}
	}
}

// refreshShopVisit brings an open page's pack, purse and marks back to the
// world when no local deal is in flight. A page whose hero died is left stale
// and refuses its next gesture.
func (mw *mapWorld) refreshShopVisit(p *playerPage) {
	if mw == nil || mw.world == nil || mw.mission == nil || p == nil || p.pagePending > 0 {
		return
	}
	v := p.visit
	if v == nil || v.live != mw || v.screen == nil || v.pack == nil || v.rule == nil {
		return
	}
	t := v.screen
	if t.visit != v {
		p.visit = nil
		return
	}
	_, alive := mw.world.Entity(v.hero)
	v.heroDead = !alive
	if !alive {
		if v.building.Class == sim.VisitInn {
			v.given, v.givenMark, v.giveUp = -1, questMark{}, false
		}
		return
	}
	if v.building.Class == sim.VisitInn {
		v.refreshInnMarks(t)
	}
	items, held := mw.world.CarriedItems(v.hero)
	if !held {
		return
	}
	pack := make([]sim.ItemInstance, 0, len(items))
	for _, it := range items {
		if u, ok := v.rule.viewOf(t.in.Table, it); ok {
			pack = append(pack, u.Clone())
		}
	}
	if shop := t.deal(); shop != nil {
		table := shop.Table()
		for i := len(table) - 1; i >= 0; i-- {
			pl := table[i]
			if !pl.Mine {
				continue
			}
			units := v.rule.placeUnits(shop, pl)
			used := make([]bool, len(pack))
			backed := true
			for _, u := range units {
				k := -1
				for j := range pack {
					if !used[j] && sim.SameUnit(pack[j], u, sim.UnitDeal) {
						k = j
						break
					}
				}
				if k < 0 {
					backed = false
					break
				}
				used[k] = true
			}
			if !backed {
				shop.table = slices.Delete(shop.table, i, i+1)
				continue
			}
			kept := pack[:0]
			for j, u := range pack {
				if !used[j] {
					kept = append(kept, u)
				}
			}
			pack = kept
		}
	}
	*v.pack = pack
	if t.sess == nil {
		return
	}
	if t.sess.Town != nil {
		t.sess.Town.gold = purseGold(mw.world.Purse(v.owner))
	}
	if k := mw.managedMember(v.hero); k >= 0 && k < len(mw.mission.party) {
		t.sess.Carried = mapload.CarryParty(mw.mission.party[k:k+1], mw.world, []sim.EntityID{v.hero})
	}
}

// closeMissionShop leaves the Shop room: its exit steps return the table,
// what the visit traded is committed, and the town screen stands as it stood
// before. The mission's pace restarts from the frame it resumes on.
func (t *townScreen) closeMissionShop() bool {
	v := t.visit
	t.squareView().ExitRoom(v.room)
	if v.live.lockstep != nil {
		p := v.live.pageFor(v.owner)
		if p.pagePending == 0 {
			v.live.refreshShopVisit(p)
		}
	}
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
	if p := v.live.pageFor(v.owner); p != nil {
		p.shop.open = false
		p.pagePending = 0
		if p.visit == v {
			p.visit = nil
		}
	}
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
	if v == nil {
		return ui.TownAction{}
	}
	if v.live.lockstep != nil {
		p := v.live.pageFor(v.owner)
		if p.pagePending == 0 {
			v.live.refreshShopVisit(p)
		}
		if !v.heroAlive() {
			return ui.TownAction{}
		}
	} else if !v.heroAlive() {
		return ui.TownAction{}
	}
	shop, bag, gold := cloneShopMutation(t.deal()), cloneItemInstances(*v.pack), t.sess.Town.gold
	party, drunk := mapload.CloneParty(t.sess.Carried), t.drunkLog()
	a := act()
	if t.visit != v {
		return a
	}
	if !t.commitMissionDeal(v) {
		*t.deal(), *v.pack, t.sess.Town.gold, t.sess.Carried = *shop, bag, gold, party
		t.setDrunkLog(drunk)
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
	if !v.heroAlive() {
		return false
	}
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
	learned := t.missionLearnedSpells(v)
	var drunk []sim.ItemStack
	for _, item := range t.drunkLog() {
		drunk = append(drunk, sim.StackItem(v.rule.worldOf(t.in.Table, item), 1))
	}
	if len(sold) == 0 && len(bought) == 0 && len(learned) == 0 && len(drunk) == 0 && purse == mw.world.Purse(v.owner) {
		return true
	}
	if !mw.tradeCarried(v.hero, sold, bought, purse, learned, drunk) {
		return false
	}
	t.setDrunkLog(nil)
	*v.pack = slices.DeleteFunc(*v.pack, func(u sim.ItemInstance) bool {
		_, shown := v.rule.viewOf(t.in.Table, v.rule.worldOf(t.in.Table, u))
		return !shown
	})
	mw.refreshPack()
	mw.push()
	mw.mission.buildings.dealt(mw)
	return true
}

// missionLearnedSpells are the spells the page's customer knows and the world's
// hero does not: the books he read in the Shop, which the deal teaches him in
// the same TradeCarried call that takes the books out of his pack.
func (t *townScreen) missionLearnedSpells(v *missionShopVisit) []uint16 {
	page := t.shopPartyMember(0)
	e, ok := v.live.world.Entity(v.hero)
	if page == nil || !ok {
		return nil
	}
	var learned []uint16
	for spell := uint16(0); spell < 32; spell++ {
		if page.KnownSpells&^e.KnownSpells&(1<<spell) != 0 {
			learned = append(learned, spell)
		}
	}
	return learned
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
	return taken, v.live.wearCarried(v.hero, bought, steps)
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

// drunkLog is a copy of the potions drunk on the page since the last commit.
func (t *townScreen) drunkLog() []sim.ItemInstance {
	if t.row.drunk == nil {
		return nil
	}
	return slices.Clone(*t.row.drunk)
}

func (t *townScreen) setDrunkLog(log []sim.ItemInstance) {
	if t.row.drunk != nil {
		*t.row.drunk = log
	}
}
