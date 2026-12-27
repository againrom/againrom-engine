package game

import (
	"encoding/binary"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
)

func constructedTown(n int) sav.CityData {
	actors := make([]archiveIndex, n)
	for i := range actors {
		actors[i] = archiveIndex(i + 2)
	}
	return sav.CityData{Players: []archiveIndex{1}, Objects: []sav.CityObjectData{
		{Class: "Player", Player: &sav.CityPlayerData{Groups: []sav.CityGroupData{expectedTownGroup(actors...)}}},
	}}
}

func expectedTownGroup(actors ...archiveIndex) sav.CityGroupData {
	raw := make([]byte, 80)
	raw[0x45] = 1
	return sav.CityGroupData{Raw80: raw, F44: nativeCityPlayerIdentity, Actors: actors}
}

func TestLoadedCityGroupsFollowMembersAndGiveEachJoinerAGroup(t *testing.T) {
	unit := func(identity uint32) sav.CityObjectData {
		token := make([]byte, 37)
		binary.LittleEndian.PutUint32(token[29:], identity)
		return sav.CityObjectData{Class: "Human", Unit: &sav.CityUnitData{Token: token}}
	}
	fixed := make([]byte, 51)
	binary.LittleEndian.PutUint32(fixed[47:], 0x2c1ed70)
	raw := func(b byte) []byte { r := make([]byte, 80); r[0] = b; return r }
	loaded := &SnapshotOriginalCity{
		Document: sav.CityData{Players: []archiveIndex{1}, Objects: []sav.CityObjectData{
			{Class: "Player", Player: &sav.CityPlayerData{Fixed: fixed, Groups: []sav.CityGroupData{
				{Raw80: raw(1), F1c: 7, F44: 0x2c1ed70, Actors: []archiveIndex{3}},
				{Raw80: raw(2), F40: 0x5555, F44: 0x2c1ed70, Actors: []archiveIndex{2}},
				{Raw80: raw(3), F44: 0x2c1ed70, Actors: []archiveIndex{4, 5}},
				{Raw80: raw(4), F44: 0x2c1ed70, Actors: []archiveIndex{4}},
			}}},
			unit(0xa0), unit(0xb0), unit(0xc0), unit(0xd0),
		}},
		Bindings: []SnapshotCityBinding{{Identity: 0xa0, PartyID: "a"}, {Identity: 0xb0, PartyID: "b"}, {Identity: 0xc0, PartyID: "gone"}, {Identity: 0xd0, PartyID: "old"}},
	}
	// "old" was hired before the load and stays in its loaded group; the
	// type-5 and type-3 squads were hired after it, in that order.
	party := []mapload.PartyMember{{ID: "a"}, {ID: "b"}, {ID: "joiner"}, {ID: "old", MercenaryType: 4},
		{ID: "m5", MercenaryType: 5}, {ID: "m3a", MercenaryType: 3}, {ID: "m3b", MercenaryType: 3}}
	written := constructedTown(len(party))
	order := writeCityGroups(&written, party, cityGroupsFromLoaded(party, loaded))
	if !slices.Equal(order, []int{1, 0, 3, 2, 4, 5, 6}) {
		t.Fatalf("group order %v", order)
	}
	want := []sav.CityGroupData{
		{Raw80: raw(1), F1c: 7, F44: nativeCityPlayerIdentity, Actors: []archiveIndex{3}},
		{Raw80: raw(2), F44: nativeCityPlayerIdentity, Actors: []archiveIndex{2}},
		{Raw80: raw(3), F44: nativeCityPlayerIdentity, Actors: []archiveIndex{5}},
		expectedTownGroup(4),
		expectedTownGroup(6),
		expectedTownGroup(7, 8),
	}
	if got := written.Objects[0].Player.Groups; !reflect.DeepEqual(got, want) {
		t.Fatalf("written groups %+v, want %+v", got, want)
	}
}

