package sim

import (
	"cmp"
	"encoding/binary"
	"slices"

	"againrom/pkg/random"
)

// facingKeySeed is the seed of the start facing's keyed draw in seeded mode.
// It is the engine's own constant, not a game value: the keyed draw takes no
// value from any stream, so the placement stream and the World stream draw as
// they would without it.
const facingKeySeed uint64 = 0x666163696E67

// constructorFacingDraw is MOVE-119's draw: the actor base constructor takes
// one value over 0..0x80 from the shared stream. On an original stream r is
// that stream and one value is consumed; on a seeded stream the draw is keyed
// by the actor's identity and r is not touched.
func constructorFacingDraw(r *rng, id EntityID) int32 {
	if r.original {
		return r.uniform(0x80)
	}
	return random.Keyed(facingKeySeed, random.StartFacing, uint64(id), 0x80)
}

// constructorFacing is the facing the actor base constructor stores at Mover
// +0x00 and copies to +0x01 (MOVE-119): 0x40 plus the draw, 0x40..0xC0.
func constructorFacing(r *rng, id EntityID) uint8 {
	return uint8(0x40 + constructorFacingDraw(r, id))
}

// constructFacing gives e the constructor facing and wants no turn. Every path
// that constructs an actor calls it once, in the original's order of
// construction; the second game's Unit initialization draws the same value
// (R2-ENGINE-959).
func (w *World) constructFacing(e *Entity) {
	e.Facing = constructorFacing(&w.rng, e.ID)
	e.DesiredFacing = e.Facing
}

// ConstructPlacementFacings is the type-6 spawner's share of MOVE-119: each
// map actor, in record order, is built by the actor base constructor, which
// draws its facing. d is the mission start's stream; on an original stream
// one value per actor is consumed before the join walk's draws (MOVE-122). A
// placement the loader refuses is constructed first and deleted after
// (MOVE-120, MOVE-141), so it draws its facing too and keeps no actor:
// withdrawnBefore lists, in record order, how many World actors precede each
// such placement. It runs on an unadvanced World only. An actor authored
// lists draws its value too, so the stream after the start is unchanged, and
// then faces the listed direction, 0 north clockwise to 7 north-west. The
// second game's actor builder draws the same way (R2-ENGINE-959,
// R2-ENGINE-960).
func (w *World) ConstructPlacementFacings(d *Draws, withdrawnBefore []int, authored map[EntityID]int) {
	if w == nil || w.tick != 0 || d == nil {
		return
	}
	next := 0
	discard := func(upTo int) {
		for next < len(withdrawnBefore) && withdrawnBefore[next] <= upTo {
			constructorFacingDraw(&d.r, 0)
			next++
		}
	}
	for i := range w.entities {
		discard(i)
		e := &w.entities[i]
		e.Facing = constructorFacing(&d.r, e.ID)
		if dir, ok := authored[e.ID]; ok {
			e.Facing = DirectionFacing(dir)
		}
		e.DesiredFacing = e.Facing
	}
	discard(len(w.entities))
}

// DirectionFacing is the facing byte of direction d, 0 north clockwise to 7
// north-west.
func DirectionFacing(d int) uint8 { return facingOfDir(d & (directions - 1)) }

// moverRecord is the part of an actor's Mover a first-game World holds and
// SAVE cannot take from the actor itself: the block-test mask (+0x05) and
// whether the step-cost word +0x72 is still the zero the join walk leaves
// (MOVE-122) because the actor has made no crossing since. Radius is +0x08,
// the ring count of the Wimpy and Retreat hostile search (AI-690): the
// constructor's 5, or the byte a LOAD restored (AI-693). SAVE writes the
// facing, the rate, the step cost and the motion from the actor, Radius at
// +0x08 and the constructor's +0x09 (ApplyMover, ProjectActorMotion).
type moverRecord struct {
	Entity EntityID
	Mask   byte
	Joined bool
	// Uncached says the loaded Mover held a step cost and no entry cell: the
	// zero stays until the actor enters its next cell (UNIT-428).
	Uncached bool
	Radius   byte
	// Claim is the walk's claim (walkClaim); the claims form carries it.
	Claim walkClaim
}

const moverRecordLen = 2

func (r moverRecord) appendHeld(b []byte) []byte {
	joined := byte(0)
	switch {
	case r.Joined:
		joined = 1
	case r.Uncached:
		joined = 2
	}
	return append(b, r.Mask, joined)
}

