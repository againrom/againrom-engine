package game

import (
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// hireRow is the description of one hire: the identity and the membership
// kind a hired member carries, the row his actor is built from at a stage,
// where the stage comes from, his levels, the men a mission gives back to a
// squad left at home, the missions of rest after a march, whether the fallen
// are lost for good, where the campaign itself offers him, where the game
// keeps his state, and what the mods state of him, the latest row first.
type hireRow struct {
	identity int
	member   mapload.MembershipKind
	// untallied: a won mission's tally leaves him out (MERC-DEATH-006).
	untallied  bool
	actor      mapload.CampaignActorSpec
	level      func(s hireState) int
	levels     hireLevels
	back, rest int
	lost       bool
	campaign   hireOffered
	cells      hireCells
	said       []town.OfferRow
	// own is who a mod's own hire is, nil for a hire of the game and for a
	// mod's whose row is gone.
	own *hireOwn
}

// hireLevels is how a game counts the levels of a hire: the last there can be,
// 0 for a hire without levels, the level of a stage of his actor spec, and the
// stage of a level.
type hireLevels struct {
	last  int
	of    func(stage int) int
	stage func(level int) int
}

// hireOffered is the town and the first stage the campaign offers a hire at;
// zero for a number it never offers.
type hireOffered struct{ town, since int }

// ours reports a hire a mod brings.
func (r hireRow) ours() bool { return mapload.OwnHire(r.identity) }

// single reports a hire who is one man: his count says whether he can be
// hired. A mod's own counts his men in either game.
func (r hireRow) single() bool { return r.member == mapload.CampaignMember && !r.ours() }

func (r hireRow) key() string {
	return mapload.Membership{Kind: r.member, Identity: r.identity}.ID(0)
}

// holds reports whether m is a member hired by r.
func (r hireRow) holds(m mapload.PartyMember) bool {
	return m.Membership().Matches(r.member, r.identity)
}

// hireState is the campaign state hire rows are read over: the town whose
// purse pays and whose pools, flags and chapter the tavern's rows read, the
// hire bank the bank's rows read and the town the party stands in, and the
// actor table. stage, when set, stands for the campaign's own in a check
// without a campaign.
type hireState struct {
	town  *Town
	bank  *[innBankSlots]int32
	here  int
	table *mapload.Table
	stage int
}

// chapter is the chapter or the stage of the campaign, which the rows of the
// mods hold from.
func (s hireState) chapter() int {
	switch {
	case s.stage != 0:
		return s.stage
	case s.bank != nil:
		return int(s.bank[secondHireStage])
	}
	return s.town.Chapter()
}

// at is the town the party stands in.
func (s hireState) at() int {
	if s.bank != nil {
		return s.here
	}
	return s.town.townID()
}

// fact is what the campaign keeps of hire id in town at beside the game's own
// cells.
func (s hireState) fact(id, at int) hireFact {
	if s.town == nil {
		return hireFact{}
	}
	return s.town.hireFacts.of(id, at)
}

// terms is what the mods state of r at the chapter: each value of the latest
// row that states it.
func (r hireRow) terms(s hireState) (out town.HireTerms) {
	if len(r.said) == 0 {
		return out
	}
	at := s.chapter()
	for _, row := range r.said {
		if row.From <= at {
			out = out.Or(row.Terms)
		}
	}
	return out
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

// hireCells is where a game keeps its hires. read answers how the hire of r
// stands for the party; change writes back what to makes of him in each town
// that keeps a state of its own.
type hireCells interface {
	read(s hireState, r hireRow) hireStand
	change(s hireState, r hireRow, to func(hireStand) hireStand)
}

// townCells are the pools, capacities and flags of the towns: open by the
// chapter's list and the permanent one, offered while no other town holds the
// type hired.
type townCells struct{}

func (townCells) read(s hireState, r hireRow) hireStand {
	t, id := s.town, r.identity
	h := hireStand{open: slices.Contains(t.ChapterData().Mercenaries, id) && t.MercenaryEnabled(id), here: !t.mercenaryHiredElsewhere(id),
		mark: int(boolInt32(t.MercenaryHired(id)))}
	if t != nil && id < len(t.mercPool) {
		h.men, h.full = r.squadIn(s, &t.townState)
	}
	return h
}

// squadIn is the men r has in town c and the men of his full squad. A mod may
// state another full squad than the campaign's count, which the pool of the
// town never exceeds. A whole pool is then a whole squad, unless the town's
// fact counts the men. A hired squad is the men hired, whatever the rows say
// since.
func (r hireRow) squadIn(s hireState, c *townState) (men, full int) {
	pool, capacity := c.mercPool[r.identity], c.mercCapacity[r.identity]
	hired := c.mercHired[r.identity]
	men, full = pool, capacity
	if v := r.terms(s).Full; v.Form == town.HireIs {
		if full = v.N; pool >= capacity && !hired {
			men = full
		}
	}
	if f := s.fact(r.identity, factTown(c.id)); f.Men != nil && (hired || !f.Whole) {
		men = *f.Men
	}
	return men, full
}

// keepSquad writes men as r's squad in town c: the pool takes what it takes
// without a mod, and the town's fact counts them where the pool does not.
func (r hireRow) keepSquad(s hireState, c *townState, men int) {
	at, pool := factTown(c.id), &c.mercPool[r.identity]
	top := max(*pool, c.mercCapacity[r.identity])
	*pool = min(men, top)
	f := s.fact(r.identity, at)
	f.Hire, f.Town, f.Men, f.Whole = r.identity, at, nil, false
	s.town.hireFacts = s.town.hireFacts.with(f)
	if read, _ := r.squadIn(s, c); men > top || read != men {
		f.Men = &men
		s.town.hireFacts = s.town.hireFacts.with(f)
	}
}

// turnSquad hires r's squad in town c or ends its hire. A mod's own squad is
// the campaign's and no town's. A hire leaves the pool
// and counts the men beside it where the pool does not say them; the end of it
// leaves the squad as the tavern has it then: one that was whole is whole by
// the rows of that moment, one with losses keeps its men.
func (r hireRow) turnSquad(s hireState, c *townState, hire bool) {
	if r.ours() {
		r.cells.change(s, r, func(h hireStand) hireStand {
			h.mark = int(boolInt32(hire))
			return h
		})
		return
	}
	men, _ := r.squadIn(s, c)
	c.mercHired[r.identity] = hire
	f := s.fact(r.identity, factTown(c.id))
	switch {
	case hire && f.Men == nil && men != c.mercPool[r.identity]:
		f.Hire, f.Town, f.Men, f.Whole = r.identity, factTown(c.id), &men, true
	case !hire && f.Whole:
		f.Men, f.Whole = nil, false
	case !hire && f.Men != nil:
		r.keepSquad(s, c, *f.Men)
		return
	default:
		return
	}
	s.town.hireFacts = s.town.hireFacts.with(f)
}

// change replaces the map of the other towns: a copied Town shares it. A squad
// that neither marched nor changed stays as it is written.
func (townCells) change(s hireState, r hireRow, to func(hireStand) hireStand) {
	id := r.identity
	enabled := s.town.MercenaryEnabled(id)
	open := enabled
	edit := func(c *townState) {
		men, full := r.squadIn(s, c)
		was := hireStand{open: enabled, men: men, full: full, mark: int(boolInt32(c.mercHired[id]))}
		h := to(was)
		c.mercHired[id] = h.mark != 0
		if h.men != was.men || was.mark != 0 && h.mark == 0 {
			r.keepSquad(s, c, h.men)
		}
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

	// lastHire is the highest number of a hire of either game.
	lastHire = secondHireSlots
)

// ownCells keep a mod's own hire of either game: his one entry in the facts of
// the campaign is his whole state, and none is a hire nobody touched, whole and
// rested. A hired squad is the men hired, whatever the rows say since.
type ownCells struct{}

func (ownCells) read(s hireState, r hireRow) hireStand {
	f := s.fact(r.identity, 0)
	h := hireStand{open: f.Hired || s.chapter() >= r.campaign.since, here: true, full: 1, mark: int(boolInt32(f.Hired)), rest: f.Rest}
	if v := r.terms(s).Full; v.Form == town.HireIs {
		h.full = v.N
	}
	if h.men = h.full; f.Men != nil {
		h.men = *f.Men
	}
	return h
}

// change counts the men of a squad that is hired, has losses or has lost its
// row; any other is whole by the rows of each moment. Nobody is hired without
// men. The Town holds all of it, so a state without one is a fault that stops
// here.
func (c ownCells) change(s hireState, r hireRow, to func(hireStand) hireStand) {
	was, f := c.read(s, r), s.fact(r.identity, 0)
	h := to(was)
	men, whole := max(h.men, 0), false
	f.Hire, f.Hired, f.Rest = r.identity, h.mark != 0 && men > 0, h.rest
	switch {
	case f.Hired && was.mark == 0:
		whole = men == was.full
	case f.Hired:
		whole = f.Whole && men == was.men
	default:
		whole = was.mark != 0 && f.Whole && men == was.men || r.own != nil && men == h.full
	}
	f.Men, f.Whole = &men, whole
	if whole && !f.Hired {
		f.Men, f.Whole = nil, false
	}
	s.town.hireFacts = s.town.hireFacts.with(f)
}

// bankCells are the bank's three slots of a hire, who is one man. The
// availability word is 0 for a closed hire and the missions of rest left plus
// one for an open one.
type bankCells struct{}

func (bankCells) read(s hireState, r hireRow) hireStand {
	if s.bank == nil {
		return hireStand{}
	}
	id := r.identity
	word := int(s.bank[secondHireAvailability-1+id])
	return hireStand{open: word != 0, here: int(s.bank[secondHireTown-1+id]) == s.here, men: 1, full: 1,
		mark: int(s.bank[secondHireSelection-1+id]), rest: word - 1}
}

func (b bankCells) change(s hireState, r hireRow, to func(hireStand) hireStand) {
	id, was := r.identity, b.read(s, r)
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
		r.cells.change(c.hireState(), r, func(h hireStand) hireStand {
			h.mark = int(boolInt32(h.mark == 0))
			return h
		})
	}
}

// hireProfile is one game's hire as data: its rows, the row of a mod's own hire
// without who he is, the moment the producer
// builds a member, the rule of its prices, whether a member wears its joined
// spells, whether the offers take the town's tavern stock order or that of the
// rows, which man at a mission's end still stands, and the moment of that end
// the hires are settled at.
type hireProfile struct {
	rows       []hireRow
	own        hireRow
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
	// hiresHome is the carry of the party home out of a mission that is not
	// won, or of the copy a city SAVE from a mission writes.
	hiresHome hireEnd = iota
	// hiresWon is that carry of a won mission.
	hiresWon
	// hiresDeparted is a won mission's departure over the bank it left.
	hiresDeparted
	// hiresLeft is a mission left for the town, after the carry. It closes
	// the hires who are lost for good and settles no other.
	hiresLeft
)

// row is the hire row of identity id.
func (p *hireProfile) row(id int) (hireRow, bool) {
	i := slices.IndexFunc(p.rows, func(r hireRow) bool { return r.identity == id })
	if i < 0 {
		return hireRow{}, false
	}
	return p.rows[i], true
}

// over is p with the rows the mods state, the latest of a hire first, their own
// hires after those of the game.
func (p *hireProfile) over(said []town.OfferRow) *hireProfile {
	out := *p
	out.rows = slices.Clone(p.rows)
	for _, o := range said {
		if _, held := out.row(o.Hire); !held && mapload.OwnHire(o.Hire) {
			out.rows = append(out.rows, p.ownRow(o.Hire))
		}
	}
	for i := range out.rows {
		r := &out.rows[i]
		r.said = slices.DeleteFunc(slices.Clone(said), func(o town.OfferRow) bool { return o.Hire != r.identity })
		if r.ours() {
			r.takeWho(r.said[len(r.said)-1])
		}
	}
	return &out
}

// ownRow is the row of hire id of a mod, without who he is.
func (p *hireProfile) ownRow(id int) hireRow {
	r := p.own
	r.identity, r.actor.Identity = id, id
	if r.member == mapload.TavernMember {
		r.actor.MercenaryType = uint8(id)
	} else {
		r.actor.Hire = true
	}
	return r
}

// takeWho gives r what the first row of a mod's own hire says of him.
func (r *hireRow) takeWho(first town.OfferRow) {
	r.own = &hireOwn{who: first.Who}
	r.campaign.since = first.From
	if v := first.Who.Recovery; v.Form == town.HireIs {
		r.back = v.N
	}
	if v := first.Who.Rest; v.Form == town.HireIs {
		r.rest = v.N
	}
}

// known is the hire identity id has over t: his row, or for a mod's own whose
// row is gone one that keeps his entry and offers nobody.
func (p *hireProfile) known(t *Town, id int) (hireRow, bool) {
	if r, ok := p.row(id); ok {
		return r, true
	}
	if t == nil || !mapload.OwnHire(id) || t.hireFacts.of(id, 0).empty() {
		return hireRow{}, false
	}
	return p.ownRow(id), true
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
	for _, r := range p.rows {
		if r.ours() {
			walk = append(walk, r)
		}
	}
	return walk
}

// stageOf is the stage r's actor is built at over s: of the level a script or a
// mod gives him, else the game's.
func (r hireRow) stageOf(s hireState) int {
	if n := r.given(s); n != 0 {
		return r.levels.stage(n)
	}
	return r.level(s)
}

// given is the level a script or else a mod gives r over s, 0 for the game's.
// A level the tables hold no row of is none. A step from the game's level
// ends at the first and at the last there is.
func (r hireRow) given(s hireState) int {
	if r.levels.last == 0 {
		return 0
	}
	if n := s.fact(r.identity, 0).Level; n != 0 && r.tier(s.table, n) {
		return n
	}
	n, v := 0, r.terms(s).Level
	switch v.Form {
	case town.HireIs:
		n = v.N
	case town.HireStep:
		n = max(min(r.levels.of(r.level(s))+v.N, r.lastTier(s.table)), 1)
	}
	if n == 0 || !r.tier(s.table, n) {
		return 0
	}
	return n
}

// tier reports whether table holds the row of r's level n.
func (r hireRow) tier(table *mapload.Table, n int) bool {
	if n < 1 || n > r.levels.last {
		return false
	}
	if r.ours() {
		return r.own != nil && r.own.body.at(n) != 0
	}
	spec := r.actor
	spec.Stage = r.levels.stage(n)
	return mapload.CampaignActorTier(table, spec)
}

// lastTier is the highest level table holds a row of, 0 for none.
func (r hireRow) lastTier(table *mapload.Table) int {
	for n := r.levels.last; n > 0; n-- {
		if r.tier(table, n) {
			return n
		}
	}
	return 0
}

// built is the level r's next man is built at over s, 0 for a row without one.
func (r hireRow) built(s hireState) int {
	if r.levels.last == 0 {
		return 0
	}
	if n := r.levels.of(r.stageOf(s)); r.tier(s.table, n) {
		return n
	}
	return 0
}

// stand is how r stands over s, the one answer his offer, his hired mark and
// his march read. A hire a script closed or removed is not open, whatever the
// mods' rows or the game's cells say, which stay as the game writes them. The
// rows decide where and whether a hire is offered, not whether one already
// hired stays so.
func (r hireRow) stand(s hireState) hireStand {
	h := r.cells.read(s, r)
	v := r.terms(s)
	if v.Town.Form != town.HireUnstated {
		switch at := v.Town.N == s.at(); {
		case r.ours():
			h.here = at
		case h.mark != 0:
			h.here = h.here || at
		case s.bank != nil:
			h.here = at
		default:
			h.here = h.here && at
		}
	}
	switch {
	case v.Open.Form == town.HireUnstated:
	case v.Open.N != 0:
		h.open = true
	case h.mark == 0:
		h.open = s.fact(r.identity, 0).Opened && (h.open || s.bank == nil)
	}
	if s.town != nil {
		if _, paid := s.town.hirePaid.of(r.identity); paid && s.bank == nil && h.mark != 0 {
			h.open = true
		}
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

// squadLevels are the levels of the first game's people, whose stage is the
// level itself; stageLevels are those of the second game's rows by the stage.
var (
	squadLevels = hireLevels{last: 4, of: func(n int) int { return n }, stage: func(n int) int { return n }}
	stageLevels = hireLevels{last: 9, of: func(stage int) int { return stage/bankActor.StageDivisor + bankActor.StageBias },
		stage: func(n int) int { return (n - bankActor.StageBias) * bankActor.StageDivisor }}
)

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
			rows[i] = hireRow{identity: typ, member: mapload.TavernMember, cells: townCells{}, untallied: profile.TavernUnit(typ),
				actor: mapload.CampaignActorSpec{Profile: arm, Identity: typ, MercenaryType: uint8(typ)},
				level: func(s hireState) int { return mercenaryLevel(s.chapter()) },
				back:  1, rest: 0, lost: false}
			if !profile.TavernUnit(typ) {
				rows[i].levels = squadLevels
			}
		}
		return rows
	}(),
	own: hireRow{member: mapload.TavernMember, cells: ownCells{},
		actor: mapload.CampaignActorSpec{Profile: mapload.CampaignActorProfile{Temporary: true, RowFigure: true, RowRotation: true, RowDefinition: true}},
		level: func(s hireState) int { return mercenaryLevel(s.chapter()) }, levels: squadLevels, back: 1, rest: 0},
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
				level: hireState.chapter, levels: stageLevels,
				back: 0, rest: 1, lost: true}
			if i < len(campaignHires) {
				rows[i].campaign = campaignHires[i]
			}
		}
		return rows
	}(),
	own: hireRow{member: mapload.CampaignMember, cells: ownCells{},
		actor: mapload.CampaignActorSpec{Profile: mapload.CampaignActorProfile{Temporary: true, RowFigure: true, RowRotation: true, RowDefinition: true}},
		level: hireState.chapter, levels: stageLevels, back: 0, rest: 1},
	moment: hireAtEntry, price: hireModPrice, wornSpells: false, stockOrder: false,
	stands: func(e *sim.Entity) bool { return !e.InLife(sim.LifeFinished) }, settles: hiresDeparted,
}

