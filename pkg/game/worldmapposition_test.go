package game

import (
	"encoding/binary"
	"image"
	"reflect"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// positionRegistry is the world-map fixture's registry with a second mission
// object: MapPoint 0 at (2,3), mission 30's object at (32,23) carrying a
// picture and mission 31's at (20,30) carrying none.
func positionRegistry() []byte {
	point := func(name string, x, y int32, picture string) synth.RegNode {
		n := synth.RegNode{Name: name, Kind: kindDir, Children: []synth.RegNode{
			{Name: "MapPoint", Kind: kindIntArray, Ints: []int32{x, y}},
			{Name: "MapRect", Kind: kindIntArray, Ints: []int32{x - 1, y - 1, 3, 3}},
		}}
		if picture != "" {
			n.Children = append(n.Children, synth.RegNode{Name: "Picture", Kind: 0, Str: picture})
		}
		return n
	}
	return synth.Reg(kindRoot, []synth.RegNode{
		{Name: "General", Kind: kindDir, Children: []synth.RegNode{{Name: "ObjectCount", Kind: kindInt, Int: 3}}},
		point("MapObject1", 2, 3, ""), point("MapObject2", 20, 30, ""), point("MapObject3", 32, 23, "absent-marker"),
		{Name: "MissionObjects", Kind: kindDir, Children: []synth.RegNode{
			{Name: "Mission30", Kind: kindInt, Int: 3},
			{Name: "Mission31", Kind: kindInt, Int: 2},
		}},
	})
}

// positionFront is a first-game town over positionRegistry with mission 30
// offered. restored seats a loaded campaign record whose first-MapPoint word
// is set and which carries markers; otherwise the town holds no loaded record.
func positionFront(t *testing.T, restored bool, markers []sav.CampaignMarker) *FrontEnd {
	t.Helper()
	c := townCampaign(t)
	town := NewTown(c)
	if restored {
		projection := campaignProjectionAt(c, 30)
		projection.Main.Announced = true
		projection.FirstMapPoint = true
		projection.Markers = markers
		progress, err := campaignProgressFromSAV(c, projection)
		if err != nil {
			t.Fatal(err)
		}
		town = newTownFromCampaignProgress(c, progress)
	} else {
		town.Arrive()
		town.announceMission(30)
	}
	f := &FrontEnd{InstallResources: InstallResources{Campaign: resolved(c, nil), Archives: &Archives{Containers: worldMapFixtureFSWith(t, positionRegistry())}, Font: resolved(missionFont(), nil)}, CampaignSession: CampaignSession{Town: town}}
	seed := currentTrainingCity(t)
	f.Table, f.Carried = seed.Table, mapload.CloneParty(seed.Carried)
	return f
}

// townSAV is the town SAV a SAVE of f writes now.
func townSAV(t *testing.T, f *FrontEnd) []byte {
	t.Helper()
	snapshot, label, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(snapshot, label)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// withFirstMapPointWord is raw with the campaign's +0x120 word replaced. The
// document encoder writes only 0 and 1, as the original's writer does; a
// larger word is put in the one byte where those two encodings differ.
func withFirstMapPointWord(t *testing.T, raw []byte, word uint32) []byte {
	t.Helper()
	encode := func(w uint32) []byte {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		doc.Campaign.Scalars[4] = w
		out, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if word <= 1 {
		return encode(word)
	}
	clear, set := encode(0), encode(1)
	var at []int
	for i := range set {
		if i < len(clear) && set[i] != clear[i] {
			at = append(at, i)
		}
	}
	if len(clear) != len(set) || len(at) != 1 {
		t.Fatalf("the word's encodings differ at %v over %d and %d bytes, want one byte", at, len(clear), len(set))
	}
	binary.LittleEndian.PutUint32(set[at[0]:], word)
	return set
}

// A town SAVE writes the first-MapPoint word from where the party stands on
// the world map: 1 on MapPoint 0, 0 on the point of a won mission whose
// successor's road it is on (SAV-1331).
func TestTownSaveWritesTheFirstMapPointWordFromThePartysPosition(t *testing.T) {
	for _, restored := range []bool{true, false} {
		home := positionFront(t, restored, nil)
		if got := savCampaign(t, townSAV(t, home)).FirstMapPoint; !got {
			t.Fatalf("restored %v: town SAVE before the map = word %v, want set", restored, got)
		}
		home.TownScreen().(*townScreen).Choose(3)
		if got := savCampaign(t, townSAV(t, home)).FirstMapPoint; !got {
			t.Fatalf("restored %v: town SAVE on MapPoint 0 = word %v, want set", restored, got)
		}

		away := positionFront(t, restored, nil)
		screen := away.TownScreen().(*townScreen)
		if !screen.beginWorldMapTravel(31, 30) {
			t.Fatalf("restored %v: the road from mission 31 to mission 30 did not start", restored)
		}
		if got := screen.WorldMapView().Position; got != image.Pt(20, 30) {
			t.Fatalf("restored %v: the party stands at %v, want mission 31's point", restored, got)
		}
		if got := savCampaign(t, townSAV(t, away)).FirstMapPoint; got {
			t.Fatalf("restored %v: town SAVE away from MapPoint 0 = word %v, want clear", restored, got)
		}
	}
}

// LOAD places the party by the word (SAV-1331, SAV-CAMPPOS-072): any nonzero
// word on MapPoint 0, where the map offers the latched missions' scrolls; 0
// on the selected mission's map object, where it offers none.
func TestLoadPlacesThePartyByTheFirstMapPointWord(t *testing.T) {
	away := positionFront(t, true, nil)
	screen := away.TownScreen().(*townScreen)
	if !screen.beginWorldMapTravel(31, 30) {
		t.Fatal("the road from mission 31 to mission 30 did not start")
	}
	raw := townSAV(t, away)
	if got := savCampaign(t, raw); got.FirstMapPoint || got.SelectedMission != 30 {
		t.Fatalf("away SAVE = word %v selected %d, want clear and 30", got.FirstMapPoint, got.SelectedMission)
	}
	for _, tc := range []struct {
		word   uint32
		want   image.Point
		scroll bool
	}{
		{0, image.Pt(32, 23), false},
		{1, image.Pt(2, 3), true},
		{2, image.Pt(2, 3), true},
	} {
		g := &FrontEnd{InstallResources: away.InstallResources}
		if open, town, err := g.RestoreOriginal(withFirstMapPointWord(t, raw, tc.word)); err != nil || open != nil || !town {
			t.Fatalf("word %d: restore = opener %v town %v err %v", tc.word, open != nil, town, err)
		}
		back := g.TownScreen().(*townScreen)
		back.Choose(3)
		view := back.WorldMapView()
		if view.Position != tc.want || view.HideScrolls == tc.scroll {
			t.Fatalf("word %d: position %v scrolls hidden %v, want %v and %v", tc.word, view.Position, view.HideScrolls, tc.want, !tc.scroll)
		}
		if tc.scroll && (len(view.Missions) != 1 || view.Missions[0].Number != 30 || len(view.Route) != 0) {
			t.Fatalf("word %d: scrolls %+v route %v, want mission 30's scroll and no road", tc.word, view.Missions, view.Route)
		}
	}
}

// A restored marker entry paints the picture its own path names at its two
// trailing words, also for a mission whose registry row carries none, and a SAVE writes every restored
// entry back with its mission, path and two trailing words (SAV-1473,
// SAV-CAMPMARK-073, TOWN-123).
func TestRestoredMarkerEntriesPaintTheirOwnPictureAndSaveTheirFields(t *testing.T) {
	markers := []sav.CampaignMarker{
		{Value: 30, Picture: `main\graphics\Global.Map\boss.256`},
		{Value: 31, Picture: `main\graphics\Global.Map\absent-marker.256`, Field0: 5, Field1: 6},
	}
	f := positionFront(t, true, markers)
	raw := townSAV(t, f)
	if got := savCampaign(t, raw).Markers; !reflect.DeepEqual(got, markers) {
		t.Fatalf("SAVE markers = %+v, want %+v", got, markers)
	}

	g := &FrontEnd{InstallResources: f.InstallResources}
	if open, town, err := g.RestoreOriginal(raw); err != nil || open != nil || !town {
		t.Fatalf("restore = opener %v town %v err %v", open != nil, town, err)
	}
	g.Table, g.Carried = f.Table, mapload.CloneParty(f.Carried)
	screen := g.TownScreen().(*townScreen)
	screen.Choose(3)
	boss, absent := seedWorldMapMarker(g, "boss"), seedWorldMapMarker(g, "absent-marker")
	view := screen.WorldMapView()
	if len(view.Missions) != 1 || view.Missions[0].Number != 30 || view.Missions[0].Marker != boss {
		t.Fatalf("mission 30's scroll marker = %+v, want its entry's own picture", view.Missions)
	}
	if want := []ui.WorldMapMarker{{At: image.Pt(5, 6), Picture: absent}}; !reflect.DeepEqual(view.Markers, want) {
		t.Fatalf("map markers = %+v, want mission 31's entry picture at its two words", view.Markers)
	}
	if got := savCampaign(t, townSAV(t, g)).Markers; !reflect.DeepEqual(got, markers) {
		t.Fatalf("SAVE after LOAD markers = %+v, want %+v", got, markers)
	}
}
