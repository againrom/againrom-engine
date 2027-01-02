package game

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func TestInnConditionsThroughTownSave(t *testing.T) {
	const src = "[[inn]]\ntopic = 31\nnpc = 2108\nfrom = 30\nwon = [10, 20]\nzero = []\n"
	_, offers, err := mod.ParseTowns("inn", mod.TownsFile, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	front := func() *FrontEnd {
		f, _, _ := secondModFront(t, 2108)
		f.Table = secondDollTable()
		if _, err := f.SetModTowns(mod.TownData{Offers: offers}); err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, tc := range []struct {
		stage, ten, twenty, own int32
		show                    bool
	}{
		{20, 1, 1, 0, false}, {30, 0, 1, 0, false}, {30, 1, 0, 0, false},
		{30, 1, 1, 0, true}, {40, 1, 1, 0, true}, {40, 1, 1, 1, false},
	} {
		f := front()
		if _, ok, err := f.RestoreOriginal(secondTownSave(t)); err != nil || !ok {
			t.Fatal(ok, err)
		}
		c := f.Town.second
		c.current, c.available = partyPlace{placeTown, 2}, []partyPlace{{placeTown, 2}}
		c.bank[768], c.bank[906], c.bank[916], c.bank[927] = tc.stage, tc.ten, tc.twenty, tc.own
		check := func(f *FrontEnd) {
			t.Helper()
			screen := f.TownScreen().(*townScreen)
			c := (destinationTownCampaign{t: screen}).bank()
			o, ok := c.innWord(2108)
			if shown := ok && o.topic == 31; shown != tc.show {
				t.Fatalf("%+v: shown %t", tc, shown)
			}
		}
		check(f)
		s, label, err := f.Snapshot(false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		cold := front()
		if _, ok, err := cold.RestoreOriginal(raw); err != nil || !ok {
			t.Fatal(ok, err)
		}
		check(cold)
	}
}

func innEditor(t *testing.T, dir string) *mapInspectionEdits {
	t.Helper()
	x := contextInspector(t)
	x.font = alphabetFont()
	for _, name := range base.RequiredArchives() {
		path := filepath.Join(x.archives.Root, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			writeFileAll(t, path, synth.Archive(nil))
		}
	}
	writeFileAll(t, filepath.Join(x.archives.Root, "world.res"),
		synth.Archive([]synth.File{{Path: "data/itemname.bin", Data: []byte{1}}}))
	x.archives.Base.Profile, _ = base.Find(base.ROM2EN)
	background := synth.BMP24(image.NewRGBA(image.Rect(0, 0, 640, 480)))
	for _, key := range []string{"main/graphics/global.map/gmap.bmp", "main/graphics/global.map/umoir.bmp"} {
		x.archives.Containers.Overlay(key, func() ([]byte, error) { return background, nil })
	}
	// The third town's square has a mask; its other pictures do not read.
	mask := image.NewPaletted(image.Rect(0, 0, 640, 480), synth.GrayRamp())
	copy(mask.Pix, []byte{80, 96, 128, 144, 160})
	for _, key := range shippedTownArtKeys(secondTownDescription(3)) {
		b := []byte{0}
		if strings.HasSuffix(key, "/townmask.bmp") {
			b = synth.BMP8(mask)
		}
		x.archives.Containers.Overlay(key, func() ([]byte, error) { return b, nil })
	}
	var db synth.DataBin
	x.archives.Containers.Overlay("world/data/data.bin", func() ([]byte, error) { return db.Bytes(), nil })
	x.archives.Containers.Overlay("world/data/itemname.pkt", func() ([]byte, error) { return make([]byte, 9), nil })
	x.archives.Containers.Overlay(secondTownText, func() ([]byte, error) {
		return []byte("#npc2108talk31\r\n<part=1 npc=2108>\r\nOld words.\r\n#other\r\nKeep.\r\n"), nil
	})
	withSpeakerRecords(t, x, 2108, 4321)
	x.Maps = []MapEntry{{Source: "30.alm", FromArchive: true}}
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	if x.mod.contextIssue != "" {
		t.Fatal(x.mod.contextIssue)
	}
	s := x.modHost().(*mapInspectionEdits)
	if err := s.prepareWorkspace(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestInnTownsPageEditsTalkAndSwitchesOff(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "inn", "# Inn rows.\n")
	dir := filepath.Join(root, "inn")
	writeFileAll(t, filepath.Join(dir, "assets", "towns", "port.json"),
		bytes.ReplaceAll(rom2Town3JSON, []byte(`"required": true`), []byte(`"required": false`)))
	writeFileAll(t, filepath.Join(dir, "assets", "towns", "broken.json"), []byte("{}"))
	s := innEditor(t, dir)
	prefix := townsOfferName(town.OfferKey{Table: town.InnTable, NPC: 2108, Topic: 31})
	if got := townsField(t, s, prefix+"talk.en").TextValue; got != "Old words." {
		t.Fatal(got)
	}
	before := workspaceBytes(s.workspace)
	setTowns(t, s, prefix+"npc", "4321")
	moved := townsOfferName(town.OfferKey{Table: town.InnTable, NPC: 4321, Topic: 31})
	file, _ := talkFile(s.workspace.Project, "en", secondTownText)
	src := s.workspace.Project.Files[file]
	if got := string(talkPart(src, secondTalkKey(4321, 31))); got != "<part=1 npc=2108>\r\nOld words.\r\n" || string(talkPart(src, "other")) != "Keep.\r\n" {
		t.Fatalf("moved section or neighbour changed: %q", src)
	}
	if f := townsField(t, s, moved+"talk.warning"); f.Note != ui.NoteWarning || !strings.Contains(f.TextValue, "files/ru/"+secondTownText) || !strings.Contains(f.TextValue, secondTalkKey(4321, 31)) {
		t.Fatalf("missing translation warning: %+v", f)
	}
	setTowns(t, s, moved+"npc", "2108")
	if _, held := talkFile(s.workspace.Project, "en", secondTownText); held {
		t.Fatal("round trip left a copy of the town text")
	}
	for range 2 {
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatal("undo changed the original workspace")
	}
	setTowns(t, s, "town.2.name.en", "Harbor")
	setTowns(t, s, "town.2.brief.en", "A quiet port.")
	setTowns(t, s, "town.2.x", "333")
	setTowns(t, s, "town.2.y", "267")
	setTowns(t, s, "town.2.description", "rom2-town3")
	for value, want := range map[string]string{
		"assets/towns/absent.json": "the file assets/towns/absent.json is not in the mod folder",
		"assets/towns/broken.json": "assets/towns/broken.json cannot be the square and rooms of this town",
		"rom1":                     "rom1 is no square of this game",
	} {
		pageRefused(t, s, ui.ModTownsScope, "town.2.description", value, want)
	}
	setTowns(t, s, "town.2.description", "assets/towns/port.json")
	path := filepath.Join(t.TempDir(), "lamp.png")
	writeFramePNG(t, path, image.NewRGBA(image.Rect(0, 0, 9, 12)))
	setTowns(t, s, "town.2.picture", path)
	setTowns(t, s, prefix+"talk.en", "The new words.")
	setTowns(t, s, prefix+"drop", "")
	setTowns(t, s, "add", "4321")
	newKey := townsOfferName(town.OfferKey{Table: town.InnTable, NPC: 4321, Topic: 0})
	setTowns(t, s, newKey+"talk.en", "Added words.")
	setTowns(t, s, newKey+"stages", "20, 30")
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	again := innEditor(t, dir)
	for key, want := range map[string]string{"x": "333", "y": "267", "description": "assets/towns/port.json", "picture": "assets/towns/lamp.png"} {
		if got := townsField(t, again, "town.2."+key).TextValue; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if name, brief := townsField(t, again, "town.2.name.en").TextValue, townsField(t, again, "town.2.brief.en").TextValue; name != "Harbor" || brief != "A quiet port." {
		t.Fatalf("reopened town 2: %q, %q", name, brief)
	}
	if got := townsField(t, again, newKey+"talk.en").TextValue; got != "Added words." {
		t.Fatal(got)
	}
	if !townsField(t, again, prefix+"drop").Action {
		t.Fatal("missing switch on")
	}
	files := tree(t, dir)
	if !strings.Contains(files["files/en/"+secondTownText], "#other\r\nKeep.\r\n") {
		t.Fatal("lost neighbour")
	}
	_, rows, err := mod.ParseTowns("inn", mod.TownsFile, []byte(files[mod.TownsFile]))
	if err != nil || len(rows) != 2 || !rows[0].Off || rows[1].Table != town.InnTable || !slices.Equal(rows[1].Row.Stages, []int{20, 30}) {
		t.Fatal(rows, err)
	}
}

func TestInnGraphEditsHandoutAndReopens(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "inn", "# The inn.\n[[inn]]\ntopic = 31\nnpc = 2108\nstages = [30]\n")
	dir := filepath.Join(root, "inn")
	s := innEditor(t, dir)
	pick := rowPick(town.OfferKey{Table: town.InnTable, NPC: 2108, Topic: 31})
	node := func(s *mapInspectionEdits) ui.CampaignGraphNode {
		t.Helper()
		p := s.CampaignGraph()
		i := slices.IndexFunc(p.Nodes, func(n ui.CampaignGraphNode) bool { return n.Pick == pick })
		if i < 0 {
			t.Fatalf("missing %s (unread %t)", pick, p.Unread)
		}
		return p.Nodes[i]
	}
	node(s)
	if _, err := s.SetWorkspaceField("handout", "select", pick); err != nil {
		t.Fatal(err)
	}
	for _, edit := range [][2]string{{"from", "1"}, {"won", "10, 20"}} {
		before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
		if _, err := s.SetWorkspaceField("handout", edit[0], edit[1]); err != nil {
			t.Fatal(err)
		}
		if !node(s).FlowMark || len(s.undoWorkspace) != steps+1 {
			t.Fatal("missing mark or undo step")
		}
		if _, err := s.Undo(); err != nil || !bytes.Equal(workspaceBytes(s.workspace), before) {
			t.Fatal("undo", err)
		}
		if _, err := s.Redo(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	again := innEditor(t, dir)
	if !node(again).FlowMark {
		t.Fatal("reopened without mark")
	}
	src := tree(t, dir)[mod.TownsFile]
	_, rows, err := mod.ParseTowns("inn", mod.TownsFile, []byte(src))
	if err != nil || !strings.HasPrefix(src, "# The inn.") || len(rows) != 1 || rows[0].Row.From != 30 || !slices.Equal(rows[0].Row.Stated(town.FormWon), []town.OfferCondition{{Won: 10, Form: town.FormWon}, {Won: 20, Form: town.FormWon}}) {
		t.Fatal(src, err)
	}
}

// An inn row names its mission by a mission row's key, which gives the row its
// topic and kind, and a talk with nothing to give plays once. The two editor
// pages show both keys, a renumbered mission keeps its word in the file, and
// what the row may not state is refused at its line.
func TestAnInnRowNamesItsMissionByKeyAndPlaysOnce(t *testing.T) {
	missions := mod.MissionData{Missions: []mod.Mission{{Mod: "inn", Key: "jetty", Number: 33}, {Mod: "inn", Key: "pier", Number: 35}}}
	read := func(src string) ([]mod.OfferRecord, error) {
		_, rows, err := mod.ParseTowns("inn", mod.TownsFile, []byte(src))
		if err == nil {
			err = mod.NumberOffers("inn", mod.TownsFile, missions, rows)
		}
		if err == nil {
			_, _, err = layerTownBook(townBooks["rom2"], mod.TownData{Offers: rows}, Campaign{}, nil, nil, modTownInstall{})
		}
		return rows, err
	}
	rows, err := read("[[inn]]\nmission = \"jetty\"\nnpc = 4321\n[[inn]]\nmission = \"pier\"\nnpc = 4321\nkind = 3\n" +
		"[[inn]]\nmission = 37\nnpc = 4321\n[[inn]]\ntopic = 39\nnpc = 2110\ntalk = \"song\"\nonce = true\n")
	if err != nil || len(rows) != 4 {
		t.Fatal(rows, err)
	}
	for i, n := range []int{33, 35, 37} {
		if r := rows[i].Row; r.Topic != n || r.Kind != town.OfferMission || rows[i].Key() != (town.OfferKey{Table: town.InnTable, Topic: n, NPC: 4321}) {
			t.Fatalf("mission %d: %+v", n, r)
		}
	}
	if got := (mod.TownData{Offers: rows}).HandedOut(); !slices.Equal(got, []int{33, 35, 37}) || !rows[3].Row.Once {
		t.Fatal("handed out", got, rows[3].Row)
	}
	_, off, err := mod.ParseTowns("inn", mod.TownsFile, []byte("[[inn]]\nmission = \"jetty\"\nnpc = 4321\noff = true\n"))
	if err == nil {
		err = mod.NumberOffers("inn", mod.TownsFile, missions, off)
	}
	if err != nil || !off[0].Off || off[0].Key().Topic != 33 {
		t.Fatal("off by its mission", off, err)
	}
	for _, bad := range []struct{ src, want string }{
		{"topic = 33\nmission = \"jetty\"\nnpc = 4321\n", "data/towns.toml:2: [[inn]] states both topic and mission; mission gives the topic, leave topic out"},
		{"mission = 33\nnpc = 4321\nkind = 0\n", "data/towns.toml:4: [[inn]] states mission with kind 0; write kind = 3 or leave kind out"},
		{"mission = 0\nnpc = 4321\n", "data/towns.toml:2: mission is 0; use 1 to"},
		{"mission = \"A pier\"\nnpc = 4321\n", `data/towns.toml:2: mission "A pier" is not a mission row key`},
		{"npc = 4321\nmission = \"ford\"\n", `data/towns.toml:3: mission "ford" is not the key of a mission row of mod "inn"`},
		{"mission = \"jetty\"\nnpc = 4321\noff = true\nstages = [30]\n", "stands alone"},
		{"mission = \"jetty\"\nnpc = 4321\n[[inn]]\nmission = 33\nnpc = 4321\n", "data/towns.toml:4: topic 33 npc 4321 is named again; its first table is at line 1"},
		{"topic = 33\nnpc = 4321\nkind = 3\n[[inn]]\nmission = \"jetty\"\nnpc = 4321\n", "data/towns.toml:5: topic 33 npc 4321 is named again"},
		{"mission = \"jetty\"\nnpc = 4321\ntalk = \"song\"\nonce = true\n", "once is stated on a row that gives mission 33"},
		{"topic = 140\nnpc = 4321\nonce = true\n", "once is stated on a row without a talk"},
		{"topic = 140\nnpc = 4321\nonce = 1\n", "data/towns.toml:4: once must be true or false"},
	} {
		if _, err := read("[[inn]]\n" + bad.src); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%q: %v, want %q", bad.src, err, bad.want)
		}
	}

	root := t.TempDir()
	const src = `# The jetty.
[[inn]]
mission = "jetty"
npc     = 4321
town    = 2
stages  = [30]
talk    = "song"

[[inn]]
topic   = 140
npc     = 4321
talk    = "song"
once    = true
`
	writeInnMod(t, root, "inn", src)
	dir := filepath.Join(root, "inn")
	writeFileAll(t, filepath.Join(dir, "maps", "jetty.alm"), secondMissionMap(128, 128))
	writeFileAll(t, filepath.Join(dir, "dialogs", "song.toml"), []byte("[[node]]\nid = 1\nen = \"La.\"\nru = \"La.\"\n"))
	writeFileAll(t, filepath.Join(dir, "data", "missions.toml"), []byte(`[[mission]]
kind      = "campaign"
key       = "jetty"
number    = 33
map       = "maps/jetty.alm"
map-point = { point = [300, 300], rect = [290, 290, 20, 20] }
`))
	at := func(topic int) string {
		return townsOfferName(town.OfferKey{Table: town.InnTable, NPC: 4321, Topic: topic})
	}
	shows := func(s *mapInspectionEdits, number int) {
		t.Helper()
		if key, plays := townsField(t, s, at(number)+"missionkey"), townsField(t, s, at(140)+"once"); key.Value != int64(number) || plays.Value != 1 {
			t.Fatalf("the Towns page shows %d and %d", key.Value, plays.Value)
		}
		for topic, want := range map[int]map[string]int64{number: {"missionkey": int64(number), "once": 0}, 140: {"missionkey": 0, "once": 1}} {
			if _, err := s.SetWorkspaceField("handout", "select", rowPick(town.OfferKey{Table: town.InnTable, NPC: 4321, Topic: topic})); err != nil {
				t.Fatal(err)
			}
			held := map[string]int64{}
			for _, f := range s.handoutFields() {
				held[f.Key] = f.Value
			}
			for key, value := range want {
				if got, ok := held[key]; !ok || got != value {
					t.Fatalf("the hand-out of topic %d shows %s %d (%t), want %d", topic, key, got, ok, value)
				}
			}
			for _, key := range []string{"lasts", "order"} {
				if _, ok := held[key]; !ok {
					t.Fatalf("the hand-out of topic %d does not show %s", topic, key)
				}
			}
		}
	}
	s := innEditor(t, dir)
	shows(s, 33)
	pageRefused(t, s, ui.ModTownsScope, at(33)+"once", "1", "once is stated on a row that gives mission 33")
	setTowns(t, s, at(33)+"missionkey", "0")
	setTowns(t, s, at(33)+"missionkey", "33")
	setTowns(t, s, at(140)+"once", "0")
	setTowns(t, s, at(140)+"once", "1")
	// A renumbered mission takes its row along, and the file keeps the word.
	if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		if err := s.references(w).moveMission(33, 35); err != nil {
			return err
		}
		w.Project.Missions[0].Number = 35
		_, err := s.missionDraft(w)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, dir)[mod.TownsFile]; got != src {
		t.Fatalf("the saved towns file:\n%s", got)
	}
	shows(innEditor(t, dir), 35)
}

// Jobs of one NPC record take turns by their order: over a talk heard, a job
// taken or won and a condition that fails; `lasts` ends an offer and takes its
// job off the map at the departure that moves the stage. The editor shows and
// writes both keys, and what a row may not state is refused.
func TestInnJobsTakeTurnsAndLastATerm(t *testing.T) {
	layer := func(src string) (*townBook, error) {
		_, rows, err := mod.ParseTowns("inn", mod.TownsFile, []byte(src))
		if err != nil {
			return nil, err
		}
		book, _, err := layerTownBook(townBooks["rom2"], mod.TownData{Offers: rows}, Campaign{}, nil, nil, modTownInstall{})
		return book, err
	}
	const job = "[[inn]]\nkind = 3\nnpc = 4321\ntopic = "
	for _, tc := range []struct{ src, want string }{
		{job + "33\norder = 65\n", "order 65 is outside the range -64 to 64"},
		{job + "33\norder = 1\nstages = [30, 40]\n" + job + "35\norder = 1\nfrom = 40\n", "order 1 is taken by the row topic 33 npc 4321"},
		{job + "33\norder = 1\ntown = 2\n" + job + "35\norder = 1\n", "order 1 is taken by the row"},
		{job + "33\norder = 1\ntown = 2\n" + job + "35\norder = 1\ntown = 3\n", ""},
		{job + "33\norder = 1\nstages = [30, 40]\n" + job + "35\norder = 1\nstages = [50]\n", ""},
		{job + "33\norder = 1\nstages = [30]\n" + job + "35\norder = 1\nafter = 30\n", ""},
		{job + "33\nstages = [30]\n" + job + "35\nstages = [30]\n", ""},
		{job + "33\nlasts = 1\n", "lasts is stated on a row that does not name one stage"},
		{job + "33\nlasts = 1\nstages = [30, 40]\n", "lasts is stated on a row that does not name one stage"},
		{job + "33\nlasts = 0\nfrom = 30\n", "lasts is stated on a row that does not name one stage"},
		{"[[inn]]\ntopic = 30\nnpc = 22\nlasts = 2\n", "lasts 2 is stated on mission 30, whose win moves the campaign on"},
		{"[[inn]]\ntopic = 30\nnpc = 22\nlasts = 0\n", ""},
	} {
		if _, err := layer(tc.src); tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%q: %v, want %q", tc.src, err, tc.want)
		}
	}

	book, err := layer("[[inn]]\ntopic = 140\nnpc = 4321\ntalk = \"song\"\nonce = true\norder = -1\n" +
		job + "39\nglobal = { id = 3, cmp = 0, value = 1 }\n" +
		job + "33\norder = 1\nstages = [30]\nlasts = 1\n" +
		job + "35\norder = 2\nwon = [36]\n" +
		job + "37\norder = 3\nstages = [30, 40]\n" +
		"[[inn]]\ntopic = 141\nnpc = 4322\nkind = 0\n[[inn]]\ntopic = 142\nnpc = 4322\nkind = 0\n")
	if err != nil {
		t.Fatal(err)
	}
	c := innAt(2, 30, nil)
	c.campaign = &CampaignSession{Town: &Town{}}
	c.bindRows(book)
	topics := func(npc int) []int {
		var out []int
		for _, o := range c.pageOptions() {
			if o.npc == npc && o.speaker() {
				out = append(out, o.topic)
			}
		}
		return out
	}
	seated := func(when string, want ...int) {
		t.Helper()
		if got := topics(4321); !slices.Equal(got, want) {
			t.Fatalf("%s: npc 4321 speaks of %v, want %v", when, got, want)
		}
		if got := topics(4322); !slices.Equal(got, []int{141, 142}) {
			t.Fatalf("%s: npc 4322 without an order speaks of %v", when, got)
		}
	}
	take := func() {
		t.Helper()
		word, ok := c.innWord(4321)
		if !ok {
			t.Fatal("no seat to take a job from")
		}
		c.innShown = c.pageOptions()
		c.talkTo(word)
		if now := c.pageOptions(); !slices.Equal(now, c.innShown) && !c.staleInnSeats(now) {
			t.Fatal("a click may still reach the seat that left")
		}
	}
	c.enterInn()
	seated("at entry", 140)
	song := slices.IndexFunc(c.offers, func(r town.OfferRow) bool { return r.Topic == 140 })
	c.campaign.Town.hearOnce(town.InnTable, c.offers[song])
	seated("the talk is heard and the first job's condition fails", 33)
	take()
	seated("33 is taken and 35 waits for a win", 37)
	c.globals = globalReader{store: offerFameStore("inn", 1), declared: fameGlobal("inn", 0)}
	seated("the condition holds", 39)
	take()
	seated("39 is taken", 37)
	take()
	seated("every job is taken in this visit", 37)
	c.enterInn()
	seated("the next visit")
	c.bank[896+36] = 1
	c.enterInn()
	seated("36 is won", 35)
	c.bank[896+35] = 1
	c.enterInn()
	seated("35 is won")

	c.available = append(c.available, secondMission(30), secondMission(31))
	c.current = secondMission(30)
	c.completeBank(c.bank)
	if c.bank[768] != 40 || c.has(secondMission(33)) || !c.has(secondMission(31)) || !c.has(secondMission(37)) || !c.has(secondMission(39)) {
		t.Fatalf("at stage %d the map holds %v", c.bank[768], c.available)
	}
	// The restore of the original's list brings no ended job back.
	c.available = append(c.available, secondMission(33))
	c.current, c.bank[775] = secondMission(39), 1
	c.completeBank(c.bank)
	if c.bank[768] != 40 || c.has(secondMission(33)) || !c.has(secondMission(31)) || !c.has(secondMission(37)) {
		t.Fatalf("after the restore the map holds %v", c.available)
	}

	root := t.TempDir()
	writeInnMod(t, root, "inn", `# Two talks.
[[inn]]
topic  = 140
npc    = 4321
stages = [30]
talk   = "song"

[[inn]]
topic  = 141
npc    = 4321
stages = [30]
talk   = "song"
`)
	dir := filepath.Join(root, "inn")
	writeFileAll(t, filepath.Join(dir, "dialogs", "song.toml"), []byte("[[node]]\nid = 1\nen = \"La.\"\nru = \"La.\"\n"))
	key := func(topic int) town.OfferKey {
		return town.OfferKey{Table: town.InnTable, NPC: 4321, Topic: topic}
	}
	at := func(topic int) string { return townsOfferName(key(topic)) }
	shows := func(s *mapInspectionEdits, topic int, order, lasts string) {
		t.Helper()
		if o, l := townsField(t, s, at(topic)+"order").TextValue, townsField(t, s, at(topic)+"lasts").TextValue; o != order || l != lasts {
			t.Fatalf("the Towns page shows order %q and lasts %q of topic %d, want %q and %q", o, l, topic, order, lasts)
		}
		if _, err := s.SetWorkspaceField("handout", "select", rowPick(key(topic))); err != nil {
			t.Fatal(err)
		}
		held := map[string]string{}
		for _, f := range s.handoutFields() {
			held[f.Key] = f.TextValue
		}
		if _, more := held["more"]; more || held["order"] != order || held["lasts"] != lasts {
			t.Fatalf("the hand-out of topic %d shows %q, want order %q and lasts %q", topic, held, order, lasts)
		}
	}
	saved := func(s *mapInspectionEdits) []mod.OfferRecord {
		t.Helper()
		if _, err := s.SaveIntoMod(); err != nil {
			t.Fatal(err)
		}
		_, rows, err := mod.ParseTowns("inn", mod.TownsFile, []byte(tree(t, dir)[mod.TownsFile]))
		if err != nil || len(rows) != 2 {
			t.Fatal(rows, err)
		}
		return rows
	}
	s := innEditor(t, dir)
	shows(s, 140, "0", "")
	setTowns(t, s, at(140)+"order", "1")
	pageRefused(t, s, ui.ModTownsScope, at(141)+"order", "1", "order 1 is taken by the row")
	setTowns(t, s, at(141)+"order", "2")
	setTowns(t, s, at(140)+"lasts", "1")
	rows := saved(s)
	if a, b := rows[0].Row, rows[1].Row; a.Order != 1 || a.Lasts != 1 || b.Order != 2 || b.Lasts != 0 {
		t.Fatalf("saved %+v and %+v", a, b)
	}
	again := innEditor(t, dir)
	shows(again, 140, "1", "1")
	shows(again, 141, "2", "")
	setTowns(t, again, at(140)+"lasts", "")
	if rows := saved(again); rows[0].Row.Lasts != 0 || rows[0].Row.Order != 1 {
		t.Fatalf("a cleared lifetime is saved as %+v", rows[0].Row)
	}
}

func TestInnGraphDistinguishesTopics(t *testing.T) {
	stock := Campaign{Towns: secondBook()}
	c := stock
	book, catalog := *stock.Towns, *stock.Towns.catalog
	c.Towns, book.catalog = &book, &catalog
	talk := town.ChapterOffer(2, 0, 42, 31)
	talk.Kind = town.OfferTalk
	mission := town.ChapterOffer(2, 0, 42, 32)
	catalog.Offers = []town.OfferRow{talk, mission}
	page := campaignGraphOf(stock, c, mod.MissionData{}, nil)
	for _, row := range catalog.Offers {
		pick := rowPick(town.InnTable.Key(row))
		at := slices.IndexFunc(page.Nodes, func(n ui.CampaignGraphNode) bool { return n.Pick == pick })
		if at < 0 {
			t.Fatalf("missing %s", pick)
		}
		var offered []int
		for _, edge := range page.Edges {
			if edge.From == at {
				offered = append(offered, page.Nodes[edge.To].Number)
			}
		}
		if row.Kind == town.OfferTalk && len(offered) > 0 || row.Kind == town.OfferMission && !slices.Equal(offered, []int{row.Topic}) {
			t.Fatalf("%s offers %v", pick, offered)
		}
	}
}

// A second-game inn talk authored on the Towns page (character, stage and
// the text of each language) saves, reloads, and the second game's inn lists
// it and plays its text in the play language.
func TestSecondGameInnTalkAuthoredOnTheTownsPagePlaysInTheInn(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "inn", "# Inn rows.\n")
	dir := filepath.Join(root, "inn")
	// The install holds one language; the modder's own copy of the other
	// language's town text is what a section of that language is edited in.
	writeFileAll(t, filepath.Join(dir, "files", "ru", filepath.FromSlash(secondTownText)), []byte("#npc2108talk31\r\n<part=1 npc=2108>\r\nСтарые слова.\r\n"))
	s := innEditor(t, dir)
	setTowns(t, s, "add", "4321")
	key := townsOfferName(town.OfferKey{Table: town.InnTable, NPC: 4321, Topic: 0})
	setTowns(t, s, key+"talk.en", "Ford words.")
	setTowns(t, s, key+"talk.ru", "Слова брода.")
	setTowns(t, s, key+"stages", "30")
	setTowns(t, s, key+"town", "2")
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	again := innEditor(t, dir)
	if got := townsField(t, again, key+"talk.en").TextValue; got != "Ford words." {
		t.Fatal(got)
	}
	if !strings.Contains(tree(t, dir)["files/ru/"+secondTownText], "Слова брода.") {
		t.Fatal("the Russian text is not saved")
	}
	f, app, screen := secondModFront(t, 4321)
	res := runTownModsFor(t, "rom2-en", root, "inn")
	own, err := serveModFiles(f.Archives, res.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.Archives = own
	if _, err := f.SetModTowns(res.Towns); err != nil {
		t.Fatal(err)
	}
	f.Town.second = innAt(2, 30, nil)
	app.SetTown(screen)
	screen.Choose(0)
	rows := screen.Rows()
	if len(rows) != 6 || rows[4].Text != "TALK 4321" {
		t.Fatal("inn rows", rows)
	}
	screen.Choose(4)
	if body, ok := screen.dialogueBody(); !ok || !strings.Contains(body, "Ford words.") {
		t.Fatalf("TALK 4321 shows %q", body)
	}
}

// The Towns page adds a town to the second game, closes and opens towns and
// states the keys of a new town; the World map page moves its mark.
func TestTownsPageAddsAndClosesATownOfTheSecondGame(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "inn", "# Inn rows.\n")
	dir := filepath.Join(root, "inn")
	s := innEditor(t, dir)
	pathMask := image.NewPaletted(image.Rect(0, 0, 640, 480), worldMapPalette)
	pathMask.SetColorIndex(300, 200, 2)
	s.inspector.picturesFrom().Containers.Overlay("graphics/global.map/pathmap.bmp", func() ([]byte, error) { return synth.BMP8(pathMask), nil })
	s.inspector.worldArt = nil
	s.inspector.worldMapArt()
	entry := func(id int) town.Entry {
		t.Helper()
		for _, r := range s.workspace.Project.TownRecords {
			if r.Entry.ID == id {
				return r.Entry
			}
		}
		t.Fatalf("town records = %+v, want town %d", s.workspace.Project.TownRecords, id)
		return town.Entry{}
	}

	setTowns(t, s, "addtown", "Old Lantern")
	if got := len(s.workspace.Project.TownRecords); got != 1 {
		t.Fatalf("added %d town records, want 1", got)
	}
	e := entry(4)
	first, _, stated := e.MapPoint.Stated()
	if e.Key != "old_lantern" || e.Description != "rom2-town2" || e.OpensAfter != 20 || !stated {
		t.Fatalf("town 4 = %+v, want key old_lantern, square rom2-town2, opening after 20 and a map point", e)
	}
	for _, key := range []string{"key", "opens", "closes", "stock", "description"} {
		townsField(t, s, "town.4."+key)
	}
	for _, f := range s.WorkspaceFields(ui.ModTownsScope) {
		switch f.Key {
		case "town.4.close", "town.1.close", "town.1.closes":
			t.Fatalf("Towns shows %s, want it hidden", f.Key)
		}
	}

	setTowns(t, s, "town.4.opens", "30")
	setTowns(t, s, "town.4.closes", "90")
	setTowns(t, s, "town.4.stock", "1")
	e = entry(4)
	if e.OpensAfter != 30 || e.ClosesAfter != 90 {
		t.Fatalf("town 4 opens after %d and closes after %d, want 30 and 90", e.OpensAfter, e.ClosesAfter)
	}
	if e.Stock == nil {
		t.Fatal("town 4 stock is unset, want 1")
	}
	if *e.Stock != 1 {
		t.Fatalf("town 4 stock = %d, want 1", *e.Stock)
	}
	pageRefused(t, s, ui.ModTownsScope, "town.4.closes", "20", "closes-after")
	setTowns(t, s, "addtown", "Second")
	if p, _, ok := entry(5).MapPoint.Stated(); !ok || p == first {
		t.Fatalf("town 5 point = %v (stated %t), want a point different from %v", p, ok, first)
	}

	fields := s.WorkspaceFields(ui.ModWorldMapScope)
	offroad := false
	for _, f := range fields {
		if f.Key == "offroad.4" {
			offroad = true
		}
	}
	if !offroad {
		t.Fatalf("World map fields = %+v, want an offroad.4 note for town 4 away from the roads", fields)
	}
	fixed := make(map[int]bool)
	for _, f := range fields {
		if f.Key == worldMapKey && f.WorldMap != nil {
			for _, m := range f.WorldMap.Marks {
				if m.Town != 0 {
					fixed[m.Town] = m.Fixed
				}
			}
		}
	}
	if held, ok := fixed[4]; !ok || held || !fixed[2] {
		t.Fatalf("town marks fixed = %v, want town 4 movable and town 2 fixed", fixed)
	}
	if _, err := s.SetWorkspaceField(ui.ModWorldMapScope, worldMapKey, "move town 4 300,200"); err != nil {
		t.Fatalf("moving town 4 gave %v, want no error", err)
	}
	if p, _, ok := entry(4).MapPoint.Stated(); !ok || p != image.Pt(300, 200) {
		t.Fatalf("town 4 point = %v (stated %t), want (300,200) stated", p, ok)
	}
	for _, f := range s.WorkspaceFields(ui.ModWorldMapScope) {
		if f.Key == "offroad.4" {
			t.Fatalf("World map still shows %s after town 4 moved onto the road node", f.Key)
		}
	}
	pageRefused(t, s, ui.ModWorldMapScope, worldMapKey, "move town 2 300,200", "adds no town 2")
	pageRefused(t, s, ui.ModTownsScope, "town.2.close", "", "given only there")

	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	again := innEditor(t, dir)
	if got := townsField(t, again, "town.4.closes").Value; got != 90 {
		t.Fatalf("reopened town.4.closes = %d, want 90", got)
	}
	if got := townsField(t, again, "town.4.stock").Value; got != 1 {
		t.Fatalf("reopened town.4.stock = %d, want 1", got)
	}

	writeInnMod(t, root, "burnt", "[[town]]\nid = 3\ncloses-after = 90\n")
	burnt := innEditor(t, filepath.Join(root, "burnt"))
	if got := townsField(t, burnt, "town.3.closes").Value; got != 90 {
		t.Fatalf("town.3.closes = %d, want 90", got)
	}
	setTowns(t, burnt, "town.3.closes", "0")
	for _, r := range burnt.workspace.Project.TownRecords {
		if r.Entry.ID == 3 {
			t.Fatalf("clearing town.3.closes left %+v, want no record for town 3", r)
		}
	}
}

// A byte of the town text that a mod's text file cannot write back stays, and a new talk is accepted.
func TestSecondGameTalkBesideALossyByteKeepsIt(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "inn", "# Inn rows.\n")
	s := innEditor(t, filepath.Join(root, "inn"))
	installed := "#npc2108talk31\r\n<part=1 npc=2108>\r\nOld words.\r\n#other\r\nKeep\x92s.\r\n"
	s.inspector.archives.Containers.Overlay(secondTownText, func() ([]byte, error) {
		return []byte(installed), nil
	})
	key := townsOfferName(town.OfferKey{Table: town.InnTable, NPC: 2108, Topic: 31})
	setTowns(t, s, key+"talk.en", "New words.")
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	res := runTownModsFor(t, "rom2-en", root, "inn")
	own, err := serveModFiles(s.inspector.archives, res.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := own.Containers.ReadFile(secondTownText)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(installed, "Old words.", "New words.", 1); string(got) != want {
		t.Fatalf("town text is %q, want %q", string(got), want)
	}
}
