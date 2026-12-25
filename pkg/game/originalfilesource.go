package game

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// originalFileSource is one place an original file states a value the game
// adopts: a between-mission file's Player groups, a mission's application
// state. A rule that differs between the sources is a column every row
// carries, so a repair to reading or identity has one row to go to and the
// callers name a phase, never a game. A column the source does not state is
// nil. The second game's actor graph and session are the full inputs; the
// first game's city and Player are the same inputs in reduced form.
type originalFileSource struct {
	name string
	// townHolds is this row's test of a between-mission file; the first row
	// that holds is the town's group source, and none holding is no source.
	townHolds func(originalTownInputs) bool
	// townGroups reads the groups the town adopts.
	townGroups func(originalTownInputs) ([]cityLiveGroup, error)
	// missionHolds is this row's test of a mission LOAD at the read moment,
	// after the import has bound the file's actors.
	missionHolds func(*originalSource) bool
	// readApplication is the row's read of the mission's application state
	// at that moment.
	readApplication    func(*originalSource, *Mission) (*fileApplication, error)
	captureHolds       func(*mapWorld) bool
	captureApplication func(*mapWorld) (OriginalStateData, error)
	adoptMission       func(*originalSource, *Mission)
}

// originalTownInputs is what a between-mission LOAD states about its file
// when it chooses a group source.
type originalTownInputs struct {
	src          *originalSource
	session      *CampaignSession
	hasCurrent   bool
	cityDocument originalCityDocument
	cityErr      error
	actions      *currentActionData
	party        []mapload.PartyMember
	chars        []sav.Character
}

// originalFileSources is the table: one row per source, in the order a load
// tries them.
func originalFileSources() []originalFileSource {
	return []originalFileSource{
		{
			name:      "current SAV document",
			townHolds: func(in originalTownInputs) bool { return in.hasCurrent && in.cityErr == nil },
			townGroups: func(in originalTownInputs) ([]cityLiveGroup, error) {
				if p, ok := in.cityDocument.(interface{ Data() sav.CityData }); ok {
					return cityGroupsFromCurrent(p.Data(), in.actions), nil
				}
				return nil, nil
			},
		},
		{
			name:      "file session and actor graph",
			townHolds: func(in originalTownInputs) bool { return in.src.campaign.fileSession != nil },
			townGroups: func(in originalTownInputs) ([]cityLiveGroup, error) {
				graph, err := in.src.sf.ActorGraph()
				if err != nil {
					return nil, fmt.Errorf("original between-mission save: %w", err)
				}
				return cityGroupsFromGraph(graph, in.party, in.chars), nil
			},
		},
		{
			name:      "city provenance",
			townHolds: func(in originalTownInputs) bool { return !in.hasCurrent },
			townGroups: func(in originalTownInputs) ([]cityLiveGroup, error) {
				loaded := in.session.originalCity.snapshot()
				if loaded != nil && loaded.Unavailable == "" {
					return cityGroupsFromLoaded(in.party, loaded), nil
				}
				// The file's Groups list their actors without that record
				// (SAV-GRPLOAD-560). A file whose graph does not read keeps none.
				graph, err := in.src.sf.ActorGraph()
				if err != nil {
					return nil, nil
				}
				return cityGroupsFromGraph(graph, in.party, in.chars), nil
			},
		},
		{
			name:         "file state store",
			missionHolds: func(src *originalSource) bool { return src.fileView && src.missionDocument.Document == nil },
			readApplication: func(src *originalSource, ms *Mission) (*fileApplication, error) {
				store, present, err := src.sf.StateData()
				if err != nil || !present {
					return nil, err
				}
				rows := savedBookRows(data.SpellPresentationOf(ms.World.SpellGame()).BookRows, store)
				origin := applicationOrigin{store: store, rows: rows, wordSelection: src.sf.WordSelection()}
				return origin.read(ms.World, func() (map[uint32]uint32, error) { return sourceBoundActorIDs(ms.World), nil })
			},
		},
		{
			name: "captured mission document",
			captureHolds: func(mw *mapWorld) bool {
				return (mw.applicationState == nil || mw.applicationState.LocalOnly) && mw.mission != nil && mw.mission.state != nil && mw.mission.state.savedDocument != nil && mw.mission.state.savedDocument.Document != nil
			},
			captureApplication: func(mw *mapWorld) (OriginalStateData, error) {
				origin := documentApplicationOrigin(mw.mission.state.savedDocument.Document)
				return origin.withHeld(mw.heldApplication(origin.rows)).stateIn(mw.world)
			},
		},
		{
			name: "building caster list",
			adoptMission: func(src *originalSource, ms *Mission) {
				applyOriginalBuildingCasters(ms, src.campaign.actions, src.virtualCasters)
			},
		},
		{
			// A SAV holds no Outpost field (R2-SESSION-502); a load builds
			// each Outpost the map gave in its loaded state.
			name: "Outposts",
			adoptMission: func(_ *originalSource, ms *Mission) {
				if ms != nil && ms.World != nil {
					ms.World.AdoptLoadedOutposts()
				}
			},
		},
	}
}