// moverRecordFrom reads a mover form row. The row states no radius; the
// radius form, written outside it, restores one that is not the constructor's.
func moverRecordFrom(id EntityID, b []byte) (moverRecord, bool) {
	return moverRecord{Entity: id, Mask: b[0], Joined: b[1] == 1, Uncached: b[1] == 2, Radius: ConstructorSearchRadius}, b[1] <= 2
}

// ConstructorSearchRadius is the byte the mover constructor stores at +0x08
// for every actor class (AI-691, AI-692).
const ConstructorSearchRadius byte = 5

// stepCostWord is the word the occupy and the crossing store at Mover +0x72
// (MOVE-121, MOVE-128): for a ground mover the speed word times eight over the
// cell's cost byte, for the other two domains the speed word. A cost byte of 0
// raises a divide error in the original; the engine stores 0 (DIV-3033).
func (w *World) stepCostWord(e Entity, c cell) uint16 {
	speed := int32(int16(e.SpeedWord()))
	if e.Domain != DomainGround {
		return uint16(speed)
	}
	if i, ok := w.cellIndex(c.x, c.y); !ok || i >= len(w.cost) {
		return 0
	}
	cost := int32(w.costAt(c))
	if cost == 0 {
		return 0
	}
	return uint16(speed * 8 / cost)
}

// heldMover is the record a World keeps of an actor's Mover bytes m.
func heldMover(e Entity, m *[180]byte, joined bool) moverRecord {
	h := MoverHeadOf(m[:])
	return moverRecord{Entity: e.ID, Mask: h.Mask, Joined: joined, Radius: h.Radius, Claim: readWalkClaim(m)}
}

// builtMover is the record the builder gives e.
func (w *World) builtMover(e Entity, joined bool) moverRecord {
	m := placedMover(e, joined)
	return heldMover(e, &m, joined)
}

func (w *World) moverIndex(id EntityID) (int, bool) {
	return slices.BinarySearchFunc(w.movers, id, func(r moverRecord, id EntityID) int { return cmp.Compare(r.Entity, id) })
}

func (w *World) moverFor(id EntityID) *moverRecord {
	if i, ok := w.moverIndex(id); ok {
		return &w.movers[i]
	}
	return nil
}

// moverExpected reports whether e holds a record the builder gives it from the
// current state: every actor of a first-game World except one whose Mover an
// original-SAV import holds.
func (w *World) moverExpected(e Entity) bool {
	return w.game.movers == moversBuilt && w.motionFor(e.ID) == nil
}

// setMover installs r, replacing e's record, on a fresh slice.
func (w *World) setMover(r moverRecord) {
	i, ok := w.moverIndex(r.Entity)
	next := slices.Clip(w.movers)
	if ok {
		next = slices.Clone(next)
		next[i] = r
	} else {
		next = slices.Insert(next, i, r)
	}
	w.movers = next
}

// constructMover builds e's record as e is constructed in the World.
func (w *World) constructMover(e Entity) {
	if w.moverExpected(e) {
		w.setMover(w.builtMover(e, false))
	}
}

// constructMovers gives every actor of a first-game World that has no record
// the one the builder gives it from its current state. A record the World
// holds is kept.
func (w *World) constructMovers() { moverBodies[w.game.movers].construct(w) }

// moverRule selects whether actors hold Mover records.
type moverRule uint8

const (
	moversBuilt moverRule = iota
	moversNative
)

// moverBody holds what a moverRule does where Mover records are built, read
// and imported.
type moverBody struct {
	construct   func(w *World)
	mission     func(w *World, joined []EntityID)
	adopt       func(w *World, loaded *savedActorMotionState)
	acceptsForm func() bool
	keepMotion  func(kept *savedActorMotionState, noRows bool) *savedActorMotionState
	storeWalk   func(e Entity, walk pursuitWalk, m *[MoverLen]byte)
	loadWalk    func(e *Entity, m *[MoverLen]byte)
	listClaim   func(w *World, s *routeScratch, i int, m *SavedActorMotion)
	// The pursuit search travels in the mover where one exists, else in the
	// action supplement (DIV-1369).
	storePursuit      func(e Entity, walk pursuitWalk, m *[MoverLen]byte, key func(EntityID) uint32, known func(uint32) bool)
	adoptPursuits     func(w *World, victims map[EntityID]EntityID)
	shareSearch       func(w *World, i int)
	closeSearch       func(w *World, i int)
	supplementPursuit func(p PursuitSearch) *PursuitSearch
}

