package game

import (
	"slices"

	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// innOffer is one option of an inn's or tavern's offer list: kind, topic and
// NPC key, and the high bit the hire state sets (R2-ENGINE-216,
// R2-ENGINE-221). Kinds 0 and 3 are talks, 1 and 2 hires. A hire with a
// price carries it and whether the purse affords it, a squad also its size
// and capacity.
type innOffer struct {
	live             *town.OfferRow
	kind, topic, npc int
	place            string
	high             bool
	// turn marks a talk whose NPC record's rows take turns (seatOnce).
	turn                   bool
	count, capacity, price int
	affordable             bool
	// about is what a mod's own hire tells of himself.
	about town.TalkDialogue
}

// payable reports whether a purse of gold leaves the hire's button on: he is
// hired, and Fire costs nothing, or his price is there.
func (o innOffer) payable(gold int) bool { return o.high || o.price <= gold }

func (o innOffer) speaker() bool { return o.kind == town.OfferTalk || o.kind == town.OfferMission }

func (o innOffer) checksLiveConditions() bool { return o.live != nil }

// innState is the campaign state an offer list is admitted over: the town
// the party stands in (every admits the rows of every town), the stage, the
// bank the rows' gates read, nil reading zero, and the hire the hire
// options come from, absent when hire is nil, read over the bank, the
// town's pools and purse in home, and the actor table. won
// answers whether a mission is won; nil admits every row whatever is won, which is the census of a
// stage's rows. globals reads a row's global condition; nil admits it, as
// won does. heard answers whether a once row has played; nil admits every one.
// handed answers whether an inn's mission is won or was taken before the visit.
type innState struct {
	town int
	// own is the mods' book where town is one of its added towns: a row of the
	// game that names no town stands in the towns of the game alone.
	own     *townBook
	every   bool
	stage   int
	won     func(mission int) bool
	globals *globalReader
	heard   func(r town.OfferRow) bool
	handed  func(mission int) bool
	// A census and the entry list defer companion and global checks.
	deferLive bool

	audience *offerAudience
	bank     *[innBankSlots]int32
	hire     *hireProfile
	home     *Town
	table    *mapload.Table
}

// offerAudience reads the starting hero from the party or the bank and
// companions from the campaign in both games.
type offerAudience struct {
	campaign *CampaignSession
	hero     herokind.Kind
}

func stageCensus(stage int) innState {
	return innState{every: true, stage: stage, deferLive: true}
}

func liveOfferCondition(c town.OfferCondition) bool {
	return c.Companion != "" || c.Global.Set()
}

func (o *innOffer) bindConditions(row *town.OfferRow) {
	if row.Once || slices.ContainsFunc(row.When, liveOfferCondition) {
		o.live = row
	}
}

func (o innOffer) sameChoice(other innOffer) bool {
	return o.npc == other.npc && o.topic == other.topic && o.kind == other.kind
}

// A visit keeps the entry gates. Only companions and globals can change in a talk.
func (o innOffer) availableTo(s innState) bool {
	return o.live == nil || s.meets(o.live.When, true)
}

// offeredTo reports that a page opened with o still offers it: an open once
// talk goes on, but its option is gone.
func (o innOffer) offeredTo(s innState) bool {
	return o.availableTo(s) && (o.live == nil || !s.spent(*o.live))
}

// spent reports a once row that has played.
func (s innState) spent(r town.OfferRow) bool { return r.Once && s.heard != nil && s.heard(r) }

func (s innState) meets(when []town.OfferCondition, liveOnly bool) bool {
	for _, c := range when {
		if c.Chapter == 0 && (!liveOnly || liveOfferCondition(c)) && !s.holds(c) {
			return false
		}
	}
	return true
}

// heroSets are the starting heroes each hero word of a condition admits.
var heroSets = map[string]herokind.Set{
	town.HeroWarrior: herokind.Named(herokind.Fighter, ""), town.HeroMage: herokind.Named(herokind.Mage, ""),
	town.HeroMale: herokind.Named("", herokind.Male), town.HeroFemale: herokind.Named("", herokind.Female),
}

func heroHolds(word string, hero herokind.Kind) bool {
	return heroSets[word].Holds(hero)
}

func (s innState) holds(c town.OfferCondition) bool {
	switch {
	case s.deferLive && liveOfferCondition(c):
		return true
	case c.Won != 0:
		return s.won == nil || s.won(c.Won)
	case c.Global.Set():
		return s.globals == nil || s.globals.holds(c.Global)
	case c.Chapter != 0:
		return sim.ScriptCompare(c.Cmp, int32(s.stage), int32(c.Chapter))
	case c.Companion != "":
		return s.audience != nil && s.audience.campaign.holdsCompanion(c.Member, c.In)
	case c.Hero != "":
		return s.audience == nil || heroHolds(c.Hero, s.audience.hero)
	}
	return true
}

func (s innState) slot(i int) int32 {
	if s.bank == nil {
		return 0
	}
	return s.bank[i]
}

func (s innState) standsHere(r town.OfferRow) bool {
	if r.Town != 0 && !s.every && r.Town != s.town || r.Town == 0 && s.own != nil && s.own.gameRow(r) ||
		!r.StandsAt(s.stage, mainMissionStride) || r.After > 0 && s.stage <= r.After {
		return false
	}
	for _, c := range r.When {
		if c.Chapter != 0 && !s.holds(c) {
			return false
		}
	}
	return true
}

func (s innState) admits(r town.OfferRow) bool {
	return s.standsHere(r) && !s.spent(r) && s.passesGates(r) &&
		(s.handed == nil || r.Kind != town.OfferMission || r.Lasts == 0 || !s.handed(r.Topic))
}

// turns are the NPC records whose talk rows take turns where s stands: one
// of those rows states an order.
func (s innState) turns(rows []town.OfferRow) map[int]bool {
	out := map[int]bool{}
	for _, r := range rows {
		if r.Place == "" && r.Order != 0 && s.standsHere(r) {
			out[r.NPC] = true
		}
	}
	return out
}

func (s innState) passesGates(r town.OfferRow) bool {
	if s.won != nil && r.UntilWon() && s.won(r.Topic) || !s.meets(r.When, false) {
		return false
	}
	for _, i := range r.Zero {
		if s.slot(i) != 0 {
			return false
		}
	}
	for _, i := range r.Nonzero {
		if s.slot(i) == 0 {
			return false
		}
	}
	for _, i := range r.One {
		if s.slot(i) != 1 {
			return false
		}
	}
	return len(r.Any) == 0 || slices.ContainsFunc(r.Any, func(i int) bool { return s.slot(i) != 0 })
}

// innOffers is the one builder of an offer list, the inn's, the tavern's and
// the talks': the rows s admits, in row order, then the hire options of s's
// hire. It changes no state.
func innOffers(rows []town.OfferRow, s innState) []innOffer {
	var out []innOffer
	turns := s.turns(rows)
	for i, r := range rows {
		if s.admits(r) {
			o := innOffer{kind: r.Kind, topic: r.Topic, npc: r.NPC, place: r.Place}
			o.bindConditions(&rows[i])
			if r.Place == "" && turns[r.NPC] {
				o.turn, o.live = true, &rows[i]
			}
			out = append(out, o)
		}
	}
	if s.hire != nil {
		out = append(out, hireOffers(s.hire, hireState{town: s.home, bank: s.bank, here: s.town, table: s.table})...)
	}
	return out
}

// innBankSlots is the size of the campaign bank the rows' gates read.
const innBankSlots = 1024

// replaceHeroGate clears the hero conditions of row that rec's lists
// replace. The hero slots hold a fighter and a male hero at zero and
// a mage and a female hero at nonzero, so a hero condition is a gate of the
// list it reads as, and a record that sets zero or nonzero replaces it with
// the list's other gates. A hero condition of a list rec does not set
// stays.
func replaceHeroGate(row *town.OfferRow, rec mod.OfferRecord) {
	sets := func(list string) bool {
		return slices.ContainsFunc(rec.Fields, func(f mod.PatchField) bool { return f.Name == list })
	}
	zero, nonzero := sets("zero"), sets("nonzero")
	row.When = slices.DeleteFunc(slices.Clone(row.When), func(c town.OfferCondition) bool {
		switch c.Hero {
		case town.HeroWarrior, town.HeroMale:
			return zero
		case town.HeroMage, town.HeroFemale:
			return nonzero
		}
		return false
	})
}

// checkOfferRows refuses a row of table whose gates read a slot outside the
// bank.
func checkOfferRows(rows []town.OfferRow, table town.OfferTable) error {
	for _, r := range rows {
		for _, slots := range r.Gates() {
			for _, s := range slots {
				if k := table.Key(r); s >= innBankSlots {
					return town.OfferErrorf(k, "%s row %v: bank slot %d is outside the bank, 0 to %d", table, k, s, innBankSlots-1)
				}
			}
		}
	}
	return nil
}

// offerRows are the book's offer rows; nil for no book.
func (b *townBook) offerRows() []town.OfferRow {
	if b == nil || b.catalog == nil {
		return nil
	}
	return b.catalog.Offers
}
