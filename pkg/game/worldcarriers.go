package game

import (
	"maps"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

// worldCarrier is one family of state a SAV carries. home names the state
// it lives in. Each hook is one step of the family; a nil hook is a step the
// family does not take here. capture copies onto a Snapshot what the World's
// byte form does not carry. decode puts the family on a World from one
// record, keyed by the record it reads. absence edits a SAVE's World copy
// before any document writer reads it and reports whether it applied.
// transform derives the family again on a loaded World, seat puts it into the
// World a mission starts with, keyed by the start it runs at, and writer
// writes it into the document at its stage.
type worldCarrier struct {
	home      string
	capture   func(live *sim.World, s *Snapshot)
	decode    map[carrierRecord]func(c carrierDecode) error
	absence   func(w *sim.World) bool
	transform func(c carrierLoad)
	seat      map[carrierSeatPoint]func(c carrierSeat) error
	// brings says the seat gives what a player of a session brings: an entry
	// into a running map runs it for the one who enters.
	brings bool
	writer func(c carrierSave) error
	stage  carrierStage
	// build runs inside the generated document builder, keyed by its point.
	build map[carrierBuildPoint]func(c carrierBuild) error
	// town moves the family between the town and its saved forms, keyed by
	// the point it runs at.
	town map[carrierTownPoint]func(c carrierTown) error
	// detach copies the family onto the mission the autosave writes from.
	detach func(c carrierDetach)
}

// carrierDetach is what a detach step reads and writes: the live mission and
// the copy the autosave writes from.
type carrierDetach struct {
	live     *Mission
	detached *Mission
}

// carrierRecord is the record a decode reads, and so the point it runs at.
type carrierRecord uint8

const (
	// snapshotRecord is a SAVE's captured Snapshot, decoded onto its World
	// copy before the document writers read it.
	snapshotRecord carrierRecord = iota
	// archiveLiving is an original LOAD's archive walk, once the living
	// actors are admitted.
	archiveLiving
	// archiveDead is an original LOAD's dead actor records, once the living
	// actors are restored.
	archiveDead
	// documentRecord is the SAV document a LOAD binds to its World.
	documentRecord
	// actionsRecord is the engine's actions leaf a LOAD restores, once the
	// session head is restored.
	actionsRecord
	// fileRecord is a SAV file's decoded document, as a LOAD keeps it.
	fileRecord
	// materialRecord is a SAVE's Snapshot as the World-built document
	// replaces its loaded one.
	materialRecord
	// identityRecord is the actions leaf's actor identities, once the absent
	// Players are matched. The identity remap runs here, once.
	identityRecord
	// terminalRecord is the actions leaf's terminal actors, inside the
	// identity remap once the World's actor identities are restored.
	terminalRecord
	// selectionRecord is the actions leaf before the continuation is
	// restored; orderRecord follows it.
	selectionRecord
	orderRecord
	// tokenRecord is the actions leaf once the native actor bases are
	// restored.
	tokenRecord
	// cellRecord is the actions leaf once the script program is restored.
	cellRecord
	// heldRecord is a LOAD's SAV document once the mission holds it and its
	// World holds the loaded record.
	heldRecord
	// entryRecord is an original LOAD's mission document once the spell book
	// walk resumes, before the restored Groups are counted.
	entryRecord
	// numbersRecord is a mission file's rows of numbers, once its units have
	// the numbers they had.
	numbersRecord
)

// carrierDecode is what a decode reads: the World it decodes onto and the
// record of its point. A field the point does not have is nil.
type carrierDecode struct {
	w       *sim.World
	s       *Snapshot
	ms      *Mission
	src     *originalSource
	report  *OriginalSaveResume
	state   *SnapshotSAVDocument
	actions *currentActionData
	// ids are the numbers of numbersRecord by those LOAD gave first.
	ids map[sim.EntityID]sim.EntityID
	// terminal is the terminal actor rows of terminalRecord.
	terminal []sim.CurrentTerminalActor
	// table is the definition table an original LOAD reads the second game's
	// kill-grade block through.
	table *mapload.Table
}

// carrierStage is the point of the document producer a writer runs at.
type carrierStage uint8

const (
	// keysStage runs after the document keys are complete.
	keysStage carrierStage = iota
	// lateStage runs after the mod mark and the clamps.
	lateStage
	// graphStage runs on the mission document's graph, after the actor
	// motion and before the removed native bases are projected.
	graphStage
	// recordStage runs on the mission document's graph once every projection
	// that writes an actor's fields has run.
	recordStage
	// graftStage runs on the mission document once the World effect order
	// is written, before the terrain.
	graftStage
)

// carrierSeatPoint is the mission start a seat runs at.
type carrierSeatPoint uint8

const (
	// entrySeat is a mission door's entry, seatWorld.
	entrySeat carrierSeatPoint = iota
	// lineSeat is the mission AdvanceLine starts with no door. It takes the
	// between-mission purse the door installs and nothing else.
	lineSeat
	// settleSeat is a mission door's settle, once the driver is open: the
	// state a resume restores on top of it.
	settleSeat
	// driverSeat is a mission door's driver, just opened and before settleSeat.
	driverSeat
	// turnSeat is a network session's map once its turn schedule is bound.
	turnSeat
	carrierSeatPoints
)

// carrierBuildPoint is the point of the generated document builder a build
// step runs at.
type carrierBuildPoint uint8

const (
	// seatBuild is the builder made, before any key is reserved.
	seatBuild carrierBuildPoint = iota
	// keysBuild is once the World's keys are reserved, before any key is
	// minted.
	keysBuild
	// joinBuild is once the retained keys are claimed.
	joinBuild
	// deadRecordBuild is each dead record, once its dead tuple is written.
	deadRecordBuild
	// playerBuild is each Player record, before its name is written.
	playerBuild
	// effectsBuild is once the projectile leaves are written.
	effectsBuild
	// absentDeadBuild is each dead record whose body the World holds as no
	// entity, once its dead record is built.
	absentDeadBuild
)

// carrierBuild is what a build step reads: the builder, the SAVE's Snapshot
// and World, at deadRecordBuild and absentDeadBuild the dead record, its
// body and its mission, and at playerBuild the Player's current ID and the
// name its record takes.
type carrierBuild struct {
	b      *generatedDocumentBuilder
	s      *Snapshot
	w      *sim.World
	ms     *Mission
	record *sav.DocumentRecordData
	body   sim.OriginalDeadRecord
	player uint32
	name   *string
}

// carrierTownPoint is the point a town step runs at.
type carrierTownPoint uint8

const (
	// townCapture copies the town's family onto a captured Snapshot.
	townCapture carrierTownPoint = iota
	// townRestore puts a Snapshot's family on the town it restores.
	townRestore
	// townArchive puts an original city file's family on the town.
	townArchive
	// townCarry keeps on the town what the ended mission's World holds.
	townCarry
	// townWrite writes a Snapshot's family into its city document.
	townWrite
	// townWin keeps on the town what a won mission's World holds, at the win
	// alone: a mission left, lost or restarted takes no such step.
	townWin
	// townMarked puts the mod mark's globals on the town an original file decodes to.
	townMarked
	// townGuestReturn puts back the globals a guest's stash LOAD replaced.
	townGuestReturn
	// townWinRefused puts back the globals a refused win had entered.
	townWinRefused
	// townPlays adds what the stash kept of those who leave it to play.
	townPlays
)

// carrierTown is what a town step reads. A field the point does not have is
// nil.
type carrierTown struct {
	t      *Town
	s      *Snapshot
	w      *sim.World
	player *sav.Record
	doc    *sav.DocumentData
	// table is the definition table an original city LOAD reads the second
	// game's kill-grade block through.
	table *mapload.Table
	// rows are a second-game town file's rows beside its records.
	rows *currentTownRows
	// won is the mod mission whose map the won mission of townWin played.
	won *mod.Mission
	// roster is the person roster of the won mission of townWin.
	ids    []sim.EntityID
	roster map[sim.EntityID]mapload.PartyMember
	// n is the won mission number of townWin, and party the party that
	// played it.
	n     int
	party []mapload.PartyMember
	// pointed reports that a mission has a world-map point.
	pointed func(int) bool
}

// carrierLoad is what a LOAD transform reads: the loaded World, its map, the
// definition table and the Pointer slots of the saved roster, nil once the
// LOAD has set them.
type carrierLoad struct {
	w     *sim.World
	m     *alm.Map
	table *mapload.Table
	slots map[sim.StructureID]int32
}

// carrierSeat is a mission entry: the request, its campaign rules and the
// started mission.
type carrierSeat struct {
	r     missionRequest
	rules *campaignService
	// table is the definition table of entrySeat, whose mod context names
	// the mod that plays the mission.
	table *mapload.Table
	ms    *Mission
	// mw is the opened driver, from driverSeat on.
	mw *mapWorld
	// profile sets the options of turnSeat.
	profile *PersistenceContext
}

// carrierSave is one SAVE's document under construction and its snapshot.
// doc is the finished document of the keys and late stages; state and world
// are the mission graph and the World copy of the graph and record stages. The graft
// stage reads all three: doc is the mission document there.
type carrierSave struct {
	f     *FrontEnd
	s     *Snapshot
	doc   *sav.DocumentData
	state *SnapshotSAVDocument
	world *sim.World
}

// worldCarrierSet is the one set of carriers, in the order each step runs.
// The SAV producer, the LOAD restore and the mission seat run them through
// the functions below and call no hook of a carrier directly.
func worldCarrierSet() []worldCarrier {
	return []worldCarrier{
		{home: "World.LoadedRecord, written by the SAV LOAD restore",
			capture: func(live *sim.World, s *Snapshot) { s.loadedRecord = live.LoadedRecord() },
			decode: map[carrierRecord]func(carrierDecode) error{
				snapshotRecord: func(c carrierDecode) error { c.w.SetLoadedRecord(c.s.loadedRecord); return nil }}},
		{home: "World last struck victims, the active victim word between two strikes",
			capture: func(live *sim.World, s *Snapshot) { s.struck = live.StruckVictims() },
			decode: map[carrierRecord]func(carrierDecode) error{
				snapshotRecord: func(c carrierDecode) error { c.w.SetStruckVictims(c.s.struck); return nil }}},
		{home: "World marks that decide nothing at its tick: old Bless marks and stand-downs, the owners of projectiles",
			capture: func(live *sim.World, s *Snapshot) { s.idleMarks = live.IdleMarks() },
			decode: map[carrierRecord]func(carrierDecode) error{
				snapshotRecord: func(c carrierDecode) error { c.w.SetIdleMarks(c.s.idleMarks); return nil }}},
		{home: "World names of the records its script's compiler left out",
			capture: func(live *sim.World, s *Snapshot) { s.scriptNames = live.ScriptNamesLeftOut() },
			decode: map[carrierRecord]func(carrierDecode) error{
				snapshotRecord: func(c carrierDecode) error { c.w.SetScriptNamesLeftOut(c.s.scriptNames); return nil }}},
		{home: "World held book Spells, the active Spell word past a cast's recovery", stage: lateStage,
			capture: func(live *sim.World, s *Snapshot) { s.heldSpells = live.HeldSpells() },
			decode: map[carrierRecord]func(carrierDecode) error{
				snapshotRecord: func(c carrierDecode) error { c.w.SetHeldSpells(c.s.heldSpells); return nil },
				documentRecord: func(c carrierDecode) error { importHeldSpells(c.w, c.state); return nil }},
			writer: func(c carrierSave) error { return writeHeldSpells(c.doc, c.s.heldSpells) }},
		{home: "the loaded document the mission writers and the generated document builder read",
			decode: map[carrierRecord]func(carrierDecode) error{
				materialRecord: func(c carrierDecode) error { c.s.loadedDocument = c.s.SavedDocument; return nil }},
			build:  map[carrierBuildPoint]func(carrierBuild) error{seatBuild: seatLoadedDocument, joinBuild: joinLoadedActors, playerBuild: keepLoadedPlayerName},
			writer: func(c carrierSave) error { return graftUnknownObjects(c.doc, c.state, c.s.loadedDocument, c.world) }, stage: graftStage},
		{home: "World actor identities of the actions leaf, remapped once",
			decode: map[carrierRecord]func(carrierDecode) error{
				identityRecord: func(c carrierDecode) error {
					ids := map[sim.EntityID]sim.EntityID{}
					if err := restoreCurrentActorIdentities(c.ms, c.actions, ids); err != nil {
						return err
					}
					remapDeadArt(c.ms, ids)
					return nil
				},
				numbersRecord: func(c carrierDecode) error { remapDeadArt(c.ms, c.ids); return nil }}},
		{home: "World kept bodies of dead actors (sim.DeadBody), once their terminal rows and identities are restored",
			decode: map[carrierRecord]func(carrierDecode) error{
				identityRecord: func(c carrierDecode) error { return restoreDeadBodies(c.ms, c.actions, c.table) }}},
		{home: "World terminal actors and their held state (CurrentTerminalActor.held)",
			decode: map[carrierRecord]func(carrierDecode) error{terminalRecord: importCurrentTerminalActors}},
		{home: "World actor actions, with the order words U40 and U5C the loaded record keeps for a body no entity holds",
			writer: func(c carrierSave) error { return projectSavedActorActions(c.state, c.world, c.s.loadedDocument) }, stage: graphStage},
		{home: "World saved spell effects and projectiles",
			absence: leaveUnboundEffectsOut,
			build: map[carrierBuildPoint]func(carrierBuild) error{
				keysBuild: func(c carrierBuild) error {
					return c.b.reserveWorldEffectKeys(worldEffectSource(c.s.SavedDocument), c.w)
				},
				effectsBuild: func(c carrierBuild) error { return c.b.currentWorldEffects(worldEffectSource(c.s.SavedDocument), c.w) }}},
		{home: "a Pointer's UseAmount, the action slot of its record, or of its map placement in an older form",
			transform: func(c carrierLoad) { restorePointerSlots(c.w, c.m, c.table, c.slots) }},
		{home: "World ROM2 scenario state, the second game's Scenario bank",
			seat: map[carrierSeatPoint]func(carrierSeat) error{
				entrySeat: func(c carrierSeat) error { return c.rules.seatWorld(c.r, c.ms) },
				lineSeat:  func(c carrierSeat) error { return c.rules.seatWorld(c.r, c.ms) }}},
		{home: "World weapon sets of the party, whose things carry their marks between missions",
			seat: map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatPartyHandSets}},
		{home: "Live mod settings and the values at campaign entry",
			capture: func(live *sim.World, s *Snapshot) { s.liveFields = live.Rules().LiveFields() },
			decode: map[carrierRecord]func(carrierDecode) error{
				snapshotRecord: func(c carrierDecode) error {
					if len(c.s.liveFields) != 0 {
						c.w.SetRules(c.w.Rules().WithLiveFields(c.s.liveFields, ""))
					}
					return nil
				}},
			seat: map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatLiveEntry, driverSeat: seatLiveEntry, lineSeat: seatLiveEntry},
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture: func(c carrierTown) error { c.s.liveEntry = c.t.liveEntry; return nil },
				townRestore: liveKind.restore, townMarked: liveKind.restore, townGuestReturn: liveKind.restore, townWinRefused: liveKind.restore, townWin: carryLiveEntry}},
		{home: "World mod globals, from the campaign store on the town or the initials of the mod that plays the mission (DIV-5108)",
			seat: map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatModGlobals},
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture:     func(c carrierTown) error { c.s.globals = c.t.globals; return nil },
				townRestore:     globalKind.restore,
				townMarked:      globalKind.restore,
				townGuestReturn: globalKind.restore,
				townWinRefused:  globalKind.restore,
				townWin:         globalKind.carry}},
		{home: "World mod document registers, from the campaign store on the town or a loaded SAV's state, over the registers of the mod that plays the mission",
			seat: map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatModDocuments},
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture:     func(c carrierTown) error { c.s.registers = c.t.registers; return nil },
				townRestore:     registerKind.restore,
				townMarked:      registerKind.restore,
				townGuestReturn: registerKind.restore,
				townWinRefused:  registerKind.restore,
				townWin:         registerKind.carry}},
		{home: "World win of a mod mission whose row names a report, waiting on the town until a talk room plays it (DIV-5771)",
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture:     func(c carrierTown) error { c.s.reports = c.t.reports; return nil },
				townRestore:     restoreModReports,
				townMarked:      restoreModReports,
				townGuestReturn: restoreModReports,
				townWinRefused:  restoreModReports,
				townWin:         carryModReport}},
		{home: "World registry characters a won mod map placed and the win finds not alive, dead in the registry (DIV-6143)",
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture:     func(c carrierTown) error { c.s.dead = slices.Clone(c.t.dead); return nil },
				townRestore:     restoreRegistryDead,
				townMarked:      restoreRegistryDead,
				townGuestReturn: restoreRegistryDead,
				townWinRefused:  restoreRegistryDead,
				townWin:         carryRegistryDead}},
		{home: "what the party paid for the hires its bank holds selected, on the town alone; a waiting party's comes with its bank (DIV-8048)",
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture: carryHireSums,
				townRestore: restoreHireSums,
				townMarked:  restoreHireSums}},
		{home: "the hires a script closed or removed, what the game's cells of the hires do not hold, and whose hire each number is, on the town alone; a waiting party's come with its town",
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture: func(c carrierTown) error {
					c.s.hireMarks, c.s.hireFacts = c.t.hireMarks, c.t.hireFacts
					c.s.hireMods = c.t.hireOwners()
					return nil
				},
				townRestore: func(c carrierTown) error {
					c.t.hireMarks, c.t.hireFacts = c.s.hireMarks, c.s.hireFacts
					c.t.hireMods = c.s.hireMods
					return nil
				},
				townMarked: func(c carrierTown) error {
					c.t.hireMarks, c.t.hireFacts = c.s.hireMarks, c.s.hireFacts
					c.t.hireMods = c.s.hireMods
					return nil
				}}},
		{home: "what the save keeps of mods that are off, on the town alone",
			seat: map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatKeptPart, lineSeat: seatKeptPart},
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture: func(c carrierTown) error { c.s.kept = c.t.kept; return nil },
				townRestore: func(c carrierTown) error { c.t.kept = c.s.kept; return nil },
				townMarked:  func(c carrierTown) error { c.t.kept = c.s.kept; return nil },
				townGuestReturn: func(c carrierTown) error {
					c.t.kept = c.s.kept.with(c.t.kept)
					return nil
				},
				townWinRefused: func(c carrierTown) error { c.t.kept = c.s.kept; return nil },
				townPlays:      func(c carrierTown) error { c.t.kept = c.t.kept.with(c.s.kept); return nil },
				townWin:        func(c carrierTown) error { c.t.kept = c.t.kept.ended(); return nil }}},
		{home: "World character world-map locations, from a win or a join",
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture:     func(c carrierTown) error { c.s.locations = slices.Clone(c.t.locations); return nil },
				townRestore:     restoreCharacterLocations,
				townMarked:      restoreCharacterLocations,
				townGuestReturn: restoreCharacterLocations,
				townWinRefused:  restoreCharacterLocations,
				townWin:         carryCharacterLocations}},
		{home: "World purse of the local Player, unless the loaded record binds the Player purses", brings: true,
			seat: map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatTownPurse, lineSeat: seatTownPurse}},
		{home: "World Player tallies; a loaded record's rows are read and written with its purses", brings: true,
			seat: map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatTownTally, lineSeat: seatTownTally},
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture: func(c carrierTown) error { c.s.tally = c.t.tally; return nil },
				townRestore: func(c carrierTown) error { c.t.tally = c.s.tally; return nil },
				townArchive: func(c carrierTown) error { c.t.tally = archivedPlayerTally(c.player); return nil },
				townCarry:   carryTownTally,
				townWrite:   func(c carrierTown) error { return projectTownTally(c.doc, c.s.tally) }}},
		{home: "a network player's stored game options, on the World by his slot", brings: true,
			seat: map[carrierSeatPoint]func(carrierSeat) error{turnSeat: seatPlayerOptions}},
		{home: "a session player's number, as his colour (Presentation)", brings: true,
			seat: map[carrierSeatPoint]func(carrierSeat) error{driverSeat: seatPlayerNumbers}},
		{home: "World saved Diaries, by owner (sim.CompareSavedDiaryOwners)",
			decode: map[carrierRecord]func(carrierDecode) error{
				archiveLiving: func(c carrierDecode) error {
					return applyOriginalDiaries(c.ms, c.src.diaryPlayerRec, c.src.diaryChars, c.report, c.table)
				},
				documentRecord: func(c carrierDecode) error { return importSavedDiaries(c.ms, c.state) },
				actionsRecord:  func(c carrierDecode) error { settleMarkedDiaries(c.ms.World, c.actions.AbsentDiaries); return nil }},
			seat:   map[carrierSeatPoint]func(carrierSeat) error{entrySeat: seatTownDiaries},
			writer: func(c carrierSave) error { return projectSavedDiaries(c.state, c.world) }, stage: graphStage,
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture: func(c carrierTown) error { c.s.knowledge = slices.Clone(c.t.knowledge); return nil },
				townRestore: func(c carrierTown) error { c.t.knowledge = slices.Clone(c.s.knowledge); return nil },
				townArchive: func(c carrierTown) error {
					c.t.knowledge = c.rows.diary(savedPlayerDiary(c.player, c.table), c.table)
					return nil
				},
				townCarry: carryTownKnowledge,
				townWrite: func(c carrierTown) error { return projectTownKnowledge(c.doc, c.s.knowledge) }}},
		{home: "the campaign's trace flags, on the town between missions", stage: lateStage,
			writer: func(c carrierSave) error { c.s.trace.write(c.doc); return nil },
			town: map[carrierTownPoint]func(carrierTown) error{
				townCapture: func(c carrierTown) error { c.s.trace = c.t.trace; return nil },
				townRestore: func(c carrierTown) error { c.t.trace = c.s.trace; return nil }}},
		{home: "World original dead bodies and their held state",
			decode: map[carrierRecord]func(carrierDecode) error{
				archiveDead: func(c carrierDecode) error {
					art := map[sim.EntityID]uint16{}
					if err := applyOriginalDeadWithOrigins(c.ms, c.src.dead, c.report, c.src.missionDocument, c.src.documentOrigins, c.src.heldDocument, art); err != nil {
						return err
					}
					for id, typeID := range art {
						if c.ms.DeadArt == nil {
							c.ms.DeadArt = map[sim.EntityID]uint16{}
						}
						c.ms.DeadArt[id] = typeID
					}
					return nil
				},
				heldRecord: restoreSavedDeadArt},
			detach: func(c carrierDetach) { c.detached.DeadArt = maps.Clone(c.live.DeadArt) },
			writer: func(c carrierSave) error { return projectDeadActors(c.state, c.world, c.s.loadedDocument) }, stage: graphStage,
			build: map[carrierBuildPoint]func(carrierBuild) error{
				keysBuild:       func(c carrierBuild) error { return c.b.reserveDeadRecordKeys(c.w) },
				deadRecordBuild: retainLoadedDead,
				absentDeadBuild: writeDeadArt}},
		{home: "the loaded record of a dead actor an original's file gave, over the World's values",
			writer: func(c carrierSave) error { return keepLoadedDeadRecords(c.state, c.world, c.s.loadedDocument) }, stage: recordStage},
		{home: "World dead list order, read from the dead-actor roots rootDeadActors writes",
			decode: map[carrierRecord]func(carrierDecode) error{
				entryRecord: func(c carrierDecode) error {
					importSavedDeadList(c.w, c.ms.savedDocument, c.ms.actorRegistry)
					return nil
				}}},
		{home: "town spell-effect owners",
			writer: func(c carrierSave) error {
				if c.s.Mission == 0 {
					finalizeCurrentTownEffectOwners(c.doc)
				}
				return nil
			}},
		{home: "the loaded file's Token Reference misses",
			decode: map[carrierRecord]func(carrierDecode) error{
				fileRecord: func(c carrierDecode) error {
					c.state.ReferenceMisses = loadedTokenReferenceMisses(c.state.Document)
					return nil
				}},
			writer: func(c carrierSave) error {
				if c.s.Mission != 0 && c.s.SavedDocument != nil {
					finalizeLoadedTokenReferences(c.doc, c.s.SavedDocument.ReferenceMisses)
				}
				return nil
			}},
		{home: "object identity absence", writer: func(c carrierSave) error { return finalizeCurrentObjectIdentityAbsence(c.doc) }},
		{home: "order spell absence",
			decode: map[carrierRecord]func(carrierDecode) error{
				orderRecord: func(c carrierDecode) error { return matchCurrentOrderSpellAbsence(c.state.Document, c.actions) }},
			writer: func(c carrierSave) error { return finalizeCurrentOrderSpellAbsence(c.doc) }},
		{home: "spell book selection",
			decode: map[carrierRecord]func(carrierDecode) error{
				selectionRecord: func(c carrierDecode) error {
					return matchCurrentBookSelection(c.state.Document, c.actions, c.table)
				}},
			writer: func(c carrierSave) error { return finalizeCurrentBookSelection(c.doc) }},
		{home: "the hand-over Spell a loaded record was left with", stage: lateStage,
			writer: func(c carrierSave) error { return writeHandOverSpells(c.doc, c.s) }},
		{home: "World carrier absence: cell tails, cell records, motion cells, Sack keys and blocks",
			decode: map[carrierRecord]func(carrierDecode) error{
				actionsRecord: func(c carrierDecode) error {
					return restoreCurrentCarrierAbsence(c.ms.World, c.ms.savedDocument.Document, c.actions)
				}},
			writer: func(c carrierSave) error { return finalizeCurrentCarrierAbsence(c.doc, c.s.World) }},
		{home: "cell plane residue, seated with the cell costs",
			decode: map[carrierRecord]func(carrierDecode) error{cellRecord: restoreCurrentPlaneResidue},
			writer: func(c carrierSave) error { return c.f.finalizeCurrentPlaneResidue(c.doc, *c.s) }},
		{home: "World spell-effect Tokens", stage: lateStage,
			decode: map[carrierRecord]func(carrierDecode) error{
				tokenRecord: func(c carrierDecode) error {
					if err := restoreCurrentWorldEffectTokens(c.ms, c.actions); err != nil {
						return err
					}
					c.ms.World.SetProjectileOwners(c.actions.ProjectileOwners)
					return nil
				}},
			writer: func(c carrierSave) error { return finalizeCurrentWorldEffectTokens(c.doc) }},
		{home: "World session entry, and the item Token T08 it publishes into the loaded record",
			decode: map[carrierRecord]func(carrierDecode) error{
				entryRecord: func(c carrierDecode) error { publishSessionEntry(c.ms); return nil }}},
		{home: "the application state a resume restores, from the loaded record (Presentation)",
			seat: map[carrierSeatPoint]func(carrierSeat) error{settleSeat: settleLoadedApplication}},
	}
}

