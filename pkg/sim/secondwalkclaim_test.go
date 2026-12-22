package sim

import "testing"

// A second-game World holds no Mover but the walk's claim: it writes the claim
// alone into a Mover, a LOAD that drops the imported motion takes it from
// there, and the byte form carries it (R2-ENGINE-1962, R2-ENGINE-5463).
func TestASecondGameWalkClaimCrossesTheMoverAndTheForm(t *testing.T) {
	want := walkClaim{Target: 0x1412, Claim: 0x0a0b, Arrived: true}
	w := gmWorld(t, true, gmUnit(1, 11, 10), gmUnit(2, 20, 20))
	w.setWalkClaim(1, want)
	m := SavedActorMotion{Entity: 1}
	if w.ApplyMover(1, &m.Mover) {
		t.Fatal("a claim alone was reported as a built Mover")
	}
	if got := readWalkClaim(&m.Mover); got != want || m.Mover[5] != 0 {
		t.Fatalf("the Mover holds %+v and mask %#x, want %+v alone", got, m.Mover[5], want)
	}
	loaded := gmWorld(t, true, gmUnit(1, 11, 10), gmUnit(2, 20, 20))
	loaded.adoptMovers(&savedActorMotionState{Motions: []SavedActorMotion{m, {Entity: 2}}})
	form := mustUnmarshal(t, mustMarshal(t, w))
	for name, got := range map[string]*World{"LOAD": loaded, "form": form} {
		if got.walkClaimOf(1) != want || got.walkClaimOf(2) != (walkClaim{}) || got.Hash() != w.Hash() {
			t.Errorf("%s: claims %+v and %+v, want %+v and none", name, got.walkClaimOf(1), got.walkClaimOf(2), want)
		}
	}
}
