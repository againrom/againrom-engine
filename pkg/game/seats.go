package game

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"maps"
	"slices"

	"againrom/pkg/sim"
)

const (
	hostSeat  uint32 = 1
	guestSeat uint32 = 2
)

// seatTable says who commands whom in a campaign for two.
type seatTable struct {
	chars  map[string]uint32       // a character's seat by registryKey
	grants map[sim.EntityID]uint32 // a unit's seat in this mission
	alone  bool                    // the guest is gone: every unit is the host's
}

// SeatChange is one change of the table; it travels in the host's packet and holds from the head of that turn.
type SeatChange struct {
	Character string       `json:",omitempty"`
	Entity    sim.EntityID `json:",omitempty"`
	Seat      uint32       `json:",omitempty"`
}

// take applies one change: a character by key, or a unit for this mission
// alone. Seat 0 takes the entry out; a seat above guestSeat is ignored.
func (t *seatTable) take(c SeatChange) {
	if c.Seat > guestSeat {
		return
	}
	if c.Character != "" {
		if c.Seat == 0 {
			delete(t.chars, c.Character)
			return
		}
		if t.chars == nil {
			t.chars = make(map[string]uint32)
		}
		t.chars[c.Character] = c.Seat
		return
	}
	if c.Seat == 0 {
		delete(t.grants, c.Entity)
		return
	}
	if t.grants == nil {
		t.grants = make(map[sim.EntityID]uint32)
	}
	t.grants[c.Entity] = c.Seat
}

// of is the seat of a character by registryKey, the host's when none is set.
func (t *seatTable) of(key string) uint32 {
	if t == nil || t.alone {
		return hostSeat
	}
	if seat, ok := t.chars[key]; ok {
		return seat
	}
	return hostSeat
}

// digest is a stable 64-bit FNV-1a over the table, 0 when it holds nothing.
func (t *seatTable) digest() uint64 {
	if t == nil || !t.alone && len(t.chars) == 0 && len(t.grants) == 0 {
		return 0
	}
	h := fnv.New64a()
	var alone, word [4]byte
	if t.alone {
		alone[0] = 1
	}
	h.Write(alone[:])
	for _, key := range slices.Sorted(maps.Keys(t.chars)) {
		h.Write([]byte(key))
		h.Write([]byte{0})
		binary.LittleEndian.PutUint32(word[:], t.chars[key])
		h.Write(word[:])
	}
	for _, id := range slices.Sorted(maps.Keys(t.grants)) {
		binary.LittleEndian.PutUint32(word[:], uint32(id))
		h.Write(word[:])
		binary.LittleEndian.PutUint32(word[:], t.grants[id])
		h.Write(word[:])
	}
	return h.Sum64()
}

// seatOf is the seat of a unit: its grant, else its summoner's, else its
// party member's seat, else the host's.
func (mw *mapWorld) seatOf(id sim.EntityID) uint32 {
	t := mw.lockstep.seats
	if t.alone {
		return hostSeat
	}
	for range 8 {
		if seat, ok := t.grants[id]; ok {
			return seat
		}
		caster, ok := mw.world.Summoner(id)
		if !ok {
			break
		}
		id = caster
	}
	if member := mw.missionPartyMember(id); member != nil {
		return t.of(registryKey(*member))
	}
	return hostSeat
}

// commandedBy reports that unit e takes the orders of sender: in a game with seats the one human player's unit that is that
// seat's, else a unit of the player with that slot.
func (mw *mapWorld) commandedBy(sender uint32, e sim.Entity) bool {
	s := mw.lockstep
	if s == nil || s.seats == nil {
		return e.Owner == sender
	}
	return e.Owner == mw.localSlot && mw.seatOf(e.ID) == sender
}

// seatAdmits is the one test of a seat's order, asked on every machine before the World sees it: an order of a unit needs the
// unit's own seat, and one that names no unit is the host's alone.
func (mw *mapWorld) seatAdmits(seat uint32, c sim.Command) bool {
	if !sim.CommandClassOf(c.Kind).NamesActor(c) {
		return seat == hostSeat
	}
	e, ok := mw.world.Entity(c.Entity)
	return ok && mw.commandedBy(seat, e)
}

// attachSeats has mw play its campaign map by turns as one of two seats. The World stays one of a game for one: it takes no
// network word.
func (mw *mapWorld) attachSeats(seat uint32, table *seatTable, transport TurnTransport, gen ...uint32) error {
	if mw == nil || mw.world == nil {
		return fmt.Errorf("game: lockstep requires an open map world")
	}
	sched, err := emptyTurnSchedule(seat, []uint32{hostSeat, guestSeat}, transport, gen...)
	if err != nil {
		return err
	}
	if table == nil {
		table = &seatTable{}
	}
	sched.seats = table
	sched.admits = mw.seatAdmits
	if err := sched.open(); err != nil {
		return err
	}
	mw.lockstep = sched
	return nil
}

// giveSeat queues the host's change of the table for his next packet; anyone else's is nothing.
func (mw *mapWorld) giveSeat(c SeatChange) {
	s := mw.lockstep
	if s == nil || s.seats == nil || s.localSlot != s.host {
		return
	}
	s.unsent.Seats = append(s.unsent.Seats, c)
}

// endGrants drops the grants of units that are gone or no longer the player's: ids are used again.
func (mw *mapWorld) endGrants() {
	s := mw.lockstep
	if s == nil || s.seats == nil {
		return
	}
	maps.DeleteFunc(s.seats.grants, func(id sim.EntityID, _ uint32) bool {
		e, ok := mw.world.Entity(id)
		return !ok || e.Owner != mw.localSlot
	})
}

// turnDigest is what the machines of a turn schedule compare: the World's hash, with the table of seats mixed in.
func (mw *mapWorld) turnDigest() uint64 {
	h := mw.world.Hash()
	if s := mw.lockstep; s != nil && s.seats != nil {
		h ^= s.seats.digest()
	}
	return h
}

// byTurns reports a map whose orders go through a turn schedule: several machines play one World, so nothing one window shows may
// decide what is written to it.
func (mw *mapWorld) byTurns() bool { return mw != nil && mw.lockstep != nil }

// playersMap reports a map of several players over a turn schedule: each player is one of the World's. A campaign for two runs by
// turns too and is none: its map, notices and script work as in a game for one.
func (mw *mapWorld) playersMap() bool {
	return mw != nil && mw.lockstep != nil && mw.lockstep.seats == nil
}

// seated reports a campaign for two played by turns.
func (mw *mapWorld) seated() bool { return mw != nil && mw.lockstep != nil && mw.lockstep.seats != nil }

// sender is the number this machine's packets carry; alone it is the player's own slot.
func (mw *mapWorld) sender() uint32 {
	if mw.lockstep != nil {
		return mw.lockstep.localSlot
	}
	return mw.localSlot
}
