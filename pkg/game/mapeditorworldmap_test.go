package game

import (
	"image"
	"slices"
	"testing"
	"time"

	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// A click on the World map page's map, with a mod mission chosen, writes that
// mission's map-point as one edit and one undo step, in the form the reader
// takes; the draft file reads back as the click, and Clear the point takes it
// away again.
func TestWorldMapPageClickPlacesTheChosenMission(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	s.inspector.worldArt = &worldMapAssets{
		desc: &WorldMapDescription{Records: "registry", Page: WorldMapPagePolicy{WinTravel: true}},
		data: &globalMapData{},
	}
	for range 20 {
		if e.FocusModField(worldMapKey) {
			break
		}
		if err := e.NextModPage(); err != nil {
			t.Fatal(err)
		}
	}
	if !e.FocusModField(worldMapKey) {
		t.Fatalf("W shows no World map page: %v", e.ObjectFields())
	}
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	_, rects := e.PopupCanvasBoxes()
	view := e.PopupCanvasView()
	if view.Dx() < 640 || view.Dy() < 480 {
		t.Fatalf("the map shows in a view of %v, less than its 640x480", view.Size())
	}
	// The map is drawn as wide as the page: the click at the drawn place of
	// the map point (300,200) places the mission at that point.
	at := image.Pt(300, 200)
	p, ok := e.PopupWorldMapPoint(at)
	if !ok || !p.In(view) || view.Dx() <= 640 {
		t.Fatalf("map point %v is drawn at %v (%v) in a view of %v", at, p, ok, view)
	}
	for _, r := range rects {
		if p.In(r) {
			t.Fatalf("a label stands on the point clicked: %v", r)
		}
	}
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y, PrimaryDown: true}, time.Unix(1, 0))
	e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, time.Unix(1, 0))
	if len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the click made %d undo steps", len(s.undoWorkspace)-steps)
	}
	d := s.workspace.Project
	src, err := writeHeld(mod.MissionsFile, d.Source, d.data())
	if err != nil {
		t.Fatal(err)
	}
	look, err := d.textLookup(s.inspector.pageLanguage())
	if err != nil {
		t.Fatal(err)
	}
	read, err := mod.ParseMissions(s.workspace.Package.ID, mod.MissionsFile, src, look, s.inspector.pageLanguage())
	if err != nil || len(read.Missions) != 1 || read.Missions[0].MapPoint == nil {
		t.Fatalf("the draft file reads back %+v: %v\n%s", read.Missions, err, src)
	}
	got := read.Missions[0].MapPoint
	if !slices.Equal(got.Point, []int{300, 200}) || !slices.Equal(got.Rect, []int{290, 190, 20, 20}) {
		t.Fatalf("the point reads back %+v", got)
	}
	for _, f := range s.WorkspaceFields(ui.ModWorldMapScope) {
		if f.Key == worldMapKey && !slices.ContainsFunc(f.WorldMap.Marks, func(m ui.WorldMapMark) bool { return m.Placed && m.At == at }) {
			t.Fatalf("the marker did not move to %v: %+v", at, f.WorldMap.Marks)
		}
	}
	// A point near the edge is clamped so its rectangle lies inside the picture.
	if _, err := s.SetWorkspaceField(ui.ModWorldMapScope, worldMapKey, "move 10 0,639"); err != nil {
		t.Fatal(err)
	}
	if mp := s.workspace.Project.Missions[0].MapPoint; !slices.Equal(mp.Point, []int{10, 470}) || !slices.Equal(mp.Rect, []int{0, 460, 20, 20}) {
		t.Fatalf("the clamped point is %+v", mp)
	}
	if _, err := s.SetWorkspaceField(ui.ModWorldMapScope, worldMapClearKey, ""); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Project.Missions[0].MapPoint != nil {
		t.Fatal("Clear left the point")
	}
	for range 3 {
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	if string(workspaceBytes(s.workspace)) != string(before) {
		t.Fatal("undo of the edits did not restore the mod")
	}
}

