package sim

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func casterWorld(t *testing.T, defensive bool) *World {
	t.Helper()
	return casterWorldOf(t, defensive, &Script{dialect: ScriptROM2})
}

func casterWorldOf(t *testing.T, defensive bool, script *Script) *World {
	t.Helper()
	rel := Relations{}
	rel.turnHostile(2, 1)
	rel.turnHostile(1, 2)
	ents := []Entity{
		{ID: 1, Owner: 1, X: 10, Y: 10, TokenSize: 1, HP: 50, MaxHP: 50},
		{ID: 2, Owner: 2, X: 11, Y: 10, TokenSize: 1, HP: 50, MaxHP: 50},
		{ID: 3, Owner: 1, X: 60, Y: 60, TokenSize: 1, HP: 50, MaxHP: 50},
	}
	spells := []SpellRule{{ID: 2, Damaging: !defensive, Defensive: defensive}}
	w, err := NewStockedSpelledWorld(1, Bounds{Width: 80, Height: 80}, ModeCanonical, Terrain{}, ents, script, rel, nil, nil, spells)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func runBuildingCasters(w *World) {
	r := &stepRun{phase: scriptPassPhase}
	w.runStepPass(passBuildings, r)
	w.runStepPass(passBuildingCasts, r)
}

func oneCaster() BuildingCaster {
	return BuildingCaster{X: 10, Y: 10, Spell: 2, Power: 99, Reach: 3, Owner: 2, Cell: cellKey(5, 5)}
}

func TestBuildingCasterPicksHostileOfOwner(t *testing.T) {
	w := casterWorld(t, false)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	runBuildingCasters(w)
	casts := w.ScriptCasts()
	if len(casts) != 1 || casts[0].Target != 1 || !casts[0].AtUnit || casts[0].Spell != 2 || casts[0].Power != 99 || casts[0].FromX != 10 {
		t.Fatalf("casts = %+v, want one at unit 1", casts)
	}
}

func TestBuildingCasterDefensiveSpellPicksFriendly(t *testing.T) {
	w := casterWorld(t, true)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	runBuildingCasters(w)
	if casts := w.ScriptCasts(); len(casts) != 1 || casts[0].Target != 2 {
		t.Fatalf("casts = %+v, want one at the owner's own unit 2", casts)
	}
}

func TestBuildingCasterNoSurvivorOrNoSpellCastsNothing(t *testing.T) {
	w := casterWorld(t, false)
	far, unknown := oneCaster(), oneCaster()
	far.X, far.Y = 40, 40
	unknown.Spell = 28
	w.DeclareBuildingCasters([]BuildingCaster{far, unknown})
	before := w.RandomState()
	runBuildingCasters(w)
	if len(w.ScriptCasts()) != 0 || w.RandomState() != before {
		t.Fatalf("casts %v state %d, want none and no draw", w.ScriptCasts(), w.RandomState())
	}
}

func TestBuildingCasterRunsOnceOnTheTurnPhase(t *testing.T) {
	w := casterWorld(t, false)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	queued := 0
	for i := 0; i < scriptCycle; i++ {
		before := len(w.casts)
		if w.tick%scriptCycle == scriptPassPhase {
			runBuildingCasters(w)
		}
		queued += len(w.casts) - before
		w.tick++
	}
	if queued != 1 {
		t.Fatalf("queued %d casts in one cycle, want 1", queued)
	}
}

func TestBuildingCasterCostsNoMana(t *testing.T) {
	w := casterWorld(t, false)
	w.entities[0].Mana = 7
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	runBuildingCasters(w)
	if w.entities[0].Mana != 7 || w.entities[1].Mana != 0 {
		t.Fatalf("mana moved: %d, %d", w.entities[0].Mana, w.entities[1].Mana)
	}
}

func TestBuildingCasterRemovedOnDestroyingHitByCellWord(t *testing.T) {
	w := casterWorld(t, false)
	other := oneCaster()
	other.Cell = cellKey(6, 6)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster(), other})
	s := Structure{Col: 5, Row: 5, MaxHealth: 100, Field42: 40}
	w.removeBuildingCastersOn(&s, 39)
	if len(w.buildingCasters) != 2 {
		t.Fatalf("a hit below health removed casters: %v", w.buildingCasters)
	}
	w.removeBuildingCastersOn(&s, 40)
	if len(w.buildingCasters) != 1 || w.buildingCasters[0].Cell != cellKey(6, 6) {
		t.Fatalf("after a destroying hit: %v", w.buildingCasters)
	}
}