// hireMembers is the one hire producer: count members of profile p's row
// id, each resolved through the row's actor at the level the row reads over s.
func hireMembers(p *hireProfile, s hireState, id, count int) ([]mapload.PartyMember, bool) {
	r, ok := p.row(id)
	if !ok {
		return nil, false
	}
	return p.membersAt(s, r, r.stageOf(s), count)
}

// everyLevel is a member of r at each stage a level of his has, the row
// without a level among them.
func (p *hireProfile) everyLevel(s hireState, r hireRow) []mapload.PartyMember {
	var out []mapload.PartyMember
	for n := 0; r.levels.last != 0 && n <= r.levels.last; n++ {
		if members, ok := p.membersAt(s, r, r.levels.stage(n), 1); ok {
			out = append(out, members...)
		}
	}
	return out
}

// membersAt is count members of r built at stage.
func (p *hireProfile) membersAt(s hireState, r hireRow, stage, count int) ([]mapload.PartyMember, bool) {
	if s.table == nil || count <= 0 {
		return nil, false
	}
	base, err := p.member(s.table, r, stage)
	if err != nil {
		return nil, false
	}
	out := make([]mapload.PartyMember, count)
	for i := range out {
		out[i] = base
	}
	return out, true
}

// member is a man of r built at stage.
func (p *hireProfile) member(table *mapload.Table, r hireRow, stage int) (mapload.PartyMember, error) {
	spec := r.actor
	spec.Stage = stage
	if r.ours() {
		if err := r.embody(&spec); err != nil {
			return mapload.PartyMember{}, err
		}
	}
	m, ok := mapload.CampaignActor(table, spec, nil)
	if !ok {
		return m, fmt.Errorf("nobody can be built of hire %d", r.identity)
	}
	if p.wornSpells {
		joinedWornSpells(&m.WornItems, table, false)
	}
	err := r.equip(&m, table)
	return m, err
}

