package sim

import "testing"

// The local detour runs d + max(d/4, DynamicScanAhead) layers for a one-cell
// unit and d + DynamicScanAhead for a larger one (MOVE-TERM-003,
// R2-ENGINE-2879), in both games.
func TestNearSearchBudgetOfALargeUnit(t *testing.T) {
	small := withdrawalFighter(1, 2, 20, 20, 100)
	large := withdrawalFighter(2, 2, 30, 30, 100)
	large.TokenSize = 2
	for _, second := range []bool{false, true} {
		w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}), small, large)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		if got := w.nearBudgetRule(0); got != scaledBudget {
			t.Fatalf("second=%t: one-cell rule %d", second, got)
		}
		if got := w.nearBudgetRule(1); got != nearLargeBudget {
			t.Fatalf("second=%t: large rule %d, want %d", second, got, nearLargeBudget)
		}
	}
	p := PathFinding{StaticScanAhead: 5, DynamicScanAhead: 0}
	start, target := cell{x: 10, y: 10}, cell{x: 18, y: 12}
	if got := p.generationBudget(start, target, scaledBudget, true); got != 10 {
		t.Fatalf("scaled budget %d, want 8 + max(2, 0)", got)
	}
	if got := p.generationBudget(start, target, nearLargeBudget, true); got != 8 {
		t.Fatalf("large near budget %d, want 8 + 0", got)
	}
	p.DynamicScanAhead = 3
	if got := p.generationBudget(start, target, nearLargeBudget, true); got != 11 {
		t.Fatalf("large near budget %d, want 8 + 3", got)
	}
}