// The first game's pass over two records: candidates in world list order, a
// fallen unit among them, an invisible one not; one target draw per record,
// with no candidate too, and one facing draw per cast; power at most 100
// (AI-1578, AI-1579, AI-1580, MAGIC-862).
func TestBuildingCasterFirstGameDrawsAndCandidates(t *testing.T) {
	w := casterWorldOf(t, false, nil)
	w.entities[1].Owner, w.entities[2].Owner = 1, 1
	w.entities[1].HP, w.entities[1].Decay, w.entities[1].Dwell = -3, DecayFallen, 5
	w.entities[2].X, w.entities[2].Y = 13, 13
	w.actorTraversal = []EntityID{3, 1, 2}
	near, empty := oneCaster(), oneCaster()
	near.Power, near.Capped, empty.X = 200, true, 40
	list := []BuildingCaster{empty, near, near, near, near, near, near}
	w.DeclareBuildingCasters(list)
	check := func(name string, order ...EntityID) {
		t.Helper()
		w.casts = nil
		r := w.rng
		r.raw()
		var want []EntityID
		for range list[1:] {
			want = append(want, order[int(r.raw())*len(order)/0x8000])
			r.raw()
		}
		runBuildingCasters(w)
		var got []EntityID
		for _, c := range w.ScriptCasts() {
			if c.Power != 100 {
				t.Fatalf("%s: power %d, want 100", name, c.Power)
			}
			got = append(got, c.Target)
		}
		if !slices.Equal(got, want) || w.rng != r {
			t.Fatalf("%s: targets %v, want %v; the same draws %v", name, got, want, w.rng == r)
		}
	}
	check("three", 3, 1, 2)
	w.attached = []ActiveEffect{{Target: 1, Spell: 15}}
	check("one invisible", 3, 2)
	w.relations.Set(2, 1, 2)
	w.casts = nil
	runBuildingCasters(w)
	if got := w.ScriptCasts(); len(got) != 0 {
		t.Fatalf("an attack spell was cast at a side its owner is at peace with: %+v", got)
	}
}

// The first game's step queues the casts on the pass tick and lands them on the
// next; a hit that takes the last health ends the records, a hit of no damage
// on a building a script brought to zero does not (AI-1579, UNIT-616). A cast
// made before that hit still lands announced, over the World's form and a SAVE
// too, and a trap's equal cast never does.
func TestBuildingCasterFirstGameStepAndRelease(t *testing.T) {
	w := casterWorldOf(t, false, nil)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	for i := 0; i < 2*scriptCycle; i++ {
		phase, hp := w.tick%scriptCycle, w.entities[0].HP
		Step(w, nil)
		want := 0
		if phase == scriptPassPhase {
			want = 1
		}
		if got := len(w.ScriptCasts()); got != want || want == 1 && w.entities[0].HP != hp {
			t.Fatalf("after the step of phase %d: %d casts queued, want %d; health %d, was %d", phase, got, want, w.entities[0].HP, hp)
		}
	}
	for w.tick%scriptCycle != scriptPassPhase {
		Step(w, nil)
	}
	Step(w, nil)
	s := Structure{Col: 5, Row: 5, MaxHealth: 100}
	w.removeBuildingCastersOn(&s, 0)
	if len(w.buildingCasters) != 1 {
		t.Fatal("a hit of no damage released the casters of a building at zero health")
	}
	w.removeBuildingCastersOn(&s, 1)
	if len(w.buildingCasters) != 0 {
		t.Fatal("a hit that takes the last health left the casters")
	}
	trap := w.casts[0]
	trap.Announced = false
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var formed, saved World
	if err := errors.Join(formed.UnmarshalBinary(raw), saved.UnmarshalBinary(raw)); err != nil {
		t.Fatal(err)
	}
	saved.casts = nil
	if err := saved.RestoreActions(actionCopy(t, w.Actions()), nil); err != nil {
		t.Fatal(err)
	}
	hash := w.Hash()
	w.casts = append(w.casts, trap)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	if got := StepReported(w, nil).ScriptCasts; len(got) != 2 || !got[0].Building || got[1].Building {
		t.Fatalf("the building's cast and the trap's landed as %+v", got)
	}
	for name, x := range map[string]*World{"form": &formed, "saved": &saved} {
		if x.Hash() != hash {
			t.Fatalf("%s: the hash moved", name)
		}
		if got := StepReported(x, nil).ScriptCasts; len(got) != 1 || !got[0].Building {
			t.Fatalf("%s: the cast of a destroyed building landed as %+v", name, got)
		}
	}
	formed.casts = []scriptCast{trap}
	saved.casts = []scriptCast{trap}
	saved.casts[0].Announced = true
	if formed.Hash() == saved.Hash() {
		t.Fatal("the hash does not see an announced cast")
	}
}

