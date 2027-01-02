package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

type secondTownRoom uint8

const (
	secondTownSquare secondTownRoom = iota
	secondTownInn
	secondTownShop
)

// secondAux is the eight-entry auxiliary array of five DWORD fields the
// departure stores outside the bank: the shop assortment records of
// locations 2 and 3, four categories each, fields minimum, maximum, draws,
// quantity bound and mask (R2-ENGINE-330). The campaign holds them in its
// shop; a current SAV this engine wrote before carries the array itself.
type secondAux [8][5]int32

type secondCampaign struct {
	bank       [1024]int32
	available  []partyPlace
	current    partyPlace
	entryTown  partyPlace
	entryParty []mapload.PartyMember
	entryBag   []mapload.PartyMember
	room       secondTownRoom
	shop       Shop
	// party is the hero alone; his bag is the shop's customer.
	party []mapload.PartyMember
	// legacyHero is an older document's hero list waiting for the
	// install's tables to load into the bag.
	legacyHero []secondHeroItem
	// kept is what a loaded tail held that a town SAVE writes back.
	kept *secondTailKept
	// mapOpen is the map's current opening (openMap); nil while the party
	// stands at a location and after a LOAD at the map.
	mapOpen *secondMapOpening
	// innBits is the inn page's copy of each option's high bit where Hire
	// or Fire changed it during the current visit (R2-SESSION-191).
	innBits map[int]bool
	// innPage freezes the bank options at entry (R2-ENGINE-5838).
	// innShown holds the last visible options.
	innPage, innShown []innOffer
	// innTaken are the missions the visit's talks gave, in their order.
	innTaken []int
	// talking is the inn talk the open conversation shows, nil when none
	// is open; its end runs endInnTalk.
	talking *innOffer
	// offers are the inn rows of the mods' layered book (bindRows), nil for
	// the shipped book's; they are not saved.
	offers []town.OfferRow
	// hire is the game's hires as the mods' layered book states them, bound
	// with offers and at a LOAD; nil before.
	hire *hireProfile
	// towns is the mods' layered book where it adds or closes a town
	// (bindRows), nil otherwise; it is not saved.
	towns *townBook
	// savedTown is the mod's town a loaded file names, until settlePlaces.
	savedTown *currentModTown
	// The screen binds the global and companion readers with the rows.
	globals  globalReader
	campaign *CampaignSession
}

func newSecondCampaign() *secondCampaign {
	e, _ := secondBook().catalog.Town(1)
	return newTownState(e, Campaign{}, nil).bankOffers
}

func (c *secondCampaign) has(location partyPlace) bool {
	for _, candidate := range c.available {
		if candidate == location {
			return true
		}
	}
	return false
}

// destinations are the places the party can travel to: the campaign's own list,
// then each town a mod adds that has opened, in the catalogue's order, without
// the towns a mod has closed. With no other place left the closed towns stay,
// so the map is never empty and the party can always go on. Whether a town is
// open is worked out from the wins, so the list and the save never hold it.
func (c *secondCampaign) destinations() []partyPlace {
	all := c.available
	for _, e := range c.towns.addedTowns() {
		if secondMissionWon(&c.bank, e.OpensAfter) {
			all = append(slices.Clip(all), secondTown(e.ID))
		}
	}
	if !slices.ContainsFunc(all, c.closed) {
		return all
	}
	if open := slices.DeleteFunc(slices.Clone(all), c.closed); len(open) != 0 {
		return open
	}
	return all
}

// closed reports that l is a town a mod closes from the start or has closed by
// a win. A party inside keeps the town and its gates until it leaves.
func (c *secondCampaign) closed(l partyPlace) bool {
	e, ok := c.towns.entries().Town(l.id)
	return ok && l.kind == placeTown && (e.Closed || secondMissionWon(&c.bank, e.ClosesAfter))
}

// mayLeaveTown is the town's leave test.
func (c *secondCampaign) mayLeaveTown() bool {
	return c.current.kind == placeTown && c.gateOpen()
}

