package game

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// residue reads every residue carrier out of the running map.
func (mw *mapWorld) residue() SnapshotResidue {
	var r SnapshotResidue
	for _, c := range residueCarriers {
		c.capture(mw, &r)
	}
	return r
}

// applyResidue writes it back, after openMission has built everything else
// (plan D-3) — which is after the constructor's own tick-0 push, so what the
// first frame draws is the restored exploration and not the freshly opened
// map's.
//
// A fog plane of other dimensions is refused: the map changed under the
// save. The rest is keyed by entity id; an absent id is never looked up.
func (mw *mapWorld) applyResidue(r SnapshotResidue) {
	for _, c := range residueCarriers {
		c.restore.snapshot(mw, r)
	}
}

// applyExplored ORs an explored plane into the running one and reports
// whether it applied.
//
// Original Fog records reach this path after mission construction. Native
// checkpoints use restoreNativeFog instead: constructor exploration must not
// add cells to a snapshot captured between scheduled visibility samples.
//
// It only ORs, as the original's LOAD does (TERR-FOG-145). A plane of other
// dimensions belongs to a different map and is refused.
func (mw *mapWorld) applyExplored(cols, rows int, explored []byte) bool {
	if mw.fog == nil || cols != mw.fog.cols || rows != mw.fog.rows {
		return false
	}
	n := len(mw.fog.explored)
	if len(explored) < n {
		n = len(explored)
	}
	for i := 0; i < n; i++ {
		mw.fog.explored[i] |= explored[i]
	}
	// The push puts it on screen; a driver may have no world or viewer.
	if mw.world != nil && mw.view != nil {
		mw.push()
	}
	return true
}

// Snapshot captures the running game. A map opened from the list names no
// mission (f.liveMission is zero), so it is refused.
func (f *FrontEnd) Snapshot(onMap bool) (Snapshot, string, error) {
	return f.snapshotFor(onMap, false)
}

// snapshotFor is Snapshot. With queued set it leaves the projection of the
// retained document, the long part of a capture, to withDocument.
func (f *FrontEnd) snapshotFor(onMap, queued bool) (Snapshot, string, error) {
	if t := f.townUI; t != nil {
		// The SAV carries no table: the units on it go back to the packs first.
		t.settleSecondTable()
	}
	if t := f.townUI; t != nil && t.worldMap != nil && t.worldMap.returnMission != 0 {
		return Snapshot{}, "", f.campaign().refusals.refuse(refusedWorldMapReturn)
	}
	if t := f.townUI; t != nil && t.worldMap != nil && f.missionIdentity(t.worldMap.passageTo()).guest {
		// The guest link the passage leads into was begun at the win; a town
		// SAV cannot hold it.
		return Snapshot{}, "", f.campaign().refusals.refuse(refusedPassage)
	}
	if t := f.townUI; t != nil && t.opening != nil {
		// The opening passage holds the prepared first mission: no SAV yet.
		return Snapshot{}, "", f.campaign().refusals.refuse(refusedPassage)
	}
	if !onMap || f.live == nil {
		if err := f.campaign().refusals.townSavePoint(f); err != nil {
			return Snapshot{}, "", err
		}
	}
	return f.captured(onMap, queued)
}

