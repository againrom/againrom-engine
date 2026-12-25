package sim

import (
	"slices"
	"testing"
)

// Two units whose blows land in one step act in the order of the world list,
// each one whole: the first fells the second before the second's healing
// effect and blow come, whichever id it has (MOVE-471, R2-ENGINE-6233).
func TestTwoUnitsStrikeInOneStepInTheOrderOfTheList(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, order := range [][2]EntityID{{1, 2}, {2, 1}} {
			w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}, [3]uint32{3, 2, 1}),
				engFighter(1, 2, 5, 5), engFighter(2, 3, 6, 5))
			if second {
				asSecondGame(t, w)
			}
			w.actorTraversal = order[:]
			for i := range w.entities {
				e := &w.entities[i]
				e.HP, e.DyingTime = 2, 5
				if !w.attachAttack(i, 3-e.ID, AttackTargetUnit, false) {
					t.Fatal("the attack was not admitted")
				}
				e.AttackPhase, e.AttackCountdown = AttackCharging, 1
				w.attached = append(w.attached, ActiveEffect{Target: e.ID, Spell: 90, Kind: EffectHealth,
					Mode: EffectContinuous, Magnitude: 10, Remaining: 96})
			}
			Step(w, nil)
			first, other := spAt(t, w, order[0]), spAt(t, w, order[1])
			if !first.Alive() || first.HP != 12 || other.Alive() || other.HP != -1 {
				t.Errorf("second %v, list %v: health %d and %d, want 12 and -1", second, order, first.HP, other.HP)
			}
		}
	}
}

// A unit felled by one behind it in the list falls in its own next step: until
// then it keeps its order and its whole defence, holds its cell and loads as it
// was saved (AI-1658, R2-ENGINE-6233).
func TestAFelledUnitFallsInItsOwnStep(t *testing.T) {
	for _, second := range []bool{false, true} {
		victim := engFighter(1, 2, 5, 5)
		victim.Defence, victim.DyingTime = 40, 5
		w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}, [3]uint32{3, 2, 1}), victim, engFighter(2, 3, 6, 5))
		if second {
			asSecondGame(t, w)
		}
		w.actorTraversal = []EntityID{1, 2}
		for i := range w.entities {
			if !w.attachAttack(i, 3-w.entities[i].ID, AttackTargetUnit, false) {
				t.Fatal("the attack was not admitted")
			}
		}
		w.entities[0].HP = 1
		w.entities[1].AttackPhase, w.entities[1].AttackCountdown, w.entities[1].AlwaysHits = AttackCharging, 1, true
		Step(w, nil)
		e := spAt(t, w, 1)
		if e.Alive() || e.Decay != DecayNone || e.Defence != 40 || !e.HasAttackTarget || !counted(&e) {
			t.Fatalf("second %v: before its own step the body has stage %d, defence %d, order %v", second, e.Decay, e.Defence, e.HasAttackTarget)
		}
		if c := cloneWorld(t, w); c.Hash() != w.Hash() {
			t.Fatalf("second %v: the body without its mark loads as another World", second)
		}
		Step(w, nil)
		if e = spAt(t, w, 1); e.Decay != DecayFallen || e.Dwell != 4 || e.Defence != 20 || e.HasAttackTarget {
			t.Fatalf("second %v: after its own step stage %d, dwell %d, defence %d, order %v", second, e.Decay, e.Dwell, e.Defence, e.HasAttackTarget)
		}
	}
}

