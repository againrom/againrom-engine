package game

import (
	"bytes"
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
func tavernQuestFront(t *testing.T, dir string) *FrontEnd {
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
// second run leaves it unwon until its one main mission runs out, when the
// talk and the mission are gone. A SAVE and LOAD in the town keeps both.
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
	if m, ok := g.Town.Take(TownTavern, quest.Index); !ok || m != 31 || !slices.Contains(g.Town.Available(), 31) {
		t.Fatalf("taking the quest: %d %v, available %v", m, ok, g.Town.Available())
	}
	if side, ok := g.Town.Won(40); !ok || side {
		t.Fatalf("the win of 40: side %v accepted %v", side, ok)
	}
	g = tavernQuestReload(t, g, dir)
	if g.Town.Chapter() != 50 || talker(g) || slices.Contains(g.Town.Available(), 31) {
		t.Fatalf("chapter %d after the quest's lifetime: tavern %+v, available %v", g.Town.Chapter(), g.Town.Offers(TownTavern), g.Town.Available())
	}
}
