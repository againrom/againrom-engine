package game

import (
	"errors"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// currentMissionWords are the words of the unit with the key Unit whose record
// holds the value a save of the original has there (secondFormHolders). KindWord
// stands where SAVE made the low half of the record's template word: a record
// with a word of its own gives the unit that one.
type currentMissionWords struct {
	Unit      uint32
	ManaFloor *uint16 `json:",omitempty"`
	TokenRow  *uint16 `json:",omitempty"`
	Template  *uint32 `json:",omitempty"`
	KindWord  *uint16 `json:",omitempty"`
}

// currentMissionToken is one Token of the loaded effects: that of the effect
// with the key Record, and Value where the record holds another. A Token whose
// effect ended has no Record.
type currentMissionToken struct {
	Record uint32                `json:",omitempty"`
	Value  *sim.SavedObjectToken `json:",omitempty"`
}

// currentMissionTokens is the whole list of Tokens in its order.
type currentMissionTokens struct{ Rows []currentMissionToken }

// begunHere is whether w is a mission of ours that LOAD reads by the engine
// document: one with cell planes of its own, or one an older build began
// without them on an install that gives them now. Its program, its item table
// and its counts are those of that build, and no row states them.
func begunHere(w *sim.World, table *mapload.Table) bool {
	if w.BegunWithCellPlanes() {
		return true
	}
	form := w.NativeForm()
	return form != nil && !form.Imported && table != nil && table.TerrainCosts != nil
}

// stateRecords puts in r what the World holds otherwise than the records of
// file: the bodies of the mission, the words of the units, the item table, the
// burnt cells, the owners of the projectiles, the block planes and the Tokens
// of the loaded effects.
func (r *currentMissionRows) stateRecords(w *sim.World, file *sav.DocumentData, records map[uint32]archiveIndex, keys map[sim.EntityID]uint32) {
	dead := map[uint32]bool{}
	for _, root := range file.DeadActors {
		if root != 0 && int(root) <= len(file.Objects) && file.Objects[root-1].Class != "Humanoid" {
			key, _ := savedStructureValue(&file.Objects[root-1], "Identity")
			dead[key] = key != 0
		}
	}
	for _, body := range w.MissionBodies() {
		if key := keys[body.Entity]; dead[key] {
			body.Entity = sim.EntityID(key)
			r.Bodies = append(r.Bodies, body)
		}
	}
	for _, mark := range w.MissionMarks() {
		if key := keys[mark.Entity]; key != 0 {
			mark.Entity = sim.EntityID(key)
			r.Marks = append(r.Marks, mark)
		}
	}
	for _, claim := range w.BodyClaims() {
		if key := keys[claim.Entity]; key != 0 {
			claim.Entity = sim.EntityID(key)
			r.Claims = append(r.Claims, claim)
		}
	}
	for _, e := range w.EntityView() {
		at := records[keys[e.ID]]
		if at == 0 || keys[e.ID] == 0 || e.SourceBinding.Class == 0 {
			continue
		}
		other := func(field string, now uint16) *uint16 {
			if v, err := savedStructureValue(&file.Objects[at-1], field); err != nil || uint16(v) == now {
				return nil
			}
			return &now
		}
		row := currentMissionWords{Unit: keys[e.ID], TokenRow: other("T0C", e.SourceBinding.TokenRow)}
		if e.ActorLoad.Source.Class != 0 {
			row.ManaFloor = other("UA0", e.ActorLoad.Source.ManaFloor)
		}
		if v, err := savedStructureValue(&file.Objects[at-1], "U148"); err == nil {
			if template := e.SourceBinding.DisplayBacking; template != v {
				row.Template = &template
			}
			made := mapload.RecordKindWord(v) != mapload.RecordKindWord(e.SourceBinding.DisplayBacking)
			if kind := e.KindWord; made && kind != mapload.RecordKindWord(v) {
				row.KindWord = &kind
			}
		}
		if row != (currentMissionWords{Unit: row.Unit}) {
			r.Words = append(r.Words, row)
		}
	}
	if r.Form == nil {
		for _, weight := range w.ItemWeights() {
			r.Weighed = append(r.Weighed, weight.Code)
		}
	}
	r.Scorched, r.Owners = w.ScorchedCells(), w.ProjectileOwners()
	if file.World == nil {
		return
	}
	blocks := make([]sim.SavedActorBlock, 0, len(file.World.Blocks))
	for _, b := range file.World.Blocks {
		blocks = append(blocks, sim.SavedActorBlock{Cell: b.Cell, Dyn: b.Dyn, Static: b.Static})
	}
	r.Planes = w.LoosePlanes(blocks)
	r.Tokens = missionTokens(w, file, r.Spells)
}

// recordlessCells are the cells the file has a record for and the World has
// none, though it has their trigger or their slots.
func recordlessCells(held *currentActionData, unrecorded []uint16) (out []uint16) {
	for _, r := range held.AbsentCellRecords {
		if !slices.Contains(unrecorded, r.Cell) {
			out = append(out, r.Cell)
		}
	}
	return out
}

// missionTokens is the list of w's Tokens, nil where it is that of the effects
// of file which the mission did not cast itself.
func missionTokens(w *sim.World, file *sav.DocumentData, own *currentMissionSpells) *currentMissionTokens {
	family, err := loadedEffectRecords(file, own)
	if err != nil {
		return nil
	}
	var now []sim.SavedObjectToken
	if d := w.SavedWorldEffectDrivers(); d != nil {
		now = d.Tokens
	}
	var stated []sim.SavedObjectToken
	at := map[uint32]int{}
	for _, index := range family {
		token, err := savedItemToken(&file.Objects[index-1])
		if err != nil {
			return nil
		}
		if token.Identity != 0 {
			at[token.Identity] = len(stated)
		}
		stated = append(stated, token)
	}
	if slices.Equal(now, stated) {
		return nil
	}
	out := &currentMissionTokens{}
	for _, token := range now {
		row := currentMissionToken{}
		i, ok := at[token.Identity]
		if ok {
			delete(at, token.Identity)
			row.Record = token.Identity
		}
		if !ok || stated[i] != token {
			value := token
			row.Value = &value
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

// loadedEffectRecords are the records of doc's effects without those own names.
func loadedEffectRecords(doc *sav.DocumentData, own *currentMissionSpells) ([]archiveIndex, error) {
	cast := map[uint32]bool{}
	if own != nil {
		for _, a := range own.Areas {
			cast[a.Key] = true
		}
		for _, d := range own.Deliveries {
			cast[d.Key] = true
		}
	}
	world := *doc.World
	world.Effects = slices.DeleteFunc(slices.Clone(world.Effects), func(at archiveIndex) bool {
		if at == 0 || int(at) > len(doc.Objects) {
			return false
		}
		key, _ := savedStructureValue(&doc.Objects[at-1], "Identity")
		return cast[key]
	})
	loaded := *doc
	loaded.World = &world
	return worldEffectRecords(&loaded)
}

// restoreMissionTokens gives w and family, the loaded effects without those of
// the mission's own casts, the Tokens of rows; without rows each loaded effect
// keeps the one of its record. It returns the family.
func restoreMissionTokens(w *sim.World, family *SnapshotSAVDocument, rows *currentMissionTokens) (*SnapshotSAVDocument, error) {
	d := w.SavedWorldEffectDrivers()
	if rows == nil && (d == nil || len(d.Tokens) == 0) {
		return family, nil
	}
	if d == nil && len(rows.Rows) == 0 {
		return family, nil
	}
	if d == nil {
		d = &sim.SavedWorldEffects{}
	}
	d.Tokens = nil
	next := &SnapshotSAVDocument{Version: snapshotSAVDocumentVersion, Document: &sav.DocumentData{World: &sav.DocumentWorldData{}}, WorldEffects: &SnapshotSAVWorldEffects{Version: 1}}
	if family != nil {
		view, err := cloneLoadedEffects(family)
		if err != nil {
			return nil, err
		}
		next = view
	}
	records, err := worldEffectRecords(next.Document)
	if err != nil {
		return nil, err
	}
	at := map[uint32]archiveIndex{}
	var all []currentMissionToken
	for _, index := range records {
		key, _ := savedStructureValue(&next.Document.Objects[index-1], "Identity")
		if key != 0 {
			at[key] = index
			all = append(all, currentMissionToken{Record: key})
		}
	}
	if rows != nil {
		all = rows.Rows
	}
	var objects []archiveIndex
	for _, row := range all {
		index := at[row.Record]
		delete(at, row.Record)
		var token sim.SavedObjectToken
		switch {
		case row.Value != nil:
			token = *row.Value
		case index != 0:
			if token, err = savedItemToken(&next.Document.Objects[index-1]); err != nil {
				return nil, err
			}
		default:
			leftOutMissionRow(errors.New("no effect has the Token of a row"))
			continue
		}
		d.Tokens, objects = append(d.Tokens, token), append(objects, index)
	}
	if err := w.ImportOriginalWorldEffectDrivers(d); err != nil {
		return nil, err
	}
	if family == nil && len(objects) == 0 {
		return nil, nil
	}
	next.WorldEffects.TokenObjects = objects
	return next, nil
}

// records puts in c what the rows state otherwise than the records.
func (r *currentMissionRows) records(c *sim.MissionContinuation, units missionUnits) {
	c.Unlisted, c.Weighed, c.Scorched, c.Planes = r.Unlisted, r.Weighed, r.Scorched, r.Planes
	for _, row := range r.Marks {
		if id, ok := units.unit(uint32(row.Entity)); ok {
			row.Entity = id
			c.Marks = append(c.Marks, row)
		}
	}
	for _, row := range r.Claims {
		if id, ok := units.unit(uint32(row.Entity)); ok {
			row.Entity = id
			c.Claims = append(c.Claims, row)
		}
	}
	for _, row := range r.Words {
		if id, ok := units.actors[row.Unit]; ok {
			c.Words = append(c.Words, sim.MissionWords{Actor: id, ManaFloor: row.ManaFloor, TokenRow: row.TokenRow, Template: row.Template, KindWord: row.KindWord})
		}
	}
}

// bodyArchives are the archive numbers of the bodies in sf that the rows name:
// LOAD makes a whole actor of each such record, where a body of the original's
// save is only joined to the unit of the map.
func (r *currentMissionRows) bodyArchives(sf *sav.File) ([]archiveIndex, error) {
	if r == nil || len(r.Bodies) == 0 {
		return nil, nil
	}
	dead, err := sf.DeadActors()
	if err != nil {
		return nil, damagedSave(err)
	}
	var out []archiveIndex
	for _, d := range dead {
		if d.Identity != 0 && d.Class != "Humanoid" && sim.LifeDecaying.Holds(int64(d.HP), 0, false) && slices.ContainsFunc(r.Bodies, func(b sim.MissionBody) bool {
			return uint32(b.Entity) == d.Identity && uint8(b.Stage) == d.Stage
		}) {
			out = append(out, d.ArchiveIndex)
		}
	}
	return out, nil
}

// missionBodyGraph is graph with the bodies the rows name as whole actors.
func (src *originalSource) missionBodyGraph(graph sav.SavedActorGraph) (sav.SavedActorGraph, error) {
	bodies, err := src.mission.bodyArchives(src.sf)
	if err != nil || len(bodies) == 0 || graph.CurrentPopulation {
		return graph, err
	}
	if graph, err = src.sf.CurrentActorGraph(bodies); err != nil {
		return graph, err
	}
	// The rest of the file is read as any save's.
	graph.CurrentPopulation = false
	for i := range graph.Actors {
		if a := &graph.Actors[i]; a.CurrentEntity {
			a.CurrentOffMap = a.ClassSelector&sav.ActorOffMapFlag != 0
		}
	}
	return graph, nil
}

// settleMissionBodies ends the fall of the bodies the rows name, before the
// registries are freed of the dead.
func (l originalLoad) settleMissionBodies() error {
	if l.src.mission == nil || len(l.src.mission.Bodies) == 0 {
		return nil
	}
	var rows []sim.MissionBody
	for _, body := range l.src.mission.Bodies {
		at := slices.IndexFunc(l.registry.actors, func(b originalActorBinding) bool {
			return b.Source.CurrentEntity && b.Source.Identity == uint32(body.Entity)
		})
		if at >= 0 {
			body.Entity = l.registry.actors[at].ID
			rows = append(rows, body)
		}
	}
	return l.ms.World.RestoreMissionBodies(rows)
}

// settleOrderWords reads the order words of the bodies and the idle units on
// the World the rows gave, as the LOAD of the engine document does.
func (l originalLoad) settleOrderWords(w *sim.World, doc *sav.DocumentData, units missionUnits) error {
	view := &SnapshotSAVDocument{Version: snapshotSAVDocumentVersion, Document: doc}
	for _, key := range units.order {
		if at := units.records[key]; at != 0 {
			view.Actors = append(view.Actors, SnapshotSAVActor{EntityID: units.actors[key], ObjectIndex: at})
		}
	}
	sortSavedActors(view.Actors)
	draft := *l.ms
	draft.World, draft.savedDocument = w, view
	return settleLoadedOrderWords(&draft)
}

// misfitOf is err, a fault of one step of the LOAD of a file with rows: the
// file may have an engine document to read in their place.
func (src *originalSource) misfitOf(err error) error {
	var misfit *leafMisfit
	if src.mission == nil || src.leaves == nil || !src.leaves.copied || errors.As(err, &misfit) {
		return err
	}
	return &leafMisfit{err}
}
