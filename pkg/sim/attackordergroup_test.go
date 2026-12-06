package sim

import (
	"encoding/binary"
	"slices"
	"testing"
)

// attackGroupWorld holds three selected units, 1 and 2 with the unselected 4
// in one Guard Group and 3 alone in a Hold Group, and the foe 9.
func attackGroupWorld(t *testing.T, second bool) (w *World, guardID, holdID uint32) {
	t.Helper()
	rel := engRel(t, [3]uint32{SelfSlot, 3, 1}, [3]uint32{3, SelfSlot, 2})
	w = engWorld(t, rel,
		withdrawalFighter(1, SelfSlot, 20, 20, 100),
		withdrawalFighter(2, SelfSlot, 20, 22, 100),
		withdrawalFighter(3, SelfSlot, 22, 22, 100),
		withdrawalFighter(4, SelfSlot, 18, 20, 100),
		withdrawalFighter(9, 3, 21, 21, 100))
	if second {
		w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	}
	Step(w, []Command{GroupStance(1, OrderGuard, 7), GroupStance(2, OrderGuard, 7), GroupStance(4, OrderGuard, 7), GroupStance(3, OrderStandGround, 8)})
	guard, hold := w.savedGroupFor(1), w.savedGroupFor(3)
	if guard == nil || hold == nil || guard.ID == hold.ID || w.savedGroupFor(2).ID != guard.ID || w.savedGroupFor(4).ID != guard.ID {
		t.Fatalf("fixture: Guard Group %+v and Hold Group %+v", guard, hold)
	}
	return w, guard.ID, hold.ID
}

// decideAttack gives unit id the attack the engagement decision issues, which
// leaves the unit in its Group. A fixture whose script or Group decision must
// still reach the attacker takes this route: the player's attack order moves
// it into a fresh Group of its own (AI-1111).
func decideAttack(t *testing.T, w *World, id, victim EntityID) {
	t.Helper()
	i := indexOfEntity(w.entities, id)
	if i < 0 || !w.orderAttack(i, victim) {
		t.Fatalf("fixture: unit %d took no attack on %d", id, victim)
	}
	w.publishEngagementOrder(i)
}

func savedGroupByID(w *World, id uint32) *SavedGroup {
	for i := range w.savedGroups.Groups {
		if w.savedGroups.Groups[i].ID == id {
			return &w.savedGroups.Groups[i]
		}
	}
	return nil
}

func groupEntities(g *SavedGroup) []EntityID {
	var out []EntityID
	for _, m := range g.Members {
		out = append(out, m.Entity)
	}
	return out
}

// TestAnAttackOrderMovesEverySelectedUnitIntoOneFreshOrderZeroGroup: the
// first game's attack order moves exactly its resolved units into one fresh
// Group at order 0, in command order; the Groups they leave stay listed
// (AI-1111, AI-CMD-033, SAV-GRPCMD-578). The second game keeps its own regroup.
func TestAnAttackOrderMovesEverySelectedUnitIntoOneFreshOrderZeroGroup(t *testing.T) {
	t.Parallel()

	w, guardID, holdID := attackGroupWorld(t, false)
	Step(w, []Command{Attack(3, 9), Attack(1, 9), Attack(2, 9)})
	g := w.savedGroupFor(1)
	if g == nil || g.ID == guardID || g.ID == holdID || g.AI[0x20] != orderNone {
		t.Fatalf("the attacker stands in %+v, want a fresh Group at order 0", g)
	}
	if got := groupEntities(g); !slices.Equal(got, []EntityID{3, 1, 2}) {
		t.Fatalf("attack Group members %v, want [3 1 2]", got)
	}
	for _, id := range []EntityID{1, 2, 3} {
		e := entityAt(t, w, id)
		if w.savedGroupFor(id).ID != g.ID || e.CommandGroup != g.Selector || e.ActorState != actorStateEngage || !e.HasAttackTarget || e.AttackTarget != 9 {
			t.Errorf("unit %d: Group %d selector %d state %#x victim %d, want Group %d, state 3 and victim 9",
				id, w.savedGroupFor(id).ID, e.CommandGroup, e.ActorState, e.AttackTarget, g.ID)
		}
	}
	if guard := savedGroupByID(w, guardID); guard == nil || !slices.Equal(groupEntities(guard), []EntityID{4}) {
		t.Errorf("the Guard Group is %+v, want it listed with only unit 4", guard)
	}
	if hold := savedGroupByID(w, holdID); hold == nil || len(hold.Members) != 0 {
		t.Errorf("the emptied Hold Group is %+v, want it listed with no member", hold)
	}

	w2, guard2, _ := attackGroupWorld(t, true)
	Step(w2, []Command{Attack(1, 9), Attack(2, 9)})
	if w2.savedGroupFor(1).ID != guard2 || w2.savedGroupFor(2).ID != guard2 {
		t.Errorf("second game: the Guard attackers left their Group for %d and %d", w2.savedGroupFor(1).ID, w2.savedGroupFor(2).ID)
	}
}