// adoptTownGroups is the between-mission LOAD's adoption of the town's groups
// from the source the table chooses for its file.
func (s *CampaignSession) adoptTownGroups(in originalTownInputs) error {
	s.Town.cityGroups, s.Town.cityGroupsLoaded = nil, true
	row := originalTownSource(in)
	if row == nil {
		return nil
	}
	groups, err := row.townGroups(in)
	if err != nil {
		return err
	}
	s.Town.cityGroups = groups
	return nil
}

// originalTownSource is the first row of the table holding for a
// between-mission file; nil where the file states no group source.
func originalTownSource(in originalTownInputs) *originalFileSource {
	for _, row := range originalFileSources() {
		if row.townHolds != nil && row.townHolds(in) {
			return &row
		}
	}
	return nil
}

// readMissionApplication is the read moment of a mission LOAD: the source the
// table names reads the application state the first frame later adopts.
func (src *originalSource) readMissionApplication(ms *Mission) error {
	for _, row := range originalFileSources() {
		if row.missionHolds == nil || !row.missionHolds(src) {
			continue
		}
		app, err := row.readApplication(src, ms)
		if err != nil {
			return err
		}
		ms.fileApplication = app
		return nil
	}
	return nil
}

func (src *originalSource) adoptMissionState(ms *Mission) {
	for _, row := range originalFileSources() {
		if row.adoptMission != nil {
			row.adoptMission(src, ms)
		}
	}
}

// applicationOrigin is where a saved application state is read: a state
// store, the book rows its Pressed index counts in, and whether its selection
// is the word array. A mission file's store (the file state store row) and an
// original save's decoded document (documentApplicationOrigin) are its two
// instances; err is an origin that could not be stated.
type applicationOrigin struct {
	store         sav.DocumentStateData
	rows          []uint16
	wordSelection bool
	held          *OriginalStateData
	err           error
}

// withHeld names what a running map held before the load: a store of either
// game keeps it for each of sav.OptionalLeaves it lacks.
func (o applicationOrigin) withHeld(held OriginalStateData) applicationOrigin {
	o.held = &held
	return o
}

// unstatedApplication is what a program that holds nothing gives for the
// leaves a store may lack.
func unstatedApplication() OriginalStateData {
	return OriginalStateData{Speed: int32(terrain.DefaultSpeedIndex), Pressed: -1, ShowHP: 1, FlyingHP: 1, ShowTimeFlow: 1, Formation: 1}
}

// heldApplication is what the running map holds of the leaves a store may
// lack; rows are the book rows a pressed spell is counted in.
func (mw *mapWorld) heldApplication(rows []uint16) OriginalStateData {
	held := unstatedApplication()
	held.Speed = int32(nearestOriginalSpeed(mw.clock.Period()))
	if mw.world != nil {
		held.Formation = int32(mw.formationSetting())
	}
	if mw.view == nil {
		return held
	}
	now := mw.view.SaveApplication()
	held.ShowHP, held.FlyingHP, held.ShowTimeFlow = boolToInt32(now.ShowHealth), boolToInt32(now.FlyingHP), boolToInt32(now.TimeFlow)
	held.ViewX, held.ViewY = int32(math.Round(now.ViewX)), int32(math.Round(now.ViewY))
	if now.PressedSpell != 0 {
		held.Pressed = int32(slices.Index(rows, uint16(now.PressedSpell)))
	}
	return held
}

