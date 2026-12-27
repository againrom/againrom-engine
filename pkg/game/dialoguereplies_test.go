package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// dialogueFixture is the one dialogue file the tests serve.
func dialogueFixture(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../mod/testdata/dialogue/elder.toml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// dialogueActions are the action node ids of the fixture: 12 sets variable 20,
// 13 pays the player a hundred gold, 14 sets variable 21.
func dialogueActions() []sim.ScriptInstant {
	return []sim.ScriptInstant{
		{Op: sim.ScriptInstantMessage, Args: [10]int32{4}},
		{Op: sim.ScriptInstantSetVariable, Args: [10]int32{20, 7}},
		{Op: sim.ScriptInstantGiveMoney, Args: [10]int32{100}, HasPlayer: true, Player: 1},
		{Op: sim.ScriptInstantSetVariable, Args: [10]int32{21, 9}},
	}
}

// interactiveMission opens the fixture driver on an interactive dialogue whose
// replies 3 and 4 test condition 3 against condition ref (4 holds, 5 fails).
func interactiveMission(t *testing.T, ref string) (*mapWorld, *ui.Viewer) {
	t.Helper()
	file := strings.ReplaceAll(dialogueFixture(t), "right = 5", "right = "+ref)
	file = strings.ReplaceAll(file, "mark = 140", "mark = 40")
	return interactiveMissionFile(t, file)
}

func interactiveMissionFile(t *testing.T, file string) (*mapWorld, *ui.Viewer) {
	t.Helper()
	w := missionWorld(t, dialogueActions(), []sim.ScriptTrigger{missionTrigger(3, 1, true, 0)})
	src := missionSource{dialogueFilePath(7, "elder"): []byte(file)}
	m := worldFixtureMap()
	v := worldFixtureViewer(t, m)
	v.SetFont(missionFont())
	mw := openMission(&Mission{
		Number: 7, Map: m, World: w,
		Raises:    []mapload.ScriptRaise{{Latch: 3, Event: mapload.InteractiveEvent(0)}},
		Dialogues: []string{"elder"},
		ActionOf:  map[uint32]int32{12: 1, 13: 2, 14: 3},
		CheckOf:   map[uint32]int32{3: 0, 4: 1, 5: 2},
	}, nil, nil, v, src, nil, nil)
	missionSteps(mw, 2)
	if _, _, open := v.NoticeState(); !open {
		t.Fatal("no dialogue opened")
	}
	return mw, v
}

func TestInteractiveDialogueShowsItsOfferedReplies(t *testing.T) {
	mw, v := interactiveMission(t, "4")
	if text, kind, _ := v.NoticeState(); kind != ui.NoticeDialogue || !strings.HasPrefix(text, "Strangers!") {
		t.Fatalf("the first node shows %q", text)
	}
	if v.NoticeReplyCount() != 4 || len(mw.mission.dialogue.rows) != 4 {
		t.Fatalf("rows %d, replies %d, want 4", v.NoticeReplyCount(), len(mw.mission.dialogue.rows))
	}
	mw.advanceNotice(ui.NoticeAdvance)
	if v.NoticeReplyCount() != 4 || len(mw.pending) != 0 {
		t.Fatalf("a plain advance moved the page: rows %d pending %v", v.NoticeReplyCount(), mw.pending)
	}
}

func TestFailingConditionHidesOrGreysTheReplyAsItsFieldSays(t *testing.T) {
	mw, v := interactiveMission(t, "5")
	if v.NoticeReplyCount() != 3 {
		t.Fatalf("rows %d, want 3: the hidden reply is left out and the disabled one stays", v.NoticeReplyCount())
	}
	if v.NoticeReplyOff(1) || v.NoticeReplyOff(2) || !v.NoticeReplyOff(3) {
		t.Errorf("greyed rows: %v %v %v, want only the third", v.NoticeReplyOff(1), v.NoticeReplyOff(2), v.NoticeReplyOff(3))
	}
	mw.advanceNotice(ui.NoticeReply3)
	if len(mw.pending) != 0 || v.NoticeReplyCount() != 3 {
		t.Errorf("a greyed reply was chosen: pending %v rows %d", mw.pending, v.NoticeReplyCount())
	}
}

func TestChoosingAReplyRunsItsOutcomeThroughTheCommand(t *testing.T) {
	mw, v := interactiveMission(t, "4")
	gold := mw.world.Purse(1)
	mw.advanceNotice(ui.NoticeReply3)
	if _, _, open := v.NoticeState(); open {
		t.Fatal("a reply with no next node left the dialogue open")
	}
	if len(mw.pending) != 2 || mw.pending[0].Kind != sim.KindReplyCondition || mw.pending[1] != sim.RunInstant(2) {
		t.Fatalf("pending %v, want the reply's condition and its one run-instant", mw.pending)
	}
	if mw.world.Purse(1) != gold {
		t.Fatal("the gold changed before the world stepped")
	}
	missionSteps(mw, 1)
	if got := mw.world.Purse(1); got != gold+100 {
		t.Errorf("gold %d, want %d", got, gold+100)
	}
	mw, _ = interactiveMission(t, "4")
	mw.advanceNotice(ui.NoticeReply4)
	missionSteps(mw, 1)
	if got := mw.world.ScriptRegister(21); got != 9 {
		t.Errorf("variable 21 is %d, want 9", got)
	}
}

func TestOnceReplyIsNotOfferedAgainAndNextPagesTheNode(t *testing.T) {
	mw, v := interactiveMission(t, "4")
	mw.advanceNotice(ui.NoticeReply2)
	if text, _, open := v.NoticeState(); !open || text != "A hundred gold." || v.NoticeReplyCount() != 0 {
		t.Fatalf("after reply 2: %q open %v rows %d", text, open, v.NoticeReplyCount())
	}
	mw.advanceNotice(ui.NoticeAdvance)
	if text, _, _ := v.NoticeState(); !strings.HasPrefix(text, "Strangers!") || v.NoticeReplyCount() != 3 {
		t.Fatalf("the first node came back as %q with %d rows, want 3 without the once reply", text, v.NoticeReplyCount())
	}
	missionSteps(mw, 1)
	if got := mw.world.ScriptRegister(40); got != 1 {
		t.Errorf("the once mark is %d, want 1", got)
	}
}

func TestReplayOfTheChoiceGivesTheSameWorldHash(t *testing.T) {
	run := func(reply ui.NoticeAction) uint64 {
		mw, _ := interactiveMission(t, "4")
		if reply != ui.NoticeAdvance {
			mw.advanceNotice(reply)
		}
		missionSteps(mw, 2)
		return mw.world.Hash()
	}
	a, b, other, none := run(ui.NoticeReply3), run(ui.NoticeReply3), run(ui.NoticeReply4), run(ui.NoticeAdvance)
	if a != b {
		t.Errorf("the same choice gave hashes %x and %x", a, b)
	}
	if a == other || a == none {
		t.Errorf("the choice did not reach the world hash: %x %x %x", a, other, none)
	}
}

func TestLegacyDialogueKeepsItsWorldHash(t *testing.T) {
	run := func(payload string) uint64 {
		mw, _ := missionDialogue(t, payload, nil)
		mw.advanceNotice()
		mw.advanceNotice()
		missionSteps(mw, 2)
		return mw.world.Hash()
	}
	plain := "<part=1>\r\nhello\r\n<part=2>\r\nagain\r\n"
	if a, b := run(plain), run(plain); a != b {
		t.Errorf("a legacy dialogue hashed %x and %x", a, b)
	}
	mw, v := missionDialogue(t, plain, nil)
	if v.NoticeReplyCount() != 0 || mw.mission.dialogue != nil {
		t.Error("a legacy dialogue opened as an interactive one")
	}
}

const savedDialogue = `[[node]]
id = 1
en = "Hello."

[[reply]]
en = "Take the offer."
once = true
mark = 140
do = [12]

[[reply]]
en = "Walk away."
`

// interactiveExtendedMap is an extended map whose one trigger raises the
// interactive dialogue "elder" once variable 120 is 1.
func interactiveExtendedMap(t *testing.T) []byte {
	t.Helper()
	actions := []scriptNode{
		{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{16, 16}, tags: []uint32{5, 6}},
		{label: "Set120", opcode: 3, id: 1, values: []uint32{120, 1}, tags: []uint32{1, 1}},
		{label: "elder", opcode: 2, id: 20, values: []uint32{1, 1}, tags: []uint32{1, 1}},
		{label: "Set141", opcode: 3, id: 12, values: []uint32{141, 3}, tags: []uint32{1, 1}},
	}
	triggers := []alm.ScriptTrigger{
		{Name: "Setup", Once: 1, Acts: []uint32{1}},
		{Name: "Ask", Once: 1, Group: []uint32{0}, Left: []uint32{1}, Right: []uint32{2}, Cmp: []uint32{0}, Acts: []uint32{20}},
	}
	b := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Units: extendedUnits, Type7Payload: scriptPayload(actions, extendedConditions)})
	out, err := alm.AppendScriptRecord(b, alm.ScriptRecord{Variables: 150, Triggers: triggers})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestColdLoadKeepsReplySlotsAcrossDuplicateUnitNumbers(t *testing.T) {
	units := []synth.ALMUnit{extendedUnits[0], extendedUnits[0]}
	units[1].X = 21<<8 | 128
	actions := []scriptNode{
		extendedActions[0],
		{label: "Remove", opcode: 16, id: 10, values: []uint32{91}, tags: []uint32{4}},
		{label: "Lose", opcode: 5, id: 11},
		{label: "Pay", opcode: 23, id: 12, values: []uint32{100, 1}, tags: []uint32{1, 3}},
		{label: "elder", opcode: 2, id: 20, values: []uint32{1, 1}, tags: []uint32{1, 1}},
	}
	b := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Units: units, Type7Payload: scriptPayload(actions, extendedConditions)})
	m, err := alm.AppendScriptRecord(b, alm.ScriptRecord{Variables: 150, Triggers: []alm.ScriptTrigger{
		{Name: "Ask", Once: 1, Group: []uint32{0}, Left: []uint32{1}, Right: []uint32{2}, Cmp: []uint32{0}, Acts: []uint32{20}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	front := func() *FrontEnd {
		f := extendedScriptFront(t, m)
		f.Archives.Containers.Overlay(dialogueFilePath(10, "elder"), func() ([]byte, error) { return []byte(savedDialogue), nil })
		return f
	}
	f, cold := front(), front()
	openExtendedMission(t, f, 16)
	s, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	open, town, err := cold.RestoreOriginal(raw)
	if err == nil && !town {
		err = cold.App("reward").OpenMission(open)
	}
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	for _, mw := range []*mapWorld{f.live, cold.live} {
		ms := mw.mission.state
		if i := ms.ActionOf[12]; i != 2 || mw.world.Script().Instants()[i].Op != sim.ScriptInstantGiveMoney || !mw.openInteractive(0) {
			t.Fatalf("Pay index %d, actions %v", i, ms.ActionOf)
		}
		before := mw.world.Purse(1)
		mw.advanceNotice(ui.NoticeReply1)
		missionSteps(mw, 1)
		if _, lost := mw.world.ScriptCounters(); lost != 0 || mw.world.Purse(1) != before+100 {
			t.Fatalf("loss %d, purse %d from %d", lost, mw.world.Purse(1), before)
		}
	}
}

func TestOnceReplyStaysUsedAfterSaveAndColdLoad(t *testing.T) {
	m := interactiveExtendedMap(t)
	front := func() *FrontEnd {
		f := extendedScriptFront(t, m)
		f.Archives.Containers.Overlay(dialogueFilePath(10, "elder"), func() ([]byte, error) { return []byte(savedDialogue), nil })
		return f
	}
	f := front()
	w := openExtendedMission(t, f, 40)
	mw := f.live
	if mw.mission.dialogue == nil || len(mw.mission.dialogue.rows) != 2 {
		t.Fatalf("the interactive dialogue did not open with two replies: %+v", mw.mission.dialogue.rows)
	}
	mw.advanceNotice(ui.NoticeReply1)
	missionSteps(mw, 1)
	if w.ScriptRegister(140) != 1 || w.ScriptRegister(141) != 3 {
		t.Fatalf("the choice left variables 140 and 141 at %d and %d", w.ScriptRegister(140), w.ScriptRegister(141))
	}
	snapshot, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snapshot, label)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sav.DecodeDocumentData(raw); err != nil {
		t.Fatalf("the save is not a SAV: %v", err)
	}
	cold := front()
	open, town, err := cold.RestoreOriginal(raw)
	if err == nil && !town {
		err = cold.App("dialogue reload").OpenMission(open)
	}
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if got := cold.live.world.ScriptRegister(140); got != 1 {
		t.Fatalf("the once mark after LOAD is %d, want 1", got)
	}
	if !cold.live.openInteractive(0) || len(cold.live.mission.dialogue.rows) != 1 || cold.live.mission.dialogue.rows[0].text != "Walk away." {
		t.Errorf("the used reply is offered again after LOAD: %+v", cold.live.mission.dialogue.rows)
	}
}

func TestMissingLanguageShowsTheOtherLanguageWithoutRefusingTheFile(t *testing.T) {
	file := `[[node]]
id = 1
ru = "Привет."

[[reply]]
ru = "Да."

[[reply]]
en = "No."
ru = "Нет."
`
	mw, v := interactiveMissionFile(t, file)
	if text, _, _ := v.NoticeState(); text != EncodeModText("Привет.", 0) {
		t.Errorf("the node shows %q, want the other language's text", text)
	}
	if len(mw.mission.dialogue.rows) != 2 || mw.mission.dialogue.rows[0].text != EncodeModText("Да.", 0) || mw.mission.dialogue.rows[1].text != "No." {
		t.Errorf("replies %+v", mw.mission.dialogue.rows)
	}
}

// A replacement mod mission on the lawful install offers the reply whose hero
// conditions name a mage and a woman only to the female mage; the other
// heroes see the reply with no hero condition.
func TestReleaseDialogueReplyHeroConditionShowsForFemaleMage(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	install := os.Getenv("AGAINROM_ASSETS")
	if install == "" {
		t.Skip("no AGAINROM_ASSETS: the reply hero condition needs a lawful install")
	}
	lang := modrt.LanguageFor(BaseID(InspectInstall(install)))
	root := t.TempDir()
	dir := filepath.Join(root, "reply-hero")
	files := map[string][]byte{
		"mod.toml": []byte("id = \"reply-hero\"\ntitle = \"Reply hero\"\nversion = \"1.0.0\"\n" +
			"author = \"Againrom\"\ndescription = \"A reply for one starting hero.\"\napi = 1\n" +
			"applies-to = [\"rom1\"]\nentry = \"main.star\"\n"),
		"main.star": []byte("def init(game, settings):\n    game.data.add(\"data/missions.toml\")\n"),
		"data/missions.toml": []byte("[[mission]]\nkind = \"replace\"\nkey = \"reply\"\nnumber = 20\n" +
			"map = \"maps/hero.almx\"\n"),
		"maps/hero.almx": interactiveExtendedMap(t),
		"maps/hero.dialogs/elder.toml": []byte(`[[node]]
id = 1
en = "Who are you?"
ru = "Кто ты?"

[[reply]]
en = "Only a female mage sees this."
ru = "Это видит только женщина-маг."
when = [{ hero = "mage" }, { hero = "female" }]

[[reply]]
en = "Everyone sees this."
ru = "Это видит каждый."
`),
	}
	for name, b := range files {
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(name)), b)
	}
	want := map[string]string{"en": "Only a female mage sees this.", "ru": "Это видит только женщина-маг."}[lang]
	for _, c := range []struct {
		name    string
		hero    herokind.Kind
		replies int
	}{
		{"female mage", herokind.FemaleMage, 2},
		{"male fighter", herokind.MaleFighter, 1},
	} {
		f := guestFront(t, root, "reply-hero")
		app := f.App("reply hero")
		if err := app.OpenMission(f.MissionOpenerWith(20, heroParty(c.hero))); err != nil {
			t.Fatalf("%s: open mission 20: %v", c.name, err)
		}
		for range 40 {
			f.live.tick()
		}
		mw := f.live
		if mw.mission.dialogue == nil {
			t.Fatalf("%s: the dialogue did not open", c.name)
		}
		if len(mw.mission.dialogue.rows) != c.replies {
			t.Fatalf("%s sees %d replies, want %d: %+v", c.name, len(mw.mission.dialogue.rows), c.replies, mw.mission.dialogue.rows)
		}
		if c.name == "female mage" {
			selector := LanguageSelector(f.Archives.Containers)
			if got, expected := mw.mission.dialogue.rows[0].text, EncodeModText(want, selector); got != expected {
				t.Fatalf("on the %s install the reply shows %q, want %q", lang, got, expected)
			}
		}
	}
}

