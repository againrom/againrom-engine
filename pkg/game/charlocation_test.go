package game

import (
	"encoding/json"
	"fmt"
	"image"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
)

// charLocationMissions is the synthetic mod's rows: companion 23 plays 12
// and 13, which has no world-map point, the main party plays 30 and
// companions 23 and 22 play 33.
func charLocationMissions(t *testing.T, roadFrom string) mod.MissionData {
	t.Helper()
	src := campaignFlowRow(12, "party = \"npc23\"\nmap-point = { point = [12, 23], rect = [10, 21, 5, 5] }") +
		campaignFlowRow(13, "party = \"npc23\"") +
		campaignFlowRow(30, "AutoGetMission = 33") +
		campaignFlowRow(33, "party = [\"npc23\", \"npc22\"]\nmap-point = { point = [22, 23], rect = [20, 21, 5, 5] }\n"+roadFrom)
	return campaignFlowRows(t, src)
}

// charLocationFront is a first-game front over the synthetic mod with both
// companions in the catalog.
func charLocationFront(t *testing.T, d mod.MissionData) *FrontEnd {
	t.Helper()
	f := winRouteFirstFront(t, d)
	f.Table.Mods.Catalog = mod.InstallCharacters([]int32{22, 23})
	return f
}

// charLocationPoint is the mission place test of the front's world map.
func charLocationPoint(f *FrontEnd) (worldMapEntryBuilder, func(partyPlace) bool) {
	b := worldMapEntryBuilder{assets: f.worldMapAssets(), in: &f.InstallResources}
	return b, func(p partyPlace) bool { return b.placePoint(p).Enabled }
}