// applicationField is one integer leaf of a saved application state.
type applicationField struct {
	path  string
	value *int32
}

// applicationFields are the option, panel and view leaves of state.
func applicationFields(state *OriginalStateData) []applicationField {
	return []applicationField{
		{"/GameOptions/Wimpy", &state.Wimpy}, {"/GameOptions/ShowHP", &state.ShowHP},
		{"/GameOptions/FlyingHP", &state.FlyingHP}, {"/GameOptions/Formation", &state.Formation},
		{sav.SpeedPath, &state.Speed}, {"/GameOptions/ShowTimeFlow", &state.ShowTimeFlow},
		{"/Inventory/IsOpen", &state.InventoryOpen}, {"/SpellBook/IsOpen", &state.BookOpen},
		{"/SpellBook/Pressed", &state.Pressed}, {"/View/X", &state.ViewX}, {"/View/Y", &state.ViewY},
	}
}

// fill gives state the held value of each leaf in unstated.
func (state *OriginalStateData) fill(unstated []string, held OriginalStateData) {
	held.Speed = int32(terrain.ClampSpeedIndex(int(held.Speed)))
	values := applicationLeaves(held)
	for _, f := range applicationFields(state) {
		if slices.Contains(unstated, f.path) {
			*f.value = values[f.path]
		}
	}
}

// unstatedLeaves are the optional leaves store lacks.
func unstatedLeaves(store sav.DocumentStateData) ([]string, error) {
	var out []string
	for _, path := range sav.OptionalLeaves {
		if _, present, err := store.ReadLeaf(path); err != nil {
			return nil, err
		} else if !present {
			out = append(out, path)
		}
	}
	return out, nil
}

// leavesOut reports that the file ms was loaded from lacks the leaf path.
func (ms *Mission) leavesOut(path string) bool {
	switch {
	case ms == nil:
		return false
	case ms.fileApplication != nil:
		return slices.Contains(ms.fileApplication.unstated, path)
	case ms.savedDocument == nil || ms.savedDocument.Document == nil:
		return false
	}
	_, present, err := ms.savedDocument.Document.State.ReadLeaf(path)
	return err == nil && !present
}

// documentApplicationOrigin is an original save's decoded document as an
// application origin: its book rows and its profile's selection.
func documentApplicationOrigin(doc *sav.DocumentData) applicationOrigin {
	if doc == nil {
		return applicationOrigin{err: fmt.Errorf("original application document is absent")}
	}
	prof, err := sav.ProfileNamed(doc.Game)
	if err != nil {
		return applicationOrigin{err: err}
	}
	return applicationOrigin{store: doc.State, rows: savedBookRows(gameBookRows(base.Game(doc.Game)), doc.State), wordSelection: prof.WordSelection()}
}

// read is the one reader of a saved application state for a World: the
// origin's application leaves, then the runtime ID of each actor (ids) and
// structure its selection may name.
func (o applicationOrigin) read(w *sim.World, ids func() (map[uint32]uint32, error)) (*fileApplication, error) {
	raw, err := o.stateIn(w)
	if err != nil {
		return nil, err
	}
	actors, err := ids()
	if err != nil {
		return nil, err
	}
	var unstated []string
	if o.held == nil {
		if unstated, err = unstatedLeaves(o.store); err != nil {
			return nil, err
		}
	}
	return &fileApplication{raw: raw, rows: o.rows, ids: actors, structures: applicationStructureIDs(w), unstated: unstated}, nil
}

// stateIn is state as World w takes its groups: an engine document names no
// game, so the World decides.
func (o applicationOrigin) stateIn(w *sim.World) (OriginalStateData, error) {
	state, err := o.state()
	if err == nil && w != nil && !w.KeepsEveryGroup() {
		keepLastGroup(&state.Groups)
	}
	return state, err
}

