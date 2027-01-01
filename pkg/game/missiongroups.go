package game

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// currentMissionGroups is what the World holds of its Groups beside their
// records.
type currentMissionGroups struct {
	// Constructed: the registry is the one the mission's start built, Native
	// with an older engine's Group records.
	Constructed bool `json:",omitempty"`
	Native      bool `json:",omitempty"`
	// HighWater is the last number given to a Group, 0 for how many Groups
	// the file has.
	HighWater uint32 `json:",omitempty"`
	// Rows are the World's Groups in its order, none where they are the file's
	// in the file's order. A Group no row names is one the writer made for
	// actors without a Group.
	Rows []currentMissionGroup `json:",omitempty"`
}

// currentMissionGroup is the Group at the place Group, from 1, among those of
// the file's players.
type currentMissionGroup struct {
	Group uint32
	// ID is its number in the World, 0 for the place.
	ID       uint32 `json:",omitempty"`
	Authored bool   `json:",omitempty"`
	// OtherKey: the World holds the owner's key against the rule, which is
	// none in a constructed registry and the record's in another.
	OtherKey bool `json:",omitempty"`
}

// missionFileGroup is one Group record, the player's object and its place
// among his Groups.
type missionFileGroup struct {
	object archiveIndex
	inline uint32
	record *sav.DocumentRecordData
}

// missionFileGroups are the Group records of doc in the order LOAD numbers
// them.
func missionFileGroups(doc *sav.DocumentData) (out []missionFileGroup) {
	seen := map[archiveIndex]bool{}
	for _, p := range doc.Players {
		if p == 0 || int(p) > len(doc.Objects) || seen[p] {
			continue
		}
		seen[p] = true
		for i := range doc.Objects[p-1].Groups {
			out = append(out, missionFileGroup{p, uint32(i), &doc.Objects[p-1].Groups[i]})
		}
	}
	return out
}

// missionGroupRows are the Groups of held, the engine document's own rows, by
// their places in the file; nil where the records give the same registry.
func missionGroupRows(held *currentActionData, file []missionFileGroup) *currentMissionGroups {
	if len(held.Groups) != len(file) {
		return nil
	}
	type site struct {
		object archiveIndex
		inline uint32
	}
	place := make(map[site]uint32, len(file))
	for i, g := range file {
		place[site{g.object, g.inline}] = uint32(i + 1)
	}
	out := &currentMissionGroups{Constructed: held.GroupsConstructed, Native: held.GroupsNative}
	if n := uint32(len(file)); held.GroupHighWater != n {
		out.HighWater = held.GroupHighWater
	}
	plain := true
	for _, g := range held.Groups {
		at := place[site{g.Object, g.Inline}]
		if at == 0 {
			return nil
		}
		if g.RootOnly {
			plain = false
			continue
		}
		row := currentMissionGroup{Group: at, Authored: g.Authored}
		if g.ID != at {
			row.ID = g.ID
		}
		if !g.Authored {
			row.OtherKey = (g.KeylessOwner != 0) != out.Constructed
		}
		out.Rows = append(out.Rows, row)
		plain = plain && row == currentMissionGroup{Group: uint32(len(out.Rows))}
	}
	if plain {
		out.Rows = nil
		if !out.Constructed && out.HighWater == 0 {
			return nil
		}
	}
	return out
}

