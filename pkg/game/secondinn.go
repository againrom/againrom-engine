package game

import (
	"fmt"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// innOptions is EnterInn: the inn rows of the campaign's town catalog the
// current town, the stage in slot 768, the starting hero the catalog's
// hero slots hold, the bank and the mod globals admit, in row order, then
// the hire options of the hire bank (R2-ENGINE-215, R2-ENGINE-217,
// R2-ENGINE-221). It changes no state.
func (c *secondCampaign) innOptions() []innOffer {
	s := c.offerState()
	s.hire = &bankHires
	return innOffers(c.offerRows(), s)
}

func (c *secondCampaign) offerState() innState {
	hero := mapload.StartingHeroKind(mapload.HeroHold{Slots: secondBook().catalog.HeroSlots, Bank: c.bank[:]})
	at := innState{town: c.current.id, stage: int(c.bank[768]), won: func(n int) bool { return secondMissionWon(&c.bank, n) },
		globals: &c.globals, bank: &c.bank, audience: &offerAudience{hero: hero, campaign: c.campaign}}
	if c.campaign != nil && c.campaign.Town != nil {
		at.heard = c.campaign.Town.heardIn(town.InnTable)
	}
	return at
}

// offerRows are the inn rows the campaign admits: the rows of the book its
// town screen composes, the shipped catalog's before a screen binds one.
func (c *secondCampaign) offerRows() []town.OfferRow {
	if c.offers != nil {
		return c.offers
	}
	return secondBook().offerRows()
}

// talkTo is TalkTo (R2-ENGINE-493). Kind 0 has two arms: NPC 5 at any
// topic stores 536=1, 556=3 and 774=2; NPC 675 topic 78 stores 770=2 and
// adds class 4 to record 3's category 3 (R2-ENGINE-331). Kind 1 toggles the
// hire selection slot 511+ID (R2-SESSION-191). Kind 3 admits mission topic
// (R2-ENGINE-219, R2-ENGINE-229); topic 10 also stores 769 (R2-SESSION-110)
// and NPC 22 topic 30 stores 533 and 553. Kinds 2 and 4..7 store nothing,
// and the high bit is not read.
func (c *secondCampaign) talkTo(o innOffer) {
	switch {
	case o.kind == 0 && o.npc == 5:
		hire, _ := bankHires.row(5)
		sim.SetScenario(&c.bank, int64(hire.availability), 1)
		sim.SetScenario(&c.bank, int64(hire.town), 3)
		sim.SetScenario(&c.bank, 774, 2)
	case o.kind == 0 && o.npc == 675 && o.topic == 78:
		sim.SetScenario(&c.bank, 770, 2)
		c.shop.addClass4()
	case o.kind == 1:
		if hire, ok := bankHires.row(o.npc); ok {
			sim.SetScenario(&c.bank, int64(hire.selection), boolInt32(c.bank[hire.selection] == 0))
		}
	}
	if o.kind != 3 {
		return
	}
	mission := partyPlace{kind: placeMission, id: o.topic}
	if !c.has(mission) {
		c.available = append(c.available, mission)
	}
	if o.topic == 10 {
		sim.SetScenario(&c.bank, 769, 1)
	}
	if o.npc == 22 && o.topic == 30 {
		hire, _ := bankHires.row(2)
		sim.SetScenario(&c.bank, int64(hire.availability), 1)
		sim.SetScenario(&c.bank, int64(hire.town), 2)
	}
}

// secondTalkKey is the town text section NPC record npc speaks on topic.
func secondTalkKey(npc, topic int) string { return fmt.Sprintf("npc%dtalk%d", npc, topic) }

func boolInt32(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// hires is the inn's hire actors: every option of kind 1 or 2, in option
// order (R2-ENGINE-220).
func (c *secondCampaign) hires() []innOffer {
	var out []innOffer
	for _, o := range c.pageOptions() {
		if o.kind == 1 || o.kind == 2 {
			out = append(out, o)
		}
	}
	return out
}

// enterInn starts a visit of the inn page: the page's options and its copy of
// the high bits are the campaign's again.
func (c *secondCampaign) enterInn() {
	s := c.offerState()
	s.hire, s.deferLive = &bankHires, true
	c.innBits, c.innPage = nil, append([]innOffer{}, innOffers(c.offerRows(), s)...)
	c.innShown = nil
}

// A changed list cannot take a click addressed to its old indices.
func (c *secondCampaign) staleInnSeats(now []innOffer) bool {
	return c.innShown != nil && !slices.Equal(c.innShown, now) &&
		(slices.ContainsFunc(c.innShown, innOffer.checksLiveConditions) || slices.ContainsFunc(now, innOffer.checksLiveConditions))
}

func (c *secondCampaign) pageOptions() []innOffer {
	if c.innPage == nil {
		return c.innOptions()
	}
	if slices.ContainsFunc(c.innPage, innOffer.checksLiveConditions) {
		s := c.offerState()
		return slices.DeleteFunc(slices.Clone(c.innPage), func(o innOffer) bool { return !o.offeredTo(s) })
	}
	return c.innPage
}

// innWord is the copied option an inn action on low ID npc takes: the first
// option with that low ID (R2-ENGINE-498), its high bit as Hire and Fire
// last left it during this visit of the page (R2-SESSION-191).
func (c *secondCampaign) innWord(npc int) (innOffer, bool) {
	for _, o := range c.pageOptions() {
		if o.npc == npc {
			if high, ok := c.innBits[npc]; ok {
				o.high = high
			}
			return o, true
		}
	}
	return innOffer{}, false
}

// hired answers whether the seat with low ID npc shows the hired mark and
// the Fire caption: its copied word has the high bit (R2-ENGINE-497).
func (c *secondCampaign) hired(npc int) bool {
	o, ok := c.innWord(npc)
	return ok && o.high
}

// seatHire runs the hire transaction on a hire seat (R2-ENGINE-495,
// R2-ENGINE-496): Fire when the copied word has the high bit, which clears
// it and sends the word to TalkTo; otherwise Hire, which on a kind 1 word
// answers the accept section, sets the high bit and sends the word to
// TalkTo, and on any other word answers the reject section only. The
// section key is "" for Fire.
func (c *secondCampaign) seatHire(npc int) string {
	o, ok := c.innWord(npc)
	if !ok {
		return ""
	}
	d := hireDeal{fire: o.high, cost: bankHires.cost, talk: c, word: o, seat: &c.innBits, npc: npc,
		caption: fmt.Sprintf("npc%daccept%d", npc, c.bank[768])}
	if o.kind != 1 {
		d.refusal = fmt.Sprintf("npc%dreject%d", npc, c.bank[768])
	}
	caption, _, _ := d.run()
	return caption
}