// leaveTown is the type-2 departure: town 1 removes its node, a later town
// keeps it, and both clear current (R2-ENGINE-144).
func (c *secondCampaign) leaveTown() bool {
	if !c.mayLeaveTown() {
		return false
	}
	c.entryTown = c.current
	if c.kept != nil && c.kept.Records != nil {
		c.kept = c.kept.clone()
		c.kept.Records.Selected = nil
	}
	if c.current.id == 1 {
		remaining := c.available[:0]
		for _, l := range c.available {
			if l != c.current {
				remaining = append(remaining, l)
			}
		}
		c.available = remaining
	}
	c.openMap(c.current)
	c.current = partyPlace{}
	return true
}

// returnFrom undoes the departure when mission n is left without completion:
// the map opens at the mission and the party stands nowhere; unless it
// restarts, it stands again on the square of the town it departed. A town of
// the game is offered again; a mod's is never in the list (destinations). It
// reports whether the party is home: false for a restart and for a mission
// entered without a departure town.
func (c *secondCampaign) returnFrom(n int, restart bool) bool {
	c.openMap(partyPlace{kind: placeMission, id: n})
	c.current = partyPlace{}
	if restart || c.entryTown.kind != placeTown {
		return false
	}
	c.current, c.room = c.entryTown, secondTownSquare
	if !c.has(c.current) && !offCatalogTown(currentSecondLocation{c.current.kind, c.current.id}) {
		c.available = append([]partyPlace{c.current}, c.available...)
	}
	return true
}

// gateOpen is town 1's gate rule: open once bank 769 is not zero
// (R2-SESSION-128); every later town's gate is open.
func (c *secondCampaign) gateOpen() bool {
	return c.current.id != 1 || c.bank[769] != 0
}

// reach makes mission n an available destination with the party in no place.
func (c *secondCampaign) reach(n int) {
	c.current = partyPlace{}
	if place := (partyPlace{kind: placeMission, id: n}); !c.has(place) {
		c.available = append(c.available, place)
	}
}

func (c *secondCampaign) canEnter(n int) bool {
	return c.current == (partyPlace{}) && c.has(partyPlace{kind: placeMission, id: n})
}

// finish admits the ordinary completion of mission n. won is the front end's
// one win predicate: the script outcome or the announced client outcome, which
// the victory command reaches through the same completion (R2-ENGINE-303).
func (c *secondCampaign) finish(n int, w *sim.World, won bool) error {
	if !secondContinues(n) || c.current != (partyPlace{kind: placeMission, id: n}) || !c.has(c.current) || w == nil || !won {
		return fmt.Errorf("campaign continuation after mission %d is unavailable", n)
	}
	if _, ok := w.ROM2ScenarioState(); !ok {
		return fmt.Errorf("campaign continuation requires a scenario bank")
	}
	return nil
}

// secondContinues names the missions whose victory the controller continues:
// every ordinary ID whose slot 896+ID lies inside the bank (R2-SESSION-052).
func secondContinues(n int) bool { return n > 0 && n < 128 }

func secondMissionWon(bank *[innBankSlots]int32, n int) bool {
	return secondContinues(n) && bank[896+n] != 0
}

// complete applies the ordinary departure to the bank w left, with the hires
// of party, entered as ids, that fell in w, and answers its output DWORD.
// mods are the missions the mods open after it.
func (c *secondCampaign) complete(w *sim.World, party []mapload.PartyMember, ids []sim.EntityID, mods ...partyPlace) int {
	bank, _ := w.ROM2ScenarioState()
	return c.depart(bank, mods, c.hireProfile().count(party, ids, w))
}

// completeBank applies the ordinary departure to the bank a won mission left,
// in which no hire fell, and answers the output DWORD: -1 unless a case body
// stores one (R2-ENGINE-145, R2-ENGINE-146, R2-ENGINE-148,
// R2-SESSION-047..050).
func (c *secondCampaign) completeBank(bank [1024]int32) int {
	return c.depart(bank, nil, nil)
}

