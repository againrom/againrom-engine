package game

import (
	"bytes"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// A town talk whose pages offer replies gives its mission at the reply that
// takes it and not on opening, in the first game's tavern and in the second
// game's inn.
func TestATownTalkWithRepliesGivesTheMissionAtItsReply(t *testing.T) {
	t.Run("tavern", tavernTalkWithReplies)
	t.Run("inn", innTalkWithReplies)
	t.Run("companion", talkCompanionWaits)
}

// tavernTalkWithReplies: the talk is left only by a reply: one leaves the
// quest for later and adds to a global, one leads to the page that states
// the reward, whose reply takes the quest and sets the global; the global
// and the taken quest ride the town SAVE.
func tavernTalkWithReplies(t *testing.T) {
	dir := t.TempDir()
	files := maps.Clone(tavernQuestFiles)
	files["dialogs/smugglers.toml"] = "[[node]]\nid = 1\nspeaker = 7\nen = \"Smugglers took the ford.\"\n\n" +
		"[[reply]]\nen = \"Later.\"\nset = [{ global = 1, add = 1 }]\n\n" +
		"[[reply]]\nen = \"Tell me more.\"\nnext = 2\nwhen = [{ won = 30 }, { global = 1, cmp = 4, value = 4 }]\nunavailable = \"disabled\"\n\n" +
		"[[node]]\nid = 2\nen = \"Drive them off.\"\n\n" +
		"[[reply]]\nen = \"I will.\"\ntake = true\nset = [{ global = 1, value = 9 }]\n\n" +
		"[[reply]]\nen = \"No.\"\n\n" +
		"[[reply]]\nen = \"Never shown.\"\nwhen = [{ won = 31 }]\n"
	for name, s := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	f := tavernQuestFront(t, dir)
	f.Town.Won(30)

	var app *ui.App
	var s *townScreen
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	enter := func() {
		t.Helper()
		s, app = openQuestTalk(t, f)
	}
	bell := func() int32 { return f.Campaign.Value().Towns.globalsOver(f.Town.globals).value("quest", 1) }
	replies := func(want ...string) {
		t.Helper()
		if page := s.view().Page; !slices.Equal(page.Replies, want) || len(s.TownReplies().Rows) != len(want) {
			t.Fatalf("the page offers %q in %d rows, want %q", page.Replies, len(s.TownReplies().Rows), want)
		}
	}

	enter()
	replies("Later.", "Tell me more.")
	if off := s.view().Page.RepliesOff; !slices.Equal(off, []bool{false, true}) {
		t.Fatalf("greyed replies %v at bell %d", off, bell())
	}
	// Enter without a lit row and a greyed reply leave the page as it is.
	do(app.HeadlessKey("enter"))
	s.ChooseTownReply(2)
	if s.room != roomTalk || s.talkPage().part != 1 {
		t.Fatalf("the page was left without a reply: room %v", s.room)
	}
	s.ChooseTownReply(1)
	do(app.HeadlessKey("escape"))
	if s.room == roomTalk || bell() != 4 || slices.Contains(f.Town.Available(), 31) {
		t.Fatalf("after Later: room %v, bell %d, available %v", s.room, bell(), f.Town.Available())
	}

	f = tavernQuestReload(t, f, dir)
	if bell() != 4 {
		t.Fatalf("the SAVE gives bell %d, want 4", bell())
	}
	enter()
	payload := s.talkPage().payload
	if !bytes.Contains(payload, []byte("Drive them off.\r\nReward: 250")) || bytes.Count(payload, []byte("Reward")) != 1 {
		t.Fatalf("the reward does not close the page that offers the quest: %q", payload)
	}
	s.ChooseTownReply(2)
	replies("I will.", "No.")
	s.ChooseTownReply(1)
	if s.room != roomTavern || bell() != 9 || !slices.Contains(f.Town.Available(), 31) {
		t.Fatalf("after I will: room %v, bell %d, available %v", s.room, bell(), f.Town.Available())
	}
	// The SAVE is made in the tavern, before the visit ends.
	f = tavernQuestReload(t, f, dir)
	if bell() != 9 || !slices.Contains(f.Town.Available(), 31) {
		t.Fatalf("after SAVE and LOAD: bell %d, available %v", bell(), f.Town.Available())
	}
}

// openQuestTalk loads f's town through the app, enters the tavern and opens
// the talk of NPC record 41.
func openQuestTalk(t *testing.T, f *FrontEnd) (*townScreen, *ui.App) {
	t.Helper()
	s, app := f.TownScreen().(*townScreen), f.App("quest")
	app.Layout(640, 480)
	app.SetSaveSeams(nil, func() []ui.SaveEntry { return []ui.SaveEntry{{Name: "town.ags", Label: "Town"}} },
		func(string) (ui.MapOpener, bool, error) { s.resetForNewGame(); return nil, true, nil })
	if err := app.HeadlessKey("load"); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"@first", "TAVERN", "NPC 41"} {
		if i == 1 {
			s.CloseTip()
		}
		if err := app.HeadlessActivate(name); err != nil {
			t.Fatal(err)
		}
	}
	return s, app
}

