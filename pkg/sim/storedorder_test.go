package sim

import (
	"slices"
	"testing"
)

// stepAndRead gives the commands in one step and lets the group pass read the
// orders they stored, so the next step is the first one a unit acts on them.
func stepAndRead(w *World, commands ...Command) {
	Step(w, commands)
	w.readStoredOrders()
}

// orderAndBegin gives the commands and runs the World to the step in which the
// unit begins them: the one after the group pass, and for a cast the one after
// its installing step (AI-489, SESS-283).
func orderAndBegin(w *World, commands []Command) {
	stepAndRead(w, commands...)
	for _, c := range commands {
		if c.Kind == KindCast || c.Kind == KindCastAt || c.Kind == KindUseScroll || c.Kind == KindUseScrollAt {
			Step(w, nil)
			break
		}
	}
	Step(w, nil)
}

// stepRead gives the commands as orders the group pass has read already and
// runs the step in which the units act on them; a cast in reach has its
// installing step before that one. The tests of what an order does start here:
// the wait itself is held by TestEveryStoredOrderBeginsWithTheGroupPass.
func stepRead(w *World, commands []Command) []CastEvent {
	return stepReadReported(w, commands).Casts
}

func stepReadReported(w *World, commands []Command) Report {
	if !slices.ContainsFunc(commands, storesOrder) {
		return StepReported(w, commands)
	}
	w.applyCommands(commands, nil)
	w.readStoredOrders()
	first := StepReported(w, nil)
	if !slices.ContainsFunc(commands, func(c Command) bool {
		i := indexOfEntity(w.entities, c.Entity)
		return i >= 0 && w.entities[i].PendingOrder.RowAdmitted && w.ActorOrderProgress(c.Entity) == 2
	}) {
		return first
	}
	next := StepReported(w, nil)
	next.Casts = append(first.Casts, next.Casts...)
	return next
}

type storedOrderKind struct {
	name  string
	order Command
	// begun reports that the unit acts on its order.
	begun func(w *World) bool
}

// in is the order in the given game, whose Teleport has its own id.
func (k storedOrderKind) in(game ScriptDialect) Command {
	if game == ScriptROM2 && k.order.Kind == KindCastAt {
		k.order.Spell = 23
	}
	return k.order
}

// storedOrderKinds are the orders a setter leaves to the group pass.
var storedOrderKinds = []storedOrderKind{
	{"pick-up", PickUp(1, CellPoint{X: 6, Y: 3}), func(w *World) bool {
		return w.entities[0].Transit != 0 || w.entities[0].TurnRemaining != 0 || w.entities[0].X != 3
	}},
	{"attack", Attack(1, 2), func(w *World) bool {
		return w.entities[0].Transit != 0 || w.entities[0].TurnRemaining != 0 || w.entities[0].AttackPhase != AttackReady || w.entities[0].X != 3
	}},
	{"building", UseStructure(1, 0), func(w *World) bool {
		return w.entities[0].Transit != 0 || w.entities[0].TurnRemaining != 0 || w.entities[0].X != 3 || w.entities[0].Y != 3
	}},
	{"cast", Cast(1, 2, 1), func(w *World) bool { return len(w.bookCasts) != 0 && !w.bookCasts[0].AtCell }},
	{"cell cast", CastAt(1, 26, CellPoint{X: 6, Y: 3}), func(w *World) bool { return len(w.bookCasts) != 0 && w.bookCasts[0].AtCell }},
	{"scroll", UseScroll(1, 0, 2), func(w *World) bool { return len(w.scrollCasts) != 0 && w.scrollCasts[0].Started }},
}

func storedOrderWorld(t *testing.T, game ScriptDialect) *World {
	t.Helper()
	s, err := newScript(game, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	like := manualCastWorld(t)
	if game == ScriptROM2 {
		for i, row := range like.spells {
			if row.ID == 26 {
				row.ID = 23 // the second game's Teleport (R2-ENGINE-705)
			}
			like.spells[i] = secondRow(row)
		}
	}
	// A mage whose reach is below 2 holds an attack order and strikes nobody.
	hero := &like.entities[0]
	hero.Owner, hero.Reach, hero.KnownSpells = SelfSlot, 2, hero.KnownSpells|1<<23
	w, err := NewStructuredWorld(42, like.bounds, ModeCanonical, Terrain{}, like.entities, s, Relations{},
		[]Sack{{X: 6, Y: 3, Gold: 5}}, nil, like.spells, GhostTemplate{},
		[]Structure{{ID: 0, Col: 6, Row: 7, MaxHealth: 1, Width: 1, Height: 1, Kind: 28, Attach: 1, Blocking: 1}})
	if err != nil {
		t.Fatal(err)
	}
	item := ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 1 | 60<<16}}}
	w.carried[0] = []ItemStack{StackItem(item, 1)}
	return w
}