// seatTownPurse seeds a mission that resumes no saved World with the purse of
// the town, a session with its players' own. Exact Player bindings have
// restored the current Money, which a participant shortcut must not overwrite.
// So was a balance above 32 bits whose word the loaded purse is; it stays.
func seatTownPurse(c carrierSeat) error {
	r, ms := c.r, c.ms
	if r.snap != nil || ms.savedDocument != nil && ms.savedDocument.PlayerPurses != nil {
		return nil
	}
	seats := r.fill.seats
	if len(seats) == 0 {
		if r.initialPurse == nil {
			ms.World.SetBalance(r.fill.localRosterSlot(), int64(r.town.Gold()))
			return nil
		}
		slot := r.fill.localRosterSlot()
		if ms.World.Purse(slot) == *r.initialPurse {
			return nil
		}
		seats = []seatRecord{{slot: slot, purse: sim.GoldFromWord(*r.initialPurse)}}
	}
	for _, s := range seats {
		ms.World.SetBalance(s.slot, s.purse)
	}
	return nil
}

// seatModGlobals gives the mission the globals the mod that plays it
// declares, each at the value a loaded SAV restored for its id, else at the
// campaign store's value, else at its initial; a map outside a mod sees none.
// The store changes only at a win, so a restart seats the entry values again.
func seatModGlobals(c carrierSeat) error {
	if c.table == nil {
		return nil
	}
	m := c.r.town.missionIdentity(c.r.n, tableMissions(c.table)).mapMission()
	stored := c.r.town.modGlobals()
	plays, values := "", map[int32]int32{}
	if m != nil {
		plays = m.Mod
	}
	for i, f := range mapload.TableRules(c.table).LiveFields() {
		if f.Global != 0 && f.Mod != plays {
			values[int32(i)] = campaignValue(sim.Rules{}, nil, stored, mapload.PartyMember{}, f)
		}
	}
	c.ms.World.SetCampaignGlobals(plays, values)
	if m == nil {
		return nil
	}
	held := c.ms.World.ScriptGlobals()
	var list []sim.ScriptGlobal
	for _, g := range c.table.Mods.Globals.Of(m.Mod) {
		v := globalOf(stored, m.Mod, g)
		if i := slices.IndexFunc(held, func(h sim.ScriptGlobal) bool { return h.ID == g.ID }); i >= 0 {
			v = held[i].Value
		}
		list = append(list, sim.ScriptGlobal{ID: g.ID, Value: v})
	}
	return c.ms.World.SeatScriptGlobals(list)
}