// talkCompanionWaits: the companion joins at the taking reply and waits after
// the other one, in a talk that gives a mission and in one that gives none.
func talkCompanionWaits(t *testing.T) {
	quest := maps.Clone(tavernQuestFiles)
	plain := maps.Clone(tavernQuestFiles)
	plain["main.star"] = "def init(game, settings):\n    game.data.add(\"data/towns.toml\")\n"
	plain["data/towns.toml"] = "[[tavern]]\nchapter = 40\nnpc = 41\ntalk = \"smugglers\"\n"
	delete(plain, "data/globals.toml")
	delete(plain, "data/missions.toml")
	const companion = 99
	join := mod.CompanionJoin{RowHead: mod.RowHead{Mod: "quest"}, Key: "friend", Companion: companion, Chapter: 40, Building: mod.BuildingTavern, Talk: 41}
	for _, files := range []map[string]string{quest, plain} {
		dir := t.TempDir()
		files["dialogs/smugglers.toml"] = "[[node]]\nid = 1\nen = \"Will you go?\"\n\n" +
			"[[reply]]\nen = \"Later.\"\n\n[[reply]]\nen = \"I will.\"\ntake = true\n"
		for name, s := range files {
			writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
		}
		for i, waits := range []bool{true, false} {
			f := tavernQuestFront(t, dir, join)
			c := f.Campaign.Value()
			ch := c.Chapters[40]
			ch.AddHero = []int{companion}
			c.Chapters[40] = ch
			f.Town = NewTown(c)
			f.bindAudience()
			f.Town.Arrive()
			f.Town.Won(30)
			s, _ := openQuestTalk(t, f)
			offers := len(f.Town.Offers(TownTavern))
			s.ChooseTownReply(i + 1)
			if got := f.Town.takeAddHero(40, companion); got != waits {
				t.Fatalf("after reply %d the companion waits: %v, want %v", i+1, got, waits)
			}
			if got := len(f.Town.Offers(TownTavern)); waits && got != offers {
				t.Fatalf("after reply %d the tavern offers %d talks, want %d", i+1, got, offers)
			}
		}
	}
}

func secondInnWithReplies(t *testing.T, rows, dialogue string, npcs ...int32) (*townScreen, *secondCampaign) {
	t.Helper()
	f, app, screen := secondModFront(t, npcs...)
	dir := t.TempDir()
	writeInnMod(t, dir, "probe", rows)
	for name, s := range map[string]string{
		"data/globals.toml": "[[global]]\nid = 1\nname = \"bell\"\n",
		"main.star":         "def init(game, settings):\n    game.data.add(\"data/globals.toml\")\n    game.data.add(\"data/towns.toml\")\n",
		"dialogs/mill.toml": dialogue,
	} {
		writeFileAll(t, filepath.Join(dir, "probe", filepath.FromSlash(name)), []byte(s))
	}
	res := runTownModsFor(t, "rom2-en", dir, "probe")
	if f.Table == nil {
		f.Table = &mapload.Table{}
	}
	f.Table.Mods.Globals = res.Data.Globals
	if _, err := f.SetModTowns(res.Towns); err != nil {
		t.Fatal(err)
	}
	c := innAt(2, 30, nil)
	f.Town.second = c
	app.SetTown(screen)
	return screen, c
}