// restore gives the Groups LOAD read from the records the order, the numbers
// and the kinds the rows state.
func (g *currentMissionGroups) restore(w *sim.World) error {
	file, _, _ := w.SavedGroups()
	rows := g.Rows
	if len(rows) == 0 {
		for i := range file {
			rows = append(rows, currentMissionGroup{Group: uint32(i + 1)})
		}
	}
	var next []sim.GroupContinuation
	named := make([]bool, len(file))
	for _, row := range rows {
		if row.Group == 0 || int(row.Group) > len(file) || named[row.Group-1] || file[row.Group-1].ID != row.Group {
			return fmt.Errorf("the file has no Group %d", row.Group)
		}
		named[row.Group-1] = true
		c := sim.GroupContinuation{Group: row.Group, ID: cmp.Or(row.ID, row.Group), Authored: row.Authored}
		if !row.Authored && g.Constructed != row.OtherKey {
			c.KeylessOwner = file[row.Group-1].Owner.Key
		}
		next = append(next, c)
	}
	for i, found := range named {
		if !found {
			next = append(next, sim.GroupContinuation{Group: uint32(i + 1), RootOnly: true})
		}
	}
	if err := w.RestoreGroupContinuations(next, cmp.Or(g.HighWater, uint32(len(file)))); err != nil {
		return err
	}
	if g.Constructed {
		w.AdoptConstructedGroups(g.Native)
	}
	return nil
}

// missionTraversalRow is the order the units of w act in by their keys, nil
// where it is the one LOAD builds of the file's Groups.
func missionTraversalRow(w *sim.World, doc *sav.DocumentData, file []missionFileGroup, keys map[sim.EntityID]uint32) []uint32 {
	var order, built []uint32
	acts := map[uint32]bool{}
	for _, id := range w.ActorTraversal() {
		if key := keys[id]; key != 0 {
			order, acts[key] = append(order, key), true
		}
	}
	for _, g := range file {
		members, _ := savedObjectRefs(g.record, "Actors")
		for _, m := range members {
			if m == 0 || int(m) > len(doc.Objects) {
				continue
			}
			if key, _ := savedStructureValue(&doc.Objects[m-1], "Identity"); acts[key] {
				built = append(built, key)
			}
		}
	}
	if slices.Equal(order, built) {
		return nil
	}
	return order
}

// missionRelationRows are the cells of w's relation matrix that the file
// states otherwise: the writer puts the sight of the fog into them, as the
// original's matrix has it.
func missionRelationRows(w *sim.World, file *sav.DocumentWorldData) (out []sim.RelationCell) {
	if file == nil {
		return nil
	}
	relations := w.Relations()
	side := int(relations.Width())
	if len(file.SessionDiplomacy) != scriptprofile.OuterCellCount(side) {
		return nil
	}
	for from := range side {
		for to := range side {
			var stored uint8
			if at, outer := scriptprofile.OuterCellAt(side, from, to); outer {
				stored = file.SessionDiplomacy[at]
			} else {
				stored = file.Session.Diplomacy[from][to]
			}
			if v := relations.Stored(uint32(from), uint32(to)); v != stored {
				out = append(out, sim.RelationCell{From: uint32(from), To: uint32(to), Value: v})
			}
		}
	}
	return out
}

// missionActivityRows are the script marks of policy's Groups that the marks
// in the Group records of w do not give, and the marked records whose Groups
// the World does not list.
func missionActivityRows(w *sim.World, policy *sim.CurrentROM2Policy) (out, unlisted []sim.CurrentROM2GroupActivity) {
	groups, _, _ := w.SavedGroups()
	named := map[sim.CurrentROM2GroupActivity]bool{}
	for _, g := range groups {
		if g.RecordNamed() {
			named[sim.CurrentROM2GroupActivity{Owner: g.Owner.Owner, Group: g.Selector}] = true
		}
	}
	for _, g := range policy.Groups {
		at := sim.CurrentROM2GroupActivity{Owner: g.Owner, Group: g.Group}
		if g.Forced != named[at] {
			out = append(out, g)
		}
		delete(named, at)
	}
	for _, g := range groups {
		at := sim.CurrentROM2GroupActivity{Owner: g.Owner.Owner, Group: g.Selector}
		if named[at] {
			unlisted = append(unlisted, at)
			delete(named, at)
		}
	}
	return out, unlisted
}