// cost is the one price of men of r's squad over s, as the purse pays it: the
// gold a mod states for each man, its part of the game's price of them, or the
// game's price itself; false where nothing prices them. A mod's own hire
// without a price is free.
func (p *hireProfile) cost(s hireState, r hireRow, men int) (int, bool) {
	n, ok := p.asked(s, r, men)
	if r.ours() {
		return min(n, mod.MaxHirePrice), ok
	}
	if r.terms(s) == (town.HireTerms{}) && (p.price != hireLadder || men == s.town.MercenaryPool(r.identity)) {
		return n, ok
	}
	return min(n, mod.MaxHirePrice), ok
}

// asked is cost before the bound of a seat's six digits, which the game's own
// sums keep.
func (p *hireProfile) asked(s hireState, r hireRow, men int) (int, bool) {
	own, ok := 0, true
	if p.price == hireLadder && !r.ours() {
		own, ok = mercenarySquadPrice(s.table, s.chapter(), r.identity, men)
	}
	switch v := r.terms(s).Price; v.Form {
	case town.HireIs:
		return v.N * men, men > 0
	case town.HirePercent:
		return own * v.N / 100, ok
	}
	return own, ok
}

// refund is what a dismissal of r gives back: the sum kept at his hire, else
// the game's price of the men in his pool.
func (p *hireProfile) refund(s hireState, r hireRow) (int, bool) {
	if paid, kept := s.town.heldSums().of(r.identity); kept {
		return paid, true
	}
	if p.price != hireLadder || r.ours() {
		return 0, true
	}
	return mercenarySquadPrice(s.table, s.chapter(), r.identity, s.town.MercenaryPool(r.identity))
}

