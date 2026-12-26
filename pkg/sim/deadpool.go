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
	var rank uint32
	for _, e := range w.entities {
		rank = max(rank, e.deadRank)
	}
	for _, r := range w.originalDead {
		if r.heldBody() {
			rank = max(rank, r.deadRank)
		}
	}
	w.entities[i].deadRank = rank + 1
}

func (r originalDeadRecord) heldBody() bool {
	return r.terminal.Stage >= uint8(DecayBones) && r.terminal.Stage < consumedCorpseStage
}

// Indices after the entities address held records in archive order.
func (w *World) corpseAt(i int) Entity {
	if i < len(w.entities) {
		return w.entities[i]
	}
	r := w.originalDead[i-len(w.entities)]
	s, a := r.terminal, r.Raise
	return Entity{ID: r.ID, MapUnitID: r.Source.MapUnitID, TypeID: int32(a.TypeID), Facing: a.Facing,
		X: int32(s.Cell & 255), Y: int32(s.Cell >> 8), HP: int32(s.HP), MaxHP: r.Source.MaxHP,
		Decay: DecayStage(s.Stage), CorpseDecayed: true, NativeBasis: NativeActorBasis{}.WithBody(int32(a.Body)),
		Reaction: int32(a.Reaction), Mind: int32(a.Mind), Spirit: int32(a.Spirit),
		ToHit: int32(a.ToHit), Defence: int32(a.Defence)}
}

func (w *World) corpseRank(i int) *uint32 {
	if i < len(w.entities) {
		return &w.entities[i].deadRank
	}
	return &w.originalDead[i-len(w.entities)].deadRank
}

func (w *World) corpseList() []int {
	var out []int
	for i, r := range w.originalDead {
		if r.heldBody() {
			out = append(out, len(w.entities)+i)
		}
	}
	for i := range w.entities {
		if terminalRegistryActor(&w.entities[i]) || w.entities[i].deadRank != 0 {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(*w.corpseRank(a), *w.corpseRank(b)) })
	return out
}

// pooledUnit is one unit of the reuse list: its id and whether its body was a
// Human or Humanoid, which the Russian pool passes over (R2-ENGINE-7142).
type pooledUnit struct {
	id       EntityID
	humanoid bool
}

// Departing units keep their reserved id and class in the pool (R2-ENGINE-5905).
func (w *World) pooledDead() (EntityID, bool) {
	finished := func(id EntityID) bool {
		if indexOfEntity(w.entities, id) >= 0 {
			return false
		}
		for _, r := range w.originalDead {
			if r.ID == id {
				return r.terminal.Stage == consumedCorpseStage
			}
		}
		for _, r := range w.currentTerminalActors {
			if r.ID == id {
				return !r.LeavesNoBody()
			}
		}
		return uint64(id) < w.entityIDFloor
	}
	for _, r := range w.reuse {
		if !finished(r.id) || w.build.PoolUnitOnly && r.humanoid {
			continue
		}
		return r.id, true
	}
	return 0, false
}

func (w *World) joinReuseList(id EntityID, humanoid bool) {
	w.reuse = slices.Clone(w.reuse)
	if i := slices.IndexFunc(w.reuse, func(r pooledUnit) bool { return r.id == id }); i >= 0 {
		w.reuse[i].humanoid = humanoid
		return
	}
	w.reuse = append(w.reuse, pooledUnit{id, humanoid})
}

// ReuseList is the current session's pool, head first.
func (w *World) ReuseList() []EntityID {
	ids := make([]EntityID, len(w.reuse))
	for i, r := range w.reuse {
		ids[i] = r.id
	}
	return ids
}

// RestoreReuseList adopts the World byte form's list. It changes nothing on
// refusal.
func (w *World) RestoreReuseList(ids []EntityID) error {
	seen := make(map[EntityID]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return fmt.Errorf("sim: duplicate reuse id %d", id)
		}
		seen[id] = true
	}
	entries := make([]pooledUnit, len(ids))
	for i, id := range ids {
		entries[i] = pooledUnit{id: id}
	}
	w.reuse = entries
	return nil
}

// takePooledDead takes unit id off the dead list and the reuse list: its
// terminal row, the contents its body held and its retained basis go, as the
// arm unlinks the unit from the corpse list and frees its holdings
// (R2-ENGINE-781). The build puts a reused unit back on the reuse list.
func (w *World) takePooledDead(id EntityID) {
	w.reuse = slices.DeleteFunc(slices.Clone(w.reuse), func(v pooledUnit) bool { return v.id == id })
	w.clearPoolBody(id)
}

