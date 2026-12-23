package game

import (
	"fmt"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// secondCampaignRules is the second game's campaign service: a scenario bank
// that names the towns and missions the party may travel to, its save
// points and the script's message queue. A session that
// holds no second-campaign state yet keeps the first game's behaviour, which
// the embedded rules give.
type secondCampaignRules struct{ firstCampaignRules }

func (secondCampaignRules) townAdapter(t *townScreen) townCampaignAdapter {
	return destinationTownCampaign{t}
}

func (secondCampaignRules) refusals() *refusalTable { return secondRefusals }

// recordProfile: the bank states the record of a session that holds the
// destinations campaign; its town record carries its own home word, and a
// SAVE writes the offer labels as LOAD stated them. Its town save states the
// difficulty, its files hold a session in the campaign tail, and its missions
// are the maps the install holds.

func (secondCampaignRules) recordProfile() campaignRecordProfile {
	return campaignRecordProfile{stated: secondStatedRecord,
		statedHome:     [campaignRecordKinds]campaignHome{townRecord: homeTown},
		offerLabels:    offerLabelsAsLoaded,
		townDifficulty: true,
		fileSession:    secondTailSession,
		heldMapsWhile:  secondContinues}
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

func (secondCampaignRules) continuations() *continuationRow { return &secondContinuations }

func (secondCampaignRules) undecodedSave(err error) error {
	return fmt.Errorf("ROM2 LOAD requires an authored current SAV: %w", err)
}

func (secondCampaignRules) statesCampaign(s *currentSessionData) bool {
	return s != nil && s.Second != nil
}

func (secondCampaignRules) keepsTownSurface(c *restoreCandidate) bool {
	return c.town != nil && c.town.second != nil
}

func (secondCampaignRules) keepsTownActorState() bool { return false }

// bankWin holds only for a win through the seam on a town the bank stands for.
func (secondCampaignRules) bankWin(f *FrontEnd, seam bool) bool {
	return seam && f.Town != nil && f.Town.second != nil
}

// openMission leaves the completion movie unset: the departure output
// selects it at acknowledgement.
func (secondCampaignRules) openMission(v *ui.Viewer) { v.SetCompletionCutscene("") }

func (secondCampaignRules) chat() *chatAdapter { return &secondChat }

// chatCampaign: a mission opened while the town holds the destinations
// campaign runs in campaign mode (R2-ENGINE-296).
func (secondCampaignRules) chatCampaign(town *Town) bool { return town != nil && town.second != nil }

func (secondCampaignRules) routeStages() []routeStage { return secondRouteStages }

func (secondCampaignRules) eventTags() eventTags { return secondEventTags }

func (secondCampaignRules) newGameLimit(base.Profile) string {
	return "native character selection is unavailable; new game opens the initial campaign town with the default hero"
}

func (secondCampaignRules) headerDifficulty(word uint32) (mapload.Difficulty, error) {
	if level := int32(word); level >= 1 && level <= 3 {
		return mapload.Difficulty(level), nil
	}
	return mapload.DifficultyNormal, nil
}

func (secondCampaignRules) difficultyRecord(mapload.Difficulty) (uint32, bool) { return 0, false }

func (secondCampaignRules) loadsCharacterName() bool { return true }

func (secondCampaignRules) loadKeepsProgramOptions() bool { return true }

func (secondCampaignRules) carriesMissionGroups() bool { return true }

func (secondCampaignRules) ownsGame(g base.Game) error {
	if base.SameGame(g, base.GameROM2) {
		return nil
	}
	return errOtherGame
}

func (secondCampaignRules) censusRefusal() error { return nil }

// testPlayParty: the second game's npc.reg holds no npc record (R2-ENGINE-247),
// so its party window offers the hero alone.
func (secondCampaignRules) testPlayParty() []testPlayCompanion { return nil }

// loadCampaign: the second game states no scenario registry.
func (secondCampaignRules) loadCampaign(*vfs.FS) (Campaign, error) { return Campaign{}, nil }

type destinationTownCampaign struct{ t *townScreen }

func (destinationTownCampaign) chapter() int { return 0 }
func (c destinationTownCampaign) unavailableTowns() []int {
	s := c.bank()
	if s == nil {
		return nil
	}
	var ids []int
	for id := 2; id <= 3; id++ {
		if p := (partyPlace{kind: placeTown, id: id}); s.current == p || s.has(p) {
			ids = append(ids, id)
		}
	}
	return ids
}
func (c destinationTownCampaign) startCampaign() error {
	if err := installText(c.t.in.Archives.Containers, townTextSource.at(), TextCode{}).err(); err != nil {
		return fmt.Errorf("initial campaign town: %w", err)
	}
	return c.t.start()
}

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
	return s.pageOptions(), s.hires()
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
		// The campaign binds the rows of a layered book; the shipped
		// book's are its default.
		s.offers = nil
		b := c.book()
		if b != nil && b.catalog != secondBook().catalog {
			s.offers = b.offerRows()
		}
		s.globals = *b.globalsOver(tw.globals)
	}
	return s
}

