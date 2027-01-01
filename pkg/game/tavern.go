package game

import (
	"cmp"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// TavernOffer is one whole-squad cell on the town screen.
type TavernOffer struct {
	Type       int
	Count      int
	Capacity   int
	Price      int
	Hired      bool
	Affordable bool
}

func (t *townScreen) tavernMercenaries() []TavernOffer {
	if t == nil || t.sess == nil || t.sess.Town == nil {
		return nil
	}
	var out []TavernOffer
	for _, o := range innOffers(nil, innState{hire: t.sess.Town.hires(), home: t.sess.Town, table: t.in.Table}) {
		out = append(out, TavernOffer{Type: o.npc, Count: o.count, Capacity: o.capacity, Price: o.price,
			Hired: o.high, Affordable: o.affordable})
	}
	return out
}

// tavernRule is the mercenary rule of the shipped catalog that states one.
// Its stock-id-phase is the stock unit id of type 1 when no LOAD gave the
// allocator's state: the original builds one stock unit per type 1..15 in
// type order at tavern entry and lists them in the walk of its actor map
// (TAVERN-ORDER-015). It is 2, the lowest id a hero alone leaves clear, for a
// mission's end frees its Buildings' ids (TAVERN-153). Its stock-types is the
// number of stock units command 0x37 builds.
var tavernRule *town.MercenaryRule

// actorMapBuckets is the bucket count of the client's actor map
// (DLG-ORDER-085, ANIM-449).
const actorMapBuckets = 17

// tavernStockWalk is the mercenary types 1..15 in the order the actor-map walk
// visits their stock units, given the ids of types 1..15: bucket
// `(id >> 4) % size` from 0, each bucket's chain from its head, and the client
// inserts at the head, so units of one bucket come out newest first
// (TAVERN-ORDER-038). Without ids it takes the rule's phase.
func tavernStockWalk(ids []uint32) []int {
	types := tavernRule.StockTypes
	if len(ids) != types {
		ids = make([]uint32, types)
		for i := range ids {
			ids[i] = uint32(tavernRule.StockIDPhase + i)
		}
	}
	out := make([]int, 0, types)
	for typ := 1; typ <= types; typ++ {
		out = append(out, typ)
	}
	slices.SortStableFunc(out, func(a, b int) int {
		if c := cmp.Compare(ids[a-1]&0xffff>>4%actorMapBuckets, ids[b-1]&0xffff>>4%actorMapBuckets); c != 0 {
			return c
		}
		return cmp.Compare(b, a)
	})
	return out
}

// enterTavern gives the stock units of types 1..15 the ids of this entry: the
// lowest clear bits in type order (SAV-926, SAV-927, MOVE-ID-016). Leaving the
// tavern frees none, so each entry goes on from the last (TAVERN-077); the ids
// of the hired men of party are given at the exit (commitHires) and freed here.
// A town no mission or LOAD gave a set starts with party's own ids and at the
// rule's phase at least.
func (t *Town) enterTavern(party []mapload.PartyMember) {
	if t == nil {
		return
	}
	if t.tavernIDs == nil {
		t.tavernIDs, t.partyIDs = sim.NewRuntimeIDSet(), nil
	}
	t.giveRuntimeIDs(party, false)
	for _, p := range party {
		if p.Hired() {
			t.tavernIDs.Release(t.partyIDs[p.ID])
			delete(t.partyIDs, p.ID)
		}
	}
	for id := t.tavernIDs.LowestClear(); id != 0 && id < uint32(tavernRule.StockIDPhase); id = t.tavernIDs.LowestClear() {
		t.tavernIDs.Take(1)
	}
	t.tavernStockIDs = t.tavernIDs.Take(tavernRule.StockTypes)
}

// giveRuntimeIDs gives each hired man of party, in order, the lowest clear id,
// or each other member that has none yet.
func (t *Town) giveRuntimeIDs(party []mapload.PartyMember, hired bool) {
	if t == nil || t.tavernIDs == nil {
		return
	}
	for _, p := range party {
		if p.ID == "" || p.Hired() != hired || !hired && t.partyIDs[p.ID] != 0 {
			continue
		}
		if t.partyIDs == nil {
			t.partyIDs = map[string]uint32{}
		}
		for _, id := range t.tavernIDs.Take(1) {
			t.partyIDs[p.ID] = id
		}
	}
}

// takeRuntimeIDs takes over the set the won mission's World w leaves: the
// members of party, the actors ids of w, keep their ids. A hired man of the
// band the mission's end keeps is freed at the next tavern entry, and nothing
// takes an id before it; the id of any other hired unit stays marked
// (TAVERN-077, PARTY-ENDCULL-026).
func (t *Town) takeRuntimeIDs(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID) {
	if t == nil || w == nil {
		return
	}
	carried := map[sim.EntityID]uint32{}
	for _, e := range w.EntityView() {
		carried[e.ID] = e.SourceBinding.RuntimeID
	}
	marks, kept := w.RuntimeIDsAfterMission(), map[string]uint32{}
	for key, id := range t.partyIDs {
		kept[key] = id
	}
	for i, p := range party[:min(len(party), len(ids))] {
		id := carried[ids[i]]
		delete(kept, p.ID)
		switch {
		case id == 0:
		case !p.Hired():
			kept[p.ID] = id
		case sim.InPersistBand(p.Class):
			marks.Release(id)
		}
	}
	for key, id := range kept {
		if !marks.Marked(id) {
			delete(kept, key)
		}
	}
	t.tavernIDs, t.tavernStockIDs, t.partyIDs = marks, nil, kept
}

// seatRuntimeIDs hands the town's set and its party's ids to a new mission.
func (t *Town) seatRuntimeIDs(ms *Mission) {
	if t == nil || t.tavernIDs == nil {
		return
	}
	var kept []sim.ActorRuntimeIDLoad
	for i, p := range ms.Party[:min(len(ms.Party), len(ms.Start.IDs))] {
		if id := t.partyIDs[p.ID]; id != 0 {
			kept = append(kept, sim.ActorRuntimeIDLoad{Entity: ms.Start.IDs[i], Saved: id})
		}
	}
	ms.World.CarryRuntimeIDs(t.tavernIDs, kept)
}

// loadedTavernIDs is the allocator the first tavern entry after a LOAD of
// saved meets. The bitmap is the one LOAD leaves (SAV-1372); command 0x37
// first removes each party actor whose type byte is non-zero and frees its id
// (SAV-1136), and only a loaded Human mercenary of an NPC row keeps that byte
// (SAV-1137). Nil when the document does not decode.
func loadedTavernIDs(saved []byte, chars []sav.Character, table *mapload.Table) *sim.RuntimeIDSet {
	doc, origins := decodeSavedDocument(saved)
	if doc.Document == nil {
		return nil
	}
	var released []uint32
	for _, c := range chars {
		if _, ok := originalMercenaryType(c, table); ok && uint8(c.DisplayBacking) != 0 {
			released = append(released, c.RuntimeID)
		}
	}
	return sim.RuntimeIDsAfterLoad(runtimeIDLoads(doc.Document, origins), released)
}

func (t *townScreen) mercenaryPrice(typ, count int) (int, bool) {
	if t == nil || t.sess == nil || t.sess.Town == nil {
		return 0, false
	}
	p := t.sess.Town.hires()
	r, ok := p.row(typ)
	if !ok {
		return 0, false
	}
	return p.cost(t.hireState(), r, count)
}

// hireState is the state the tavern's hires are read over.
func (t *townScreen) hireState() hireState {
	return hireState{town: t.sess.Town, table: t.in.Table}
}

// squadLevel is the level the squad of type typ is hired at now, the chapter's
// for a number that is none.
func (t *townScreen) squadLevel(typ int) int {
	if r, ok := t.sess.Town.hires().row(typ); ok {
		return r.stageOf(t.hireState())
	}
	return mercenaryLevel(t.sess.Town.Chapter())
}

// mercenarySquadPrice is the game's own price of a squad, which
// hireProfile.cost and hireProfile.refund read. Keeping the mission argument
// here also lets the installed campaign census exercise every shipped row
// without mutating live town progress.
func mercenarySquadPrice(table *mapload.Table, mission, typ, count int) (int, bool) {
	if table == nil || table.NPC == nil || count <= 0 {
		return 0, false
	}
	terms, ok := table.NPC.Mercenary(int32(typ))
	if !ok {
		return 0, false
	}
	factor := mercenaryUnitPrice(mission)
	if factor <= 0 {
		return 0, false
	}
	return (int(terms.PriceA) + count*int(terms.PriceB)) * factor, true
}

func (t *townScreen) mercenaryPartyCount(typ int) int {
	n := 0
	for _, member := range t.sess.Carried {
		if member.Membership().Matches(mapload.TavernMember, typ) {
			n++
		}
	}
	return n
}

// pressMercenary hires or returns a squad the way the tavern's upper button
// does. A hire refused for its price raises the tavern's hire-short room event
// and posts no line; no other refusal posts a line either (TAVERN-LINES-022).
func (t *townScreen) pressMercenary(typ int) {
	if t == nil || t.sess == nil || t.sess.Town == nil {
		return
	}
	hired := t.squadHired(typ)
	if _, ok := t.toggleMercenary(typ); ok {
		if hired {
			t.raiseRoomEvent(roomTavern, roomEventDismiss)
		} else {
			t.raiseRoomEvent(roomTavern, roomEventHire)
		}
		return
	}
	if !hired {
		if price, priced := t.mercenaryPrice(typ, t.squadMen(typ)); priced && price > t.sess.Town.Gold() {
			t.raiseRoomEvent(roomTavern, roomEventHireShort)
		}
	}
}

// squadHired reports whether this town holds the squad of type typ hired.
func (t *townScreen) squadHired(typ int) bool {
	r, ok := t.sess.Town.hires().row(typ)
	return ok && r.cells.read(t.hireState(), r).mark != 0
}

// squadMen is the men the tavern has of type typ.
func (t *townScreen) squadMen(typ int) int {
	r, ok := t.sess.Town.hires().row(typ)
	if !ok {
		return 0
	}
	return r.stand(t.hireState()).men
}

func (t *townScreen) toggleMercenary(typ int) (string, bool) {
	if t == nil || t.sess == nil || t.sess.Town == nil {
		return "tavern unavailable", false
	}
	tw := t.sess.Town
	p, s := tw.hires(), t.hireState()
	row, _ := p.row(typ)
	if t.squadHired(typ) {
		price, ok := p.refund(s, row)
		if !ok {
			return "the squad cannot be returned", false
		}
		d := tw.squadDeal(typ, price, true)
		d.party, d.sums = &t.sess.Carried, &tw.hirePaid
		_, ok, returned := d.run()
		if !ok {
			return "the squad cannot be returned", false
		}
		tw.refundCityGroups(t.sess.Carried, returned)
		t.clampTownMember()
		t.composeShopFaces()
		return "", true
	}

	count := t.squadMen(typ)
	price, ok := t.mercenaryPrice(typ, count)
	if !ok {
		return "mercenary data unavailable", false
	}
	members, ok := t.tavernSquad(typ, count)
	if !ok {
		return "mercenary template unavailable", false
	}
	d := tw.squadDeal(typ, price, false)
	d.party, d.members, d.sums = &t.sess.Carried, members, &tw.hirePaid
	// A hire at the game's own price without a mod's row leaves no sum: the
	// dismissal computes it, as the original does.
	own, _ := mercenarySquadPrice(s.table, s.chapter(), typ, tw.MercenaryPool(typ))
	d.keep = price != own || row.terms(s) != (town.HireTerms{})
	if row.ours() {
		d.keep = price != 0
	}
	if _, ok, _ := d.run(); !ok {
		return "the squad cannot be hired", false
	}
	tw.settleCityGroups(t.sess.Carried)
	t.hiresPending = true
	t.composeShopFaces()
	return "", true
}

// squadDeal is the tavern's deal for type typ's whole squad at price: a gold
// cost from the town's purse and the type's hired flag, refused while
// another town holds the type or the pool is empty. fire dismisses it.
func (t *Town) squadDeal(typ, price int, fire bool) hireDeal {
	row, ok := t.hires().row(typ)
	d := hireDeal{fire: fire, price: price, row: row}
	if t == nil || !ok {
		return d
	}
	h := row.stand(hireState{town: t})
	held := h.mark != 0
	d.purse, d.held = t, &held
	if t.mercenaryHiredElsewhere(typ) || h.men <= 0 {
		d.refusal = "the squad cannot be hired"
	}
	return d
}

// mercenaryLevel is the squad level at mission, by the catalog's mercenary
// rule.
func mercenaryLevel(mission int) int { return tavernRule.Level(mission) }

// seatMember is the man the seat of tavern type typ shows: one of the squad the
// party has hired where the tavern would build him of another row by now, else
// the one it builds.
func (t *townScreen) seatMember(typ int) (mapload.PartyMember, bool) {
	built, ok := t.tavernSquad(typ, 1)
	ok = ok && len(built) == 1
	if t == nil || t.sess == nil {
		return mapload.PartyMember{}, false
	}
	for _, m := range t.sess.Carried {
		if m.Membership().Matches(mapload.TavernMember, typ) && (!ok || m.DefinitionRow != built[0].DefinitionRow) {
			return m, true
		}
	}
	if !ok {
		return mapload.PartyMember{}, false
	}
	return built[0], true
}

// tavernSquad is count members of tavern type typ through the hire
// producer, at the chapter the town is in.
func (t *townScreen) tavernSquad(typ, count int) ([]mapload.PartyMember, bool) {
	if t == nil || t.sess == nil {
		return nil, false
	}
	return hireMembers(t.sess.Town.hires(), t.hireState(), typ, count)
}

// siegeHireName is the Units row name of a hired siege engine (tavern type 1
// is the Catapult, type 2 the Ballista).
func siegeHireName(typ int) string {
	if typ == 2 {
		return "Ballista"
	}
	return "Catapult"
}

// siegeHireMember builds the party member of one hired siege engine from its
// Units row. A tavern hire and a restored saved Unit share it, so a loaded hire
// equals a fresh one.
func siegeHireMember(c data.Collection, typ int) (mapload.PartyMember, bool) {
	var member mapload.PartyMember
	table := &mapload.Table{Units: c}
	members, ok := hireMembers(tableFiles(table).hire, hireState{table: table}, typ, 1)
	if ok {
		member = members[0]
	}
	return member, ok
}