func innTalkWithReplies(t *testing.T) {
	screen, c := secondInnWithReplies(t, "[[inn]]\ntopic = 31\nnpc = 2108\ntalk = \"mill\"\n",
		"[[node]]\nid = 1\nen = \"The mill is lost.\"\n\n[[reply]]\nen = \"Later.\"\nset = [{ global = 1, add = 2 }]\n\n"+
			"[[reply]]\nen = \"I will go.\"\ntake = true\n", 2108)
	mission := partyPlace{kind: placeMission, id: 31}
	talk := func(reply int) {
		t.Helper()
		if c.room != secondTownInn {
			screen.Choose(0)
		}
		i := slices.IndexFunc(screen.Rows(), func(r ui.TownRow) bool { return r.Text == "TALK 2108" })
		if i < 0 {
			t.Fatalf("no row of 2108 in %v", screen.Rows())
		}
		screen.Choose(i)
		if page := screen.view().Page; !slices.Equal(page.Replies, []string{"Later.", "I will go."}) || c.has(mission) {
			t.Fatalf("the talk offers %q, mission given %v", page.Replies, c.has(mission))
		}
		screen.ChooseTownReply(reply)
	}
	talk(1)
	if got := screen.campaignTown().book().globalsOver(screen.sess.Town.globals).value("probe", 1); got != 2 || c.has(mission) {
		t.Fatalf("after Later: bell %d, mission given %v", got, c.has(mission))
	}
	talk(2)
	if !c.has(mission) {
		t.Fatal("the reply that takes the mission gave none")
	}
}

func TestInnOfferAtTakingReply(t *testing.T) {
	for _, game := range []string{"rom1", "rom2"} {
		for _, tc := range []struct {
			name, change string
			want         bool
		}{
			{"open", "", true},
			{"closed by earlier reply", "set = [{ global = 1, value = 1 }]\n", false},
		} {
			t.Run(game+"/"+tc.name, func(t *testing.T) {
				dialogue := "[[node]]\nid = 1\nen = \"A job.\"\n[[reply]]\nen = \"Explain.\"\nnext = 2\n" + tc.change +
					"[[reply]]\nen = \"Leave.\"\n[[node]]\nid = 2\nen = \"The mill.\"\n[[reply]]\nen = \"Yes.\"\ntake = true\n" +
					"set = [{ global = 1, value = 1 }]\n[[reply]]\nen = \"No.\"\n"
				var s *townScreen
				var granted func() bool
				if game == "rom1" {
					dir := t.TempDir()
					files := maps.Clone(tavernQuestFiles)
					files["dialogs/smugglers.toml"] = dialogue
					for name, data := range files {
						writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(data))
					}
					f := tavernQuestFront(t, dir)
					f.Town.Won(30)
					s, _ = openQuestTalk(t, f)
					granted = func() bool { return slices.Contains(f.Town.Available(), 31) }
				} else {
					var c *secondCampaign
					s, c = secondInnWithReplies(t, "[[inn]]\ntopic = 31\nnpc = 2108\ntalk = \"mill\"\nwhen = [{ global = 1, value = 0 }]\n", dialogue, 2108)
					s.Choose(0)
					i := slices.IndexFunc(s.Rows(), func(r ui.TownRow) bool { return r.Text == "TALK 2108" })
					if i < 0 {
						t.Fatal("missing topic 31")
					}
					s.Choose(i)
					granted = func() bool { return c.has(partyPlace{kind: placeMission, id: 31}) }
				}
				s.ChooseTownReply(1)
				if granted() || !slices.Equal(s.view().Page.Replies, []string{"Yes.", "No."}) {
					t.Fatal("expected an unclaimed offer on the second page")
				}
				s.ChooseTownReply(1)
				if granted() != tc.want {
					t.Fatalf("mission 31 granted = %v, want %v", granted(), tc.want)
				}
			})
		}
	}
}

func TestSecondInnKeepsTheChosenTopicAndRechecksGlobals(t *testing.T) {
	s, c := secondInnWithReplies(t, `[[inn]]
topic = 31
npc = 2108
when = [{ global = 1, value = 0 }]

[[inn]]
topic = 10
npc = 2108
kind = 3
talk = "mill"

[[inn]]
topic = 99
npc = 4321
when = [{ global = 1, value = 1 }]
`, "[[node]]\nid = 1\nen = \"Ring the bell.\"\n[[reply]]\nen = \"Ring.\"\nset = [{ global = 1, value = 1 }]\n", 2108, 4321)
	s.Choose(0)
	c.enterInn()
	seats, _ := s.innPageSeats()
	topics := func(seats []innSeat) []int {
		var got []int
		for _, seat := range seats {
			got = append(got, seat.word.topic)
		}
		return got
	}
	if got := topics(seats); !slices.Equal(got, []int{30, 31, 39, 10}) {
		t.Fatalf("entry topics %v", got)
	}
	old := &seats[1]
	s.composed.seat = 3
	s.ActivateTownSquare(4)
	first := partyPlace{kind: placeMission, id: 31}
	if body, ok := s.dialogueBody(); !ok || !strings.Contains(body, "Ring the bell.") || !c.has(partyPlace{kind: placeMission, id: 10}) || c.has(first) {
		t.Fatalf("second topic opened %q and gave %v", body, c.available)
	}
	c.bank[768] = 40
	s.AdvanceTownDialogue()
	current, _ := s.innPageSeats()
	if got := topics(current); !slices.Equal(got, []int{30, 39, 10, 99}) || s.composed.seat != 2 {
		t.Fatalf("after the reply: topics %v, selection %d", got, s.composed.seat)
	}
	s.innAction(s.innProfile(), old, innTalk)
	if c.has(first) || s.campaignTown().talking() {
		t.Fatal("a stale seat opened a talk or gave mission 31")
	}
}

