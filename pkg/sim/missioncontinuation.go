package sim

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// MissionContinuation is what a mission file in the second game's records
// states of its World beside them, by the actors of the loaded World.
type MissionContinuation struct {
	// Traversal is the order the actors act in, nil for the one LOAD built.
	Traversal []EntityID
	Relations []RelationCell
	// MadeOwner is the owner word of the relation matrix SAVE made for a World
	// without one, 0 where it made none.
	MadeOwner uint32
	// Activity are the script marks other than the Group records hold.
	Activity []CurrentROM2GroupActivity
	// Unlisted are the marked Group records the World's list has not.
	Unlisted []CurrentROM2GroupActivity
	// Listed is the World's whole list of Groups with their marks, in the place
	// of Activity and Unlisted; nil leaves the list to the records and those.
	Listed []CurrentROM2GroupActivity
	// ScriptNames are the units and Groups that records left out of the script name.
	ScriptNames []ScriptNames
	// EntityIDFloor is the lowest number a new actor may take, 0 for the one
	// after the last actor and body.
	EntityIDFloor uint64
	// Unclocked are the actors whose action clock has not begun: their records
	// hold the same 0 as one that ended at the World's start.
	Unclocked []EntityID
	// Reserves are the mana reserves, in percent, of the actors whose Player's
	// record states another.
	Reserves map[EntityID]uint32
	// AutoSpells are the series of automatic spells: an actor's record holds
	// the first spell alone.
	AutoSpells map[EntityID]AutoSpells
	// Motions are the movements of actors whose records give another.
	Motions []MissionMotion
	// Steps are the last steps of the actors that stand: no record has them.
	Steps []MissionStep
	// Actions are the orders, the attacks and the casts of all actors, nil for
	// those the records give, and Recorded the order an actor's record gives.
	Actions  *MissionActions
	Recorded func(EntityID) SavedActorOrder
	// Balances and SackGold are the rows of the money a record of 32 bits does
	// not hold, as CurrentWorldPolicy states them.
	Balances, SackGold []byte
	// Words are the words of actors whose records hold a fixed value.
	Words []MissionWords
	// Weighed are the codes of the item table, nil for LOAD's table: LOAD puts
	// the things of every record in.
	Weighed []uint16
	// Scorched are the burnt cells the map shows.
	Scorched []uint16
	// Marks are what the last spells left on the actors.
	Marks []MissionMark
	// Claims are what the walks of the bodies left.
	Claims []BodyClaim
	// Planes are the cells whose block bytes the records do not give.
	Planes []SavedActorBlock
	// Outposts are the countdowns of the map's Outposts.
	Outposts []OutpostCount
	// InnQuests and InnGuests are the quests of the Inns and the units inside.
	InnQuests []InnQuest
	InnGuests []BuildingVisit
	// LeftOut is told of each row that does not fit, and the others are
	// restored; without it such a row is a fault of all.
	LeftOut func(error)
}

// missionRowFault is a fault of the rows of one actor.
type missionRowFault struct {
	Entity EntityID
	Err    error
}

func (f missionRowFault) Error() string {
	return fmt.Sprintf("actor %d: %v", f.Entity, f.Err)
}

// without is c without the rows of actor id; ok is false where he
// has none.
func (c MissionContinuation) without(id EntityID) (out MissionContinuation, ok bool) {
	out = c
	out.Motions = slices.DeleteFunc(slices.Clone(c.Motions), func(m MissionMotion) bool { return m.Actor.Entity == id })
	ok = len(out.Motions) != len(c.Motions)
	if c.Actions != nil {
		a := *c.Actions
		a.Units = slices.DeleteFunc(slices.Clone(a.Units), func(m MissionAction) bool { return m.Actor.Entity == id })
		ok = ok || len(a.Units) != len(c.Actions.Units)
		out.Actions = &a
	}
	return out, ok
}

// RelationCell is one byte of the players' relation matrix.
type RelationCell struct {
	From, To uint32
	Value    uint8
}

