package game

import "againrom/pkg/town"

type townCampaignAdapter interface {
	book() *townBook
	room() string
	setRoom(string)
	townID() int
	ready() bool
	talking() bool
	// talkSeated reports whether the campaign has a talk to turn, so that
	// the town's one talk cursor is offered; endTalk is what the talk's end
	// does to the campaign.
	talkSeated() bool
	endTalk()
	// gateOpen reports whether the town's gate opens: a mission to play or
	// a town to travel to.
	gateOpen() bool
	savePoint() bool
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
	talkRow(word innOffer) (town.OfferRow, bool)
	// townShop is the shop the town's Sleep restocks; nil is none.
	townShop() *Shop
	// stageState is what the campaign's offer rows are admitted over now, and
	// a row's conditions tested on.
	stageState() innState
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

// inTown reports that the party stands in a town.
func (t *townScreen) inTown() bool { return t.campaignTown().townID() != 0 }

// leaveTown takes the party out through the gate. A destinations campaign
// leaves the location for its map; a chapter's party belongs to its town until
// a mission or a travel begins.
func (t *townScreen) leaveTown() {
	s := t.state()
	if s == nil {
		return
	}
	if t.leaving != nil && s.mayLeaveTown() && t.campaignTown().savePoint() {
		t.leaving()
	}
	if s.leaveTown() {
		if t.sess.Town != nil {
			t.sess.Town.shownHero = t.takePickerID(t.sess.Carried)
		}
		in := t.in.townInstall()
		t.sess.partyItems(in.table).keepEntry()
		t.sess.leftLocation(in, false)
	}
	s.room = secondTownSquare
}