// seatModDocuments gives the mission the document registers the mod that
// plays it declares, each with its folder's code and the state a loaded SAV
// restored for its id, else the campaign store's, else empty; a map outside
// a mod holds none. The opens and the entries read count per mission: only a
// loaded SAV restores them; the campaign store gives the entries held.
func seatModDocuments(c carrierSeat) error {
	if c.table == nil {
		return nil
	}
	m := c.r.town.missionIdentity(c.r.n, tableMissions(c.table)).mapMission()
	if m == nil {
		return nil
	}
	held := c.ms.World.DocumentRegisters()
	counted := registersHoldState(held)
	if !counted {
		held = c.r.town.modRegisters()[m.Mod]
	}
	// A fresh start adds the entries the row's adjust gives.
	var gifts [][2]int32
	if c.r.fresh() {
		for _, a := range c.r.adjust {
			for _, g := range a.Documents {
				if register, entry, ok := mod.DocumentGift(g); ok && entry != 0 {
					gifts = append(gifts, [2]int32{register, entry})
				}
			}
		}
	}
	var list []sim.DocumentRegister
	for _, r := range c.table.Mods.Documents.Of(m.Mod) {
		folder, ok := mapload.Folder(c.table, m.Mod, r.ID, 0)
		if !ok {
			continue
		}
		seat := sim.DocumentRegister{ID: r.ID, Code: folder.Code}
		for _, e := range r.Entries {
			seat.Declared = append(seat.Declared, e.ID)
		}
		var h sim.DocumentRegister
		if i := slices.IndexFunc(held, func(h sim.DocumentRegister) bool { return h.ID == r.ID }); i >= 0 {
			h = held[i]
		}
		for _, e := range seat.Declared {
			if slices.Contains(h.Held, e) || slices.Contains(gifts, [2]int32{r.ID, e}) {
				seat.Held = append(seat.Held, e)
			}
			if counted && slices.Contains(h.Read, e) {
				seat.Read = append(seat.Read, e)
			}
		}
		if counted {
			seat.Opened = h.Opened
		}
		list = append(list, seat)
	}
	return c.ms.World.SeatDocumentRegisters(list)
}