// depart is completeBank with the count of the hires who marched and the
// exits of the mods, which stand before the case's own: with no town available
// the first record opens at once (R2-ENGINE-422), so a mod's mission plays
// before what follows.
func (c *secondCampaign) depart(bank [1024]int32, mods []partyPlace, men map[int]hireCount) int {
	if c.shop.policy == nil {
		shop := newShopState(&bankShopProfile, shopRecordRows(c.shop.nativeRecords()))
		c.shop.policy, c.shop.records = shop.policy, shop.records
	}
	n := c.current.id
	output := -1
	c.bank = bank
	restored := c.restoreAvailable()
	secondDepartureReset(&c.bank)
	c.hireProfile().endMission(c.hireState(), hiresDeparted, men)
	sim.SetScenario(&c.bank, int64(896+n), 1)
	remaining := c.available[:0]
	for _, l := range c.available {
		if l != c.current {
			remaining = append(remaining, l)
		}
	}
	c.available = remaining
	stage := int(c.bank[768])
	if n%mainMissionStride == 0 {
		stage += mainMissionStride
	}
	if restored || stage != int(c.bank[768]) {
		c.dropEndedJobs(stage)
	}
	add := func(l partyPlace) {
		if !c.has(l) {
			c.available = append(c.available, l)
		}
	}
	for _, l := range mods {
		if !secondMissionWon(&c.bank, l.id) {
			add(l)
		}
	}
	if row, ok := secondDepartureFor(n); ok {
		output = row.run(c, add)
	}
	c.shop.depart(n)
	if n%10 == 0 {
		sim.SetScenario(&c.bank, 768, c.bank[768]+10)
	}
	c.shop.stage(c.bank[768])
	c.openMap(c.current)
	c.current, c.room = partyPlace{}, secondTownSquare
	c.entryTown = partyPlace{}
	c.entryParty, c.entryBag = nil, nil
	return output
}

// dropEndedJobs takes off the map each mission whose rows all state a lifetime
// that is over at stage (DIV-6058). A job of a row without one stays
// (R2-SESSION-174).
func (c *secondCampaign) dropEndedJobs(stage int) {
	c.available = slices.DeleteFunc(c.available, func(l partyPlace) bool {
		if l.kind != placeMission {
			return false
		}
		rows := jobRows(c.offerRows(), l.id)
		return len(rows) > 0 && !slices.ContainsFunc(rows, func(r town.OfferRow) bool { return !r.Ended(stage, mainMissionStride) })
	})
}

// restoreAvailable is the departure's bank 775 branch: it clears the slot and
// replaces the list by the 43 records of R2-ENGINE-419, a mod's own missions
// kept after them. It reports whether the slot was set.
func (c *secondCampaign) restoreAvailable() bool {
	if c.bank[775] == 0 {
		return false
	}
	sim.SetScenario(&c.bank, 775, 0)
	arm := 93
	switch {
	case c.bank[776] != 0 && c.bank[781] != 0:
		arm = 95
	case c.bank[776] != 0:
		arm = 96
	case c.bank[781] != 0:
		arm = 94
	}
	own := slices.DeleteFunc(slices.Clone(c.available), func(l partyPlace) bool { return secondCatalogAt(currentSecondLocation{l.kind, l.id}) >= 0 })
	c.available = []partyPlace{secondTown(2), secondTown(3)}
	for _, l := range secondCatalog() {
		if l.Kind == placeMission && l.ID > 20 && (l.ID < 93 || l.ID > 96 || l.ID == arm) {
			c.available = append(c.available, secondMission(l.ID))
		}
	}
	c.available = append(c.available, own...)
	return true
}

func (f *FrontEnd) startSecondCampaign() error {
	class, female := defaultChargenAxes()
	choices := make([]int, chargenChoiceCount)
	choices[chargenChoiceSex] = int(boolInt32(female))
	choices[chargenChoiceClass] = int(boolInt32(class))
	choices[chargenChoiceSkill] = int(PartySkillSlot() - data.SkillBlade)
	spread := PartySpread()
	stats := make([]int, chargenStatCount)
	stats[chargenStatBody], stats[chargenStatReaction] = int(spread.Body), int(spread.Reaction)
	stats[chargenStatMind], stats[chargenStatSpirit] = int(spread.Mind), int(spread.Spirit)
	_, err := f.NewGameBegin(0)(ui.ChargenResult{Name: defaultHeroName(f.Table, class, female), Choices: choices, Stats: stats})
	return err
}

