package game

import (
	"image"
	"slices"
	"testing"
	"time"

	"againrom/pkg/mod"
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
		if err := e.Key("package"); err != nil {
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
	at := image.Pt(300, 200)
	p := view.Min.Add(at)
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
