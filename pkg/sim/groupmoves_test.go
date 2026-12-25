package sim

import (
	"encoding/binary"
	"testing"
)

// gmWorld is a 64 by 64 World of one game with ents and one building.
func gmWorld(t *testing.T, second bool, ents ...Entity) *World {
	t.Helper()
	var s *Script
	if second {
		s = secondGameScript(t, nil, nil, nil)
	}
	house := Structure{ID: 0, Kind: 15, Col: 50, Row: 50, Width: 1, Height: 1, Attach: 1, Blocking: 1}
	rel := engRel(t, [3]uint32{9, SelfSlot, 1}, [3]uint32{SelfSlot, 9, 1})
	w, err := NewStructuredWorld(7, Bounds{Width: 64, Height: 64}, ModeCanonical, Terrain{}, ents, s, rel, nil, nil, nil, GhostTemplate{}, []Structure{house})
	if err != nil {
		t.Fatal(err)
	}
	if playsSecondGame(w) != second {
		t.Fatalf("fixture: second game %v, want %v", playsSecondGame(w), second)
	}
	return w
}

func gmUnit(id EntityID, x, y int32) Entity {
	return Entity{ID: id, Owner: SelfSlot, X: x, Y: y, HP: 60, MaxHP: 60, Speed: 16, Reach: 1, DamageBase: 3, AlwaysHits: true}
}

func gmTargets(t *testing.T, w *World, want map[EntityID]cell) {
	t.Helper()
	for id, c := range want {
		e := entityAt(t, w, id)
		if !e.HasTarget || e.TargetX != c.x || e.TargetY != c.y {
			t.Errorf("unit %d holds target %v (%d,%d), want (%d,%d)", id, e.HasTarget, e.TargetX, e.TargetY, c.x, c.y)
		}
	}
}

// A petrified member is listed like any other: it counts in the centre, takes
// its destination and stands until the hold ends (AI-1017, R2-ENGINE-2310).
func TestAPetrifiedMemberTakesTheGroupMove(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := gmWorld(t, second, gmUnit(1, 20, 20), gmUnit(2, 22, 20))
		w.attached = []ActiveEffect{{Target: 2, Spell: 20, Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 200}}
		if !w.stoneCursed(1) || w.stoneCursed(0) {
			t.Fatal("fixture: unit 2 alone must be petrified")
		}
		Step(w, []Command{gsMove(1, 30, 30, 1), gsMove(2, 30, 30, 1)})
		gmTargets(t, w, map[EntityID]cell{1: {29, 30}, 2: {31, 30}})
		for range 40 {
			Step(w, nil)
		}
		if e := entityAt(t, w, 2); e.X != 22 || e.Y != 20 || !e.HasTarget {
			t.Fatalf("the petrified member stands at (%d,%d) target %v; want (22,20) holding its order", e.X, e.Y, e.HasTarget)
		}
		w.attached = nil
		for range 40 {
			Step(w, nil)
		}
		if e := entityAt(t, w, 2); e.X == 22 && e.Y == 20 {
			t.Fatal("the freed member never walked its order")
		}
	})
}

// A petrified unit keeps an order given to it alone and carries it out when
// the stone ends: a walk, and a pickup of the sack under it, by the click or
// by the key (AI-513, R2-ENGINE-2310).
func TestAPetrifiedUnitKeepsItsOwnOrder(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := gmWorld(t, second, gmUnit(1, 20, 20), gmUnit(2, 26, 20))
		w.sacks = []Sack{makeSack(26, 20, 5, nil)}
		for _, id := range []EntityID{1, 2} {
			w.attached = append(w.attached, ActiveEffect{Target: id, Spell: w.stoneCurseSpell(), Kind: EffectAbsorption, Mode: EffectDuration, Remaining: 200})
		}
		if _, outcome := w.PickUpSackUnderfoot(2); outcome != SackPickupOrder {
			t.Fatalf("the pickup key under stone: outcome %d, want the order", outcome)
		}
		Step(w, []Command{MoveTo(1, CellPoint{X: 24, Y: 20}), PickUp(2, CellPoint{X: 26, Y: 20})})
		for range 20 {
			Step(w, nil)
		}
		if a := entityAt(t, w, 1); a.X != 20 || !a.HasTarget || a.TargetX != 24 || len(w.sacks) != 1 {
			t.Fatalf("under stone: unit 1 at %d target %v %d, %d sacks; want it standing with its order and the sack", a.X, a.HasTarget, a.TargetX, len(w.sacks))
		}
		w.attached = nil
		for range 200 {
			Step(w, nil)
		}
		if a := entityAt(t, w, 1); a.X != 24 || len(w.sacks) != 0 {
			t.Fatalf("freed: unit 1 at %d, %d sacks; want 24 and none", a.X, len(w.sacks))
		}
	})
}

