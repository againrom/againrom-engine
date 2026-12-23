package game

import "againrom/pkg/town"

type townCampaignAdapter interface {
	book() *townBook
	room() string
	setRoom(string)
	townID() int
	ready() bool
	present() bool
	talking() bool
	// talkSeated reports whether the campaign has a talk to turn, so that
	// the town's one talk cursor is offered; endTalk is what the talk's end
	// does to the campaign.
	talkSeated() bool
	endTalk()
	// gateOpen reports whether the town's gate opens: a mission to play or
	// a town to travel to.
	gateOpen() bool
	// offerCount is the count a square hint row names; -1 where the
	// campaign keeps none.
	offerCount(string) int
	savePoint() bool
	leave()
	bank() *secondCampaign
	// innInput is what the inn page seats under profile p: the campaign's
	// inn options and hire offers.
	innInput(p innProfile) (options, hires []innOffer)
	// giverRows are the talk rows the town's offer list admits at the
	// current stage, wins left out, that reportGiverOf picks a report
	// giver from (DIV-5799).
	giverRows() []giverRow
	// talkRow is the talk row behind a seat's talk of NPC record npc about
	// mission, the second game's topic; none answers false.
	talkRow(npc, mission int) (town.OfferRow, bool)
	// offerState is the campaign state a row's conditions are tested on.
	offerState() innState
	// townShop is the shop the town's Sleep restocks; nil is none.
	townShop() *Shop
	// stageState is what the campaign's offer rows are admitted over now.
	stageState() innState
	chapter() int
	unavailableTowns() []int
	startCampaign() error
}

func (t *townScreen) campaignTown() townCampaignAdapter {
	if t.adapter == nil {
		t.adapter = chapterTownCampaign{t}
	}
	return t.adapter
}

func (t *townScreen) hostRules() town.HostSpec {
	if d := t.townDescription(); d != nil && d.Host != nil {
		return *d.Host
	}
	if t.defaults != nil && t.defaults.Host != nil {
		return *t.defaults.Host
	}
	return *ROM1TownDescription().Host
}

// talkPage is the town's one talk cursor, held by the session's town; nil
// where the screen has no town.
func (t *townScreen) talkPage() *talkCursor {
	if t.sess == nil || t.sess.Town == nil {
		return nil
	}
	return &t.sess.Town.talk
}

func (t *townScreen) roomName() string { return t.campaignTown().room() }
func (t *townScreen) displayRoom() string {
	if t.roomName() == "talk" {
		return townRoomName(t.dialogueRoom())
	}
	return t.roomName()
}
func (t *townScreen) state() *secondCampaign { return t.campaignTown().bank() }