// storeWalkCounts writes the walk's search and pass counts into the mover
// block. A pursuit's passes are another count (AI-415).
func storeWalkCounts(e Entity, walk pursuitWalk, m *[MoverLen]byte) {
	if e.HasTarget && !walk.searched && e.Walk != (WalkRefresh{}) {
		putWalkRefresh(m, e.Walk.Searches, e.Walk.Age)
	}
}

// loadWalkCounts restores the walk's counts as the block holds them, so the
// first walk call after a LOAD refreshes only past the normal thresholds
// (R2-ENGINE-2880).
func loadWalkCounts(e *Entity, m *[MoverLen]byte) {
	e.Walk = WalkRefresh{}
	e.Walk.Searches, e.Walk.Age = walkRefreshOf(m)
}

// moverBodies holds the body each moverRule runs.
var moverBodies = [...]moverBody{
	moversBuilt: {
		construct: constructBuiltMovers,
		mission: func(w *World, joined []EntityID) {
			w.movers = nil
			for _, e := range w.entities {
				if w.motionFor(e.ID) == nil {
					w.movers = append(w.movers, w.builtMover(e, slices.Contains(joined, e.ID)))
				}
			}
			slices.SortFunc(w.movers, func(a, b moverRecord) int { return cmp.Compare(a.Entity, b.Entity) })
		},
		adopt: func(w *World, loaded *savedActorMotionState) {
			if loaded == nil {
				return
			}
			for _, m := range loaded.Motions {
				if i := indexOfEntity(w.entities, m.Entity); i >= 0 {
					w.adoptMover(w.entities[i], &m.Mover)
				}
			}
			constructBuiltMovers(w)
		},
		acceptsForm:       func() bool { return true },
		keepMotion:        func(kept *savedActorMotionState, _ bool) *savedActorMotionState { return kept },
		storeWalk:         storeWalkCounts,
		loadWalk:          loadWalkCounts,
		listClaim:         (*World).listSavedClaim,
		storePursuit:      storeMoverPursuit,
		adoptPursuits:     adoptMoverPursuits,
		shareSearch:       shareSearchClaim,
		closeSearch:       closeMoverSearch,
		supplementPursuit: func(PursuitSearch) *PursuitSearch { return nil },
	},
	moversNative: {
		construct: func(*World) {},
		mission:   func(*World, []EntityID) {},
		adopt: func(w *World, loaded *savedActorMotionState) {
			if loaded == nil {
				return
			}
			for _, m := range loaded.Motions {
				if indexOfEntity(w.entities, m.Entity) >= 0 {
					w.setWalkClaim(m.Entity, readWalkClaim(&m.Mover))
				}
			}
		},
		acceptsForm: func() bool { return false },
		storeWalk:   storeWalkCounts,
		loadWalk:    loadWalkCounts,
		listClaim:   func(*World, *routeScratch, int, *SavedActorMotion) {},
		storePursuit: func(Entity, pursuitWalk, *[MoverLen]byte, func(EntityID) uint32, func(uint32) bool) {
		},
		adoptPursuits:     func(*World, map[EntityID]EntityID) {},
		shareSearch:       func(*World, int) {},
		closeSearch:       func(*World, int) {},
		supplementPursuit: func(p PursuitSearch) *PursuitSearch { return &p },
		keepMotion: func(kept *savedActorMotionState, noRows bool) *savedActorMotionState {
			if noRows {
				return nil
			}
			return kept
		},
	},
}

// ConstructMissionMovers builds every actor's record at mission start, once
// the mission World holds its actors as the spawner and the join walk leave
// them: a map actor as the spawner places it, a carried member in joined as
// the join walk replaces its Mover (MOVE-122). It runs on an unadvanced World.
func (w *World) ConstructMissionMovers(joined []EntityID) {
	if w == nil || w.tick != 0 {
		return
	}
	moverBodies[w.game.movers].mission(w, joined)
}

// moverCrossed records that a crossing has stored the step cost of the cell
// it enters (MOVE-128). The tick owns w.movers (stepWorld detaches it), so the
// store is in place.
func (w *World) moverCrossed(id EntityID) {
	if r := w.moverFor(id); r != nil {
		r.Joined, r.Uncached = false, false
	}
}