// captured is the state Snapshot admits, read at any moment: a mission opens
// from the world map, where no SAVE is.
func (f *FrontEnd) captured(onMap, queued bool) (Snapshot, string, error) {
	var s Snapshot
	edition := f.Base().Profile.Edition()
	s.game = edition.SaveTag
	s.randomSession = f.randomSessionNow()
	difficulty, err := campaignDifficulty(int64(f.Difficulty))
	if saveLeaves("the difficulty", err) {
		difficulty = mapload.DifficultyNormal
	}
	s.Difficulty = difficulty
	captureTownDifficulty(f.campaign(), f, &s, onMap)
	fame := cloneFame(f.fame)
	s.Fame = &fame
	s.QuickSpells = f.quickSpells
	s.guest = f.Town.snapshotGuest()
	snapshotTown(f.Town, &s, f.campaign())
	if s.CampaignState {
		s.Campaign.MissionTime = fame.Time
		s.Campaign.ScoreEvents = fame.Events
		s.Campaign.ScoreEventsKnown = true
	}
	snapshotWorldSelectedOnce(f.townUI, &s)
	snapshotWorldPosition(f.townUI, &s)
	if s.CampaignState {
		s.Campaign = f.currentCampaignMarkers(s.Campaign, s.WorldSelectedOnce)
	}
	s.Party = mapload.CloneParty(f.Carried)
	s.Offered = f.Offered
	s.OriginalCity = f.originalCity.snapshot()
	s.townOptions, err = f.savedTownOptions(s.OriginalCity)
	saveLeaves("the options of the town", err)
	// A save taken off the map screen is a town save: f.live is never
	// cleared, so the screen the menu was opened over decides.
	if !onMap || f.live == nil {
		s.shop = f.captureShop()
		s.dropLostHands()
		f.recordShortcuts(&s, false)
		return s, fmt.Sprintf("town - gold %d", s.Gold), nil
	}
	if f.liveMission == 0 {
		return Snapshot{}, "", f.campaign().refusals.refuse(refusedListMap)
	}
	world, left := f.live.world.SaveView()
	logSaveLosses(left)
	b, err := worldBytes(world)
	if err != nil {
		return Snapshot{}, "", err
	}
	s.Mission = f.liveMission
	s.World = b
	if !f.ModSet().Marked().Empty() && f.live.mission != nil && f.live.mission.state != nil {
		if s.modNames = f.namesOfMission(f.live.mission.state); s.modNames != nil {
			owner := f.missionIdentity(f.liveMission).mapOwner()
			if of := f.live.mission.state.mapOf; of != nil {
				owner = *of
			}
			s.modNames.Map = &owner
		}
	}
	ghost := f.live.world.Ghost()
	s.ghost = &ghost
	captureWorldCarriers(world, &s)
	s.Residue = f.live.residue()
	s.trace = f.live.traceFlags()
	f.campaign().captureMission(f, &s)
	f.recordShortcuts(&s, true)
	s.ApplicationState, err = f.captureApplicationState(f.live)
	saveLeaves("the state of the screen", err)
	if f.live.view != nil {
		// A zero zoom is no camera: the viewer has none to record.
		if view := f.live.view.SaveApplication(); view.Zoom > 0 {
			s.CameraSet, s.CameraX, s.CameraY, s.CameraZoom = true, view.ViewX, view.ViewY, view.Zoom
		}
	}
	if f.live.mission != nil && f.live.mission.state != nil {
		s.ActorManifest, err = snapshotActorManifest(f.live.mission.state.ActorManifest, f.live.world)
		saveLeaves("the names of the actors", err)
		if ms := f.live.mission.state; queued && ms.savedDocument != nil {
			s.unprojected = &unprojectedDocument{ms.savedDocument, ms.Start.ConstructionTable, sim.SaveInputsOf(f.live.world)}
		} else {
			if world != f.live.world {
				view := *ms
				view.World = world
				ms = &view
			}
			s.SavedDocument = savedDocumentOf(ms)
		}
	}
	// The party the mission was opened with, not f.Carried, which the last
	// finished mission left: the reopened world's entity ids follow it.
	liveParty := f.liveParty
	if f.live.mission != nil {
		n := f.live.mission.entryCount
		if n > len(f.live.mission.party) {
			n = len(f.live.mission.party)
		}
		liveParty = f.live.mission.party[:n]
	}
	if len(liveParty) > 0 {
		s.Party = mapload.CloneParty(liveParty)
	}
	if f.live.mission != nil && f.live.mission.state != nil {
		s.CurrentPartyIDs = append([]sim.EntityID(nil), f.live.mission.ids[:min(len(f.live.mission.ids), len(s.Party))]...)
		for i, id := range s.CurrentPartyIDs {
			s.Party[i].Positions = f.live.world.Positions(id)
		}
		s.CurrentRoster = make(map[sim.EntityID]mapload.PartyMember)
		for id, p := range f.live.mission.state.Start.Roster {
			// An older file can name a party hero here; s.CurrentPartyIDs holds him,
			// and a second entry would return with every later SAVE.
			if slices.Contains(s.CurrentPartyIDs, id) {
				continue
			}
			s.CurrentRoster[id] = mapload.CloneParty([]mapload.PartyMember{p})[0]
		}
		// Only companions who joined during the mission: s.Party holds the entry
		// party, and a hero repeated here would be drawn with his Roster class.
		for i, id := range f.live.mission.ids {
			if i < len(s.CurrentPartyIDs) {
				continue
			}
			if i < len(f.live.mission.party) {
				s.CurrentRoster[id] = mapload.CloneParty(f.live.mission.party[i : i+1])[0]
			}
		}
		for id, p := range s.CurrentRoster {
			p.Positions = f.live.world.Positions(id)
			s.CurrentRoster[id] = p
		}
		s.CurrentAdded, s.BodyAdded = addedBesideRoster(f.live.world, s.CurrentPartyIDs, s.CurrentRoster)
	}
	if (s.SavedDocument != nil || s.unprojected != nil) && !s.CampaignState {
		for _, e := range f.live.world.Entities() {
			if e.SourceBinding.Generated() {
				record, err := f.campaignRecord(s, resumedMissionRecord)
				if saveLeaves("the record of the campaign", err) {
					break
				}
				s.Campaign, s.CampaignState = record, true
				s.ConsumedHeroGrants = nil
				break
			}
		}
	}
	return s, fmt.Sprintf("mission %d - tick %d - gold %d", s.Mission, f.live.world.Tick(), s.Gold), nil
}

