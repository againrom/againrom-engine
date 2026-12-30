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