// state reads the application leaves of the origin's store.
func (o applicationOrigin) state() (OriginalStateData, error) {
	if o.err != nil {
		return OriginalStateData{}, o.err
	}
	store, rows, wordSelection := o.store, o.rows, o.wordSelection
	var state OriginalStateData
	unstated, err := unstatedLeaves(store)
	if err != nil {
		return state, err
	}
	if len(unstated) != 0 {
		held := unstatedApplication()
		if o.held != nil {
			held = *o.held
		}
		state.fill(unstated, held)
	}
	for _, leaf := range applicationFields(&state) {
		if slices.Contains(unstated, leaf.path) {
			continue
		}
		value, err := readStateLeaf(store, leaf.path, 2)
		if err != nil {
			return state, err
		}
		*leaf.value = value.Int32
	}
	selection, err := originalSelectionState(store, wordSelection)
	if err != nil {
		return state, err
	}
	if len(selection) > 1<<16 {
		return state, fmt.Errorf("original application selection exceeds 65536 actors")
	}
	// A repeated id is checked against the actors that carry it when the
	// selection is bound (applicationSelection).
	state.Selection = selection
	for n := range state.Groups {
		group, _, err := originalObjectIDs(store, sav.ObjectGroupPath(n), wordSelection)
		if err != nil {
			return state, err
		}
		if len(group) > 1<<16 {
			return state, fmt.Errorf("original application group %d exceeds 65536 actors", n)
		}
		state.Groups[n] = group
	}
	if _, err := pressedSpellID(rows, state.Pressed); err != nil {
		return state, err
	}
	return state, nil
}

// keepLastGroup leaves each id in the last group that lists it: the first
// game's reader writes one group number on a unit, group by group (SAV-1487).
// The second game keeps a unit in every group that lists it (R2-ENGINE-3087).
func keepLastGroup(groups *[sav.ObjectGroups][]uint32) {
	last := map[uint32]int{}
	for n, ids := range groups {
		for _, id := range ids {
			last[id] = n
		}
	}
	for n, ids := range groups {
		groups[n] = slices.DeleteFunc(ids, func(id uint32) bool { return last[id] != n })
	}
}

// originalSelectionState reads Objects/Selection, which every store holds.
func originalSelectionState(store sav.DocumentStateData, wordSelection bool) ([]uint32, error) {
	selection, present, err := originalObjectIDs(store, "/Objects/Selection", wordSelection)
	if err == nil && !present {
		err = fmt.Errorf("original application is missing /Objects/Selection")
	}
	return selection, err
}

// originalObjectIDs reads one list of runtime IDs of Objects. The first
// game's is an int array; the second game's word-array reader admits an int
// array as each dword's low word and a scalar int as one word, its low byte
// (R2-ENGINE-4202). Other record kinds stay refused.
func originalObjectIDs(store sav.DocumentStateData, path string, words bool) ([]uint32, bool, error) {
	value, present, err := store.ReadLeaf(path)
	if err != nil || !present {
		return nil, false, err
	}
	if words {
		list, err := sav.StateWordWords(value)
		if err != nil {
			return nil, true, fmt.Errorf("original application has ambiguous or invalid %s: %w", path, err)
		}
		out := make([]uint32, len(list))
		for i, word := range list {
			out[i] = uint32(word)
		}
		return out, true, nil
	}
	if value, err = readStateLeaf(store, path, 6); err != nil {
		return nil, true, err
	}
	out := make([]uint32, len(value.Bytes)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(value.Bytes[4*i:])
	}
	return out, true, nil
}

// sourceBoundActorIDs is the runtime ID of each living actor a mission file's
// import bound to a source record.
func sourceBoundActorIDs(w *sim.World) map[uint32]uint32 {
	ids := map[uint32]uint32{}
	for _, e := range w.Entities() {
		if e.Alive() && e.SourceBinding.Class >= 1 && e.SourceBinding.Class <= 3 {
			ids[uint32(e.ID)] = e.SourceBinding.RuntimeID
		}
	}
	return ids
}

