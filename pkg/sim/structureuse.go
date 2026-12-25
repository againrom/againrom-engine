package sim

import (
	"encoding/binary"
	"slices"
)

// StructureUse is one explicit command, independent of overlapping unit IDs.
type StructureUse struct {
	Entity    EntityID
	Structure StructureID
}

func (w *World) StructureUses() []StructureUse { return slices.Clone(w.structureUses) }

// PointerKind reports a second-game Pointer kind (R2-ENGINE-517). A Pointer's
// UseAmount is its +0x6c word: the compiled action slot (R2-ENGINE-512), or
// PointerUnnamed.
func PointerKind(kind uint16) bool { return kind >= 0x46 && kind <= 0x4b }

// PointerUnnamed is the +0x6c word a Pointer's constructor stores, which the
// type-4 pass keeps when no gated type-11c record names the Pointer
// (R2-ENGINE-512, R2-ENGINE-517).
const PointerUnnamed int32 = -1

// useAmountValid reports an amount a structure of kind can hold.
func useAmountValid(kind uint16, amount int32) bool {
	return amount >= 0 || amount == PointerUnnamed && PointerKind(kind)
}

// pointerSlot is the action slot a use runs; a slot at or below 0 runs
// nothing (R2-ENGINE-518).
func (s Structure) pointerSlot() int32 {
	if !PointerKind(s.Kind) {
		return 0
	}
	return s.UseAmount
}

// PointerWord is the +0x6c word of a Pointer's record. It is false for a
// structure of another kind.
func (s Structure) PointerWord() (uint32, bool) {
	if !PointerKind(s.Kind) {
		return 0, false
	}
	return uint32(s.UseAmount), true
}

func (s Structure) Usable() bool {
	if s.Width == 0 || s.Height == 0 {
		return false
	}
	if s.pointerSlot() > 0 {
		return true
	}
	return usableKind(s.Kind)
}

// usableKind reports a kind whose use the world acts on: the wells, the shops
// 34 and 35, the kind 66 and the switches.
func usableKind(kind uint16) bool {
	switch kind {
	case 15, 16, 34, 35, 66:
		return true
	}
	return switchKind(kind)
}

// BehaviourStructureKind reports a structure kind the world reads as behaviour
// rather than as a plain structure: a usable kind, a Pointer, a shop or an
// inn of either game. A class a mod adds takes none of these ids.
func BehaviourStructureKind(kind uint16) bool {
	return usableKind(kind) || PointerKind(kind) || firstGameBuildings.class(kind) != VisitNone || secondGameBuildings.class(kind) != VisitNone
}

// switchKind reports a kind whose use toggles its +0x42 word between 0 and 1:
// the switches 28 and 29 (UNIT-STRUCTUSE-090, R2-ENGINE-1695) and the second
// game's altars 76 and 77 (R2-ENGINE-1695). The first game's Buildings table
// ends at kind 66 (DAT-BLD-005), so it places no altar.
func switchKind(kind uint16) bool { return kind == 28 || kind == 29 || kind == 76 || kind == 77 }

func (w *World) pruneStructureUses() {
	w.structureUses = slices.DeleteFunc(w.structureUses, func(u StructureUse) bool {
		i, si := indexOfEntity(w.entities, u.Entity), indexOfStructure(w.structures, u.Structure)
		return i < 0 || si < 0 || !w.entities[i].Alive() || w.entities[i].OffMap || !w.StructureUsable(w.structures[si])
	})
}

func (w *World) structureUseIndex(id EntityID) (int, bool) {
	return slices.BinarySearchFunc(w.structureUses, id, func(u StructureUse, id EntityID) int {
		if u.Entity < id {
			return -1
		}
		if u.Entity > id {
			return 1
		}
		return 0
	})
}

func (w *World) cancelStructureUse(id EntityID) {
	if at, ok := w.structureUseIndex(id); ok {
		w.structureUses = slices.Delete(w.structureUses, at, at+1)
	}
}

func (w *World) validStructureUse(i int, id StructureID) bool {
	si := indexOfStructure(w.structures, id)
	return i >= 0 && i < len(w.entities) && si >= 0 && w.StructureUsable(w.structures[si]) && w.entities[i].Alive() && !w.entities[i].OffMap
}

