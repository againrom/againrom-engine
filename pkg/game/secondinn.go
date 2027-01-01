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
	s.hire = c.hireProfile()
	return innOffers(c.offerRows(), s)
}

func (c *secondCampaign) offerState() innState {
	hero := mapload.StartingHeroKind(mapload.HeroHold{Slots: secondBook().catalog.HeroSlots, Bank: c.bank[:]})
	at := c.towns.innAt(c.current.id, int(c.bank[768]))
	at.won = func(n int) bool { return secondMissionWon(&c.bank, n) }
	at.globals, at.bank, at.home, at.audience = &c.globals, &c.bank, c.home(), &offerAudience{hero: hero, campaign: c.campaign}
	at.handed = func(n int) bool { return c.handedOut(n) && !slices.Contains(c.innTaken, n) }
	if home := c.home(); home != nil {
		at.heard = home.heardIn(town.InnTable)
	}
	return at
}

// home is the campaign's Town, whose purse pays a hire; nil before a
// session holds the campaign.
func (c *secondCampaign) home() *Town {
	if c.campaign == nil {
		return nil
	}
	return c.campaign.Town
}

// handedOut reports that mission n is on the map or won.
func (c *secondCampaign) handedOut(n int) bool {
	return c.has(secondMission(n)) || secondMissionWon(&c.bank, n)
}

// bindRows is the one binding of a campaign to layered book b: its inn rows,
// its hires and the towns it adds and closes. The shipped book's are the
// default, which prices nobody and changes no town. Whatever makes or restores a campaign binds
// it, and its town screen and a won mission bind it again.
func (c *secondCampaign) bindRows(b *townBook) {
	if c == nil {
		return
	}
	c.offers, c.towns, c.hire = nil, nil, b.hiresOver(nil)
	if len(b.addedTowns()) != 0 || b.closesTowns() {
		c.towns = b
	}
	if b != nil && b.catalog != secondBook().catalog {
		c.offers = b.offerRows()
	}
}

// offerRows are the inn rows the campaign admits: the rows of the book bound
// last, the shipped catalog's before one is.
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
		c.openHire(5, 3)
		sim.SetScenario(&c.bank, 774, 2)
	case o.kind == 0 && o.npc == 675 && o.topic == 78:
		sim.SetScenario(&c.bank, 770, 2)
		c.shop.addClass4()
	case o.kind == 1:
		c.turnHire(o.npc)
	}
	if o.kind != 3 {
		return
	}
	mission := partyPlace{kind: placeMission, id: o.topic}
	if !c.has(mission) {
		c.available = append(c.available, mission)
	}
	c.innTaken = append(c.innTaken, o.topic)
	if o.topic == 10 {
		sim.SetScenario(&c.bank, 769, 1)
	}
	if o.npc == 22 && o.topic == 30 {
		c.openHire(2, 2)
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
// order (R2-ENGINE-220). A priced one is affordable by the purse and the
// page's hired mark of now, which a deal of the visit changes.
func (c *secondCampaign) hires() []innOffer {
	var out []innOffer
	for _, o := range c.pageOptions() {
		if o.kind == 1 || o.kind == 2 {
			if o.price > 0 || mapload.OwnHire(o.npc) {
				o.high = c.hired(o.npc)
				o.affordable = o.payable(c.home().Gold())
			}
			out = append(out, o)
		}
	}
	return out
}

// enterInn starts a visit of the inn page: the page's options and its copy of
// the high bits are the campaign's again.
func (c *secondCampaign) enterInn() {
	c.innTaken = nil
	s := c.offerState()
	s.hire, s.deferLive = c.hireProfile(), true
	c.innBits, c.innPage = nil, append([]innOffer{}, innOffers(c.offerRows(), s)...)
	c.innShown = nil
}

// A changed list cannot take a click addressed to its old indices.
func (c *secondCampaign) staleInnSeats(now []innOffer) bool {
	return c.innShown != nil && !slices.Equal(c.innShown, now) &&
		(slices.ContainsFunc(c.innShown, innOffer.checksLiveConditions) || slices.ContainsFunc(now, innOffer.checksLiveConditions))
}

// pageOptions are the options the open page shows now: those of its entry whose
// live conditions hold, one for each NPC record whose rows take turns.
func (c *secondCampaign) pageOptions() []innOffer {
	page := c.innPage
	if page == nil {
		page = c.innOptions()
	} else if slices.ContainsFunc(page, innOffer.checksLiveConditions) {
		s := c.offerState()
		page = slices.DeleteFunc(slices.Clone(page), func(o innOffer) bool { return !o.offeredTo(s) })
	}
	return seatOnce(page, c.innTaken, c.handedOut, func(o innOffer) (seatTurn, bool) {
		if !o.turn {
			return seatTurn{}, false
		}
		turn := seatTurn{npc: o.npc, order: o.live.Order}
		if o.kind == town.OfferMission {
			turn.mission = o.topic
		}
		return turn, true
	})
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
// section key is "" for Fire. A hire a mod prices is paid at Hire, a purse
// too short answers "" and changes nothing, and Fire gives back the sum that
// was paid (DIV-8047). A mod's own hire has no section: he answers "".
func (c *secondCampaign) seatHire(npc int) string {
	o, ok := c.innWord(npc)
	own := mapload.OwnHire(npc)
	if !ok || own && o.kind != 1 {
		return ""
	}
	d := hireDeal{fire: o.high, talk: c, word: o, seat: &c.innBits, npc: npc,
		caption: fmt.Sprintf("npc%daccept%d", npc, c.bank[768])}
	if o.kind != 1 {
		// Only kind 1 moves the selection, so only it moves gold.
		d.refusal = fmt.Sprintf("npc%dreject%d", npc, c.bank[768])
	} else if home := c.home(); home != nil {
		p := c.hireProfile()
		d.row, _ = p.row(npc)
		d.purse, d.sums, d.price, d.keep = home, &home.hirePaid, o.price, o.price != 0
		if d.fire {
			d.price, _ = p.refund(hireState{town: home}, d.row)
		}
	} else if !d.fire {
		d.price = o.price
	}
	caption, _, _ := d.run()
	if own {
		return ""
	}
	return caption
}
