package game

import (
	"errors"
	"image"
	"strings"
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

func TestForcedPassageMissionAndTownCards(t *testing.T) {
	f := passageFront(t, passageRows("map-point = { point = [12, 23], rect = [10, 21, 5, 5] }\npassage = \"map\"\nbriefing-screen = \"scroll\"\n", ""))
	f.Town.available = map[int]bool{11: true, 20: true, 30: true}
	s := f.TownScreen().(*townScreen)
	s.openGatesMap()
	gate := s.WorldMapView()
	if len(gate.Missions) != 3 || gate.Missions[0].Number != 11 || gate.Missions[1].Number != 20 || gate.Missions[2].Number != 30 {
		t.Fatalf("gate missions = %+v", gate.Missions)
	}
	if !s.beginWorldMapTravel(10, 11) {
		t.Fatal("no passage to mission 11")
	}
	v := s.WorldMapView()
	if len(v.Missions) != 1 || v.Missions[0].Number != 11 || v.HideScrolls || v.BriefingCard != 1 || !v.NoTownCard {
		t.Fatalf("briefing card %d, no town %t, missions %+v", v.BriefingCard, v.NoTownCard, v.Missions)
	}
	if m := v.Missions[0]; m.Title != "EAST ROAD" || !strings.Contains(m.Briefing, "The east road waits.") {
		t.Fatalf("title %q, briefing %q", m.Title, m.Briefing)
	}
	if s.CanSave() {
		t.Fatal("SAVE available during the briefing")
	}
	for _, slot := range []int{1, 2, -1} {
		p := ui.WorldMapCardRect(slot).Min.Add(image.Pt(20, 20))
		if i, ok := ui.WorldMapCardAt(gate, p); !ok || i != slot {
			t.Fatalf("gate slot %d hit %d, %t", slot, i, ok)
		}
		s.WorldMapHover(p, true)
		if s.WorldMapClick(p).Open != nil || s.WorldMapView().ScrollHovered || !s.worldMap.scroll {
			t.Fatalf("gate slot %d answered during the briefing", slot)
		}
	}
	s.WorldMapMove(1)
	if !s.worldMap.scroll || s.worldMap.selected != -1 {
		t.Fatal("Down left the briefing")
	}
	clickScroll(s, 0)
	s.WorldMapMove(1)
	v = s.WorldMapView()
	if v.Selected != 0 || len(v.Missions) != 1 || !v.NoTownCard || len(v.Route) < 2 || v.Route[0] != gate.Position || v.Route[len(v.Route)-1] != image.Pt(12, 23) {
		t.Fatalf("road selected %d, no town %t, route %v", v.Selected, v.NoTownCard, v.Route)
	}
	if act := s.arriveWorldMap(); act.Open == nil || s.worldPosition != image.Pt(12, 23) {
		t.Fatalf("arrival at %v, message %q", s.worldPosition, act.Msg)
	}
	if v = s.WorldMapView(); len(v.Missions) != 1 || v.Missions[0].Number != 11 || !v.NoTownCard {
		t.Fatalf("arrival no town %t, missions %+v", v.NoTownCard, v.Missions)
	}
}

func TestBriefingScrollStartsTheRoadAtTheParty(t *testing.T) {
	from, to := image.Pt(420, 300), image.Pt(560, 280)
	s := crossScreen(4, from, image.Pt(80, 90), to)
	s.in.Font = resolved(missionFont(), nil)
	st := s.worldMap
	party := crossSheet(1)
	st.assets.modes = []worldMapModeArt{{party: party}}
	st.missions[1].Briefing = strings.Repeat("Read on\n", 200)
	st.holdPassage(worldMapEntryBuilder{}, passage{kind: passageMap, scroll: true}, 1)
	v := s.WorldMapView()
	if !v.NoTownCard || !v.HideParty || v.Flag != nil || v.Task == nil || *v.Task != to || v.AnyKeySkips {
		t.Fatal("the briefing must show the destination alone and wait for its scroll or Enter")
	}
	frame := ui.ComposeWorldMap(v)
	if frame.RGBAAt(from.X, from.Y) != frame.RGBAAt(from.X+10, from.Y) {
		t.Fatal("a fallback dot marks the hidden party")
	}
	clickScroll(s, -1)
	clickScroll(s, 0)
	s.WorldMapClick(to)
	if !st.scroll || st.travelling() {
		t.Fatal("a press outside the briefing started travel")
	}
	card := ui.WorldMapCardRect(1)
	s.WorldMapHover(card.Min.Add(image.Pt(20, 20)), true)
	s.WorldMapMove(1)
	if !st.scroll || st.scrollLine == 0 {
		t.Fatal("Down did not scroll the briefing")
	}
	s.WorldMapMove(-1)
	if !st.scroll || st.scrollLine != 0 {
		t.Fatal("Up did not return to the first line")
	}
	s.WorldMapMove(200)
	if line, ok := ui.WorldMapCardScroll(s.WorldMapView(), 1); !ok || !st.scroll || line == 0 || line != st.scrollLine {
		t.Fatal("the last page did not stay open")
	}
	body := image.Pt(card.Min.X+20, card.Max.Y+80)
	s.WorldMapHover(body, true)
	act := s.WorldMapClick(body)
	v = s.WorldMapView()
	if act.Open != nil || st.scroll || v.Selected != 1 || len(v.Route) < 2 || v.Route[0] != from || v.RouteShown != 0 || st.cross != 0 {
		t.Fatalf("press on the text selected %d, revealed %d of %d points, cross %d", v.Selected, v.RouteShown, len(v.Route), st.cross)
	}
	at := from.Add(v.FlagAt.Offset)
	if v.HideParty || v.Position != from || v.Flag != party[0] || ui.ComposeWorldMap(v).RGBAAt(at.X, at.Y) != party[0].RGBAAt(0, 0) {
		t.Fatal("the shield is missing from the start of the road")
	}
}

func TestWorldMapScrollEndsOnItsMissionCard(t *testing.T) {
	for _, mapPassage := range []bool{true, false} {
		s := secondMapState(t, secondMapSelect, image.Pt(200, 300), secondRecord(1, 10, image.Pt(100, 100)))
		s.scroll, s.briefed, s.scrollMap = true, 1, mapPassage
		card, town := ui.WorldMapCardRect(0).Min.Add(image.Pt(20, 20)), ui.WorldMapCardRect(-1).Min.Add(image.Pt(20, 20))
		v := scrollCampaign{s}.WorldMapView()
		if v.HideScrolls || !v.NoTownCard || v.ScrollHovered || v.Flag != nil {
			t.Fatalf("map passage %t: expected the rolled mission card alone", mapPassage)
		}
		// The first game's pointer: the scroll pick's hover.
		s.hover(scrollCampaign{s}.WorldMapView, card)
		if v = (scrollCampaign{s}).WorldMapView(); !v.ScrollHovered || v.Hovered != 0 {
			t.Fatalf("map passage %t: the pointer did not unroll the mission's card", mapPassage)
		}
		s.hover(scrollCampaign{s}.WorldMapView, town)
		if v = (scrollCampaign{s}).WorldMapView(); v.ScrollHovered {
			t.Fatalf("map passage %t: the empty corner unrolled a card", mapPassage)
		}
		for _, p := range []image.Point{town, image.Pt(320, 300)} {
			if act := worldMapClick(scrollCampaign{s}, p); !s.scroll || act.Msg != "" {
				t.Fatalf("map passage %t: a press at %v ended the briefing", mapPassage, p)
			}
		}
		act := worldMapClick(scrollCampaign{s}, card)
		if s.scroll {
			t.Fatalf("map passage %t: pressing the rolled card left the briefing up", mapPassage)
		}
		if v = (scrollCampaign{s}).WorldMapView(); !v.NoTownCard || v.HideScrolls {
			t.Fatalf("map passage %t: the road does not leave the corner empty beside the mission's card", mapPassage)
		}
		if mapPassage && s.selected != 0 {
			t.Fatal("the scroll did not start the passage to the mission")
		}
		if !mapPassage && act.Msg != "arrived" {
			t.Fatal("the scroll with passage none did not open the mission")
		}
	}

	// New Game's opening passage enters the one prepared mission: the
	// chargen party, not a second build, and no save while it shows.
	f := charLocationFront(t, charLocationMissions(t, "passage = \"none\"\nbriefing-screen = \"scroll\"\n"))
	f.Town.available[30] = true
	screen := f.TownScreen().(*townScreen)
	built := 0
	screen.openMission = func(int) ui.MapOpener { built++; return nil }
	prepared := errors.New("the prepared mission")
	if !screen.beginOpening(33, func() (*ui.Viewer, ui.MapTick, ui.MapOrder, ui.MapCadence, ui.MapAffect, ui.MapAdvance, ui.MapAttack, ui.MapGrab, ui.MapStance, ui.MapMarch, error) {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, prepared
	}) {
		t.Fatal("the opening passage did not show the map")
	}
	if v := screen.WorldMapView(); len(v.Missions) != 1 || v.Missions[0].Number != 33 || v.BriefingCard != 1 || !v.NoTownCard {
		t.Fatalf("New Game briefing card %d, no town %t, missions %+v", v.BriefingCard, v.NoTownCard, v.Missions)
	}
	if _, _, err := f.Snapshot(false); err == nil {
		t.Fatal("a SAV was offered during the opening passage")
	}
	if !screen.Back() || !screen.worldMap.scroll {
		t.Fatal("Esc left the opening scroll for the town")
	}
	act := worldMapChoose(screen.mapPage())
	if act.Open == nil {
		t.Fatal("Enter opened no mission")
	}
	if _, _, _, _, _, _, _, _, _, _, err := act.Open(); !errors.Is(err, prepared) || built != 0 || screen.opening != nil {
		t.Fatalf("arrival entered err %v after %d builds, want the prepared mission", err, built)
	}
}
