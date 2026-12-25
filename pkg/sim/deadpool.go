package sim

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
)

// joinDeadList ranks entity i's body on the dead list when its teardown
// comes: the reap appends the torn-down actor to the list (TRIG-REAP-017),
// so the body takes the rank after every rank the World holds.
func (w *World) joinDeadList(i int) {
	rank := uint32(0)
	for _, e := range w.entities {
		rank = max(rank, e.deadRank)
	}
	w.entities[i].deadRank = rank + 1
}

// corpseList is the indices of the World's torn-down bodies in dead-list
// order, head first: unranked bodies, then ranked ones by rank, equal ranks
// in id order. Control Spirit and Animate Dead walk it (MAGIC-539,
// R2-ENGINE-780).
func (w *World) corpseList() []int {
	var out []int
	for i := range w.entities {
		if terminalRegistryActor(&w.entities[i]) || w.entities[i].deadRank != 0 {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(w.entities[a].deadRank, w.entities[b].deadRank) })
	return out
}

// pooledDead is the first unit of the reuse list whose body finished: the
// list holds the units Summon and Animate Dead built and no other corpse
// (R2-ENGINE-781, R2-ENGINE-3109).
func (w *World) pooledDead() (EntityID, bool) {
	finished := func(id EntityID) bool {
		return indexOfEntity(w.entities, id) < 0 &&
			(slices.ContainsFunc(w.currentTerminalActors, func(r CurrentTerminalActor) bool { return r.ID == id && !r.LeavesNoBody() }) ||
				slices.ContainsFunc(w.originalDead, func(r originalDeadRecord) bool {
					return r.ID == id && r.terminal.Stage == consumedCorpseStage
				}))
	}
	if i := slices.IndexFunc(w.reuse, finished); i >= 0 {
		return w.reuse[i], true
	}
	return 0, false
}

// joinReuseList puts a unit built from the pool's profile on the reuse list.
// Ids are minted in construction order and a reused unit keeps its id and its
// place, so the list stands in id order.
func (w *World) joinReuseList(id EntityID) {
	if i, held := slices.BinarySearch(w.reuse, id); !held {
		w.reuse = slices.Insert(slices.Clone(w.reuse), i, id)
	}
}

// ReuseList is the ids of the reuse list, head first, which a SAVE writes.
func (w *World) ReuseList() []EntityID { return slices.Clone(w.reuse) }

// RestoreReuseList adopts the reuse list a SAVE wrote. It changes nothing on
// refusal.
func (w *World) RestoreReuseList(ids []EntityID) error {
	if !strictlyAscending(ids) {
		return fmt.Errorf("sim: reuse list is out of order")
	}
	w.reuse = slices.Clone(ids)
	return nil
}

func strictlyAscending(ids []EntityID) bool {
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			return false
		}
	}
	return true
}

// takePooledDead takes unit id off the dead list and the reuse list: its
// terminal row, the contents its body held and its retained basis go, as the
// arm unlinks the unit from the corpse list and frees its holdings
// (R2-ENGINE-781). The build puts a reused unit back on the reuse list.
func (w *World) takePooledDead(id EntityID) {
	w.dropSavedCommand(id)
	other := func(v EntityID) bool { return v == id }
	w.reuse = slices.DeleteFunc(slices.Clone(w.reuse), other)
	w.currentTerminalActors = slices.DeleteFunc(slices.Clone(w.currentTerminalActors), func(r CurrentTerminalActor) bool { return other(r.ID) })
	w.originalDead = slices.DeleteFunc(slices.Clone(w.originalDead), func(r originalDeadRecord) bool { return other(r.ID) })
	w.dropDeadBody(id)
	w.removedNativeBases = slices.DeleteFunc(slices.Clone(w.removedNativeBases), func(r NativeActorBasisRecord) bool { return other(r.ID) })
}

// poolCreation is p with the pooled unit taken for a profile that reuses
// one: the arm takes it before the build, so a failed placement leaves it
// taken (R2-ENGINE-455, R2-ENGINE-791). An empty pool mints the next id.
func (w *World) poolCreation(p actorCreationProfile) actorCreationProfile {
	if !p.pooled {
		return p
	}
	if id, ok := w.pooledDead(); ok {
		w.takePooledDead(id)
		p.reuse = id
	}
	return p
}

// DeadList is the ids of the dead list's bodies, head first: the order the
// SAV writer gives the dead-actor roots.
func (w *World) DeadList() []EntityID {
	var ids []EntityID
	for _, i := range w.corpseList() {
		ids = append(ids, w.entities[i].ID)
	}
	return ids
}

// LoadDeadList joins the listed bodies to the dead list in the order given,
// as a SAV's dead-actor roots hold them; an id that is no body is skipped.
func (w *World) LoadDeadList(ids []EntityID) {
	for _, id := range ids {
		if i := indexOfEntity(w.entities, id); i >= 0 && terminalRegistryActor(&w.entities[i]) && w.entities[i].deadRank == 0 {
			w.joinDeadList(i)
		}
	}
}

// deadRankFormVersion carries the dead list's order when it is not id order:
// the order alone decides play, so two Worlds with one order have one form.
// A form without it walks its bodies in id order.
const deadRankFormVersion byte = 138

// deadRankIndexLen is one body of the list: its uint32 entity index.
const deadRankIndexLen = 4

// appendDeadRanks writes the list's entity indices, head first.
func (w *World) appendDeadRanks(b []byte) []byte {
	list := w.corpseList()
	if slices.IsSorted(list) {
		return b
	}
	ws := beginWrapper(b)
	for _, i := range list {
		b = binary.LittleEndian.AppendUint32(b, uint32(i))
	}
	return endWrapper(b, ws, deadRankFormVersion)
}

func (w *World) unmarshalDeadRanks(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed dead rank section") }
	env, ok := readWrapper(data, deadRankFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%deadRankIndexLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	entities := append([]Entity(nil), next.entities...)
	for at := 0; at < len(s); at += deadRankIndexLen {
		index := binary.LittleEndian.Uint32(s[at:])
		if uint64(index) >= uint64(len(entities)) || entities[index].Alive() || entities[index].Dwell != 0 || entities[index].deadRank != 0 {
			return fail()
		}
		entities[index].deadRank = uint32(at/deadRankIndexLen) + 1
	}
	next.entities = entities
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}

// reuseListFormVersion carries the reuse list; a World with none writes none.
const reuseListFormVersion byte = 171

const reuseListIDLen = 4

func (w *World) appendReuseList(b []byte) []byte {
	if len(w.reuse) == 0 {
		return b
	}
	ws := beginWrapper(b)
	for _, id := range w.reuse {
		b = binary.LittleEndian.AppendUint32(b, uint32(id))
	}
	return endWrapper(b, ws, reuseListFormVersion)
}

func (w *World) unmarshalReuseList(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed reuse list section") }
	env, ok := readWrapper(data, reuseListFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%reuseListIDLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	ids := make([]EntityID, 0, len(s)/reuseListIDLen)
	for ; len(s) > 0; s = s[reuseListIDLen:] {
		ids = append(ids, EntityID(binary.LittleEndian.Uint32(s)))
	}
	if next.RestoreReuseList(ids) != nil || !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