// Actor bindings keep runtime IDs distinct from saved addresses and object
// indices. DIV-1184 records the selection policy.
func applicationActorIDs(doc *sav.DocumentData, bindings []SnapshotSAVActor, world *sim.World) (map[uint32]uint32, error) {
	if doc == nil || world == nil {
		return nil, fmt.Errorf("application selection needs a document and World")
	}
	entities := make(map[sim.EntityID]sim.Entity)
	for _, e := range world.Entities() {
		entities[e.ID] = e
	}
	actions, err := readCurrentActions(doc)
	if err != nil {
		return nil, err
	}
	coordinates := map[uint16]struct {
		Entity sim.EntityID
		Value  sim.ActorRuntimeCoordinate
	}{}
	if actions != nil {
		for _, binding := range actions.Bindings {
			value, present := actions.Values[binding.ID]
			if binding.Structure || binding.Missing || !present || !value.SourceBound || value.RuntimeID == nil {
				continue
			}
			if _, duplicate := coordinates[binding.Object]; duplicate {
				return nil, fmt.Errorf("application selection repeats a current runtime coordinate")
			}
			coordinates[binding.Object] = struct {
				Entity sim.EntityID
				Value  sim.ActorRuntimeCoordinate
			}{binding.ID, *value.RuntimeID}
		}
	}
	byEntity := make(map[uint32]uint32, len(bindings))
	seenObjects := make(map[uint16]bool, len(bindings))
	for _, binding := range bindings {
		if binding.Retired {
			continue
		}
		if binding.ObjectIndex == 0 || int(binding.ObjectIndex) > len(doc.Objects) || seenObjects[binding.ObjectIndex] {
			return nil, fmt.Errorf("application selection has an invalid or repeated actor object binding")
		}
		e, exists := entities[binding.EntityID]
		record := &doc.Objects[binding.ObjectIndex-1]
		if !exists || !currentActorRecordMatches(world, e, *record) {
			return nil, fmt.Errorf("application selection actor %d has no exact live binding", binding.EntityID)
		}
		id, err := savedStructureValue(record, "RuntimeID")
		if err != nil {
			return nil, fmt.Errorf("application selection actor %d has no runtime ID: %w", binding.EntityID, err)
		}
		if e.SourceBinding.Class != 0 && id != e.SourceBinding.RuntimeID {
			coordinate, ok := coordinates[binding.ObjectIndex]
			if !ok || coordinate.Entity != binding.EntityID || coordinate.Value.Wire != id || coordinate.Value.Value != e.SourceBinding.RuntimeID || coordinate.Value.Wire > 65535 {
				return nil, fmt.Errorf("application selection actor %d disagrees with its source runtime ID", binding.EntityID)
			}
		}
		if _, duplicate := byEntity[uint32(binding.EntityID)]; duplicate {
			return nil, fmt.Errorf("application selection repeats native actor %d", binding.EntityID)
		}
		byEntity[uint32(binding.EntityID)] = id
		seenObjects[binding.ObjectIndex] = true
	}
	return byEntity, nil
}

// firstFrameSourceOf is the one builder of a mission's first-frame source:
// the decoded document of an original save, else the application a mission
// file's state store gave at LOAD; nil where the mission has neither.
func firstFrameSourceOf(ms *Mission, original bool) *firstFrameSource {
	switch {
	case ms == nil:
		return nil
	case original:
		return &firstFrameSource{document: ms.savedDocument}
	case ms.fileApplication != nil:
		return &firstFrameSource{loaded: ms.fileApplication}
	}
	return nil
}

// cityGroupsFromLoaded is the live membership of a town loaded from an
// original file: each loaded group with the party members it held, in loaded
// order, resolved through the provenance's identity bindings. It is nil when
// the provenance is unavailable.
func cityGroupsFromLoaded(party []mapload.PartyMember, loaded *SnapshotOriginalCity) []cityLiveGroup {
	if loaded == nil || loaded.Unavailable != "" {
		return nil
	}
	source := loaded.Document
	boundTo := map[uint32]string{}
	for _, b := range loaded.Bindings {
		if !b.SetAside {
			boundTo[b.Identity] = b.PartyID
		}
	}
	member := map[string]bool{}
	for _, p := range party {
		member[p.ID] = true
	}
	byActor := map[uint16]string{}
	for i := range source.Objects {
		if source.Objects[i].Unit == nil {
			continue
		}
		identity, ok := cityTokenIdentity(source.Objects[i].Unit.Token)
		if !ok {
			continue
		}
		if id := boundTo[identity]; member[id] {
			byActor[uint16(i+1)] = id
		}
	}
	return cityGroupsOver(loadedPlayerGroups(source), byActor)
}