// seatTownDiaries gives a fresh mission the Player's Diary the town's knowledge
// carries and those its members bring. Every other owner keeps the Diary the
// World's start made for him.
func seatTownDiaries(c carrierSeat) error {
	if !c.r.fresh() {
		return nil
	}
	rows := slices.Concat(c.r.town.knowledgeDiaries(), keptDiaries(c.ms))
	if len(rows) == 0 {
		return nil
	}
	for _, held := range c.ms.World.SavedDiaries() {
		if !slices.ContainsFunc(rows, func(d sim.SavedDiary) bool { return d.Owner == held.Owner }) {
			rows = append(rows, held)
		}
	}
	slices.SortFunc(rows, func(a, b sim.SavedDiary) int { return sim.CompareSavedDiaryOwners(a.Owner, b.Owner) })
	c.ms.World.SetSavedDiaries(rows)
	return nil
}

// settleMarkedDiaries brings the actor Diaries of an older engine SAV to the
// rule a mission start follows. That SAV holds one for every party Human and
// marks those its World did not hold: an untouched marked one stays only with
// an actor that takes a Diary. A file without marks is bound as it is.
func settleMarkedDiaries(w *sim.World, marks []currentAbsentDiary) {
	if len(marks) == 0 {
		return
	}
	w.SetSavedDiaries(slices.DeleteFunc(w.SavedDiaries(), func(d sim.SavedDiary) bool {
		if !d.Owner.IsActor() || len(d.Entries) != 0 ||
			!slices.ContainsFunc(marks, func(m currentAbsentDiary) bool { return m.Owner == d.Owner }) {
			return false
		}
		e, live := w.Entity(d.Owner.Actor)
		return !live || !w.TakesDiary(e)
	}))
}

