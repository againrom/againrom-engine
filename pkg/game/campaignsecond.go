package game

import (
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// secondCampaignRow is the second game's campaign: a scenario bank that names
// the towns and missions the party may travel to, its save points and the
// script's message queue. The bank states the record of a session that holds
// the destinations campaign; its town record carries its own home word, and a
// SAVE writes the offer labels as LOAD stated them. Its town save states the
// difficulty, its files hold a session in the campaign tail, and its missions
// are the maps the install holds. Its npc.reg holds no npc record
// (R2-ENGINE-247), so it names no companion for a test play.
func secondCampaignRow() *campaignService {
	return &campaignService{
		game:     base.GameROM2,
		refusals: secondRefusals,
		record: campaignRecordProfile{stated: secondStatedRecord,
			statedHome:     [campaignRecordKinds]campaignHome{townRecord: homeTown},
			offerLabels:    offerLabelsAsLoaded,
			townDifficulty: true,
			fileSession:    secondTailSession,
			heldMapsWhile:  secondContinues},
		continuations: &secondContinuations,
		undecodedSave: "ROM2 LOAD requires an authored current SAV",
		headerDifficulty: func(word uint32) (mapload.Difficulty, error) {
			if level := int32(word); level >= 1 && level <= 3 {
				return mapload.Difficulty(level), nil
			}
			return mapload.DifficultyNormal, nil
		},
		shortcutLayout:          ui.SecondShortcutLayout,
		shortcutCells:           true,
		loadsCharacterName:      true,
		loadKeepsProgramOptions: true,
		carriesMissionGroups:    true,
		departureMovie:          true,
		townAdapter:             func(t *townScreen) townCampaignAdapter { return destinationTownCampaign{t} },
		chat:                    &secondChat,
		routeStages:             secondRouteStages,
		eventTags:               secondEventTags,
		// The second game states no scenario registry.
		loadCampaign: func(*vfs.FS) (Campaign, error) { return Campaign{}, nil },
		newGameLimit: func(base.Profile) string {
			return "native character selection is unavailable; new game opens the initial campaign town with the default hero"
		},
	}
}

// secondTailSession is the session of a second-game file's campaign tail.
func secondTailSession(sf *sav.File) (*currentSessionData, error) {
	session, err := secondFileSession(sf)
	if err != nil {
		return nil, err
	}
	session.Game = base.GameROM2
	return session, nil
}

func secondStatedRecord(s Snapshot) (sav.CampaignProjection, bool) {
	if s.second == nil {
		return sav.CampaignProjection{}, false
	}
	return sav.CampaignProjection{Main: sav.CampaignRecord{Mission: uint32(s.Mission)}, SelectedMission: uint32(s.Mission), AutoGetMission: ^uint32(0)}, true
}

// secondContinuations: a session holds the bank. A town save holds the bank
// in a quiet town, its party with each member's city records and no mission
// state; a mission save holds the bank in the header's mission with its
// world, script state, bank policy and fog.
var secondContinuations = continuationRow{bank: true,
	town: []continuationCheck{
		{refusal: "ROM2 city difficulty disagrees with its header", requires: []saveFact{factCityDifficulty}},
		{refusal: "ROM2 save lacks its current town continuation",
			requires: []saveFact{factTownBank, factParty},
			refuses:  []saveFact{factWorld, factProgram, factPolicy, factFog, factMissionRecords}},
		{refusal: "ROM2 town lacks complete current city party", requires: []saveFact{factCityParty}},
	},
	mission: []continuationCheck{{refusal: "ROM2 save lacks its current mission continuation",
		requires: []saveFact{factSaveMission, factWorld, factMissionBank, factScriptState, factBankPolicy, factFog}}},
}

type destinationTownCampaign struct{ t *townScreen }

// townShop is the campaign, whose one shop stocks the party's town.
func (c destinationTownCampaign) townShop() *Shop {
	if c.t.sess == nil {
		return nil
	}
	if s := c.bank(); s != nil {
		return &s.shop
	}
	return nil
}

func (c destinationTownCampaign) stageState() innState {
	if s := c.bank(); s != nil {
		return s.offerState()
	}
	return innState{}
}

// innInput is the campaign's inn input: the inn's options and its hire
// options, which the options already carry.
func (c destinationTownCampaign) innInput(innProfile) (options, hires []innOffer) {
	s := c.bank()
	if s == nil {
		return nil, nil
	}
	options = s.pageOptions()
	if s.offers != nil {
		if c.t.composed != nil && s.staleInnSeats(options) {
			c.t.composed.seat = -1
		}
		s.innShown = options
	}
	return options, s.hires()
}

func (c destinationTownCampaign) bank() *secondCampaign {
	if c.t.sess == nil || c.t.sess.Town == nil {
		return nil
	}
	s := c.t.sess.Town.second
	if s != nil {
		// The rows bind once and share the bank; the Town keeps its own
		// row, so its ID stays the chapter town's.
		tw := c.t.sess.Town
		if b := c.book(); b != nil && tw.bankOffers != s {
			tw.resetTownStates(b.catalog.Towns, s)
		}
		if tw.bankOffers != nil {
			s = tw.bankOffers
		}
		b := c.book()
		s.bindRows(b)
		s.globals = *b.globalsOver(tw.globals)
		s.campaign = c.t.sess
	}
	return s
}

// secondBook is the second game's shipped book: the book of a screen with
// no install, and the default of the campaign's inn rows.
func secondBook() *townBook { return townBooks["rom2"] }

// secondWorldMap is the description of the second game's world map.
func secondWorldMap() *WorldMapDescription { return worldMapDescriptions["rom2"] }

// secondCatalog is the second game's catalogue in rebuild order
// (R2-ENGINE-418), the records its global map draws.
func secondCatalog() []WorldMapCatalogRecord { return secondWorldMap().Catalog }

// book is the mods' layered book when a layer applies, the profile's
// shipped book otherwise.
func (c destinationTownCampaign) book() *townBook {
	if c.t.in == nil || c.t.in.Archives == nil {
		return secondBook()
	}
	if layered := c.t.in.Campaign.Value().Towns; layered != nil && townBookOf(c.t.profile()) != nil &&
		layered.catalog.Catalog == townBookOf(c.t.profile()).catalog.Catalog {
		return layered
	}
	return townBookOf(c.t.profile())
}
func (c destinationTownCampaign) room() string {
	if s := c.bank(); s != nil {
		for name, r := range secondTownRooms {
			if s.room == r {
				return name
			}
		}
	}
	return ""
}
func (c destinationTownCampaign) setRoom(name string) {
	if s := c.bank(); s != nil {
		if r, ok := secondTownRooms[name]; ok {
			s.room = r
			// The page copies its options at each entry (R2-ENGINE-5838).
			s.innBits, s.innPage, s.innShown, s.innTaken = nil, nil, nil, nil
			if c.t.sess != nil && (r == secondTownShop || r == secondTownInn) {
				c.t.sess.Town.closeSpellBook()
			}
		}
	}
}
func (c destinationTownCampaign) townID() int {
	if s := c.bank(); s != nil && s.current.kind == placeTown {
		return s.current.id
	}
	return 0
}
func (c destinationTownCampaign) ready() bool { return c.bank() != nil }
func (c destinationTownCampaign) talking() bool {
	s := c.bank()
	return s != nil && c.t.talkPage().payload != nil
}

func (c destinationTownCampaign) talkSeated() bool { return c.bank() != nil }

func (c destinationTownCampaign) talkRow(word innOffer) (town.OfferRow, bool) {
	s := c.bank()
	if s == nil {
		return town.OfferRow{}, false
	}
	rows := s.offerRows()
	i := slices.IndexFunc(rows, func(r town.OfferRow) bool { return r.Place == "" && r.NPC == word.npc && r.Topic == word.topic })
	if i < 0 {
		return town.OfferRow{}, false
	}
	return rows[i], true
}

func (c destinationTownCampaign) endTalk() {
	s := c.bank()
	if s == nil {
		return
	}
	c.t.talkPage().close()
	if o := s.talking; o != nil {
		s.talking = nil
		c.t.endInnTalk(*o)
	}
}
func (c destinationTownCampaign) gateOpen() bool {
	return c.bank() != nil && c.bank().gateOpen()
}
func (c destinationTownCampaign) savePoint() bool {
	return c.bank() != nil && c.t.sess.Town.secondSavePoint()
}

// SecondCampaignState is what a witness reads of the second campaign: the
// current place, the town room, the destinations and the hero's bag codes.
type SecondCampaignState struct {
	Kind, ID, Room int
	Available      [][2]int
	Bag            []uint16
}

// SecondState answers the second campaign's state, false outside one.
func (t *Town) SecondState() (SecondCampaignState, bool) {
	if t == nil || t.second == nil {
		return SecondCampaignState{}, false
	}
	c := t.second
	out := SecondCampaignState{Kind: c.current.kind, ID: c.current.id, Room: int(c.room)}
	for _, l := range c.destinations() {
		out.Available = append(out.Available, [2]int{l.kind, l.id})
	}
	if len(c.party) != 0 {
		for _, it := range c.party[0].CarriedItems {
			out.Bag = append(out.Bag, it.Code)
		}
	}
	return out, true
}

// holdsDestinations reports that the town holds the destinations campaign: a
// mission opened from it runs in campaign mode (R2-ENGINE-296).
func (t *Town) holdsDestinations() bool { return t != nil && t.second != nil }

// campaignStage is the bank's stage, zero on a town without a bank.
func (t *Town) campaignStage() int32 {
	if t == nil || t.second == nil {
		return 0
	}
	return t.second.bank[768]
}

// pageCampaign is what a page of the town shows of the campaign: its stage,
// which the first game counts by its main missions, and the missions the party
// can go to now.
func (t *Town) pageCampaign() (stage int32, next []int32) {
	if t == nil {
		return 0, nil
	}
	if t.second == nil {
		for _, n := range t.Available() {
			next = append(next, int32(n))
		}
		return int32(t.currentMain()), next
	}
	for _, at := range t.second.available {
		if at.kind == placeMission {
			next = append(next, int32(at.id))
		}
	}
	slices.Sort(next)
	return t.campaignStage(), next
}
