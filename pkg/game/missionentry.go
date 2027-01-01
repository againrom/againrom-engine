package game

import (
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// missionRequest is one mission entry: which mission, with whom, over which
// town, and whether it starts fresh, resumes a native save (snap) or resumes
// an original save (prepare).
type missionRequest struct {
	n                 int
	party             []mapload.PartyMember
	snap              *Snapshot
	initialPurse      *uint32
	prepare           func(*alm.Map) (*originalFog, error)
	activate          *func()
	units             *terrain.UnitSet
	difficulty        mapload.Difficulty
	town              *Town
	projectileCounter uint16
	// liveBank is the Scenario bank a loaded mission file holds for its
	// mission, nil where the campaign's own is the mission's.
	liveBank *[1024]int32
	// savedMap is the map name a loaded save's head holds.
	savedMap  string
	savedSize *missionNames
	// shown is the party ID of the hero a town room showed last, "" for none.
	shown string
	// hero is who the mission's main hero is, built once at entry.
	hero   missionHero
	adjust []mod.Adjustment
	// loaded reads the settled driver of a loaded save.
	loaded func(*mapWorld)
	// fill is what whoever filled the request supplies: the campaign for a
	// mission, the multiplayer session for its loose map.
	fill mapEntry
}

// mapEntry is the values and the few services a map entry takes from its
// filler. The entry has one body for each step and never asks which filler
// wrote it.
type mapEntry struct {
	// source is the map's file; empty, the campaign's mission number names it.
	source string
	// received is the map another player's game sent, nil for a file of the
	// player's own.
	received *receivedMap
	// party says what a fresh entry does with the party it was given.
	party     partyRule
	mapFile   mapFileRule
	rules     startRules
	fall      fallRule
	buildings buildingRule
	exit      ui.GameMenuExit
	// outposts is the type-10 pass a fresh entry runs over its world; nil
	// leaves the map's own declarations.
	outposts *sim.OutpostMap
	// local says what a fresh entry does with the Player at the local slot.
	local localRule
	// localSlot is the local human player's roster number; zero is SelfSlot.
	localSlot uint32
	// bank says whether a new game's candidate is seated with the bank.
	bank bankRule
	// advance is the filler's end for the map's notices over the driver's.
	advance func(ports missionPorts, n int, ms *Mission, driver ui.MapAdvance) ui.MapAdvance
	// guests are the guest starts of the filler; a filler with none supplies
	// noGuests.
	guests guestSeats
	// random is the session both peers of a network session start from.
	random *random.Session
	// launch, when set, are the launch options both peers of a network session
	// use, in place of the local ones.
	launch *launchOptions
	// seats are the session's human players with what each brings; the
	// campaign has none, its player bringing what the town holds.
	seats []seatRecord
	// heroLabels says every human player's hero carries its name label.
	heroLabels bool
	// running, when set, is the running map the player enters: it replaces the
	// started one.
	running *runningMap
}

// seatRecord is a session player's slot and what he brings to a map: his
// character file's purse, score, counts and kill grades, the number it asks for and the one
// he takes, 0 in a game whose players have none, and in a network session his
// stored options. The seats of the World carriers give it to the map.
type seatRecord struct {
	slot    uint32
	purse   int64
	points  int32
	tally   sim.PlayerTally
	grades  []sim.SavedDiaryEntry
	asked   uint8
	number  uint8
	options netOptions
}

// brings is what the player of c brings, but for his slot and options.
func (c storedCharacter) brings() seatRecord {
	return seatRecord{purse: c.purse, points: c.filePoints, tally: c.tally, grades: c.grades, asked: c.asked}
}

// numberSeats gives the players of seats, in the order they joined, their
// numbers.
func numberSeats(seats []seatRecord) []seatRecord {
	asked := make([]uint8, len(seats))
	for i, s := range seats {
		asked[i] = s.asked
	}
	for i, number := range playerNumbers(asked) {
		seats[i].number = number
	}
	return seats
}

// guestSeats are the guest starts an entry asks of its filler.
type guestSeats interface {
	// candidate seats a new game's candidate before the entry builds over it.
	candidate(c *restoreCandidate, r *missionRequest) error
	// party seats the party the entry starts with.
	party(r *missionRequest) error
}

// noGuests is the guest starts of a filler that has no guest mission.
type noGuests struct{}

func (noGuests) candidate(*restoreCandidate, *missionRequest) error { return nil }
func (noGuests) party(*missionRequest) error                        { return nil }

// localRule says what a fresh entry does with the local slot's Player.
type localRule uint8

const (
	// localAlone gives the Player the human control word, whatever word the
	// map authored for it, and changes nothing else: a mod may play a network
	// map, which marks every Player as the computer's.
	localAlone localRule = iota
	// localHuman seats the Player, and a session's others, as human owners too.
	localHuman
)

type mapFileRule uint8

const (
	mapInContainer mapFileRule = iota
	mapLooseFile
)

type partyRule uint8

const (
	partyHired partyRule = iota
	partyKept
)

type bankRule uint8

const (
	bankOwn bankRule = iota
	bankSeated
)

// admit names the map and its difficulty.
func (e mapEntry) admit(rules *campaignService, r missionRequest) (string, mapload.Difficulty, error) {
	if e.source == "" {
		return admitMission(rules, r.town, r.n, !r.fresh(), r.difficulty)
	}
	diff, err := campaignDifficulty(int64(r.difficulty))
	return e.source, diff, err
}

// hire is the party a fresh entry starts with, from the one it was given.
func (e mapEntry) hire(rules *campaignService, files *gameFiles, r missionRequest, table *mapload.Table) ([]mapload.PartyMember, error) {
	if e.party == partyKept {
		return r.party, nil
	}
	return enterHires(rules, files, r.party, r.town, table)
}

// declareOutposts runs the type-10 pass a fresh entry's values name over the
// map's entries, each action inside it; an entry with no values of its own runs
// the actions of the Outposts the map's build declared.
func (e mapEntry) declareOutposts(ms *Mission, t *mapload.Table) {
	if e.outposts == nil {
		ms.World.RunBuiltOutpostActions()
		return
	}
	in := *e.outposts
	in.Entries = mapload.Outposts(ms.Map, t).Entries
	in.SecondRefs = ms.secondGroups
	in.Scale = e.rules.RepopDelay
	ms.World.DeclareOutposts(in)
}

// savedMapAddress is the map a LOAD opens: the one the save's head names,
// where it stands beside address, whatever the mission number says (SAV-1760).
func savedMapAddress(address, saved string) string {
	at := strings.LastIndexAny(address, `/\`) + 1
	if saved == "" || strings.ContainsAny(saved, `/\`) || namefold.ArchiveEqual(address[at:], saved) {
		return address
	}
	return address[:at] + saved
}

// localRosterSlot is the local human player's roster number.
func (e mapEntry) localRosterSlot() uint32 {
	if e.localSlot != 0 {
		return e.localSlot
	}
	return sim.SelfSlot
}

// seatLocalHuman makes the local player and the network session's other human
// players human owners, whether or not the map's Player table lists their
// slots, and sets their control words to the human value when the table holds
// their Players. A multiplayer map authors those slots as computers', which
// leaves no unit of the party's side to keep the computer Groups' activity
// gate open. They sit above the map's own Players and take the relations of
// its Self entry. Each brings his character file's points to a session that
// keeps a score.
func (e mapEntry) seatLocalHuman(ms *Mission) error {
	if e.local != localHuman {
		return humanWords(ms.World, e.localRosterSlot())
	}
	return seatHumans(ms, nil, e.seats...)
}

// seatHumans makes seats human players of ms beside the players of present,
// who are in the session already.
func seatHumans(ms *Mission, present []uint32, seats ...seatRecord) error {
	w := ms.World
	var slots []uint32
	for _, s := range seats {
		slots = append(slots, s.slot)
		w.SeatHuman(s.slot)
	}
	for _, s := range seats {
		w.StartPoints(s.slot, s.points)
		w.StartDiary(s.slot, s.grades)
	}
	// The side is the one the score and the start cells take (DIV-7059).
	all := slices.Concat(slots, present)
	seated := func(slot uint32) bool { return slices.Contains(all, slot) }
	sides := make([]sim.HumanSeat, len(all))
	for i, slot := range all {
		sides[i] = sim.HumanSeat{Slot: slot, Blue: sim.TeamOf(slot, seated) == 1}
	}
	w.AdmitHumans(mapload.RosterMarks(ms.Map), sides[:len(slots)], sides[len(slots):]...)
	return humanWords(w, slots...)
}

// humanWords gives the Players of slots the human control word; a world with
// no Player table has none to give.
func humanWords(w *sim.World, slots ...uint32) error {
	players, ok := w.CurrentPlayers()
	if !ok {
		return nil
	}
	for _, slot := range slots {
		at := slices.IndexFunc(players, func(p sim.SavedGroupPlayer) bool { return p.Slot == slot })
		if at < 0 {
			continue
		}
		if err := w.SetPlayerParticipant(players[at].ID, 0); err != nil {
			return err
		}
	}
	return nil
}

// advances wraps the driver's notices with what the map's end does next.
func (e mapEntry) advances(ports missionPorts, n int, ms *Mission, driver ui.MapAdvance) ui.MapAdvance {
	return e.advance(ports, n, ms, driver)
}

// campaignAdvance is the campaign's end: the successor through the entry's ports.
func campaignAdvance(ports missionPorts, n int, ms *Mission, driver ui.MapAdvance) ui.MapAdvance {
	return ports.advance(n, ms, driver)
}

// seatCandidate seats a new game's candidate before the entry builds over it.
func (e mapEntry) seatCandidate(c *restoreCandidate, r *missionRequest) error {
	if e.bank == bankSeated {
		c.town.second = newSecondCampaign()
		c.town.second.bindRows(c.town.camp.Towns)
	}
	return e.guests.candidate(c, r)
}

// seatParty seats the party the entry starts with.
func (e mapEntry) seatParty(r *missionRequest) error {
	return e.guests.party(r)
}

type fallRule uint8

const (
	fallDefeats fallRule = iota
	fallReturns
)

type buildingRule struct {
	visits bool
	dealt  func(mw *mapWorld)
	// awarded runs after a step in which a unit of the player gained
	// experience.
	awarded func(mw *mapWorld)
	// fell runs once when the player's hero falls, after his body is torn
	// down.
	fell func(mw *mapWorld)
	// saved runs when a unit of the player used a saving place.
	saved func(mw *mapWorld)
	// stepped runs after every step; nil for the campaign.
	stepped func(mw *mapWorld)
}

// session is a multiplayer session's map: its building visits mark it, and
// its delivery, chat and audience are the session's rows in either game.
func (m *missionNotices) session() bool { return m != nil && m.buildings.visits }

// fresh is a mission started rather than resumed.
func (r missionRequest) fresh() bool { return r.snap == nil && r.prepare == nil }

// dealNothing is the campaign's building deal: its shops keep their own stock.
func dealNothing(*mapWorld) {}

// campaignEntry is the campaign's fill: the map mission n names, the hire
// moment, the campaign's successor on a finished mission, and the guest
// starts the front end supplies.
func campaignEntry(guests guestSeats) mapEntry {
	return mapEntry{
		source:    "",
		received:  nil,
		party:     partyHired,
		mapFile:   mapInContainer,
		rules:     startRules{GameType: sim.GameCooperative},
		fall:      fallDefeats,
		buildings: buildingRule{visits: false, dealt: dealNothing, awarded: dealNothing, saved: dealNothing},
		exit:      ui.GameMenuExitToMain,
		outposts:  nil,
		local:     localAlone,
		localSlot: 0,
		bank:      bankOwn,
		advance:   campaignAdvance,
		guests:    guests,
		random:    nil,
		seats:     nil,

		running:    nil,
		launch:     nil,
		heroLabels: false,
	}
}

// sessionEntry is a multiplayer session's fill: its loose map, no hires, and
// the session's own end for the map's notices. It seats no town or guest.
func sessionEntry(s *mapSession) mapEntry {
	bank := bankOwn
	if s.bank {
		bank = bankSeated
	}
	return mapEntry{
		source:    s.entry.Source,
		received:  s.entry.received,
		party:     partyKept,
		mapFile:   mapLooseFile,
		rules:     s.rules,
		fall:      fallReturns,
		buildings: buildingRule{visits: true, dealt: s.autosave, awarded: s.awarded, fell: s.fell, saved: s.saved, stepped: s.stepped},
		exit:      ui.GameMenuExitLeavesMap,
		outposts:  &sim.OutpostMap{Rule: sim.SessionOutpostRule},
		local:     localHuman,
		localSlot: s.localSeat(),
		bank:      bank,
		advance: func(_ missionPorts, _ int, ms *Mission, driver ui.MapAdvance) ui.MapAdvance {
			return s.advance(ms, driver)
		},
		guests: noGuests{},
		random: s.net.randomSession(),
		seats:  s.seatRecords(),

		running:    s.net.runningMap(),
		launch:     s.net.hostLaunch(),
		heroLabels: s.heroLabels,
	}
}

// seatRecords are the session's human players in the order they join, the host
// first.
func (s *mapSession) seatRecords() []seatRecord {
	seat := s.character.brings()
	seat.slot, seat.purse = s.localSeat(), s.purse
	seats := []seatRecord{seat}
	if s.net != nil {
		seats = s.net.seatRecords()
	}
	if s.numbered {
		return numberSeats(seats)
	}
	return seats
}

// missionPorts are the services a mission entry reaches, each through the
// narrowest thing that names it, so the entry sequence is the same whichever
// implementation is supplied. No port is the FrontEnd or a view of it.
type missionPorts struct {
	// audio is everything the entry asks of sound.
	audio missionAudio
	// install is what the entry reads from the install.
	install missionInstall
	// profile is the player's stored game options the entry applies.
	profile missionProfile
	// session is the campaign state the entry commits to.
	session *CampaignSession
	// display is the viewer settings the entry copies onto the map screen.
	display missionDisplay
	// art resolves the install's words, fonts and pictures for the viewer.
	art func() viewerArt
	// cityBase reads the open town's city graph for the party, the one part
	// of a mission start that needs the whole game state.
	cityBase cityBaseFunc
	// waiting reads the party and the records of a stash (waitingRegistry);
	// nil for a start whose party no stash holds.
	waiting func(stash []byte, won *guestMission, fallen []string) (party, records []mapload.PartyMember, kept *keptPart, err error)
	// advance wraps the driver's own advance seam with what a finished
	// mission does next: the party carry, the successor and the screen change.
	advance func(n int, ms *Mission, advance ui.MapAdvance) ui.MapAdvance
	// ends reports that a win of mission n ends the campaign; nil never.
	ends func(n int, w *sim.World) bool
	// random is the session's random service; in original mode a fresh
	// mission's placement and World continue its shared stream.
	random *random.Service
	// campaign is the campaign service of the install's profile; none is the
	// first game's.
	campaign *campaignService
	// files are the game files row of the install's profile; none is the
	// first game's.
	files       *gameFiles
	projectiles *projectileCounter
}

// rules is the entry's campaign service.
func (p missionPorts) rules() *campaignService {
	if p.campaign == nil {
		return firstCampaignRules
	}
	return p.campaign
}

// gameFiles is the entry's game files row.
func (p missionPorts) gameFiles() *gameFiles {
	if p.files == nil {
		return &firstGameFiles
	}
	return p.files
}

// missionInstall is every read a mission entry makes of the install. The
// production implementation is installMission.
type missionInstall interface {
	// missionTable is the definition table the mission is started over.
	missionTable() *mapload.Table
	constructCurrentBuildings(ms *Mission) error
	// decodeMission reads and decodes the map at addr into a viewer: a
	// loose map file when loose, else a container entry.
	decodeMission(addr string, loose bool, size *missionNames) (*MapView, error)
	// nameJoinedRoster resolves the displayed names and bodies of the roster
	// a map supplies.
	nameJoinedRoster(ms *Mission)
	// loadPartyBodies loads every party member's body art.
	loadPartyBodies(ms *Mission, units *terrain.UnitSet)
	// openMissionDriver builds the mission's driver over the started mission.
	openMissionDriver(ms *Mission, units *terrain.UnitSet, v *ui.Viewer) *mapWorld
	// missionProjectiles is the spell art bundle the driver draws with.
	missionProjectiles() *terrain.EffectSet
	// missionBriefing is the objectives text of mission n.
	missionBriefing(n int) string
}

// missionProfile is the player's stored game options a mission entry applies.
// The production implementation is PersistenceContext.
type missionProfile interface {
	applyFreshGameOptions(mw *mapWorld, incoming []mapload.PartyMember) error
	enterFreshGameOptions(mw *mapWorld) error
	cycleRetreat(mw *mapWorld)
	cycleFormation(mw *mapWorld)
}

// missionDisplay is the viewer settings a mission entry copies onto the map
// screen.
type missionDisplay struct {
	pathfinding        bool
	graphics           ui.GraphicsOptions
	textSmoothing      bool
	deterministicFrame bool
	chicken            bool
	showMap            *bool
	launch             launchOptions
}

// startSeated starts the decoded map as r's mission and seats its World as the
// mission begins, before any screen or driver; r takes the mission's hero.
func startSeated(r *missionRequest, mv *MapView, addr string, diff mapload.Difficulty, ports missionPorts) (*Mission, *originalFog, error) {
	// The guest record is the request's town's: a new game's candidate town
	// holds it before the session adopts that town.
	town := r.town
	if town == nil {
		town = ports.session.Town
	}
	table := ports.install.missionTable()
	id := town.missionIdentity(r.n, tableMissions(table))
	r.hero = newMissionHero(table, id)
	if r.fresh() {
		r.adjust = id.adjust(campaignHero(id.record, r.party))
	}
	ms, fog, err := startMission(*r, mv, addr, diff, ports)
	if err != nil {
		return nil, nil, err
	}
	if r.fresh() {
		if err := r.fill.seatLocalHuman(ms); err != nil {
			return nil, nil, err
		}
		// After the seats: a human's group gets no Outpost (MISSION-112).
		r.fill.declareOutposts(ms, table)
		ms.World.LaySessionSacks()
		// The Self loop reads the local seat, so it runs after it; a LOAD
		// reads the mark from the file instead (R2-ENGINE-535).
		ms.World.MarkSelfDiplomacy(mapload.SelfMark(ms.Map))
	}
	if err := seatWorld(*r, ports.rules(), table, ms, mv.Viewer); err != nil {
		return nil, nil, err
	}
	setPartyWords(partySeated, ms.World, ms.Party, ms.Start.IDs, r.fill.buildings.visits)
	if r.fill.running != nil {
		return ms, fog, r.fill.running.seat(ms, table)
	}
	return ms, fog, nil
}

// enterMission builds the complete map screen for one mission and returns the
// seams the map screen runs it through. It performs every fallible step and
// commits nothing itself: the live-driver assignment goes to r.activate when
// that is set, and runs here otherwise. The sequence is admit, decode, audio,
// start, seat the world, dress the viewer, open the driver, settle what a
// resume restores, commit, and install the seams.
func enterMission(r missionRequest, ports missionPorts) (preparedMap, error) {
	if r.fresh() {
		r.projectileCounter = r.openingProjectiles(ports.projectiles)
	}
	addr, diff, err := r.fill.admit(ports.rules(), r)
	if err != nil {
		return preparedMap{}, err
	}
	if r.fill.source == "" && (r.savedSize == nil || r.savedSize.bytes == nil) {
		addr = heroMissionMap(addr, r.n, tableMissions(ports.install.missionTable()), r.party)
	}
	if r.fresh() {
		r.party, err = r.fill.hire(ports.rules(), ports.gameFiles(), r, ports.install.missionTable())
		if err != nil {
			return preparedMap{}, err
		}
	}
	named := savedMapAddress(addr, r.savedMap)
	mv, err := ports.install.decodeMission(named, r.fill.mapFile == mapLooseFile, r.savedSize)
	if err != nil && named != addr {
		// The install holds no such map: the mission number's own opens.
		named = addr
		mv, err = ports.install.decodeMission(addr, r.fill.mapFile == mapLooseFile, r.savedSize)
	}
	if err != nil {
		return preparedMap{}, err
	}
	addr = named
	ports.audio.attach(mv.Viewer)
	audioReady := false
	defer func() {
		if !audioReady {
			ports.audio.release(mv.Viewer)
		}
	}()
	ms, fog, err := startSeated(&r, mv, addr, diff, ports)
	if err != nil {
		return preparedMap{}, err
	}
	mv.Viewer.SetMissionCutscene(r.n)
	// The install words, fonts and pictures reach the viewer before openMission
	// builds the initial inventory descriptions. ui.flow.enter writes the words
	// again when an App adopts the viewer, but MissionOpener is also a
	// production headless seam and its returned viewer and mapWorld must not
	// expose authored English in that interval.
	ports.art().apply(mv.Viewer)

	// The view opens on the party rather than on the map's top-left corner. It
	// is ARMED here and applied when a view size is first adopted, because the
	// extent is a fraction of a window nobody has yet measured — this door
	// runs before the run loop starts.
	mv.Viewer.SetStartView(startViewCell(ms.Start))
	if r.fresh() {
		mv.Viewer.SetSAVStartView(startViewCell(ms.Start))
	}

	// THE ARCHIVE SET IS WHERE THE MISSION'S WORDS COME FROM, handed to the
	// driver here rather than reached for there: the tier that owns the
	// world opens nothing, and a driver that went looking for an install
	// itself would give one mission two behaviours depending on when it ran.
	mw := ports.install.openMissionDriver(ms, r.units, mv.Viewer)
	if r.fill.launch != nil {
		ports.display.launch = *r.fill.launch
	}
	ports.dressWorld(mw)
	mw.openAs(r.fill.localRosterSlot())
	mw.mission.hero = r.hero
	if ends := ports.ends; ends != nil {
		mw.mission.ends = func(w *sim.World) bool { return ends(r.n, w) }
	}
	if h := r.hero.traits(); h != nil {
		// The starting hero waits outside the party: replies and hero speakers
		// ask for him, the iam* arms for the person who plays the map.
		played := mw.mission.audience
		mw.mission.audience = partyAudience([]mapload.PartyMember{{Mage: h.Mage, FigureDir: string(r.hero.Dir)}}, mw.npcFaces)
		mw.mission.audience.player = &played
	}
	mw.projectileCounter = ports.projectiles
	mw.cheats.difficulty = diff
	mw.cheats.showMap = ports.display.showMap
	mw.cheats.campaign = r.town.holdsDestinations()
	mw.setTraceFlags(r.town.traceFlags())
	mw.mission.fall = r.fill.fall
	mw.mission.hires = r.town
	mw.mission.buildings = r.fill.buildings
	if r.fresh() && ports.session.liveMission != r.n {
		mw.carryUnlock(ports.session.live)
	}
	mw.mission.heroLabels = r.fill.heroLabels
	if err := seatWorldCarriers(driverSeat, carrierSeat{r: r, ms: ms, mw: mw}); err != nil {
		return preparedMap{}, err
	}
	mv.Viewer.SetGameMenuContext(func() ui.GameMenuContext {
		ctx := gameMenuContext(mw, true, ports.install.missionBriefing(r.n))
		ctx.Exit = r.fill.exit
		ctx.LeaveToTown = ports.session.canLeaveMission(r.n, mw.world)
		return ctx
	})
	// THE PROJECTILE ART, assigned here rather than passed through the mission
	// door: that door already takes seven arguments, and the bundle is a fact
	// about the INSTALL rather than about the mission — one load serves
	// every mission this front end opens. A driver that is never given one
	// draws no spell art.
	mw.projectiles = ports.install.missionProjectiles()
	mw.bindFlightInputs()
	if err := settleMission(r, mw, mv.Viewer, ms, fog, ports.profile); err != nil {
		return preparedMap{}, err
	}
	if r.loaded != nil {
		r.loaded(mw)
	}
	inns := mapload.InnPlacements(ms.Map, ports.install.missionTable())
	if !r.fresh() {
		inns = loadedInnPlacements(ms, ports.install.missionTable(), mw.world.Entities())
	}
	mw.observeVisits(inns.Bind(mw.world))
	// The first game's mission start runs one session step itself after the map
	// load, so the mission is entered at sub-tick 1 and the first frame follows
	// it (SESS-086).
	if _, hasClock := mw.world.SessionClock(); hasClock && r.fresh() && r.fill.running == nil {
		mw.tick()
	}
	if ports.display.chicken {
		mw.launchUnlock(r.fresh())
	}
	// Commit fresh selection with the driver; LOAD keeps its validated campaign.
	commitDriver := func() {
		if r.fresh() {
			seedProjectileCounter(ms.World, mw.files(), r.openingProjectiles(ports.projectiles))
		}
		if r.fresh() && r.town != nil && r.town.progress != nil && !r.town.missionIdentity(r.n, tableMissions(ports.install.missionTable())).guest {
			r.town.selectMission(r.n)
			// The party now stands on the mission's map object (SAV-1331).
			r.town.progress.firstMapPoint = false
		}
		releaseWorldAudio(ports.audio, ports.session.activateLive(ports.rules(), mw,
			ports.session.Town.missionIdentity(r.n, tableMissions(ports.install.missionTable())), ms.Party))
		mw.mission.resumed = r.snap != nil || r.prepare != nil
		if m := mw.mission; m.resumed && m.announced && !m.outcomeShown {
			// A loaded win needs the adopted town to select its panel and sound.
			mw.showOutcome()
		}
		mark := mw.mission.resumed
		if town := ports.session.Town; town != nil {
			town.loadedMark = town.loadedMark || mark
			mark = town.loadedMark
		}
		if mark {
			mw.view.UseOwnerMinimapMark()
		}
	}
	if r.activate == nil {
		commitDriver()
	} else {
		*r.activate = commitDriver
	}
	pace := ports.bindSeams(mw, mv.Viewer)
	audioReady = true
	advance := r.fill.advances(ports, r.n, ms, mw.advanceNotice)
	return preparedMap{viewer: mv.Viewer, tick: pace, order: mw.enqueue, cadence: mw.setCadenceMode,
		affect: mw.affect, advance: advance, attack: mw.attackOrCast,
		grab: mw.grab, stance: mw.stance, march: mw.march}, nil
}

// dressWorld sets the launch and display options on an opened world and its
// view. Every map screen, a mission or a map-list map, takes them here.
func (p missionPorts) dressWorld(mw *mapWorld) {
	mw.world.SetSmoothRegen(p.display.launch.SmoothRegen)
	mw.shopStock = p.display.launch.ShopStock
	mw.netMapDebug = p.display.launch.MapDebug
	p.audio.wireReplies(mw)
	mw.view.SetPathfinding(p.display.pathfinding)
	mw.view.SetGraphicsOptions(p.display.graphics)
	mw.view.SetTextSmoothing(p.display.textSmoothing)
}

// bindSeams connects the viewer's sinks and sounds to the world and returns
// the tick that advances it. Every map screen takes them here.
func (p missionPorts) bindSeams(mw *mapWorld, v *ui.Viewer) ui.MapTick {
	p.audio.wireEffects(mw, v)
	// A session's map has the QUESTS card on W and the names' key.
	v.SetQuestCardMode(mw.mission.session())
	v.SetNetworkMessages(mw.mission.session())
	v.SetMessageRestart(p.gameFiles().messageRestart)
	v.SetAutocastSink(mw.setAutocast)
	v.SetWeaponSwapSink(mw.swapWeapons)
	v.SetHeroReturnSink(mw.returnHero)
	v.SetModSnapshot(mw.modSnapshot)
	v.SetQuickSpells(&p.session.quickSpells)
	v.SetShortcutRecall(func() { p.session.recallShortcutCells(p.install.missionTable()) })
	v.SetFormationSink(func() { p.profile.cycleFormation(mw) })
	v.SetDefendSink(mw.defend)
	mw.restoreStructureUseMetadata(p.install.missionTable())
	v.SetStructureUseSink(mw.useStructure)
	v.SetRetreatSink(func() { p.profile.cycleRetreat(mw) })
	v.SetPlayerRetreatSink(mw.playerRetreat)
	v.SetEntities(mw.entityDraws())
	if p.display.deterministicFrame {
		return mw.deterministicFrame
	}
	return mw.paced
}

// entryMember is member as a fresh start mints him: his holdings made
// explicit, and a member with no carried state, constructed for this
// mission, wearing the Spell the template equip builds.
func entryMember(member mapload.PartyMember, table *mapload.Table) mapload.PartyMember {
	out := mapload.MaterializePartyCarry(member, table)
	joinedWornSpells(&out.Carry.EquippedItems, table, member.Carry != nil)
	return out
}

// waitingRecords are the records a fresh start of mission n mints a placed
// companion from: the town's waiting records; while a guest party plays, the
// companions and the records of the party that waits, and stash is true.
func (p missionPorts) waitingRecords(t *Town, r missionRequest) (records []mapload.PartyMember, kept *keptPart, stash bool, row rowAdjust, err error) {
	table := p.install.missionTable()
	id := t.missionIdentity(r.n, tableMissions(table))
	g := id.record
	members := p.session.Carried
	if len(members) == 0 {
		members = r.party
	}
	stash = id.guest && len(g.stash) != 0 && p.waiting != nil
	if stash {
		members, records, kept, err = p.waiting(g.stash, g.previous, g.fallen)
		if err != nil {
			return nil, nil, false, row, fmt.Errorf("the waiting party could not be read: %w", err)
		}
	} else {
		_, records = t.heroes(nil).parties()
	}
	row.list, row.hero = r.adjust, heroKey(members)
	if slices.ContainsFunc(row.list, givesDocuments) {
		row.held = membersItems(table, campaignHeroes{party: records})
		if stash {
			row.held = append(row.held, membersItems(table, campaignHeroes{waiting: members})...)
		}
	}
	if !stash {
		return records, nil, false, row, nil
	}
	for h := range (campaignHeroes{waiting: members}).walk() {
		m := *h.member()
		if m.CompanionID() != 0 && !m.StartingHero {
			records = append(records, m)
		}
	}
	return records, kept, true, row, nil
}

// startMission turns the decoded map into a started mission and grants what
// entering it grants. A resume's positions are written into the map first, in
// the one window where its unit records are still records.
func startMission(r missionRequest, mv *MapView, addr string, diff mapload.Difficulty, ports missionPorts) (*Mission, *originalFog, error) {
	table := ports.install.missionTable()
	// THE ORIGINAL SAVE'S POSITIONS ARE WRITTEN INTO THE MAP HERE, in the
	// one window where the map's unit records are still records: after the
	// decode that produced them and before the start that turns them into
	// world entities.
	var fog *originalFog
	// The placements before any withdrawal, as the speakers read them.
	var authored []alm.Unit
	if mv.Map != nil {
		authored = mv.Map.Units
	}
	if r.prepare != nil {
		var err error
		if fog, err = r.prepare(mv.Map); err != nil {
			return nil, nil, err
		}
	}
	if r.snap != nil {
		// An imported mission removed its party's former ALM placements
		// before assigning entity IDs. Rebuild that same placement set
		// before native World bytes replace the temporary world; otherwise
		// party IDs and the person roster name different saved entities.
		withdrawSavedPartyPlacements(mv.Map, r.party)
	}
	carry := missionCarry{authored: authored}
	var met []mapload.PartyMember
	var missing []uint16
	var fromStash bool
	var kept *keptPart
	if r.fresh() {
		var err error
		town := r.town
		if town == nil {
			town = ports.session.Town
		}
		if met, kept, fromStash, carry.row, err = ports.waitingRecords(town, r); err != nil {
			return nil, nil, err
		}
		// A fresh start drops the placements the original loader refuses.
		// A resume rebuilds its placement set from the saved actors.
		_, missing = mapload.WithdrawPlacementsWithReport(mv.Map, table)
		carry.place, carry.materialize = true, true
		carry.draws = func() *sim.Draws { return missionRandom(ports.random) }
	}
	// A World built from the map alone, a fresh start or a prepared map that
	// loads no document, holds the start construction: one kind of World.
	constructed := r.fresh() || r.snap == nil && fog == nil
	carry.table = func(table *mapload.Table) *mapload.Table {
		if table == nil {
			return nil
		}
		if !constructed {
			// A resumed World takes its cell planes from what it loads, never
			// from a construction it would then replace.
			loaded := *table
			r.fill.rules.bind(&loaded.Build)
			loaded.GuestHero = r.hero.traits()
			loaded.DocumentCellPlanes = true
			return &loaded
		}
		started := *table
		r.fill.rules.bind(&started.Build)
		started.GuestHero = r.hero.traits()
		started.StartSlots = true
		// A met companion the map places enters from his record, and joins
		// as that record on the map that hands him over.
		for h := range (campaignHeroes{waiting: met}).walk() {
			started.Waiting = append(started.Waiting, entryMember(*h.member(), table))
		}
		return &started
	}
	ms, table, err := startCarriedMission(mv.Map, addr, r.n, table, diff, r.party, carry)
	if err != nil {
		return nil, nil, err
	}
	ms.missingClasses = missing
	ports.install.nameJoinedRoster(ms)
	if r.fresh() {
		if id := r.town.missionIdentity(r.n, tableMissions(table)); id.guest {
			g := id.record
			moved := campaignHeroes{fallen: g.placed}
			g.placed = nil
			if fromStash {
				known := campaignHeroes{party: met}
				for _, id := range rosterCompanions(ms.Start.Roster) {
					key := registryKey(ms.Start.Roster[id])
					if _, ok := known.lookup(key); ok && !slices.Contains(g.placed, key) {
						g.placed = append(g.placed, key)
					}
				}
				_ = seatTownCarriers(townPlays, carrierTown{t: r.town, s: &Snapshot{kept: kept.of(func(key string) bool {
					return slices.Contains(g.placed, key) && !moved.left(key)
				})}})
			}
		}
		if err := seedCurrentCityObjects(ms, r.town, table, ports.cityBase); err != nil {
			return nil, nil, err
		}
	}
	if constructed {
		// SAV-ID-015: the party takes the first runtime ids, the map's
		// Buildings the next in map order, then its other actors. The second
		// game's map-placed objects take the ids of their map ids
		// (R2-ENGINE-950). A party from the town keeps its ids, and what the
		// town left marked stays marked.
		r.town.seatRuntimeIDs(ms)
		ms.World.InsertActorRuntimeIDs(ms.Start.IDs)
		if err := ports.install.constructCurrentBuildings(ms); err != nil {
			return nil, nil, err
		}
		var all, rest []sim.EntityID
		for _, e := range ms.World.Entities() {
			all = append(all, e.ID)
			if !slices.Contains(ms.Start.IDs, e.ID) {
				rest = append(rest, e.ID)
			}
		}
		ms.World.InsertMapActorRuntimeIDs(rest)
		ms.World.ConstructSessionHead()
		ms.World.ConstructActorDiaries(all)
		ms.World.InsertSackRuntimeIDs(ms.Start.SackCells...)
	}
	if r.fresh() {
		captureNativeHistories(ms.World, ms.Party, ms.Start.IDs)
	}
	// THE CAMPAIGN GRANTS ITS DOCUMENTS AT MISSION ENTRY (REG-SCN-097,
	// MISSION-DOC-021). The registry's AddTextDocument and AddPictureDocument
	// keys are per-`[Mission<n>]` section, and the original reads the
	// collection back in its two mission-entry routines, so entering the
	// mission is where the append belongs.
	//
	// IT IS HERE, AFTER THE MISSION HAS STARTED, so a mission that failed
	// to load grants nothing. The append deduplicates on the (value, kind)
	// pair, so re-entering the mission a save was taken in re-grants nothing.
	r.town.CollectDocuments(r.n)
	// The original session lands as soon as the map has become a world, before
	// openMission below constructs NewAnnouncer and before a gameplay tick can
	// run. The same post-start carrier then restores equipment for actors which
	// are not persistent party members (hired mission actors are the shipped
	// case). Any refusal returns before this candidate can become the live map.
	if fog != nil && fog.after != nil {
		if err := fog.after(ms); err != nil {
			return nil, nil, err
		}
	}
	mapload.SettlePersonRows(ms.World, ms.Party, ms.Start.IDs, table)
	// Every party member's saved or newly assembled body must exist before
	// openMission takes its tick-zero art snapshot, or a restored hero or an
	// AddHero companion opens as the naked class fallback and is repainted
	// only after a paced refresh.
	ports.install.loadPartyBodies(ms, r.units)
	return ms, fog, nil
}

// seatWorld puts the world the mission runs in its starting state: a native
// resume substitutes the saved world, anything else is seeded with the
// between-mission purse.
func seatWorld(r missionRequest, rules *campaignService, table *mapload.Table, ms *Mission, v *ui.Viewer) error {
	if err := seatWorldCarriers(entrySeat, carrierSeat{r: r, rules: rules, table: table, ms: ms}); err != nil {
		return err
	}
	if r.fresh() {
		seedProjectileCounter(ms.World, tableFiles(table), r.projectileCounter)
	}
	// THE SAVED WORLD REPLACES THE STARTED ONE HERE, between the start
	// and openMission (0143 plan D-2): the driver below is then built
	// over the resumed world exactly as it is built over a fresh one,
	// and every id the mission already handed out still names the world
	// the driver will run.
	if r.snap != nil {
		if err := resumeWorld(ms, r.snap, table); err != nil {
			return err
		}
		restoreMovedStructureRecords(ms, table, v)
		// A fresh viewer has no light yet: light it before openMission
		// projects the current tick.
		v.RestoreLightClock(ms.World.Tick())
		return nil
	}
	if _, hasClock := ms.World.SessionClock(); hasClock && !r.fresh() {
		v.RestoreLightClock(ms.World.Tick())
	}
	mapload.BindFlightInputs(ms.World, table)
	return nil
}

// settleMission applies what a resume restores on top of the opened driver:
// the residue, the explored map, the application state and the camera of a
// native save, the explored map and action view of an original save, the
// fresh-game options of a new start, and the disclosure of an older byte form.
func settleMission(r missionRequest, mw *mapWorld, v *ui.Viewer, ms *Mission, fog *originalFog, profile missionProfile) error {
	// THE RESIDUE IS APPLIED LAST (0143 plan D-3): after the
	// constructor's own tick-0 push, so the restored exploration is what
	// the first frame draws.
	if r.snap != nil {
		mw.applyResidue(r.snap.Residue)
	}
	// THE ORIGINAL SAVE'S EXPLORED MAP GOES IN HERE, beside the residue and on
	// the residue's own timing: after the constructor's tick-0 push, so the
	// first frame draws the ground the save had already uncovered rather than
	// the freshly opened map's.
	if fog != nil {
		applied := mw.applyExplored(fog.cols, fog.rows, fog.cells)
		if fog.done != nil {
			fog.done(applied)
		}
		if ms.screen != nil {
			ms.screen.explored = fog.cells
		}
	}
	if err := seatWorldCarriers(settleSeat, carrierSeat{r: r, ms: ms, mw: mw}); err != nil {
		return err
	}
	var application *SnapshotApplicationState
	if r.snap != nil {
		application = r.snap.ApplicationState
	}
	// A snapshot with no application record carries the camera on its own,
	// and so does one whose record is the local-only game-option form, whose
	// own restore deliberately leaves camera, selection and spell alone.
	// A camera outside its range must not stop a map from opening: it is
	// where the player was looking, not game state, so a rejected value
	// keeps the map's start position, which is what happened before the
	// field existed.
	if r.snap != nil && r.snap.CameraSet && mw.view != nil && (application == nil || application.LocalOnly) {
		_ = mw.view.RestoreCamera(r.snap.CameraX, r.snap.CameraY, r.snap.CameraZoom)
	}
	if r.fresh() {
		// A network session's options wait for its local slot.
		apply := profile.applyFreshGameOptions
		if r.fill.random != nil {
			apply = func(mw *mapWorld, _ []mapload.PartyMember) error { return profile.enterFreshGameOptions(mw) }
		}
		if err := apply(mw, ms.Party); err != nil {
			return err
		}
		if len(mw.pending) != 0 {
			mw.rememberApplicationFormation(int32(mw.formationSetting()))
		}
		files := mw.files()
		if files.keepTownView && r.town != nil && v != nil && len(r.town.leaves) != 0 {
			var pack, book bool
			for _, leaf := range r.town.leaves {
				switch leaf.Path {
				case "/Inventory/IsOpen":
					pack = leaf.Value.Int32 != 0
				case "/SpellBook/IsOpen":
					book = leaf.Value.Int32 != 0
				}
			}
			v.SetMissionPanels(pack, book)
		}
		selected := files.missionSelectedStarts
		// The end of a map selects the kept hero, who goes on to the next
		// mission of the campaign with that mark, unless a town room between
		// them showed another (UNIT-685, R2-ENGINE-6442).
		i, ok := startingHeroIndex(ms.Party)
		roster := r.party
		if files.keepTownView {
			roster = ms.Party
		}
		if at := slices.IndexFunc(roster, func(p mapload.PartyMember) bool { return p.ID == r.shown }); r.shown != "" && at >= 0 {
			i, ok = at, true
		}
		if ok && r.town != nil && i < len(roster) && (files.keepTownView || roster[i].Carry != nil) {
			selected = []int{i}
		}
		for _, i := range selected {
			if i < len(ms.Start.IDs) && v.SelectUnit(uint32(ms.Start.IDs[i])) {
				mw.push()
			}
		}
		if v != nil {
			v.SetGroups(digitGroups(ms.Party, ms.Start.IDs))
		}
		v.HoldMinimapContent()
	} else if r.snap != nil && v != nil {
		v.DimMinimapContent()
	}
	return nil
}
