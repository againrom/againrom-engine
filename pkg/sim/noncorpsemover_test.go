package sim

import "testing"

// A torn-down flyer stays among the dead with a finished body (UNIT-650).
func TestTornDownMoverRowIsAFinishedBody(t *testing.T) {
	body := spEnt(3, 10, 11)
	body.Domain, body.HP, body.Decay = DomainAir, noCorpseHP, DecayFallen
	w := spWorld(t, 9, nil, body, spEnt(8, 1, 1))
	Step(w, nil)
	if _, exists := w.Entity(3); exists {
		t.Fatal("fixture did not remove its body")
	}
	if rows := w.CurrentTerminalActors(); len(rows) != 1 || rows[0].Stage != consumedCorpseStage || rows[0].HP != controlSpiritCorpseHP {
		t.Fatal("departed row", rows)
	}
	if bodies := w.DeadBodies(); len(bodies) != 1 || bodies[0].Body == nil {
		t.Fatal("departed body", bodies)
	}
}

func TestLeavesNoBodyOnlyForTheTeardownPin(t *testing.T) {
	for _, tc := range []struct {
		row  CurrentTerminalActor
		want bool
	}{
		{CurrentTerminalActor{HP: -1001, Stage: 1}, true},
		{CurrentTerminalActor{HP: -1000, Stage: 1}, true},
		{CurrentTerminalActor{HP: decayGoneHP - 1, Stage: uint8(decayLast)}, false},
		{CurrentTerminalActor{HP: -30, Stage: uint8(DecayBones)}, false},
		{CurrentTerminalActor{HP: -30, Stage: 1}, false},
	} {
		if tc.row.LeavesNoBody() != tc.want {
			t.Fatal(tc.row, tc.want)
		}
	}
}
