package game

import (
	"cmp"
	"image"
	"slices"
	"time"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// missionShopState is one player's visits: his unit whose Shop or Inn visit
// waits for the page, and his units inside a building.
type missionShopState struct {
	structure sim.StructureID
	customer  sim.EntityID
	waiting   bool
	class     sim.VisitClass
	town      int
	open      bool
	inside    []sim.EntityID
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
		mw.enterMapShop(v)
		owner := mw.localSlot
		if e, ok := mw.world.Entity(v.Entity); ok && e.Owner != 0 {
			owner = e.Owner
		}
		p := mw.pageFor(owner)
		p.shop.inside = append(p.shop.inside, v.Entity)
		mw.noteReturnCell(owner, v.Entity)
		if mw.managedMember(v.Entity) < 0 {
			continue
		}
		if mw.view != nil {
			p.shop.customer, p.shop.waiting, p.shop.class, p.shop.town = v.Entity, true, v.Class, v.Town
			p.shop.structure = v.Structure
			mw.view.RaiseCover(ui.CoverShop)
		}
	}
}

// settleVisits sends out each of the player's units inside a building whose
// page neither shows nor comes.
func (mw *mapWorld) settleVisits() {
	s := &mw.shop
	if len(s.inside) == 0 {
		return
	}
	coming := s.waiting && mw.view != nil && mw.view.CoverRaised(ui.CoverShop)
	if !s.open && !coming {
		s.waiting = false
	}
	var stay []sim.EntityID
	for _, id := range s.inside {
		if coming && id == s.customer || s.open && (mw.visit == nil || mw.visit.hero == id) {
			stay = append(stay, id)
			continue
		}
		mw.pending = append(mw.pending, sim.LeaveBuilding(id))
	}
	s.inside = stay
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
	inn town.InnMode
	// page is the visit's own description, nil for the town's; seatPictures
	// are the card pictures made for it.
	page         *town.Description
	seatPictures map[questMark][]image.Image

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

// boxOpen reports a box of the page's own over it: About quest or a talk.
func (v *missionShopVisit) boxOpen() bool {
	return v != nil && (v.about != "" || v.screen.talkOpen())
}

func (v *missionShopVisit) heroAlive() bool { return v != nil && v.alive(v.hero) }

type visitRule struct {
	rooms map[sim.VisitClass]string
	// innPage is the description a session map's Inn page reads where the
	// game's town has no such room; nil reads the town's.
	innPage func() *town.Description
	seat    func(n *CampaignSession, stock *Shop, town int, pack []sim.ItemInstance) (*[]sim.ItemInstance, func())
	view    func(table *mapload.Table, unit sim.ItemInstance) (sim.ItemInstance, bool)
	world   func(table *mapload.Table, unit sim.ItemInstance) sim.ItemInstance
}

func (r *visitRule) viewOf(table *mapload.Table, u sim.ItemInstance) (sim.ItemInstance, bool) {
	return r.view(table, u)
}

func (r *visitRule) worldOf(table *mapload.Table, u sim.ItemInstance) sim.ItemInstance {
	return r.world(table, u)
}

func sameItemView(_ *mapload.Table, u sim.ItemInstance) (sim.ItemInstance, bool) { return u, true }

func sameItemWorld(_ *mapload.Table, u sim.ItemInstance) sim.ItemInstance { return u }

// stackUnits expands staged units directly.
func stackUnits(item ShopItem) []sim.ItemInstance {
	var out []sim.ItemInstance
	for n := int32(0); n < item.Count; n++ {
		out = append(out, item.Instance())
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
	rooms:   map[sim.VisitClass]string{sim.VisitShop: "shop", sim.VisitInn: "inn"},
	innPage: mapInnTown,
	view:    sameItemView,
	world:   sameItemWorld,
	seat: func(n *CampaignSession, stock *Shop, _ int, pack []sim.ItemInstance) (*[]sim.ItemInstance, func()) {
		n.Shop = stock
		return &pack, func() {}
	},
}

// OpenMissionShop shows the town's Shop room for the waiting customer. The
// room runs over a session of its own: the town's state with the customer's
// purse as its gold and the player's units as its party, and the World's goods
// of the building as its deal. The town is not open in it, so no offer speaks
// and no save is admitted while the page shows. A Shop opens on a session map alone: both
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
		!mw.mission.session() && (mw.shop.class != sim.VisitInn || rule.innPage != nil) {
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
	stock := mw.mapShop(mw.shop.structure, mw.shop.town)
	if stock == nil || stock.profile() != t.townShopProfile() || stock.profile().rawStream && secondOf(t.sess) == nil {
		return false
	}
	if goods, _, ok := mw.pageWorld().ShopStockFor(mw.shop.structure, uint32(e.Owner)); ok && mw.shop.class == sim.VisitShop {
		stock.shelveWorld(goods.Shelves)
	}
	owner := uint32(e.Owner)
	v := &missionShopVisit{saved: *t, live: mw, screen: t, hero: hero, customer: hero, owner: owner, room: room, rule: rule, given: -1}
	if mw.shop.class == sim.VisitInn && mw.mission.buildings.visits {
		v.inn = innSessionMode
		if rule.innPage != nil {
			v.page = rule.innPage()
		}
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
	town.cityObjects, town.open, town.gold = nil, false, int(mw.pageWorld().Balance(owner))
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
	t.bindTalk(t)
	t.above = mw
	if v.page != nil {
		// The page's scenes are the visit's own; the town's come back at its
		// end.
		t.room, t.composed = roomSquare, newTownSceneState(nil)
	}
	v.readPackIndexes(t)
	row := t.hostShopRow()
	row.drunk = new([]sim.ItemInstance)
	row.bag, row.packOwner = func(_ *CampaignSession, member int) *[]sim.ItemInstance { return v.packs[v.member(member)] }, nil
	row.goods = unitDealGoods
	row.undoBagSize = nil
	row.settle = t.settleMissionDeal
	row.wornFixed = mw.shop.class != sim.VisitShop
	row.doll = func() int32 { return mw.missionDoll(v.shown()) }
	row.host.leave = t.Back
	stepped := row.host.stepped
	row.host.stepped = func(from, to mapload.PartyMember) {
		if stepped != nil {
			stepped(from, to)
		}
		v.selectShown()
	}
	t.bindShop(row)
	// A Shop shows the player's own hero first, whoever came in (TOWN-827); an
	// Inn's one member is his who did.
	t.shopMember = 0
	v.readPackPlaces()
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
	v.selectShown()
	return true
}

// selectShown selects the unit the Shop page shows, as its opening and each
// step to another unit do; closing it selects none (R2-ENGINE-6442, TOWN-827).
// An Inn's opening only takes an armed order off (R2-ENGINE-6853).
func (v *missionShopVisit) selectShown() {
	switch {
	case v.live.view == nil:
	case v.building.Class == sim.VisitShop:
		v.live.view.SelectShown(uint32(v.shown()))
	default:
		v.live.view.CancelArmed()
	}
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
	v.refreshGoods(t)
	v.readPacks(t)
	if t.sess != nil && t.sess.Town != nil {
		t.sess.Town.gold = int(mw.world.Balance(v.owner))
	}
	v.readPackIndexes(t)
}

// closeMissionShop leaves the Shop room: its exit steps return the table,
// what the visit traded is committed, and the town screen stands as it stood
// before. The mission's pace restarts from the frame it resumes on.
func (t *townScreen) closeMissionShop() bool {
	v := t.visit
	if shown := v.shown(); v.building.Class == sim.VisitShop && v.live.view != nil && v.alive(shown) {
		v.live.view.KeepSelected(uint32(shown))
	}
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
	v.live.shop.open = false
	v.keepPackPlaces()
	if p := v.live.pageFor(v.owner); p != nil {
		p.shop.open = false
		if p.visit == v {
			p.visit = nil
		}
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
	purse := int64(t.sess.Town.gold)
	learned := t.missionLearnedSpells(v)
	var drunk []sim.ItemStack
	for _, item := range t.drunkLog() {
		drunk = append(drunk, newWorldUnit(v.rule.worldOf(t.in.Table, item)))
	}
	moved := false
	if layout != nil {
		_, _, moved = layout.Arrange(stacks, world.PackIndex(shown))
	}
	stock := v.stockChange(t, world)
	traded := stock != nil && len(stock.Take)+len(stock.Give) != 0 || len(sold) != 0 || len(bought) != 0 || len(learned) != 0 || len(drunk) != 0 || len(takes) != 0 || purse != world.Balance(v.owner)
	if !traded && !moved && stock == nil {
		v.readPacks(t)
		return true
	}
	if !mw.tradeCarried(shown, sold, bought, purse, learned, drunk, layout, stock, takes...) {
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
	extra := sim.PositionSlots(world.Positions(shown), t.shopPartyMember(t.shopMemberIndex()).Positions)
	for at, want := range sim.Worn(page, extra...) {
		slot, now := at+1, world.WornAt(shown, at+1)
		if want.Empty() && now.Empty() || !want.Empty() && !now.Empty() && sameDealObject(want, now) {
			continue
		}
		if want.Empty() {
			moved := false
			for _, other := range sim.Worn(page, extra...) {
				if !other.Empty() && sameDealObject(other, now) {
					moved = true
					break
				}
			}
			if !moved {
				steps = append(steps, sim.WearStep{Slot: slot, Off: true})
				taken = append(taken, now)
			}
			continue
		}
		if !now.Empty() {
			taken = append(taken, now)
		}
		k := slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return sameDealObject(want, s.Instance()) })
		if k < 0 {
			k = slices.IndexFunc(stacks, func(s sim.ItemStack) bool { return sim.SameUnit(want, s.Instance(), sim.UnitDeal) })
		}
		if k < 0 || avail[k] == 0 {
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
		for other, piece := range sim.Worn(page) {
			if at < sim.EquipSlots && other != at && piece.Empty() && !have[other].Empty() {
				displace = other + 1
				taken = append(taken, have[other])
				break
			}
		}
		steps = append(steps, sim.WearStep{Item: want, Slot: slot, Displace: displace})
	}
	if len(steps) == 0 {
		return nil, true
	}
	// What he bought onto the body leaves the shelves with the same command.
	var stock *sim.ShopChange
	if len(bought) != 0 {
		stock = v.stockChange(t, world)
	}
	return taken, v.live.wearCarried(shown, bought, steps, layout, stock, packTakes(lost)...)
}

// shopDealDiff matches the world's pack, unit by unit, against the units the
// page holds. An unmatched world unit is sold, named by its stack's index; an
// unmatched held unit is bought. A unit matches by every field the pack
// merges on but its saved object and its price, which the page may restate.
// The price orders the match: every unit claims one of its own price before
// any claims one of another, so the cell the page kept is the one that stays.
//
// A unit the wear took off lands in the world's pack in the form it was worn
// in, which the page's pack cannot hold; the page holds it in the pack's own
// form (pageForm). Such a unit is converted: the world's unit is sold and
// the page's unit bought in its place, so the pack keeps one unit, now shown.
func shopDealDiff(stacks []sim.ItemStack, held, taken []sim.ItemInstance, rule *visitRule, table *mapload.Table, pageForm func(sim.ItemInstance) sim.ItemInstance) (sold []int, bought []sim.ItemStack) {
	used := make([]bool, len(held))
	takenUsed := make([]bool, len(taken))
	left := make([]uint32, len(stacks))
	for e, s := range stacks {
		if _, shown := rule.viewOf(table, s.Instance()); !shown {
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
				j := dealIndex(held, form, func(k int) bool { return !used[k] })
				if j < 0 {
					continue
				}
				takenUsed[k], used[j] = true, true
				sold = append(sold, e)
				bought = append(bought, newWorldUnit(rule.worldOf(table, held[j])))
			}
			continue
		}
		left[e] = s.Count
	}
	// Every recorded object claims itself before any unit claims a twin of its
	// price. Where the page lost a mark, recorded units claim first, so the
	// spare ones leave.
	claim := func(e int, own, priced bool) {
		unit, shown := rule.viewOf(table, stacks[e].Instance())
		if !shown {
			return
		}
		for ; left[e] > 0; left[e]-- {
			k := dealIndex(held, unit, func(k int) bool { return !used[k] && (!own || held[k].HandMark() == unit.HandMark()) })
			if k < 0 || priced && held[k].Price != unit.Price {
				return
			}
			used[k] = true
		}
	}
	order := make([]int, len(stacks))
	for e := range order {
		order[e] = e
	}
	for _, priced := range []bool{true, false} {
		for _, e := range order {
			claim(e, true, priced)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(min(stacks[b].Instance().HandMark(), 1), min(stacks[a].Instance().HandMark(), 1))
	})
	for _, e := range order {
		claim(e, false, true)
	}
	for _, e := range order {
		claim(e, false, false)
	}
	for e := range stacks {
		for range left[e] {
			sold = append(sold, e)
		}
	}
	for j, h := range held {
		if !used[j] {
			bought = append(bought, newWorldUnit(rule.worldOf(table, h)))
		}
	}
	return sold, bought
}

// sameDealObject reports one unit of the page and of the World: equal, and the
// same recorded object if either is one.
func sameDealObject(a, b sim.ItemInstance) bool {
	return sim.SameUnit(a, b, sim.UnitDeal) && a.HandMark() == b.HandMark()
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
