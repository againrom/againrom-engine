package game

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type savedGroups = [ui.SelectionGroups][]uint32

func liveGroups(t *testing.T, f *FrontEnd) savedGroups {
	t.Helper()
	app, ok := f.LiveApplication()
	if !ok {
		t.Fatal("no live application")
	}
	return app.Groups
}

// A mission file with numbered groups gives them to the player in both games.
// An id no unit has is skipped, a file without groups gives none, and our
// SAVE writes the groups a cold LOAD gives back. A list the player left alone
// keeps its order; a group whose units are gone leaves the file. The first
// game holds a unit in the last group that lists it (SAV-1487).
func TestMissionFileGroupsReachTheDigitsInBothGames(t *testing.T) {
	first := func(raw []byte) *FrontEnd {
		t.Helper()
		f := currentPoolFixtureFront(t, 91, 92)
		f.Campaign = resolved(saveCampaign(), nil)
		open, town, err := f.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatalf("LOAD: town %v, %v", town, err)
		}
		if err := f.App("groups").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		return f
	}
	save := func(f *FrontEnd) ([]byte, sav.DocumentData) {
		t.Helper()
		s, label, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatalf("SAVE: %v", err)
		}
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		return raw, doc
	}
	absent := func(doc sav.DocumentData, groups ...int) {
		t.Helper()
		for _, n := range groups {
			if _, present, err := doc.State.ReadLeaf(sav.ObjectGroupPath(n)); present || err != nil {
				t.Fatalf("group %d is in the file: %v", n, err)
			}
		}
	}

	const gone = 77
	a, b := uint32(1234007), uint32(2345009)
	actors := []*poolFixtureActor{
		{mapID: 91, cell: 0x100f, hp: 10, maxHP: 100, mana: 10, maxMana: 100, profile: literalProfile1107(), runtime: &a},
		{mapID: 92, cell: 0x1211, hp: 20, maxHP: 100, mana: 10, maxMana: 100, profile: literalProfile1107(), runtime: &b},
	}
	front := currentPoolFixtureFront(t, 91, 92)
	front.Campaign = resolved(saveCampaign(), nil)
	plain := completeDocumentTail1115(t, front, clockFixture1112(9343, 584, actors...))
	f := first(plain)
	if got := liveGroups(t, f); !reflect.DeepEqual(got, savedGroups{}) {
		t.Fatalf("a file without groups gave %v", got)
	}
	entity := map[uint32]uint32{}
	for _, e := range f.live.world.Entities() {
		entity[e.SourceBinding.RuntimeID] = uint32(e.ID)
	}
	both := []uint32{entity[a], entity[b]}
	slices.Sort(both)

	source, err := sav.DecodeDocumentData(plain)
	if err != nil {
		t.Fatal(err)
	}
	sav.SetObjectGroup(&source.State, 0, []uint32{b, gone})
	sav.SetObjectGroup(&source.State, 3, []uint32{b, a})
	sav.SetObjectGroup(&source.State, 9, []uint32{gone})
	raw, err := sav.EncodeDocumentData(source)
	if err != nil {
		t.Fatal(err)
	}
	want := savedGroups{3: both}
	f = first(raw)
	if got := liveGroups(t, f); !reflect.DeepEqual(got, want) {
		t.Fatalf("groups after LOAD %v, want %v", got, want)
	}
	written, doc := save(f)
	if got := appLeafInts(t, &doc, sav.ObjectGroupPath(3)); !slices.Equal(got, []uint32{b, a}) {
		t.Fatalf("Group3 %v, want the file's own order", got)
	}
	absent(doc, 0, 1, 9)
	if got := liveGroups(t, first(written)); !reflect.DeepEqual(got, want) {
		t.Fatalf("groups after our SAVE and LOAD %v, want %v", got, want)
	}
	f.live.view.SetEntities(nil)
	if got := liveGroups(t, f); !reflect.DeepEqual(got, savedGroups{}) {
		t.Fatalf("groups with no unit left %v", got)
	}

	// The digits outlive a won mission: the members carry the groups of their
	// units, and the next mission numbers their new units (SAV-1975).
	home := []mapload.PartyMember{{ID: "hero"}, {ID: "joined"}, {ID: "companion"}}
	keepDigits(home, []mapload.PartyMember{{ID: "hero"}, {ID: "companion"}}, []sim.EntityID{4, 9},
		map[sim.EntityID]mapload.PartyMember{12: {ID: "joined"}}, savedGroups{1: {4, 9}, 7: {12, gone}})
	if got, next := digitGroups(home, []sim.EntityID{21, 22, 23}), (savedGroups{1: {21, 23}, 7: {22}}); !reflect.DeepEqual(got, next) {
		t.Fatalf("groups of the next mission %v, want %v", got, next)
	}

	// A town SAVE writes the members' groups, in the loaded file's order
	// first; a file whose members are in no group gives none.
	loaded := sav.DocumentStateData{RootKind: 17}
	sav.SetObjectGroup(&loaded, 2, []uint32{5, gone, 1})
	sav.SetObjectGroup(&loaded, 6, []uint32{gone})
	for _, unavailable := range []string{"", "unsupported topology"} {
		city := &SnapshotOriginalCity{Unavailable: unavailable, loadedState: loaded,
			Document: sav.CityData{State: sav.CityStateData{RootKind: 17, ValueRecords: loaded.ValueRecords}}}
		options, err := townApplicationOptions(city)
		if err != nil {
			t.Fatal(err)
		}
		units := []numberedUnit{{1, 1 << 2}, {5, 1 << 2}, {8, 1 << 2}}
		if unavailable != "" {
			units = []numberedUnit{{1, 0}, {5, 0}}
		}
		town := sav.CityData{State: sav.NewCityStateData("Hero")}
		writeTownGroups(&town, options, units, false)
		state := sav.DocumentData{State: sav.DocumentStateData{RootKind: 17, DirectoryRecords: town.State.DirectoryRecords, ValueRecords: town.State.ValueRecords}}
		absent(state, 0, 6)
		if unavailable != "" {
			absent(state, 2)
		} else if got := appLeafInts(t, &state, sav.ObjectGroupPath(2)); !slices.Equal(got, []uint32{5, 1, 8}) {
			t.Fatalf("town Group2 %v, want its members", got)
		}
	}

	// A second-game town file binds nobody: a member takes the groups of the
	// id his own record holds.
	s := &CampaignSession{originalCity: &originalCitySaveState{unavailable: errors.New("second game"), loadedState: loaded},
		Carried: []mapload.PartyMember{{ID: "hero", Digits: 1}, {ID: "companion"}, {ID: "third"}}}
	chars := []sav.Character{{RuntimeID: 1}, {RuntimeID: 9}, {RuntimeID: 5}}
	s.loadDigits(chars, true, sim.ScriptROM2)
	if got := []uint16{s.Carried[0].Digits, s.Carried[1].Digits, s.Carried[2].Digits}; !slices.Equal(got, []uint16{1 << 2, 0, 1 << 2}) {
		t.Fatalf("digits of a second-game town file %v", got)
	}
	sav.SetObjectGroup(&s.originalCity.loadedState, 7, []uint32{1})
	s.loadDigits(chars, false, sim.ScriptROM1)
	if got := s.Carried[0].Digits; got != 1<<7 {
		t.Fatalf("first-game town LOAD kept groups %#x, want only group 7", got)
	}

	nodes := secondMissionStoreNodes(4, 0, -1)
	for i := range nodes {
		if nodes[i].Name == "Objects" {
			nodes[i].Children = append([]synth.RegNode{{Name: "Group2", Kind: 0x06, Ints: []int32{gone, 1}},
				{Name: "Group5", Kind: 0x02, Int: 1}}, nodes[i].Children...)
		}
	}
	second, _, _ := secondMissionLoadFile(t, secondMissionFile(secondMissionFixtureHero(), synth.Reg(0x11, nodes)))
	hero := []uint32{uint32(secondMissionActor(t, second.live.world).ID)}
	want = savedGroups{2: hero, 5: hero}
	if got := liveGroups(t, second); !reflect.DeepEqual(got, want) {
		t.Fatalf("second game: groups after LOAD %v, want %v", got, want)
	}
	written, doc = save(second)
	absent(doc, 0, 3)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), written, 0o600); err != nil {
		t.Fatal(err)
	}
	cold, _ := secondMissionLoad(t, dir, "game0001.sav")
	if got := liveGroups(t, cold); !reflect.DeepEqual(got, want) {
		t.Fatalf("second game: groups after our SAVE and LOAD %v, want %v", got, want)
	}
}