// TestASelfTargetAttackMemberAcquiresAtItsOwnCell: the attack order gives a
// member whose target is itself state 0xc posted at its own cell, in the
// order's Group (AI-1111, AI-CMD-054).
func TestASelfTargetAttackMemberAcquiresAtItsOwnCell(t *testing.T) {
	t.Parallel()

	w := engWorld(t, engRel(t, [3]uint32{SelfSlot, 3, 1}),
		withdrawalFighter(1, SelfSlot, 20, 20, 100),
		withdrawalFighter(4, SelfSlot, 18, 20, 100))
	Step(w, []Command{GroupStance(1, OrderGuard, 7), GroupStance(4, OrderGuard, 7)})
	guardID := w.savedGroupFor(1).ID
	if s := entityAt(t, w, 1).ActorState; s == actorStateAcquire {
		t.Fatalf("fixture: the Guard member already holds state 0xc")
	}
	Step(w, []Command{Attack(1, 1)})
	e := entityAt(t, w, 1)
	if e.ActorState != actorStateAcquire || e.HasAttackTarget || e.PostX != e.X || e.PostY != e.Y {
		t.Fatalf("self-target member: state %#x victim %t post (%d,%d) at (%d,%d), want 0xc, no victim, post at its cell",
			e.ActorState, e.HasAttackTarget, e.PostX, e.PostY, e.X, e.Y)
	}
	o := w.savedOrder(1)
	if o == nil || o.State != uint32(actorStateAcquire) || binary.LittleEndian.Uint16(o.Raw[:]) != uint16(e.X)|uint16(e.Y)<<8 {
		t.Fatalf("self-target member's order record %+v, want state 0xc posted at its cell", o)
	}
	if g := w.savedGroupFor(1); g == nil || g.ID == guardID || g.AI[0x20] != orderNone {
		t.Fatalf("self-target member stands in %+v, want the order's fresh order-0 Group", g)
	}
}

// TestARefusedAttackMemberJoinsTheGroupAndKeepsItsState: a petrified unit the
// attack step refuses still joins the order's fresh Group (AI-1111), and
// keeps the state and saved order it had; the second game leaves it in its
// own Group.
func TestARefusedAttackMemberJoinsTheGroupAndKeepsItsState(t *testing.T) {
	t.Parallel()

	for _, second := range []bool{false, true} {
		w, _, holdID := attackGroupWorld(t, second)
		w.attached = []ActiveEffect{{Target: 3, Spell: w.stoneCurseSpell(), Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 200}}
		if !w.stoneCursed(indexOfEntity(w.entities, 3)) {
			t.Fatal("fixture: unit 3 is not petrified")
		}
		if s := entityAt(t, w, 3).ActorState; s != actorStateAcquire {
			t.Fatalf("fixture: the Hold member is at state %#x, want 0xc", s)
		}
		Step(w, []Command{Attack(3, 9), Attack(1, 9)})
		e := entityAt(t, w, 3)
		o := w.savedOrder(3)
		if e.ActorState != actorStateAcquire || o == nil || o.State != uint32(actorStateAcquire) || e.HasAttackTarget {
			t.Errorf("second=%t: the refused unit is at state %#x, order %+v, victim %t; want 0xc kept and no victim", second, e.ActorState, o, e.HasAttackTarget)
		}
		g := w.savedGroupFor(3)
		if second {
			if g == nil || g.ID != holdID {
				t.Errorf("second game: the refused unit moved to %+v, want its Hold Group %d", g, holdID)
			}
			continue
		}
		if g == nil || g.ID == holdID || g.AI[0x20] != orderNone || !slices.Equal(groupEntities(g), []EntityID{3, 1}) {
			t.Errorf("the refused unit stands in %+v, want the fresh order-0 Group of [3 1]", g)
		}
		if a := entityAt(t, w, 1); a.ActorState != actorStateEngage || w.savedGroupFor(1).ID != g.ID {
			t.Errorf("the accepted member is at state %#x in Group %d, want state 3 in the attack Group", a.ActorState, w.savedGroupFor(1).ID)
		}
	}
}

