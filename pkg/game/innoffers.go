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
// R2-ENGINE-221). Kinds 0 and 3 are talks, 1 and 2 hires. A squad hire
// also carries its size, capacity and price and whether the purse affords it.
type innOffer struct {
	kind, topic, npc       int
	place                  string
	high                   bool
	count, capacity, price int
	affordable             bool
}

func (o innOffer) speaker() bool { return o.kind == town.OfferTalk || o.kind == town.OfferMission }

// innState is the campaign state an offer list is admitted over: the town
// the party stands in (every admits the rows of every town), the stage, the
// bank the rows' gates read, nil reading zero, and the hire the hire
// options come from, absent when hire is nil, read over the bank, the
// town's pools in home and the actor table. won answers whether a mission
// is won; nil admits every row whatever is won, which is the census of a
// stage's rows. globals reads a row's global condition; nil admits it, as
// won does.
type innState struct {
	town    int
	every   bool
	stage   int
	won     func(mission int) bool
	globals *globalReader
	// audience answers companion and hero conditions; nil admits them.
	audience *offerAudience
	bank     *[innBankSlots]int32
	hire     *hireProfile
	home     *Town
	table    *mapload.Table
}

// offerAudience answers a row's companion and hero conditions: holds
// whether the character of key stands in the party or among the met
// characters (in), nil admitting every companion, and hero is the starting
// hero, the one hero every hero condition of either game is tested on: the
// party's in the first game (CampaignSession.offerAudience), the bank's
// hero slots in the second (secondCampaign.offerState).
type offerAudience struct {
	holds func(key, in string) bool
	hero  herokind.Kind
}

// heroSets are the starting heroes each hero word of a condition admits.
var heroSets = map[string]herokind.Set{
	town.HeroWarrior: herokind.Named(herokind.Fighter, ""), town.HeroMage: herokind.Named(herokind.Mage, ""),
	town.HeroMale: herokind.Named("", herokind.Male), town.HeroFemale: herokind.Named("", herokind.Female),
}

// holds is the one test of a row's condition over s. A won mission, a
// global, a companion and a hero hold whatever the campaign holds when s
// does not read that part (a stage's census); a chapter compares s's stage.
func (s innState) holds(c town.OfferCondition) bool {
	switch {
	case c.Won != 0:
		return s.won == nil || s.won(c.Won)
	case c.Global.Set():
		return s.globals == nil || s.globals.holds(c.Global)
	case c.Chapter != 0:
		return sim.ScriptCompare(c.Cmp, int32(s.stage), int32(c.Chapter))
	case c.Companion != "":
		return s.audience == nil || s.audience.holds == nil || s.audience.holds(c.Member, c.In)
	case c.Hero != "":
		return s.audience == nil || heroSets[c.Hero].Holds(s.audience.hero)
	}
	return true
}

func (s innState) slot(i int) int32 {
	if s.bank == nil {
		return 0
	}
	return s.bank[i]
}

// admits is the rows' predicates over s: the town, the stage, the stage
// floors, the row's conditions and every bank gate. A row that stands from
// a stage on is offered until its own mission is won.
func (s innState) admits(r town.OfferRow) bool {
	switch {
	case r.Town != 0 && !s.every && r.Town != s.town,
		!r.StandsAt(s.stage, mainMissionStride),
		r.After > 0 && s.stage <= r.After,
		s.won != nil && r.UntilWon() && s.won(r.Topic),
		slices.ContainsFunc(r.When, func(c town.OfferCondition) bool { return !s.holds(c) }):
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
	for _, r := range rows {
		if s.admits(r) {
			out = append(out, innOffer{kind: r.Kind, topic: r.Topic, npc: r.NPC, place: r.Place})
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
