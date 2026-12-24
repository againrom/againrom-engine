package sim

import "testing"

// TestADialogueIsAnsweredByThePlayerWhoseUnitRaisedIt sends the replies of both
// players in one turn, player 1's first. Player 2 answers what his unit raised,
// the first reply counts where no unit did, and player 1 answers once player 2
// has left.
func TestADialogueIsAnsweredByThePlayerWhoseUnitRaisedIt(t *testing.T) {
	const event, other, interactive = 5000, uint32(2), 1 // interactive is a message's second parameter
	for _, c := range []struct {
		name  string
		left  int32 // the check the trigger tests against 1
		leave bool
		who   uint32
		taken uint32
	}{
		{"his unit", 1, false, other, other},
		{"no unit", 0, false, 0, SelfSlot},
		{"he left", 1, true, 0, SelfSlot},
	} {
		s, err := NewExtendedScript(ScriptROM1, 150, []ScriptCheck{
			constCheck(0, 1),
			{Op: ScriptCheckAlive, Register: 1, Unit: 2, HasUnit: true},
		}, []ScriptInstant{
			{Op: ScriptInstantMessage, Args: [scriptParams]int32{event, interactive}},
		}, []ScriptTrigger{
			{Instants: acts(), Once: true, Latch: 0, Actions: []int32{0}, Conditions: []ScriptPair{pair(c.left, 0, ScriptCmpEQ)}},
		})
		if err != nil {
			t.Fatal(err)
		}
		w := scriptWorld(t, s, []Entity{
			{ID: 1, X: 10, Y: 10, HP: 50, MaxHP: 50, Owner: SelfSlot},
			{ID: 2, X: 20, Y: 20, HP: 50, MaxHP: 50, Owner: other},
		})
		w.humanSlots[other] = humanSlotSeated
		w.SetNetworkSession(true)
		scriptTicks(w, 16, nil)
		if c.leave {
			w.markLeave(other)
			scriptTicks(w, 48, nil)
		}
		rows := w.RaisedDialogues()
		if len(rows) != 1 || rows[0].Event != event || rows[0].Who != c.who || rows[0].Taken != 0 {
			t.Fatalf("%s: raised %+v, want one of player %d", c.name, rows, c.who)
		}
		d := rows[0]
		Step(w, []Command{
			AnswerDialogue(SelfSlot, d), OfAnswer(SetVariable(120, 1), SelfSlot, d),
			AnswerDialogue(other, d), OfAnswer(SetVariable(121, 1), other, d),
		})
		first, second := w.ScriptRegister(120), w.ScriptRegister(121)
		if now, _ := w.RaisedDialogue(d.Event, d.Raised); now.Taken != c.taken || first+second != 1 || (first == 1) != (c.taken == SelfSlot) {
			t.Errorf("%s: taken by %d, the replies set %d and %d, want player %d alone", c.name, now.Taken, first, second, c.taken)
		}
	}
}