func TestCityGroupsWithoutALoadedTownPutEachHireInItsOwnGroup(t *testing.T) {
	party := []mapload.PartyMember{{ID: "hero"}, {ID: "m5", MercenaryType: 5}, {ID: "m3a", MercenaryType: 3}, {ID: "m3b", MercenaryType: 3}, {ID: "joiner"}}
	written := constructedTown(len(party))
	order := writeCityGroups(&written, party, nil)
	if !slices.Equal(order, []int{0, 4, 1, 2, 3}) {
		t.Fatalf("group order %v", order)
	}
	want := []sav.CityGroupData{
		expectedTownGroup(2, 6),
		expectedTownGroup(3),
		expectedTownGroup(4, 5),
	}
	if got := written.Objects[0].Player.Groups; !reflect.DeepEqual(got, want) {
		t.Fatalf("written groups %+v, want %+v", got, want)
	}

	plain := []mapload.PartyMember{{ID: "hero"}, {ID: "joiner"}}
	unhired := constructedTown(len(plain))
	if order := writeCityGroups(&unhired, plain, nil); !slices.Equal(order, []int{0, 1}) || !reflect.DeepEqual(unhired, constructedTown(len(plain))) {
		t.Fatalf("a town with no loaded document and no hire changed its one group: %v", order)
	}
}

// A town SAVE writes a group whose members all left only when the written
// Player's participant word +28 is one (SAV-1251, SAV-1234). The town's
// Player is the human one, word zero, so the emptied group is not written,
// whether or not a LOAD read the groups. Control: word one writes it empty.
func TestCitySaveDropsAnEmptiedGroupOfTheHumanPlayer(t *testing.T) {
	raw := func(b byte) []byte { r := make([]byte, 80); r[0] = b; return r }
	live := []cityLiveGroup{
		{Payload: sav.CityGroupData{Raw80: raw(1), F44: nativeCityPlayerIdentity}, Members: []string{"left"}},
		{Payload: sav.CityGroupData{Raw80: raw(2), F44: nativeCityPlayerIdentity}, Members: []string{"hero"}},
	}
	party := []mapload.PartyMember{{ID: "hero"}}
	both := []sav.CityGroupData{{Raw80: raw(1), F44: nativeCityPlayerIdentity}, {Raw80: raw(2), F44: nativeCityPlayerIdentity, Actors: []archiveIndex{2}}}
	for _, tc := range []struct {
		word uint32
		want []sav.CityGroupData
	}{
		{0, both[1:]},
		{1, both},
	} {
		written := constructedTown(len(party))
		fixed := make([]byte, 51)
		binary.LittleEndian.PutUint32(fixed[15:], tc.word)
		written.Objects[0].Player.Fixed = fixed
		if order := writeCityGroups(&written, party, live); !slices.Equal(order, []int{0}) {
			t.Fatalf("word %d: group order %v", tc.word, order)
		}
		if got := written.Objects[0].Player.Groups; !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("word %d: written groups %+v, want %+v", tc.word, got, tc.want)
		}
		if got := liveGroupIDs(live); !reflect.DeepEqual(got, [][]string{{"left"}, {"hero"}}) {
			t.Fatalf("word %d: the write changed the live groups to %v", tc.word, got)
		}
	}
}

// A town SAVE after a LOAD removes the emptied group from the live list too,
// so the town that plays on holds what its file holds. The control, a town no
// LOAD set, keeps the group.
func TestCitySaveRemovesAnEmptiedGroupFromALoadedTown(t *testing.T) {
	party := []mapload.PartyMember{{ID: "hero"}}
	for _, loaded := range []bool{true, false} {
		town := &Town{cityGroupsLoaded: loaded, cityGroups: []cityLiveGroup{
			{Payload: cityConstructedGroup(), Members: []string{"left"}},
			{Payload: cityConstructedGroup(), Members: []string{"hero"}},
		}}
		town.pruneCityGroupsForSave(party)
		want := [][]string{{"left"}, {"hero"}}
		if loaded {
			want = want[1:]
		}
		if got := liveGroupIDs(town.cityGroups); !reflect.DeepEqual(got, want) {
			t.Fatalf("loaded %t: live groups %v, want %v", loaded, got, want)
		}
	}
}