// RecordNamed reports that a player's Group has the script mark +0x48 in its
// record, 1 for one a script names (AI-452, R2-ENGINE-2998).
func (g SavedGroup) RecordNamed() bool {
	return g.Owner.Class == 1 && binary.LittleEndian.Uint32(g.AI[0x48:]) != 0
}

// RestoreMissionContinuation gives a World loaded from its records what c
// states beside them. An actor whose rows do not fit goes on by his record,
// where c is told of it; any other c that does not fit changes nothing.
func (w *World) RestoreMissionContinuation(c MissionContinuation) error {
	told := c.LeftOut
	if told == nil {
		return w.restoreMissionContinuation(c)
	}
	var units []error
	for {
		var out []error
		c.LeftOut = func(err error) { out = append(out, err) }
		err := w.restoreMissionContinuation(c)
		var fault missionRowFault
		if errors.As(err, &fault) {
			if rest, ok := c.without(fault.Entity); ok {
				units, c = append(units, fault), rest
				continue
			}
		}
		if err == nil {
			for _, e := range append(units, out...) {
				told(e)
			}
		}
		return err
	}
}

func (w *World) restoreMissionContinuation(c MissionContinuation) error {
	leftOut := func(err error) error {
		if c.LeftOut != nil {
			c.LeftOut(err)
			return nil
		}
		return err
	}
	if w.rom2 == nil {
		return fmt.Errorf("sim: mission rows need the second game's script state")
	}
	if c.EntityIDFloor > entityIDLimit {
		return fmt.Errorf("sim: the lowest free actor number exceeds the namespace")
	}
	next := *w
	next.entityIDFloor = max(next.entityIDFloor, c.EntityIDFloor)
	if c.EntityIDFloor == 0 {
		next.reserveStandingIDs()
	}
	if len(c.Relations) != 0 {
		next.relations = w.relations.materialised()
	}
	for _, r := range c.Relations {
		at, ok := next.relations.storedIndex(r.From, r.To)
		if !ok {
			if err := leftOut(fmt.Errorf("sim: no relation of player %d to player %d", r.From, r.To)); err != nil {
				return err
			}
			continue
		}
		next.relations.cells[at] = r.Value
	}
	for _, money := range []struct {
		section formSection
		rows    []byte
	}{{balanceRows, c.Balances}, {sackGoldRows, c.SackGold}} {
		// One row at a time: what one names can be gone from the file.
		for size := money.section.size; len(money.rows) != 0; {
			row := money.rows[:min(size, len(money.rows))]
			money.rows = money.rows[len(row):]
			if !money.section.read(&next, row) {
				if err := leftOut(fmt.Errorf("sim: a row of %s does not fit", money.section.what)); err != nil {
					return err
				}
			}
		}
	}
	if next.sessionExtras.DiplomacyOwner == c.MadeOwner {
		next.sessionExtras.DiplomacyOwner = 0
	}
	listed := c.Listed != nil
	if fault := groupActivityFault(c.Listed); fault != nil {
		if err := leftOut(fault); err != nil {
			return err
		}
		listed = false
	}
	if listed {
		state := *next.rom2
		state.Groups = slices.Clone(c.Listed)
		next.rom2 = &state
	} else {
		next.restoreGroupActivity(c.Activity, c.Unlisted)
	}
	next.SetScriptNamesLeftOut(c.ScriptNames)
	next.restoreItemTable(c.Weighed)
	next.scorchedCells = slices.Clone(c.Scorched)
	next.entities = slices.Clone(w.entities)
	for _, id := range c.Unclocked {
		i := indexOfEntity(next.entities, id)
		if i < 0 {
			if err := leftOut(fmt.Errorf("sim: actor %d without an action clock is absent", id)); err != nil {
				return err
			}
			continue
		}
		next.entities[i].ActionClock = ActionClock{}
	}
	for _, id := range slices.Sorted(maps.Keys(c.Reserves)) {
		i := indexOfEntity(next.entities, id)
		if i < 0 || next.entities[i].ActorLoad.Source.Class == 0 || !next.entities[i].ActorLoad.Source.HasOwner {
			if err := leftOut(fmt.Errorf("sim: actor %d has no mana reserve of a Player", id)); err != nil {
				return err
			}
			continue
		}
		next.entities[i].ActorLoad.Source.ManaReservePercent = c.Reserves[id]
	}
	for _, id := range slices.Sorted(maps.Keys(c.AutoSpells)) {
		i := indexOfEntity(next.entities, id)
		if i < 0 || !c.AutoSpells[id].Series() {
			if err := leftOut(fmt.Errorf("sim: actor %d has no series of automatic spells", id)); err != nil {
				return err
			}
			continue
		}
		next.entities[i].AutoSpells = c.AutoSpells[id]
	}
	for _, row := range c.Words {
		if err := next.restoreMissionWords(row); err != nil {
			if err := leftOut(err); err != nil {
				return err
			}
		}
	}
	if c.Actions != nil {
		if err := next.restoreMissionActions(c.Actions, c.Recorded); err != nil {
			return err
		}
		for _, row := range c.Actions.Scripts {
			if err := next.restoreScriptCast(row); err != nil {
				if err := leftOut(err); err != nil {
					return err
				}
			}
		}
	}
	next.routes = slices.Clone(w.routes)
	for _, m := range c.Motions {
		if err := next.restoreMissionMotion(m); err != nil {
			return missionRowFault{m.Actor.Entity, err}
		}
	}
	for _, row := range c.Steps {
		if err := next.restoreMissionStep(row); err != nil {
			if err := leftOut(err); err != nil {
				return err
			}
		}
	}
	next.endScrollOrders()
	for _, row := range c.Marks {
		if err := next.restoreMissionMark(row); err != nil {
			if err := leftOut(err); err != nil {
				return err
			}
		}
	}
	for _, row := range c.Claims {
		if err := next.restoreBodyClaim(row); err != nil {
			if err := leftOut(err); err != nil {
				return err
			}
		}
	}
	for i := range next.entities {
		if err := next.pendingAttackFaultAt(i); err != nil {
			return missionRowFault{next.entities[i].ID, err}
		}
	}
	if c.Traversal != nil {
		if err := next.restoreActionActorTraversal(c.Traversal); err != nil {
			if err := leftOut(err); err != nil {
				return err
			}
		}
		if slices.Equal(next.actorTraversal, next.defaultActorTraversal()) {
			next.actorTraversal = nil
		}
	}
	if err := next.restoreLoosePlanes(c.Planes); err != nil {
		if err := leftOut(err); err != nil {
			return err
		}
	}
	next.restoreOutpostCounts(c.Outposts)
	if err := next.restoreMissionInns(c.InnQuests, c.InnGuests, leftOut); err != nil {
		return err
	}
	*w = next
	return nil
}

