package game

import (
	"againrom/pkg/base"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func setJoin(t *testing.T, s *mapInspectionEdits, key, value string) {
	t.Helper()
	steps := len(s.undoWorkspace)
	if _, err := s.SetWorkspaceField(ui.ModCompanionsScope, key, value); err != nil {
		t.Fatalf("%s = %q: %v", key, value, err)
	}
	if len(s.undoWorkspace) != steps+1 {
		t.Fatalf("%s made %d undo steps", key, len(s.undoWorkspace)-steps)
	}
}

func heldJoins(t *testing.T, s *mapInspectionEdits) []mod.CompanionJoin {
	t.Helper()
	d, err := s.heldRows(s.workspace.Project, nil, mod.CompanionsFile)
	if err != nil {
		t.Fatal(err)
	}
	return d.Companions.Joins
}

// The companions page of a mod with no file shows the Add button and writes
// nothing; a row is added, changed and removed, each edit one undo step, and
// the file the page makes reads back as the example mod's.
func TestModCompanionsPageEditsJoinRows(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			_, s, folder := charactersPage(t, lang)
			before := tree(t, folder)
			if fields := s.WorkspaceFields(ui.ModCompanionsScope); len(fields) != 1 || fields[0].Key != companionsAddKey || !fields[0].Action {
				t.Fatalf("the empty page holds %+v", fields)
			}
			if !maps.Equal(tree(t, folder), before) {
				t.Fatal("an empty page wrote")
			}
			setJoin(t, s, companionsAddKey, "")
			setJoin(t, s, "join.0.talk", "22")
			got := heldJoins(t, s)
			if len(got) != 1 || got[0].Chapter != 30 || got[0].Companion != 22 || got[0].Talk != 22 || got[0].Building != mod.BuildingTavern {
				t.Fatalf("the row: %+v", got)
			}
			want, err := os.ReadFile(filepath.Join("..", "modrt", "testdata", "mods", "reniesta-joins-on-talk", "data", "companions.toml"))
			if err != nil {
				t.Fatal(err)
			}
			example, err := mod.ParseCompanions("m", mod.CompanionsFile, want)
			if err != nil {
				t.Fatal(err)
			}
			page, err := mod.ParseCompanions("m", mod.CompanionsFile, s.workspace.Project.Files[mod.CompanionsFile])
			if err != nil || len(page.Joins) != 1 || len(example.Joins) != 1 {
				t.Fatalf("page file %q: %v", s.workspace.Project.Files[mod.CompanionsFile], err)
			}
			a, b := page.Joins[0], example.Joins[0]
			if a.Chapter != b.Chapter || a.Companion != b.Companion || a.Talk != b.Talk || a.Building != b.Building {
				t.Fatalf("page row %+v, example row %+v", a, b)
			}
			steps := len(s.undoWorkspace)
			if _, err := s.SetWorkspaceField(ui.ModCompanionsScope, companionsAddKey, ""); err == nil || len(s.undoWorkspace) != steps {
				t.Fatalf("a row for a companion that has one: %v", err)
			}
			if _, err := s.SetWorkspaceField(ui.ModCompanionsScope, "join.0.talk", "0"); err == nil || len(s.undoWorkspace) != steps {
				t.Fatalf("a talk of 0: %v", err)
			}
			setJoin(t, s, "join.0.talk", "23")
			if got := heldJoins(t, s); len(got) != 1 || got[0].Talk != 23 {
				t.Fatalf("the changed row: %+v", got)
			}
			setJoin(t, s, "join.0.remove", "")
			if _, held := s.workspace.Project.Files[mod.CompanionsFile]; held || len(heldJoins(t, s)) != 0 {
				t.Fatal("removing every row left the file")
			}
			for range len(s.undoWorkspace) {
				if _, err := s.Undo(); err != nil {
					t.Fatal(err)
				}
			}
			if len(heldJoins(t, s)) != 0 || !maps.Equal(tree(t, folder), before) {
				t.Fatal("undo left a row")
			}
		})
	}
}

