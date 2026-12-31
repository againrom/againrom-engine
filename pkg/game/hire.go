package game

import (
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// hireRow is one hire of a game's hire rows: the identity a hired member
// carries, as its tavern type when tavern holds and as its campaign hire
// number otherwise, the row arm its actor resolves through, the bank slots
// of its selection, availability, town and stage, and where the campaign
// itself offers him. A tavern row reads the town's chapter stock and holds
// the slots and the offer 0.
type hireRow struct {
	identity                             int
	tavern                               bool
	arm                                  mapload.CampaignActorProfile
	selection, availability, town, stage int
	campaign                             hireOffered
}

// hireOffered is the town and the first stage the campaign offers a hire at;
// zero for a number it never offers.
type hireOffered struct{ town, since int }

func (r hireRow) key() string {
	if r.tavern {
		return ""
	}
	return mapload.Membership{Kind: mapload.CampaignMember, Identity: r.identity}.ID(0)
}

// holds reports whether m is a member hired by r.
func (r hireRow) holds(m mapload.PartyMember) bool {
	if r.tavern {
		return m.Membership().Matches(mapload.TavernMember, r.identity)
	}
	return m.Membership().Matches(mapload.CampaignMember, r.identity)
}

// hireMoment is when the hire producer builds a hired member.
type hireMoment int

const (
	// hireAtOffer builds the members when the hire is accepted.
	hireAtOffer hireMoment = iota
	// hireAtEntry builds them at mission entry from the rows the bank selects.
	hireAtEntry
)

// hireState is the campaign state hire rows are read over: the town whose
// purse pays and whose pools, flags and chapter the first game's rows read,
// the hire bank the second game's rows read and the town the party stands
// in, the prices the mods state, and the actor table.
type hireState struct {
	town   *Town
	bank   *[innBankSlots]int32
	here   int
	prices hirePrices
	table  *mapload.Table
}

func (c *secondCampaign) hireState() hireState {
	return hireState{bank: &c.bank, here: c.current.id}
}

// hireProfile is one game's hire as data: its rows, the moment the producer
// builds a member, whether the mods' [[hire]] tables price its rows, whether
// a member wears its joined spells, and the order the offers take. What
// offers a row, what selects it, which rows march at mission entry and the
// stage a row's arm reads are the row's own values over the hire state; a
// tavern row offers its whole pool as one squad at the squad price.
type hireProfile struct {
	rows       []hireRow
	moment     hireMoment
	modPrices  bool
	wornSpells bool
	order      hireOrder
}

// hireOrder is the walk the offers take.
type hireOrder int

const (
	// hireRowOrder offers the rows in row order.
	hireRowOrder hireOrder = iota
	// hireStockOrder offers them in the town's tavern stock order.
	hireStockOrder
)

// row is the hire row of identity id.
func (p *hireProfile) row(id int) (hireRow, bool) {
	if id < 1 || id > len(p.rows) {
		return hireRow{}, false
	}
	return p.rows[id-1], true
}

// walk is p's rows in the order its offers take over s.
func (p *hireProfile) walk(s hireState) []hireRow {
	if p.order != hireStockOrder {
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

// stageOf is the stage r's arm reads over s: the chapter's mercenary level
// for a tavern row, the row's stage slot otherwise.
func (r hireRow) stageOf(s hireState) int {
	if r.tavern {
		return mercenaryLevel(s.town.Chapter())
	}
	return int(s.bank[r.stage])
}

// offered is the offer kind of r over s, 0 for none. A tavern row offers a
// hire when the chapter lists its type, the type is enabled, hired nowhere
// else and its pool holds a member. A bank row offers a hire standing in the
// party's town whose availability is 1 (a hire) or 2 (a refusal).
func (r hireRow) offered(s hireState) int {
	if r.tavern {
		t, typ := s.town, r.identity
		if !slices.Contains(t.ChapterData().Mercenaries, typ) || !t.MercenaryEnabled(typ) || t.mercenaryHiredElsewhere(typ) || t.MercenaryPool(typ) <= 0 {
			return 0
		}
		return 1
	}
	if s.bank == nil {
		return 0
	}
	kind := s.bank[r.availability]
	if int(s.bank[r.town]) != s.here || kind != 1 && kind != 2 {
		return 0
	}
	return int(kind)
}

// selected reports whether r is hired over s: the town's hired flag of a
// tavern row, the row's selection word otherwise.
func (r hireRow) selected(s hireState) bool {
	if r.tavern {
		return s.town.MercenaryHired(r.identity)
	}
	return s.bank[r.selection] > 0
}

// marches reports whether r enters the mission at entry over s: a bank row
// whose selection and availability are set. A tavern row never does.
func (r hireRow) marches(s hireState) bool {
	return !r.tavern && s.bank[r.selection] != 0 && s.bank[r.availability] != 0
}

// squad is r's squad over s: the type's whole pool, its capacity, and the
// squad price, ok false when the table prices none.
func (r hireRow) squad(s hireState) (count, capacity, price int, ok bool) {
	count = s.town.MercenaryPool(r.identity)
	capacity = max(s.town.MercenaryCapacity(r.identity), count)
	price, ok = mercenarySquadPrice(s.table, s.town.Chapter(), r.identity, count)
	return count, capacity, price, ok
}

// tavernHires is the first game's hire: mercenary types 1 and 2 are the
// Units rows of the Catapult and the Ballista, types 3..15 the Humans rows
// NPC<type>_<level>. A hire takes the type's whole pool at the squad price
// from the purse, and the tavern builds the squad as it is hired.
var tavernHires = hireProfile{
	rows: func() []hireRow {
		profile := mapload.TableEdition(nil)
		types := profile.TavernTypes()
		rows := make([]hireRow, len(types))
		for i := range rows {
			typ := types[i]
			arm := mapload.CampaignActorProfile{HumanName: "NPC%02d_%d", Temporary: true, RowFigure: true, RowRotation: true, RowDefinition: true}
			if profile.TavernUnit(typ) {
				arm = mapload.CampaignActorProfile{UnitName: siegeHireName(typ), Temporary: true}
			}
			rows[i] = hireRow{identity: typ, tavern: true, arm: arm}
		}
		return rows
	}(),
	moment: hireAtOffer, modPrices: false, wornSpells: true, order: hireStockOrder,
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

// campaignHires are the offers of hires 1 to 7: the wins of missions 20, 50,
// 60, 70 and 100, the talk of NPC 22 at stage 30 and that of NPC 5 past
// stage 60 (R2-ENGINE-380). The campaign offers no later number.
var campaignHires = []hireOffered{
	{town: 2, since: 30}, {town: 2, since: 30}, {town: 3, since: 60}, {town: 3, since: 70},
	{town: 3, since: 70}, {town: 2, since: 60}, {town: 2, since: 110},
}

var bankActor = mapload.CampaignActorProfile{ServerBase: 10000, ServerStride: 10, StageDivisor: 10, StageBias: -2}

// bankHires is the second game's hire: hire h resolves through the Humans
// or Units row keyed 10000+10h and its stage variant. A hire toggles the
// row's selection word, and mission entry builds each hire whose selection
// and availability are set.
var bankHires = hireProfile{
	rows: func() []hireRow {
		arm := bankActor
		arm.Temporary, arm.RowFigure, arm.RowRotation, arm.RowDefinition = true, true, true, true
		rows := make([]hireRow, secondHireSlots)
		for i := range rows {
			rows[i] = hireRow{identity: i + 1, selection: secondHireSelection + i, availability: secondHireAvailability + i, town: secondHireTown + i, stage: secondHireStage,
				arm: arm}
			if i < len(campaignHires) {
				rows[i].campaign = campaignHires[i]
			}
		}
		return rows
	}(),
	moment: hireAtEntry, modPrices: true, wornSpells: false, order: hireRowOrder,
}

// hireMembers is the one hire producer: count members of profile p's row
// id, each resolved through the row's arm at the stage the row reads over s.
func hireMembers(p *hireProfile, s hireState, id, count int) ([]mapload.PartyMember, bool) {
	r, ok := p.row(id)
	if !ok || s.table == nil || count <= 0 {
		return nil, false
	}
	spec := mapload.CampaignActorSpec{Profile: r.arm, Identity: r.identity, Stage: r.stageOf(s), Hire: !r.tavern}
	if r.tavern {
		spec.MercenaryType = uint8(r.identity)
	}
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
// identity as NPC key and its selection as the high bit. An option with a
// price carries it and whether the purse affords it: a squad always, with its
// size and capacity, another hire when a mod prices him at the row's stage and
// he can be hired. A price of 0 is a hire without one.
func hireOffers(p *hireProfile, s hireState) []innOffer {
	var out []innOffer
	for _, r := range p.walk(s) {
		kind := r.offered(s)
		if kind == 0 {
			continue
		}
		o := innOffer{kind: kind, npc: r.identity, high: r.selected(s)}
		if r.tavern {
			var ok bool
			o.count, o.capacity, o.price, ok = r.squad(s)
			if !ok {
				continue
			}
		} else if kind == 1 {
			o.price = s.prices.at(r.identity, r.stageOf(s))
		}
		if r.tavern || o.price > 0 {
			o.affordable = o.payable(s.town.Gold())
		}
		out = append(out, o)
	}
	return out
}

// enterHires is mission entry's hire moment under campaign service rules,
// which read town's hire state, and the game files row files, which names
// the hire profile. Under a profile
// whose moment is mission entry, the party keeps each hired member whose
// row marches, once, and gains a member of each marching row it lacks, in
// row order; a town without a hire bank, or another profile, enters
// unchanged. A hire whose creature the tables do not have stays behind.
func enterHires(rules *campaignService, files *gameFiles, party []mapload.PartyMember, town *Town, table *mapload.Table) ([]mapload.PartyMember, error) {
	p, s := files.hire, rules.hires(town, table)
	if p == nil || p.moment != hireAtEntry || s.bank == nil {
		return party, nil
	}
	out := make([]mapload.PartyMember, 0, len(party)+len(p.rows))
	seen := make([]bool, len(p.rows)+1)
	for _, m := range party {
		if i := slices.IndexFunc(p.rows, func(r hireRow) bool { return r.holds(m) }); i >= 0 {
			if goneUnitHire(m, table) || seen[i+1] || !p.rows[i].marches(s) {
				continue
			}
			seen[i+1] = true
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

// fallenHires is the identities of the hires in party whose actor, ids[i]
// in w, fell below -10 health or has left the world (R2-SESSION-195).
func fallenHires(party []mapload.PartyMember, ids []sim.EntityID, w *sim.World) []int {
	var out []int
	for i, m := range party {
		r := slices.IndexFunc(bankHires.rows, func(r hireRow) bool { return r.holds(m) })
		if r < 0 || i >= len(ids) || w == nil {
			continue
		}
		if e, ok := w.Entity(ids[i]); !ok || e.InLife(sim.LifeFinished) {
			out = append(out, bankHires.rows[r].identity)
		}
	}
	return out
}

// loseHires clears the fallen hires' availability and selection in the hire
// bank: a dead man is neither offered nor hired (DIV-4645).
func loseHires(bank *[innBankSlots]int32, fallen []int) {
	for _, r := range bankHires.rows {
		if slices.Contains(fallen, r.identity) {
			sim.SetScenario(bank, int64(r.availability), 0)
			sim.SetScenario(bank, int64(r.selection), 0)
		}
	}
}

// departHires is the hire part of a won mission's ordinary departure over
// the hire bank: the fallen hires are lost first, then a hire left available
// becomes 1, a selected one 2, and every selection clears.
func departHires(bank *[innBankSlots]int32, fallen []int) {
	loseHires(bank, fallen)
	for _, r := range bankHires.rows {
		if bank[r.availability] != 0 {
			sim.SetScenario(bank, int64(r.availability), 1)
			if bank[r.selection] != 0 {
				sim.SetScenario(bank, int64(r.availability), 2)
			}
		}
		sim.SetScenario(bank, int64(r.selection), 0)
	}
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
