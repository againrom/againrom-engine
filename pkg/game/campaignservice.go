package game

import (
	"errors"
	"fmt"

	"againrom/pkg/base"
	"againrom/pkg/campaignset"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// campaignService is the campaign behaviour the two games differ in and that
// is not a value of the profile's edition. A session reads it from the
// profile; it is never re-derived from the install or from which campaign
// state happens to exist. Each implementation is stateless: the state it
// reads and writes is the session's own.
type campaignService interface {
	shortcutLayout() ui.ShortcutLayout
	// cellCodec is the codec of the campaign tail's shortcut cells under the
	// table t, nil where the game's SAV has none.
	cellCodec(t *mapload.Table) *cellCodec
	// townAdapter supplies the common host's campaign state.
	townAdapter(t *townScreen) townCampaignAdapter
	// place is where the session's party stands: a town or a mission.
	place(s *CampaignSession) partyPlace
	// refusals is the game's save point refusal table; its rules
	// (townSavePoint, exportable, refuseCompleted) decide every save point.
	refusals() *refusalTable
	// captureMission records the mission-only state a save taken on the map
	// carries for this campaign.
	captureMission(f *FrontEnd, s *Snapshot)
	// recordProfile is the campaign's part of the campaign record a SAV
	// carries: a record it states itself, that record's home word and the
	// offer label source.
	recordProfile() campaignRecordProfile
	// continuations is what this campaign's session records and authored
	// saves may and must hold (validateSessionRecord, validateAuthoredRecord).
	continuations() *continuationRow
	// undecodedSave is the refusal of a save whose engine document does not
	// decode; nil admits it as an original save.
	undecodedSave(err error) error
	// carryHall gives the campaign state a save is written from the
	// snapshot's Hall words, where the game's SAV keeps them.
	carryHall(s *Snapshot)
	// statesCampaign reports whether a decoded session record states the
	// campaign itself rather than through the save's chapter record.
	statesCampaign(s *currentSessionData) bool
	// canEnter reports whether mission n is a destination the town offers.
	canEnter(town *Town, n int) bool
	// enterMission records that mission n is under way.
	enterMission(town *Town, n int)
	// seatWorld gives a fresh mission's world the campaign's own state.
	seatWorld(r missionRequest, ms *Mission) error
	// selectedMarkers is the world-map record a loaded save restores.
	selectedMarkers(f *FrontEnd, src *originalSource) (map[int]bool, error)
	// arriveLoaded enters the town a loaded town save describes.
	arriveLoaded(f *FrontEnd, c *restoreCandidate)
	// keepsTownSurface reports whether a load leaves the town screen as it is.
	keepsTownSurface(c *restoreCandidate) bool
	// keepsTownActorState reports whether a member the mission's cull kept
	// brings that actor's state to town. The second game's claims do not
	// state the cull; in both games a town SAVE writes the actor state and
	// Player colour a LOAD read, else the town constructor's.
	keepsTownActorState() bool
	// beforeAdvance refuses a mission's acknowledged end before it advances;
	// what follows a win is the one finisher's (finishWin).
	beforeAdvance(f *FrontEnd, n int, ms *Mission, action ui.NoticeAction) string
	// bankWin reports whether a win, through the mission seam when seam
	// holds, takes the finisher's bank row set.
	bankWin(f *FrontEnd, seam bool) bool
	// The mission driver's campaign behaviour: the movie a departure picks.
	// The per-mission text, the outcome text and the objectives panel are
	// gameFiles.objectives rows.
	openMission(v *ui.Viewer)
	// The chat command adapter, and whether a mission opened from town runs
	// in the campaign that adapter admits commands in.
	chat() *chatAdapter
	chatCampaign(town *Town) bool

	// hires is the hire state town's mission entry reads: its pools, and
	// the campaign's bank where the game keeps one.
	hires(town *Town, table *mapload.Table) hireState
	// routeStages is the route witness's step table.
	routeStages() []routeStage
	// censusRefusal refuses a census of the campaign's maps: the census
	// reports each map of a destination bank.
	censusRefusal() error
	// loadCampaign reads the campaign spine the install states; a game that
	// states none answers the empty campaign.
	loadCampaign(fsys *vfs.FS) (Campaign, error)
	// testPlayParty are the companions the party window before a test play
	// offers beside the hero, in the window's order; nil for a game whose
	// registry holds no companion list, when the window offers the hero alone.
	testPlayParty() []testPlayCompanion
	// eventTags is how the game's event text tag bodies are read.
	eventTags() eventTags

	// newGameLimit states where a new game opens on profile p when p has no
	// character generation.
	newGameLimit(p base.Profile) string
	// difficultyRecord is the campaign record word a save at difficulty d
	// carries: the first game's, d minus one; the second's keeps its word.
	difficultyRecord(d mapload.Difficulty) (uint32, bool)
	headerDifficulty(word uint32) (mapload.Difficulty, error)
	// ownsGame refuses a save whose engine record names a game other than
	// this campaign's.
	ownsGame(g base.Game) error
	// loadsCharacterName is that the mission LOAD gives the hero the REG
	// Character/Name (R2-SESSION-661). The first game reads it into the
	// session's name alone: the hero's record keeps its own (UNIT-686).
	loadsCharacterName() bool
	// loadKeepsProgramOptions is that a mission LOAD keeps the formation and
	// the automatic casting of the running program (R2-ENGINE-5286,
	// R2-ENGINE-5280). A first-game LOAD applies the saved options (DIV-1290).
	loadKeepsProgramOptions() bool
	// carriesMissionGroups is that the party's Groups reach the town as the
	// mission left them (R2-ENGINE-5406). The first game's town files hold
	// Groups with a new Group's bytes.
	carriesMissionGroups() bool
}

// originalFileState is what an original save file states in its own
// records: the quick-spell bindings and, for a file whose game keeps the
// session in its campaign tail rather than in an engine document, that
// session.
type originalFileState struct {
	quickSpells ui.ShortcutSlots
	session     *currentSessionData
	// fileView is that a mission file without a complete document gives the
	// first frame from its own state store.
	fileView bool
}

// fileCampaign is the campaign service of the game sf's envelope names;
// the Asg& envelope names none and is read as the first game's.
func fileCampaign(sf *sav.File) campaignService {
	return campaignOf(base.Game(sf.EnvelopeGame()))
}

// errOtherGame is a campaign service's refusal of a game not its own.
var errOtherGame = errors.New("the game is not the campaign's")

// campaignOf is the campaign service of game g. It is the one place a service
// implementation is picked.
func campaignOf(g base.Game) campaignService {
	if g.Edition().Campaign == base.CampaignDestinations {
		return secondCampaignRules{}
	}
	return firstCampaignRules{}
}

// campaign is the campaign service of the profile the install was detected as.
func (f *FrontEnd) campaign() campaignService { return campaignOf(f.Base().Profile.GameOf()) }

// campaign is the campaign service of the game the mission's table belongs to.
func (m *missionNotices) campaign() campaignService {
	if m == nil {
		return campaignOf("")
	}
	return tableCampaign(m.table)
}

// files are the file readers of the game the mission's table belongs to.
func (m *missionNotices) files() *gameFiles { return editionFiles(m.edition()) }

// sessionCampaign is the campaign service of the game a decoded session
// record names; no record is the first game's.
func sessionCampaign(s *currentSessionData) campaignService {
	if s == nil {
		return campaignOf("")
	}
	return campaignOf(s.Game)
}

// edition is the edition of the game the mission's table belongs to.
func (m *missionNotices) edition() base.Edition {
	if m == nil {
		return base.Game("").Edition()
	}
	return tableEdition(m.table)
}

// files are the file readers of the game the mission's table belongs to.
func (mw *mapWorld) files() *gameFiles { return mw.mission.files() }

// sharedCampaignRules is the one body of the campaign rules both games answer
// alike. A first-game session never holds Town.second (a first-game save
// refuses a second-campaign record, and only destination town entries seat
// the bank), so every second-campaign branch below is idle there and the
// first game's answer remains.
type sharedCampaignRules struct{}

func (sharedCampaignRules) carryHall(s *Snapshot) {
	if s.second != nil && s.Fame != nil && s.Fame.Known {
		s.second.Kept = s.second.Kept.withHall(s.Fame.Time, s.Fame.Events)
	}
}

// captureMission: a snapshot with second-campaign state records the map's
// animation and motion, the live bank, whether a notice stands and whether a
// won mission's panel was answered with Continue; a snapshot without it
// records no open notice.
func (sharedCampaignRules) captureMission(f *FrontEnd, s *Snapshot) {
	if s.second == nil {
		s.noticeOpen = false
		return
	}
	if f.live.view != nil {
		animation := f.live.view.SaveAnimation()
		s.mapAnimation = &animation
		s.mapMotion = captureCurrentMapMotion(f.live)
	}
	if bank, ok := f.live.world.ROM2ScenarioState(); ok {
		s.liveBank = &bank
	}
	m := f.live.mission
	s.noticeOpen = m != nil && m.open
	s.victoryContinued = m != nil && m.delayedVictory && !m.victoryTaken && m.outcome == sim.OutcomeWon
}

// place: the destinations campaign's current place when the town holds one;
// otherwise the party stands in its live mission while one is open, and
// in the town its town state belongs to once the campaign has reached the
// town; before that it stands nowhere.
func (sharedCampaignRules) place(s *CampaignSession) partyPlace {
	switch {
	case s == nil:
		return partyPlace{}
	case s.Town != nil && s.Town.second != nil:
		return s.Town.second.current
	case s.live != nil && s.liveMission > 0:
		return partyPlace{kind: placeMission, id: s.liveMission}
	case s.Town.Open():
		return partyPlace{kind: placeTown, id: s.Town.townID()}
	}
	return partyPlace{}
}

// hires reads the campaign's bank when the town holds the campaign; a town
// without it reads its pools alone.
func (sharedCampaignRules) hires(town *Town, table *mapload.Table) hireState {
	if town == nil || town.second == nil {
		return hireState{town: town, table: table}
	}
	s := town.second.hireState()
	s.town, s.table = town, table
	return s
}

func (sharedCampaignRules) canEnter(town *Town, n int) bool {
	return town == nil || town.second == nil || town.second.canEnter(n)
}

func (sharedCampaignRules) enterMission(town *Town, n int) {
	if town != nil && town.second != nil {
		town.second.current, town.second.mapOpen = partyPlace{kind: placeMission, id: n}, nil
	}
}

func (sharedCampaignRules) seatWorld(r missionRequest, ms *Mission) error {
	// A fresh mission clears its span of the campaign bank; an original
	// mission file's bank is the live one it saved and is seated unchanged.
	// An engine document's policy record has already restored the live
	// bank, which the campaign's copy of mission entry must not replace; the
	// World's loaded-record carrier names that LOAD.
	if r.snap == nil && r.town != nil && r.town.second != nil && (r.fresh() || ms.World.LoadedRecord() != sim.LoadedDocument) {
		bank := r.town.second.bank
		if r.fresh() {
			enterLocation(&bank)
		}
		if !ms.World.SetROM2ScenarioState(bank) {
			return fmt.Errorf("campaign mission has no ROM2 scenario bank")
		}
	}
	return nil
}

// captureTownDifficulty gives a save s taken off the map the difficulty the
// campaign records there: the session's own where its town save states one.
func captureTownDifficulty(c campaignService, f *FrontEnd, s *Snapshot, onMap bool) {
	if c.recordProfile().townDifficulty && !onMap {
		s.Difficulty = f.Difficulty
	}
}

// recordTownDifficulty writes the difficulty a town save of s carries in its
// session record.
func recordTownDifficulty(c campaignService, s Snapshot, record *currentSessionData) {
	if c.recordProfile().townDifficulty && s.Mission == 0 {
		difficulty := s.Difficulty
		record.Difficulty = &difficulty
	}
}

// fileStateOf is what an original save file of campaign c states in its own
// records, read before any state changes: the shortcut cells in c's layout
// and, where c's file holds a campaign tail, its session (DIV-4153, DIV-4154).
func fileStateOf(c campaignService, sf *sav.File) (originalFileState, error) {
	quick, err := fileQuickSpells(sf, c, 0)
	if err != nil {
		return originalFileState{}, err
	}
	read := c.recordProfile().fileSession
	if read == nil {
		return originalFileState{quickSpells: quick}, nil
	}
	session, err := read(sf)
	if err != nil {
		return originalFileState{}, err
	}
	return originalFileState{quickSpells: quick, session: session, fileView: true}, nil
}

// missionNumbersOf are the numbers a mod mission may name as a campaign
// mission: the registry's over campaign camp, or the ordinary mission ids
// whose map the install holds.
func missionNumbersOf(c campaignService, camp Campaign, fsys *vfs.FS) campaignset.Numbers {
	while := c.recordProfile().heldMapsWhile
	if while == nil {
		return campaignset.Numbers{Main: camp.Main, Side: camp.Side, Offered: camp.Offered}
	}
	var held campaignset.Numbers
	for n := 1; while(n); n++ {
		if address, _ := MissionMap(n); fsys != nil {
			if _, err := fsys.ReadFile(address); err == nil {
				held.Main = append(held.Main, n)
			}
		}
	}
	return held
}

// selectedMarkers: a first-game town restores the markers its snapshot
// holds; a town with second-campaign state carries none.
func (sharedCampaignRules) selectedMarkers(f *FrontEnd, src *originalSource) (map[int]bool, error) {
	if src.campaign.town.second != nil {
		return nil, nil
	}
	return worldSelectedOnceFromSnapshot(worldMapMarkerMissions(src.campaign.town))
}

// arriveLoaded enters a loaded second-game town with its shop stock drawn
// anew from the current records before the shop can be entered: a SAV
// carries no stock (DIV-3045). A first-game town arrives as the first game's.
func (sharedCampaignRules) arriveLoaded(f *FrontEnd, c *restoreCandidate) {
	second := c.town.second
	if second == nil {
		f.arriveInTownAs(arrivedByLoad)
		f.restoreWorldMapReturn(c)
		return
	}
	if tables, ok := secondShopTables(f.Table); ok {
		second.adoptLegacyHero(tables)
		second.refillShop(shopArrival{tables: tables, table: f.Table, multiplier: f.townInstall().stockMultiplier, draw: f.shopDraw(arrivedByLoad)})
	}
}

// beforeAdvance refuses the end of a second-campaign mission the bank cannot
// finish; a session with no bank refuses nothing.
func (sharedCampaignRules) beforeAdvance(f *FrontEnd, n int, ms *Mission, action ui.NoticeAction) string {
	town, live := f.Town, f.live
	if town == nil || town.second == nil || live == nil || live.mission == nil {
		return ""
	}
	m := live.mission
	completion := m.kind == ui.NoticeSuccess &&
		(action == ui.NoticeAdvance && m.open || action == ui.NoticeVictory && (m.open || m.delayedVictory && !m.victoryTaken))
	if completion {
		if err := town.second.finish(n, ms.World, frontTransitions{f}.won(n, ms)); err != nil {
			return err.Error()
		}
	}
	return ""
}

// continuationRow is one campaign's row of what its saves hold beyond the
// header: whether a session record holds the destinations bank, and the
// checks an authored save passes at a town and on a mission, in order.
type continuationRow struct {
	bank          bool
	town, mission []continuationCheck
}

// continuationCheck refuses a save with its refusal when a fact it requires
// fails or a fact it refuses holds.
type continuationCheck struct {
	refusal           string
	requires, refuses []saveFact
}

// saveFact is one fact about an authored save's document and action record.
type saveFact uint8

const (
	factWorld          saveFact = iota // the document holds a world
	factBank                           // the session holds the destinations bank
	factTownBank                       // the bank stands in a quiet town
	factMissionBank                    // the bank stands in the header's mission
	factProgram                        // a script program of any dialect
	factScriptState                    // a script program whose dialect holds script state
	factPolicy                         // a policy record
	factBankPolicy                     // a policy record holding the bank's policy
	factFog                            // the mission fog
	factMissionRecords                 // any record only a mission holds
	factParty                          // a party
	factCityParty                      // every party member holds its city, policy and base
	factSaveMission                    // the header's mission is one a save may stand in
	factCityDifficulty                 // a stated city difficulty is the header's
)

// holds answers fact f of doc and a; no action record holds no fact.
func (f saveFact) holds(doc *sav.DocumentData, a *currentActionData) bool {
	var s *currentSessionData
	if a != nil {
		s = a.Session
	}
	bank := s != nil && s.Second != nil
	switch f {
	case factWorld:
		return doc.World != nil
	case factBank:
		return bank
	case factTownBank:
		return bank && s.Second.validateTown() == nil
	case factMissionBank:
		return bank && s.Second.Current == (currentSecondLocation{1, int(doc.Head.Mission)}) && s.Second.validate() == nil
	case factProgram:
		return a != nil && a.Program != nil
	case factScriptState:
		return a != nil && a.Program != nil && a.Program.Dialect.HoldsScriptState()
	case factPolicy:
		return a != nil && a.Policy != nil
	case factBankPolicy:
		return a != nil && a.Policy != nil && a.Policy.ROM2 != nil
	case factFog:
		return a != nil && a.Fog != nil
	case factMissionRecords:
		return a != nil && (a.Pending != nil || len(a.PendingMessages) != 0 || len(a.Actions.Actors) != 0 || len(a.Held) != 0 || len(a.Bolts) != 0 || len(a.Heals) != 0 || len(a.Runs) != 0 || len(a.Options) != 0 || len(a.Animation) != 0 || len(a.DeathAges) != 0 || a.Manifest != nil || len(a.TerminalMotions) != 0 || len(a.VisualIdentities) != 0 || a.VisualNext != 0 || a.WorldMapReturn != nil || s != nil && s.MissionGold != nil || len(a.Roster) != 0)
	case factParty:
		return a != nil && len(a.Party) != 0
	case factCityParty:
		if a == nil {
			return false
		}
		for _, p := range a.Party {
			if p.City == nil || p.Policy == nil || p.Base == nil {
				return false
			}
		}
		return true
	case factSaveMission:
		return secondSaveMission(int(doc.Head.Mission))
	case factCityDifficulty:
		if s == nil || s.Difficulty == nil {
			return true
		}
		native, err := campaignDifficulty(int64(*s.Difficulty))
		return err == nil && uint32(native) == doc.Head.Difficulty
	}
	return false
}

// validateSessionRecord checks the campaign part of a decoded session record
// against its game's row: the game is the campaign's own, the record holds
// the bank exactly when the row does, a held bank is valid, and only a bank
// standing in a town states a city difficulty, within the difficulties.
func validateSessionRecord(s *currentSessionData) error {
	c := campaignOf(s.Game)
	if c.ownsGame(s.Game) != nil {
		return fmt.Errorf("invalid current save game")
	}
	if (s.Second != nil) != c.continuations().bank {
		return fmt.Errorf("current save game and campaign disagree")
	}
	if s.Second != nil {
		if err := s.Second.validate(); err != nil {
			return err
		}
	}
	if s.Difficulty != nil && (s.Second == nil || s.Second.Current.Kind != 2 || *s.Difficulty < 0 || *s.Difficulty > mapload.DifficultyHard) {
		return fmt.Errorf("invalid current city difficulty")
	}
	return nil
}

// validateAuthoredRecord checks a save the engine wrote against row: the
// town checks when the header names no mission, the mission checks
// otherwise, each in order.
func validateAuthoredRecord(row *continuationRow, doc *sav.DocumentData, a *currentActionData) error {
	checks := row.mission
	if doc.Head.Mission == 0 {
		checks = row.town
	}
	for _, c := range checks {
		for _, f := range c.requires {
			if !f.holds(doc, a) {
				return errors.New(c.refusal)
			}
		}
		for _, f := range c.refuses {
			if f.holds(doc, a) {
				return errors.New(c.refusal)
			}
		}
	}
	return nil
}