// A ring of replies without an end is left by the plain advance, which runs no
// action, and the mod check names it; one free reply that ends the talk makes
// the page refuse the advance again.
func TestATalkThatOnlyLeadsRoundCanBeLeft(t *testing.T) {
	const ring = `[[node]]
id = 1
en = "One."
[[reply]]
en = "Two."
next = 2
[[reply]]
en = "Three."
next = 3

[[node]]
id = 2
en = "Two."
[[reply]]
en = "One."
next = 1
[[reply]]
en = "Three."
next = 3

[[node]]
id = 3
en = "Three."
[[reply]]
en = "One."
next = 1
[[reply]]
en = "Two."
next = 2
`
	mw, v := interactiveMissionFile(t, ring)
	mw.advanceNotice(ui.NoticeReply2)
	mw.advanceNotice(ui.NoticeAdvance)
	if _, _, open := v.NoticeState(); open || len(mw.pending) != 0 {
		t.Fatalf("the ring: open %v pending %v", open, mw.pending)
	}
	warned := func(file string) int {
		return len(endlessTalks(mod.MissionData{Missions: []mod.Mission{{Mod: "m", Map: "maps/a.almx", DialogueFiles: map[string][]byte{"elder": []byte(file)}}}}, nil))
	}
	free := ring + "[[reply]]\nen = \"Farewell.\"\n"
	if warned(ring) != 1 || warned(free) != 0 {
		t.Fatalf("warnings: ring %d, with an end %d", warned(ring), warned(free))
	}
	mw, v = interactiveMissionFile(t, free)
	mw.advanceNotice(ui.NoticeAdvance)
	if _, _, open := v.NoticeState(); !open || v.NoticeReplyCount() != 2 {
		t.Fatal("a talk with an end was left without a reply")
	}

	// A page whose one open reply leads round shows each page once and ends.
	mw, v = interactiveMissionFile(t, `[[node]]
id = 1
en = "One."
[[reply]]
en = "Go on."
next = 2

[[node]]
id = 2
en = "Two."
[[reply]]
en = "Again."
next = 1
[[reply]]
en = "Leave."
when = [{ left = 3, right = 5, cmp = 0 }]
`)
	mw.advanceNotice(ui.NoticeAdvance)
	if text, _, open := v.NoticeState(); !open || !strings.HasPrefix(text, "Two.") {
		t.Fatalf("the talk ended before its second page: open %v, %q", open, text)
	}
	mw.advanceNotice(ui.NoticeAdvance)
	if _, _, open := v.NoticeState(); open || len(mw.pending) != 0 {
		t.Fatalf("the one reply that leads round: open %v pending %v", open, mw.pending)
	}
}

