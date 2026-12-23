package game

import (
	"fmt"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/secondshop"
	"againrom/pkg/sim"
)

// The second game's shop party is one member, the hero; his bag is the
// member's pack of the engine's item instances (R2-ENGINE-402,
// R2-ENGINE-404). The shop deals with that pack in a town. Outside a town
// the bag's units are the campaign hero's pack, the one the party carry
// takes into a mission and brings back (DIV-4191).

// leftLocation follows a departure from a location: the bag joins the
// hero's pack. The leave of a won mission also asks the addition producer
// for the identity a nonzero slot 773 holds (R2-ENGINE-744); a town's gate
// leave asks nobody (R2-ENGINE-634, R2-ENGINE-1592). Every ordinary
// departure zeroes the slot before its case (R2-SESSION-047), and the
// producer reuses a carried identity.
func (s *CampaignSession) leftLocation(in townInstall, won bool) {
	c := secondOf(s)
	if c == nil {
		return
	}
	s.partyItems(in.table).leaveLocation()
	if won {
		s.addLeaveIdentities(in, &c.bank)
	}
}

// secondHeroIndex is the campaign party's starting hero, else its first
// member; -1 for an empty party.
func secondHeroIndex(party []mapload.PartyMember) int {
	for i, m := range party {
		if m.StartingHero {
			return i
		}
	}
	if len(party) == 0 {
		return -1
	}
	return 0
}

// secondHero is a new campaign's hero: the player's character with an
// empty bag.
func secondHero() mapload.PartyMember {
	return mapload.PartyMember{ID: "hero", PlayerCharacter: true, StartingHero: true}
}

// heroMember is the member whose pack the hero's bag is, made when the
// campaign has no party yet; his PackIndex is the bag's insert index.
func (c *secondCampaign) heroMember() *mapload.PartyMember {
	if len(c.party) == 0 {
		c.party = []mapload.PartyMember{secondHero()}
	}
	return &c.party[0]
}

// heroBag is the hero's pack.
func (c *secondCampaign) heroBag() *[]sim.ItemInstance { return &c.heroMember().CarriedItems }

// adoptLegacyHero moves the hero list of a document written before the bag
// into the bag, once the install's tables can code its items. An item with
// no bag form is dropped.
func (c *secondCampaign) adoptLegacyHero(tables secondshop.Tables) {
	if len(c.legacyHero) == 0 {
		return
	}
	bag := c.heroBag()
	for _, it := range c.legacyHero {
		if units, ok := tables.Units(it.item()); ok {
			*bag = append(*bag, units...)
		}
	}
	c.legacyHero = nil
}

// captureSecondParty writes the hero through the party member producer,
// with the deal settled by the one open-deal policy on a copy of it: the
// offered stacks back in his bag in the order they were offered; nil while
// the bag is empty and holds a new bag's insert index.
func captureSecondParty(c *secondCampaign) []currentPartyMember {
	if len(c.party) == 0 {
		return nil
	}
	hero := mapload.CloneParty(c.party[:1])[0]
	// The bag's units are the record; the shop's pack writer keeps their
	// codes beside them, which the bag does not save.
	hero.Carried = nil
	deal := c.shop.shopDeal
	deal.table = slices.Clone(deal.table)
	for i := range deal.shelves {
		deal.shelves[i] = slices.Clone(deal.shelves[i])
	}
	var back []sim.ItemInstance
	_ = deal.settle(c.shop.rules(), func(_ int, it ShopItem) error {
		units, _ := c.shop.units(it)
		back = append(units, back...)
		return nil
	})
	hero.CarriedItems = append(hero.CarriedItems, back...)
	if len(hero.CarriedItems) == 0 && hero.PackIndex == 0 {
		return nil
	}
	return []currentPartyMember{captureCurrentParty(0, hero)}
}

// maxSecondBagUnits bounds the hero's units the SAVE producer writes: his
// bag with the units he offers on the deal's table. It is the engine's
// choice (DIV-3043): twice the older hero list's entry bound, so an older
// stack past that bound still loads, while a full bag's SAV stays near 4 MB
// at about 500 bytes a unit. The shop refuses a purchase past it.
const maxSecondBagUnits = 8192

// secondBagUnits is the units the party's packs hold.
func secondBagUnits(party []currentPartyMember) int {
	n := 0
	for _, p := range party {
		if p.Member != nil {
			n += len(p.Member.CarriedItems)
		}
	}
	return n
}

// validateSecondParty bounds the saved party to one member whose bag holds
// at most maxSecondBagUnits units, each one the bag's item form.
func validateSecondParty(party []currentPartyMember) error {
	if len(party) > 1 {
		return fmt.Errorf("current second campaign party holds more than the hero")
	}
	for _, p := range party {
		if p.Member == nil || p.Member.Carry != nil || len(p.Member.Carried) != 0 {
			return fmt.Errorf("current second campaign hero has no bag")
		}
		if len(p.Member.CarriedItems) > maxSecondBagUnits {
			return fmt.Errorf("current second campaign bag holds too many units")
		}
		for _, in := range p.Member.CarriedItems {
			if _, ok := secondshop.FromInstance(in); !ok {
				return fmt.Errorf("current second campaign bag holds an invalid item")
			}
		}
	}
	return nil
}

func restoreSecondParty(party []currentPartyMember) []mapload.PartyMember {
	var out []mapload.PartyMember
	for _, p := range party {
		m := p.restore()
		for k, u := range m.CarriedItems {
			m.CarriedItems[k] = secondshop.Unit(u)
		}
		out = append(out, m)
	}
	return out
}