func TestTownReplyRepeatsUntilTheCounterUnlocksAnExit(t *testing.T) {
	for _, step := range []string{"add = 1", "value = 1", "add = -1"} {
		t.Run(step, func(t *testing.T) {
			dir := t.TempDir()
			files := maps.Clone(tavernQuestFiles)
			files["data/globals.toml"] = "[[global]]\nid = 1\nname = \"bell\"\n"
			files["data/towns.toml"] = "[[tavern]]\nchapter = 40\nnpc = 41\nmission = 0\ntalk = \"smugglers\"\nonce = true\n"
			files["dialogs/smugglers.toml"] = `[[node]]
id = 1
en = "Ring twice."
[[reply]]
en = "Ring."
next = 1
set = [{ global = 1, ` + step + ` }]
[[reply]]
en = "Leave."
when = [{ global = 1, value = 2 }]
set = [{ global = 1, value = 9 }]
`
			for name, data := range files {
				writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(data))
			}
			f := tavernQuestFront(t, dir)
			f.Town.Won(30)
			s, _ := openQuestTalk(t, f)
			bell := func() int32 { return f.Campaign.Value().Towns.globalsOver(f.Town.globals).value("quest", 1) }
			s.AdvanceTownDialogue()
			s.AdvanceTownDialogue()
			if step == "add = 1" {
				if bell() != 2 || !slices.Equal(s.view().Page.Replies, []string{"Ring.", "Leave."}) {
					t.Fatalf("second press: bell %d, exit missing", bell())
				}
				s.ChooseTownReply(2)
				if bell() != 9 {
					t.Fatal("the exit did not apply its effect")
				}
			} else if s.room == roomTalk {
				s.AdvanceTownDialogue()
			}
			if s.room == roomTalk {
				t.Fatalf("talk still open at %d", bell())
			}
		})
	}
}

func TestSecondInnChecksCompanionsAtDisplayAndClick(t *testing.T) {
	f, app, screen := secondModFront(t, 2108, 4321)
	f.Table = identityTable()
	dir := t.TempDir()
	writeInnMod(t, dir, "probe", `[[inn]]
topic = 31
npc = 2108
when = [{ companion = "npc23", in = "party" }]

[[inn]]
topic = 99
npc = 4321
kind = 0
town = 2
stages = [30]
when = [{ companion = "npc23", in = "met" }]
talk = "mill"
`)
	writeFileAll(t, filepath.Join(dir, "probe", "dialogs", "mill.toml"), []byte(`[[node]]
id = 1
en = "The mill is lost."
[[reply]]
en = "Together."
when = [{ companion = "npc23", in = "party" }]
[[reply]]
en = "We met."
when = [{ companion = "npc23", in = "met" }]
[[reply]]
en = "Later."
`))
	if _, err := f.SetModTowns(runTownModsFor(t, "rom2-en", dir, "probe").Towns); err != nil {
		t.Fatal(err)
	}
	c := innAt(2, 30, nil)
	f.Town.second = c
	f.Carried = []mapload.PartyMember{identityHero()}
	app.SetTown(screen)
	screen.Choose(0)
	check := func(party, met bool) (int, int) {
		t.Helper()
		rows := screen.Rows()
		row := func(name string) int {
			return slices.IndexFunc(rows, func(r ui.TownRow) bool { return r.Text == name })
		}
		i, j := row("TALK 2108"), row("TALK 4321")
		if (i >= 0) != party || (j >= 0) != met {
			t.Fatalf("party %v, met %v: %v", party, met, rows)
		}
		options := c.innOptions()
		if slices.ContainsFunc(options, func(o innOffer) bool { return o.npc == 2108 }) != party ||
			slices.ContainsFunc(options, func(o innOffer) bool { return o.npc == 4321 }) != met {
			t.Fatalf("party %v, met %v: live options %v", party, met, options)
		}
		return i, j
	}
	check(false, false)
	c.enterInn()
	friend := mapload.PartyMember{CompanionNPC: 23, PlayerCharacter: true}
	f.Town.guest = &guestMission{member: &friend}
	check(false, true)
	f.Town.guest = nil
	f.Carried = append(f.Carried, friend)
	i, _ := check(true, true)
	f.Carried = f.Carried[:1]
	screen.Choose(i)
	if c.has(partyPlace{kind: placeMission, id: 31}) || screen.campaignTown().talking() {
		t.Fatal("the old offer index took the mission or opened another talk")
	}
	f.Carried = append(f.Carried, friend)
	_, j := check(true, true)
	screen.Choose(j)
	w := screen.route
	if w == nil || !slices.Equal(screen.view().Page.Replies, []string{"Together.", "We met.", "Later."}) {
		t.Fatal("missing party or met reply")
	}
	f.Carried = f.Carried[:1]
	f.Town.guest = &guestMission{member: &friend}
	screen.ChooseTownReply(1)
	if w.done[[2]int{1, 0}] || !slices.Equal(screen.view().Page.Replies, []string{"We met.", "Later."}) {
		t.Fatal("a waiting companion allowed the old party reply or lost the met reply")
	}
	f.Town.guest = nil
	screen.ChooseTownReply(1)
	if w.done[[2]int{1, 1}] || len(w.rows) != 1 || w.rows[0].index != 2 {
		t.Fatal("the old met reply survived removal of the waiting record")
	}
}

