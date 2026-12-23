package game

import (
	"errors"
	"fmt"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// firstCampaignRules is the first game's campaign service: numbered chapters
// over one town, a world map between them and the chapter record in every
// save.
type firstCampaignRules struct{ sharedCampaignRules }

func (firstCampaignRules) townAdapter(t *townScreen) townCampaignAdapter {
	return chapterTownCampaign{t}
}

func (firstCampaignRules) refusals() *refusalTable { return firstRefusals }

// recordProfile: the chapter progress states every record, and a SAVE
// writes the current chapter's offer labels. Its town save states no
// difficulty, its files state no session, and its missions are the registry's.
func (firstCampaignRules) recordProfile() campaignRecordProfile {
	return campaignRecordProfile{offerLabels: offerLabelsOfChapter}
}

// firstContinuations: a session holds no bank, and a save at a town or on a
// mission holds none of the second game's continuations.
var firstContinuations = continuationRow{town: firstForeign, mission: firstForeign}

var firstForeign = []continuationCheck{{refusal: "ROM1 save contains ROM2 continuation",
	refuses: []saveFact{factBank, factScriptState, factBankPolicy}}}

func (firstCampaignRules) continuations() *continuationRow { return &firstContinuations }

func (firstCampaignRules) undecodedSave(error) error { return nil }

func (firstCampaignRules) statesCampaign(*currentSessionData) bool { return false }

func (firstCampaignRules) keepsTownSurface(*restoreCandidate) bool { return false }

func (firstCampaignRules) keepsTownActorState() bool { return true }

func (firstCampaignRules) bankWin(*FrontEnd, bool) bool { return false }

func (firstCampaignRules) openMission(*ui.Viewer) {}

func (firstCampaignRules) chat() *chatAdapter { return &firstChat }

// chatCampaign: the first game's adapter has no campaign rule.
func (firstCampaignRules) chatCampaign(*Town) bool { return false }

func (firstCampaignRules) routeStages() []routeStage { return firstRouteStages }

func (firstCampaignRules) eventTags() eventTags { return firstEventTags }

func (firstCampaignRules) newGameLimit(p base.Profile) string {
	return fmt.Sprintf("no character generation; new game opens mission %d with the default party", p.Mission())
}

func (firstCampaignRules) headerDifficulty(word uint32) (mapload.Difficulty, error) {
	return campaignDifficulty(int64(word))
}

func (firstCampaignRules) difficultyRecord(d mapload.Difficulty) (uint32, bool) {
	return uint32(d) - 1, true
}

func (firstCampaignRules) loadsCharacterName() bool { return false }

func (firstCampaignRules) loadKeepsProgramOptions() bool { return false }

func (firstCampaignRules) carriesMissionGroups() bool { return false }

func (firstCampaignRules) ownsGame(g base.Game) error {
	if base.SameGame(g, base.GameROM1) {
		return nil
	}
	return errOtherGame
}

func (firstCampaignRules) loadCampaign(fsys *vfs.FS) (Campaign, error) { return LoadCampaign(fsys) }

// testPlayParty are the campaign's companions in the order they join: the
// three the towns grant, each at the level of the town that grants him and
// composed by the hero's class and sex, then the two the last missions hand
// over.
func (firstCampaignRules) testPlayParty() []testPlayCompanion {
	return []testPlayCompanion{{npc: 22}, {npc: 23, level: 2}, {npc: 24, level: 3}, {npc: 25}, {npc: 26}}
}

func (firstCampaignRules) censusRefusal() error {
	return errors.New("the census needs a second-game root")
}

type chapterTownCampaign struct{ t *townScreen }

func (c chapterTownCampaign) chapter() int          { return c.t.sess.Town.Chapter() }
func (chapterTownCampaign) unavailableTowns() []int { return nil }
func (chapterTownCampaign) startCampaign() error {
	return errors.New("campaign does not start in town")
}

func (c chapterTownCampaign) book() *townBook {
	if c.t.sess != nil && c.t.sess.Town != nil && c.t.sess.Town.camp.Towns != nil {
		return c.t.sess.Town.camp.Towns
	}
	return townBookOf(c.t.profile())
}
func (c chapterTownCampaign) room() string { return townRoomName(c.t.room) }
func (c chapterTownCampaign) setRoom(name string) {
	if r, ok := townRoomNames[name]; ok {
		c.t.room = r
		if c.t.sess != nil && (r == roomShop || r == roomTavern) {
			c.t.sess.Town.closeSpellBook()
		}
	}
}
func (c chapterTownCampaign) townID() int {
	if c.t.sess != nil && c.t.sess.Town != nil {
		return c.t.sess.Town.townID()
	}
	return chapterTown
}
func (c chapterTownCampaign) ready() bool   { return c.t.sess != nil && c.t.sess.Town != nil }
func (c chapterTownCampaign) present() bool { return true }
func (c chapterTownCampaign) talking() bool { return c.t.room == roomTalk }

func (c chapterTownCampaign) talkSeated() bool { return c.talking() }

// endTalk returns to the opening room; the room popup keeps its lifetime.
func (c chapterTownCampaign) endTalk() {
	c.t.room = c.t.dialogueRoom()
	c.t.mercenaryTalk = 0
	c.t.rereadTip(c.t.roomName())
}
func (c chapterTownCampaign) gateOpen() bool {
	return c.ready() && (c.t.sess.Town.gateMission() != -1 || len(c.t.sess.Town.travelTowns()) > 0)
}
func (c chapterTownCampaign) offerCount(name string) int {
	if !c.ready() {
		return -1
	}
	switch name {
	case "tavern-offers":
		return countOffering(c.t.sess.Town.Offers(TownTavern))
	case "shop-offers":
		return len(c.t.sess.Town.Offers(TownShop))
	case "school-offers":
		return len(c.t.sess.Town.Offers(TownSchool))
	case "missions":
		return len(c.t.sess.Town.Available())
	}
	return -1
}
func (c chapterTownCampaign) savePoint() bool     { return c.ready() && c.t.sess.Town.Open() }
func (chapterTownCampaign) leave()                {}
func (chapterTownCampaign) bank() *secondCampaign { return nil }

func (c chapterTownCampaign) talkRow(npc, mission int) (town.OfferRow, bool) {
	home := c.t.sess.Town
	if home == nil {
		return town.OfferRow{}, false
	}
	return home.camp.chapterRow(home.ChapterData().Mission, TownTavern, npc, mission)
}

func (c chapterTownCampaign) offerState() innState {
	if c.t.sess.Town == nil {
		return innState{}
	}
	return c.t.sess.Town.offerState()
}

// innInput is the chapter's inn input: no options, the hire offers of the
// profile's hire over the session's town.
func (c chapterTownCampaign) innInput(p innProfile) (options, hires []innOffer) {
	if c.t.sess.Town == nil {
		return nil, nil
	}
	return nil, innOffers(nil, innState{hire: p.hire, home: c.t.sess.Town, table: c.t.in.Table})
}

// townShop is the session's town-arrival shop, none while the session holds
// none.
func (c chapterTownCampaign) townShop() *Shop {
	if c.t.sess == nil || c.t.sess.Shop == nil {
		return nil
	}
	return c.t.sess.Shop
}

func (c chapterTownCampaign) stageState() innState { return c.t.sess.Town.stageState() }

func (firstCampaignRules) shortcutLayout() ui.ShortcutLayout { return ui.FirstShortcutLayout }

func (firstCampaignRules) cellCodec(*mapload.Table) *cellCodec { return nil }
