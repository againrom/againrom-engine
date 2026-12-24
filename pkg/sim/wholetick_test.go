package sim

import "testing"

// wholeTickWorld is a second-game World of four wounded actors whose runtime
// ids are 5 to 8.
func wholeTickWorld(t *testing.T) *World {
	t.Helper()
	var ents []Entity
	for k := int32(0); k < 4; k++ {
		e := Entity{ID: EntityID(k + 1), X: 1 + 2*k, Y: 1, HP: 10, MaxHP: 50, HealthRegenPeriod: 25}
		e.SourceBinding.RuntimeID = uint32(5 + k)
		ents = append(ents, e)
	}
	w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{},
		ents, secondGameScript(t, nil, nil, nil), Relations{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// R2-ENGINE-778, R2-ENGINE-3645, R2-ENGINE-1205: a second-game World starts
// its whole-tick counter at 0 and adds 1 when its tick becomes 15 mod 16. A
// counter a LOAD gave it is kept across the byte form and the clock restore,
// and the health pass and Guard B's group clock read it.
func TestSecondGameWholeTickCounterIsHeldAndKept(t *testing.T) {
	w := wholeTickWorld(t)
	for w.Tick() < 40 {
		Step(w, nil)
		if want := DerivedFullTick(uint32(w.Tick())); w.fullTick != want {
			t.Fatalf("tick %d: whole-tick counter %d, want %d", w.Tick(), w.fullTick, want)
		}
	}
	w.fullTick = 9
	var back World
	if err := back.UnmarshalBinary(mustWorldBytes(t, w)); err != nil {
		t.Fatal(err)
	}
	if err := back.RestoreCurrentClock(0, false); err != nil {
		t.Fatal(err)
	}
	if back.fullTick != 9 || back.groupClock() != 9 {
		t.Fatalf("kept counter %d, group clock %d, want 9", back.fullTick, back.groupClock())
	}
	before := map[EntityID]int32{}
	for _, e := range w.Entities() {
		before[e.ID] = e.HP
	}
	for w.Tick() < 47 {
		Step(w, nil)
	}
	for _, e := range w.Entities() {
		// Counter 9 at the pass of tick 44: runtime id 5 (actor 1) heals.
		if moved := e.HP != before[e.ID]; moved != (e.ID == 1) {
			t.Errorf("actor %d healed %v at counter 9", e.ID, moved)
		}
	}
	if w.fullTick != 10 {
		t.Fatalf("counter %d after tick 47, want 10", w.fullTick)
	}
}

// A recovery byte of 0 lasts 256 steps (HERO-196, R2-ENGINE-3040,
// R2-ENGINE-3273). The World holds the wait whole, its byte form keeps it in
// both games, and a blow's relax of 256 is a count the attack check admits.
func TestRecoveryByteZeroLasts256Steps(t *testing.T) {
	first := mustWorld(t, 1, Bounds{Width: 4, Height: 4}, []Entity{effectMage(1, 1, 1, 0), effectMage(2, 2, 2, 0)})
	for _, w := range []*World{wholeTickWorld(t), first} {
		recoveryByteZero(t, w)
	}
}

func recoveryByteZero(t *testing.T, w *World) {
	t.Helper()
	if got := RecoverySteps(0); got != 256 {
		t.Fatalf("byte 0 lasts %d steps, want 256", got)
	}
	w.entities[1].CastWait = 256
	var back World
	if err := back.UnmarshalBinary(mustWorldBytes(t, w)); err != nil {
		t.Fatal(err)
	}
	if got := back.entities[1].CastWait; got != 256 {
		t.Fatalf("decoded wait %d, want 256", got)
	}
	for k := 1; k <= 256; k++ {
		back.eachUnit(back.ageCastRecovery)
		if got, want := back.entities[1].CastWait, uint16(256-k); got != want {
			t.Fatalf("step %d: wait %d, want %d", k, got, want)
		}
	}
	e := w.entities[0]
	e.HasAttackTarget, e.AttackTarget, e.AttackPhase, e.AttackCountdown = true, 2, AttackRelaxing, 256
	if err := attackFault(e); err != nil {
		t.Fatalf("relax of 256 refused: %v", err)
	}
}