// secondBook is the second game's shipped book: the book of a screen with
// no install, and the default of the campaign's inn rows.
func secondBook() *townBook { return townBooks["rom2"] }

// secondCatalog is the second game's catalogue in rebuild order
// (R2-ENGINE-418), the records its global map draws.
func secondCatalog() []WorldMapCatalogRecord {
	return worldMapDescriptions["rom2"].Catalog
}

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
func (c destinationTownCampaign) ready() bool   { return c.bank() != nil }
func (c destinationTownCampaign) present() bool { return c.townID() != 0 }
func (c destinationTownCampaign) talking() bool {
	s := c.bank()
	return s != nil && c.t.talkPage().payload != nil
}

func (c destinationTownCampaign) talkSeated() bool { return c.bank() != nil }

func (c destinationTownCampaign) talkRow(npc, mission int) (town.OfferRow, bool) {
	s := c.bank()
	if s == nil {
		return town.OfferRow{}, false
	}
	rows := s.offerRows()
	i := slices.IndexFunc(rows, func(r town.OfferRow) bool { return r.Place == "" && r.NPC == npc && r.Topic == mission })
	if i < 0 {
		return town.OfferRow{}, false
	}
	return rows[i], true
}

func (c destinationTownCampaign) offerState() innState {
	if s := c.bank(); s != nil {
		return s.offerState()
	}
	return innState{}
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
func (destinationTownCampaign) offerCount(string) int { return -1 }
func (c destinationTownCampaign) savePoint() bool {
	return c.bank() != nil && c.t.sess.Town.secondSavePoint()
}
func (c destinationTownCampaign) leave() {
	if s := c.bank(); s != nil {
		if c.t.leaving != nil && s.mayLeaveTown() && c.savePoint() {
			c.t.leaving()
		}
		if s.leaveTown() {
			in := c.t.in.townInstall()
			c.t.sess.partyItems(in.table).keepEntry()
			c.t.sess.leftLocation(in, false)
		}
		s.room = secondTownSquare
	}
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
	for _, l := range c.available {
		out.Available = append(out.Available, [2]int{l.kind, l.id})
	}
	if len(c.party) != 0 {
		for _, it := range c.party[0].CarriedItems {
			out.Bag = append(out.Bag, it.Code)
		}
	}
	return out, true
}

// campaignStage is the bank's stage, zero on a town without a bank.
func (t *Town) campaignStage() int32 {
	if t == nil || t.second == nil {
		return 0
	}
	return t.second.bank[768]
}

func (secondCampaignRules) shortcutLayout() ui.ShortcutLayout { return ui.SecondShortcutLayout }

func (secondCampaignRules) cellCodec(t *mapload.Table) *cellCodec { return cellCodecOf(t) }