// The place is one byte per axis and then clamped into the playable cells 8 to
// 55 of a 64 cell map (MOVE-216, R2-ENGINE-2311).
func TestAFormationPlacePastTheEdge(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, c := range []struct {
			x    int32
			a, b cell
		}{
			{8, cell{8, 30}, cell{10, 30}},
			{60, cell{55, 30}, cell{55, 30}},
			{1, cell{55, 30}, cell{8, 30}},
		} {
			w := gmWorld(t, second, gmUnit(1, 20, 20), gmUnit(2, 24, 20))
			Step(w, []Command{gsMove(1, c.x, 30, 1), gsMove(2, c.x, 30, 1)})
			gmTargets(t, w, map[EntityID]cell{1: c.a, 2: c.b})
		}
	})
}

// A member between two tiles adds its own fraction to the centre: unit 1 has
// walked from the middle of tile 21 most of the way to its west edge, so the
// centre is tile 20 (MOVE-217, R2-ENGINE-2312).
func TestTheFormationCentreReadsAMemberBetweenTiles(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := gmWorld(t, second, gmUnit(1, 21, 20), gmUnit(2, 20, 22))
		Step(w, []Command{gsMove(1, 9, 20, 1)})
		for range 400 {
			if e := entityAt(t, w, 1); e.Transit > 0 && int(e.TransitTotal-e.Transit) >= int(e.TransitTotal)/4 {
				break
			}
			Step(w, nil)
		}
		if e := entityAt(t, w, 1); e.X != 21 || e.Transit == 0 || !e.Stride.Present {
			t.Fatalf("fixture: unit 1 is not between tiles: %+v", e)
		}
		Step(w, []Command{gsMove(1, 30, 30, 2), gsMove(2, 30, 30, 2)})
		gmTargets(t, w, map[EntityID]cell{1: {31, 29}, 2: {30, 31}})
	})
}

// An order whose target is gone puts its listed units in one new group of
// order 0 and leaves their walk; nothing attacks (AI-1018, R2-ENGINE-2313).
func TestAnOrderWhoseTargetIsGoneRegroupsItsUnits(t *testing.T) {
	gone := map[string]func(id EntityID) Command{
		"attack":    func(id EntityID) Command { return Attack(id, 999) },
		"structure": func(id EntityID) Command { return AttackStructure(id, 999) },
		"cast":      func(id EntityID) Command { return Cast(id, 999, 1) },
		"scroll":    func(id EntityID) Command { return UseScroll(id, 0, 999) },
		"defend":    func(id EntityID) Command { return GroupDefend(id, 999, 9) },
	}
	eachGame(t, func(t *testing.T, second bool) {
		for name, order := range gone {
			w := gmWorld(t, second, gmUnit(1, 20, 20), gmUnit(2, 22, 20), gmUnit(3, 24, 24))
			Step(w, []Command{gsMove(1, 40, 40, 1), gsMove(2, 40, 40, 1), gsMove(3, 40, 40, 1)})
			was := w.savedGroupFor(1).ID
			Step(w, []Command{order(1), order(2)})
			g := w.savedGroupFor(1)
			if g.ID == was || g != w.savedGroupFor(2) || len(g.Members) != 2 || g.AI[0x20] != orderNone {
				t.Errorf("%s: group %+v after %d; want units 1 and 2 in one new group of order 0", name, g, was)
			}
			if left := w.savedGroupFor(3); left == nil || left.ID != was {
				t.Errorf("%s: unit 3 left its group", name)
			}
			for _, id := range []EntityID{1, 2} {
				if e := entityAt(t, w, id); !e.HasTarget || e.HasAttackTarget || e.GroupSpeed != 0 {
					t.Errorf("%s: unit %d target %v attack %v group speed %d; want its walk alone", name, id, e.HasTarget, e.HasAttackTarget, e.GroupSpeed)
				}
			}
		}
		// A scroll whose reader still walks to its place goes back to the pack
		// in the first game and is read in the second (R2-ENGINE-5044).
		w := gmWorld(t, second, gmUnit(1, 20, 20), Entity{ID: 2, Owner: 9, X: 32, Y: 20, HP: 60, MaxHP: 60})
		w.spells = []SpellRule{{ID: 1, School: 1, MaxRange: 3, DamageMin: 10, DamageMax: 10, TargetsUnit: true, Damaging: true}}
		scroll := ItemInstance{Code: 0xe10, Kind: 4, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 60<<16}}}
		w.carried = [][]ItemStack{{StackItem(scroll, 1)}, nil}
		Step(w, []Command{UseScroll(1, 0, 2)})
		Step(w, []Command{Attack(1, 999)})
		for range 200 {
			Step(w, nil)
		}
		pack, _ := w.CarriedItems(1)
		if hurt := w.entities[1].HP < 60; len(w.ScrollCasts()) != 0 || (len(pack) == 0) != second || hurt != second {
			t.Errorf("waiting scroll: %d in the pack, %d casts, target hurt %v", len(pack), len(w.ScrollCasts()), hurt)
		}
	})
}

