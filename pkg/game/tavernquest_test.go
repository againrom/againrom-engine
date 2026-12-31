package game

import (
	"bytes"
	"fmt"
	"image/color"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// tavernQuestFiles are a mod whose tavern row, in no town, hands out its
// mission row "smugglers" (side mission 31, paying 250) in chapter 40 once
// mission 30 is won and its global 1 is at least 3, after a talk of two
// speakers from the mod's own dialogue folder, for one main mission; the
// shop's own row of 31 is switched off.
var tavernQuestFiles = map[string]string{
	"mod.toml": "id = \"quest\"\ntitle = \"quest\"\nversion = \"1.0\"\napplies-to = [\"rom1\"]\nentry = \"main.star\"\n",
	"main.star": "def init(game, settings):\n    game.data.add(\"data/globals.toml\")\n" +
		"    game.data.add(\"data/missions.toml\")\n    game.data.add(\"data/towns.toml\")\n",
	"data/globals.toml":    "[[global]]\nid = 1\nname = \"bell\"\ninitial = 3\n",
	"data/missions.toml":   "[[mission]]\nkind = \"campaign\"\nkey = \"smugglers\"\nnumber = 31\nPayment = 250\ntitle = \"quest.smugglers\"\n",
	"text/en/strings.toml": "\"quest.smugglers\" = \"Smugglers\"\n",
	"data/towns.toml": "[[shop]]\ntown = 1\nchapter = 30\nmission = 31\noff = true\n\n" +
		"[[tavern]]\nchapter = 40\nnpc = 41\nmission = \"smugglers\"\n" +
		"when = [{ won = 30 }, { global = 1, cmp = 4, value = 3 }]\ntalk = \"smugglers\"\nlasts = 1\n",
	"dialogs/smugglers.toml": "[[node]]\nid = 1\nspeaker = 7\nen = \"Smugglers took the ford.\"\nru = \"Контрабандисты заняли брод.\"\nnext = 2\n\n" +
		"[[node]]\nid = 2\nen = \"Drive them off.\"\nru = \"Прогоните их.\"\n",
}

// tavernQuestFront is the layer fixture's front with the quest mod of dir
// applied, standing in the town of chapter 30.
func tavernQuestFront(t *testing.T, dir string, joins ...mod.CompanionJoin) *FrontEnd {
	t.Helper()
	f := layerFront(t)
	// A fifth chapter follows 40, so a lifetime can pass.
	c := f.Campaign.Value()
	c.Main = append(slices.Clone(c.Main), 50)
	c.Chapters = maps.Clone(c.Chapters)
	c.Chapters[50] = Chapter{Mission: 50}
	f.Campaign = resolved(c, nil)
	rows := make(dbCollection, 30)
	rows[28].name, rows[29].name = "PC_Leader", "PC_Companion"
	f.Table = &mapload.Table{Humans: rows}
	f.Carried = mapload.CloneParty(currentTrainingCity(t).Carried)
	// The fixture install holds mission 31's map, which the mod's row keeps.
	f.Archives.Containers.Overlay("scenario/31.alm", func() ([]byte, error) { return []byte{0}, nil })
	res := runTownModsFor(t, "rom1-en", dir, "quest")
	f.Table.Mods.Globals, f.Table.Mods.Set = res.Data.Globals, res.Set
	f.Table.Mods.Companions.Joins = joins
	if _, err := f.setModMissions(res.Data.Missions, res.Data.Towns.HandedOut()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SetModTowns(res.Towns); err != nil {
		t.Fatal(err)
	}
	f.Town = NewTown(f.Campaign.Value())
	f.bindAudience()
	f.Town.Arrive()
	return f
}

// tavernQuestReload saves f's town and loads it into a fresh front of the mod.
func tavernQuestReload(t *testing.T, f *FrontEnd, dir string) *FrontEnd {
	t.Helper()
	s, label, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	g := tavernQuestFront(t, dir)
	if _, inTown, err := g.RestoreOriginal(raw); err != nil || !inTown {
		t.Fatalf("LOAD of the town SAV: town %v, %v", inTown, err)
	}
	return g
}

// hearTavernTalk loads f's town through the app, opens the tavern talk of
// the row labelled row, pages through it and leaves; it answers the talk.
func hearTavernTalk(t *testing.T, f *FrontEnd, row string) []byte {
	t.Helper()
	s := f.TownScreen().(*townScreen)
	app := f.App("quest")
	app.Layout(640, 480)
	app.SetSaveSeams(nil, func() []ui.SaveEntry { return []ui.SaveEntry{{Name: "town.ags", Label: "Town"}} },
		func(string) (ui.MapOpener, bool, error) { s.resetForNewGame(); return nil, true, nil })
	if err := app.HeadlessKey("load"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessActivate("@first"); err != nil {
		t.Fatal(err)
	}
	s.CloseTip()
	for _, step := range []string{"TAVERN", row} {
		if err := app.HeadlessActivate(step); err != nil {
			t.Fatal(step, err)
		}
	}
	payload := s.talkPage().payload
	for n := 0; s.room == roomTalk && n < 8; n++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestOrderedTavernTalksWithoutMissionsKeepTheirOwnPages(t *testing.T) {
	dir := t.TempDir()
	files := maps.Clone(tavernQuestFiles)
	files["data/towns.toml"] = `[[tavern]]
chapter = 40
npc = 41
mission = 0
talk = "smugglers"
once = true

[[tavern]]
chapter = 40
npc = 41
mission = 0
order = -1
talk = "warning"
once = true
`
	files["dialogs/warning.toml"] = "[[node]]\nid = 1\nen = \"Stay away.\"\nru = \"Не подходи.\"\n"
	for name, s := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	f := tavernQuestFront(t, dir)
	c := f.Campaign.Value()
	graph := campaignGraphOf(c, c, mod.MissionData{}, nil)
	for _, pick := range []string{"row tavern 1 40 41 0", "row tavern 1 40 41 0 -1"} {
		if !slices.ContainsFunc(graph.Nodes, func(n ui.CampaignGraphNode) bool { return n.Pick == pick }) {
			t.Fatalf("the graph has no separate choice for %q", pick)
		}
	}
	f.Town.Won(30)
	for _, line := range []string{"Stay away.", "Smugglers took the ford."} {
		if page := hearTavernTalk(t, f, "NPC 41"); !bytes.Contains(page, []byte(line)) {
			t.Fatalf("got %q, want %q", page, line)
		}
		f = tavernQuestReload(t, f, dir)
	}
	if slices.ContainsFunc(f.Town.Offers(TownTavern), func(o TownOffer) bool { return o.NPC == 41 }) {
		t.Fatal("the tavern still offers a talk after both were heard")
	}
}

// A once tavern row with nothing to give waits for its win, plays its talk
// the first time it is opened and is seated no more; the played mark rides
// the mod mark, so a SAVE and LOAD neither seats it again nor loses it.
func TestAOnceTavernTalkPlaysOnceThroughSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	files := maps.Clone(tavernQuestFiles)
	files["data/towns.toml"] = "[[tavern]]\nchapter = 40\nnpc = 41\nmission = 0\nwhen = [{ won = 30 }]\ntalk = \"smugglers\"\nonce = true\n"
	for name, s := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	talker := func(f *FrontEnd) bool {
		return slices.ContainsFunc(f.Town.Offers(TownTavern), func(o TownOffer) bool { return o.NPC == 41 })
	}
	f := tavernQuestFront(t, dir)
	f.Town.Won(30)
	if f = tavernQuestReload(t, f, dir); f.Town.Chapter() != 40 || !talker(f) {
		t.Fatalf("chapter %d after the win of 30 and a LOAD: tavern %+v", f.Town.Chapter(), f.Town.Offers(TownTavern))
	}
	payload := hearTavernTalk(t, f, "NPC 41")
	if !bytes.Contains(payload, []byte("Smugglers took the ford.")) || bytes.Contains(payload, []byte("Reward")) {
		t.Fatalf("the once talk is %q", payload)
	}
	heard := modReportStore{"quest": {{Talk: "town 1 chapter 40 npc 41", Played: true}}}
	if talker(f) || !reflect.DeepEqual(f.Town.reports, heard) {
		t.Fatalf("after the talk: tavern %+v, reports %+v", f.Town.Offers(TownTavern), f.Town.reports)
	}
	s, label, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	if _, mark := savedMark(t, raw); !reflect.DeepEqual(mark.Reports, heard) {
		t.Fatalf("the mod mark holds reports %+v", mark.Reports)
	}
	if f = tavernQuestReload(t, f, dir); talker(f) || !reflect.DeepEqual(f.Town.reports, heard) {
		t.Fatalf("after SAVE and LOAD: tavern %+v, reports %+v", f.Town.Offers(TownTavern), f.Town.reports)
	}
}

// A tavern row of a mod hands out its mission by key in Plagat: it waits
// for its win and its global, plays its two-speaker talk with the reward,
// the taken mission stands on the world map and pays its gold when won; a
// second run takes it once, when its talk leaves the tavern, and its one
// main mission runs the mission out. A SAVE and LOAD in the town keeps both.
func TestATavernQuestByKeyTalksOnConditionsAndLasts(t *testing.T) {
	dir := t.TempDir()
	for name, s := range tavernQuestFiles {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	talker := func(f *FrontEnd) bool {
		return slices.ContainsFunc(f.Town.Offers(TownTavern), func(o TownOffer) bool { return o.NPC == 41 && o.Mission == 31 })
	}
	f := tavernQuestFront(t, dir)
	if talker(f) || len(f.Town.Offers(TownShop)) != 0 {
		t.Fatalf("chapter 30 offers the quest: tavern %+v shop %+v", f.Town.Offers(TownTavern), f.Town.Offers(TownShop))
	}
	c := f.Campaign.Value()
	graph := campaignGraphOf(c, c, runTownModsFor(t, "rom1-en", dir, "quest").Data.Missions, nil)
	if !slices.ContainsFunc(graph.Nodes, func(n ui.CampaignGraphNode) bool {
		return n.Kind == ui.GraphHandout && n.Place == ui.GraphInn && n.Number == 41 && n.Title == "Smugglers" && n.Payment == 250
	}) {
		t.Fatalf("the graph has no hand-out of NPC 41 with the quest's title and reward: %+v", graph.Nodes)
	}
	f.Town.Won(30)
	if f.Town.Chapter() != 40 || !talker(f) || slices.Contains(f.Town.Available(), 31) {
		t.Fatalf("chapter %d after the win of 30: tavern %+v, available %v", f.Town.Chapter(), f.Town.Offers(TownTavern), f.Town.Available())
	}
	f = tavernQuestReload(t, f, dir)
	if !talker(f) {
		t.Fatalf("after SAVE and LOAD the tavern offers %+v", f.Town.Offers(TownTavern))
	}
	payload := hearTavernTalk(t, f, "NPC 41")
	for _, want := range []string{"<part=1 npc=7>", "Smugglers took the ford.", "<part=2 npc=41>", "Drive them off.\r\nReward: 250"} {
		if !bytes.Contains(payload, []byte(want)) {
			t.Fatalf("the talk lacks %q: %q", want, payload)
		}
	}
	if !slices.Contains(f.Town.Available(), 31) || talker(f) {
		t.Fatalf("after the talk: available %v, tavern %+v", f.Town.Available(), f.Town.Offers(TownTavern))
	}
	point := worldMapEntryBuilder{assets: f.worldMapAssets(), in: &f.InstallResources}.record(
		worldMapEntry{place: partyPlace{id: 31}, point: "registry", text: "mission-files", payment: f.Town.campaignPayment(31), admission: "mission"})
	if !point.Enabled || point.Payment != 250 || point.Title == "" {
		t.Fatalf("the world map's record of 31: %+v", point)
	}
	f = tavernQuestReload(t, f, dir)
	gold := f.Town.Gold()
	if side, ok := f.Town.Won(31); !ok || !side || f.Town.Gold() != gold+250 {
		t.Fatalf("the win of 31: side %v accepted %v, gold %d after %d", side, ok, f.Town.Gold(), gold)
	}

	// The second run takes the quest and lets its one main mission pass.
	g := tavernQuestFront(t, dir)
	g.Town.Won(30)
	var quest TownOffer
	for _, o := range g.Town.Offers(TownTavern) {
		if o.NPC == 41 {
			quest = o
		}
	}
	if m, ok := g.Town.Take(TownTavern, quest.Index); !ok || m != 31 || !slices.Contains(g.Town.Available(), 31) || talker(g) {
		t.Fatalf("taking the quest: %d %v, available %v, tavern %+v", m, ok, g.Town.Available(), g.Town.Offers(TownTavern))
	}
	if side, ok := g.Town.Won(40); !ok || side {
		t.Fatalf("the win of 40: side %v accepted %v", side, ok)
	}
	g = tavernQuestReload(t, g, dir)
	if g.Town.Chapter() != 50 || talker(g) || slices.Contains(g.Town.Available(), 31) {
		t.Fatalf("chapter %d after the quest's lifetime: tavern %+v, available %v", g.Town.Chapter(), g.Town.Offers(TownTavern), g.Town.Available())
	}
}

// A mod's tavern quest is over once it is taken, its report names the person
// whose row could have given it, and a SAVE in the tavern keeps a quest just
// heard: a row that outlives its chapter is not offered again and its talker
// leaves, while an untaken row still stands in the next chapter; of two rows
// handing one mission out under opposite conditions the report names the one
// that holds, and a lone row its talk turned false keeps its face; a reply
// that takes its own row off the list registers the mission it queued, and
// leaving the tavern still ends as it did.
func TestATavernQuestTakenReportedAndSaved(t *testing.T) {
	t.Run("taken quest leaves", tavernQuestTakenLeaves)
	t.Run("report giver", tavernQuestReportGiver)
	t.Run("ordered report speakers", tavernQuestReportSpeakers)
	t.Run("save in the tavern", tavernQuestSaveInTavern)
}

// tavernQuestTakenLeaves: a tavern row that outlives its chapter (a `from`
// row, or a row with `lasts`) is seated in every chapter it stands in until
// its quest is won, so it sits there again once its quest is taken; a taken
// quest on the available list is not offered again and its talker leaves. An
// untaken row is still offered in the next chapter. A school row with `from`
// goes the same way.
func tavernQuestTakenLeaves(t *testing.T) {
	const quest = "mission = \"smugglers\"\nwhen = [{ won = 30 }]\ntalk = \"smugglers\"\n"
	// The scenario's shop row of mission 31 in chapter 30 stays switched off,
	// as tavernQuestFiles does: an open shop would take 31's record into
	// chapter 30 and run it out before chapter 50.
	const shopOff = "[[shop]]\ntown = 1\nchapter = 30\nmission = 31\noff = true\n\n"
	speaks := func(f *FrontEnd) bool {
		return slices.ContainsFunc(f.Town.Offers(TownTavern), func(o TownOffer) bool { return o.NPC == 41 && o.Mission == 31 })
	}
	hear := func(t *testing.T, f *FrontEnd) { hearTavernTalk(t, f, "NPC 41") }
	for _, tc := range []struct {
		name     string
		towns    string
		building TownBuilding
		mission  int
		seated   func(*FrontEnd) bool
		take     func(*testing.T, *FrontEnd)
	}{
		{"tavern from", shopOff + "[[tavern]]\ntown = 1\nfrom = 40\nnpc = 41\n" + quest, TownTavern, 31, speaks, hear},
		{"tavern lasts = 0", shopOff + "[[tavern]]\ntown = 1\nchapter = 40\nnpc = 41\n" + quest + "lasts = 0\n", TownTavern, 31, speaks, hear},
		{"tavern lasts = 2", shopOff + "[[tavern]]\ntown = 1\nchapter = 40\nnpc = 41\n" + quest + "lasts = 2\n", TownTavern, 31, speaks, hear},
		{"school from", "[[school]]\ntown = 1\nfrom = 40\nmission = 41\n", TownSchool, 41,
			func(f *FrontEnd) bool {
				return slices.ContainsFunc(f.Town.Offers(TownSchool), func(o TownOffer) bool { return o.Mission == 41 })
			},
			func(t *testing.T, f *FrontEnd) {
				for _, o := range f.Town.Offers(TownSchool) {
					if o.Mission != 41 {
						continue
					}
					if m, ok := f.Town.Take(TownSchool, o.Index); !ok || m != 41 {
						t.Fatalf("the school gave mission %d, ok %v; want 41", m, ok)
					}
					return
				}
				t.Fatal("the school offers no mission 41")
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := maps.Clone(tavernQuestFiles)
			files["data/towns.toml"] = tc.towns
			for name, s := range files {
				writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
			}

			// Untaken, the row still shows in the next chapter.
			g := tavernQuestFront(t, dir)
			g.Town.Won(30)
			if g.Town.Chapter() != 40 || !tc.seated(g) {
				t.Fatalf("chapter %d offers %+v, want the row in chapter 40", g.Town.Chapter(), g.Town.Offers(tc.building))
			}
			g.Town.Won(40)
			if g.Town.Chapter() != 50 || !tc.seated(g) || slices.Contains(g.Town.Available(), tc.mission) {
				t.Fatalf("untaken, chapter %d offers %+v and available %v, want mission %d's row still offered in chapter 50",
					g.Town.Chapter(), g.Town.Offers(tc.building), g.Town.Available(), tc.mission)
			}

			// Taken, it leaves, and the quest is on the available list.
			f := tavernQuestFront(t, dir)
			f.Town.Won(30)
			tc.take(t, f)
			if !slices.Contains(f.Town.Available(), tc.mission) || tc.seated(f) {
				t.Fatalf("after taking mission %d: available %v, offers %+v", tc.mission, f.Town.Available(), f.Town.Offers(tc.building))
			}
			f.Town.Won(40)
			if f.Town.Chapter() != 50 || tc.seated(f) || !slices.Contains(f.Town.Available(), tc.mission) {
				t.Fatalf("taken, chapter %d offers %+v and available %v, want mission %d's row gone from chapter 50",
					f.Town.Chapter(), f.Town.Offers(tc.building), f.Town.Available(), tc.mission)
			}
		})
	}
}

// tavernQuestReportGiver: two talk rows hand mission 31 out in chapter 40,
// the first while mod global 1 is 0 and the second while it is 1; a report of
// the mission names the person whose row's conditions hold now. A lone row
// whose own talk's reply set its global to another value loses its condition
// with the quest taken, and the report still names that row's person.
func tavernQuestReportGiver(t *testing.T) {
	dir := t.TempDir()
	files := maps.Clone(tavernQuestFiles)
	files["data/towns.toml"] = "[[tavern]]\nchapter = 40\nnpc = 41\nmission = \"smugglers\"\ntalk = \"smugglers\"\nwhen = [{ global = 1, cmp = 0, value = 0 }]\n\n" +
		"[[tavern]]\nchapter = 40\nnpc = 42\nmission = \"smugglers\"\ntalk = \"smugglers\"\nwhen = [{ global = 1, cmp = 0, value = 1 }]\n"
	for name, s := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	f := tavernQuestFront(t, dir)
	f.Town.Won(30)
	s := f.TownScreen().(*townScreen)
	for _, step := range []struct {
		bell  int32
		giver int
	}{{0, 41}, {1, 42}, {0, 41}} {
		f.Town.changeGlobal(f.Town.camp.Towns, "quest", mod.DialogueGlobal{ID: 1, Value: step.bell})
		if giver := reportGiverOf(chapterTownCampaign{s}.giverRows(), 31); giver != step.giver {
			t.Fatalf("with global 1 at %d the report of mission 31 has giver NPC %d, want NPC %d", step.bell, giver, step.giver)
		}
	}

	// The lone row: its own talk's take reply sets global 1 to another value
	// than its condition names, and it still gives the report its face.
	files["data/towns.toml"] = "[[tavern]]\nchapter = 40\nnpc = 41\nmission = \"smugglers\"\ntalk = \"smugglers\"\nwhen = [{ global = 1, cmp = 0, value = 3 }]\n"
	files["dialogs/smugglers.toml"] = "[[node]]\nid = 1\nspeaker = 7\nen = \"Smugglers took the ford.\"\n\n" +
		"[[reply]]\nen = \"I will.\"\ntake = true\nset = [{ global = 1, value = 9 }]\n\n" +
		"[[reply]]\nen = \"No.\"\n"
	dir = t.TempDir()
	for name, data := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(data))
	}
	f = tavernQuestFront(t, dir)
	f.Town.Won(30)
	s, _ = openQuestTalk(t, f)
	s.ChooseTownReply(1)
	if !slices.Contains(f.Town.Available(), 31) || slices.ContainsFunc(f.Town.Offers(TownTavern), func(o TownOffer) bool { return o.NPC == 41 }) {
		t.Fatalf("after the take reply: available %v, tavern offers %+v", f.Town.Available(), f.Town.Offers(TownTavern))
	}
	if giver := reportGiverOf(chapterTownCampaign{s}.giverRows(), 31); giver != 41 {
		t.Fatalf("the report of the taken quest has giver NPC %d, want the lone row's NPC 41", giver)
	}
}

func tavernQuestReportSpeakers(t *testing.T) {
	files := speakerRowFiles(t, color.RGBA{R: 200, A: 255})
	files["data/speakers.toml"] += "\n[[speaker]]\nid = 20001\nname = \"Ben\"\npicture = \"assets/speakers/ben.png\"\nfigure = \"HeroFighter\"\n"
	files["assets/speakers/ben.png"] = speakerRowPicture(t, color.RGBA{B: 200, A: 255})
	const row = "[[tavern]]\ntown = 1\nchapter = 40\nnpc = 41\nmission = \"smugglers\"\ntalk = \"smugglers\"\nlasts = 0\n"
	files["data/towns.toml"] = "[[shop]]\ntown = 1\nchapter = 30\nmission = 31\noff = true\n\n" +
		row + "order = 1\nspeaker = 20000\nwhen = [{ global = 1, cmp = 0, value = 0 }]\n\n" +
		row + "order = 2\nspeaker = 20001\nwhen = [{ global = 1, cmp = 0, value = 1 }]\n"
	for _, step := range []struct {
		take, report               int32
		speaker, giver, reportTown int
	}{{1, 1, 20001, 20001, 1}, {0, 0, 20000, 20000, 1}, {1, 2, 20001, 20000, 1}, {1, 1, 20001, 20001, 2}} {
		f := speakerRowFront(t, t.TempDir(), files)
		f.Town.Won(30)
		f.Town.changeGlobal(f.Town.camp.Towns, "quest", mod.DialogueGlobal{ID: 1, Value: step.take})
		talk := hearTavernTalk(t, f, "NPC 41")
		if !bytes.Contains(talk, fmt.Appendf(nil, "<part=2 npc=%d>", step.speaker)) || !slices.Contains(f.Town.Available(), 31) {
			t.Fatalf("global %d: want speaker %d to give mission 31, got %q and available %v", step.take, step.speaker, talk, f.Town.Available())
		}
		if side, ok := f.Town.Won(31); !ok || !side {
			t.Fatalf("win of mission 31: side %v accepted %v", side, ok)
		}
		f.Town.changeGlobal(f.Town.camp.Towns, "quest", mod.DialogueGlobal{ID: 1, Value: step.report})
		s := f.TownScreen().(*townScreen)
		f.Town.id = step.reportTown
		giver := reportGiverOf(chapterTownCampaign{s}.giverRows(), 31)
		payload, _, ok := s.reportTalk(reportRow(31, "debrief"), giver)
		if !ok || !bytes.Contains(payload, fmt.Appendf(nil, "<part=2 npc=%d>", step.giver)) {
			t.Fatalf("town %d, global %d after the win: report giver %d, want %d on page two, got %q", step.reportTown, step.report, giver, step.giver, payload)
		}
	}
}

// tavernQuestSaveInTavern: a talk with replies and no take reply queues its
// mission, and its single reply sets a global that turns its own row's
// condition false. The reply registers the mission at once, so a SAVE made in
// the tavern holds it and the LOAD still offers neither the row nor a lost
// quest. So does a reply of another talk whose global takes the first talk's
// row off the list. A second talk whose row still shows waits in the queue,
// and leaving the tavern registers the queue as before: both quests taken and
// the last one heard selected.
func tavernQuestSaveInTavern(t *testing.T) {
	dir := t.TempDir()
	files := maps.Clone(tavernQuestFiles)
	files["data/towns.toml"] = "[[tavern]]\nchapter = 40\nnpc = 41\nmission = \"smugglers\"\nwhen = [{ won = 30 }, { global = 1, cmp = 0, value = 3 }]\ntalk = \"smugglers\"\n\n" +
		"[[tavern]]\nchapter = 40\nnpc = 42\nmission = 41\ntalk = \"smugglers\"\n"
	files["dialogs/smugglers.toml"] = "[[node]]\nid = 1\nspeaker = 7\nen = \"Smugglers took the ford.\"\n\n" +
		"[[reply]]\nen = \"Later.\"\nset = [{ global = 1, value = 1 }]\n\n" +
		"[[reply]]\nen = \"No.\"\n"
	for name, s := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(s))
	}
	seated := func(f *FrontEnd, npc, mission int) bool {
		return slices.ContainsFunc(f.Town.Offers(TownTavern), func(o TownOffer) bool { return o.NPC == npc && o.Mission == mission })
	}

	// The SAVE is made in the tavern, after the reply and before the visit ends.
	f := tavernQuestFront(t, dir)
	f.Town.Won(30)
	s, _ := openQuestTalk(t, f)
	if !slices.Contains(queuedInnMissions(s), 31) || slices.Contains(f.Town.Available(), 31) {
		t.Fatalf("after the talk opens: inn queue %v, available %v", queuedInnMissions(s), f.Town.Available())
	}
	s.ChooseTownReply(1)
	if !slices.Contains(f.Town.Available(), 31) || seated(f, 41, 31) {
		t.Fatalf("after the reply: available %v, tavern offers %+v", f.Town.Available(), f.Town.Offers(TownTavern))
	}
	f = tavernQuestReload(t, f, dir)
	if !slices.Contains(f.Town.Available(), 31) || seated(f, 41, 31) {
		t.Fatalf("after SAVE and LOAD in the tavern: available %v, tavern offers %+v", f.Town.Available(), f.Town.Offers(TownTavern))
	}

	// Leaving the tavern registers the queue as it did, the talk heard last
	// selected.
	g := tavernQuestFront(t, dir)
	g.Town.Won(30)
	s, app := openQuestTalk(t, g)
	s.ChooseTownReply(1)
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"TAVERN", "NPC 42"} {
		if err := app.HeadlessActivate(step); err != nil {
			t.Fatal(step, err)
		}
	}
	s.ChooseTownReply(1)
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(g.Town.Available(), 31) || !slices.Contains(g.Town.Available(), 41) ||
		g.Town.selectedMission() != 41 || len(queuedInnMissions(s)) != 0 {
		t.Fatalf("after leaving the tavern: available %v, selected mission %d, inn queue %v",
			g.Town.Available(), g.Town.selectedMission(), queuedInnMissions(s))
	}

	// Another talk's reply sets a global that takes talk A's row off the list:
	// A's queued mission is registered too, and the SAVE holds it.
	dir = t.TempDir()
	files = maps.Clone(tavernQuestFiles)
	files["data/globals.toml"] = "[[global]]\nid = 1\nname = \"bell\"\n"
	files["data/towns.toml"] = "[[tavern]]\nchapter = 40\nnpc = 41\nmission = \"smugglers\"\nwhen = [{ won = 30 }, { global = 1, cmp = 0, value = 0 }]\ntalk = \"smugglers\"\n\n" +
		"[[tavern]]\nchapter = 40\nnpc = 42\nmission = 0\ntalk = \"bell\"\n"
	files["dialogs/bell.toml"] = "[[node]]\nid = 1\nspeaker = 7\nen = \"The bell rings.\"\n\n" +
		"[[reply]]\nen = \"Ring it.\"\nset = [{ global = 1, value = 1 }]\n\n" +
		"[[reply]]\nen = \"No.\"\n"
	for name, data := range files {
		writeFileAll(t, filepath.Join(dir, "quest", filepath.FromSlash(name)), []byte(data))
	}
	f = tavernQuestFront(t, dir)
	f.Town.Won(30)
	s, app = openQuestTalk(t, f)
	for n := 0; s.room == roomTalk && n < 8; n++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Contains(queuedInnMissions(s), 31) || slices.Contains(f.Town.Available(), 31) {
		t.Fatalf("after hearing NPC 41: inn queue %v, available %v", queuedInnMissions(s), f.Town.Available())
	}
	if err := app.HeadlessActivate("NPC 42"); err != nil {
		t.Fatal(err)
	}
	s.ChooseTownReply(1)
	if !slices.Contains(f.Town.Available(), 31) || seated(f, 41, 31) {
		t.Fatalf("after NPC 42's reply: available %v, tavern offers %+v", f.Town.Available(), f.Town.Offers(TownTavern))
	}
	f = tavernQuestReload(t, f, dir)
	if !slices.Contains(f.Town.Available(), 31) || seated(f, 41, 31) {
		t.Fatalf("after SAVE and LOAD in the tavern: available %v, tavern offers %+v", f.Town.Available(), f.Town.Offers(TownTavern))
	}
}
