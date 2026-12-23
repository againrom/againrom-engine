package sim

import "testing"

// A second-game cell record of spell 26 casts Drain Life at the entering unit:
// only event 23 moves it there (R2-ENGINE-1778, R2-ENGINE-673).
func TestSecondGameCellRecordOfDrainLifeCasts(t *testing.T) {
	w := trapWorld(t, Entity{ID: 1, HP: 50, MaxHP: 50, X: 10, Y: 10, Domain: DomainGround})
	w.spells = []SpellRule{secondRow(SpellRule{ID: 26, School: 5, DamageMin: 4, DamageMax: 4, TargetsUnit: true})}
	w.writeCellTail(tailKey(10, 10), [cellTailLen]byte{26, 20, 0, 0, 0, 0})
	w.requestCellCast(0, 10, 10)
	landPendingCasts(w)
	if e, _ := w.Entity(1); e.HP >= 50 {
		t.Fatalf("health %d after the Drain Life record, want below 50", e.HP)
	}
}
