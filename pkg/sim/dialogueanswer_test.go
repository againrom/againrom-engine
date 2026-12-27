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
		lost  bool
		who   uint32
		taken uint32
	}{
		{"his unit", 1, false, false, other, other},
		{"no unit", 0, false, false, 0, SelfSlot},
		{"he left", 1, true, false, 0, SelfSlot},
		{"lost before", 1, false, true, 0, SelfSlot},
		{"lost after", 1, true, true, 0, SelfSlot},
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
		if c.lost && !c.leave {
			w.markLeave(other, LostLine)
		}
		scriptTicks(w, 16, nil)
		if c.lost && c.leave {
			w.markLeave(other, LostLine)
		} else if c.leave {
			w.markLeave(other, 0)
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

func TestDialogueKeepsTheOwnerMeasuredBeforeHandOver(t *testing.T) {
	for _, split := range []bool{false, true} {
		question := ScriptTrigger{Instants: acts(), Once: true, Latch: 1, Actions: []int32{0, 1}, Conditions: []ScriptPair{pair(1, 0, ScriptCmpEQ)}}
		triggers := []ScriptTrigger{question}
		if split {
			triggers[0].Latch, triggers[0].Actions = 0, []int32{0}
			question.Actions = []int32{1}
			triggers = append(triggers, question)
		}
		s, err := NewExtendedScript(ScriptROM1, 150, []ScriptCheck{
			constCheck(0, 1), {Op: ScriptCheckAlive, Register: 1, Unit: 1, HasUnit: true},
		}, []ScriptInstant{
			{Op: ScriptInstantGiveUnit, Unit: 1, HasUnit: true, Player: 2, HasPlayer: true},
			{Op: ScriptInstantMessage, Args: [scriptParams]int32{5000, 1}},
		}, triggers)
		if err != nil {
			t.Fatal(err)
		}
		w := scriptWorld(t, s, []Entity{
			{ID: 1, X: 10, Y: 10, HP: 50, MaxHP: 50, Owner: SelfSlot},
			{ID: 2, X: 20, Y: 20, HP: 50, MaxHP: 50, Owner: 2},
		})
		w.humanSlots[2] = humanSlotSeated
		w.SetNetworkSession(true)
		w.scriptPass(nil)
		rows := w.RaisedDialogues()
		if w.entities[0].Owner != 2 || len(rows) != 1 || rows[0].Who != SelfSlot {
			t.Fatalf("split %v: owner %d, raises %+v", split, w.entities[0].Owner, rows)
		}
	}
}

// A talk that goes on and every dialogue that still waits for its answer outlive
// any number raised after them: the later replies of the talk count, and of two
// opposite answers one. Dialogues whose talk is over go past the bound.
func TestATalkAndWaitingDialoguesOutliveNewerOnes(t *testing.T) {
	const talk, first, other = 5000, 6000, uint32(2)
	s, err := NewExtendedScript(ScriptROM1, 150, []ScriptCheck{constCheck(0, 1)}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := scriptWorld(t, s, []Entity{{ID: 1, X: 10, Y: 10, HP: 50, MaxHP: 50, Owner: SelfSlot}, {ID: 2, X: 20, Y: 20, HP: 50, MaxHP: 50, Owner: other}})
	w.humanSlots[other] = humanSlotSeated
	w.SetNetworkSession(true)
	raise := func(event int32) RaisedDialogue {
		t.Helper()
		w.raiseDialogue(event, other)
		d, ok := w.RaisedDialogue(event, uint32(w.tick))
		if !ok {
			t.Fatalf("dialogue %d is not kept", event)
		}
		return d
	}
	reply := func(player uint32, d RaisedDialogue, variable int32) []Command {
		return []Command{AnswerDialogue(player, d), OfAnswer(SetVariable(variable, 1), player, d)}
	}
	open := raise(talk)
	Step(w, reply(other, open, 120))
	var waiting []RaisedDialogue
	for i := range int32(maxRaisedDialogues + 1) {
		waiting = append(waiting, raise(first+i))
	}
	Step(w, reply(other, open, 121))
	if a, b := w.ScriptRegister(120), w.ScriptRegister(121); a != 1 || b != 1 {
		t.Errorf("the two replies of one talk set %d and %d, want both 1", a, b)
	}
	Step(w, append(reply(other, waiting[0], 122), reply(SelfSlot, waiting[0], 123)...))
	if a, b := w.ScriptRegister(122), w.ScriptRegister(123); a != 1 || b != 0 {
		t.Errorf("the opposite replies set %d and %d, want his whose unit raised the dialogue alone", a, b)
	}
	for _, d := range waiting[1:] {
		Step(w, []Command{AnswerDialogue(other, d)})
	}
	raise(talk)
	last := waiting[len(waiting)-1]
	if _, ok := w.RaisedDialogue(last.Event, last.Raised); !ok || len(w.RaisedDialogues()) != maxRaisedDialogues {
		t.Errorf("%d dialogues are kept, the last answered one %v; want %d with it", len(w.RaisedDialogues()), ok, maxRaisedDialogues)
	}
	if _, ok := w.RaisedDialogue(open.Event, open.Raised); ok {
		t.Error("the talk that is over is still kept")
	}
}