// The dialogue window of a tavern row's talk edits a reply's quest, its
// conditions and its changes to globals, and Apply writes them into the mod's
// dialogue folder; a reply with a map's once mark is refused there.
func TestATownTalkReplyIsEditedInTheDialogueWindow(t *testing.T) {
	e, _, dir := handoutEditFixture(t, "english", "")
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	h.x = h.edits().inspector
	added, _, _ := tavernQuestPage(t, h)
	h.set(t, ui.ModGlobalsScope, ui.GlobalNewKey, "")
	words := func(s string) map[string]string { return map[string]string{"en": s, "ru": s} }
	write := func(first map[string]any) map[string]any {
		return map[string]any{"at": "mod/talk/ford", "nodes": []map[string]any{
			{"id": 1, "text": words("Hold the ford?"), "replies": []map[string]any{first, {"text": words("Later.")}}}}}
	}
	h.must("set", write(map[string]any{"text": words("Yes."), "take": true, "set": "[{ global = 1, value = 5 }]"}))
	pageWrite(t, h, ui.ModTownsScope, []any{row(added, "missionkey", "first", "talk", "ford")})
	h.must("open", map[string]any{"at": "mod/" + pageName(ui.ModTownsScope)})
	h.set(t, ui.ModTownsScope, added+".talkopen", "")
	if !h.e.DialogueOpen() {
		t.Fatal("the row's talk opened no dialogue window")
	}
	field := func(key, value string) {
		t.Helper()
		h.must("set", map[string]any{"at": "popup", "fields": map[string]any{"d.talk." + key: value}})
	}
	field("addwhen", "5")
	field("when.1.hero", "1")
	field("set.1.value", "7")
	field("addset", "1")
	field("set.2.how", "1")
	h.must("key", map[string]any{"field": "d.talk.set.1.global", "button": "removetalk"})
	field("set.1.value", "2")
	h.must("key", map[string]any{"button": "apply"})
	d, err := (modTalkFolder{h.edits()}).ReadDialogue("ford")
	if err != nil || len(d.Nodes) != 1 || len(d.Nodes[0].Replies) != 2 {
		t.Fatalf("the talk reads back as %+v, %v", d, err)
	}
	want := ui.DialogueTalkReply{Take: true, When: `[{ hero = "mage" }]`, Set: "[{ global = 1, add = 2 }]"}
	if got := d.Nodes[0].Replies[0].Talk; got != want {
		t.Fatalf("the reply reads back as %+v, want %+v", got, want)
	}
	scan := h.edits().references(h.edits().workspace).globalUsers()
	if scan.err != nil {
		t.Fatal(scan.err)
	}
	if users := scan.byID[1]; len(users) != 1 || !strings.Contains(users[0], "ford.toml") {
		t.Fatalf("the global's users are %q", users)
	}
	h.must("key", map[string]string{"name": "escape"})
	if msg := toolError(t, h.tool("set", write(map[string]any{"text": words("Yes."), "once": true, "mark": 900}))); !strings.Contains(msg, "has no map") {
		t.Fatalf("a once reply in a town talk is refused with %q", msg)
	}
}
