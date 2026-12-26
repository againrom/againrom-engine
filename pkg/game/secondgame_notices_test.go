package game

import (
	"reflect"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestSecondGameFailureShowsAuthoredReasonBeforeVictory(t *testing.T) {
	w := secondGameScriptWorld(t,
		[]sim.ScriptInstant{{Op: 4}, {Op: 5, Args: [10]int32{2}}},
		[]sim.ScriptTrigger{missionTrigger(3, 1, true, 0, 1)})
	src := missionSource{"main/text/mission7.txt": []byte("#failure2\r\nKeep him alive.\r\n#failure4\r\nOther failure.")}
	mw, v := missionDriverFor(t, w, nil, src)
	mw.mission.table = readUnder(base.GameROM2, &mapload.Table{})
	mw.mission.failureText = secondGameFailureText(src, TextCode{}, 7)
	missionSteps(mw, 1)
	if body, kind, shown := v.NoticeState(); !shown || kind != ui.NoticeFailure || body != "Keep him alive.\r\n" {
		t.Fatalf("failure reason = %q/%v/%v", body, kind, shown)
	}
	if w.Outcome() != sim.OutcomeLost {
		t.Fatal("positive failure reason lost precedence over victory")
	}
}

func TestSecondGameProductionAudienceUsesCollectionPresence(t *testing.T) {
	w, err := sim.NewWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, make([]byte, 64),
		[]sim.Entity{{ID: 0, Owner: 2, X: 2, Y: 2, HP: 100, MaxHP: 100}})
	if err != nil {
		t.Fatal(err)
	}
	mw := &mapWorld{world: w, mission: &missionNotices{
		table: readUnder(base.GameROM2, &mapload.Table{}), npcKeys: map[sim.EntityID]uint16{0: 7},
	}}
	payload := []byte("<part=1 npcalive=7 npc=42>\r\nretained\r\n<part=1 npcdead=7 npc=42>\r\nabsent")
	sim.Step(w, []sim.Command{sim.Kill(0)})
	if actor, ok := w.Entity(0); !ok || actor.HP > 0 {
		t.Fatal("control entity was not retained dead")
	}
	for _, present := range []bool{true, false} {
		if !present {
			mw.mission.npcKeys = nil
		}
		got, ok := dialoguePart(payload, 1, mw.eventAudience(1))
		want := "retained"
		if !present {
			want = "absent"
		}
		if !ok || got != want {
			t.Fatalf("collection presence %v selected %q/%v, want %q", present, got, ok, want)
		}
	}
}

func TestSecondGameObjectivesReadLiveFlagsWithoutAcknowledging(t *testing.T) {
	w := secondGameScriptWorld(t,
		[]sim.ScriptInstant{{Op: 35, Args: [10]int32{752, 3}}, {Op: 35, Args: [10]int32{753, 5}}},
		[]sim.ScriptTrigger{missionTrigger(3, 1, true, 0, 1)})
	mw := &mapWorld{world: w, mission: &missionNotices{
		table: readUnder(base.GameROM2, &mapload.Table{}), objectiveLabels: []string{"first", "second", "hidden"},
	}}
	for i := 0; i < 48; i++ {
		sim.Step(w, nil)
	}
	got := gameMenuContext(mw, true, "briefing").Objectives
	if want := []ui.QuestObjective{{Text: "first", Mark: 1}, {Text: "second", Mark: 2}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("objectives = %v, want %v", got, want)
	}
	for index, want := range map[int32]int32{752: 3, 753: 5, 754: 0} {
		if value, ok := w.ROM2ScenarioValue(index); !ok || value != want {
			t.Fatalf("opening objectives wrote scenario[%d]: %d %v", index, value, ok)
		}
	}
}