// Units on a Move or a Swarm keep walking through an order at a gone target,
// to the cell they would reach without it, live and through the byte form; a
// second such order at the end leaves them there (AI-1018, AI-521,
// R2-ENGINE-2313).
func TestAnOrderAtAGoneTargetLeavesTheWalk(t *testing.T) {
	walks := map[string]func(EntityID, CellPoint, uint32) Command{"move": GroupMoveTo, "swarm": GroupSwarmTo}
	orders := map[string]func(id EntityID) Command{
		"none":      nil,
		"attack":    func(id EntityID) Command { return Attack(id, 999) },
		"structure": func(id EntityID) Command { return AttackStructure(id, 999) },
		"cast":      func(id EntityID) Command { return Cast(id, 999, 1) },
		"scroll":    func(id EntityID) Command { return UseScroll(id, 0, 999) },
		"defend":    func(id EntityID) Command { return GroupDefend(id, 999, 9) },
	}
	eachGame(t, func(t *testing.T, second bool) {
		for walk, to := range walks {
			for name, order := range orders {
				for _, state := range []uint8{0, actorStateAcquire} {
					a, b := gmUnit(1, 20, 20), gmUnit(2, 22, 20)
					a.ActorState, b.ActorState = state, state
					w := gmWorld(t, second, a, b)
					Step(w, []Command{to(1, CellPoint{X: 40, Y: 40}, 1), to(2, CellPoint{X: 40, Y: 40}, 1)})
					for range 60 {
						Step(w, nil)
					}
					if e := entityAt(t, w, 1); e.X == 20 || e.X == 39 {
						t.Fatalf("fixture: unit 1 is not on its way: %+v", e)
					}
					gone := func() {
						if order == nil {
							return
						}
						Step(w, []Command{order(1), order(2)})
						if cold := mustUnmarshal(t, mustMarshal(t, w)); cold.Hash() != w.Hash() {
							t.Fatalf("%s, %s: the byte form loses the walk", walk, name)
						}
						w = mustUnmarshal(t, mustMarshal(t, w))
					}
					gone()
					for leg := range 2 {
						for range 500 {
							Step(w, nil)
						}
						for id, c := range map[EntityID]cell{1: {39, 40}, 2: {41, 40}} {
							if e := entityAt(t, w, id); e.X != c.x || e.Y != c.y || e.HasTarget {
								t.Errorf("%s, %s from state %d, leg %d: unit %d ends at (%d,%d) target %v, want (%d,%d)", walk, name, state, leg, id, e.X, e.Y, e.HasTarget, c.x, c.y)
							}
						}
						gone()
					}
				}
			}
		}
	})
}

