package scriptprofile

import "testing"

// An action with no dispatch cell runs no body; one above the compiler
// parameter's number is dropped (R2-ENGINE-2657, R2-ENGINE-2503).
func TestActionOutcomeOfAnOperationNoRowDecodes(t *testing.T) {
	second, first := VocabularyOf(OpsSecond), VocabularyOf(OpsFirst)
	for _, c := range []struct {
		op   uint32
		want ActionOutcome
	}{
		{0, ActionNoBody}, {37, ActionNoBody}, {40, ActionNoBody}, {65537, ActionNoBody}, {0xffffffff, ActionNoBody},
		{1, ActionUnread}, {39, ActionUnread}, {36, ActionUnread},
		{0x10003, ActionDropped}, {0x7fffffff, ActionDropped},
	} {
		if got := second.ActionOutcomeOf(c.op); got != c.want {
			t.Errorf("second game, operation %#x: outcome %d, want %d", c.op, got, c.want)
		}
	}
	if got := first.ActionOutcomeOf(0); got != ActionUnread {
		t.Errorf("first game, operation 0: outcome %d, want unread", got)
	}
}

// Actions 7, 14 and 15 are read and offer a ready row; action 11 stays unread
// (R2-ENGINE-2657).
func TestSecondActionsSevenFourteenFifteenAreRead(t *testing.T) {
	for id, unread := range map[uint32]bool{7: false, 11: true, 14: false, 15: false, 65538: false} {
		row, ok := OpRow(OpsSecond, false, id)
		if !ok || row.EffectUnread != unread {
			t.Errorf("action %d: found %v, effect unread %v, want %v", id, ok, row.EffectUnread, unread)
		}
	}
	for _, id := range []uint32{7, 14, 15} {
		row, _ := OpRow(OpsSecond, false, id)
		if len(row.ReadyPresets()) == 0 {
			t.Errorf("action %d offers no ready row", id)
		}
	}
	if row, _ := OpRow(OpsSecond, false, 11); len(row.ReadyPresets()) != 0 {
		t.Error("action 11 offers a ready row while its effect is unread")
	}
}