// restoreGroupActivity takes the script marks from the Group records and then
// from rows. A marked Group the list has not is put into it, but for unlisted.
func (w *World) restoreGroupActivity(rows, unlisted []CurrentROM2GroupActivity) {
	state := *w.rom2
	state.Groups = slices.Clone(state.Groups)
	for i := range state.Groups {
		state.Groups[i].Forced = false
	}
	for _, g := range w.savedGroups.Groups {
		if g.RecordNamed() {
			state.setGroup(CurrentROM2GroupActivity{Owner: g.Owner.Owner, Group: g.Selector, Forced: true})
		}
	}
	for _, row := range rows {
		state.setGroup(row)
	}
	state.Groups = slices.DeleteFunc(state.Groups, func(g CurrentROM2GroupActivity) bool {
		return slices.ContainsFunc(unlisted, func(u CurrentROM2GroupActivity) bool { return u.Owner == g.Owner && u.Group == g.Group })
	})
	w.rom2 = &state
}

// setGroup puts row at its place in the owner and group order of the list.
func (s *rom2ScriptState) setGroup(row CurrentROM2GroupActivity) {
	at, found := slices.BinarySearchFunc(s.Groups, row, func(a, b CurrentROM2GroupActivity) int {
		return cmp.Or(cmp.Compare(a.Owner, b.Owner), cmp.Compare(a.Group, b.Group))
	})
	if !found {
		s.Groups = slices.Insert(s.Groups, at, row)
	}
	s.Groups[at] = row
}