// A walk the order at a gone target kept gives way to the next order, and a
// Swarm member that fights on its way keeps a valid byte form.
func TestAnOrderAfterAGoneTarget(t *testing.T) {
	next := map[string]func(*World) Command{
		"move":   func(*World) Command { return gsMove(1, 12, 30, 7) },
		"guard":  func(*World) Command { return GroupStance(1, 1, 7) },
		"attack": func(*World) Command { return Attack(1, 9) },
	}
	eachGame(t, func(t *testing.T, second bool) {
		for name, order := range next {
			foe := gmUnit(9, 12, 30)
			foe.Owner, foe.HP, foe.MaxHP = 9, 5000, 5000
			w := gmWorld(t, second, gmUnit(1, 20, 20), foe)
			Step(w, []Command{gsMove(1, 40, 40, 1)})
			Step(w, []Command{Attack(1, 999)})
			// The second game drops the order at a gone target, so the unit's own
			// order record keeps the state it held (R2-ENGINE-2881).
			if o := w.savedOrder(1); o == nil || !second && o.State != 1 {
				t.Fatalf("fixture: order %+v, want state 1", o)
			}
			Step(w, []Command{order(w)})
			for range 600 {
				Step(w, nil)
			}
			if e := entityAt(t, w, 1); e.X > 22 || e.Y > 31 {
				t.Errorf("%s: unit 1 went to (%d,%d), its old walk", name, e.X, e.Y)
			}
		}
		foe := gmUnit(9, 25, 25)
		foe.Owner, foe.HP, foe.MaxHP = 9, 60, 60
		// Installed rows hold a relax of 1 or more (R2-ENGINE-3110); a relax of
		// 0 with a draw of 0 is a recovery byte 0, 256 steps (R2-ENGINE-3040).
		fighter := swarmFighter(1, SelfSlot, 20, 20)
		fighter.AttackRelax = 1
		w := gmWorld(t, second, fighter, foe)
		Step(w, []Command{GroupSwarmTo(1, CellPoint{X: 40, Y: 40}, 1)})
		for range 200 {
			if entityAt(t, w, 1).HasAttackTarget {
				break
			}
			Step(w, nil)
		}
		if !entityAt(t, w, 1).HasAttackTarget {
			t.Fatal("fixture: the Swarm member never fought")
		}
		Step(w, []Command{Attack(1, 999)})
		for range 200 {
			if cold := mustUnmarshal(t, mustMarshal(t, w)); cold.Hash() != w.Hash() {
				t.Fatal("the byte form loses the fighter")
			}
			Step(w, nil)
		}
		if e := entityAt(t, w, 1); e.X != 40 || e.Y != 40 {
			t.Errorf("the fighter ends at (%d,%d), want (40,40)", e.X, e.Y)
		}
	})
}

// A unit whose last order is not the walk keeps that order through an order at
// a gone target, as the same run without it.
func TestAGoneTargetLeavesTheOrderInForce(t *testing.T) {
	foe := gmUnit(9, 34, 20)
	foe.Owner, foe.HP, foe.MaxHP = 9, 5000, 5000
	at := CellPoint{X: 20, Y: 50}
	walks := map[string][]Command{"no walk": nil, "move": {GroupMoveTo(1, at, 1)}, "swarm": {GroupSwarmTo(1, at, 1)}}
	ground := func(second bool) *World {
		w := gmWorld(t, second, gmUnit(1, 20, 20), foe)
		w.sacks = []Sack{{X: 30, Y: 30, Gold: 1}}
		return w
	}
	eachGame(t, func(t *testing.T, second bool) {
		for name, c := range map[string]struct {
			world func() *World
			then  Command
			done  func(w *World) bool
		}{
			"attack":  {func() *World { return ground(second) }, Attack(1, 9), func(w *World) bool { return entityAt(t, w, 1).X == 33 && entityAt(t, w, 1).HasAttackTarget }},
			"pick up": {func() *World { return ground(second) }, PickUp(1, CellPoint{X: 30, Y: 30}), func(w *World) bool { return entityAt(t, w, 1).X == 30 && entityAt(t, w, 1).Y == 30 }},
			"cast":    {func() *World { return approachWorld(t) }, Cast(1, 2, 1), func(w *World) bool { return spAt(t, w, 2).HP < 500 }},
		} {
			for from, walk := range walks {
				var ends [2]Entity
				for k, gone := range [][]Command{nil, {Attack(1, 999)}} {
					w := c.world()
					Step(w, walk)
					Step(w, nil)
					Step(w, []Command{c.then})
					Step(w, nil)
					Step(w, gone)
					done := false
					for range 300 {
						Step(w, nil)
						done = done || c.done(w)
					}
					if ends[k] = entityAt(t, w, 1); !done {
						t.Errorf("%s after %s: gone order %v: the order in force was not carried out", name, from, k == 1)
					}
				}
				if a, b := ends[0], ends[1]; a.X != b.X || a.Y != b.Y || a.HasAttackTarget != b.HasAttackTarget || a.HasTarget != b.HasTarget {
					t.Errorf("%s after %s: unit 1 ends at (%d,%d), without the order at (%d,%d)", name, from, b.X, b.Y, a.X, a.Y)
				}
			}
		}
	})
}