// cityGroupsFromGraph is the live membership of a town loaded from a file
// whose city has no first-game records: each group of the hero's Player with
// the party members its actors are, an actor named by its identity key
// through chars, which parallels party.
func cityGroupsFromGraph(graph sav.SavedActorGraph, party []mapload.PartyMember, chars []sav.Character) []cityLiveGroup {
	if len(party) != len(chars) {
		return nil
	}
	byIdentity := map[uint32]int{}
	for i, c := range chars {
		byIdentity[c.Key] = i
	}
	var key uint32
	byArchive := map[uint16]string{}
	for _, a := range graph.Actors {
		i, ok := byIdentity[a.Identity]
		if !ok {
			continue
		}
		byArchive[a.ArchiveIndex] = party[i].ID
		if party[i].StartingHero {
			key = a.Owner.Key
		}
	}
	var groups []sav.CityGroupData
	for _, g := range graph.Groups {
		if key != 0 && g.Owner.Key == key {
			groups = append(groups, sav.CityGroupData{Words20: g.Words, Raw80: g.AI[:], Words3c: g.AIWords,
				Actors: g.Members, F1c: g.Selector, F40: g.Reference.Key, F44: g.Owner.Key})
		}
	}
	return cityGroupsOver(loadedGroups(key, groups), byArchive)
}

// cityGroupsFromCurrent is the live membership of a town loaded from a current
// SAV: each saved group with the party members its actors are bound to. The
// binding is the document's own, so it holds with or without original
// provenance.
func cityGroupsFromCurrent(city sav.CityData, a *currentActionData) []cityLiveGroup {
	if a == nil {
		return nil
	}
	entityID := make(map[sim.EntityID]string, len(a.Party))
	for _, p := range a.Party {
		entityID[p.Entity] = string(p.ID)
	}
	objectID := map[uint16]string{}
	for _, b := range a.Bindings {
		if id, ok := entityID[b.ID]; ok && !b.Structure && !b.Missing {
			objectID[b.Object] = id
		}
	}
	return cityGroupsOver(loadedPlayerGroups(city), objectID)
}

// applicationCurrentRaw is app as saved leaves, with Pressed a slot of rows.
func applicationCurrentRaw(app *SnapshotApplicationState, rows []uint16) (OriginalStateData, error) {
	if app == nil {
		return OriginalStateData{}, worldSaveUnsupportedf("current application state is absent")
	}
	if err := validateApplicationState(app); err != nil {
		return OriginalStateData{}, err
	}
	out, now, base := app.Original, app.View, app.Baseline
	// Preserve full source domains while their native interpretation is unchanged.
	if now.ShowHealth != base.ShowHealth {
		out.ShowHP = boolToInt32(now.ShowHealth)
	}
	if now.FlyingHP != base.FlyingHP {
		out.FlyingHP = boolToInt32(now.FlyingHP)
	}
	if now.TimeFlow != base.TimeFlow {
		out.ShowTimeFlow = boolToInt32(now.TimeFlow)
	}
	if now.InventoryOpen != base.InventoryOpen {
		out.InventoryOpen = boolToInt32(now.InventoryOpen)
	}
	if now.SpellBookOpen != base.SpellBookOpen {
		out.BookOpen = boolToInt32(now.SpellBookOpen)
	}
	if now.PeriodUS != terrain.SpeedIndexPeriod(int(out.Speed)) {
		out.Speed = int32(nearestOriginalSpeed(now.PeriodUS))
	}
	out.ViewX, out.ViewY = originalViewOrigin(now.ViewX, now.ViewY)
	if err := validateShortcut(0, ui.Shortcut{Spell: now.PressedSpell}); err != nil {
		return out, worldSaveUnsupportedf("current spell %d has no book index", now.PressedSpell)
	}
	out.Pressed = int32(bookSlotOf(now.PressedSpell, rows))
	return out, nil
}
