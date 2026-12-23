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

// missionShopState is a map's visited buildings: the party member whose Shop or
// Inn visit waits for the page, and the stock each structure's visits trade
// with, drawn at the first visit and held while the map runs (DIV-4218).
type missionShopState struct {
	structure sim.StructureID
	customer  sim.EntityID
	waiting   bool
	class     sim.VisitClass
	town      int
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
		if shop.policy == nil {
			continue
		}
		seed := shopExtraRollSeed(shop.drawSeed ^ int64(id)<<32 ^ int64(full))
		if shop.refill(shopArrival{draw: seededShopDraw(seed), tables: shop.tables, table: shop.tbl, multiplier: shop.stockMultiplier, location: shop.location}) {
			s.pending[id] = 0
		}
	}
}

func (s *missionShopState) setShopStock(structure sim.StructureID, shop *Shop) {
	if s.stocks == nil {
		s.stocks = map[sim.StructureID]*Shop{}
	}
	s.stocks[structure] = shop
}

// keepStock stores the visit's shelves with the structure visited.
func (v *missionShopVisit) keepStock(shop *Shop) {
	v.live.pageFor(v.owner).shop.setShopStock(v.building.Structure, shop)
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

// missionShopVisit is the Shop page shown over a mission: the town screen as
// it stood before, the mission's world, and the packs of the player's units as
// the page trades with them. hero is the unit that came in.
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
	// members are the units the page's picker steps over, in the order of the
	// page's Carried, and packs the pack the page shows for each. customer is
	// the last of them that traded.
	members  []sim.EntityID
	packs    map[sim.EntityID]*[]sim.ItemInstance
	customer sim.EntityID
	end      func()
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

func (v *missionShopVisit) alive(id sim.EntityID) bool {
	if v == nil || v.live == nil || v.live.world == nil {
		return false
	}
	e, ok := v.live.world.Entity(id)
	return ok && e.Alive()
}

func (v *missionShopVisit) heroAlive() bool { return v != nil && v.alive(v.hero) }

type visitRule struct {
	rooms map[sim.VisitClass]string
	stock func(t *townScreen) *Shop
	seat  func(n *CampaignSession, stock *Shop, town int, pack []sim.ItemInstance) (*[]sim.ItemInstance, func())
	view  func(table *mapload.Table, unit sim.ItemInstance) (sim.ItemInstance, bool)
	world func(table *mapload.Table, unit sim.ItemInstance) sim.ItemInstance
	table func(s *Shop, p ShopPlace) []sim.ItemInstance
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
	rooms: map[sim.VisitClass]string{sim.VisitShop: "shop"},
	view:  sameItemView,
	world: sameItemWorld,
	table: stackUnits,
	stock: func(t *townScreen) *Shop {
		mw := t.sess.live
		if mw == nil || mw.mission == nil || mw.mission.state == nil {
			return nil
		}
		ceiling, ok := mapShopCeiling(mw.mission.state.Map, mw.shop.structure)
		if !ok {
			return nil
		}
		return t.sess.Town.newShopAt(t.switches.townInstall(t.in), ceiling)
	},
	seat: func(n *CampaignSession, stock *Shop, _ int, pack []sim.ItemInstance) (*[]sim.ItemInstance, func()) {
		n.Shop = stock
		return &pack, func() {}
	},
}

// OpenMissionShop shows the town's Shop room for the waiting customer. The
// room runs over a session of its own: the town's state with the customer's
// purse as its gold and the player's units as its party, the customer shown
// first, and the mission's stock as its deal. The town is not open in it, so no offer speaks and no save is
// admitted while the page shows. A Shop opens on a session map alone: both
// games refuse its page over a campaign mission (SHOP-203, R2-ENGINE-1910).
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
		!mw.mission.session() && mw.shop.class != sim.VisitInn {
		return false
	}
	mw.shop.waiting = false
	hero := mw.shop.customer
	k := mw.managedMember(hero)
	e, alive := mw.world.Entity(hero)
	if mw.shop.class == sim.VisitInn && mw.mission.buildings.visits && alive {
		t.openQuestInn(mw, hero, e.Owner)
	}
	if _, held := mw.world.CarriedStacks(hero); k < 0 || !alive || !e.Alive() || !held {
		return false
	}
	stock := mw.shop.stocks[mw.shop.structure]
	if stock == nil {
		if stock = rule.stock(t); stock == nil {
			return false
		}
		mw.shop.setShopStock(mw.shop.structure, stock)
	}
	owner := uint32(e.Owner)
	v := &missionShopVisit{saved: *t, live: mw, screen: t, hero: hero, customer: hero, owner: owner, room: room, rule: rule, given: -1}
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
	town.cityObjects, town.open, town.gold = nil, false, purseGold(mw.pageWorld().Purse(owner))
	n.Town = &town
	v.members = v.roster()
	n.Carried = v.party()
	n.originalCity = nil
	v.packs = map[sim.EntityID]*[]sim.ItemInstance{}
	for _, w := range v.worldPacks(t) {
		pack := w.left()
		if w.id == hero {
			v.packs[w.id], v.end = rule.seat(&n, stock, mw.shop.town, pack)
		} else {
			v.packs[w.id] = &pack
		}
	}
	t.visit, t.sess = v, &n
	v.readPackIndexes(t)
	row := t.hostShopRow()
	row.drunk = new([]sim.ItemInstance)
	row.bag, row.packOwner = func(_ *CampaignSession, member int) *[]sim.ItemInstance { return v.packs[v.member(member)] }, nil
	row.goods = unitDealGoods
	row.settle = t.settleMissionDeal
	row.wornFixed = mw.shop.class != sim.VisitShop
	row.doll = func() int32 { return mw.missionDoll(v.shown()) }
	row.host.leave = t.Back
	t.bindShop(row)
	t.shopMember = slices.Index(v.members, hero)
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

// CloseMissionShop leaves the page for a session that ended under it, a talk
// in it too.
func (t *townScreen) CloseMissionShop() {
	if t.MissionShopOpen() {
		t.closeMissionShop()
	}
}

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

// refreshPlayerPages refreshes each page of a session's map from the world,
// which runs on under it. A campaign's map is held under its page.
func (mw *mapWorld) refreshPlayerPages() {
	if mw == nil || mw.lockstep == nil && !mw.mission.session() {
		return
	}
	for _, p := range mw.pagesInSlotOrder() {
		if p.visit != nil {
			mw.refreshShopVisit(p)
		}
	}
}

// refreshShopVisit brings an open page's packs, purse and marks back to the
// world when no local command is in flight. When the shown unit died, or is no
// more the player's, the page shows another living one; with none left it is
// stale and refuses its next gesture.
func (mw *mapWorld) refreshShopVisit(p *playerPage) {
	if mw == nil || mw.world == nil || mw.mission == nil || p == nil || p.pagePending > 0 {
		return
	}
	v := p.visit
	if v == nil || v.live != mw || v.screen == nil || v.packs == nil || v.rule == nil {
		return
	}
	t := v.screen
	if t.visit != v {
		p.visit = nil
		return
	}
	shown, members := v.shown(), v.roster()
	if !v.alive(shown) || !slices.Contains(members, shown) {
		if k := slices.IndexFunc(members, v.alive); k >= 0 {
			shown = members[k]
		}
	}
	v.heroDead = !v.alive(shown) || !slices.Contains(members, shown)
	if v.heroDead {
		if v.building.Class == sim.VisitInn {
			v.given, v.givenMark, v.giveUp = -1, questMark{}, false
		}
		return
	}
	if v.building.Class == sim.VisitInn {
		v.refreshInnMarks(t)
	}
	if t.sess != nil {
		v.members = members
		t.sess.Carried = v.party()
		t.shopMember = slices.Index(members, shown)
	}
	v.readPacks(t)
	if t.sess != nil && t.sess.Town != nil {
		t.sess.Town.gold = purseGold(mw.world.Purse(v.owner))
	}
	v.readPackIndexes(t)
}

// closeMissionShop leaves the Shop room: its exit steps return the table,
// what the visit traded is committed, and the town screen stands as it stood
// before. The mission's pace restarts from the frame it resumes on.
func (t *townScreen) closeMissionShop() bool {
	v := t.visit
	if at := slices.Index(v.members, v.customer); at >= 0 && !v.trades(v.shown()) {
		// The table goes back to the last unit that traded.
		t.shopMember = at
	}
	t.squareView().ExitRoom(v.room)
	if v.live.lockstep != nil {
		// Each unit's pack is read again, so what lay on the table stays his
		// who offered it.
		if p := v.live.pageFor(v.owner); p.pagePending == 0 {
			v.live.refreshShopVisit(p)
		} else {
			v.readPacks(t)
		}
	}
	if v.building.Class != sim.VisitInn {
		t.commitMissionDeal(v)
	}
	t.takeMarkedQuest()
	t.dropMissionShop()
	v.live.last = time.Time{}
	if v.live.lockstep != nil {
		v.live.view.RenewMissionMusic()
	}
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
	p, queued := v.live.pageFor(v.owner), len(v.live.pending)
	if v.live.lockstep != nil {
		if p.pagePending == 0 {
			v.live.refreshShopVisit(p)
		} else if p.ahead == nil {
			return ui.TownAction{}
		}
	}
	was, shown := *p, v.shown()
	if !v.alive(shown) {
		return ui.TownAction{}
	}
	shop, bag, gold := cloneShopMutation(t.deal()), cloneItemInstances(*v.packs[shown]), t.sess.Town.gold
	party, drunk := mapload.CloneParty(t.sess.Carried), t.drunkLog()
	t.refusedDeal = false
	a := act()
	if t.visit != v {
		return a
	}
	moved := !sameShopGoods(shop, t.deal())
	p.goods = shop
	ok := (!moved || v.trades(shown)) && t.commitMissionDeal(v)
	p.goods = nil
	if !ok {
		if v.live.lockstep != nil {
			v.live.recallPage(was, queued)
		}
		*t.deal(), *v.packs[shown], t.sess.Town.gold, t.sess.Carried = *shop, bag, gold, party
		t.setDrunkLog(drunk)
		t.composeShopFaces()
		v.keepStock(t.deal())
		v.live.mission.buildings.dealt(v.live)
		return ui.TownAction{}
	}
	if moved {
		v.customer = shown
	}
	if t.refusedDeal {
		v.live.mission.buildings.dealt(v.live)
	}
	return a
}

// commitMissionDeal makes the shown unit's pack and the purse in the world what
// the page holds: his pack, each element where the page shows it, and the
// player's places on the table. A place holds what a unit's own pack in the
// world lost on the page, whichever unit offered it; what another unit lost and
// no place holds leaves him in the same TradeCarried call, which is one, or
// none when nothing changed. In lockstep the world is the one the commands in
// flight lead to.
func (t *townScreen) commitMissionDeal(v *missionShopVisit) bool {
	mw := v.live
	shown := v.shown()
	if !v.alive(shown) {
		return false
	}
	deal := t.deal()
	v.keepStock(deal)
	others, _ := v.otherPacks(t, shown)
	layout := v.packLayout(t, t.shopMemberIndex())
	taken, ok := t.commitMissionWorn(v, others, layout)
	if !ok {
		return false
	}
	others, offered := v.otherPacks(t, shown)
	held := append(cloneItemInstances(*v.packs[shown]), offered...)
	takes := packTakes(others)
	world := mw.pageWorld()
	stacks, ok := world.CarriedStacks(shown)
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
	moved := false
	if layout != nil {
		_, _, moved = layout.Arrange(stacks, world.PackIndex(shown))
	}
	traded := len(sold) != 0 || len(bought) != 0 || len(learned) != 0 || len(drunk) != 0 || len(takes) != 0 || purse != world.Purse(v.owner)
	if !traded && !moved {
		v.readPacks(t)
		return true
	}
	if !mw.tradeCarried(shown, sold, bought, purse, learned, drunk, layout, takes...) {
		return false
	}
	t.setDrunkLog(nil)
	v.readPacks(t)
	mw.refreshPack()
	mw.push()
	if traded {
		mw.mission.buildings.dealt(mw)
	}
	return true
}

// missionLearnedSpells are the spells the page's customer knows and the world's
// hero does not: the books he read in the Shop, which the deal teaches him in
// the same TradeCarried call that takes the books out of his pack.
func (t *townScreen) missionLearnedSpells(v *missionShopVisit) []uint16 {
	page := t.shopPartyMember(t.shopMemberIndex())
	e, ok := v.live.pageWorld().Entity(v.shown())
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

// commitMissionWorn makes the shown unit's body in the world what the page
// shows: each slot whose page item differs from the world's is put on from the
// world's pack, or taken off. An item the page wears that the unit's pack does
// not hold joins it in the same WearCarried call: out of the pack of the unit
// in others that lost it on the page, else bought straight onto the body. It
// runs before the pack is settled, so the pack diff sees only real trades.
func (t *townScreen) commitMissionWorn(v *missionShopVisit, others []worldPack, layout *sim.PackLayout) (taken []sim.ItemInstance, ok bool) {
	world := v.live.pageWorld()
	shown := v.shown()
	have, haveOK := world.EquippedItems(shown)
	stacks, packed := world.CarriedStacks(shown)
	page := t.shopWornItemSlots(t.shopMemberIndex())
	if !haveOK || !packed || page == nil {
		return nil, false
	}
	avail := make([]uint32, len(stacks))
	for k, s := range stacks {
		avail[k] = s.Count
	}
	var steps []sim.WearStep
	var bought []sim.ItemStack
	lost := make([]worldPack, len(others))
	for i, p := range others {
		lost[i] = worldPack{id: p.id}
	}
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
			for i := range others {
				if k := others[i].lost(want); k >= 0 {
					others[i].gone[k] = true
					lost[i].stack, lost[i].gone = append(lost[i].stack, others[i].stack[k]), append(lost[i].gone, false)
					break
				}
			}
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
	return taken, v.live.wearCarried(shown, bought, steps, layout, packTakes(lost)...)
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
