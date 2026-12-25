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
		s.scroll, s.briefed, s.scrollMap = true, 1, mapPassage
		card, town := ui.WorldMapCardRect(0).Min.Add(image.Pt(20, 20)), ui.WorldMapCardRect(-1).Min.Add(image.Pt(20, 20))
		v := scrollCampaign{s}.WorldMapView()
		if v.HideScrolls || v.NoTownCard || v.ScrollHovered || v.Words.WorldHomeTitle != ui.AuthoredWords().OutcomeContinue {
			t.Fatalf("map passage %t: the mission's card does not stand rolled up beside Continue", mapPassage)
		}
		// The first game's pointer: the scroll pick's hover.
		s.hover(scrollCampaign{s}.WorldMapView, card)
		if v = (scrollCampaign{s}).WorldMapView(); !v.ScrollHovered || v.Hovered != 0 {
			t.Fatalf("map passage %t: the pointer did not unroll the mission's card", mapPassage)
		}
		s.hover(scrollCampaign{s}.WorldMapView, town)
		if v = (scrollCampaign{s}).WorldMapView(); v.ScrollHovered {
			t.Fatalf("map passage %t: the Continue card unrolled", mapPassage)
		}
		for _, p := range []image.Point{card, image.Pt(320, 300)} {
			if act := worldMapClick(scrollCampaign{s}, p); !s.scroll || act.Msg != "" {
				t.Fatalf("map passage %t: a press at %v ended the briefing", mapPassage, p)
			}
		}
		act := worldMapClick(scrollCampaign{s}, ui.WorldMapCardRect(-1).Min.Add(image.Pt(20, 20)))
		if s.scroll {
			t.Fatalf("map passage %t: Continue left the briefing up", mapPassage)
		}
		if v = (scrollCampaign{s}).WorldMapView(); !v.NoTownCard || v.HideScrolls {
			t.Fatalf("map passage %t: the road does not leave the corner empty beside the mission's card", mapPassage)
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
