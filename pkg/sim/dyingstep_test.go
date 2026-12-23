package sim

import "testing"

// TestADyingBodyIsTornDownOnThePassAfterItsDwellEnds holds a dying time of 8
// to eight passes after the pass of the death, the cell held through the last
// (MOVE-133, R2-ENGINE-3014).
func TestADyingBodyIsTornDownOnThePassAfterItsDwellEnds(t *testing.T) {
	t.Parallel()

	w := dcWorld(t, dcEnt(1, 1, 1, 8))
	Step(w, []Command{{Kind: KindDamage, Entity: 1, X: 120}})
	for range 7 {
		Step(w, nil)
	}
	if got := occEntity(t, w, 1); got.Dwell != 0 || got.CorpseDecayed || !got.Dying() {
		t.Fatalf("seven passes after the death: dwell %d, torn down %v, dying %v; want 0, false, true",
			got.Dwell, got.CorpseDecayed, got.Dying())
	}
	Step(w, nil)
	if got := occEntity(t, w, 1); !got.CorpseDecayed || got.Dying() {
		t.Fatalf("eight passes after the death: torn down %v, dying %v; want true, false",
			got.CorpseDecayed, got.Dying())
	}
}