// seatLoadedDocument gives the generated document builder the document the
// mission's bodies were loaded from.
func seatLoadedDocument(c carrierBuild) error {
	c.b.loaded = c.s.SavedDocument.bodyRecords()
	return nil
}

// joinLoadedActors joins each actor to its loaded record by the identity the
// record holds. The identity is read to join, as a cell record's key is; a
// cell key can name a body another actor stands on. A key the World holds for
// a structure, the terrain or a dead actor stays theirs. No minted key takes
// a joined one.
func joinLoadedActors(c carrierBuild) error {
	w, b := c.w, c.b
	held := map[uint32]bool{currentTerrainKey(w): true}
	if rows, _, present := w.SavedStructures(); present {
		for _, row := range rows {
			held[row.SourceKey] = true
		}
	}
	for _, d := range w.OriginalDeadActors() {
		held[d.Source.Identity] = true
	}
	b.joined = map[sim.EntityID]uint32{}
	l := c.s.SavedDocument
	if l == nil || l.Document == nil {
		return nil
	}
	join := func(id sim.EntityID, object archiveIndex) {
		if object != 0 && int(object) <= len(l.Document.Objects) {
			if key, _ := savedStructureValue(&l.Document.Objects[object-1], "Identity"); key != 0 && !held[key] {
				b.joined[id], b.currentKeys[key] = key, true
			}
		}
	}
	// A departed actor's record is bound by the actions leaf alone.
	departed, err := currentTerminalActorBindings(l, w)
	if err != nil {
		return err
	}
	for id, object := range departed {
		join(id, object)
	}
	for _, a := range l.Actors {
		join(a.EntityID, a.ObjectIndex)
	}
	return nil
}