func (w *World) clearPoolBody(id EntityID) {
	w.dropSavedCommand(id)
	other := func(v EntityID) bool { return v == id }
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
		p.reuse, p.keepsID, p.poolOrder = id, true, w.reuse
		w.takePooledDead(id)
	}
	return p
}

// DeadList is the ids of the dead list's bodies, head first: the order the
// SAV writer gives the dead-actor roots.
func (w *World) DeadList() []EntityID {
	var ids []EntityID
	for _, i := range w.corpseList() {
		ids = append(ids, w.corpseAt(i).ID)
	}
	return ids
}

// LoadDeadList joins the listed bodies to the dead list in the order given,
// as a SAV's dead-actor roots hold them; an id that is no body is skipped.
func (w *World) LoadDeadList(ids []EntityID) {
	list := w.corpseList()
	byID := make(map[EntityID]int, len(list))
	for _, i := range list {
		byID[w.corpseAt(i).ID] = i
	}
	var rank uint32
	add := func(id EntityID) {
		if i, ok := byID[id]; ok {
			rank++
			*w.corpseRank(i) = rank
			delete(byID, id)
		}
	}
	for _, id := range ids {
		add(id)
	}
	for _, i := range list {
		add(w.corpseAt(i).ID)
	}
}

// A held prefix in archive order needs no ranks of its own.
func (w *World) rankedCorpses() []int {
	list := w.corpseList()
	n := 0
	for i, r := range w.originalDead {
		if !r.heldBody() {
			continue
		}
		if list[n] != len(w.entities)+i {
			return list
		}
		n++
	}
	return list[n:]
}

// deadRankFormVersion carries the dead list's order when it is not id order:
// the order alone decides play, so two Worlds with one order have one form.
// The default is held records in archive order, then entities in id order.
const deadRankFormVersion byte = 138

// deadRankIndexLen is one index into the entities followed by the held records.
const deadRankIndexLen = 4

// appendDeadRanks writes the list's indices, head first.
func (w *World) appendDeadRanks(b []byte) []byte {
	list := w.rankedCorpses()
	if slices.IsSorted(list) && (len(list) == 0 || list[len(list)-1] < len(w.entities)) {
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
	next.entities = slices.Clone(next.entities)
	next.originalDead = slices.Clone(next.originalDead)
	for at := 0; at < len(s); at += deadRankIndexLen {
		index := binary.LittleEndian.Uint32(s[at:])
		if uint64(index) >= uint64(len(next.entities)+len(next.originalDead)) {
			return fail()
		}
		i := int(index)
		if i >= len(next.entities) && !next.originalDead[i-len(next.entities)].heldBody() {
			return fail()
		}
		e := next.corpseAt(i)
		if e.Alive() || e.Dwell != 0 || *next.corpseRank(i) != 0 {
			return fail()
		}
		*next.corpseRank(i) = uint32(at/deadRankIndexLen) + 1
	}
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
	for _, r := range w.reuse {
		b = binary.LittleEndian.AppendUint32(b, uint32(r.id))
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

// reuseClassFormVersion carries which reuse ids hold a Human or Humanoid
// body; a World with none writes no section.
const reuseClassFormVersion byte = 176

func (w *World) appendReuseClasses(b []byte) []byte {
	if !slices.ContainsFunc(w.reuse, func(r pooledUnit) bool { return r.humanoid }) {
		return b
	}
	ws := beginWrapper(b)
	bits := make([]byte, (len(w.reuse)+7)/8)
	for i, r := range w.reuse {
		if r.humanoid {
			bits[i/8] |= 1 << uint(i%8)
		}
	}
	b = append(b, bits...)
	return endWrapper(b, ws, reuseClassFormVersion)
}

func (w *World) unmarshalReuseClasses(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed reuse class section") }
	env, ok := readWrapper(data, reuseClassFormVersion)
	if !ok || len(env.section()) == 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	n := len(next.reuse)
	s := env.section()
	if n == 0 || len(s) != (n+7)/8 {
		return fail()
	}
	if extra := uint(n % 8); extra != 0 && s[len(s)-1]>>extra != 0 {
		return fail()
	}
	people := false
	for i := range next.reuse {
		if s[i/8]>>(uint(i)%8)&1 != 0 {
			next.reuse[i].humanoid = true
			people = true
		}
	}
	if !people || !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