// A felled unit keeps the order it held until its own next step, and a body
// its scroll: the World between the two steps saves and loads, and the loaded
// one goes on as the other (AI-1658, R2-ENGINE-6233).
func TestAFelledUnitSavesWithTheOrderItHeld(t *testing.T) {
	uses := func(w *World) int { return len(w.structureUses) }
	books := func(w *World) int { return len(w.bookCasts) }
	scrolls := func(w *World) int { return len(w.scrollCasts) }
	for _, c := range []struct {
		name  string
		world func() *World
		order Command
		held  func(w *World) int
	}{
		{"well", func() *World {
			w := structureUseWorld(t, 15)
			w.structures[0].Col = 13
			return w
		}, UseStructure(0, 0), uses},
		{"spell", func() *World { return scrollApproachWorld(t, 3, false, false) }, spCast(1, 2, 1), books},
		{"scroll", func() *World { return scrollApproachWorld(t, 12, true, false) }, UseScroll(1, 0, 2), scrolls},
	} {
		for _, second := range []bool{false, true} {
			for _, byAnother := range []bool{true, false} {
				w := c.world()
				if second {
					asSecondGame(t, w)
				}
				stepRead(w, []Command{c.order})
				if c.held(w) != 1 {
					t.Fatalf("%s, second %v: the unit holds %d orders", c.name, second, c.held(w))
				}
				w.walk.waits = byAnother
				w.entities[0].loseHealth(int64(w.entities[0].HP) + 2)
				w.clearFelled(0)
				w.walk = unitWalk{}
				if w.entities[0].HealthOnly() != byAnother || byAnother && c.held(w) != 1 {
					t.Fatalf("%s, second %v, by another %v: the felled unit holds %d orders", c.name, second, byAnother, c.held(w))
				}
				loaded := cloneWorld(t, w)
				loaded.CopyCarriedInputs(w)
				for n := range 3 {
					Step(w, nil)
					Step(loaded, nil)
					if w.Hash() != loaded.Hash() {
						t.Fatalf("%s, second %v, by another %v: the loaded World parts at step %d", c.name, second, byAnother, n)
					}
				}
				if w.entities[0].Decay != DecayFallen || c.held(w) != 0 {
					t.Fatalf("%s, second %v, by another %v: stage %d, orders %d after its own step", c.name, second, byAnother, w.entities[0].Decay, c.held(w))
				}
			}
		}
	}
}

// A machine that runs a fight and one that loads it at each point of interest
// hold the same World at every step: a blow fells unit 3, its body is torn
// down and paid for, and the last unit of the list raises it.
func TestMachinesAgreeThroughADeathAndARaise(t *testing.T) {
	for _, second := range []bool{false, true} {
		striker, victim := engFighterOne(2, 7, 12, 13), engFighterOne(3, 3, 12, 12)
		striker.DamageBase, striker.AttackRelax = 17, 100 // one blow, past -10 and short of the third stage
		victim.HP, victim.DyingTime, victim.XPValue = 5, 3, 100
		var w *World
		spell := SpellID(25)
		if second {
			spell = 22
			w = animateWorld(t, striker, victim)
		} else {
			caster := effectMage(1, 14, 14, 1<<25)
			caster.Owner = 7
			w = hlGhostWorld(t, 30, []SpellRule{csRule()}, hlGhostTemplate(), caster, striker, victim)
		}
		w.actorTraversal = []EntityID{2, 3, 1}
		load := func() *World {
			c := cloneWorld(t, w)
			c.CopyCarriedInputs(w)
			return c
		}
		other := load()
		torn, raised, loaded := -1, -1, false
		for s := range 200 {
			var cmds []Command
			switch {
			case s == 0:
				cmds = []Command{Attack(2, 3), Attack(3, 2)}
			case torn >= 0 && s == torn+1 && second:
				cmds = []Command{Cast(1, 3, spell)}
			case torn >= 0 && s == torn+1:
				cmds = []Command{CastAt(1, spell, CellPoint{X: 12, Y: 12})}
			}
			Step(w, cmds)
			Step(other, cmds)
			if w.Hash() != other.Hash() {
				t.Fatalf("second %v: the machines part at step %d", second, s)
			}
			if i := indexOfEntity(w.entities, 3); torn < 0 && i >= 0 && w.entities[i].CorpseDecayed {
				torn, other = s, load()
			}
			if last := w.entities[len(w.entities)-1]; raised < 0 && last.Class > 60 {
				raised = s
			}
			held := func(e Entity) bool { return e.PendingOrder.Kind != PendingNone }
			if raised >= 0 && !loaded && !slices.ContainsFunc(w.entities, held) {
				loaded, other = true, load()
			}
		}
		if torn < 0 || raised <= torn || !loaded {
			t.Fatalf("second %v: torn down at %d, raised at %d, loaded %v", second, torn, raised, loaded)
		}
	}
}
