package game

import (
	"fmt"
	"os"
	"slices"

	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// A won mission is finished by a row set, a campaign model's answer to a win.
// The first row whose guard holds finishes it: its writes run in order, a
// write that refuses ends the win at -1, and the first exit whose gate holds
// answers the next place. The first game's set reads the campaign registry for
// the successor, the payment and the AutoGetMission travel.

// winInput is one won mission the finisher completes. seam is that the win
// came through the mission's acknowledged advance, won that the advance's
// one win predicate admits it; the public entries come through no seam.
type winInput struct {
	n      int
	party  []mapload.PartyMember
	w      *sim.World
	ids    []sim.EntityID
	roster map[sim.EntityID]mapload.PartyMember
	seam   bool
	won    bool
	// waiver is what the player goes on without; nil where no panel asks him.
	waiver *winWaiver
	// played is that the player took the win of a mission he played: only then
	// the scripts hear of it (tellBetween).
	played bool
	before *sim.World
}

type waitingFailure struct{ error }

// winLoss is the word that tells what a won mission cannot bring home.
type winLoss string

const (
	lossChanges   winLoss = "win.loss.changes"
	lossParty     winLoss = "win.loss.party"
	lossCompanion winLoss = "win.loss.companion"
	lossNext      winLoss = "win.loss.next"
	lossWaiting   winLoss = "win.loss.waiting"
	// lossNextTown is lossNext told in the town, where the party stands
	// already when the next part refuses to open.
	lossNextTown winLoss = "win.loss.next.town"
	// lossAll is the one loss no win goes on without.
	lossAll winLoss = "win.loss.all"
)

// winWaiver is the losses the player has agreed to at a won mission's panel,
// and the last one a win met. A win that meets a loss for the first time is
// refused, the panel says what stays behind (mapWorld.refuseWin), and the
// next Victory goes on without it: no loss refuses a win twice.
type winWaiver struct {
	waived []winLoss
	last   winLoss
}

// leaves reports that the win goes on without loss. cause is for the log.
func (in winInput) leaves(loss winLoss, cause string) bool {
	if in.waiver == nil {
		return false
	}
	fmt.Fprintln(os.Stderr, cause)
	if loss != lossAll && slices.Contains(in.waiver.waived, loss) {
		return true
	}
	in.waiver.last = loss
	return false
}

// winState is what a row's writes leave for its exits: the identity of the
// won mission, and for a guest link the guest who joins and the next link.
type winState struct {
	id missionIdentity
	// members are the link's members as they ended it, for the registry;
	// fallen are the keys of those the win did not carry home.
	members []mapload.PartyMember
	fallen  []string
	next    mod.Mission
	// install is the town install the carry read, before it carried.
	install townInstall
	// link is the mission the won mission's row opens at once, 0 for none.
	link int
	// source and moved are the mission's saved document and the motions the
	// placed actors held before the carry reset them.
	source  *SnapshotSAVDocument
	moved   missionMotions
	waiting []mapload.PartyMember
	home    *Town
	city    *originalCitySaveState
	waitErr error
	// told is that the scripts have heard of the win.
	told bool
}

// winWrite is one write of a row; a non-empty answer is the refusal.
type winWrite func(f *FrontEnd, in winInput, s *winState) (refused string)

// winExit is one exit of a row: the place answers when the gate holds; a nil
// gate always holds.
type winExit struct {
	gate  func(f *FrontEnd, in winInput, s *winState) bool
	place func(f *FrontEnd, in winInput, s *winState) (next int, line string)
}

// winRow is one case of what follows a win; a nil guard always holds. Every
// row carries the party and purse home: record runs before the carry, settle
// after it.
type winRow struct {
	guard  func(id missionIdentity) bool
	record []winWrite
	settle []winWrite
	exits  []winExit
}

// winRowSet is the rows of one campaign model; a nil guard always holds.
type winRowSet struct {
	guard func(f *FrontEnd, seam bool) bool
	// bank is that the campaign's bank and its map of places take the win.
	bank  bool
	rows  []winRow
	route func(f *FrontEnd, n, successor int) winRoute
	home  func(f *FrontEnd, n int, stock bool)
	// travel shows the passage into a declared successor; false opens it
	// directly.
	travel func(f *FrontEnd, n, successor int) bool
}

// winRowSets is the one declaration of what follows a win, in the order the
// sets are tried. The bank set holds for a win of the bank's
// town through the mission seam; every other win, the second game's direct entries
// included, takes the chapter set.
func winRowSets() []winRowSet {
	return []winRowSet{
		{guard: bankWin, bank: true,
			rows:  []winRow{{record: []winWrite{bankFinish}, settle: []winWrite{bankGuest, bankComplete, bankBetween}, exits: []winExit{{place: bankPlace}}}},
			route: bankRoute, home: bankHome, travel: directTravel},
		{
			rows: []winRow{
				{guard: func(id missionIdentity) bool { return id.guest && id.record.assigned() },
					settle: []winWrite{guestJoiner}, exits: []winExit{{place: guestHome}}},
				{guard: func(id missionIdentity) bool { return id.guest },
					settle: []winWrite{guestJoiner},
					exits:  []winExit{{gate: guestFollows, place: guestNext}, {place: guestHome}}},
				{exits: []winExit{{place: chapterPlace}}},
			},
			route: chapterRoute, home: chapterHome, travel: chapterTravel},
	}
}

// winRows is the row set a win on this front end takes.
func (f *FrontEnd) winRows(seam bool) winRowSet {
	sets := winRowSets()
	for _, set := range sets {
		if set.guard == nil || set.guard(f, seam) {
			return set
		}
	}
	return sets[len(sets)-1]
}

// finishWin is the one finisher of a won mission. It answers a positive
// mission to open, zero beside the sentence that states what follows, or -1
// beside the refusal. A refused win leaves the session as it stood, so the
// next try starts from the same party, purse and pools.
func (f *FrontEnd) finishWin(in winInput) (int, string) {
	session := f.CampaignSession
	if in.w != nil {
		// Normalization publishes a replacement World after the live hire tally.
		before := *in.w
		in.before = &before
	}
	var stood Town
	if f.Town != nil {
		stood = *f.Town
	}
	// The won World's mod globals enter the campaign store before the rows
	// run, so a waiting party's stash written on the way holds them; a win
	// the rows refuse puts the store back.
	town := f.Town
	kept := &Snapshot{}
	if town != nil {
		_ = seatTownCarriers(townCapture, carrierTown{t: town, s: kept})
	}
	if town != nil {
		_ = seatTownCarriers(townWin, carrierTown{t: town, n: in.n, party: in.party, pointed: f.missionPointed(), w: in.w,
			won: f.missionIdentity(in.n).mapMission(), roster: in.roster, ids: in.ids})
	}
	// The registry's records off the map take the row's adjust before the
	// rows carry them on; a win the rows refuse puts them back.
	records := town.snapshotGuest()
	next, line := -1, ""
	err := f.adjustRegistry(in)
	if err != nil {
		line = fmt.Sprintf("mission %d won - adjust: %v", in.n, err)
	}
	loss := lossChanges
	if _, failed := err.(waitingFailure); failed {
		loss = lossWaiting
	}
	if err == nil || in.leaves(loss, line) {
		if err != nil {
			town.guest = records.clone()
		}
		next, line = f.finishWinRows(in)
	}
	if next < 0 {
		f.CampaignSession = session
		if in.w != nil {
			*in.w = *in.before
		}
	}
	if next < 0 && town != nil {
		*town = stood
		_ = seatTownCarriers(townWinRefused, carrierTown{t: town, s: kept})
		town.guest = records
	}
	return next, line
}

// finishWinRows runs the first row of the win's row set whose guard holds:
// its record writes, the carry, its settle writes, then its first open exit.
func (f *FrontEnd) finishWinRows(in winInput) (int, string) {
	set := f.winRows(in.seam)
	id := f.missionIdentity(in.n)
	for _, row := range set.rows {
		if row.guard != nil && !row.guard(id) {
			continue
		}
		s := &winState{id: id}
		writes := append(append(slices.Clip(row.record), carryWin), row.settle...)
		for _, write := range writes {
			if refused := write(f, in, s); refused != "" {
				return -1, refused
			}
		}
		for _, e := range row.exits {
			if e.gate == nil || e.gate(f, in, s) {
				return e.place(f, in, s)
			}
		}
		break
	}
	return 0, ""
}

// carryWin carries the party and purse home through the carry every won
// mission uses, once per win, between a row's record and settle writes.
func carryWin(f *FrontEnd, in winInput, s *winState) string {
	s.install = f.townInstall()
	var placed []sim.EntityID
	if s.id.guest {
		placed = s.id.record.placedActors(in.roster)
		links := s.id.record.links()
		resumed := f.live != nil && f.live.mission != nil && f.live.mission.resumed
		if !s.id.record.main() && !resumed && len(f.Carried) != 0 && (len(links) == 1 || links[len(links)-2].MainParty) {
			home := *f.Town
			s.home, s.waiting, s.city = &home, f.Carried, f.originalCity
		}
		f.originalCity = cloneCityBookHistory(f.originalCity)
	}
	if len(placed) != 0 {
		s.source = f.missionObjectSource(in.w)
		s.moved = keptMotions(in.w, s.source)
	}
	refused := f.CampaignSession.carryHome(hiresWon, s.install, in.n, in.party, in.w, in.ids, in.roster, placed...)
	if refused != "" {
		if !in.leaves(lossParty, refused) {
			return refused
		}
		f.CampaignSession.carryEntryHome(in.n, in.party, in.before, in.ids)
	}
	f.keepMissionView(in.w)
	return ""
}

// bankWin holds for a win through the mission seam on a town the bank stands
// for.
func bankWin(f *FrontEnd, seam bool) bool { return seam && f.Town.holdsDestinations() }

// bankFinish completes the mission in the scenario bank.
func bankFinish(f *FrontEnd, in winInput, _ *winState) string {
	if err := f.Town.second.finish(in.n, in.w, in.won); err != nil {
		return err.Error()
	}
	return ""
}

// bankGuest ends the record of a mod's own mission the main party won.
func bankGuest(f *FrontEnd, _ winInput, s *winState) string {
	if s.id.guest && s.id.record.main() {
		f.Town.guest = s.id.record.previous
	}
	return ""
}

// modExits are the missions the active mods open after won mission n for the
// session's hero: link, the successor n's row names, and the mod mission
// that plays after n.
func (f *FrontEnd) modExits(n int) (link int, exits []partyPlace) {
	k := f.startingHero()
	return f.Campaign.Value().forHero(k).modExits(n, tableMissions(f.Table), k)
}

func (c Campaign) modExits(n int, d mod.MissionData, hero herokind.Kind) (link int, exits []partyPlace) {
	if next, ok := c.AutoAdvance(n); ok {
		link, exits = next, append(exits, secondMission(next))
	}
	if m, ok := d.AfterWin(n, hero); ok {
		exits = append(exits, secondMission(m.Number))
	}
	return link, exits
}

// bankComplete stores the bank's case with the mods' exits, pays what a mod's
// row states, leaves the location, sets the completion movie the departure
// output selects, and offers the first mission the bank makes available.
func bankComplete(f *FrontEnd, in winInput, s *winState) string {
	town := f.Town
	link, exits := f.modExits(in.n)
	s.link = link
	// A mission a LOAD opened has shown no town, so its rows bind here.
	town.second.bindRows(f.Campaign.Value().Towns)
	// The output reads the bank before the case stores (R2-ENGINE-148).
	output := town.second.complete(in.w, in.party, in.ids, exits...)
	// The departure cleared every selection: the march spent the sums.
	town.hirePaid = town.heldSums()
	f.CampaignSession.leftLocation(f.townInstall(), true)
	if live := f.live; live != nil && live.view != nil {
		movie := ""
		if a := f.Archives; a != nil && a.Containers != nil {
			movie = secondGameCompletionDirectory(a.Containers, InstallTextCode(a.Containers, a.Game().Edition()), output)
		}
		live.view.SetCompletionCutscene(movie)
	}
	firstCompletion := !town.won[in.n]
	town.won[in.n] = true
	if firstCompletion {
		town.credit(int64(town.camp.Reward(in.n)))
		f.CampaignSession.completeFame(f.Campaign.Value(), in.n, in.party, in.w, in.ids, in.roster)
	}
	f.Offered = 0
	for _, l := range town.second.available {
		if l.kind == placeMission {
			f.Offered = l.id
			break
		}
	}
	return ""
}

// bankBetween tells the scripts of the win once the bank, the purse and the
// party have taken it.
func bankBetween(f *FrontEnd, in winInput, s *winState) string {
	f.tellBetween(in, s, f.Town.second.destination(s.link))
	return ""
}

func bankPlace(f *FrontEnd, _ winInput, s *winState) (int, string) {
	return f.Town.second.destination(s.link), ""
}

func (c *secondCampaign) destination(link int) int {
	if link != 0 && !c.ended() && c.canEnter(link) {
		return link
	}
	return c.enteredWithoutMap()
}

// bankRoute is the chapter route, one terminal test included, with the map in
// the list's place: a win that names no successor travels on.
func bankRoute(f *FrontEnd, n, successor int) winRoute {
	if route := chapterRoute(f, n, successor); route != winList {
		return route
	}
	return winTown
}

func bankHome(f *FrontEnd, _ int, _ bool) { releaseWorldAudio(f.runtimeAudio(), f.endLive()) }

// Record the declared party first, then companions placed from their records.
// A missing named companion requires the player's waiver.
func guestJoiner(f *FrontEnd, in winInput, s *winState) string {
	g := s.id.record
	s.members, s.fallen = nil, nil
	if g.main() {
		return ""
	}
	carried := campaignHeroes{party: f.Carried}
	for h := range (campaignHeroes{party: g.party()}).walk() {
		key := h.key
		if c, ok := carried.lookup(key); ok {
			s.members = append(s.members, c)
		} else if npc := g.mission.Companion(); npc != 0 && key == companionKey(npc) {
			if refused := fmt.Sprintf("mission %d won - companion %d did not come home", in.n, npc); !in.leaves(lossCompanion, refused) {
				return refused
			}
		} else if key != "" {
			s.fallen = append(s.fallen, key)
		}
	}
	if in.w == nil {
		return ""
	}
	for _, id := range rosterCompanions(in.roster) {
		if key := registryKey(in.roster[id]); f.Town.registryDead(key) && fellForGood(in.w, id) && !slices.Contains(s.fallen, key) {
			s.fallen = append(s.fallen, key)
		}
	}
	for _, id := range g.placedActors(in.roster) {
		key := registryKey(in.roster[id])
		if _, joined := (campaignHeroes{party: s.members}).lookup(key); joined || slices.Contains(s.fallen, key) {
			continue
		}
		placed := []mapload.PartyMember{mapload.CarryPlaced(in.roster[id], in.w, id)}
		if err := carryKeptActors(in.w, s.source, placed, map[string]sim.EntityID{placed[0].ID: id}, s.moved); err != nil {
			if refused := fmt.Sprintf("mission %d won - %s did not come home: %v", in.n, key, err); !in.leaves(lossCompanion, refused) {
				return refused
			}
			continue
		}
		s.members = append(s.members, placed[0])
	}
	// A first handover survives in the party without a waiting placement.
	recorded := campaignHeroes{party: s.members}
	for h := range carried.walk() {
		p := h.member()
		if p.CompanionID() == 0 || slices.Contains(g.placedKeys(), h.key) || slices.Contains(s.fallen, h.key) ||
			slices.Contains(g.fallen, h.key) || f.Town.registryDead(h.key) {
			continue
		}
		if _, found := recorded.lookup(h.key); !found {
			s.members = append(s.members, *p)
		}
	}
	return ""
}

// guestFollows is the chain's AfterWin exit: a link follows the won one for
// the waiting party's starting hero.
func guestFollows(f *FrontEnd, in winInput, s *winState) bool {
	g := s.id.record
	next, ok := tableMissions(f.Table).AfterWin(in.n, campaignHero(g, f.Carried))
	s.next = next
	return ok
}

// guestNext opens the next link; the player may go on home without one that
// cannot be opened.
func guestNext(f *FrontEnd, in winInput, s *winState) (int, string) {
	next, line := guestOnward(f, in, s)
	if next < 0 && (s.waitErr != nil || in.leaves(lossNext, line)) {
		return guestHome(f, in, s)
	}
	return next, line
}

// guestOnward opens the next link with no town between, each member it names
// again as she ended the won link.
func guestOnward(f *FrontEnd, in winInput, s *winState) (int, string) {
	g, next := s.id.record, s.next
	if g.main() || next.MainParty {
		// The session holds the waiting party again, the link the main party
		// won ended or the stash brought back, and the next link starts from
		// it as the win before the chain started the first.
		if g.main() {
			f.Town.guest = g.previous
		} else if err := guestReturn(f, g, g.withWaiting(g.mission, g.start, s.members...), g.fell(s.members, s.fallen)...); err != nil {
			s.waitErr = err
			return -1, ""
		}
		// The next link writes the campaign that waits into its save at once.
		f.tellBetween(in, s, next.Number)
		start := f.startAfterWin
		if g.main() {
			start = func(n int, w *sim.World) (int, string) { return f.startGuestMission(n, w, nil, nil, nil) }
		}
		n, refused := start(in.n, in.w)
		if n == 0 {
			refused = fmt.Sprintf("mission %d won - %s", in.n, refused)
			if g.main() {
				return -1, refused
			}
			return 0, refused
		}
		return n, fmt.Sprintf("mission %d won - the party goes on to mission %d", in.n, n)
	}
	town, _ := f.townInstall().campaign.NextMission(s.id.back)
	fallen := g.fell(s.members, s.fallen)
	won := g.withWaiting(g.mission, g.start, s.members...).without(fallen)
	ref, waiting, kept, err := f.waitingRegistry(g.stash, won, fallen)
	if err != nil {
		s.waitErr = err
		return -1, ""
	}
	start, err := f.guestParty(next, town.Mission, ref, slices.Concat(f.Carried, waiting), false)
	if err != nil {
		return -1, fmt.Sprintf("mission %d won - mod %q: %v", in.n, next.Mod, err)
	}
	_ = seatTownCarriers(townPlays, carrierTown{t: f.Town, s: &Snapshot{kept: kept.of(campaignHeroes{party: start}.holds)}})
	f.Town.guest = &guestMission{mission: next, stash: g.stash, start: start[0], rest: start[1:],
		previous: won, chain: tableMissions(f.Table).ForHero(campaignHero(g, ref)).Chain(next), hero: g.hero, fallen: fallen}
	return next.Number, fmt.Sprintf("mission %d won - the guest party goes on to mission %d", in.n, next.Number)
}

// Restore the home town with the won records. Only a campaign mission
// advances the chapter.
func guestHome(f *FrontEnd, in winInput, s *winState) (int, string) {
	g := s.id.record
	if g.main() {
		// The main party played the chain's last link and was carried home
		// by the campaign carry: it arrives in the town the win before the
		// chain opened, with the records that wait to join.
		f.Town.guest = g.previous
		install := f.townInstall()
		f.retainReturnCity(install, in.n, in.w)
		f.tellBetween(in, s, 0)
		f.CampaignSession.enterTown(townArrival{arrive: f.arriveInTown, welcome: f.addChapterCompanions},
			landingTown(install.campaign, tableMissions(f.Table), g.mission))
		return 0, fmt.Sprintf("mission %d won - the party goes on to the town", in.n)
	}
	campaign := g.mission.Campaign()
	back := g.withWaiting(g.mission, g.start, s.members...)
	if back == nil && campaign {
		back = &guestMission{mission: g.mission, start: g.start}
	}
	fallen := g.fell(s.members, s.fallen)
	if s.waitErr == nil {
		s.waitErr = guestReturn(f, g, back, fallen...)
	}
	if s.waitErr != nil {
		refused := fmt.Sprintf("mission %d won - the waiting party did not come back: %v", in.n, s.waitErr)
		if !in.leaves(lossWaiting, refused) {
			return -1, refused
		}
		// A resumed map holds the guests, not the party in the stash.
		if s.home != nil {
			*f.Town = *s.home
			f.Carried = mapload.CloneParty(s.waiting)
			f.originalCity = s.city
		} else if len(f.Carried) == 0 {
			f.Carried = MissionPartyOf(campaignHero(g, in.party), nil, s.install.bodies, s.install.table)
		}
		f.Town.guest = back.without(fallen)
		f.CampaignSession.rejoinWaiting(s.install, fallen...)
		if !campaign {
			if g.direct {
				f.Town.Arrive()
			}
			f.tellBetween(in, s, 0)
			f.CampaignSession.enterTown(townArrival{arrive: f.arriveInTown, welcome: f.addChapterCompanions}, f.Town.currentMain())
		}
	}
	if campaign {
		if back.member == nil {
			f.Town.guest = f.Town.guest.previous
		}
		in.party, in.w, in.ids, in.roster = f.Carried, nil, nil, nil
		s.install = f.townInstall()
		return chapterPlace(f, in, s)
	}
	f.tellBetween(in, s, 0)
	if npc := g.mission.Companion(); npc != 0 {
		if m, ok := (campaignHeroes{party: s.members}).lookup(companionKey(npc)); ok {
			return 0, fmt.Sprintf("mission %d won - %s returns; the party goes on to the town", in.n, m.Name)
		}
	}
	return 0, fmt.Sprintf("mission %d won - the party goes on to the town", in.n)
}

// Restore the stash with won links above its records, then rejoin in slot order.
// Of who left it to play, the game in progress holds the things, not the stash.
func guestReturn(f *FrontEnd, g, back *guestMission, fallen ...string) error {
	kept := &Snapshot{}
	_ = seatTownCarriers(townCapture, carrierTown{t: f.Town, s: kept})
	if _, town, _, err := f.restoreOriginal(g.stash, back.without(fallen)); err != nil {
		return err
	} else if !town {
		return fmt.Errorf("waiting party save contains a mission")
	}
	heroes := campaignHeroes{won: back, fallen: fallen}
	f.Town.kept = f.Town.kept.of(func(key string) bool { return !heroes.left(key) })
	_ = seatTownCarriers(townGuestReturn, carrierTown{t: f.Town, s: kept})
	f.CampaignSession.rejoinWaiting(f.townInstall(), fallen...)
	return nil
}

// chapterPlace is the campaign registry's answer to a won chapter mission the
// row carried home, read with the install in s: the win and its payment recorded, the successor, the
// AutoGetMission travel, or the town, where a guest chain may start.
func chapterPlace(f *FrontEnd, in winInput, s *winState) (int, string) {
	w := in.w
	return f.CampaignSession.finishMission(s.install, in.n, in.party, w, in.ids, in.roster,
		townArrival{carried: true, arrive: f.arriveInTown, welcome: f.addChapterCompanions,
			between: func(next int, town bool) {
				if town {
					next = f.missionAfterWin(in.n)
				}
				f.tellBetween(in, s, next)
			},
			guest: func(won int) (int, string) { return f.startAfterWin(won, w) }})
}

// missionAfterWin is the mod mission startAfterWin opens, 0 for none.
func (f *FrontEnd) missionAfterWin(n int) int {
	if m, ok := tableMissions(f.Table).AfterWin(n, campaignHero(nil, f.Carried)); ok {
		return m.Number
	}
	return 0
}

// startAfterWin opens the mod mission that follows won mission n once the
// campaign's party is home. One that cannot open leaves the party in its
// town, whose box tells the player; the cause goes to the log.
func (f *FrontEnd) startAfterWin(n int, w *sim.World) (int, string) {
	next, refused := f.startGuestMission(n, w, nil, nil, nil)
	if next == 0 && refused != "" {
		fmt.Fprintln(os.Stderr, refused)
		f.TownScreen().(*townScreen).note = lossNextTown
	}
	return next, refused
}

func chapterRoute(f *FrontEnd, n, successor int) winRoute {
	travels := WorldMapDescriptionFor(f.Base().Profile).Page.WinTravel
	b := worldMapEntryBuilder{assets: f.worldMapAssets(), in: &f.InstallResources}
	return f.CampaignSession.chapterDestination(f.CampaignSession.heroCampaign(f.Campaign.Value()), n, successor, travels, b)
}

func (s *CampaignSession) chapterDestination(c Campaign, n, successor int, travels bool, b worldMapEntryBuilder) winRoute {
	// A guest mission the win opened keeps its passage; every other
	// successor the map does not place arrives at the town.
	guest := s.Town != nil && s.Town.guest != nil && s.Town.guest.mission.Number == successor
	// Only a Valid row or a row's map-point is on the map, as opening the
	// map judges it.
	unmapped := travels && b.assets != nil && b.assets.data != nil && !b.missionPoint(successor).Enabled && !guest
	route := s.routeAfterWin(c, n, successor, unmapped)
	if route != winMission || !travels {
		return route
	}
	return winTravel
}

// directTravel shows no passage: the successor opens directly.
func directTravel(*FrontEnd, int, int) bool { return false }

// chapterTravel shows the passage from won mission n to its successor.
func chapterTravel(f *FrontEnd, n, successor int) bool {
	return f.TownScreen().(*townScreen).beginWorldMapTravel(n, successor)
}

// chapterHome travels home on the world map from the mission the identity
// returns to, stocking the merchant first when stock is due.
func chapterHome(f *FrontEnd, n int, stock bool) {
	screen := f.TownScreen().(*townScreen)
	if stock {
		screen.stockShop()
	}
	screen.beginWorldMapReturn(f.missionIdentity(n).back)
}