// Two presses at one target are two orders by their tag, and an untagged queue
// names one order: only its first unit can end it.
func TestTwoPressesAtOneTarget(t *testing.T) {
	const none = ^EntityID(0)
	press := func(id EntityID, tag uint32) Command {
		c := Attack(id, 9)
		c.Group = tag
		return c
	}
	eachGame(t, func(t *testing.T, second bool) {
		for name, c := range map[string]struct {
			list []Command
			want [2]bool
		}{
			"one press":                    {[]Command{press(1, 1), press(2, 1)}, [2]bool{true, true}},
			"one press, first absent":      {[]Command{press(50, 1), press(2, 1)}, [2]bool{}},
			"first press of an absent one": {[]Command{press(50, 1), press(2, 2)}, [2]bool{false, true}},
			"second press opens absent":    {[]Command{press(1, 1), press(50, 2), press(2, 2)}, [2]bool{true, false}},
			"restored queue":               {[]Command{press(1, 0), press(none, 0), press(none, 0), press(2, 0)}, [2]bool{true, true}},
		} {
			foe := gmUnit(9, 30, 20)
			foe.Owner = 9
			w := gmWorld(t, second, gmUnit(1, 20, 20), gmUnit(2, 22, 20), foe)
			Step(w, c.list)
			for k, want := range c.want {
				if got := entityAt(t, w, EntityID(1+k)).HasAttackTarget; got != want {
					t.Errorf("%s: unit %d attacks %v, want %v", name, 1+k, got, want)
				}
			}
		}
	})
}

// A Group's commanded cell and a patrol's tail are the ordered cell itself at
// the map's border; a member's place alone is clamped (MOVE-216, AI-GROUPCMD-020,
// R2-ENGINE-1726, R2-ENGINE-1623).
func TestTheCommandedCellIsNotClamped(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, at := range []cell{{3, 20}, {60, 20}} {
			for _, order := range []int32{2, int32(orderMove), int32(orderSwarm2), subCommandPatrol} {
				w := gmWorld(t, second, gmUnit(1, 20, 20))
				Step(w, []Command{gsMove(1, 20, 24, 1)})
				w.cmdGroupOrder(ScriptInstant{Op: ScriptInstantGroupOrder, Group: w.savedGroupFor(1).Selector, HasGroup: true, Args: [scriptParams]int32{order, at.x, at.y}})
				gmCommanded(t, w, order == subCommandPatrol, at)
			}
			for name, order := range map[string]func(EntityID, CellPoint, uint32) Command{"patrol": GroupPatrolTo, "swarm": GroupSwarmTo, "move": GroupMoveTo} {
				w := gmWorld(t, second, gmUnit(1, 20, 20))
				Step(w, []Command{order(1, CellPoint{X: at.x, Y: at.y}, 1)})
				gmCommanded(t, w, name == "patrol", at)
				if e := entityAt(t, w, 1); name == "move" && e.TargetX != min(max(at.x, 8), 55) {
					t.Errorf("the member's place is (%d,%d), want a playable cell", e.TargetX, e.TargetY)
				}
			}
		}
	})
}

func gmCommanded(t *testing.T, w *World, patrol bool, at cell) {
	t.Helper()
	e, ai := entityAt(t, w, 1), w.savedGroupFor(1).AI
	if patrol && (e.PatrolTailX != at.x || e.PatrolTailY != at.y) {
		t.Errorf("patrol tail (%d,%d), want (%d,%d)", e.PatrolTailX, e.PatrolTailY, at.x, at.y)
	}
	if !patrol && (int32(ai[10]) != at.x || int32(ai[11]) != at.y) {
		t.Errorf("order %d holds the cell (%d,%d), want (%d,%d)", ai[0x20], ai[10], ai[11], at.x, at.y)
	}
}