// TestASecondGameAttackStopsASelfTarget: a unit ordered to attack itself stops
// at its own cell with order 0xc and no victim (R2-ENGINE-2882).
func TestASecondGameAttackStopsASelfTarget(t *testing.T) {
	t.Parallel()

	w, guardID, _ := attackGroupWorld(t, true)
	if s := entityAt(t, w, 1).ActorState; s == actorStateAcquire {
		t.Fatalf("fixture: the Guard member already holds state 0xc")
	}
	Step(w, []Command{Attack(1, 1)})
	e := entityAt(t, w, 1)
	o := w.savedOrder(1)
	if e.ActorState != actorStateAcquire || e.HasAttackTarget || e.PostX != e.X || e.PostY != e.Y || w.savedGroupFor(1).ID == guardID {
		t.Fatalf("self-target in the second game: state %#x victim %t post (%d,%d) at (%d,%d) Group %d; want 0xc, no victim, post at its cell, a new Group",
			e.ActorState, e.HasAttackTarget, e.PostX, e.PostY, e.X, e.Y, w.savedGroupFor(1).ID)
	}
	if o == nil || o.State != uint32(actorStateAcquire) || binary.LittleEndian.Uint16(o.Raw[:]) != uint16(e.X)|uint16(e.Y)<<8 {
		t.Fatalf("self-target order record %+v, want state 0xc posted at its cell", o)
	}
}

// TestALivingAttackMemberStaysInTheAttackGroupAfterItsVictimDies: the victim's
// death removes no living member from the attack Group (AI-1111, AI-374).
func TestALivingAttackMemberStaysInTheAttackGroupAfterItsVictimDies(t *testing.T) {
	t.Parallel()

	w, guardID, _ := attackGroupWorld(t, false)
	Step(w, []Command{Attack(1, 9), Attack(2, 9)})
	g := w.savedGroupFor(1)
	if g == nil || g.ID == guardID {
		t.Fatalf("the attackers stand in %+v, want a fresh Group", g)
	}
	id := g.ID
	Step(w, []Command{TerminalKill(9)})
	for range 64 {
		Step(w, nil)
	}
	if v, ok := w.Entity(9); ok && v.OrdinaryTargetable() {
		t.Fatalf("fixture: the victim is still targetable: %+v", v)
	}
	for _, mid := range []EntityID{1, 2} {
		if e := entityAt(t, w, mid); !e.Alive() {
			t.Fatalf("fixture: member %d died", mid)
		}
	}
	after := savedGroupByID(w, id)
	if after == nil || after.AI[0x20] != orderNone || !slices.Equal(groupEntities(after), []EntityID{1, 2}) {
		t.Fatalf("after the victim's death the attack Group is %+v, want both living members at order 0", after)
	}
	if guard := savedGroupByID(w, guardID); guard == nil || !slices.Equal(groupEntities(guard), []EntityID{4}) {
		t.Fatalf("a member returned to the Guard Group: %+v", guard)
	}
}