// The places a save's mark holds are read back whatever their number, and a
// mark with none says so: only an older save's are derived from its wins.
func TestEveryPlaceASaveWritesOpensAgain(t *testing.T) {
	many := characterLocations{}
	for i := range 1500 {
		many = append(many, characterLocation{key: fmt.Sprintf("char:c%04d", i), at: partyPlace{placeMission, 10}})
	}
	set := modTestSet(150)
	for _, want := range []characterLocations{many, nil} {
		doc, err := sav.DecodeDocumentData(modTestSAV(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, want); err != nil {
			t.Fatal(err)
		}
		encoded, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := applyModMark(encoded, mapload.ModContext{Set: set}, rules.Rules{})
		if err != nil {
			t.Fatalf("a save with %d places does not open: %v", len(want), err)
		}
		if loaded.locations == nil || !slices.Equal(loaded.locations, want) {
			t.Fatalf("a save with %d places reads %d of them (list read %t)", len(want), len(loaded.locations), loaded.locations != nil)
		}
	}
}

func TestCharacterLocationsDriveTheRoads(t *testing.T) {
	t.Run("first play crosses alone", func(t *testing.T) {
		d := charLocationMissions(t, "")
		f := charLocationFront(t, d)
		_, point := charLocationPoint(f)
		p := passageOf(d, f.Campaign.Value(), f.Town.Done, 30, 33, point, nil)
		if len(p.origins) != 0 || p.kind != passageMap || !p.crossOnly {
			t.Fatalf("passage 30 to 33: origins %v kind %d crossOnly %t, want the cross alone", p.origins, p.kind, p.crossOnly)
		}
	})

	t.Run("two locations draw two roads", func(t *testing.T) {
		d := charLocationMissions(t, "")
		f := charLocationFront(t, d)
		b, point := charLocationPoint(f)
		pointed := f.missionPointed()
		seatTownCarriers(townWin, carrierTown{t: f.Town, n: 12, party: []mapload.PartyMember{{ID: "npc:23"}}, pointed: pointed})
		seatTownCarriers(townWin, carrierTown{t: f.Town, n: 13, party: []mapload.PartyMember{{ID: "npc:23"}}, pointed: pointed})
		if at, _ := f.Town.locations.of("npc:23"); pointed(13) || at != (partyPlace{placeMission, 12}) {
			t.Fatalf("after the win of 13 (point %t) companion 23 stands at %+v, want mission 12", pointed(13), at)
		}
		row := base.PartyIdentity{Identity: 22, TownGrant: true, Chapter: 30, Trigger: base.JoinChapter}
		if !f.joinMember(f.townInstall(), row) {
			t.Fatal("companion 22 did not join the main party")
		}
		if at, ok := f.Town.locations.of("npc:22"); !ok || at != (partyPlace{placeTown, f.Town.townID()}) {
			t.Fatalf("the joined companion stands at %+v (%t), want town %d", at, ok, f.Town.townID())
		}
		seatTownCarriers(townWin, carrierTown{t: f.Town, n: 30, party: f.Carried, pointed: pointed})
		p := passageOf(d, f.Campaign.Value(), f.Town.Done, 30, 33, point, f.Town.locations)
		want := []partyPlace{{placeMission, 12}, {placeMission, 30}}
		if !reflect.DeepEqual(p.origins, want) || p.kind != passageMap || p.crossOnly {
			t.Fatalf("passage 30 to 33: origins %v kind %d crossOnly %t, want %v map", p.origins, p.kind, p.crossOnly, want)
		}
		s := f.TownScreen().(*townScreen)
		if !s.beginWorldMapTravel(30, 33) {
			t.Fatal("mission 33 did not open on the world map")
		}
		v := s.WorldMapView()
		if len(v.Route) < 2 || len(v.Roads) != 1 || len(v.Roads[0]) < 2 {
			t.Fatalf("the world map holds route %d and roads %d, want two roads", len(v.Route), len(v.Roads))
		}
		at := b.placePoint(partyPlace{placeMission, 30}).Anchor
		if v.Roads[0][0] != at || v.Roads[0][len(v.Roads[0])-1] != image.Pt(22, 23) {
			t.Fatalf("the extra road runs %v to %v", v.Roads[0][0], v.Roads[0][len(v.Roads[0])-1])
		}
		left := slices.DeleteFunc(slices.Clone(f.Carried), func(p mapload.PartyMember) bool { return p.ID == "npc:22" })
		seatTownCarriers(townWin, carrierTown{t: f.Town, n: 33, party: left, pointed: pointed})
		if at, _ := f.Town.locations.of("npc:22"); at != (partyPlace{placeMission, 30}) {
			t.Fatalf("companion 22 who left stands at %+v, want mission 30 where he left", at)
		}
	})

	t.Run("road-from forces the origin", func(t *testing.T) {
		d := charLocationMissions(t, "road-from = 12\n")
		f := charLocationFront(t, d)
		_, point := charLocationPoint(f)
		locations := characterLocations{
			{key: "npc:23", at: partyPlace{placeMission, 12}},
			{key: "npc:22", at: partyPlace{placeMission, 30}},
		}
		p := passageOf(d, f.Campaign.Value(), f.Town.Done, 30, 33, point, locations)
		want := []partyPlace{{placeMission, 12}}
		if !reflect.DeepEqual(p.origins, want) || p.kind != passageMap || p.crossOnly {
			t.Fatalf("passage 30 to 33: origins %v kind %d crossOnly %t, want %v map", p.origins, p.kind, p.crossOnly, want)
		}
	})

	t.Run("mod mark round-trips locations", func(t *testing.T) {
		d := charLocationMissions(t, "")
		locations := characterLocations{
			{key: "npc:22", at: partyPlace{placeMission, 30}},
			{key: "npc:23", at: partyPlace{placeMission, 12}},
		}
		set := modTestSet(150)
		doc, err := sav.DecodeDocumentData(modTestSAV(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, locations); err != nil {
			t.Fatal(err)
		}
		mark, ok, err := readModMark(doc)
		if err != nil || !ok || len(mark.Locations) != 2 {
			t.Fatalf("the mark holds %+v (%t, %v)", mark.Locations, ok, err)
		}
		encoded, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		if !exceedsSAV(encoded) {
			t.Fatal("a save whose mark holds locations is not SAVX")
		}
		loaded, err := applyModMark(encoded, mapload.ModContext{Set: set}, rules.Rules{})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(loaded.locations, locations) {
			t.Fatalf("the marked load reads %v, want %v", loaded.locations, locations)
		}
		mark.Locations = nil
		payload, err := json.Marshal(mark)
		if err != nil {
			t.Fatal(err)
		}
		if err := sav.SetNativeMods(&doc.State, payload); err != nil {
			t.Fatal(err)
		}
		older, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		without, err := applyModMark(older, mapload.ModContext{Set: set}, rules.Rules{})
		if err != nil || len(without.locations) != 0 {
			t.Fatalf("an older mark reads %v (%v), want no locations", without.locations, err)
		}
		won := func(n int) bool { return n == 12 || n == 13 || n == 30 }
		derived := deriveLocations(d, won, charLocationFront(t, d).missionPointed())
		if !reflect.DeepEqual(derived, characterLocations{{key: "npc:23", at: partyPlace{placeMission, 12}}}) {
			t.Fatalf("the wins derive %v, want npc:23 at mission 12", derived)
		}
	})
}