// An unlisted first unit ends the whole order: an absent one, one in the dead
// state or another player's. A fallen one is skipped, and so is any later one
// (AI-1019, R2-ENGINE-2314).
func TestAnUnlistedFirstMemberEndsTheOrder(t *testing.T) {
	at := CellPoint{X: 30, Y: 30}
	orders := map[string]func(id EntityID) Command{
		"move":   func(id EntityID) Command { return gsMove(id, 30, 30, 1) },
		"attack": func(id EntityID) Command { return Attack(id, 4) },
		"guard":  func(id EntityID) Command { return GroupStance(id, 1, 1) },
		"swarm":  func(id EntityID) Command { return GroupSwarmTo(id, at, 1) },
		"patrol": func(id EntityID) Command { return GroupPatrolTo(id, at, 1) },
	}
	eachGame(t, func(t *testing.T, second bool) {
		for name, order := range orders {
			for _, c := range []struct {
				id   EntityID
				hp   int32
				ends bool
			}{{99, 60, true}, {3, -10, true}, {3, -9, false}, {3, -5, false}, {3, 0, false}, {3, 60, false}} {
				for _, first := range []bool{true, false} {
					third, foe := gmUnit(3, 26, 20), gmUnit(4, 40, 20)
					third.HP, foe.Owner = c.hp, 9
					w := gmWorld(t, second, gmUnit(1, 20, 20), gmUnit(2, 22, 20), third, foe)
					list := []Command{order(1), order(c.id), order(2)}
					if first {
						list = []Command{order(c.id), order(1), order(2)}
					}
					was := w.savedGroupFor(1).ID
					Step(w, list)
					for _, id := range []EntityID{1, 2} {
						if got := w.savedGroupFor(id).ID != was || entityAt(t, w, id).HasAttackTarget; got == (first && c.ends) {
							t.Errorf("%s, unit %d with HP %d first %v: unit %d ordered %v", name, c.id, c.hp, first, id, got)
						}
					}
					if c.hp <= 0 && (entityAt(t, w, 3).HasTarget || entityAt(t, w, 3).HasAttackTarget) {
						t.Errorf("%s: the fallen unit took the order", name)
					}
				}
			}
		}
		// An order that names its player lists that player's units alone.
		foe := gmUnit(4, 40, 20)
		foe.Owner = 9
		for _, first := range []bool{true, false} {
			w := gmWorld(t, second, gmUnit(1, 20, 20), foe)
			list := []Command{gsMove(1, 30, 30, 1), gsMove(4, 30, 30, 1)}
			if first {
				list[0], list[1] = list[1], list[0]
			}
			list[0].Player, list[1].Player = SelfSlot, SelfSlot
			Step(w, list)
			if e := entityAt(t, w, 1); e.HasTarget == first || entityAt(t, w, 4).HasTarget {
				t.Errorf("foreign unit first %v: unit 1 ordered %v", first, e.HasTarget)
			}
		}
	})
}