// retainLoadedDead writes onto a dead record what its loaded record keeps and
// the World does not hold: the retained values and the spellbook.
func retainLoadedDead(c carrierBuild) error {
	s := c.body.Source
	if err := c.b.retainDeadValues(c.record, s); err != nil {
		return err
	}
	return c.b.retainDeadBook(c.record, s)
}

// keepLoadedPlayerName gives a Player record the name its loaded record
// holds, over the name the map or the party gives it.
func keepLoadedPlayerName(c carrierBuild) error {
	if saved, present := currentPlayerName(c.s.SavedDocument, c.player); present {
		*c.name = saved
	}
	return nil
}

// restoreSavedDeadArt gives each dead body no map unit placed the art type
// its loaded record holds in T0E.
func restoreSavedDeadArt(c carrierDecode) error {
	ms := c.ms
	if ms.savedDocument == nil || ms.savedDocument.Document == nil {
		return nil
	}
	for _, dead := range ms.World.OriginalDeadActors() {
		if _, bound := ms.World.Entity(dead.ID); bound || dead.Current.Stage == finishedCorpseStage && dead.Source.MapUnitID != 0 {
			continue
		}
		for i := range ms.savedDocument.Document.Objects {
			record := &ms.savedDocument.Document.Objects[i]
			if record.Class != savedActorClass(dead.Source.Class) {
				continue
			}
			key, err := savedStructureValue(record, "Identity")
			if err != nil || key != dead.Source.Identity {
				continue
			}
			typeID, err := savedStructureValue(record, "T0E")
			if err == nil {
				if ms.DeadArt == nil {
					ms.DeadArt = map[sim.EntityID]uint16{}
				}
				ms.DeadArt[dead.ID] = uint16(typeID)
			}
		}
	}
	return nil
}

