package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// currentMissionMember is a member of the party whom the records do not name
// as one: a dead one, whose record is that of a body or is gone, and one who
// serves another Player. At is his place in the party. Unit is the key of his
// record, 0 where none is left, and Member.Entity is his number. A dead member
// is stated whole, with the Template of what he entered the mission with: the
// party of the mission keeps him so (mapload.CarryParty).
type currentMissionMember struct {
	At     int
	Unit   uint32 `json:",omitempty"`
	Member currentPartyMember
}

// stateApart puts in r the members of s's party whom the records do not name.
func (r *currentMissionRows) stateApart(s Snapshot, w *sim.World, table *mapload.Table, held *currentActionData, keys map[sim.EntityID]uint32) {
	if len(s.CurrentPartyIDs) == 0 {
		return
	}
	var hero mapload.PartyMember
	if at := slices.IndexFunc(s.Party, func(m mapload.PartyMember) bool { return m.StartingHero }); at >= 0 {
		hero = s.Party[at]
	}
	first, _ := w.Entity(s.CurrentPartyIDs[0])
	for i, id := range s.CurrentPartyIDs {
		if i >= len(s.Party) {
			return
		}
		row := currentMissionMember{At: i, Unit: keys[id]}
		if e, stands := w.Entity(id); stands && e.Alive() {
			at := slices.IndexFunc(held.Party, func(p currentPartyMember) bool { return p.Entity == id && p.Template == nil })
			if e.Owner == first.Owner || row.Unit == 0 || at < 0 {
				continue
			}
			row.Member = held.Party[at]
		} else {
			var err error
			if row.Member, err = captureCurrentPartyTemplate(id, mapload.CloneParty(s.Party[i : i+1])[0], hero, table); err != nil {
				leftOutMissionRow(err)
				continue
			}
		}
		r.Apart = append(r.Apart, row)
	}
}

// namesParty reports that the rows know the party where the records name none
// of it: a LOAD of a file whose members are all dead starts no fresh one.
func (r *currentMissionRows) namesParty() bool { return r != nil && len(r.Apart) != 0 }

// seatOwn puts in party and ids, which it changes, the living members of the
// rows that LOAD took for no member, because the tables do not know the record
// of one: each after the one before him. One who serves another Player has a row
// in Apart, or stands beside the party in a file without it.
func (r *currentMissionRows) seatOwn(units missionUnits, w *sim.World, party []mapload.PartyMember, ids []sim.EntityID) ([]mapload.PartyMember, []sim.EntityID) {
	var lead sim.Entity
	led := false
	if len(ids) != 0 {
		lead, led = w.Entity(ids[0])
	}
	next := 0
	for _, p := range r.Party {
		id, actor := units.actors[p.Unit]
		if !actor || units.fallen[p.Unit] {
			continue
		}
		if at := slices.Index(ids, id); at >= 0 {
			next = at + 1
			continue
		}
		e, stands := w.Entity(id)
		apart := slices.ContainsFunc(r.Apart, func(m currentMissionMember) bool { return m.Unit == p.Unit })
		if !stands || !e.Alive() || led && e.Owner != lead.Owner || apart {
			continue
		}
		at := min(next, len(party), len(ids))
		party, ids = slices.Insert(party, at, mapload.PartyMember{}), slices.Insert(ids, at, id)
		next = at + 1
	}
	return party, ids
}

// seatApart puts the members of rows at their places in party and ids, which
// it changes. One whose unit is in ids is there already. The number of one
// without a unit is kept from every new actor of w; where a unit of w has it he
// gets the next.
func (l originalLoad) seatApart(rows []currentMissionMember, units missionUnits, records *sav.DocumentData, w *sim.World, party []mapload.PartyMember, ids []sim.EntityID) ([]mapload.PartyMember, []sim.EntityID) {
	for _, row := range rows {
		id, stands := units.unit(row.Unit)
		if stands && slices.Contains(ids, id) {
			continue
		}
		if !stands {
			id = row.Member.Entity
			if _, taken := w.Entity(id); taken || slices.Contains(ids, id) {
				var free bool
				if id, free = w.NextEntityID(); !free {
					leftOutMissionRow(fmt.Errorf("no number is left for a member of the party"))
					continue
				}
			}
		}
		member, err := l.apartMember(row, stands, units, records, w)
		if err != nil {
			leftOutMissionRow(err)
			continue
		}
		if !stands {
			w.ReserveEntityIDs([]sim.EntityID{id})
		}
		at := max(0, min(row.At, len(party), len(ids)))
		party, ids = slices.Insert(party, at, member), slices.Insert(ids, at, id)
	}
	return party, ids
}

