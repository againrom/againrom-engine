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

// talkCompanionWaits: the companion a tavern talk hands over is still the
// town's to give after "Later." and is handed over at the reply that takes
// the quest.
func talkCompanionWaits(t *testing.T) {
	dir := t.TempDir()
	files := maps.Clone(tavernQuestFiles)
	files["dialogs/smugglers.toml"] = "[[node]]\nid = 1\nen = \"Will you go?\"\n\n" +
		"[[reply]]\nen = \"Later.\"\n\n[[reply]]\nen = \"I will.\"\ntake = true\n"
	for name, s := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	const companion = 99
	for i, waits := range []bool{true, false} {
		f := tavernQuestFront(t, dir)
		c := f.Campaign.Value()
		ch := c.Chapters[40]
		ch.AddHero = []int{companion}
		c.Chapters[40] = ch
		f.Table.Mods.Companions.Joins = []mod.CompanionJoin{{RowHead: mod.RowHead{Mod: "quest"}, Key: "friend", Companion: companion, Chapter: 40, Building: mod.BuildingTavern, Talk: 41}}
		f.Town = NewTown(c)
		f.bindAudience()
		f.Town.Arrive()
		f.Town.Won(30)
		s, _ := openQuestTalk(t, f)
		s.ChooseTownReply(i + 1)
		if got := f.Town.takeAddHero(40, companion); got != waits {
			t.Fatalf("after reply %d the companion waits: %v, want %v", i+1, got, waits)
		}
	}
}

// innTalkWithReplies: an inn row plays its mod's dialogue in place of the
// town text, by the same replies.
func innTalkWithReplies(t *testing.T) {
	f, app, screen := secondModFront(t, 2108)
	dir := t.TempDir()
	writeInnMod(t, dir, "probe", "[[inn]]\ntopic = 31\nnpc = 2108\ntalk = \"mill\"\n")
	for name, s := range map[string]string{
		"data/globals.toml": "[[global]]\nid = 1\nname = \"bell\"\n",
		"main.star":         "def init(game, settings):\n    game.data.add(\"data/globals.toml\")\n    game.data.add(\"data/towns.toml\")\n",
		"dialogs/mill.toml": "[[node]]\nid = 1\nen = \"The mill is lost.\"\n\n[[reply]]\nen = \"Later.\"\nset = [{ global = 1, add = 2 }]\n\n" +
			"[[reply]]\nen = \"I will go.\"\ntake = true\n",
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
	if got := f.Campaign.Value().Towns.globalsOver(f.Town.globals).value("probe", 1); got != 2 || c.has(mission) {
		t.Fatalf("after Later: bell %d, mission given %v", got, c.has(mission))
	}
	talk(2)
	if !c.has(mission) {
		t.Fatal("the reply that takes the mission gave none")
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
		return map[string]any{"name": "ford", "folder": mod.ModDialogs, "nodes": []map[string]any{
			{"id": 1, "text": words("Hold the ford?"), "replies": []map[string]any{first, {"text": words("Later.")}}}}}
	}
	h.must("write_dialogue", write(map[string]any{"text": words("Yes."), "take": true, "set": "[{ global = 1, value = 5 }]"}))
	pageWrite(t, h, ui.ModTownsScope, []any{row(added, "missionkey", "first", "talk", "ford")})
	h.must("mod_page", map[string]any{"name": pageName(ui.ModTownsScope)})
	h.set(t, ui.ModTownsScope, added+".talkopen", "")
	if !h.e.DialogueOpen() {
		t.Fatal("the row's talk opened no dialogue window")
	}
	field := func(key, value string) {
		t.Helper()
		h.must("set_popup_field", map[string]any{"key": "d.talk." + key, "value": value})
	}
	field("addwhen", "5")
	field("when.1.hero", "1")
	field("set.1.value", "7")
	field("addset", "1")
	field("set.2.how", "1")
	h.must("press", map[string]any{"key": "removetalk", "field": "d.talk.set.1.global"})
	field("set.1.value", "2")
	h.must("press", map[string]any{"key": "apply"})
	d, err := (modTalkFolder{h.edits()}).ReadDialogue("ford")
	if err != nil || len(d.Nodes) != 1 || len(d.Nodes[0].Replies) != 2 {
		t.Fatalf("the talk reads back as %+v, %v", d, err)
	}
	want := ui.DialogueTalkReply{Take: true, When: `[{ hero = "mage" }]`, Set: "[{ global = 1, add = 2 }]"}
	if got := d.Nodes[0].Replies[0].Talk; got != want {
		t.Fatalf("the reply reads back as %+v, want %+v", got, want)
	}
	if users := h.edits().globalUsers(h.edits().workspace)[1]; len(users) != 1 || !strings.Contains(users[0], "ford.toml") {
		t.Fatalf("the global's users are %q", users)
	}
	h.must("key", map[string]string{"name": "escape"})
	if msg := toolError(t, h.tool("write_dialogue", write(map[string]any{"text": words("Yes."), "once": true, "mark": 900}))); !strings.Contains(msg, "has no map") {
		t.Fatalf("a once reply in a town talk is refused with %q", msg)
	}
}