// Pressing Test path on a mission whose predecessor has a point starts the
// game's travel from that point to the chosen mission's point; a mission with
// no predecessor point plays the destination Cross, and a mission a town opens
// the path from the town's point.
func TestWorldMapPageTestPathStartsTheTravel(t *testing.T) {
	rows := "" +
		"[[mission]]\nkey = \"first\"\nnumber = 25\nmap = \"maps/first.alm\"\nafter = 20\nmap-point = { point = [100, 100], rect = [90, 90, 20, 20] }\n" +
		"[[mission]]\nkey = \"second\"\nnumber = 26\nmap = \"maps/detour.alm\"\nafter = 25\nmap-point = { point = [400, 300], rect = [390, 290, 20, 20] }\n"
	_, e, s, _ := graphEditFixtureRows(t, "", rows)
	s.inspector.worldArt = &worldMapAssets{
		desc: &WorldMapDescription{Records: "registry", Page: WorldMapPagePolicy{WinTravel: true}},
		data: &globalMapData{Objects: []globalMapObject{{Point: image.Pt(200, 50), Valid: true}}, Missions: map[int]int{30: 0}},
	}
	for range 20 {
		if e.FocusModField(ui.WorldMapPlayKey) {
			break
		}
		if err := e.NextModPage(); err != nil {
			t.Fatal(err)
		}
	}
	off := func() string {
		for _, f := range s.WorkspaceFields(ui.ModWorldMapScope) {
			if f.Key == ui.WorldMapPlayKey {
				return f.Off
			}
		}
		t.Fatal("the World map page has no Test path button")
		return ""
	}
	// Mission 30 is opened by the town: its path runs from the town's point.
	s.workspace.Project.TownRecords = append(s.workspace.Project.TownRecords, mod.TownRecord{
		Entry:  town.Entry{ID: chapterTown, MapPoint: town.MapPoint{Point: []int{60, 60}, Rect: []int{50, 50, 20, 20}}},
		Fields: []mod.PatchField{{Name: "map-point"}}})
	if err := graphField(t, e, worldMapMissionKey, "30"); err != nil {
		t.Fatal(err)
	}
	if off() != "" || !e.FocusModField(ui.WorldMapPlayKey) {
		t.Fatalf("mission 30 has a point and its button is off: %q", off())
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if p := s.worldPlay; p == nil || p.crossOnly || p.current != image.Pt(60, 60) || len(p.route) == 0 || p.route[len(p.route)-1] != image.Pt(200, 50) {
		t.Fatalf("the town's mission does not walk from the town's point: %+v", p)
	}
	if err := e.Key("escape"); err != nil {
		t.Fatal(err)
	}
	// Mission 25 follows mission 20, which has no point: no party walks, and
	// the button plays the destination Cross alone at mission 25's point.
	if err := graphField(t, e, worldMapMissionKey, "25"); err != nil {
		t.Fatal(err)
	}
	if off() != "" || !e.FocusModField(ui.WorldMapPlayKey) {
		t.Fatalf("mission 25 has a point and its button is off: %q", off())
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if p := s.worldPlay; p == nil || !p.crossOnly || !p.travelling() || p.missions[p.selected].Number != 25 {
		t.Fatalf("no cross preview for a mission without an origin: %+v", p)
	}
	if err := e.Key("escape"); err != nil {
		t.Fatal(err)
	}
	if err := graphField(t, e, worldMapMissionKey, "26"); err != nil {
		t.Fatal(err)
	}
	if off() != "" || !e.FocusModField(ui.WorldMapPlayKey) {
		t.Fatalf("mission 26 follows mission 25 and its button is off: %q", off())
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	p := s.worldPlay
	if p == nil || p.selected < 0 || len(p.route) == 0 {
		t.Fatalf("the press started no travel: %+v", p)
	}
	if p.current != image.Pt(100, 100) || p.missions[p.selected].Number != 26 || p.route[len(p.route)-1] != image.Pt(400, 300) {
		t.Fatalf("the travel runs from %v to mission %d ending at %v", p.current, p.missions[p.selected].Number, p.route[len(p.route)-1])
	}
	if _, err := s.SetWorkspaceField(ui.ModWorldMapScope, ui.WorldMapStepKey, ""); err != nil || s.worldPlay == nil || s.worldPlay.shown == 0 {
		t.Fatalf("a step did not reveal the road: %v", err)
	}
	if err := e.Key("escape"); err != nil {
		t.Fatal(err)
	}
	if s.worldPlay != nil {
		t.Fatal("Esc left the preview running")
	}
	// The campaign's first mission has a point, but without a chosen passage
	// the game opens it at once: the button is off.
	s.inspector.worldArt.data.Missions[10] = 0
	if err := graphField(t, e, worldMapMissionKey, "10"); err != nil {
		t.Fatal(err)
	}
	if off() == "" {
		t.Fatal("the first mission opens without the world map, and its button is on")
	}
}

// The campaign's first mission, whose row the mod lacks, takes the map passage
// and the briefing scroll from the page: each choice writes its key and is one
// undo step, and pressing the scroll in Test path plays the cross.
func TestWorldMapPageOpensTheFirstMissionByScrollAndCross(t *testing.T) {
	_, e, s, _ := graphEditFixture(t, "")
	s.inspector.worldArt = &worldMapAssets{
		desc:    &WorldMapDescription{Records: "registry", Page: WorldMapPagePolicy{WinTravel: true}},
		data:    &globalMapData{Objects: []globalMapObject{{Point: image.Pt(200, 50), Valid: true}}, Missions: map[int]int{10: 0}},
		markers: map[string]*image.RGBA{}, markerTried: map[string]bool{}, texts: map[int]worldMapText{}, reads: map[string]int{},
	}
	for i := 0; i < 20 && !e.FocusModField(ui.WorldMapPlayKey); i++ {
		if err := e.NextModPage(); err != nil {
			t.Fatal(err)
		}
	}
	steps := len(s.undoWorkspace)
	for _, set := range [][2]string{{worldMapMissionKey, "10"}, {worldMapPassageKey, "1"}, {worldMapBriefingKey, "1"}} {
		if err := graphField(t, e, set[0], set[1]); err != nil {
			t.Fatal(err)
		}
	}
	row := func() mod.Mission {
		d, err := mod.ParseMissions("ambush", mod.MissionsFile, []byte(writtenRows(t, s)), nil, "en")
		if err != nil {
			t.Fatal(err)
		}
		m := newMissionIdentity(10, nil, d).row()
		if m == nil {
			return mod.Mission{}
		}
		return *m
	}
	if m := row(); m.Passage != mod.PassageMap || m.BriefingScreen != mod.BriefingScroll || len(s.undoWorkspace) != steps+2 {
		t.Fatalf("written passage %q briefing-screen %q in %d steps", m.Passage, m.BriefingScreen, len(s.undoWorkspace)-steps)
	}
	if !slices.ContainsFunc(s.WorkspaceFields(ui.ModWorldMapScope), func(f ui.InspectionField) bool { return f.Key == "nobriefing" }) {
		t.Fatal("the scroll of a mission without a briefing text is not warned of")
	}
	if !e.FocusModField(ui.WorldMapPlayKey) {
		t.Fatal("no Test path button")
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if p := s.worldPlay; p == nil || !p.scroll || p.travelling() {
		t.Fatalf("Test path does not hold at the scroll: %+v", p)
	}
	if v := s.worldPlay.view(s.inspector.worldMapViewInput(s.worldPlay)); !v.NoTownCard || !v.HideParty {
		t.Fatal("the preview shows the town card or shield during the briefing")
	}
	press := func(slot int) {
		t.Helper()
		at, ok := e.PopupWorldMapPoint(ui.WorldMapCardRect(slot).Min.Add(image.Pt(20, 20)))
		if !ok {
			t.Fatal("the page shows no map")
		}
		mockClicker(t).click(e, image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}, true, "briefing")
	}
	press(-1)
	if p := s.worldPlay; p == nil || !p.scroll {
		t.Fatal("the empty corner started the preview")
	}
	press(0)
	if p := s.worldPlay; p == nil || p.scroll || !p.crossOnly || !p.travelling() || p.missions[p.selected].Number != 10 {
		t.Fatalf("the briefing scroll does not play the cross: %+v", p)
	}
	if err := e.Key("escape"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil || row().BriefingScreen != "" || row().Passage != mod.PassageMap {
		t.Fatalf("the first undo leaves %+v: %v", row(), err)
	}
	if _, err := s.Undo(); err != nil || row().Passage != "" {
		t.Fatalf("the second undo leaves %+v: %v", row(), err)
	}
}