// usingStructure reports whether the actor has a structure use pending.
func (w *World) usingStructure(id EntityID) bool {
	_, ok := w.structureUseIndex(id)
	return ok
}

// beginStructureUse writes the state, the building and the destination the
// actor approaches and no attack progress, so a loaded attack cycle finishes
// before the approach begins (AI-STRUCTUSE-306, AI-ORDER-039). The pending use
// takes the place of a held destination: the movement pass leaves the actor
// standing until the cycle returns to ready and the attack pass then drops the
// retained order (step.go).
func (w *World) beginStructureUse(i int, id StructureID) bool {
	if !w.validStructureUse(i, id) || !w.cancelScroll(i) {
		return false
	}
	if !w.castHolds(i, waitStructureUse) {
		w.clearActorCast(i)
	}
	w.dropWaitingCast(i)
	w.invalidateActorMotion(w.entities[i].ID, "structure use supersedes original movement")
	w.clearOrder(i)
	e := &w.entities[i]
	e.clearAttackBetweenCycles()
	e.clearTurn()
	e.clearGroupSpeed()
	w.commandGroup([]int{i}, orderMove, cellOf(e))
	at, found := w.structureUseIndex(e.ID)
	use := StructureUse{Entity: e.ID, Structure: id}
	if found {
		w.structureUses[at] = use
	} else {
		w.structureUses = slices.Insert(w.structureUses, at, use)
	}
	w.syncSavedActorCommand(i)
	return true
}

func (w *World) finishStructureUse(i int) {
	e := w.entities[i]
	w.cancelStructureUse(e.ID)
	// The click origin was only a provisional movement destination. Retire
	// it at the actual stopping cell before saved Group dispatch resumes.
	dst := uint16(e.X) | uint16(e.Y)<<8
	o := w.ensureSavedOrder(i)
	o.setDestination(dst)
	binary.LittleEndian.PutUint32(o.Raw[0x50:], 0)
	if g := w.savedGroupFor(e.ID); g != nil {
		setGroupWords(w, g, nil, rowCommanded, groupValues{commanded: cellOf(&e)})
	}
}

func structureUseGoal(s Structure) (cell, int64) {
	goal, radius := cell{s.Col, s.Row}, int64(1)
	if s.Width == 3 || s.Width == 4 {
		goal.x++
		goal.y++
		radius = 2
	} else if s.Width != 1 && s.Width != 2 {
		goal.x += 2
		goal.y += 2
		radius = 3
	}
	return goal, radius
}

// A bounded route is selected once and reused. Failure retires the command;
// repeated unreachable clicks cannot leave a per-tick search loop behind.
func (w *World) advanceStructureUse(scratch *routeScratch, i int) bool {
	at, ok := w.structureUseIndex(w.entities[i].ID)
	if !ok {
		return false
	}
	si := indexOfStructure(w.structures, w.structureUses[at].Structure)
	if si < 0 || !w.StructureUsable(w.structures[si]) {
		w.finishStructureUse(i)
		return false
	}
	s := w.structures[si]
	goal, radius := structureUseGoal(s)
	a := w.entities[i]
	// The use waits while the unit withdraws: no approach and no use while an
	// arm holds, and a flight under way is walked out (AI-WITHDRAW-026).
	if arm, _ := w.withdrawalArm(i); arm != withdrawNone ||
		a.HasTarget && (a.HP <= a.Withdraw || a.HP <= a.Wimpy) && (cell{a.TargetX, a.TargetY}).chebyshevTo(goal) > radius {
		return false
	}
	if cellOf(&a).chebyshevTo(goal) <= radius {
		if !w.restAt(scratch, i) {
			return true
		}
		if w.turnToCell(i, goal.x, goal.y) {
			return true
		}
		w.finishStructureUse(i)
		w.applyStructureUse(i, si)
		return true
	}
	if a.HasTarget && (cell{a.TargetX, a.TargetY}).chebyshevTo(goal) <= radius && w.open(scratch, terrainRelation, i, a.TargetX, a.TargetY) {
		return false
	}
	if w.approachCell(scratch, i, goal, radius, nil) {
		return false
	}
	w.finishStructureUse(i)
	w.restAt(scratch, i)
	return true
}