// remapDeadArt moves each dead body's art to its remapped actor ID.
func remapDeadArt(ms *Mission, ids map[sim.EntityID]sim.EntityID) {
	if ms.DeadArt == nil {
		return
	}
	art := make(map[sim.EntityID]uint16, len(ms.DeadArt))
	for id, v := range ms.DeadArt {
		art[ids[id]] = v
	}
	ms.DeadArt = art
}

// writeDeadArt writes into a dead record whose body the World holds as no
// entity the art type its mission keeps for the body.
func writeDeadArt(c carrierBuild) error {
	if typeID, present := c.ms.DeadArt[c.body.ID]; present {
		mustSetValue(c.record, "T0E", uint32(typeID))
	}
	return nil
}

// importCurrentTerminalActors puts the actions leaf's terminal actor rows in
// the World, which holds each row by its held rule.
func importCurrentTerminalActors(c carrierDecode) error {
	if len(c.terminal) == 0 {
		return nil
	}
	return c.ms.World.ImportCurrentTerminalActors(c.terminal)
}

// restoreCurrentPlaneResidue seats the cell plane residue that matches the
// loaded document and the current cell costs its actions leaf carries. A cell
// whose cost the writer saved takes that cost; every other cell keeps the cost
// the LOAD derived from the map (DIV-6475).
func restoreCurrentPlaneResidue(c carrierDecode) error {
	residue, err := matchingCurrentPlaneResidue(c.ms.savedDocument.Document, c.actions.CellPlaneResidue)
	if err != nil {
		return err
	}
	return c.ms.World.RestoreCurrentCellCosts(c.actions.CellCosts, residue...)
}

// settleLoadedApplication restores, on the opened driver, the application
// state of a native resume or of the loaded document, and the action view of
// an original LOAD.
func settleLoadedApplication(c carrierSeat) error {
	r, ms, mw := c.r, c.ms, c.mw
	var application *SnapshotApplicationState
	if r.snap != nil {
		application = r.snap.ApplicationState
	}
	if err := mw.restoreApplicationState(application, r.snap == nil && r.prepare != nil && ms.savedDocument != nil && ms.savedDocument.Document != nil); err != nil {
		return err
	}
	if r.snap == nil && r.prepare != nil {
		if err := mw.restoreOriginalActionView(); err != nil {
			return err
		}
		mw.takeScreen(ms.screen)
		mw.seedRestoredRuns()
		mw.stampAfterLoad()
		mw.takeWaiting(ms.waiting)
		ms.waiting, ms.screen = nil, nil
	}
	if !r.fresh() && len(mw.world.ActiveEffects()) != 0 {
		mw.syncEffectMarks(false)
		mw.view.SetEntities(mw.entityDraws())
	}
	return nil
}

// carryTownKnowledge keeps the local Player's Diary the mission ended with,
// so the next mission entered from the town opens with it.
func carryTownKnowledge(c carrierTown) error {
	if c.t == nil || c.w == nil {
		return nil
	}
	c.t.knowledge = nil
	for _, d := range c.w.SavedDiaries() {
		// An untouched Diary is no knowledge (savedPlayerDiary).
		if d.Owner.Player && !d.Untouched() {
			c.t.knowledge = []sim.SavedDiary{d}
		}
	}
	return nil
}

// knowledgeDiaries is the Diary a fresh mission starts with: none before a
// mission has been won in this campaign.
func (t *Town) knowledgeDiaries() []sim.SavedDiary {
	if t == nil {
		return nil
	}
	return t.knowledge
}