func TestBuildingCasterSectionRoundTripAndLossControls(t *testing.T) {
	w := casterWorld(t, false)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	one, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(one); err != nil {
		t.Fatal(err)
	}
	if got := back.BuildingCasters(); len(got) != 1 || got[0] != oneCaster() {
		t.Fatalf("round trip = %+v", got)
	}
	changed := oneCaster()
	changed.Power = 1
	w.DeclareBuildingCasters([]BuildingCaster{changed})
	two, _ := w.MarshalBinary()
	if bytes.Equal(one, two) || w.Hash() == back.Hash() {
		t.Fatal("a changed caster did not change the byte form or the digest")
	}
	w.DeclareBuildingCasters(nil)
	none, _ := w.MarshalBinary()
	if bytes.Equal(one, none) {
		t.Fatal("a dropped list did not change the byte form")
	}
}

// The world step runs the pass on the turn phase and on no other: a cast is
// queued on the step of phase 6, once per cycle. The base does not compile
// this test.
func TestBuildingCasterStepQueuesOnTheTurnPhaseOnly(t *testing.T) {
	w := casterWorld(t, false)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	for i := 0; i < 2*scriptCycle; i++ {
		phase := w.tick % scriptCycle
		Step(w, nil)
		want := 0
		if phase == scriptPassPhase {
			want = 1
		}
		if got := len(w.ScriptCasts()); got != want {
			t.Fatalf("after the step of phase %d: %d casts queued, want %d", phase, got, want)
		}
	}
}

// A unit holding the effect whose bit the claim names is no survivor; another
// effect does not exclude it. The base does not compile this test.
func TestBuildingCasterSkipsTheExcludedEffect(t *testing.T) {
	w := casterWorld(t, false)
	w.DeclareBuildingCasters([]BuildingCaster{oneCaster()})
	w.spells = append(w.spells, secondRow(SpellRule{ID: 12}), secondRow(SpellRule{ID: 13}))
	w.attached = []ActiveEffect{{Target: 1, Spell: 13}}
	runBuildingCasters(w)
	if casts := w.ScriptCasts(); len(casts) != 1 || casts[0].Target != 1 {
		t.Fatalf("another effect changed the pick: %+v", casts)
	}
	w.casts = nil
	w.attached = []ActiveEffect{{Target: 1, Spell: 12}}
	runBuildingCasters(w)
	if casts := w.ScriptCasts(); len(casts) != 0 {
		t.Fatalf("the excluded effect was picked: %+v", casts)
	}
}

// casterStructureWorld is a second-game world with one structure on the cell
// word the caster's Cell names, and one caster on that word and one elsewhere.
func casterStructureWorld(t *testing.T, a Entity, s Structure) *World {
	t.Helper()
	w, err := NewStructuredWorld(0, Bounds{Width: 16, Height: 16}, ModeCanonical,
		Terrain{}, []Entity{a}, &Script{dialect: ScriptROM2}, Relations{}, nil, nil, nil, GhostTemplate{}, []Structure{s})
	if err != nil {
		t.Fatal(err)
	}
	on := oneCaster()
	on.Cell = cellKey(s.Col, s.Row)
	off := oneCaster()
	off.Cell = cellKey(s.Col+1, s.Row)
	w.DeclareBuildingCasters([]BuildingCaster{on, off})
	return w
}

// Both ways of hitting a structure remove the casters of its cell word on a
// value not below its health, and leave them below it. The base does not
// compile this test.
func TestBuildingCasterRemovedThroughBothHitPaths(t *testing.T) {
	spell := func(top int32) func(*World, Structure) {
		return func(w *World, s Structure) {
			w.applyStructureSpellAt(s.Col, s.Row, SpellRule{DamageMin: top, DamageMax: top + 1}, 0)
		}
	}
	blow := func(base uint8) func(*World, Structure) {
		return func(w *World, _ Structure) {
			w.entities[0].SecondaryDamage = SecondaryDamage{Base: base, Spread: 1}
			w.orderAttack(0, 0, AttackTargetStructure)
			w.resolveStructureBlow(0)
		}
	}
	for _, tc := range []struct {
		name string
		hit  func(*World, Structure)
		left int
	}{
		{"spell below health", spell(50), 2},
		{"spell at health", spell(150), 1},
		{"blow below health", blow(50), 2},
		{"blow at health", blow(200), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := structureCombatTarget()
			w := casterStructureWorld(t, structureCombatActor(), s)
			tc.hit(w, s)
			got := w.BuildingCasters()
			if len(got) != tc.left {
				t.Fatalf("%d casters left, want %d: %+v", len(got), tc.left, got)
			}
			if tc.left == 1 && got[0].Cell != cellKey(s.Col+1, s.Row) {
				t.Fatalf("the wrong caster left: %+v", got)
			}
		})
	}
}
