package game

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// A mission whose next one depends on the starting hero is linked, unlinked,
// moved and removed on the graph as any other. Each hero's line is its own;
// a link one hero alone would lack is refused, and one link for every hero is
// written as a number.
func TestCampaignGraphEditsEachHerosLink(t *testing.T) {
	_, e, s, dir := graphEditFixture(t, "english")
	fighter, mage := ui.HeroWomanFighter|ui.HeroManFighter, ui.HeroWomanMage|ui.HeroManMage
	links := func(step, want string) {
		t.Helper()
		page := s.CampaignGraph()
		var got []string
		for _, r := range page.Routes {
			if a, b := page.Nodes[r.From], page.Nodes[r.To]; a.Kind == ui.GraphMission && a.Number == 10 {
				got = append(got, strconv.Itoa(b.Number)+" "+ui.HeroNames(r.Heroes, s.inspector.word))
			}
		}
		slices.Sort(got)
		if strings.Join(got, "; ") != want {
			t.Errorf("%s: mission 10 leads to %q, want %q", step, got, want)
		}
	}
	row := func(step, want string) {
		t.Helper()
		rows := s.workspace.Project.Missions
		b, err := mod.WriteMissions(nil, nil, rows[:min(1, len(rows))])
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, line := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(line, "AutoGetMission"); ok {
				got = strings.TrimLeft(v, " =")
			}
		}
		if got != want {
			t.Errorf("%s: written %q, want %q", step, got, want)
		}
	}
	set := func(scope, key, value string) {
		t.Helper()
		if _, err := s.SetWorkspaceField(scope, key, value); err != nil {
			t.Fatalf("%s %s %s: %v", scope, key, value, err)
		}
	}
	// linkMission draws the arrow from 10 to n for the choice down steps under All.
	linkMission := func(n, down int) error {
		t.Helper()
		// A town's box holds a chapter number too, so the mission is named.
		click := func(n int) {
			texts, _ := e.PopupCanvasBoxes()
			clickCanvasBox(t, e, slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s+" ", "Mission "+strconv.Itoa(n)+" ") }))
		}
		click(10)
		graphAction(t, e, "graph.link")
		click(n)
		for range down {
			if err := e.Key("down"); err != nil {
				t.Fatal(err)
			}
		}
		return e.Key("enter")
	}

	if err := graphAddMap(t, s, e, "map", "maps/detour.alm", "how", "1", "after", "10", "heroes", "10"); err != nil {
		t.Fatal(err)
	}
	row("added for a fighter", `[{ mission = 11, class = "fighter" }, { mission = 20, class = "mage" }]`)
	links("added for a fighter", "11 Fighter; 20 Mage")

	// 11 is the fighter's alone: no mage has an arrow out of it. The place it
	// has changes nothing, and the last of a line is linked on before it goes.
	refused := func(key, value, want string) {
		t.Helper()
		if _, err := s.SetWorkspaceField("campaign.11", key, value); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("campaign.11 %s %s: %v, want %q", key, value, err, want)
		}
	}
	refused("AutoGetMission", ui.LinkValue(mage, "30"), "None of the chosen heroes plays mission 11")
	set("campaign.11", "AutoGetMission", "-1")
	steps := len(s.undoWorkspace)
	set("campaign.11", "place", ui.LinkValue(fighter, "10"))
	if len(s.undoWorkspace) != steps {
		t.Error("the place the mission has is an edit")
	}
	refused("remove", "confirmed", "Link mission 11 to the next mission first")
	set("campaign.11", "AutoGetMission", "20")

	if err := linkMission(30, 3); err != nil {
		t.Fatal(err)
	}
	row("a man mage linked to 30", `[{ mission = 11, class = "fighter" }, { mission = 30, class = "mage", sex = "male" }, { mission = 20, class = "mage", sex = "female" }]`)
	links("a man mage linked to 30", "11 Fighter; 20 Woman mage; 30 Man mage")
	before := workspaceBytes(s.workspace)
	if _, err := s.SetWorkspaceField("campaign.10", "AutoGetMission", ui.LinkValue(ui.HeroManMage, "-1")); err == nil || !strings.Contains(err.Error(), "Mission 10 cannot lead") {
		t.Fatalf("a hero left without a mission beside two others: %v", err)
	}
	if string(workspaceBytes(s.workspace)) != string(before) {
		t.Fatal("the refusal changed the draft")
	}

	// 11 moves from the fighter's line to the mages', and each line it left
	// closes on its own.
	if err := linkMission(20, 3); err != nil {
		t.Fatal(err)
	}
	set("campaign.11", "place", ui.LinkValue(mage, "10"))
	row("moved to the mages", `[{ mission = 20, class = "fighter" }, { mission = 11, class = "mage" }]`)
	links("moved to the mages", "11 Mage; 20 Fighter")

	if err := e.Key("saveas"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.MissionsFile)))
	if err != nil || !strings.Contains(string(b), `AutoGetMission = [{ mission = 20, class = "fighter" }, { mission = 11, class = "mage" }]`) {
		t.Fatalf("saved %s: %v", b, err)
	}

	if _, err := s.SetWorkspaceField("campaign.10", "AutoGetMission", ui.LinkValue(mage, "20")); err == nil || !strings.Contains(err.Error(), "11 is not reached") {
		t.Fatalf("the one arrow to 11 led elsewhere: %v", err)
	}
	set("campaign.10", "AutoGetMission", ui.LinkValue(fighter, "-1"))
	row("the fighter's link taken away", "11")
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	set("campaign.11", "remove", "confirmed")
	row("11 removed", "")
	links("11 removed", "20 ") // one arrow for every hero has no hero's word
}