// An order waits for the next group pass, at most 16 steps, in both games. A
// cast then takes one installing step. A save between the press and the pass
// keeps the wait (AI-356, AI-458, AI-489, AI-1261, SESS-283, R2-ENGINE-541).
func TestEveryStoredOrderBeginsWithTheGroupPass(t *testing.T) {
	next := PickUp(1, CellPoint{X: 6, Y: 3})
	next.Spell = pickupCollectsOn
	if storesOrder(next) {
		t.Fatal("a collect order's next search waits a second time")
	}
	for _, game := range []ScriptDialect{ScriptROM1, ScriptROM2} {
		for _, kind := range storedOrderKinds {
			w := storedOrderWorld(t, game)
			Step(w, []Command{kind.in(game)})
			waited := 0
			for w.entities[0].PendingOrder.Stored && waited <= 16 {
				if w.autoCastMoment(0) {
					t.Fatalf("game %d %s: the automatic cast goes before the waiting order", game, kind.name)
				}
				if kind.begun(w) {
					t.Fatalf("game %d %s: begun %d steps after the press, before the group pass", game, kind.name, waited)
				}
				back := worldRoundTripForTest(t, w)
				Step(w, nil)
				Step(back, nil)
				if back.Hash() != w.Hash() {
					t.Fatalf("game %d %s: a save lost the wait", game, kind.name)
				}
				waited++
			}
			if waited == 0 || waited > 16 {
				t.Fatalf("game %d %s: the order waited %d steps, want 1 to 16", game, kind.name, waited)
			}
			for n := 0; n < 3 && !kind.begun(w); n++ {
				Step(w, nil)
			}
			if !kind.begun(w) {
				t.Errorf("game %d %s: not begun after the group pass: %+v", game, kind.name, w.entities[0])
			}
		}
	}
}

// Stone refuses no order: the unit reads its stored order when the stone ends
// (AI-513). Of a spell or a scroll and an order given after it in the same
// wait, under stone or free, the unit runs the last alone (AI-356, AI-1261,
// R2-ENGINE-541).
func TestAStonedUnitRunsItsStoredOrderWhenTheStoneEnds(t *testing.T) {
	for _, game := range []ScriptDialect{ScriptROM1, ScriptROM2} {
		for _, kind := range storedOrderKinds {
			for _, first := range storedOrderKinds[3:] {
				for _, stone := range []uint16{0, 40} {
					if first.name == kind.name {
						continue
					}
					w := storedOrderWorld(t, game)
					if stone != 0 {
						w.attached = append(w.attached, ActiveEffect{Target: 1, Spell: w.stoneCurseSpell(), Kind: EffectAbsorption,
							Mode: EffectDuration, Remaining: stone})
					}
					Step(w, []Command{first.in(game), kind.in(game)})
					begun := false
					for range 120 {
						begun = begun || kind.begun(w)
						if first.begun(w) {
							t.Fatalf("game %d, stone %d: the %s ran, though the %s was ordered after it", game, stone, first.name, kind.name)
						}
						Step(w, nil)
					}
					if !begun {
						t.Errorf("game %d, stone %d: the %s after a %s never began", game, stone, kind.name, first.name)
					}
				}
			}
			w := storedOrderWorld(t, game)
			w.attached = append(w.attached, ActiveEffect{Target: 1, Spell: w.stoneCurseSpell(), Kind: EffectAbsorption,
				Mode: EffectDuration, Remaining: 40})
			Step(w, []Command{MoveTo(1, CellPoint{X: 1, Y: 9}), kind.in(game)})
			for w.stoneCursed(0) {
				if kind.begun(w) {
					t.Fatalf("game %d %s: a stoned unit acted", game, kind.name)
				}
				Step(w, nil)
			}
			for n := 0; n < 20 && !kind.begun(w); n++ {
				Step(w, nil)
			}
			if !kind.begun(w) {
				t.Errorf("game %d %s: the order was lost under stone: %+v", game, kind.name, w.entities[0])
			}
		}
	}
}