// shown is the price at r's seat, where he stands at h. A hired squad shows
// what its dismissal gives back.
func (p *hireProfile) shown(s hireState, r hireRow, h hireStand) (int, bool) {
	if p.price == hireLadder && h.mark != 0 {
		return p.refund(s, r)
	}
	return p.cost(s, r, h.men)
}

// hireOffers is the hire options of the one offer list: each row p offers
// over s, in p's walk, as an option of the kind the row offers with its
// identity as NPC key and its hired mark as the high bit. An option with a
// price carries it and whether the purse affords it: a squad always, with its
// size and capacity, another hire when a mod prices him and he can be hired. A
// mod's price of 0 is a hire without one. A squad that rests has no seat: the
// tavern of the first game has no refusal to give.
func hireOffers(p *hireProfile, s hireState) []innOffer {
	var out []innOffer
	for _, r := range p.walk(s) {
		h := r.stand(s)
		o := innOffer{kind: r.offered(h), npc: r.identity, high: h.mark > 0}
		shown := o.kind != 0
		switch {
		case o.kind != 1:
			shown = shown && p.price != hireLadder
		case p.price == hireLadder:
			o.count, o.capacity = h.men, max(h.full, h.men)
			o.price, shown = p.shown(s, r, h)
			o.affordable = o.payable(s.town.Gold())
		default:
			o.price, _ = p.shown(s, r, h)
			o.affordable = o.price > 0 && o.payable(s.town.Gold())
		}
		if shown {
			o.about = r.says(s, func(row town.OfferRow) town.TalkDialogue { return row.Talk })
			out = append(out, o)
		}
	}
	return out
}

