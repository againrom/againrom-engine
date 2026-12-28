package game

import (
	"fmt"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/town"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// firstCampaignRow is the first game's campaign: numbered chapters over one
// town, a world map between them and the chapter record in every save. The
// chapter progress states every record, and a SAVE writes the current
// chapter's offer labels. Its town save states no difficulty, its files state
// no session, and its missions are the registry's.
func firstCampaignRow() *campaignService {
	return &campaignService{
		game:              base.GameROM1,
		refusals:          firstRefusals,
		record:            campaignRecordProfile{offerLabels: offerLabelsOfChapter},
		continuations:     &firstContinuations,
		headerDifficulty:  func(word uint32) (mapload.Difficulty, error) { return campaignDifficulty(int64(word)) },
		recordsDifficulty: true,
		shortcutLayout:    ui.FirstShortcutLayout,
		townAdapter:       func(t *townScreen) townCampaignAdapter { return chapterTownCampaign{t} },
		chat:              &firstChat,
		routeStages:       firstRouteStages,
		eventTags:         firstEventTags,
		loadCampaign:      func(fsys *vfs.FS) (Campaign, error) { return LoadCampaign(fsys) },
		// The campaign's companions in the order they join: the three the
		// towns grant, each at the level of the town that grants him and
		// composed by the hero's class and sex, then the two the last
		// missions hand over.
		testPlayParty: []testPlayCompanion{{npc: 22}, {npc: 23, level: 2}, {npc: 24, level: 3}, {npc: 25}, {npc: 26}},
		newGameLimit: func(p base.Profile) string {
			return fmt.Sprintf("no character generation; new game opens mission %d with the default party", p.Mission())
		},
	}
}

// firstContinuations: a session holds no bank, and a save at a town or on a
// mission holds none of the second game's continuations.
var firstContinuations = continuationRow{town: firstForeign, mission: firstForeign}

var firstForeign = []continuationCheck{{refusal: "ROM1 save contains ROM2 continuation",
	refuses: []saveFact{factBank, factScriptState, factBankPolicy}}}

type chapterTownCampaign struct{ t *townScreen }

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
		if c.t.sess != nil && r == roomTavern {
			c.t.sess.Town.enterTavern(c.t.sess.Carried)
			// The hired men take new ids when the party leaves.
			c.t.hiresPending = c.t.hiresPending || slices.ContainsFunc(c.t.sess.Carried, mapload.PartyMember.Hired)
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
func (c chapterTownCampaign) savePoint() bool     { return c.ready() && c.t.sess.Town.Open() }
func (chapterTownCampaign) bank() *secondCampaign { return nil }

func (c chapterTownCampaign) talkRow(word innOffer) (town.OfferRow, bool) {
	home := c.t.sess.Town
	if home == nil {
		return town.OfferRow{}, false
	}
	if word.live != nil {
		return *word.live, true
	}
	return home.chapterRow(home.ChapterData().Mission, TownTavern, word.npc, word.topic)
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