// A walker that must turn holds its next tile from the call that lists it,
// through a SAVE, until another tile is ordered (MOVE-219, R2-ENGINE-2317).
func TestAWalkerClaimsItsNextTileBeforeItsTurn(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		turner := gmUnit(1, 20, 20)
		turner.RotationSpeed, turner.Facing, turner.DesiredFacing = 4, 0, 0
		w := gmWorld(t, second, turner, gmUnit(2, 22, 21))
		next, other := cell{20, 21}, cell{20, 19}
		south := MoveTo(1, CellPoint{X: 20, Y: 30})
		Step(w, []Command{south})
		e := entityAt(t, w, 1)
		if e.X != 20 || e.Y != 20 || e.Transit != 0 || e.Facing == 128 {
			t.Fatalf("fixture: unit 1 is not turning in its tile: %+v", e)
		}
		if w.placementOpen(1, next.x, next.y) {
			t.Fatal("the tile a turning walker steps to next is free for another")
		}
		if !w.placementOpen(0, next.x, next.y) || !w.placementOpen(1, other.x, other.y) {
			t.Fatal("the claim closes its own unit's tile or another tile")
		}
		back := mustUnmarshal(t, mustMarshal(t, w))
		if back.placementOpen(1, next.x, next.y) {
			t.Fatal("the claim is lost in the byte form")
		}
		m, err := w.ProjectActorMotion(e, SavedActorMotion{Entity: 1}, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		mover := m.SavedMover()
		if got := binary.LittleEndian.Uint16(mover[0x80:]); got != packedCell(next.x, next.y) {
			t.Fatalf("the SAVE's claim is %#x, want %#x", got, packedCell(next.x, next.y))
		}
		// A neighbour ordered through the tile goes round it or waits.
		Step(w, []Command{MoveTo(2, CellPoint{X: 12, Y: 21})})
		for range 3 {
			Step(w, nil)
			a, b := entityAt(t, w, 1), entityAt(t, w, 2)
			if x, y := b.StepCell(); a.Transit == 0 && a.Y == 20 && x == next.x && y == next.y {
				t.Fatal("the neighbour entered the claimed tile")
			}
		}
		// A north order gives the south tile up.
		north := gmWorld(t, second, turner, gmUnit(2, 22, 21))
		Step(north, []Command{south})
		Step(north, []Command{MoveTo(1, CellPoint{X: 20, Y: 10})})
		Step(north, nil)
		if !north.placementOpen(1, next.x, next.y) {
			t.Fatal("the claim outlived the walk")
		}
	})
}

// Two crowds that turn and cross, one and two tiles wide, go the same way when
// the World passes through its byte form each tick.
func TestAnOftenLoadedCrowdWalksTheSame(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, side := range []uint8{1, 2} {
			var ents []Entity
			var orders []Command
			for i := range int32(4) {
				for k, x := range []int32{16, 34} {
					e := gmUnit(EntityID(1+10*int32(k)+i), x, 16+3*i)
					e.TokenSize, e.RotationSpeed = side, 8
					ents = append(ents, e)
					orders = append(orders, gsMove(e.ID, 50-x, 25-3*i, uint32(e.ID)))
				}
			}
			w, cold := gmWorld(t, second, ents...), gmWorld(t, second, ents...)
			Step(w, orders)
			Step(cold, orders)
			for n := range 300 {
				cold = mustUnmarshal(t, mustMarshal(t, cold))
				Step(w, nil)
				Step(cold, nil)
				if w.Hash() != cold.Hash() {
					t.Fatalf("side %d: the loaded crowd differs at tick %d", side, n)
				}
			}
		}
	})
}

// A unit loaded in the middle of a turn holds the tile its save claims.
func TestALoadedTurnHoldsItsClaimedTile(t *testing.T) {
	w := savedTurnWorldForTest(t, 0, 128, 16, 1, 0)
	m := w.motionFor(7)
	binary.LittleEndian.PutUint16(m.Mover[0x80:], packedCell(9, 9))
	at, _ := w.cellIndex(9, 9)
	if !savedTurnQueued(m) || newRouteScratch(w).at(DomainGround.layer(), at) != 1 || !w.motionOwnsCell(7, DomainGround.layer(), 9, 9) {
		t.Fatal("the claimed tile of a loaded turn is free")
	}
}

// The wait reads the ground units of the next tile whoever asks: a flyer never
// waits for a flyer, and waits for the ground unit under it (MOVE-220,
// R2-ENGINE-2318).
func TestAFlyerWaitsForGroundUnitsAlone(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, c := range []struct {
			name   string
			domain Domain
			want   uint8
		}{{"flyer", DomainAir, 0}, {"ground unit", DomainGround, 1}} {
			asker, other := gmUnit(1, 20, 20), gmUnit(2, 22, 20)
			asker.Domain, other.Domain = DomainAir, c.domain
			w := gmWorld(t, second, asker, other)
			Step(w, []Command{MoveTo(2, CellPoint{X: 40, Y: 20})})
			for range 400 {
				if e := entityAt(t, w, 2); e.Transit > 0 {
					break
				}
				Step(w, nil)
			}
			e := entityAt(t, w, 2)
			if e.Transit == 0 {
				t.Fatal("fixture: unit 2 never left its tile")
			}
			if got := w.blockedVerdict(nil, 0, cell{e.X, e.Y}); got != c.want {
				t.Errorf("a flyer before a moving %s: verdict %d, want %d", c.name, got, c.want)
			}
		}
	})
}