func TestExpiredDialogueReplyPaysNothing(t *testing.T) {
	const dialogue = `[[node]]
id = 1
en = "Offer."

[[reply]]
en = "Take gold."
when = [{ left = 3, right = 4, cmp = 3 }]
once = true
mark = 140
do = [12, 13]

[[reply]]
en = "Leave."
`
	event := mapload.InteractiveEvent(0)
	open := func(t *testing.T, payer uint32, network bool) *mapWorld {
		s, err := sim.NewExtendedScript(sim.ScriptROM1, 150, []sim.ScriptCheck{
			{Op: sim.ScriptCheckAlive, Register: 0, Unit: sim.EntityID(payer), HasUnit: true},
			{Op: sim.ScriptCheckConstant, Register: 1, Args: [10]int32{1}},
			{Op: sim.ScriptCheckVariable, Register: 2, Args: [10]int32{scriptprofile.FirstTickRegister}},
			{Op: sim.ScriptCheckConstant, Register: 3, Args: [10]int32{3}},
		}, []sim.ScriptInstant{
			{Op: sim.ScriptInstantMessage, Args: [10]int32{event, 1}},
			{Op: sim.ScriptInstantGiveMoney, Args: [10]int32{100}, HasPlayer: true, Player: payer},
			{Op: sim.ScriptInstantSetVariable, Args: [10]int32{141, 7}},
		}, []sim.ScriptTrigger{{Instants: [4]int32{-1, -1, -1, -1}, Once: true, Actions: []int32{0},
			Conditions: []sim.ScriptPair{{Left: 0, Right: 1, Cmp: sim.ScriptCmpEQ, Used: true}}}})
		if err != nil {
			t.Fatal(err)
		}
		m := worldFixtureMap()
		w, err := sim.NewScriptedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH},
			sim.ModeCanonical, make([]byte, worldFixtureW*worldFixtureH), []sim.Entity{
				{ID: 1, X: 10, Y: 10, HP: 50, MaxHP: 50, Owner: sim.SelfSlot},
				{ID: 2, X: 12, Y: 10, HP: 50, MaxHP: 50, Owner: 2},
			}, s)
		if err != nil {
			t.Fatal(err)
		}
		if network {
			w.SeatHuman(sim.SelfSlot)
			w.SeatHuman(2)
		}
		v := worldFixtureViewer(t, m)
		v.SetFont(missionFont())
		return openMission(&Mission{Number: 7, Map: m, World: w,
			Raises: []mapload.ScriptRaise{{Latch: 0, Event: event}}, Dialogues: []string{"elder"},
			ActionOf: map[uint32]int32{12: 1, 13: 2}, CheckOf: map[uint32]int32{3: 2, 4: 3},
		}, nil, nil, v, missionSource{dialogueFilePath(7, "elder"): []byte(dialogue)}, nil, nil)
	}
	ended := func(mw *mapWorld) bool { return mw.world.ScriptRegister(scriptprofile.FirstTickRegister) >= 5 }
	refused := func(t *testing.T, mw *mapWorld, payer, gold uint32) {
		t.Helper()
		if mw.world.Purse(payer) != gold || mw.world.ScriptRegister(140) != 0 || mw.world.ScriptRegister(141) != 0 {
			t.Errorf("paid: purse %d, mark %d, variable %d", mw.world.Purse(payer), mw.world.ScriptRegister(140), mw.world.ScriptRegister(141))
		}
		if d := mw.mission.dialogue; !mw.mission.open || len(d.rows) != 1 || d.rows[0].text != "Leave." {
			t.Errorf("open %v, dialogue %+v, want only the reply that holds", mw.mission.open, d)
		}
	}

	t.Run("the condition ends before the command runs", func(t *testing.T) {
		host, guest := open(t, 2, true), open(t, 2, true)
		bus := NewLoopbackTransport([]uint32{sim.SelfSlot, 2})
		if err := host.attachLockstep(sim.SelfSlot, bus.Endpoint(sim.SelfSlot)); err != nil {
			t.Fatal(err)
		}
		if err := guest.attachLockstep(2, bus.Endpoint(2)); err != nil {
			t.Fatal(err)
		}
		turns := func(n int) {
			for range n {
				host.tryLockstepTurn()
				guest.tryLockstepTurn()
			}
			if m, bad := bus.Mismatch(); bad {
				t.Fatalf("desync at turn %d: %x vs %x", m.Turn, m.HashA, m.HashB)
			}
		}
		for i := 0; i < 10 && !guest.mission.open; i++ {
			turns(1)
		}
		gold := guest.world.Purse(2)
		guest.advanceNotice(ui.NoticeReply1)
		held := slices.Clone(guest.pending)
		guest.pending = guest.pending[:0]
		for !ended(guest) {
			turns(1)
		}
		guest.pending = append(guest.pending, held...)
		turns(2 * LockstepCommandDelay)
		refused(t, guest, 2, gold)
		if host.world.Purse(2) != gold || host.world.Hash() != guest.world.Hash() {
			t.Errorf("host purse %d, hashes %x and %x", host.world.Purse(2), host.world.Hash(), guest.world.Hash())
		}
		if !host.mission.open || !host.mission.dialogue.watch || host.mission.turn.open.Taken != 0 {
			t.Errorf("host: open %v, turn %+v", host.mission.open, host.mission.turn.open)
		}
	})

	t.Run("the condition ends before the click", func(t *testing.T) {
		mw := open(t, sim.SelfSlot, false)
		missionSteps(mw, 16)
		gold := mw.world.Purse(sim.SelfSlot)
		for !ended(mw) {
			missionSteps(mw, 16)
		}
		mw.advanceNotice(ui.NoticeReply1)
		if len(mw.pending) != 0 {
			t.Fatalf("pending %v, want none", mw.pending)
		}
		refused(t, mw, sim.SelfSlot, gold)
	})
}