// moverCell is the cell whose cost an actor's step-cost word was taken from:
// the cell it stands in, or during a crossing the cell its position is in.
func (w *World) moverCell(e Entity) cell {
	if e.Transit > 0 && e.Stride.Present && e.Transit <= e.TransitTotal {
		return strideCell(e.Stride, int32(e.TransitTotal-e.Transit), int32(e.TransitTotal))
	}
	return cell{e.X, e.Y}
}

// dropMovers forgets the records of actors the World no longer holds, and
// of actors whose Mover an original-SAV import holds.
func (w *World) dropMovers() {
	if w.movers == nil {
		return
	}
	next := make([]moverRecord, 0, len(w.movers))
	for _, r := range w.movers {
		if indexOfEntity(w.entities, r.Entity) >= 0 && w.motionFor(r.Entity) == nil {
			next = append(next, r)
		}
	}
	w.movers = next
}

// ApplyMover writes the record of actor id and the step-cost word into Mover
// bytes m and reports whether the World holds a record. The step-cost word is
// the occupy's and every crossing's store (MOVE-121, MOVE-128), taken from the
// cell the actor is in and its speed word now; a carried member that has made
// no crossing holds the join walk's 0. +0x08 holds the record's search radius
// for every owner (AI-692, AI-693). +0x09 holds the constructor's 0xff
// (MOVE-119, MOVE-122), 0 for the controlled player's actor now. A
// record of the claim alone writes the claim and reports false. A body writes
// the step it holds.
func (w *World) ApplyMover(id EntityID, m *[180]byte) bool {
	r := w.moverFor(id)
	i := indexOfEntity(w.entities, id)
	if r == nil || i < 0 {
		return false
	}
	if r.Mask == 0 {
		putWalkClaim(m, r.Claim)
		return false
	}
	e := w.entities[i]
	EditMoverHead(m[:], func(h *MoverHead) {
		h.Mask, h.Radius, h.SiegeRoute = r.Mask, r.Radius, constructorHead.SiegeRoute
		if w.HumanOwner(e.Owner) {
			h.SiegeRoute = 0
		}
	})
	cost := uint16(0)
	if !r.Joined {
		cost = w.stepCostWord(e, w.moverCell(e))
	}
	putStepCost(m, cost)
	if w.HumanOwner(e.Owner) && !r.Joined && !r.Uncached {
		// The occupy stores each cell entered; the join walk's new mover
		// holds 0 (UNIT-428).
		at := w.moverCell(e)
		putEntryCache(m, uint16(at.x)|uint16(at.y)<<8, 0x80, 0x80)
	}
	putWalkClaim(m, r.Claim)
	if at, ok := e.heldCell(); ok && e.Transit == 0 {
		putFelledStep(m, e.Stride, at)
	}
	return true
}

// adoptMovers takes, for every actor whose Mover a LOAD of an engine SAV
// imported into loaded, an import the policy has dropped, the record of the
// loaded bytes: the World then holds the Mover as the World that wrote the
// SAV held it. Every other actor keeps or receives its built record.
func (w *World) adoptMovers(loaded *savedActorMotionState) {
	moverBodies[w.game.movers].adopt(w, loaded)
}

// adoptMover takes e's record from the Mover bytes m an engine SAV wrote for
// it. A step-cost word of 0 where the cell's cost gives another is the join
// walk's, kept until the actor's first crossing. A Mover with no block-test
// mask holds no record (ProjectActorMotion repairs such a mask); e keeps the
// record it holds or receives the built one.
func (w *World) adoptMover(e Entity, m *[180]byte) {
	if m[5] == 0 {
		if w.moverFor(e.ID) == nil {
			w.constructMover(e)
		}
		return
	}
	cost := binary.LittleEndian.Uint16(m[0x72:])
	joined := cost == 0 && w.stepCostWord(e, w.moverCell(e)) != 0
	r := heldMover(e, m, joined)
	r.Uncached = cost != 0 && binary.LittleEndian.Uint32(m[0x82:]) == 0 && w.HumanOwner(e.Owner)
	w.setMover(r)
}

// constructBuiltMovers gives every actor that has no record the one the builder
// gives it from its current state.
func constructBuiltMovers(w *World) {
	for _, e := range w.entities {
		if w.motionFor(e.ID) == nil && w.moverFor(e.ID) == nil {
			w.setMover(w.builtMover(e, false))
		}
	}
}