// The page offers the campaign's chapters, companions and conversations, and
// a save is refused naming a row the campaign cannot run.
func TestModCompanionsPageOffersCampaignChoicesAndGatesSave(t *testing.T) {
	x, s, _ := charactersPage(t, "en")
	x.flow = newCampaignFlow(Campaign{Chapters: map[int]Chapter{
		30: {AddHero: []int{22}, InnNPC: []int{22, 5}},
		31: {AddHero: []int{22}, InnNPC: []int{7}},
	}}, mod.MissionData{})
	setJoin(t, s, companionsAddKey, "")
	f := func(key string) ui.InspectionField {
		for _, g := range s.WorkspaceFields(ui.ModCompanionsScope) {
			if g.Key == key {
				return g
			}
		}
		t.Fatalf("no field %s", key)
		return ui.InspectionField{}
	}
	if c := f("join.0.chapter"); len(c.Choices) != 2 || c.Value != 30 {
		t.Fatalf("chapters: %+v", c)
	}
	if c := f("join.0.talk"); len(c.Choices) != 2 || c.Value != 22 {
		t.Fatalf("talks: %+v", c)
	}
	setJoin(t, s, "join.0.chapter", strconv.Itoa(31))
	if got := heldJoins(t, s)[0]; got.Chapter != 31 || got.Talk != 7 {
		t.Fatalf("a new chapter keeps a conversation it lacks: %+v", got)
	}
	setJoin(t, s, "join.0.talk", "99")
	if err := s.modRowsGate(companionsRows); err == nil || !strings.Contains(err.Error(), "chapter 31") || !strings.Contains(err.Error(), "99") {
		t.Fatalf("the gate: %v", err)
	}
	setJoin(t, s, "join.0.talk", "7")
	if err := s.modRowsGate(companionsRows); err != nil {
		t.Fatal(err)
	}
}

// In a campaign of inns the page adds one of the campaign's own comings,
// offers the stage's talks and topics, cancels the coming and brings it back,
// and names a row's problem as the launch does; with no install open nothing
// is judged.
func TestModCompanionsPageAtTheInn(t *testing.T) {
	root := t.TempDir()
	writeInnMod(t, root, "inn", "# Inn rows.\n")
	s := innEditor(t, filepath.Join(root, "inn"))
	field := func(key string) (ui.InspectionField, bool) {
		t.Helper()
		for _, f := range s.WorkspaceFields(ui.ModCompanionsScope) {
			if f.Key == key {
				return f, true
			}
		}
		return ui.InspectionField{}, false
	}
	offers := func(key string, want int64) {
		t.Helper()
		f, _ := field(key)
		if f.Value != want || !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == want }) {
			t.Fatalf("%s shows %d of %+v, want %d", key, f.Value, f.Choices, want)
		}
	}
	joins := func(want ...mod.CompanionJoin) {
		t.Helper()
		got := heldJoins(t, s)
		same := len(got) == len(want)
		for i := 0; same && i < len(got); i++ {
			g, w := got[i], want[i]
			same = g.Chapter == w.Chapter && g.Companion == w.Companion && g.Talk == w.Talk && g.Topic == w.Topic && g.Off == w.Off &&
				(g.Off || g.Building == mod.BuildingInn && g.Key != "")
		}
		if !same {
			t.Fatalf("the rows are %+v, want %+v", got, want)
		}
	}
	setJoin(t, s, companionsAddKey, "")
	joins(mod.CompanionJoin{Chapter: 30, Companion: 22, Talk: 22, Topic: 30})
	setJoin(t, s, "join.0.chapter", "40")
	joins(mod.CompanionJoin{Chapter: 40, Companion: 22, Talk: 22, Topic: 40})
	setJoin(t, s, "join.0.talk", "2108")
	joins(mod.CompanionJoin{Chapter: 40, Companion: 22, Talk: 2108, Topic: 48})
	offers("join.0.chapter", 40)
	offers("join.0.talk", 2108)
	offers("join.0.topic", 48)
	if f, ok := field("join.0.state"); ok {
		t.Fatalf("a row the campaign runs shows %q", f.TextValue)
	}
	setJoin(t, s, "join.0.topic", "99")
	if err := s.modRowsGate(companionsRows); err == nil || !strings.Contains(err.Error(), "99") {
		t.Fatalf("the save gate takes a talk the inn has not: %v", err)
	}
	setJoin(t, s, "join.0.topic", "48")
	if err := s.modRowsGate(companionsRows); err != nil {
		t.Fatal(err)
	}
	setJoin(t, s, "join.0.cancel", "")
	joins(mod.CompanionJoin{RowHead: mod.RowHead{Off: true}, Chapter: 40, Companion: 22})
	if _, talks := field("join.0.talk"); talks {
		t.Fatal("a cancelled coming shows a talk")
	}
	offers("join.0.chapter", 40)
	setJoin(t, s, "join.0.chapter", "50")
	joins(mod.CompanionJoin{RowHead: mod.RowHead{Off: true}, Chapter: 50, Companion: 23})
	setJoin(t, s, "join.0.restore", "")
	joins(mod.CompanionJoin{Chapter: 50, Companion: 23, Talk: 23, Topic: 49})
	// Copied rows, two of them cancelled, take their pairs whatever stands here.
	copied := []ui.ModPageRow{{Add: companionsAddKey, Value: "40 22"},
		{Add: companionsAddKey, Value: "30 22", Fields: []ui.ModField{{Key: "cancel"}}},
		{Add: companionsAddKey, Value: "60 22", Fields: []ui.ModField{{Key: "cancel"}}}}
	if _, _, err := s.WriteModPage(ui.ModCompanionsScope, copied, false); err != nil {
		t.Fatal(err)
	}
	off := mod.RowHead{Off: true}
	joins(mod.CompanionJoin{Chapter: 50, Companion: 23, Talk: 23, Topic: 49}, mod.CompanionJoin{Chapter: 40, Companion: 22, Talk: 22, Topic: 40},
		mod.CompanionJoin{RowHead: off, Chapter: 30, Companion: 22}, mod.CompanionJoin{RowHead: off, Chapter: 60, Companion: 22})
	if _, _, err := s.WriteModPage(ui.ModCompanionsScope, copied[1:2], false); err == nil {
		t.Error("a pair the page holds is added again")
	}
	if _, _, err := s.WriteModPage(ui.ModCompanionsScope, []ui.ModPageRow{{Add: companionsAddKey, Value: "40"}}, false); err == nil {
		t.Error("a chapter with no companion adds a row")
	}
	row := joinOf(30, 22, 22)
	if got, want := s.inspector.joinProblem(row, nil), fmt.Sprintf(s.inspector.word("editor.companions.err.inn"), mod.BuildingTavern); got != want {
		t.Errorf("a tavern row's problem %q, want %q", got, want)
	}
	if err := companionsRows.check(s, mod.Data{Companions: mod.CompanionData{Joins: []mod.CompanionJoin{row}}}); err == nil {
		t.Error("the save gate takes a tavern row")
	}
	if got := (&MapInspector{}).joinProblem(row, nil); got != "" {
		t.Errorf("with no install the row's problem is %q", got)
	}
}

