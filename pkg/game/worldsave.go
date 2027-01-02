package game

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// worldSaveUnsupportedError reports a missing representation or invalid binding.
type worldSaveUnsupportedError struct{ reason string }

func (e *worldSaveUnsupportedError) Error() string {
	return "current world SAV unavailable: " + e.reason
}
func worldSaveUnsupportedf(format string, args ...any) error {
	return &worldSaveUnsupportedError{fmt.Sprintf(format, args...)}
}

// fresh selects the scoped native block-plane projection and initial repairs.
func currentWorldDocument(s Snapshot, fresh bool, tables ...*mapload.Table) (sav.DocumentData, error) {
	var table *mapload.Table
	if len(tables) != 0 {
		table = tables[0]
	}
	if err := validatePendingGameOptions(s.Residue.PendingGameOptions); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	fail := func(reason string) (sav.DocumentData, error) {
		return sav.DocumentData{}, worldSaveUnsupportedf("%s", reason)
	}
	if s.Mission == 0 || len(s.World) == 0 {
		return fail("one mission World is required")
	}
	state, err := cloneSavedDocument(s.SavedDocument)
	if err != nil {
		return sav.DocumentData{}, err
	}
	if state == nil {
		return fail("never-imported worlds have no source-backed constructors")
	}
	if state.Document == nil {
		return fail(state.Unavailable)
	}
	difficulty, err := campaignDifficulty(int64(s.Difficulty))
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	writeDifficulty(state.Document, campaignOf(s.game), difficulty)
	var world sim.World
	if err = world.UnmarshalBinary(s.World); err != nil {
		return sav.DocumentData{}, err
	}
	decodeWorldCarriers(s, &world)
	actions, err := readCurrentActions(state.Document)
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if actions != nil {
		if err := retireCurrentAreaDocument(&Mission{World: &world, savedDocument: state}, actions.NativeAreas, actions.NativeDeliveries); s.salvage.refuses(err) {
			return sav.DocumentData{}, err
		}
	}
	policy := world.CurrentPolicy()
	policy.Ghost = s.ghost
	if len(tables) != 0 {
		policy.KeepSpellDeviations(mapload.SpellRules(tables[0]))
	}
	if err := armCarriedSpellGraph(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := rootDeadActors(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	// Recompute supported fields from World even when a caller supplies an old
	// retained Document. Bindings, not equal field values, select each object.
	state, err = snapshotSavedDocument(&Mission{World: &world, savedDocument: state, salvage: s.salvage, Start: mapload.Start{ConstructionTable: table}}, fresh)
	if err != nil {
		return sav.DocumentData{}, fmt.Errorf("capture current document: %w", err)
	}
	if err := projectCurrentPartyActorFields(state, &world, s, table); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := retireCurrentActors(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, fmt.Errorf("retire current actors: %w", err)
	}
	if state.GroupBindings == nil {
		return fail("current Group/Player bindings are absent")
	}
	// A Group graph the projection cannot bind keeps the loaded document's
	// Groups; GroupBindings.Unavailable names that gap.
	if state.PlayerPurses == nil {
		return fail("current purse bindings are absent")
	}
	if err := projectDeadActorContainers(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectItems(state, &world, tables...); s.salvage.refuses(err) {
		return sav.DocumentData{}, fmt.Errorf("project current holdings: %w", err)
	}
	// An effect the projection cannot bind keeps its loaded record or is left
	// out; ActorEffects and WorldEffects Unavailable name it (DIV-6677).
	if err := sav.SetNativeRandomState(&state.Document.State, world.RandomState()); s.salvage.refuses(err) {
		return fail(err.Error())
	}
	if err := projectActionClocks(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectMotion(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := writeWorldCarriers(carrierSave{s: &s, state: state, world: &world}, graphStage); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectRemovedNativeBasis(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	terminalBindings, err := currentTerminalActorBindings(state, &world)
	if s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	removed := map[uint32]bool{}
	for _, object := range terminalBindings {
		key, _ := savedStructureValue(&state.Document.Objects[object-1], "Identity")
		removed[key] = true
	}
	for _, a := range state.Actors {
		if a.Retired || a.ObjectIndex == 0 || int(a.ObjectIndex) > len(state.Document.Objects) {
			continue
		}
		if e, ok := world.Entity(a.EntityID); ok && e.CorpseRemoved() && e.Decay == sim.DecayFallen {
			key, _ := savedStructureValue(&state.Document.Objects[a.ObjectIndex-1], "Identity")
			removed[key] = true
		}
	}
	if err := projectCrossingProgress(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectCurrentCastWire(state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := writeWorldCarriers(carrierSave{s: &s, state: state, world: &world}, recordStage); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	state.Document.World.Session.Results = world.ScriptRegisters()
	for i := range state.Document.Objects {
		r := &state.Document.Objects[i]
		if r.Class == "Player" {
			participant, _ := savedStructureValue(r, "Participant")
			if participant == 0 {
				savedObjectSetValue(r, "Outcome", uint32(world.Outcome()))
			}
		}
	}
	// Group/root reindexing also moves actor bindings used by selection.
	s.SavedDocument = state
	if err := projectApplicationState(state.Document, s, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	doc := *state.Document
	if err := projectCurrentActions(&doc, state, &world, s, table, policy); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectCurrentCreatureSpells(&doc, state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectCurrentWithdrawalThresholds(&doc, state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if s.CampaignState {
		campaign, err := sav.ProjectDocumentCampaign(doc, s.Campaign)
		if s.salvage.refuses(err) {
			return sav.DocumentData{}, err
		} else if err == nil {
			doc = campaign
		}
	}
	if err := projectNativeAreas(&doc, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectNativeSpellDeliveries(&doc, state, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := projectWorldEffectOrder(&doc, &world); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	if err := writeWorldCarriers(carrierSave{s: &s, doc: &doc, state: state, world: &world}, graftStage); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	projectCurrentTerrain(&doc, &world, fresh)
	if err := projectTerminalActorRegistry(&doc, removed); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	// Bind the next checkpoint to this exact projected document.
	doc, permutation, err := sav.ReindexDocumentData(doc)
	if err != nil {
		return sav.DocumentData{}, err
	}
	state.Document = &doc
	if err := remapSavedSackDocument(state, permutation); s.salvage.refuses(err) {
		return sav.DocumentData{}, err
	}
	return doc, nil
}

// Source archive indices bind the import once. Current dead records retain a
// unique source key after their entity has been removed; never join by
// MapUnitID, value equality, or the local object number. A key with two roots
// binds the last; a key with none has no root and the body is not written.
func currentDeadSourceRoot(state *SnapshotSAVDocument, d sim.OriginalDeadRecord) (*sav.DocumentRecordData, error) {
	if index := currentDeadSourceIndex(state, d); index != 0 {
		return &state.Document.Objects[index-1], nil
	}
	return nil, nil
}

func currentDeadSourceIndex(state *SnapshotSAVDocument, d sim.OriginalDeadRecord) (index archiveIndex) {
	for _, root := range state.Document.DeadActors {
		if root == 0 || int(root) > len(state.Document.Objects) {
			continue
		}
		r := &state.Document.Objects[root-1]
		if key, _ := savedStructureValue(r, "Identity"); key == d.Source.Identity && root > index {
			index = root
		}
	}
	return index
}

func projectDeadContainer(r *sav.DocumentRecordData, d sim.OriginalDeadRecord) {
	if d.Source.ContainerPresent {
		savedObjectSetValue(r, "HasInventory", 1)
		savedObjectSetValue(r, "Inventory1C", d.Source.ContainerTail[0])
		savedObjectSetValue(r, "Inventory20", d.Source.ContainerTail[1])
	} else {
		savedObjectSetValue(r, "HasInventory", 0)
		r.Values = slices.DeleteFunc(r.Values, func(v sav.DocumentValueData) bool { return v.Name == "Inventory1C" || v.Name == "Inventory20" })
		r.Counts = slices.DeleteFunc(r.Counts, func(v sav.DocumentCountData) bool { return v.Name == "Inventory" })
		r.RefSlots = slices.DeleteFunc(r.RefSlots, func(v sav.DocumentRefsData) bool { return v.Name == "Inventory" })
	}
}

func projectDeadActorContainers(state *SnapshotSAVDocument, world *sim.World) error {
	for _, d := range world.OriginalDeadActors() {
		r, err := currentDeadSourceRoot(state, d)
		if err != nil {
			return err
		}
		if r == nil {
			continue
		}
		projectDeadContainer(r, d)
	}
	return nil
}

// finishedCorpseStage is the stage a finished body keeps; its RuntimeID is 0.
const finishedCorpseStage = 5

// keepLoadedDeadRecords gives each dead actor an original's file gave the
// fields of his loaded record (keepLoadedFields), after every projection that
// writes an actor's fields from the World. One that died in play keeps of his
// loaded record only the words the World does not hold (keepLoadedBodyWords).
func keepLoadedDeadRecords(state *SnapshotSAVDocument, world *sim.World, loaded *SnapshotSAVDocument) error {
	for _, d := range world.OriginalDeadActors() {
		r, err := currentDeadSourceRoot(state, d)
		if err != nil {
			return err
		}
		if r == nil {
			continue
		}
		if err := keepLoadedBodyWords(r, loaded); err != nil {
			return err
		}
		if source := loadedDeadRoot(r, loaded); source != nil {
			if err := keepLoadedFields(r, source, d.Source); err != nil {
				return err
			}
		}
	}
	return nil
}

func projectDeadActors(state *SnapshotSAVDocument, world *sim.World, loaded *SnapshotSAVDocument) error {
	for _, d := range world.OriginalDeadActors() {
		r, err := currentDeadSourceRoot(state, d)
		if err != nil {
			return err
		}
		if r == nil {
			continue
		}
		c := d.Current
		for _, v := range []sav.DocumentValueData{
			{Name: "Stage", Value: uint32(c.Stage)},
			{Name: "Health", Value: uint32(uint16(c.HP))},
			{Name: "RuntimeID", Value: c.RuntimeID},
			{Name: "U6C", Value: uint32(uint8(c.Timer))},
			{Name: "U40", Value: d.Source.References[4]},
		} {
			savedObjectSetValue(r, v.Name, v.Value)
		}
		projectDeadContainer(r, d)
		p, err := savedMotionRaw(r, "Block12", 12)
		if err != nil {
			return err
		}
		p[0], p[1], p[2], p[3], p[4], p[5] = byte(c.Cell), byte(c.Cell>>8), byte(c.Cell), byte(c.Cell>>8), c.FineX, c.FineY
		binary.LittleEndian.PutUint32(p[8:], d.Source.TerrainKey)
	}
	terminalBindings, err := currentTerminalActorBindings(state, world)
	if err != nil {
		return err
	}
	for _, terminal := range world.CurrentTerminalActors() {
		object, bound := terminalBindings[terminal.ID]
		if !bound {
			continue // departed before any SAV object bound it
		}
		// A terminal actor bound to no object is not written; health past the
		// SAV width is clamped to it.
		if object == 0 || int(object) > len(state.Document.Objects) {
			continue
		}
		r := &state.Document.Objects[object-1]
		savedObjectSetValue(r, "Stage", uint32(terminal.Stage))
		savedObjectSetValue(r, "Health", uint32(intmath.Word(terminal.HP)))
		if terminal.Stage == finishedCorpseStage {
			savedObjectSetValue(r, "RuntimeID", 0)
		}
		p, err := savedMotionRaw(r, "Block12", 12)
		if err != nil {
			return err
		}
		p[0], p[1], p[2], p[3] = byte(terminal.Cell), byte(terminal.Cell>>8), byte(terminal.Cell), byte(terminal.Cell>>8)
		if err := keepLoadedBodyWords(r, loaded); err != nil {
			return err
		}
	}
	// A retired actor with no current terminal tuple keeps its document
	// record.
	bound := map[sim.EntityID]bool{}
	for _, a := range state.Actors {
		bound[a.EntityID] = true
	}
	for _, d := range world.OriginalDeadActors() {
		bound[d.ID] = true
	}
	for _, e := range world.Entities() {
		if !bound[e.ID] {
			return worldSaveUnsupportedf("actor %d has no persisted source-backed class constructor", e.ID)
		}
		if e.Alive() {
			for _, a := range state.Actors {
				if a.EntityID == e.ID {
					r := &state.Document.Objects[a.ObjectIndex-1]
					// A dying body poison raised keeps its mark and countdown (UNIT-699).
					savedObjectSetValue(r, "Stage", uint32(e.Decay))
					if e.Decay == sim.DecayFallen {
						savedObjectSetValue(r, "U6C", uint32(e.Dwell))
					}
					break
				}
			}
		}
		if e.HealthOnly() {
			for _, a := range state.Actors {
				if a.EntityID == e.ID {
					r := &state.Document.Objects[a.ObjectIndex-1]
					savedObjectSetValue(r, "Stage", uint32(sim.DecayNone))
					savedObjectSetValue(r, "Health", uint32(intmath.Word(e.HP)))
				}
			}
		}
		if !e.Alive() && e.Decay >= 1 {
			for _, a := range state.Actors {
				if a.EntityID == e.ID {
					r := &state.Document.Objects[a.ObjectIndex-1]
					savedObjectSetValue(r, "Stage", uint32(e.Decay))
					savedObjectSetValue(r, "Health", uint32(intmath.Word(e.HP)))
					savedObjectSetValue(r, "U6C", uint32(e.Dwell))
					if e.SourceBinding.Class != 0 {
						savedObjectSetValue(r, "RuntimeID", e.SourceBinding.RuntimeID)
					}
					p, err := savedMotionRaw(r, "Block12", 12)
					if err != nil {
						return err
					}
					// projectMotion has already selected the authoritative ordinary
					// Position. Keep its fractional coordinates for a superseded
					// dead mover; only this value owner updates the integer cell.
					p[0], p[1], p[2], p[3] = byte(e.X), byte(e.Y), byte(e.X), byte(e.Y)
				}
			}
		}
	}
	return nil
}

// A fallen actor leaves the dead roots until teardown. Preserve root order and duplicates.
func rootDeadActors(state *SnapshotSAVDocument, world *sim.World) error {
	awaitingTeardown := map[sim.EntityID]bool{}
	for _, e := range world.Entities() {
		if !e.Alive() && !e.CorpseRemoved() {
			awaitingTeardown[e.ID] = true
		}
	}
	stale := map[archiveIndex]bool{}
	for _, a := range state.Actors {
		if !a.Retired && awaitingTeardown[a.EntityID] {
			stale[a.ObjectIndex] = true
		}
	}
	state.Document.DeadActors = slices.DeleteFunc(state.Document.DeadActors, func(index archiveIndex) bool {
		return stale[index]
	})
	add := func(index archiveIndex) {
		if !slices.Contains(state.Document.DeadActors, index) {
			state.Document.DeadActors = append(state.Document.DeadActors, index)
		}
	}
	terminalBindings, err := currentTerminalActorBindings(state, world)
	if err != nil {
		return err
	}
	for _, terminal := range world.CurrentTerminalActors() {
		if object, bound := terminalBindings[terminal.ID]; bound {
			add(object)
		}
	}
	keys := savedActorKeysOf(state)
	for _, d := range world.OriginalDeadActors() {
		// An ambiguous source key binds its last document object; a dead
		// actor with no document object is left out of the dead list.
		index, _ := keys.Object(savedActorClass(d.Source.Class), d.Source.Identity)
		if index == 0 {
			continue
		}
		add(index)
	}
	// Bodies follow in dead list order, which importSavedDeadList reads back.
	for _, id := range world.DeadList() {
		if e, ok := world.Entity(id); !ok || !e.Dead() {
			continue
		}
		for _, a := range state.Actors {
			if a.EntityID == id && !a.Retired {
				add(a.ObjectIndex)
			}
		}
	}
	return nil
}

func projectItems(state *SnapshotSAVDocument, world *sim.World, tables ...*mapload.Table) error {
	r := world.SavedObjects()
	if r == nil {
		r = &sim.SavedObjects{Version: sim.SavedObjectsVersion, NextID: 1}
	}
	priorKeys := make(map[sim.SavedObjectID]uint32)
	var bindings map[sim.SavedObjectID]archiveIndex
	if state.Objects != nil {
		bindings = savedObjectIndices(state.Objects)
	}
	for _, row := range r.Sacks {
		if row.Retired || row.Token.Identity != 0 || bindings[row.ID] == 0 {
			continue
		}
		index := bindings[row.ID]
		if int(index) > len(state.Document.Objects) || state.Document.Objects[index-1].Class != "Sack" {
			return fmt.Errorf("current Sack %d has a different ordinary object", row.ID)
		}
		key, err := savedStructureValue(&state.Document.Objects[index-1], "Identity")
		if err != nil {
			return err
		}
		priorKeys[row.ID] = key
	}
	if err := projectCurrentItemGraphForSave(state, world, tables...); err != nil {
		return err
	}
	indices := savedObjectIndices(state.Objects)
	check := func(id sim.SavedObjectID, c sim.SavedObjectCoverage, allowed sim.SavedObjectUnknown) error {
		if c.Unsupported != "" || c.Unknown & ^allowed != 0 {
			return worldSaveUnsupportedf("object %d: %s", id, savedObjectCoverage(c))
		}
		if indices[id] == 0 {
			return worldSaveUnsupportedf("current object %d is detached from the complete SAV graph", id)
		}
		return nil
	}
	keys, err := sav.ReserveDocumentKeys(*state.Document, len(r.Sacks))
	if err != nil {
		return err
	}
	keyIndex := 0
	var sacks map[sim.SavedObjectID]sim.Sack
	baseline := newCellPlanes(world, state.Document.World, true)
	for _, row := range r.Sacks {
		if row.Retired {
			continue
		}
		allowed := sim.SavedUnknownIdentity | sim.SavedUnknownToken | sim.SavedUnknownContainerLoad
		if err := check(row.ID, row.Coverage, allowed); err != nil {
			return err
		}
		if row.Token.Identity != 0 {
			continue
		}
		if sacks == nil {
			sacks = boundGroundSacks(world)
		}
		ground, found := sacks[row.ID]
		if !found {
			return worldSaveUnsupportedf("Sack %d has no current ground root", row.ID)
		}
		// The current record belongs to this exact Sack binding. Reuse its
		// ordinary key while the native key remains absent across LOAD.
		// A Sack the World entered in its cell record (SAV-SACKENTRY-590) is
		// named there by its key.
		cell := uint16(ground.X) | uint16(ground.Y)<<8
		key := priorKeys[row.ID]
		for _, c := range state.Document.World.Cells {
			if key == 0 && c.Cell == cell {
				key = c.Sack
			}
		}
		if key == 0 {
			key = keys[keyIndex]
			keyIndex++
		}
		object := &state.Document.Objects[indices[row.ID]-1]
		savedObjectSetValue(object, "Identity", key)
		found = false
		for i := range state.Document.World.Cells {
			c := &state.Document.World.Cells[i]
			if c.Cell == cell {
				if c.Sack != 0 && c.Sack != key {
					return worldSaveUnsupportedf("new Sack %d collides with existing cell root", row.ID)
				}
				c.Sack = key
				found = true
			}
		}
		if found {
			// SAV-SACKENTRY-590: existing-node reuse changes only the Sack
			// slot. Its baselines and current planes remain independent.
			continue
		}
		cost, static, dynamic, hasPlanes := baseline(cell)
		state.Document.World.Cells = append(state.Document.World.Cells, sav.DocumentCellData{Cell: cell, Cost: cost, Static: static, Sack: key})
		// The new Cell keeps its baseline; recomputation marks the Block.
		blockStatic := static
		if !hasPlanes {
			blockStatic |= 0x20
		}
		block := sav.BlockRecord{Cell: cell, Dyn: dynamic, Static: blockStatic}
		found = false
		for i := range state.Document.World.Blocks {
			if state.Document.World.Blocks[i].Cell == cell {
				state.Document.World.Blocks[i] = block
				found = true
			}
		}
		if !found {
			state.Document.World.Blocks = append(state.Document.World.Blocks, block)
		}
	}
	slices.SortFunc(state.Document.World.Cells, func(a, b sav.DocumentCellData) int { return int(a.Cell) - int(b.Cell) })
	slices.SortFunc(state.Document.World.Blocks, func(a, b sav.BlockRecord) int { return int(a.Cell) - int(b.Cell) })
	return nil
}

// newCellPlanes reads live or carried planes.
// Sacks read the first matching block, clouds the last.
func newCellPlanes(world *sim.World, doc *sav.DocumentWorldData, firstBlock bool) func(uint16) (byte, byte, byte, bool) {
	var planes *sim.SavedCellPlanes
	var terrain sim.Terrain
	var statics map[uint16]byte
	return func(cell uint16) (cost, static, dynamic byte, carried bool) {
		if planes == nil && statics == nil {
			planes, _ = world.SavedCellPlanes()
			if planes == nil {
				terrain = world.CurrentPolicy().Terrain
				statics = make(map[uint16]byte, len(doc.Blocks))
				for _, b := range doc.Blocks {
					if _, seen := statics[b.Cell]; !firstBlock || !seen {
						statics[b.Cell] = b.Static
					}
				}
			}
		}
		if planes != nil {
			return planes.Cost[cell], planes.Static[cell], planes.Dynamic[cell], true
		}
		at := int(cell>>8)*int(world.Bounds().Width) + int(cell&255)
		static = statics[cell]
		if at < len(terrain.Block) {
			static = terrainBlockRecord(sav.BlockRecord{Static: static}, terrain.Block[at]).Static
		}
		if at < len(terrain.Cost) {
			cost = terrain.Cost[at]
		}
		return cost, static, static | 0x20, false
	}
}
