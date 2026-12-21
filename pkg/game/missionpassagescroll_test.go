package game

import (
	"errors"
	"image"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func TestMissionPassageScroll(t *testing.T) {
	ten := mod.MissionData{Missions: []mod.Mission{{Kind: mod.MissionCampaign, Key: "first", Number: 10, Map: "maps/first.alm", Passage: mod.PassageMap}}}
	point := func(p partyPlace) bool { return p.kind == placeMission && p.id == 10 }
	p := passageOf(ten, Campaign{}, func(int) bool { return false }, 0, 10, point, characterLocations{})
	if p.kind != passageMap || !p.crossOnly || p.scroll {
		t.Fatalf("new game map passage = kind %d crossOnly %t scroll %t, want map cross-only", p.kind, p.crossOnly, p.scroll)
	}

	for _, c := range []struct {
		name, row string
		kind      passageKind
		cross     bool
		scroll    bool
	}{
		{"map with a scroll", "passage = \"map\"\nbriefing-screen = \"scroll\"\n", passageMap, true, true},
		{"none with a scroll", "passage = \"none\"\nbriefing-screen = \"scroll\"\n", passageNone, false, true},
		{"brief ignores the scroll", "passage = \"brief\"\nbriefing-screen = \"scroll\"\n", passageBrief, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := "[[mission]]\nkind = \"campaign\"\nkey = \"first\"\nnumber = 10\nmap = \"maps/first.alm\"\n" + c.row
			d, err := mod.ParseMissions("flow", mod.MissionsFile, []byte(src), nil, "en")
			if err != nil {
				t.Fatal(err)
			}
			got := passageOf(d, Campaign{}, func(int) bool { return false }, 0, 10, point, characterLocations{})
			if got.kind != c.kind || got.crossOnly != c.cross || got.scroll != c.scroll {
				t.Fatalf("passage = kind %d crossOnly %t scroll %t, want kind %d crossOnly %t scroll %t",
					got.kind, got.crossOnly, got.scroll, c.kind, c.cross, c.scroll)
			}
		})
	}

	for _, screen := range []string{mod.BriefingScroll, mod.BriefingNone} {
		src := "[[mission]]\nkind = \"campaign\"\nkey = \"first\"\nnumber = 10\nmap = \"maps/first.alm\"\nbriefing-screen = \"" + screen + "\"\n"
		if _, err := mod.ParseMissions("flow", mod.MissionsFile, []byte(src), nil, "en"); err != nil {
			t.Fatalf("briefing-screen %q: %v", screen, err)
		}
	}
	bad := "[[mission]]\nkind = \"campaign\"\nkey = \"first\"\nnumber = 10\nmap = \"maps/first.alm\"\nbriefing-screen = \"banner\"\n"
	if _, err := mod.ParseMissions("flow", mod.MissionsFile, []byte(bad), nil, "en"); err == nil {
		t.Fatal("an unknown briefing-screen was parsed")
	}
}

func TestWorldMapScrollEndsOnContinue(t *testing.T) {
	for _, mapPassage := range []bool{true, false} {
		s := secondMapState(t, secondMapSelect, image.Pt(200, 300), secondRecord(1, 10, image.Pt(100, 100)))
		s.scroll, s.scrollIndex, s.scrollMap = true, 0, mapPassage
		act := worldMapChoose(scrollCampaign{s})
		if s.scroll {
			t.Fatalf("map passage %t: Enter left the scroll up", mapPassage)
		}
		if mapPassage && s.selected != 0 {
			t.Fatal("Continue did not start the passage to the mission")
		}
		if !mapPassage && act.Msg != "arrived" {
			t.Fatal("Continue with passage none did not open the mission")
		}
	}

	// New Game's opening passage enters the one prepared mission: the
	// chargen party, not a second build, and no save while it shows.
	f := charLocationFront(t, charLocationMissions(t, "passage = \"none\"\nbriefing-screen = \"scroll\"\n"))
	screen := f.TownScreen().(*townScreen)
	built := 0
	screen.openMission = func(int) ui.MapOpener { built++; return nil }
	prepared := errors.New("the prepared mission")
	if !screen.beginOpening(33, func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, prepared
	}) {
		t.Fatal("the opening passage did not show the map")
	}
	if _, _, err := f.Snapshot(false); err == nil {
		t.Fatal("a SAV was offered during the opening passage")
	}
	if !screen.Back() || !screen.worldMap.scroll {
		t.Fatal("Esc left the opening scroll for the town")
	}
	act := worldMapChoose(screen.mapPage())
	if act.Open == nil {
		t.Fatal("Continue opened no mission")
	}
	if _, _, _, _, _, _, _, _, _, _, err := act.Open(); !errors.Is(err, prepared) || built != 0 || screen.opening != nil {
		t.Fatalf("arrival entered err %v after %d builds, want the prepared mission", err, built)
	}
}