// A row added after another row's chapter was changed takes a key no row holds.
func TestModCompanionsPageAddTakesAFreeKey(t *testing.T) {
	x, s, _ := charactersPage(t, "en")
	x.flow = newCampaignFlow(Campaign{Chapters: map[int]Chapter{
		30: {AddHero: []int{22}, InnNPC: []int{22}},
		31: {AddHero: []int{22}, InnNPC: []int{7}},
	}}, mod.MissionData{})
	setJoin(t, s, companionsAddKey, "")
	setJoin(t, s, "join.0.chapter", "31")
	setJoin(t, s, companionsAddKey, "")
	got := heldJoins(t, s)
	if len(got) != 2 || got[0].Key != "join_30_22" || got[1].Chapter != 30 || got[1].Key == got[0].Key {
		t.Fatalf("rows: %+v", got)
	}
}

// The Companions tab is gone: its rows are the Characters page's closing
// section, and an edit there writes the same file.
func TestCompanionRowsLiveOnTheCharactersPage(t *testing.T) {
	_, s, _ := charactersPage(t, "en")
	for _, f := range s.WorkspaceFields(ui.ModCharactersScope) {
		if f.Key == companionsAddKey {
			if _, err := s.SetWorkspaceField(ui.ModCharactersScope, companionsAddKey, ""); err != nil {
				t.Fatal(err)
			}
			if len(heldJoins(t, s)) != 1 {
				t.Fatal("the add button of the section wrote no row")
			}
			return
		}
	}
	t.Fatal("the Characters page has no companion section")
}