func TestSecondGameMessagesKeepActionOrderBeforeVictory(t *testing.T) {
	w := secondGameScriptWorld(t,
		[]sim.ScriptInstant{{Op: 2, Args: [10]int32{4}}, {Op: 2, Args: [10]int32{3}}, {Op: 4}},
		[]sim.ScriptTrigger{missionTrigger(3, 1, true, 0, 1, 2)})
	// Reverse announcement metadata cannot reorder actual script execution.
	mw, v := missionDriverFor(t, w, []mapload.ScriptRaise{{Latch: 3, Event: 3}, {Latch: 3, Event: 4}},
		missionSource{"main/text/mission7.txt": []byte("#event3\r\n<part=1>\r\nthree\r\n#event4\r\n<part=1>\r\nfour\r\n")})
	mw.mission.table = readUnder(base.GameROM2, &mapload.Table{})
	missionSteps(mw, 1)
	assert := func(want string, kind ui.NoticeKind) {
		t.Helper()
		got, gotKind, shown := v.NoticeState()
		if !shown || gotKind != kind || want != "" && got != want {
			t.Fatalf("notice = %q/%v/%v, want %q/%v", got, gotKind, shown, want, kind)
		}
	}
	assert("four\r\n", ui.NoticeDialogue)
	mw.advanceNotice()
	assert("three\r\n", ui.NoticeDialogue)
	mw.advanceNotice()
	assert("", ui.NoticeSuccess)
	if w.Outcome() != sim.OutcomeWon {
		t.Fatal("dialogue delivery lost the victory trigger")
	}
	mw.advanceNotice(ui.NoticeContinue)
	missionSteps(mw, 3)
	if _, _, shown := v.NoticeState(); shown {
		t.Fatal("one-shot messages or victory reopened after dismissal")
	}
}

func TestReservedLossAfterContinueReplacesVictory(t *testing.T) {
	for _, game := range []base.Game{base.GameROM1, base.GameROM2} {
		build := missionWorld
		if game == base.GameROM2 {
			build = secondGameScriptWorld
		}
		w := build(t, []sim.ScriptInstant{
			{Op: sim.ScriptInstantWin},
			{Op: sim.ScriptInstantMessage, Args: [10]int32{ReservedMessageNumber}},
		}, []sim.ScriptTrigger{missionTrigger(3, 1, true, 0), missionTrigger(4, 2, true, 1)})
		mw, v := missionDriverFor(t, w, []mapload.ScriptRaise{{Latch: 4, Event: ReservedMessageNumber}}, missionSource{})
		mw.mission.table = readUnder(game, &mapload.Table{})
		missionSteps(mw, 2)
		mw.advanceNotice(ui.NoticeContinue)
		if !mw.mission.delayedVictory {
			t.Fatalf("%v: no victory to continue", game)
		}
		mw.pending = append(mw.pending, sim.SetVariable(missionVar, 1))
		missionSteps(mw, 2)
		if _, kind, open := v.NoticeState(); !open || kind != ui.NoticeFailure || mw.mission.delayedVictory {
			t.Fatalf("%v: notice %v, open %v, delayed victory %v", game, kind, open, mw.mission.delayedVictory)
		}
	}
}

func TestVictoryWaitsForTheLastDialogueReward(t *testing.T) {
	const offer = `[[node]]
id = 1
en = "Your reward."
[[reply]]
en = "Accept."
once = true
mark = 140
do = [12]
`
	for _, tc := range []struct {
		game    base.Game
		dialect sim.ScriptDialect
	}{{base.GameROM1, sim.ScriptROM1}, {base.GameROM2, sim.ScriptROM2}} {
		event := mapload.InteractiveEvent(0)
		s, err := sim.NewExtendedScript(tc.dialect, 150, nil, []sim.ScriptInstant{
			{Op: sim.ScriptInstantMessage, Args: [10]int32{event, 1}},
			{Op: sim.ScriptInstantWin},
			{Op: sim.ScriptInstantGiveMoney, HasPlayer: true, Player: 1, Args: [10]int32{100}},
		}, []sim.ScriptTrigger{{Once: true, Instants: [4]int32{-1, -1, -1, -1}, Actions: []int32{0, 1}}})
		if err != nil {
			t.Fatal(err)
		}
		w, err := sim.NewScriptedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH},
			sim.ModeCanonical, make([]byte, worldFixtureW*worldFixtureH), nil, s)
		if err != nil {
			t.Fatal(err)
		}
		mw, v := missionDriverFor(t, w, []mapload.ScriptRaise{{Latch: 0, Event: event}},
			missionSource{dialogueFilePath(7, "elder"): []byte(offer)})
		mw.mission.table = readUnder(tc.game, &mapload.Table{})
		mw.mission.state.Dialogues = []string{"elder"}
		mw.mission.state.ActionOf = map[uint32]int32{12: 2}
		mw.advanceTicks(16, nil)
		if text, _, open := v.NoticeState(); !open || text != "Your reward." || w.Outcome() != sim.OutcomeWon {
			t.Fatalf("%v: expected a win behind the dialogue, got %q and %v", tc.game, text, w.Outcome())
		}
		gold := w.Balance(1)
		mw.advanceNotice(ui.NoticeAdvance)
		if v.NoticeOpen() || len(mw.pending) == 0 {
			t.Fatalf("%v: the reply needs a running map before victory", tc.game)
		}
		mw.tick()
		if _, kind, open := v.NoticeState(); !open || kind != ui.NoticeSuccess || w.Balance(1) != gold+100 || w.ScriptRegister(140) != 1 {
			t.Fatalf("%v: notice %v/%v, reward %d, mark %d", tc.game, kind, open, w.Balance(1)-gold, w.ScriptRegister(140))
		}
	}
}