func (w *World) applyStructureUse(i, si int) {
	s := w.structures[si]
	if slot := s.pointerSlot(); slot > 0 {
		w.runSlotAction(slot, true, w.entities[i].Owner)
		return
	}
	if class := w.visitClass(s.Kind); class != VisitNone {
		if slices.Contains(w.visitors, w.entities[i].ID) && !w.PlayerDisconnected(w.entities[i].Owner) {
			w.enterBuilding(i, s, class)
		}
		return
	}
	if switchKind(s.Kind) {
		w.structures[si].Field42 = 0
		if s.Field42 == 0 {
			w.structures[si].Field42 = 1
		}
		return
	}
	if s.Kind == multiplayerChurch {
		// The arm takes the unit's owner and asks for no hero (R2-ENGINE-5252,
		// SESS-248).
		owner := w.entities[i].Owner
		w.markLeave(owner, 0)
		if o := w.castObservation; o != nil && w.game.churchSaves && !w.networkSession && w.HumanOwner(owner) {
			o.characterSaves = append(o.characterSaves, owner)
		}
		return
	}
	if (s.Kind != 15 && s.Kind != 16) || s.UseAmount <= 0 || int16(s.Field42) <= 0 || !w.sourceMutationReady(i) {
		return
	}
	// The installed named potion supplies the amount. Use the same source
	// profile mutation and clamped pools as the carried potion path.
	n := w.sourceMutationCopy(i)
	n.structures = slices.Clone(w.structures)
	kind := uint8(6)
	if s.Kind == 16 {
		kind = 9
	}
	if !n.applyUntimedPotionPool(i, kind, s.UseAmount) {
		return
	}
	n.entities[i].refreshExperienceValue()
	n.structures[si].Field42--
	if !n.savedMutationValid() {
		return
	}
	*w = n
}

// runSlotAction runs one compiled instant: once per Pointer arrival, and an
// Outpost's action. A Pointer's word indexes the compiled program (byIndex),
// so with earlier nodes omitted it runs a later node's instant, and an index
// past the program runs nothing (R2-ENGINE-4131, R2-ENGINE-3609). An Outpost
// names the source action slot; a slot no instant came from runs nothing. An
// interactive dialogue waits for the player by, whose unit ran the slot.
func (w *World) runSlotAction(slot int32, byIndex bool, by uint32) {
	if w.script == nil {
		return
	}
	run := func(in ScriptInstant) {
		// Only a game with a message body of its own reports a message from here.
		if w.ownInstant(in) && w.raisesDialogue(in) {
			if !w.presentPlayer(by) {
				by = 0
			}
			w.raiseDialogue(in.Args[0], by)
		}
		w.runInstantObserved(in, w.castObservation)
	}
	if byIndex {
		if slot >= 0 && int(slot) < len(w.script.instants) {
			run(w.script.instants[slot])
		}
		return
	}
	for _, in := range w.script.instants {
		if in.Slot == slot {
			run(in)
			return
		}
	}
}

// rechargeStructures is called by the world pass. Every spent well gains one
// charge at each multiple of 60 full ticks, 960 ticks apart, in both games
// (UNIT-558, R2-ENGINE-5556).
func (w *World) rechargeStructures() {
	if w.fullTick%60 != 0 {
		return
	}
	for i, s := range w.structures {
		if (s.Kind == 15 || s.Kind == 16) && int16(s.Field42) >= 0 && s.Field42 < s.MaxHealth {
			w.structures[i].Field42++
		}
	}
}

// RestoreStructureUseMetadata fills only fields older forms did not store.
// Existing current metadata remains part of the saved world's identity. A
// Pointer without a slot takes the word of the same Pointer in fresh: a form
// older than the slot stored none, and one older than PointerUnnamed held it
// as 0.
func (w *World) RestoreStructureUseMetadata(fresh []Structure) {
	for _, s := range fresh {
		i := indexOfStructure(w.structures, s.ID)
		if i < 0 {
			continue
		}
		if w.structures[i].Kind == 0 {
			w.structures[i].Kind = s.Kind
			w.structures[i].UseAmount = s.UseAmount
		} else if w.structures[i].Kind == s.Kind && PointerKind(s.Kind) && w.structures[i].UseAmount <= 0 {
			w.structures[i].UseAmount = s.UseAmount
		}
	}
}
