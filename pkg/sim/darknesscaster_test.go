package sim

import "testing"

// A caster inside its own Darkness is a victim of the cloud, and the hit hook
// writes the attacker cell with no compare: the caster remembers its own cell
// with a fresh count, replacing an earlier attacker's cell (AI-984,
// R2-ENGINE-2190). That cell adds no candidate to its own scan: the caster is
// not hostile to itself.
func TestACasterInsideItsOwnDarknessRemembersItsOwnCell(t *testing.T) {
	w, rule := darknessWorld(t, 2, 2)
	w.entities[0].Owner = 2
	// The map loader forces an owner's diagonal to locked (AI-DIPLO-005).
	w.relations = engRel(t, [3]uint32{2, 2, 2})
	w.setAttackNotice(0, attackNotice{Cell: 7 | 7<<8, Scans: 9})
	if !w.landArea(rule, 0, 1, true, 2, 2, 2, 2, nil) {
		t.Fatal("fixture: the Darkness cloud did not land")
	}
	for k := 0; k < 64 && w.attackNoticeAt(0).Cell == 7|7<<8; k++ {
		Step(w, nil)
	}
	if n := w.attackNoticeAt(0); n.Cell != 2|2<<8 || n.Scans != 0 {
		t.Fatalf("the caster remembers cell %#x, want its own (2,2)", n.Cell)
	}
	if live, _ := w.actorCandidates(0); len(live) != 0 {
		t.Errorf("the caster's own cell added candidates %v", live)
	}
}