// preparedMap is a fully constructed MapOpener result. Returning it through an
// opener keeps the UI seam unchanged while guaranteeing that the opener it
// receives has no map, asset, simulation or mission-construction work left to
// fail.
type preparedMap struct {
	viewer  *ui.Viewer
	tick    ui.MapTick
	order   ui.MapOrder
	cadence ui.MapCadence
	affect  ui.MapAffect
	advance ui.MapAdvance
	attack  ui.MapAttack
	grab    ui.MapGrab
	stance  ui.MapStance
	march   ui.MapMarch
}

func openPrepared(p preparedMap, commit func()) ui.MapOpener {
	// UI activation is serial today, but the opener itself is a public seam
	// value and its one-commit promise does not depend on caller scheduling.
	var committed sync.Once
	return func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect,
		ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
		committed.Do(commit)
		return p.viewer, p.tick, p.order, p.cadence, p.affect, p.advance, p.attack,
			p.grab, p.stance, p.march, nil
	}
}

type restoreCandidate struct {
	fame              SnapshotFame
	quickSpells       ui.ShortcutSlots
	difficulty        mapload.Difficulty
	town              *Town
	carried           []mapload.PartyMember
	offered           int
	townOnly          bool
	guestWaiting      bool
	worldSelectedOnce map[int]bool
	worldMapReturn    *SnapshotMapReturn
	originalCity      *originalCitySaveState
	// guest is the mod mission or the waiting guest the loaded save carries.
	guest *guestMission

	prepared preparedMap
	activate func()
	units    *terrain.UnitSet
	// randomSession is the random session the candidate's game begins; nil
	// keeps the running one.
	randomSession *random.Session
	// newGame: the candidate starts a campaign and loads no save.
	newGame bool
}

func (f *FrontEnd) installCandidate(c *restoreCandidate) {
	if c.randomSession != nil {
		f.beginRandomSession(*c.randomSession)
	}
	if !c.newGame {
		// A save holds no shop stock: each LOAD draws other goods.
		f.randomService().Reload(random.ShopStock)
	}
	keeps := !c.newGame && !c.townOnly && f.campaign().loadKeepsProgramOptions
	var held programOptions
	if keeps {
		held = f.programOptions()
	}
	f.CampaignSession.adopt(c)
	f.resetTownSurface(c)
	if c.townOnly {
		f.labels.takeTown(c.originalCity.snapshot())
		releaseWorldAudio(f.runtimeAudio(), f.endLive())
		f.takeShortcuts(false)
		if c.guestWaiting {
			return
		}
		f.campaign().arriveLoaded(f, c)
		return
	}
	// Mission preparation loads any uncached hero bodies into an isolated
	// bundle. The bundle becomes the front end's cache only at the same commit
	// that adopts the prepared driver. A refused candidate therefore cannot
	// change how the still-running map resolves a body on its next frame.
	f.Units = c.units
	c.activate()
	f.takeShortcuts(true)
	if f.live != nil && f.live.applicationState != nil {
		app := f.live.applicationState
		if f.live.mission != nil && f.live.mission.state.leavesOut("/GameOptions/Wimpy") {
			app.WimpyBaseline = normalizedWimpy(int32(f.labels.retreat))
			app.Original.Wimpy = int32(app.WimpyBaseline)
		}
		f.labels.retreat = normalizedWimpy(app.Original.Wimpy)
	}
	// A new game's door has set the labels, a network session's kept them.
	if c.newGame || f.live == nil || f.live.world == nil {
		return
	}
	if keeps {
		f.live.takeProgramOptions(held)
	}
	f.labels.formation = holdSetting(f.live.formationSetting())
}

// resetTownSurface gives a loaded game a town screen with none of the previous
// game's state, then replays the candidate's own record of which world-map
// missions were selected.
func (f *FrontEnd) resetTownSurface(c *restoreCandidate) {
	// The destinations campaign keeps the screen as it is.
	if c.town.holdsDestinations() {
		return
	}
	// A loaded game inherits no town screen state of the previous one.
	f.townUI.resetForNewGame()
	if t := f.townUI; t != nil && !c.newGame {
		t.schoolSpent = [schoolLatchCount]bool{}
	}
	selected := frontWorldMapFilteredMarkers(f)
	if len(c.worldSelectedOnce) > 0 || len(selected) > 0 {
		screen := f.TownScreen().(*townScreen)
		screen.worldSelectedOnce = cloneWorldSelectedOnce(c.worldSelectedOnce)
		for _, mission := range selected {
			screen.addWorldMarker(mission)
		}
	}
}

// restoreWorldMapReturn puts a loaded town back on the world map it was saved
// returning from, or marks the first map point as reached.
func (f *FrontEnd) restoreWorldMapReturn(c *restoreCandidate) {
	if c.worldMapReturn == nil {
		return
	}
	screen := f.TownScreen().(*townScreen)
	screen.beginWorldMapReturn(c.worldMapReturn.Mission)
	if screen.worldMap != nil && screen.worldMap.returnMission != 0 {
		screen.arriveWorldMap()
	} else if f.Town.progress != nil {
		f.Town.progress.firstMapPoint = true
	}
}