// startSecondCampaignWith drops the session and starts a new campaign at its
// first town with party; its Hall history begins as a first-game New Game's
// does.
func (f *FrontEnd) startSecondCampaignWith(party []mapload.PartyMember) {
	releaseWorldAudio(f.runtimeAudio(), f.endLive())
	f.CampaignSession.clear(f.Campaign.Value().townData(true))
	f.fame = begunFame()
	// The local Player joins here, before any map: he takes the first free
	// colour number (R2-ENGINE-773) and the New Game's counter as his raw 8
	// (R2-ENGINE-5850). The session's seed is that counter.
	f.Town.playerColor = joinedPlayerColor
	f.Town.second = newSecondCampaign()
	f.Town.second.bindRows(f.Campaign.Value().Towns)
	f.bindAudience()
	counter := f.randomService().Fresh(clockSessionSeed()).Seed
	kept := &secondTailKept{Pairs: slices.Clone(secondNewPairs), PlayerRaw: binary.LittleEndian.AppendUint64(nil, counter)}
	f.Town.second.kept = kept.held()
	f.Carried = party
}

// joinedPlayerColor is the colour number of the one Player of a new game.
const joinedPlayerColor = 1

func (t *townScreen) StartNewGame() error {
	if t.start == nil {
		return errors.New("campaign does not start in town")
	}
	return t.start()
}

// endInnTalk is the end of the inn talk o: the party gains each identity
// the edition adds at that talk's end (DIV-4186).
func (t *townScreen) endInnTalk(o innOffer) {
	t.sess.addTalkIdentities(t.in.townInstall(), o.npc, o.topic)
	t.composed.patrons = nil
}

// townSpeakers resolves a town speaker over the carried party as a mission
// does over its world.
func (t *townScreen) townSpeakers() speakerResolver {
	party := t.sess.Carried
	cast := newSpeakerCast(party, nil)
	cast.worn = func(id sim.EntityID) data.Equipment {
		if int(id) < 0 || int(id) >= len(party) {
			return data.Equipment{}
		}
		return mapload.PartyDoll(party[id], t.in.Table)
	}
	cast.layers = func(id sim.EntityID) []figureLayer {
		if int(id) < 0 || int(id) >= len(party) {
			return nil
		}
		return figureLayersFor(party[id].Positions, t.in.Table)
	}
	r := speakerResolver{units: t.in.Units, npcFaces: t.in.NPCFaces, table: t.in.Table,
		portraits: make(map[string]*image.RGBA), figurePics: make(map[figureCacheKey]*image.RGBA), cast: cast}
	r.campaignActors = map[int]mapload.PartyMember{}
	seats, _ := t.innPageSeats()
	for _, s := range seats {
		t.seatActor(r, s.word)
	}
	if t.in.Archives != nil {
		r.src = t.in.Archives.Containers
	}
	return r
}

func (t *Town) secondSavePoint() bool { return t != nil && t.second.savePoint(t.talk) }

// secondNoticePending reports whether the campaign holds an open dialogue.
func (t *Town) secondNoticePending() bool { return t != nil && t.second.noticePending(t.talk) }

func (c *secondCampaign) savePoint(talk talkCursor) bool {
	// R2-ENGINE-4878, R2-ENGINE-5022: the save page opens on the square, not in
	// the shop or the inn. What the campaign holds closes no point (owner).
	return c != nil && c.room == secondTownSquare && talk.payload == nil && talk.part == 0 && c.current.kind == placeTown
}

func (c *secondCampaign) noticePending(talk talkCursor) bool {
	return c != nil && (talk.payload != nil || talk.part != 0)
}

// secondTownText is the town text file the inn talks are sections of.
const secondTownText = mainPrefix + "text/town.txt"

// readSecondTownTalk reads the npc%dtalk%d section a TALK dispatches; a
// missing section opens a page that says "Nothing to say".
func readSecondTownTalk(install *InstallResources, key string) ([]byte, error) {
	return townTalkPayload(install, townTalkSection(key))
}