// missionEntityFloor is the lowest number a new actor of w may take where it
// is not the one after the last actor and body, else 0.
func missionEntityFloor(w *sim.World, floor uint64) uint64 {
	next := uint64(0)
	for _, e := range w.EntityView() {
		next = max(next, uint64(e.ID)+1)
	}
	for _, d := range w.OriginalDeadActors() {
		next = max(next, uint64(d.ID)+1)
	}
	if floor == next {
		return 0
	}
	return floor
}

// stateWorld puts in r what w holds of its Groups, its order of action, its
// relations and its numbers beside the records of file.
func (r *currentMissionRows) stateWorld(w *sim.World, doc, file *sav.DocumentData, held *currentActionData, keys map[sim.EntityID]uint32) {
	groups := missionFileGroups(doc)
	r.Groups = missionGroupRows(held, groups)
	r.Traversal = missionTraversalRow(w, doc, groups, keys)
	r.Relations = missionRelationRows(w, file.World)
	if ex, held := w.SessionExtras(); held && ex.DiplomacyOwner == 0 && file.World != nil {
		r.MadeOwner = binary.LittleEndian.Uint32(file.World.Session.DiplomacyHeader[4:])
	}
	if held.Policy == nil {
		return
	}
	if held.Policy.ROM2 != nil {
		r.Activity, r.Unlisted = missionActivityRows(w, held.Policy.ROM2)
	}
	if held.Policy.EntityIDFloor != nil {
		r.EntityIDFloor = missionEntityFloor(w, *held.Policy.EntityIDFloor)
	}
}

// continuation is what r states of the World, by the actors of w. A unit LOAD
// has no actor for is left out.
func (r *currentMissionRows) continuation(doc *sav.DocumentData, units missionUnits) sim.MissionContinuation {
	c := sim.MissionContinuation{Relations: r.Relations, Activity: r.Activity, EntityIDFloor: r.EntityIDFloor, LeftOut: leftOutMissionRow,
		Balances: r.Balances, SackGold: r.SackGold, MadeOwner: r.MadeOwner}
	for _, key := range r.Unclocked {
		if units.records[key] == 0 {
			leftOutMissionRow(fmt.Errorf("no unit has the key %#x", key))
		}
		if id, ok := units.actors[key]; ok {
			c.Unclocked = append(c.Unclocked, id)
		}
	}
	for _, row := range r.Reserves {
		for _, key := range row.Units {
			if id, ok := units.actors[key]; ok {
				if c.Reserves == nil {
					c.Reserves = map[sim.EntityID]uint32{}
				}
				c.Reserves[id] = row.Percent
			} else if units.records[key] == 0 {
				leftOutMissionRow(fmt.Errorf("no unit has the key %#x", key))
			}
		}
	}
	for _, row := range r.AutoSpells {
		if id, ok := units.unit(row.Unit); ok {
			if c.AutoSpells == nil {
				c.AutoSpells = map[sim.EntityID]sim.AutoSpells{}
			}
			c.AutoSpells[id] = row.AutoSpells
		} else if units.records[row.Unit] == 0 {
			leftOutMissionRow(fmt.Errorf("no unit has the key %#x", row.Unit))
		}
	}
	c.Motions = missionMotionsBy(r.Motions, func(key sim.EntityID) (sim.EntityID, bool) {
		id, ok := units.actors[uint32(key)]
		return id, ok
	})
	c.Steps = missionStepsBy(r.Steps, units)
	if r.Actions != nil {
		at := map[sim.EntityID]archiveIndex{}
		for key, record := range units.records {
			if id, ok := units.unit(key); ok {
				at[id] = record
			}
		}
		c.Recorded = recordedOrders(doc, func(id sim.EntityID) archiveIndex { return at[id] })
		c.Actions = missionActionsBy(r.Actions, func(key sim.EntityID) (sim.EntityID, bool) { return units.unit(uint32(key)) })
	}
	for _, key := range r.Traversal {
		if units.records[key] == 0 {
			leftOutMissionRow(fmt.Errorf("no unit has the key %#x", key))
		}
		if id, ok := units.unit(key); ok {
			c.Traversal = append(c.Traversal, id)
		}
	}
	return c
}