func worldSelectedOnceFromSnapshot(missions []int) (map[int]bool, error) {
	if len(missions) == 0 {
		return nil, nil
	}
	out := make(map[int]bool, len(missions))
	for _, mission := range missions {
		if mission <= 0 {
			return nil, fmt.Errorf("save world-map marker history contains invalid mission %d", mission)
		}
		if out[mission] {
			return nil, fmt.Errorf("save world-map marker history contains duplicate mission %d", mission)
		}
		out[mission] = true
	}
	return out, nil
}

func cloneWorldSelectedOnce(src map[int]bool) map[int]bool {
	if len(src) == 0 {
		return nil
	}
	out := make(map[int]bool, len(src))
	for mission, selected := range src {
		if selected {
			out[mission] = true
		}
	}
	return out
}

// cloneCandidateUnits isolates the only mutable maps in a unit bundle. Class
// records and cached body records are immutable after loading, so their
// pointers may be shared. LoadHeroBody can then add a candidate-only body
// without writing through to the active map's cache.
func cloneCandidateUnits(src *terrain.UnitSet) *terrain.UnitSet {
	if src == nil {
		return nil
	}
	out := *src
	if src.Bodies != nil {
		out.Bodies = make(map[string]*terrain.UnitClass, len(src.Bodies))
		for key, body := range src.Bodies {
			out.Bodies[key] = body
		}
	}
	return &out
}

// SaveSeams builds the three function values pkg/ui takes.
//
// NOTHING THAT CROSSES HERE NAMES A WORLD, A MISSION, A PARTY OR A TOWN. A
// label and a name are strings, "the loaded game is in the town" is a bool, and
// a map opener is the shape three doors in that package already accept — so the
// tier that may import the render tier and no other gains a save menu without
// gaining any way to describe a simulation value.
//
// now IS INJECTED so a test can name the file a save lands in without waiting a
// second for the clock to move.
// orig IS READ-ONLY AND MAY BE ZERO. An OriginalStore with no directory lists
// nothing, so a build pointed at no install behaves exactly as this seam did
// before the original format could be read at all.
func (f *FrontEnd) SaveSeams(store SaveStore, orig OriginalStore, now func() time.Time, observers ...func(string, Snapshot)) (ui.SaveGame, ui.SaveList, ui.LoadGame) {
	if now == nil {
		now = time.Now
	}
	save := func(onMap bool) (string, error) {
		var path string
		err := f.captureSave(captureCommitted, onMap, func(s Snapshot, label string) error {
			notifySaveCapture(observers, "manual", s)
			b, _, err := f.playerMissionSave(s, label)
			if err != nil {
				return err
			}
			path, err = store.WriteOriginal(orig.Dir, b)
			return err
		})
		return path, f.playerSaveError(err)
	}
	// OURS FIRST, THE ORIGINAL GAME'S AFTER, and the two are NOT interleaved by
	// time. A player who has just saved wants his own file at the top, and the
	// install's saves are a fixed set he did not produce in this session —
	// merging them by mtime would push what he just wrote below a file from
	// another program's last run. Each group keeps its own newest-first order.
	list := func() []ui.SaveEntry { return f.saveRows(store, orig, true) }
	// SAV IS THE ONLY SAVE FORMAT. A local row carries a source tag, an install
	// row escapes tag prefixes and every other name is refused. The name is the
	// opaque token pkg/ui passed back unread.
	load := func(name string) (ui.MapOpener, bool, error) {
		if localName, ok := localOriginalSaveName(name); ok {
			return f.loadSaveFile(localName, store.Read)
		}
		if IsOriginal(name) {
			return f.loadSaveFile(strings.TrimPrefix(name, installedSavePrefix), orig.Read)
		}
		return nil, false, fmt.Errorf("%q is not a SAV file", name)
	}
	return save, list, load
}

// saveRows is the load window's list: the saves of the game in the engine's
// folder, then those in the installed game's by bare name, whose hint, in a
// game that has one, names that folder (DIV-3077). drawable makes the engine's
// labels plain ASCII where the row has no hint.
func (f *FrontEnd) saveRows(store SaveStore, orig OriginalStore, drawable bool, listed ...map[string]saveFacts) []ui.SaveEntry {
	g := f.savedGame()
	own := gameScan(store.Dir, g)
	own.Recovery = true
	if len(listed) != 0 && own.Dir != "" {
		dir, err := filepath.Abs(own.Dir)
		if err != nil {
			dir = ""
		}
		own.Dir, own.listed = dir, listed[0]
	}
	saves := gameSaves(own, store.Selector)
	for i, save := range saves {
		if namedSaveStageFile(save.Name) {
			saves[i].Label = f.Words.Engine.Text("save.recovery") + " " + save.Label
		}
	}
	out := ownSaveRows(g, saves, localOriginalSaveToken)
	for i := range out {
		if drawable && out[i].Detail == "" {
			out[i].Label = drawableLabel(out[i].Label)
		}
	}
	installed := ownSaveRows(g, gameSaves(gameScan(orig.Dir, g), orig.Selector), installedSaveToken)
	for i := range installed {
		if installed[i].Detail != "" {
			installed[i].Detail += "  " + f.Words.Engine.Text("save.installed")
		}
	}
	return nameUnread(append(out, installed...), f.Words.Engine)
}

