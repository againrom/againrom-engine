package game

import (
	"maps"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// hireRow is the description of one hire: the identity and the membership
// kind a hired member carries, the row his actor is built from at a level,
// where the level comes from, the men a mission gives back to a squad left at
// home, the missions of rest after a march, whether the fallen are lost for
// good, where the campaign itself offers him, and where the game keeps his
// state.
type hireRow struct {
	identity   int
	member     mapload.MembershipKind
	actor      mapload.CampaignActorSpec
	level      func(s hireState) int
	back, rest int
	lost       bool
	campaign   hireOffered
	cells      hireCells
}

// hireOffered is the town and the first stage the campaign offers a hire at;
// zero for a number it never offers.
type hireOffered struct{ town, since int }

// single reports a hire who is one man: his count says whether he can be
// hired.
func (r hireRow) single() bool { return r.member == mapload.CampaignMember }

func (r hireRow) key() string {
	return mapload.Membership{Kind: r.member, Identity: r.identity}.ID(0)
}

// holds reports whether m is a member hired by r.
func (r hireRow) holds(m mapload.PartyMember) bool {
	return m.Membership().Matches(r.member, r.identity)
}

// hireState is the campaign state hire rows are read over: the town whose
// purse pays and whose pools, flags and chapter the tavern's rows read, the
// hire bank the bank's rows read and the town the party stands in, the prices
// the mods state, and the actor table.
type hireState struct {
	town   *Town
	bank   *[innBankSlots]int32
	here   int
	prices hirePrices
	table  *mapload.Table
}

func (c *secondCampaign) hireState() hireState {
	return hireState{town: c.home(), bank: &c.bank, here: c.current.id}
}

// hireStand is how one hire stands: open to be hired at all, offered in the
// town the party stands in, the men he has of the full squad, his hired mark
// (0 is not hired) and the missions of rest left. It is read out of the
// game's cells at each question and never kept.
type hireStand struct {
	open, here      bool
	men, full, mark int
	rest            int
}

// hireCells is where a game keeps its hires. read answers how hire id stands
// for the party; change writes back what to makes of him in each town that
// keeps a state of its own.
type hireCells interface {
	read(s hireState, id int) hireStand
	change(s hireState, id int, to func(hireStand) hireStand)
}

// townCells are the pools, capacities and flags of the towns: open by the
// chapter's list and the permanent one, offered while no other town holds the
// type hired.
type townCells struct{}

func (townCells) read(s hireState, id int) hireStand {
	t := s.town
	return hireStand{
		open: slices.Contains(t.ChapterData().Mercenaries, id) && t.MercenaryEnabled(id), here: !t.mercenaryHiredElsewhere(id),
		men: t.MercenaryPool(id), full: t.MercenaryCapacity(id), mark: int(boolInt32(t.MercenaryHired(id))),
	}
}

// change replaces the map of the other towns: a copied Town shares it.
func (townCells) change(s hireState, id int, to func(hireStand) hireStand) {
	enabled := s.town.MercenaryEnabled(id)
	open := enabled
	edit := func(c *townState) {
		h := to(hireStand{open: enabled, men: c.mercPool[id], full: c.mercCapacity[id], mark: int(boolInt32(c.mercHired[id]))})
		c.mercPool[id], c.mercHired[id] = h.men, h.mark != 0
		open = open || h.open
	}
	edit(&s.town.townState)
	s.town.others = maps.Clone(s.town.others)
	for at, c := range s.town.others {
		edit(&c)
		s.town.others[at] = c
	}
	if open && !enabled {
		s.town.openMercenary(id)
	}
}

// The hire bank: hire h (1..20) has selection slot 511+h, availability slot
// 531+h and town slot 551+h (R2-ENGINE-221, R2-ENGINE-380); every hire reads
// its stage from the campaign stage, slot 768.
const (
	secondHireSlots        = 20
	secondHireSelection    = 512
	secondHireAvailability = 532
	secondHireTown         = 552
	secondHireStage        = 768
)

// bankCells are the bank's three slots of a hire, who is one man. The
// availability word is 0 for a closed hire and the missions of rest left plus
// one for an open one.
type bankCells struct{}

func (bankCells) read(s hireState, id int) hireStand {
	if s.bank == nil {
		return hireStand{}
	}
	word := int(s.bank[secondHireAvailability-1+id])
	return hireStand{open: word != 0, here: int(s.bank[secondHireTown-1+id]) == s.here, men: 1, full: 1,
		mark: int(s.bank[secondHireSelection-1+id]), rest: word - 1}
}

func (b bankCells) change(s hireState, id int, to func(hireStand) hireStand) {
	was := b.read(s, id)
	h, word := to(was), 0
	if h.open {
		word = h.rest + 1
	}
	// One opened with no town of his own takes the campaign's.
	if at := int64(secondHireTown - 1 + id); h.open && !was.open && s.bank[at] == 0 && id <= len(campaignHires) {
		sim.SetScenario(s.bank, at, int32(campaignHires[id-1].town))
	}
	sim.SetScenario(s.bank, int64(secondHireAvailability-1+id), int32(word))
	sim.SetScenario(s.bank, int64(secondHireSelection-1+id), int32(h.mark))
}

// openHire offers hire id in town.
func (c *secondCampaign) openHire(id, town int) {
	sim.SetScenario(&c.bank, int64(secondHireAvailability-1+id), 1)
	sim.SetScenario(&c.bank, int64(secondHireTown-1+id), int32(town))
}

// turnHire turns the selection of hire id; a number without a row turns none.
func (c *secondCampaign) turnHire(id int) {
	if r, ok := c.hireProfile().row(id); ok {
		r.cells.change(c.hireState(), id, func(h hireStand) hireStand {
			h.mark = int(boolInt32(h.mark == 0))
			return h
		})
	}
}

// hireProfile is one game's hire as data: its rows, the moment the producer
// builds a member, the rule of its prices, whether a member wears its joined
// spells, whether the offers take the town's tavern stock order or that of the
// rows, which man at a mission's end still stands, and the moment of that end
// the hires are settled at.
type hireProfile struct {
	rows       []hireRow
	moment     hireMoment
	price      hirePriceRule
	wornSpells bool
	stockOrder bool
	stands     func(e *sim.Entity) bool
	settles    hireEnd
}

// hireMoment is when the hire producer builds a hired member.
type hireMoment int

const (
	// hireAtOffer builds the members when the hire is accepted.
	hireAtOffer hireMoment = iota
	// hireAtEntry builds them at mission entry from the hires selected.
	hireAtEntry
)

// hirePriceRule is what a hire costs.
type hirePriceRule int

const (
	// hireLadder is the squad price of the men the pool holds; the offer
	// states the squad's size too, and one without a price is not shown.
	hireLadder hirePriceRule = iota
	// hireModPrice is nothing, or the price a mod's [[hire]] table states at
	// the hire's level.
	hireModPrice
)

// hireEnd is a moment of a mission's end.
type hireEnd int

const (
	// hiresHome is the carry of the party home, of a won mission and of one
	// left, or of the copy a city SAVE from a mission writes.
	hiresHome hireEnd = iota
	// hiresDeparted is a won mission's departure over the bank it left.
	hiresDeparted
	// hiresLeft is a mission left for the town, after the carry. It closes
	// the hires who are lost for good and settles no other.
	hiresLeft
)

// row is the hire row of identity id.
func (p *hireProfile) row(id int) (hireRow, bool) {
	if id < 1 || id > len(p.rows) {
		return hireRow{}, false
	}
	return p.rows[id-1], true
}

// rowOf is the row that hired m.
func (p *hireProfile) rowOf(m mapload.PartyMember) (hireRow, bool) {
	i := slices.IndexFunc(p.rows, func(r hireRow) bool { return r.holds(m) })
	if i < 0 {
		return hireRow{}, false
	}
	return p.rows[i], true
}

// walk is p's rows in the order its offers take over s.
func (p *hireProfile) walk(s hireState) []hireRow {
	if !p.stockOrder {
		return p.rows
	}
	var walk []hireRow
	for _, id := range tavernStockWalk(s.town.tavernStockIDs) {
		if r, ok := p.row(id); ok {
			walk = append(walk, r)
		}
	}
	return walk
}

// stageOf is the level r's actor is built at over s. A level set by hand is
// answered here once a game has a cell for it.
func (r hireRow) stageOf(s hireState) int { return r.level(s) }

// stand is how r stands over s, the one answer his offer, his hired mark and
// his march read. A hire a script closed or removed is not open, whatever the
// game's cells say, which stay as the game writes them.
func (r hireRow) stand(s hireState) hireStand {
	h := r.cells.read(s, r.identity)
	if s.town != nil {
		if _, marked := s.town.hireMarks.of(r.identity); marked {
			h.open = false
		}
	}
	return h
}

// offered is the offer kind of a hire of r who stands at h: 1 a hire, 2 a
// refusal while he rests, 0 no offer. A bank word that states more rest than
// the row gives offers nobody.
func (r hireRow) offered(h hireStand) int {
	switch {
	case !h.open || !h.here || h.men <= 0 || h.rest < 0 || h.rest > r.rest:
		return 0
	case h.rest > 0:
		return 2
	}
	return 1
}

// selected reports whether r is hired over s.
func (r hireRow) selected(s hireState) bool { return r.stand(s).mark > 0 }

// marches reports whether r enters the mission at entry over s: open and with
// any hired mark, a negative one of a script too.
func (r hireRow) marches(s hireState) bool {
	h := r.stand(s)
	return h.open && h.mark != 0
}

// tavernHires is the first game's hire: mercenary types 1 and 2 are the
// Units rows of the Catapult and the Ballista, types 3..15 the Humans rows
// NPC<type>_<level> at the chapter's level. A hire takes the type's whole pool
// at the squad price from the purse, and the tavern builds the squad as it is
// hired. After a march the pool is the men alive; a pool left at home grows by
// one up to its capacity (MERC-DEATH-006).
var tavernHires = hireProfile{
	rows: func() []hireRow {
		profile := mapload.TableEdition(nil)
		types := profile.TavernTypes()
		rows := make([]hireRow, len(types))
		for i, typ := range types {
			arm := mapload.CampaignActorProfile{HumanName: "NPC%02d_%d", Temporary: true, RowFigure: true, RowRotation: true, RowDefinition: true}
			if profile.TavernUnit(typ) {
				arm = mapload.CampaignActorProfile{UnitName: siegeHireName(typ), Temporary: true}
			}
			rows[i] = hireRow{identity: typ, member: mapload.TavernMember, cells: townCells{},
				actor: mapload.CampaignActorSpec{Profile: arm, Identity: typ, MercenaryType: uint8(typ)},
				level: func(s hireState) int { return mercenaryLevel(s.town.Chapter()) },
				back:  1, rest: 0, lost: false}
		}
		return rows
	}(),
	moment: hireAtOffer, price: hireLadder, wornSpells: true, stockOrder: true,
	stands: (*sim.Entity).Alive, settles: hiresHome,
}

// campaignHires are the offers of hires 1 to 7: the wins of missions 20, 50,
// 60, 70 and 100, the talk of NPC 22 at stage 30 and that of NPC 5 past
// stage 60 (R2-ENGINE-380). The campaign offers no later number.
var campaignHires = []hireOffered{
	{town: 2, since: 30}, {town: 2, since: 30}, {town: 3, since: 60}, {town: 3, since: 70},
	{town: 3, since: 70}, {town: 2, since: 60}, {town: 2, since: 110},
}

var bankActor = mapload.CampaignActorProfile{ServerBase: 10000, ServerStride: 10, StageDivisor: 10, StageBias: -2}

// bankHires is the second game's hire: hire h resolves through the Humans
// or Units row keyed 10000+10h and its stage variant. A hire turns the
// row's selection word, and mission entry builds each hire whose selection
// and availability are set. A hire who marched rests one mission; one below
// -10 health or gone from the World is lost (R2-SESSION-195, DIV-4645).
var bankHires = hireProfile{
	rows: func() []hireRow {
		arm := bankActor
		arm.Temporary, arm.RowFigure, arm.RowRotation, arm.RowDefinition = true, true, true, true
		rows := make([]hireRow, secondHireSlots)
		for i := range rows {
			rows[i] = hireRow{identity: i + 1, member: mapload.CampaignMember, cells: bankCells{},
				actor: mapload.CampaignActorSpec{Profile: arm, Identity: i + 1, Hire: true},
				level: func(s hireState) int { return int(s.bank[secondHireStage]) },
				back:  0, rest: 1, lost: true}
			if i < len(campaignHires) {
				rows[i].campaign = campaignHires[i]
			}
		}
		return rows
	}(),
	moment: hireAtEntry, price: hireModPrice, wornSpells: false, stockOrder: false,
	stands: func(e *sim.Entity) bool { return !e.InLife(sim.LifeFinished) }, settles: hiresDeparted,
}

// hireMembers is the one hire producer: count members of profile p's row
// id, each resolved through the row's actor at the level the row reads over s.
func hireMembers(p *hireProfile, s hireState, id, count int) ([]mapload.PartyMember, bool) {
	r, ok := p.row(id)
	if !ok || s.table == nil || count <= 0 {
		return nil, false
	}
	spec := r.actor
	spec.Stage = r.stageOf(s)
	base, ok := mapload.CampaignActor(s.table, spec, nil)
	if !ok {
		return nil, false
	}
	if p.wornSpells {
		joinedWornSpells(&base.WornItems, s.table, false)
	}
	out := make([]mapload.PartyMember, count)
	for i := range out {
		out[i] = base
	}
	return out, true
}

// hireOffers is the hire options of the one offer list: each row p offers
// over s, in p's walk, as an option of the kind the row offers with its
// identity as NPC key and its hired mark as the high bit. An option with a
// price carries it and whether the purse affords it: a squad always, with its
// size and capacity, another hire when a mod prices him at the row's level and
// he can be hired. A mod's price of 0 is a hire without one.
func hireOffers(p *hireProfile, s hireState) []innOffer {
	var out []innOffer
	for _, r := range p.walk(s) {
		h := r.stand(s)
		o := innOffer{kind: r.offered(h), npc: r.identity, high: h.mark > 0}
		shown := o.kind != 0
		switch {
		case o.kind != 1:
		case p.price == hireLadder:
			o.count, o.capacity = h.men, max(h.full, h.men)
			o.price, shown = mercenarySquadPrice(s.table, s.town.Chapter(), r.identity, h.men)
			o.affordable = o.payable(s.town.Gold())
		default:
			o.price = s.prices.at(r.identity, r.stageOf(s))
			o.affordable = o.price > 0 && o.payable(s.town.Gold())
		}
		if shown {
			out = append(out, o)
		}
	}
	return out
}

// enterHires is mission entry's hire moment under campaign service rules,
// which read town's hire state, and the game files row files, which names
// the hire profile. Under a profile whose moment is mission entry, the party
// keeps each hired member whose row marches, once, and gains a member of each
// marching row it lacks, in row order; a town without a hire bank, or another
// profile, enters unchanged. A hire whose creature the tables do not have stays behind.
func enterHires(rules *campaignService, files *gameFiles, party []mapload.PartyMember, town *Town, table *mapload.Table) ([]mapload.PartyMember, error) {
	p, s := files.hire, rules.hires(town, table)
	if p == nil || p.moment != hireAtEntry || s.bank == nil {
		return party, nil
	}
	out := make([]mapload.PartyMember, 0, len(party)+len(p.rows))
	seen := make([]bool, len(p.rows)+1)
	for _, m := range party {
		if r, ok := p.rowOf(m); ok {
			if goneUnitHire(m, table) || seen[r.identity] || !r.marches(s) {
				continue
			}
			seen[r.identity] = true
		}
		out = append(out, m)
	}
	for _, r := range p.rows {
		if seen[r.identity] || !r.marches(s) {
			continue
		}
		members, ok := hireMembers(p, s, r.identity, 1)
		if ok {
			out = append(out, members[0])
		}
	}
	return mapload.OwnParty(out), nil
}

// hireCount is the men of one hire a mission ended with.
type hireCount struct{ living, fallen int }

// count is the hires of party as they stand in w, by identity; ids is
// parallel to party. A member without an ID counts as neither.
func (p *hireProfile) count(party []mapload.PartyMember, ids []sim.EntityID, w *sim.World) map[int]hireCount {
	out := map[int]hireCount{}
	for i, m := range party {
		r, ok := p.rowOf(m)
		if !ok || i >= len(ids) || w == nil {
			continue
		}
		n := out[r.identity]
		if e, ok := w.Entity(ids[i]); ok && p.stands(&e) {
			n.living++
		} else {
			n.fallen++
		}
		out[r.identity] = n
	}
	return out
}

// endMission is the one walk over the hires at a mission's end:
//  1. count is taken first: before the carry raises a fallen body, or after
//     it where the game counts such a body as alive either way.
//  2. A fallen hire of a row that loses its dead is closed and not hired.
//  3. A hire who marched has his living men left and rests.
//  4. One left at home gets men back up to the full squad and rests one
//     mission less.
//  5. Nobody stays hired. One a script removed for good only stops being it.
//
// Each game settles at its own moment, once. A mission left stops after the
// second step where the hires are not settled yet; a restart undoes the walk
// (keepHires).
func (p *hireProfile) endMission(s hireState, at hireEnd, count map[int]hireCount) {
	if at != p.settles && at != hiresLeft {
		return
	}
	for _, r := range p.rows {
		n, removed := count[r.identity], false
		if s.town != nil {
			mark, _ := s.town.hireMarks.of(r.identity)
			removed = mark.Removed
		}
		r.cells.change(s, r.identity, func(h hireStand) hireStand {
			if r.lost && n.fallen > 0 {
				h.open, h.mark = false, 0
			}
			switch {
			case at == hiresLeft:
				return h
			case removed:
				h.mark = 0
				return h
			case h.mark != 0:
				h.men, h.rest = n.living, r.rest
			default:
				h.men = max(h.men, min(h.men+r.back, h.full))
				h.rest = max(min(h.rest, r.rest)-1, 0)
			}
			h.mark = 0
			return h
		})
	}
}

// told is every hire of p as a script reads him.
func (p *hireProfile) told(s hireState) []rules.Hire {
	out := make([]rules.Hire, len(p.rows))
	for i, r := range p.rows {
		h := r.stand(s)
		mark, _ := s.town.hireMarks.of(r.identity)
		if r.single() {
			h.men = int(boolInt32(h.open))
		}
		out[i] = rules.Hire{ID: int32(r.identity), Men: int32(h.men), Full: int32(h.full), Rest: int32(max(h.rest, 0)), Open: h.open, Removed: mark.Removed}
	}
	return out
}

// setOpen closes hire id until a script opens him, or opens him; false for a
// removed one and for one the game has nobody or no town for. An opened squad
// is offered where the chapter's own list has it.
func (p *hireProfile) setOpen(s hireState, id int, open bool) bool {
	r, ok := p.row(id)
	if mark, _ := s.town.hireMarks.of(id); !ok || mark.Removed {
		return false
	}
	if !open {
		s.town.hireMarks = s.town.hireMarks.with(hireMark{Hire: id})
		return true
	}
	if r.single() {
		_, known := hireMembers(p, s, id, 1)
		if !known || s.bank[secondHireTown-1+id] == 0 && r.campaign.town == 0 {
			return false
		}
	}
	s.town.hireMarks = s.town.hireMarks.without(id)
	r.cells.change(s, id, func(h hireStand) hireStand {
		h.open, h.rest = true, max(h.rest, 0)
		return h
	})
	return true
}

// modify adds amount to the men of hire id, within none and the full number,
// in each town that keeps a squad of its own, and answers how many there are.
// One who is a single man is opened or closed by it.
func (p *hireProfile) modify(s hireState, id int, amount int64) (int, bool) {
	r, ok := p.row(id)
	if mark, _ := s.town.hireMarks.of(id); !ok || mark.Removed {
		return 0, false
	}
	add := func(men, full int) int {
		full = max(full, men)
		return men + int(max(min(amount, int64(full-men)), -int64(men)))
	}
	if r.single() {
		was := int(boolInt32(r.stand(s).open))
		if n := add(was, 1); n != was {
			return n, p.setOpen(s, id, n != 0)
		}
		return was, true
	}
	r.cells.change(s, id, func(h hireStand) hireStand {
		h.men = add(h.men, h.full)
		return h
	})
	return r.stand(s).men, true
}

// remove takes hire id out of the campaign for good.
func (p *hireProfile) remove(s hireState, id int) bool {
	if _, ok := p.row(id); !ok {
		return false
	}
	s.town.hireMarks = s.town.hireMarks.with(hireMark{Hire: id, Removed: true})
	return true
}

// hires is the hire of the game whose campaign t stands in.
func (t *Town) hires() *hireProfile { return t.bankCampaign().hireProfile() }

// keepHires answers what puts the town's hires back as they stand now, for a
// mission that begins again with the men it began with.
func (t *Town) keepHires() (again func()) {
	if t == nil {
		return func() {}
	}
	pool, hired, others := t.mercPool, t.mercHired, t.others
	return func() { t.mercPool, t.mercHired, t.others = pool, hired, others }
}

// hireDeal is one hire or dismissal of either game. purse pays price for a
// hire and gets it back at a dismissal; sums, when set, keeps what a hire was
// paid by the row's identity until then; the bank bit is word's TalkTo on
// talk, beside a price or alone; held is the pool's hired flag; party is the
// list a hire adds members to and a dismissal returns row's members from;
// seat is the page's copy of the word's high bit by low ID npc. A hire
// answers caption, or refusal and no change when refusal is set.
type hireDeal struct {
	fire    bool
	purse   *Town
	price   int
	sums    *hireSums
	talk    *secondCampaign
	word    innOffer
	held    *bool
	party   *[]mapload.PartyMember
	members []mapload.PartyMember
	row     hireRow
	seat    *map[int]bool
	npc     int
	caption string
	refusal string
}

// run is the one hire and dismissal transaction. It answers the caption,
// whether the deal ran, and the IDs of the members a dismissal returned. A
// deal holding a flag runs only when the flag stands opposite the deal and,
// for a dismissal, the party holds the row's members; a hire with a price,
// and any deal without a talk, only when the purse holds the price.
func (d hireDeal) run() (string, bool, []string) {
	if d.seat != nil && *d.seat == nil {
		*d.seat = map[int]bool{}
	}
	if !d.fire && d.refusal != "" {
		return d.refusal, false, nil
	}
	if (d.price != 0 || d.talk == nil) && (d.purse == nil || !d.fire && (d.price < 0 || d.purse.Gold() < d.price)) {
		return "", false, nil
	}
	if d.held != nil && *d.held != d.fire {
		return "", false, nil
	}
	var returned []string
	if d.party != nil && d.fire {
		kept := (*d.party)[:0]
		for _, m := range *d.party {
			if d.row.holds(m) {
				returned = append(returned, m.ID)
			} else {
				kept = append(kept, m)
			}
		}
		*d.party = kept
	}
	if d.held != nil && d.fire && len(returned) == 0 {
		return "", false, nil
	}
	if d.held != nil {
		*d.held = !d.fire
	}
	if d.seat != nil {
		d.word.high = !d.fire
		(*d.seat)[d.npc] = !d.fire
	}
	paid := d.price
	if d.fire {
		paid = 0
	}
	if d.sums != nil {
		*d.sums = d.sums.with(d.row.identity, paid)
	}
	switch {
	case d.price != 0 && d.fire:
		d.purse.credit(int64(d.price))
	case d.price != 0:
		d.purse.credit(-int64(d.price))
	}
	if d.talk != nil {
		d.talk.talkTo(d.word)
	}
	if d.party != nil && !d.fire {
		*d.party = mapload.OwnParty(append(*d.party, d.members...))
	}
	if d.fire {
		return "", true, returned
	}
	return d.caption, true, returned
}