// projectTownKnowledge writes the town's carried Diary into the local
// Player's Diary record of a city document, over the record's own Self. A
// town with no carried Diary leaves the record as the producer built it.
func projectTownKnowledge(doc *sav.DocumentData, knowledge []sim.SavedDiary) error {
	var carried *sim.SavedDiary
	for i := range knowledge {
		if knowledge[i].Owner.Player {
			carried = &knowledge[i]
		}
	}
	if carried == nil {
		return nil
	}
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Player" {
			continue
		}
		participant, err := savedStructureValue(r, "Participant")
		if err != nil {
			return err
		}
		if participant != 0 {
			continue
		}
		for j := range r.Inline {
			if r.Inline[j].Record.Class != "Diary" {
				continue
			}
			next, err := sav.ProjectDocumentDiary(r.Inline[j].Record, savDiaryOf(*carried))
			if err != nil {
				return err
			}
			r.Inline[j].Record = next
		}
	}
	return nil
}

// savedPlayerDiary is the local Player's Diary a loaded city file carries, as
// the town's carried Diary. An all-default Diary carries no knowledge and
// leaves the town without one.
func savedPlayerDiary(player *sav.Record, table *mapload.Table) []sim.SavedDiary {
	d, ok, err := sav.PlayerDiary(player)
	if err != nil {
		return nil
	}
	if !ok {
		if grades, found := killGradeDiary(player, table); found {
			return []sim.SavedDiary{grades}
		}
		return nil
	}
	saved := savedDiaryOf(sim.SavedDiaryOwner{Player: true}, d)
	if saved.Untouched() {
		return nil
	}
	return []sim.SavedDiary{saved}
}

// captureWorldCarriers copies onto a captured Snapshot what the live World's
// byte form does not carry.
func captureWorldCarriers(live *sim.World, s *Snapshot) {
	for _, c := range worldCarrierSet() {
		if c.capture != nil {
			c.capture(live, s)
		}
	}
}

// decodeWorldCarriers puts on a SAVE's World copy what its snapshot carried
// beside the byte form. A snapshot decode does not fail.
func decodeWorldCarriers(s Snapshot, w *sim.World) {
	_ = decodeWorldCarriersFrom(snapshotRecord, carrierDecode{w: w, s: &s})
}

// decodeWorldCarriersFrom runs each decode that reads the record from, in
// row order.
func decodeWorldCarriersFrom(from carrierRecord, c carrierDecode) error {
	for _, carrier := range worldCarrierSet() {
		if decode := carrier.decode[from]; decode != nil {
			if err := decode(c); err != nil {
				return err
			}
		}
	}
	return nil
}

// leaveAbsentCarriersOut applies each absence rule to a SAVE's World copy and
// reports whether any applied.
func leaveAbsentCarriersOut(w *sim.World) bool {
	applied := false
	for _, c := range worldCarrierSet() {
		if c.absence != nil && c.absence(w) {
			applied = true
		}
	}
	return applied
}

// transformWorldCarriers derives each family a LOAD derives again.
func transformWorldCarriers(c carrierLoad) {
	for _, carrier := range worldCarrierSet() {
		if carrier.transform != nil {
			carrier.transform(c)
		}
	}
}

// seatsRequest is the request of a seat run outside a start: it holds the
// seats alone.
func seatsRequest(seats []seatRecord) missionRequest {
	var r missionRequest
	r.fill.seats = seats
	return r
}

// seatWorldCarriers runs each seat of the mission start at, in row order.
func seatWorldCarriers(at carrierSeatPoint, c carrierSeat) error {
	for _, carrier := range worldCarrierSet() {
		if seat := carrier.seat[at]; seat != nil {
			if err := seat(c); err != nil {
				return err
			}
		}
	}
	return nil
}

// seatEntrant gives a running map what the player who enters it brings, the
// one seat of c: every seat a start gives its players, in row order.
func seatEntrant(c carrierSeat) error {
	for _, carrier := range worldCarrierSet() {
		for at := entrySeat; carrier.brings && at < carrierSeatPoints; at++ {
			if seat := carrier.seat[at]; seat != nil {
				if err := seat(c); err != nil {
					return err
				}
				break // a seat run at two starts is one step
			}
		}
	}
	return nil
}

// buildWorldCarriers runs each build step of the builder point at, in row
// order.
func buildWorldCarriers(at carrierBuildPoint, c carrierBuild) error {
	for _, carrier := range worldCarrierSet() {
		if build := carrier.build[at]; build != nil {
			if err := build(c); err != nil && (c.s == nil || c.s.salvage.refuses(err)) {
				return err
			}
		}
	}
	return nil
}

// seatTownCarriers runs each town step of the point at, in row order.
func seatTownCarriers(at carrierTownPoint, c carrierTown) error {
	for _, carrier := range worldCarrierSet() {
		if step := carrier.town[at]; step != nil {
			if err := step(c); err != nil {
				return err
			}
		}
	}
	return nil
}

// detachWorldCarriers runs each detach step, in row order.
func detachWorldCarriers(c carrierDetach) {
	for _, carrier := range worldCarrierSet() {
		if carrier.detach != nil {
			carrier.detach(c)
		}
	}
}

// writeWorldCarriers runs the document writers of one stage.
func writeWorldCarriers(c carrierSave, stage carrierStage) error {
	for _, carrier := range worldCarrierSet() {
		if carrier.writer != nil && carrier.stage == stage {
			if err := carrier.writer(c); c.s.salvage.refuses(err) {
				return err
			}
		}
	}
	return nil
}

// loadedRecordOf is the kind of record a SAV LOAD restores a World from.
func loadedRecordOf(state *SnapshotSAVDocument) sim.LoadedRecord {
	switch {
	case state == nil:
		return sim.NoLoadedRecord
	case state.Document == nil:
		return sim.LoadedWithoutDocument
	}
	return sim.LoadedDocument
}

// townGlobals is the mod globals field, written here only.
func townGlobals(t *Town) *modGlobalStore { return &t.globals }

// townRegisters is the mod registers field.
func townRegisters(t *Town) *modRegisterStore { return &t.registers }