func TestDialogueReplyReportsItsRewardObjectiveAndNextDialogue(t *testing.T) {
	const offer = `[[node]]
id = 1
en = "Your reward."
[[reply]]
en = "Accept."
once = true
mark = 140
do = [12, 13, 14]
next = 2
[[node]]
id = 2
en = "Anything else?"
[[reply]]
en = "Collect again."
once = true
mark = 140
do = [12]
[[reply]]
en = "Leave."
`
	for _, tc := range []struct {
		game    base.Game
		dialect sim.ScriptDialect
	}{{base.GameROM1, sim.ScriptROM1}, {base.GameROM2, sim.ScriptROM2}} {
		first, event := mapload.InteractiveEvent(0), mapload.InteractiveEvent(1)
		s, err := sim.NewExtendedScript(tc.dialect, 150, nil, []sim.ScriptInstant{
			{Op: sim.ScriptInstantGiveMoney, HasPlayer: true, Player: 1, Args: [10]int32{100}},
			{Op: sim.ScriptInstantObjective, Args: [10]int32{0, 2}},
			{Op: sim.ScriptInstantMessage, Args: [10]int32{event, 1}},
			{Op: sim.ScriptInstantMessage, Args: [10]int32{first, 1}},
		}, []sim.ScriptTrigger{{Once: true, Instants: [4]int32{-1, -1, -1, -1}, Actions: []int32{3}}})
		if err != nil {
			t.Fatal(err)
		}
		w, err := sim.NewScriptedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, make([]byte, worldFixtureW*worldFixtureH), nil, s)
		if err != nil {
			t.Fatal(err)
		}
		mw, v := missionDriverFor(t, w, []mapload.ScriptRaise{{Latch: 0, Event: first}}, missionSource{
			dialogueFilePath(7, "elder"): []byte(offer),
			dialogueFilePath(7, "guard"): []byte("[[node]]\nid = 1\nen = \"Go ahead.\"\n"),
		})
		mw.mission.table = readUnder(tc.game, &mapload.Table{})
		mw.mission.state.Dialogues = []string{"elder", "guard"}
		mw.mission.state.ActionOf = map[uint32]int32{12: 0, 13: 1, 14: 2}
		missionSteps(mw, 1)
		if text, _, open := v.NoticeState(); !open || text != "Your reward." || len(mw.mission.pendingMessages) != 0 {
			t.Fatalf("%v: first dialogue %q, pending %v", tc.game, text, mw.mission.pendingMessages)
		}
		mw.advanceNotice(ui.NoticeAdvance)
		if d := mw.mission.dialogue; d == nil || len(d.rows) != 1 || d.rows[0].text != "Leave." {
			t.Fatalf("%v: the next page must hide the reply sharing the pending mark", tc.game)
		}
		mw.advanceNotice(ui.NoticeAdvance)
		var report sim.Report
		mw.tickStep(nil, true, func(r sim.Report) { report = r })
		if len(report.PurseCredits) != 1 || !reflect.DeepEqual(report.ScriptMessages, []int32{sim.ObjectiveEventDone, event}) {
			t.Fatalf("%v: credits %v, events %v", tc.game, report.PurseCredits, report.ScriptMessages)
		}
		if text, kind, open := v.NoticeState(); !open || kind != ui.NoticeDialogue || text != "Go ahead." {
			t.Fatalf("%v: next dialogue %q, kind %v, open %v", tc.game, text, kind, open)
		}
	}
}

func secondGameScriptWorld(t *testing.T, instants []sim.ScriptInstant, triggers []sim.ScriptTrigger) *sim.World {
	t.Helper()
	s, err := sim.NewROM2Script(missionChecks(), instants, triggers)
	if err != nil {
		t.Fatal(err)
	}
	w, err := sim.NewScriptedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH},
		sim.ModeCanonical, make([]byte, worldFixtureW*worldFixtureH), nil, s)
	if err != nil {
		t.Fatal(err)
	}
	return w
}