// A character that is a companion shows its companion fields under the
// character, and saving writes the same companions file.
func TestCompanionFieldsShowUnderTheirCharacter(t *testing.T) {
	x, s, folder := charactersPage(t, "en")
	x.flow = newCampaignFlow(Campaign{Chapters: map[int]Chapter{30: {AddHero: []int{22}, InnNPC: []int{22}}}}, mod.MissionData{})
	addCharacter(t, s, "new")
	setCharacter(t, s, "character.0.name.en", "Visitor")
	setCharacter(t, s, companionsAddKey, "")
	raw := synth.Reg(0x11, []synth.RegNode{{Name: "npc22", Kind: 0x01,
		Children: []synth.RegNode{{Name: "DataBinID", Kind: 0x02, Int: 101}}}})
	parsed, err := reg.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	catalog := data.LoadNPCCatalog(parsed)
	x.table.NPC, x.table.NPCCatalog = catalog.Defs, catalog
	x.npcRows = npcRowCache{}
	fields := s.WorkspaceFields(ui.ModCharactersScope)
	group := ""
	for _, f := range fields {
		if f.Key == "character.0.remove" {
			group = f.Group
		}
	}
	if group == "" {
		t.Fatal("the character has no heading")
	}
	joinFields, head := 0, false
	for _, f := range fields {
		if !strings.HasPrefix(f.Key, "join.0.") {
			continue
		}
		if f.Group != group {
			t.Fatalf("companion field %s is in group %q, want the character's %q", f.Key, f.Group, group)
		}
		joinFields++
		head = head || f.Text && f.TextValue == x.word("editor.companions.companion")
	}
	if joinFields == 0 || !head {
		t.Fatalf("the character shows %d companion fields, Companion section %v", joinFields, head)
	}
	before := append([]byte(nil), s.workspace.Project.Files[mod.CompanionsFile]...)
	registry := synth.Reg(kindRoot, []synth.RegNode{
		{Name: "Mission10", Kind: kindDir, Children: []synth.RegNode{{Name: "AutoGetMission", Kind: kindInt, Int: 20}}},
		{Name: "Mission20", Kind: kindDir, Children: []synth.RegNode{{Name: "Mercenaries", Kind: kindInt, Int: 1}}},
		{Name: "Mission30", Kind: kindDir, Children: []synth.RegNode{
			{Name: "InnMission", Kind: kindIntArray, Ints: []int32{30}},
			{Name: "InnNPC", Kind: kindIntArray, Ints: []int32{22}},
			{Name: "ShopMission", Kind: kindInt, Int: 31},
			{Name: "AddHero", Kind: kindIntArray, Ints: []int32{22}},
		}},
		{Name: "Mission31", Kind: kindDir, Children: []synth.RegNode{{Name: "Payment", Kind: kindInt, Int: 700}}},
		{Name: "Mission40", Kind: kindDir, Children: []synth.RegNode{{Name: "InnMission", Kind: kindIntArray, Ints: []int32{0, 40, 41}}}},
		{Name: "Mission41", Kind: kindDir, Children: []synth.RegNode{{Name: "Payment", Kind: kindInt, Int: 900}}},
	})
	x.archives.Containers.Overlay(ScenarioRegistry, func() ([]byte, error) { return registry, nil })
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(folder, "data", "companions.toml"))
	if err != nil || string(got) != string(before) {
		t.Fatalf("save wrote %q, want %q: %v", got, before, err)
	}
}

// On a second-game install the Characters page lists the install's own
// companions, Iglez (22) and Daina (23), under the main hero (21), and a mod
// join of the first game's kind stays under its own character.
func TestModCharactersPageGroupsTheSecondGamesCompanionsUnderTheHero(t *testing.T) {
	x, s, _ := charactersPage(t, "en")
	if got := s.WorkspaceFields(ui.ModCharactersScope); slices.ContainsFunc(got, func(f ui.InspectionField) bool { return strings.HasPrefix(f.Key, "install.") }) {
		t.Fatalf("the first game lists install companions: %+v", got)
	}
	p, ok := base.Find("rom2-en")
	if !ok {
		t.Fatal("no rom2-en profile")
	}
	edition := p.GameOf().Edition()
	x.table.Edition = &edition
	hero := s.characterLabel(21)
	var lines []string
	for _, f := range s.WorkspaceFields(ui.ModCharactersScope) {
		if strings.HasPrefix(f.Key, "install.") && f.Group == hero {
			lines = append(lines, f.Key)
		}
	}
	if want := []string{"install.head", "install.22", "install.23"}; !slices.Equal(lines, want) {
		t.Fatalf("under %q: %v, want %v", hero, lines, want)
	}
}