// anyLoadableSaveRow reports whether saveRows would list a row, without
// reading more than the first save it lists.
func (f *FrontEnd) anyLoadableSaveRow(store SaveStore, orig OriginalStore) bool {
	g := f.savedGame()
	own, installed := gameScan(store.Dir, g), gameScan(orig.Dir, g)
	own.Recovery = true
	own.First, installed.First = true, true
	return len(scanSaves(own)) != 0 || len(scanSaves(installed)) != 0
}

// A local authored .sav and a read-only install .sav may lawfully share the
// same game#### name. The load window returns only one opaque string, so local
// rows carry a source tag while retaining the .sav suffix that identifies their
// decoder. SaveGame still reports the real disk name after publication.
const localOriginalSavePrefix = "local-sav:"
const installedSavePrefix = "installed-sav:"

func installedSaveToken(name string) string {
	if strings.HasPrefix(name, localOriginalSavePrefix) || strings.HasPrefix(name, installedSavePrefix) {
		return installedSavePrefix + name
	}
	return name
}

func localOriginalSaveToken(name string) string { return localOriginalSavePrefix + name }

func localOriginalSaveName(token string) (string, bool) {
	if !strings.HasPrefix(token, localOriginalSavePrefix) {
		return "", false
	}
	name := strings.TrimPrefix(token, localOriginalSavePrefix)
	return name, name != "" && name != "." && name != ".." && (IsOriginal(name) || namedSaveStageFile(name)) && name == filepath.Base(name)
}