// enterHires is mission entry's hire moment under campaign service rules,
// which read town's hire state, and the game files row files, which names
// the hire profile. Under a profile whose moment is mission entry, the party
// keeps each hired member whose row marches, once, and gains a member of each
// marching row it lacks, in row order, and a mod's own whose row is gone stays
// at home; a town without a hire bank, or another
// profile, enters unchanged. A hire whose creature the tables do not have stays behind.
func enterHires(rules *campaignService, files *gameFiles, party []mapload.PartyMember, town *Town, table *mapload.Table) ([]mapload.PartyMember, error) {
	p, s := files.hire, rules.hires(town, table)
	if p == nil || p.moment != hireAtEntry || s.bank == nil {
		return party, nil
	}
	p = town.hires()
	out := make([]mapload.PartyMember, 0, len(party)+len(p.rows))
	seen := map[int]bool{}
	for _, m := range party {
		if r, ok := p.rowOf(m); ok {
			if goneUnitHire(m, table) || seen[r.identity] || !r.marches(s) {
				continue
			}
			seen[r.identity] = true
		} else if m.Membership().Own() {
			continue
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

// count is the hires of party as they stand in w, by identity, a mod's own
// without a row too; ids is parallel to party. A member without an ID counts as
// neither.
func (p *hireProfile) count(party []mapload.PartyMember, ids []sim.EntityID, w *sim.World) map[int]hireCount {
	out := map[int]hireCount{}
	for i, m := range party {
		r, ok := p.rowOf(m)
		id := r.identity
		if who := m.Membership(); !ok && who.Own() {
			id, ok = who.Identity, true
		}
		if !ok || i >= len(ids) || w == nil {
			continue
		}
		n := out[id]
		if e, ok := w.Entity(ids[i]); ok && p.stands(&e) {
			n.living++
		} else {
			n.fallen++
		}
		out[id] = n
	}
	return out
}

// endMission is the one walk over the hires at a mission's end:
//  1. count is taken first: before the carry raises a fallen body, or after
//     it where the game counts such a body as alive either way.
//  2. A fallen hire of a row that loses its dead is closed and not hired.
//  3. A squad that marched has its living men left and rests.
//  4. One left at home gets men back up to the full squad and rests one
//     mission less.
//  5. Nobody stays hired. One a script removed for good only stops being it.
//
// Each game settles at its own moment, once. A mission left stops after the
// second step where the hires are not settled yet; a restart undoes the walk
// (keepHires). The march spent the sums of the squads.
func (p *hireProfile) endMission(s hireState, at hireEnd, count map[int]hireCount) {
	if home := at == hiresWon && p.settles == hiresHome; at != p.settles && at != hiresLeft && !home {
		return
	}
	rows := p.rows
	// A mod's own without a row is settled when he was there, else he waits as
	// he is.
	for _, id := range slices.Sorted(maps.Keys(count)) {
		if _, held := p.row(id); held {
			continue
		}
		if r, ok := p.known(s.town, id); ok {
			rows = append(slices.Clip(rows), r)
		}
	}
	settle := func(rows []hireRow, count map[int]hireCount) {
		for _, r := range rows {
			n, removed := count[r.identity], false
			if s.town != nil {
				mark, _ := s.town.hireMarks.of(r.identity)
				removed = mark.Removed
			}
			r.cells.change(s, r, func(h hireStand) hireStand {
				if r.lost && n.fallen > 0 {
					h.open, h.mark = false, 0
				}
				// Of a mod's own the men who fell are lost and no others, in a
				// mission left too.
				if r.ours() && h.mark != 0 {
					h.men = max(h.men-n.fallen, 0)
					n.living = h.men
				}
				switch {
				case at == hiresLeft:
					return h
				case removed:
					h.mark = 0
					return h
				case h.mark != 0 && r.untallied && at == hiresWon:
					h.men = 0
				case h.mark != 0:
					h.men, h.rest = min(n.living, max(h.men, h.full)), r.rest
				default:
					h.men = max(h.men, min(h.men+r.back, h.full))
					h.rest = max(min(h.rest, r.rest)-1, 0)
				}
				h.mark = 0
				return h
			})
		}
	}
	settle(rows, count)
	// Who comes in had his men at home.
	settle(s.town.seatHires(), nil)
	if s.town != nil && p.price == hireLadder {
		s.town.hirePaid = s.town.heldSums()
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
		price, _ := p.shown(s, r, h)
		out[i] = rules.Hire{ID: int32(r.identity), Men: int32(h.men), Full: int32(h.full), Rest: int32(max(h.rest, 0)),
			Level: int32(r.built(s)), Price: int32(price), Open: h.open, Removed: mark.Removed}
	}
	return out
}

// setOpen closes hire id until a script opens him, or opens him; false for a
// removed one and for one the game has nobody or no town for. An opened squad
// is offered where the chapter's own list has it, and everywhere when a mod's
// row keeps it closed.
func (p *hireProfile) setOpen(s hireState, id int, open bool) bool {
	r, ok := p.row(id)
	if mark, _ := s.town.hireMarks.of(id); !ok || mark.Removed {
		return false
	}
	f := s.fact(id, 0)
	f.Hire, f.Opened = id, open && slices.ContainsFunc(r.said, func(o town.OfferRow) bool { return o.Terms.Open == town.HireValue{Form: town.HireFlag} })
	if !open {
		s.town.hireFacts = s.town.hireFacts.with(f)
		s.town.hireMarks = s.town.hireMarks.with(hireMark{Hire: id})
		return true
	}
	if r.ours() && s.chapter() < r.campaign.since {
		return false
	}
	if r.single() {
		_, known := hireMembers(p, s, id, 1)
		if !known || s.bank[secondHireTown-1+id] == 0 && r.campaign.town == 0 && r.terms(s).Town.Form == town.HireUnstated {
			return false
		}
	}
	s.town.hireFacts = s.town.hireFacts.with(f)
	s.town.hireMarks = s.town.hireMarks.without(id)
	r.cells.change(s, r, func(h hireStand) hireStand {
		h.open, h.rest = true, max(h.rest, 0)
		return h
	})
	return true
}

// takesLevel reports whether the tables hold hire id at level.
func (p *hireProfile) takesLevel(s hireState, id, level int) bool {
	r, ok := p.row(id)
	return ok && r.tier(s.table, level)
}

// setLevel gives hire id level for the men built from now on; false for a
// removed one.
func (p *hireProfile) setLevel(s hireState, id, level int) bool {
	if mark, _ := s.town.hireMarks.of(id); mark.Removed {
		return false
	}
	f := s.fact(id, 0)
	f.Hire, f.Level = id, level
	s.town.hireFacts = s.town.hireFacts.with(f)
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
	r.cells.change(s, r, func(h hireStand) hireStand {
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

// hires is the hire of the game whose campaign t stands in, as the mods of its
// book state it, with the rows the live state of another mod hides.
func (t *Town) hires() *hireProfile {
	return t.activeHires(t.everyHire())
}

// hiresLeveled reports that a mod's row or a script may have given a hire
// another level than the game.
func (t *Town) hiresLeveled() bool {
	return t != nil && (len(t.hireFacts) != 0 || slices.ContainsFunc(t.hires().rows, func(r hireRow) bool { return len(r.said) != 0 }))
}

// keepHires answers what puts the town's hires back as they stand now, for a
// mission that begins again with the men it began with.
func (t *Town) keepHires() (again func()) {
	if t == nil {
		return func() {}
	}
	pool, hired, others, facts, paid, marks, mods := t.mercPool, t.mercHired, t.others, t.hireFacts, t.hirePaid, t.hireMarks, t.hireMods
	return func() {
		t.mercPool, t.mercHired, t.others, t.hireFacts, t.hirePaid = pool, hired, others, facts, paid
		t.hireMarks, t.hireMods = marks, mods
	}
}

// hireDeal is one hire or dismissal of either game. purse pays price for a
// hire and gets it back at a dismissal; sums, when set, keeps what a hire of
// keep was paid by the row's identity until then; the bank bit is word's
// TalkTo on talk, beside a price or alone; held is the squad's hired flag in
// the purse's town; party is the list a hire adds members to and a dismissal
// returns row's members from; seat is the page's copy of the word's high bit
// by low ID npc. A hire answers caption, or refusal and no change when refusal
// is set.
type hireDeal struct {
	fire    bool
	purse   *Town
	price   int
	sums    *hireSums
	keep    bool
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
		d.row.turnSquad(hireState{town: d.purse}, &d.purse.townState, !d.fire)
	}
	if d.seat != nil {
		d.word.high = !d.fire
		(*d.seat)[d.npc] = !d.fire
	}
	if d.sums != nil {
		*d.sums = d.sums.without(d.row.identity)
		if !d.fire && d.keep {
			*d.sums = d.sums.with(d.row.identity, d.price)
		}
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
