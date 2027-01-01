package game

import (
	"fmt"
	"os"

	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The operations below are the campaign half of a game's lifecycle. Each is a
// method of CampaignSession or a function of plain values, so none needs an
// install, a screen or a sound device: starting a campaign, admitting a
// mission, adopting a prepared candidate and activating a live map are decided
// on the session's own state. FrontEnd keeps the transitions that span
// systems and calls these by name.

// newCampaignCandidate is the complete state of a campaign that has just been
// started: a fresh town over the install's campaign, the difficulty the
// player chose, a private copy of the unit bundle, and fame that has begun.
// It reads no session and writes none, so a refused start leaves the running
// campaign untouched.
func newCampaignCandidate(campaign Campaign, units *terrain.UnitSet, level int64) (*restoreCandidate, error) {
	difficulty, err := campaignDifficulty(level)
	if err != nil {
		return nil, err
	}
	return &restoreCandidate{
		town:       NewTown(campaign),
		difficulty: difficulty,
		units:      cloneCandidateUnits(units),
		fame:       begunFame(),
	}, nil
}

// admitMission decides whether mission n may be entered over town and names
// the map it loads. resuming is true for a load, which carries its own
// mission number and is not held to the restored main progress. The order of
// the refusals is the entry's order: difficulty, progress, mission number.
func admitMission(rules *campaignService, town *Town, n int, resuming bool, level mapload.Difficulty) (address string, difficulty mapload.Difficulty, err error) {
	difficulty, err = campaignDifficulty(int64(level))
	if err != nil {
		return "", 0, err
	}
	if !resuming && !rules.canEnter(town, n) {
		return "", 0, fmt.Errorf("mission %d is not an available campaign destination", n)
	}
	if !resuming && !town.canOpenMission(n) {
		return "", 0, fmt.Errorf("mission %d is below restored main progress %d", n, town.Chapter())
	}
	address, ok := MissionMap(n)
	if !ok {
		return "", 0, fmt.Errorf("mission %d: not a campaign mission number", n)
	}
	return address, difficulty, nil
}

// clear drops everything the previous game left in the session, so the next
// game starts exactly as the first one did. The town is rebuilt over the
// install's campaign rather than zeroed.
func (s *CampaignSession) clear(campaign Campaign) {
	s.detachProjectileCounter()
	s.detachFameObserver()
	s.fame = SnapshotFame{}
	s.quickSpells = ui.ShortcutSlots{}
	s.Carried = nil
	s.Difficulty = 0 // Normal, as on a zero-value FrontEnd.
	s.Offered = 0
	s.Town = NewTown(campaign)
	s.originalCity = nil
	s.live, s.liveMission, s.liveParty = nil, 0, nil
	s.Shop = nil
}

// adopt commits a fully prepared candidate as the session's game. It is the
// one write of the campaign state a start or a load makes; every fallible step
// happened before it.
func (s *CampaignSession) adopt(c *restoreCandidate) {
	s.detachFameObserver()
	s.fame = cloneFame(c.fame)
	s.quickSpells = c.quickSpells
	s.Difficulty = c.difficulty
	s.Shop = nil
	s.Town = c.town
	s.bindAudience()
	s.Carried = c.carried
	s.partyItems(nil).dropEntry()
	s.Offered = c.offered
	// Only a fully validated candidate may supply provenance. Old native and
	// mission candidates supply nil, never the previous session's document.
	s.originalCity = c.originalCity
	if s.Town != nil {
		s.Town.guest = c.guest
	}
}

// endLive forgets the live map and returns it, so the caller can release what
// the map held. The session keeps no reference to a map that was ended.
func (s *CampaignSession) endLive() *mapWorld {
	s.detachProjectileCounter()
	outgoing := s.live
	s.live, s.liveMission, s.liveParty = nil, 0, nil
	return outgoing
}

// activateLive makes mw the live map of mission n and returns the map it
// replaced, or nil when there was none or mw was already live. Fame is bound to the new world, the town learns which
// mission is under way, and the quick-spell bindings the mission was opened
// with are recorded on it.
//
// party is the mission's own slice and not a copy: the running mission writes
// through it and a save must read what it holds now.
func (s *CampaignSession) activateLive(rules *campaignService, mw *mapWorld, id missionIdentity, party []mapload.PartyMember) (outgoing *mapWorld) {
	n := id.played
	outgoing = s.live
	s.detachProjectileCounter()
	mapload.NameParty(party)
	s.bindFameObserver(mw)
	// A guest's mission is no mission of the waiting town's campaign.
	if !id.guest {
		s.Town.activateMission(n)
	}
	s.live, s.liveMission, s.liveParty = mw, n, party
	if mw != nil {
		mw.projectileCounter.track(mw.world, mw.files())
	}
	rules.enterMission(s.Town, n)
	s.Town.joinCityGroups(s.Carried)
	if mw != nil && mw.mission != nil {
		s.rememberEntryShortcuts(mw.mission)
	}
	if outgoing == mw {
		return nil
	}
	return outgoing
}

// localSlot is the open map screen's local player slot, or the single-player
// slot with no live map.
func (s *CampaignSession) localSlot() uint32 {
	if s != nil && s.live != nil && s.live.localSlot != 0 {
		return s.live.localSlot
	}
	return sim.SelfSlot
}

// nextParty is the party the next mission opened by number starts with: the
// one carried out of the last won mission, or the default the caller derives.
func (s *CampaignSession) nextParty(fallback func() []mapload.PartyMember) []mapload.PartyMember {
	if len(s.Carried) > 0 {
		return s.Carried
	}
	return fallback()
}

// townArrival is how a win reaches the town screen, supplied by the caller
// because opening the town spans the shop, the screen and the party: arrive
// is the economic arrival that stocks the merchant, and welcome grants the
// companions a chapter's town hands out. guest, when set, starts the mod
// mission that plays after won mission n before the town: it answers the
// mission to open, or zero and why it could not start. between, when set, tells
// the scripts of the win once it is recorded and before what follows begins:
// next is the mission that opens now, 0 for none; town is that the party goes
// on to its town, where guest may start.
type townArrival struct {
	carried bool
	arrive  func()
	welcome func(chapter int)
	guest   func(n int) (next int, refused string)
	between func(next int, town bool)
}

// recordWin is what winning mission n does to the campaign: the town's record
// of the win and its payment, fame, and the answer to what follows. It returns
// a positive mission number to open now, or zero beside the sentence the map
// list or the town states. The party and the purse have already been carried
// home by the caller.
func (s *CampaignSession) recordWin(campaign Campaign, n int, party []mapload.PartyMember,
	w *sim.World, ids []sim.EntityID, roster map[sim.EntityID]mapload.PartyMember,
	arrival townArrival) (next int, message string) {
	tell := func(next int, town bool) {
		if arrival.between == nil {
			return
		}
		if _, opens := MissionMap(next); !opens {
			next = 0
		}
		arrival.between(next, town)
	}
	// SAV-1329: a loaded AutoGetMission other than -1 and not above the
	// current main mission sends the party to that main mission's map object.
	// Nothing is completed or paid and the town is not reached (DIV-3799).
	// The campaign's ending is checked first (SAV-1336), by the won mission's
	// declared LastMission rather than the carried word (DIV-3800).
	if opens, ok := s.Town.missionEndTravel(n, campaign.TerminalMission(n, s.Town.campaignStage())); ok {
		s.Offered = 0
		tell(opens, false)
		main := s.Town.currentMain()
		if _, addressable := MissionMap(opens); addressable {
			return opens, fmt.Sprintf("mission %d won - the party goes back to mission %d's map point; mission %d opens again", campaign.shown(n), main, opens)
		}
		return 0, fmt.Sprintf("mission %d won - the party goes back to mission %d's map point and this tree can open no such mission: choose a row", campaign.shown(n), main)
	}
	// THE TOWN'S RECORD OF THE WIN, WRITTEN BESIDE THE PARTY AND FOR ITS
	// REASON: before anything else is decided, because a campaign this tree
	// could not read still finished this mission and still owes its payment.
	// Won() is idempotent and pays once, so no path below can double it.
	//
	// It does NOT open the town.
	payment := s.Town.campaignPayment(n)
	a := campaign.after(n, s.Town.currentMain(), s.Town.restoredCampaign())
	firstCompletion := !s.Town.Done(n)
	restoredSide, restoredAccepted := s.Town.Won(n)
	if firstCompletion && s.Town.Done(n) {
		s.completeFame(campaign, n, party, w, ids, roster)
	}
	transitionReward := campaign.TransitionRewards[n]
	completed := func(rest string) string {
		prefix := fmt.Sprintf("mission %d won", campaign.shown(n))
		if payment > 0 {
			prefix += fmt.Sprintf(" - scenario payment +%d gold", payment)
		}
		if transitionReward > 0 {
			prefix += fmt.Sprintf(" - campaign-transition reward +%d gold", transitionReward)
		}
		return prefix + " - " + rest
	}
	if s.Town.restoredCampaign() {
		if !restoredAccepted {
			tell(0, false)
			s.Offered = s.Town.selectedMission()
			return 0, fmt.Sprintf("mission %d is below restored main progress %d", n, s.Town.Chapter())
		}
		if restoredSide && !a.follow {
			s.Offered = s.Town.selectedMission()
			if s.Town.Open() {
				tell(0, false)
				if s.Town.progress != nil {
					s.Town.progress.firstMapPoint = true
				}
				arrival.arrive()
				return 0, completed(fmt.Sprintf("your party carries over; restored main mission %d remains current", s.Town.Chapter()))
			}
			tell(s.Offered, false)
			if _, addressable := MissionMap(s.Offered); addressable {
				return s.Offered, completed(fmt.Sprintf("your party carries over; restored main mission %d follows and opens now", s.Offered))
			}
			return 0, completed(fmt.Sprintf("your party carries over; restored main mission %d remains available", s.Offered))
		}
	}

	if v := a.successor; a.declared {
		tell(v, false)
		if _, addressable := MissionMap(v); addressable {
			s.Offered = 0
			return v, completed(fmt.Sprintf("your party carries over; mission %d follows and opens now", campaign.shown(v)))
		}
		s.Offered = 0
		return 0, completed(fmt.Sprintf("your party carries over; the campaign declares mission %d follows and this tree can open no such mission: choose a row", campaign.shown(v)))
	}

	offer, ok := a.offer, a.offered
	if a.town {
		offer, ok = Offer{Mission: s.Town.currentMain(), Town: true}, true
	}
	tell(0, ok && offer.Town)
	if !ok {
		s.Offered = 0
		if len(campaign.Main) == 0 {
			return 0, completed("your party carries over; this install declares no campaign, so nothing names what follows")
		}
		return 0, completed("your party carries over; it is the last mission the campaign declares")
	}
	s.Offered = offer.Mission
	if offer.Town {
		// THE TOWN IS OPENED HERE AND NOWHERE ELSE. This is the campaign's own
		// boundary, already computed by NextMission, and the sentence it used to
		// carry — that the town is not built — is what this story replaces
		// with a screen. Arrive() latches, so a second town chapter reached later
		// is the same open town.
		if s.Town.progress != nil {
			s.Town.progress.firstMapPoint = true
		}
		skipped := ""
		if arrival.guest != nil {
			next, refused := arrival.guest(n)
			if next > 0 {
				s.Offered = 0
				return next, completed(fmt.Sprintf("the party waits; guest mission %d opens now", campaign.shown(next)))
			}
			if refused != "" {
				fmt.Fprintf(os.Stderr, "mission %d won: the guest mission did not start: %s\n", campaign.shown(n), refused)
				skipped = " (the guest mission did not start: " + refused + ")"
			}
		}
		s.enterTown(arrival, offer.Mission)
		return 0, completed("your party carries over; the town takes it from here" + skipped)
	}
	return 0, completed(fmt.Sprintf("your party carries over; mission %d follows: choose its row", offer.Mission))
}

// enterTown is the party's arrival in the town of chapter after a win: the
// offer, the economic arrival and the companions the chapter's town grants.
// A won mod mission the main party played arrives here as the win before it
// would have.
func (s *CampaignSession) enterTown(arrival townArrival, chapter int) {
	s.Offered = chapter
	if s.Town.progress != nil {
		s.Town.progress.firstMapPoint = true
	}
	arrival.arrive()
	if !s.Town.restoredCampaign() {
		arrival.welcome(chapter)
	}
}