// drawableLabel substitutes for the runes the load window's font cannot draw.
//
// THE FONT DRAWS A BLANK, NOT A SUBSTITUTE. The window draws through
// ebitenutil.DebugPrintAt, whose atlas is 256 cells indexed by the rune;
// U+2014 resolves to a source rectangle outside it, SubImage intersects to
// empty, and the draw is a degenerate quad. Nothing panics and nothing
// appears, so the row reads "mission 30  tick 176  gold 70" with the
// separators silently gone (1032 adversarial pass 3, F-8, which read the
// mechanism to the leaf after pass 2 described it as junk glyphs; it is not).
//
// ONLY U+2014 IS ATTESTED IN THE CORPUS. The en dash and the ellipsis are
// handled with it because they are the same family and each has one
// unambiguous ASCII spelling; any other rune outside the drawable range
// becomes '?', which is asciiLabel's own choice for its own reason
// (originalsave.go): one mark per rune, so a name's length and shape survive
// and the row stays recognisable beside its neighbours.
//
// A GENUINELY EXTERNAL ORIGINAL SAVE (orig.List(), the install's own
// archives root) DOES NOT COME THROUGH HERE: it is appended straight from
// e.Label a few lines below, never through this function.
func drawableLabel(s string) string {
	drawable := true
	for _, r := range s {
		if r < 0x20 || r >= 0x7f {
			drawable = false
			break
		}
	}
	if drawable {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 0x20 && r < 0x7f:
			b.WriteRune(r)
		case r == '\u2014' || r == '\u2013':
			b.WriteByte('-')
		case r == '\u2026':
			b.WriteString("...")
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// resumeWorld replaces a freshly started mission's world with a saved one (plan
// D-2).
//
// THE WORLD IS UNMARSHALLED INTO THE ONE StartMissionFrom BUILT rather than
// beside it, so every pointer the mission already handed out still names the
// world the driver will run.
//
// sim.CheckSaveForm REFUSES EVERY BYTE FORM THIS BUILD DOES NOT READ.
func resumeWorld(ms *Mission, s *Snapshot, table *mapload.Table) error {
	if ms.World == nil {
		return errors.New("mission started with no world")
	}
	if err := sim.CheckSaveForm(s.World); err != nil {
		return err
	}
	// What the started mission already knows, taken BEFORE the unmarshal
	// replaces it.
	structures := ms.World.Structures()
	freshScript := ms.World.Script()

	if err := ms.World.UnmarshalBinary(s.World); err != nil {
		return fmt.Errorf("save's world half: %w", err)
	}
	mapload.BindFlightInputs(ms.World, table)
	ms.World.ResetLoadedAreaCosts()
	ms.World.RestartInnPasses()
	if !sim.HasStructureBlockingForm(s.World) {
		ms.World.RestoreStructureBlocking(structures)
	}
	if s.Residue.FogVisible != nil {
		b := ms.World.Bounds()
		if s.Residue.FogCols != int(b.Width) || s.Residue.FogRows != int(b.Height) {
			return errors.New("saved visibility belongs to a different map extent")
		}
	}
	if err := restoreActorManifest(ms, s.ActorManifest); err != nil {
		return err
	}
	document := s.SavedDocument
	if document == nil && ms.World.SavedObjects() != nil {
		if err := validateCurrentMissionRegistry(s, ms.World); err != nil {
			return err
		}
	} else if err := restoreSavedDocument(ms, document); err != nil {
		return err
	}
	if err := rebuildActorPeople(ms, table); err != nil {
		return err
	}
	// Current-form saves written by the old linked-item loader need no byte
	// migration. Repair its exact scalar underflow signature in memory and
	// price each affected item from this installation's definition table.
	sim.RepairLegacyLinkedItems(ms.World, func(item sim.ItemInstance) int32 {
		return mapload.RepriceItemInstance(item, table)
	})
	if document == nil {
		sim.RepairLegacyUnitCapacity(ms.World, data.UnitCapacity())
	}
	// Older current-form saves may contain a player command in the retained
	// lifecycle that caused the reported repeated Fire Ball. Preserve at most
	// its first pending release; map-owned AI orders remain retained.
	ms.World.RestoreOneShotPlayerCasts()

	// Old native mission saves contain the old compiled program. Repair only
	// its exact missing-companion signature, preserving execution state and
	// all existing bindings. Original-SAV reconstruction has a separate path.
	if (ms.Number == 30 || ms.Number == 130) && ms.Map != nil {
		refs := campaignScriptRefs(ms.Map, table, ms.Party, ms.Number)
		if refs.HasCompanion {
			// The old program built every node; so does this compile.
			refs.Companion, refs.HasCompanion, refs.Roster = 0, false, false
			if legacy, _, err := mapload.FirstGameScript.Compile(ms.Map, refs); err == nil {
				ms.World.RestoreScriptBindings(legacy, freshScript)
			}
		}
	}
	keepScriptBindings(ms, table)
	return nil
}

// liveDriver records which driver a save would reach (plan D-4).
//
// IT KEEPS THE MISSION'S OWN SLICE AND NO LONGER A COPY OF IT (1005 round 2,
// seventh pass, R1). party here is Mission.Party — the very slice the running
// mission writes through: switchInventorySubject and rearm both raise
// PartyMember.WeaponMaterialized on it (world.go), and openMission seeds it.
// Taking mapload.OwnParty's deep copy meant Snapshot (resume.go) wrote the
// party AS IT STOOD AT THE OPEN, so every mid-mission write to a member record
// was correct in memory and absent from the save: reloading restored a member
// whose starting weapon had never been taken off, and the retired display
// fallback came back with it. mapload.NameParty gives the same stable
// identities OwnParty did, in place, so nothing downstream sees a different
// member id.
func (f *FrontEnd) liveDriver(mw *mapWorld, n int, party []mapload.PartyMember) {
	releaseWorldAudio(f.runtimeAudio(), f.activateLive(f.campaign(), mw, f.missionIdentity(n), party))
}

// LiveWorld is the world of the open map screen, a read for a developer tool
// (cmd/savecheck) that shows a shipped mission's save comes back.
func (f *FrontEnd) LiveWorld() (*sim.World, bool) {
	if f.live == nil || f.live.world == nil {
		return nil, false
	}
	return f.live.world, true
}

// LiveApplication is the open map screen's application state, the same
// value SAVE records, for a developer tool with no window (cmd/savecheck).
func (f *FrontEnd) LiveApplication() (ui.SaveApplicationState, bool) {
	if f.live == nil || f.live.view == nil {
		return ui.SaveApplicationState{}, false
	}
	return f.live.view.SaveApplication(), true
}

// LiveNotice reports the open map screen's own notice state — its text, its
// kind and whether one is open — for a developer tool with no window to read
// one off (cmd/savecheck), the same reason LiveWorld exists. It is what a
// 1032 B3 load disclosure reaches: openLoadNotice (world.go) calls the same
// mw.view.SetDialogue every mission-script dialogue calls, and this reads it
// back through the viewer's own state rather than a second field.
func (f *FrontEnd) LiveNotice() (text string, kind ui.NoticeKind, open bool) {
	if f.live == nil {
		return "", 0, false
	}
	return f.live.view.NoticeState()
}

// NoticePage is one page of an open notice and how it measures against the
// window that draws it: the wrapped lines its text produces, and how many of
// those the window's text area draws.
//
// Produced and Drawn differ only for a page the window CLIPS, which is the
// state 1032's first review found on 51 of the owner's 52 loadable saves and
// which no witness in this tree could see: LiveNotice reports the string that
// was pushed, and a pushed string is complete whatever was drawn.
type NoticePage struct {
	Text     string
	Produced int
	Drawn    int
}

// LiveNoticePages is every page of the notice the open map screen is paging
// through, each measured against that screen's own notice window.
//
// It is LiveNotice's counterpart for the whole notice, for a developer tool
// that reads the installed font's line count (cmd/savecheck).
//
// An empty result means no notice is paging: either none is open, or the one
// that is came out of an event file and is paged by EventPart instead.
func (f *FrontEnd) LiveNoticePages() []NoticePage {
	if f.live == nil || f.live.mission == nil || f.live.view == nil {
		return nil
	}
	pages := f.live.mission.pages
	out := make([]NoticePage, 0, len(pages))
	for _, p := range pages {
		produced, drawn := f.live.view.DialogueClip(p)
		out = append(out, NoticePage{Text: p, Produced: produced, Drawn: drawn})
	}
	return out
}

// LiveParty returns the stable party backing the open real-mission driver. It
// is a deep copy for the same reason NextParty is: savecheck can reconstruct a
// normal mission from an original save's decoded party without gaining a write
// path into the live session.
func (f *FrontEnd) LiveParty() []mapload.PartyMember {
	if f.live == nil {
		return nil
	}
	if f.live.mission != nil {
		return mapload.CloneParty(f.live.mission.party)
	}
	return mapload.CloneParty(f.liveParty)
}

// LiveHeadlessSnapshot is the map-screen projection used by no-window
// developer tools. Keeping the ui.Screen value on this side of the game seam
// lets those tools read the running mission without importing the Client tier.
func (f *FrontEnd) LiveHeadlessSnapshot() HeadlessState {
	return f.HeadlessSnapshot(ui.ScreenMap)
}

// LiveDoll reports how the actual map-unit compositor resolves one live actor.
// It is read-only developer evidence for original-save equipment restoration:
// the same installed archive, figure identity and composeUnitFigure routine the
// visible map uses, reduced to digests so no game image is written or returned.
func (f *FrontEnd) LiveDoll(entity uint32) (LiveDollEvidence, bool) {
	if f.live == nil || f.live.world == nil {
		return LiveDollEvidence{}, false
	}
	id := sim.EntityID(entity)
	fig, ok := f.live.figures[id]
	if !ok {
		return LiveDollEvidence{}, false
	}
	slots, ok := f.live.world.Equipped(id)
	if !ok {
		return LiveDollEvidence{}, false
	}
	return composeDollEvidence(f.live.archive(), slots, f.live.drawnFigure(id, fig)), true
}

// LiveHealFeedback counts fixed-anchor and target-bound showers and their
// decoded records. It reads presentation state without advancing a rebuild.
func (f *FrontEnd) LiveHealFeedback() (bursts, sprites int) {
	if f.live == nil {
		return 0, 0
	}
	bursts, sprites = len(f.live.healBursts), len(f.live.healSpriteDraws())
	for _, el := range f.live.markElements {
		if el.Transient && f.live.markTargetPresent(el) {
			bursts++
			for _, m := range f.live.markDraws(el.Entity, f.live.effectTileSize(el.Entity)) {
				if m.Mark.Record == el.Picture && m.Sheet.Frame(m.Mark.Phase) != nil {
					sprites++
				}
			}
		}
	}
	return bursts, sprites
}

// LiveAdvance runs the open map screen's own logic tick n times, unpaced,
// through advanceTicks.
//
// IT IS THE DRIVER'S TICK AND NOT THE FRAME'S. mw.paced is gated on a wall
// clock, so a tool calling it in a loop advances nothing at all — which is
// exactly what the first run of cmd/savecheck did, and is why this exists as a
// named reader rather than as a loop in the tool.
func (f *FrontEnd) LiveAdvance(n int) {
	if f.live == nil {
		return
	}
	f.live.advanceTicks(n, nil)
}

// LiveAdvanceCasts is LiveAdvance with the applied-cast observations returned
// to a no-window developer instrument. It runs the exact driver tick and merely
// copies the per-tick observations that the map renderer already consumed.
func (f *FrontEnd) LiveAdvanceCasts(n int) []sim.CastEvent {
	if f.live == nil {
		return nil
	}
	var out []sim.CastEvent
	f.live.advanceTicks(n, func(events []sim.CastEvent) {
		out = append(out, events...)
	})
	return out
}

// LiveDamage and LiveKill are the script's health write, for real-mission
// no-window witnesses; LiveKill writes -1. The write lands at once, between
// ticks, and shares no code with the map's diagnostic affect key.
func (f *FrontEnd) LiveDamage(entity uint32, amount int32) {
	if f.live == nil || amount <= 0 {
		return
	}
	_ = f.live.world.HeadlessDamage(sim.EntityID(entity), amount)
}

func (f *FrontEnd) LiveKill(entity uint32) {
	if f.live == nil {
		return
	}
	e, ok := f.live.world.Entity(sim.EntityID(entity))
	if !ok || e.Dead() {
		return
	}
	_ = f.live.world.HeadlessDamage(e.ID, e.HP+1)
}

// LiveAutocast submits the same canonical toggle command as the spellbook's
// right-click route. It is used by savecheck to arm shipped Heal in a loaded
// mission without mutating the entity from the client/tool tier.
func (f *FrontEnd) LiveAutocast(entity uint32, spell uint16) {
	if f.live == nil {
		return
	}
	f.live.pending = append(f.live.pending, sim.Autocast(sim.EntityID(entity), sim.SpellID(spell)))
}

// LiveOrder issues one move order into the open map screen, which is what marks
// an entity COMMANDED — the residue field whose loss is behavioural. A tool
// needs it to have something for the round trip to carry.
func (f *FrontEnd) LiveOrder(entity uint32, x, y int) {
	if f.live == nil {
		return
	}
	f.live.enqueue(entity, x, y)
}

// LiveExplored is how many cells of the open map screen's explored plane are
// explored, and how many the plane holds.
//
// IT IS LiveWorld'S SHAPE AND EXISTS FOR LiveWorld'S REASON. `go test ./...` is
// green with no install, so the only place a plane restored from a SHIPPED
// save can be counted against the file that carried it is a tool pointed at a
// real one. It reads the plane the map screen is actually drawing from, not the
// bytes the restore was handed, which is what makes it a check of the restore
// rather than of the decode.
func (f *FrontEnd) LiveExplored() (set, total int) {
	if f.live == nil || f.live.fog == nil {
		return 0, 0
	}
	for _, v := range f.live.fog.explored {
		if v != 0 {
			set++
		}
	}
	return set, len(f.live.fog.explored)
}

// LiveCommanded is how many entities the open map screen has been ordered to
// move, which is the residue field whose loss is behavioural rather than
// cosmetic. It is LiveWorld's shape and exists for LiveWorld's reason.
func (f *FrontEnd) LiveCommanded() int {
	if f.live == nil {
		return 0
	}
	return len(f.live.commanded)
}

// CampaignProgressEvidence is the read-only campaign projection exposed to
// no-window developer tools. It contains no install bytes or presentation art.
type CampaignProgressEvidence struct {
	Restored    bool
	Main        int
	Selected    int
	Children    []int
	Announced   []int
	InnMission  []int
	ShopMission []int
	TCMission   []int
	Documents   int
	Markers     []int
	MissionTime uint32
}

// LiveCampaignProgress reports the campaign state installed behind the live
// mission. A fresh campaign reports Restored false.
func (f *FrontEnd) LiveCampaignProgress() CampaignProgressEvidence {
	if f == nil || f.Town == nil || f.Town.progress == nil {
		return CampaignProgressEvidence{}
	}
	p := f.Town.progress
	out := CampaignProgressEvidence{
		Restored: true, Main: p.main.mission, Selected: p.selected,
		InnMission:  append([]int(nil), p.innMission...),
		ShopMission: append([]int(nil), p.shopMission...),
		TCMission:   append([]int(nil), p.tcMission...), Documents: len(f.Town.documents),
		Markers: p.selectedMarkers(), MissionTime: p.missionTime,
	}
	if p.main.announced {
		out.Announced = append(out.Announced, p.main.mission)
	}
	for _, child := range p.children {
		out.Children = append(out.Children, child.mission)
		if child.announced {
			out.Announced = append(out.Announced, child.mission)
		}
	}
	sortInts(out.Children)
	sortInts(out.Announced)
	return out
}

// LiveCompleteCampaign runs the same campaign-completion method the map
// driver's win continuation calls, without synthesizing an outcome. It exists
// for static/headless lawful-install witnesses that need to inspect the loaded
// campaign transition without controlling a desktop window.
func (f *FrontEnd) LiveCompleteCampaign() (int, string, error) {
	if f == nil || f.live == nil || f.live.world == nil || f.liveMission <= 0 {
		return 0, "", errors.New("no live campaign mission")
	}
	ids := []sim.EntityID(nil)
	if f.live.mission != nil {
		ids = append(ids, f.live.mission.ids...)
	}
	party := f.liveParty
	var roster map[sim.EntityID]mapload.PartyMember
	if f.live.mission != nil {
		party = f.live.mission.party
		if f.live.mission.state != nil {
			roster = f.live.mission.state.Start.Roster
		}
	}
	next, line := f.FinishMissionWithRoster(f.liveMission, party, f.live.world, ids, roster)
	if next < 0 {
		return 0, line, errors.New(line)
	}
	return next, line, nil
}

// addedBesideRoster is what w's other actors and kept bodies wear in added
// places.
func addedBesideRoster(w *sim.World, party []sim.EntityID, roster map[sim.EntityID]mapload.PartyMember) (live, bodies map[sim.EntityID][]sim.Position) {
	add := func(to *map[sim.EntityID][]sim.Position, id sim.EntityID, list []sim.Position) {
		if len(list) == 0 {
			return
		}
		if *to == nil {
			*to = map[sim.EntityID][]sim.Position{}
		}
		(*to)[id] = list
	}
	for _, e := range w.Entities() {
		if _, held := roster[e.ID]; !held && !slices.Contains(party, e.ID) {
			add(&live, e.ID, w.Positions(e.ID))
		}
	}
	for _, body := range w.DeadBodies() {
		add(&bodies, body.ID, body.Positions)
	}
	return live, bodies
}