// scriptParty is the party the script of the map is bound to, with its numbers:
// the seated members and those of the row Apart, at their places. The start of
// the mission bound it to them all, and a line that names the dead hero stays.
// One whose unit is gone gets a number of his own until takeMissionNumbers.
func (l originalLoad) scriptParty() ([]mapload.PartyMember, []sim.EntityID) {
	party := slices.Clone(l.ms.Party)
	ids := make([]sim.EntityID, len(party))
	for i := range ids {
		ids[i] = mapload.PartyEntity(l.ms.Map, i)
	}
	records := l.src.populationDocument().bodyRecords()
	if !l.src.mission.namesParty() || records == nil {
		return party, ids
	}
	units, err := l.missionUnits(records)
	if err != nil {
		return party, ids // applyMissionRows says so
	}
	for _, row := range l.src.mission.Apart {
		id, stands := units.unit(row.Unit)
		if stands && slices.Contains(ids, id) || !stands && units.records[row.Unit] != 0 {
			continue
		}
		member, err := l.scriptMember(row, units, records)
		if err != nil {
			continue // seatApart says so
		}
		if !stands {
			var free bool
			if id, free = l.ms.World.NextEntityID(); !free {
				continue
			}
			l.ms.World.ReserveEntityIDs([]sim.EntityID{id})
			if l.src.goneMembers == nil {
				l.src.goneMembers = map[sim.EntityID]sim.EntityID{}
			}
			l.src.goneMembers[row.Member.Entity] = id
		}
		at := max(0, min(row.At, len(party)))
		party, ids = slices.Insert(party, at, member), slices.Insert(ids, at, id)
	}
	return party, ids
}

// scriptMember is the member of row by what a script names him by. One who
// serves another Player has no template, and his unit is not restored yet.
func (l originalLoad) scriptMember(row currentMissionMember, units missionUnits, records *sav.DocumentData) (mapload.PartyMember, error) {
	if row.Member.Template != nil {
		return l.apartMember(row, true, units, records, l.ms.World)
	}
	p := row.Member
	p.Entity = 0
	var a currentActionData
	var err error
	if a.Party, err = units.people(&a, []currentMissionPerson{{Unit: row.Unit, Member: p}}); err != nil {
		return mapload.PartyMember{}, err
	}
	if err := bindCurrentPartyRecords(&a, records); err != nil {
		return mapload.PartyMember{}, err
	}
	member := a.Party[0].restore()
	if c := a.Party[0].ordinary; c != nil {
		member.StartingHero = c.Character.Hero
	}
	return member, nil
}

func (l originalLoad) apartMember(row currentMissionMember, stands bool, units missionUnits, records *sav.DocumentData, w *sim.World) (mapload.PartyMember, error) {
	p := row.Member
	if p.Template != nil {
		// A body can still be in w: the member is what he entered with.
		if err := p.bindTemplate(); err != nil {
			return mapload.PartyMember{}, err
		}
		state, err := p.templateState(l.in.table)
		if err != nil {
			return mapload.PartyMember{}, err
		}
		return p.restoreFromState(state, l.in.table)
	}
	if !stands {
		return mapload.PartyMember{}, fmt.Errorf("a member of the party has no unit and no template")
	}
	p.Entity = 0
	var a currentActionData
	var err error
	if a.Party, err = units.people(&a, []currentMissionPerson{{Unit: row.Unit, Member: p}}); err != nil {
		return mapload.PartyMember{}, err
	}
	if err := bindCurrentPartyRecords(&a, records); err != nil {
		return mapload.PartyMember{}, err
	}
	return a.Party[0].restoreFromCurrent(w, l.in.table)
}
