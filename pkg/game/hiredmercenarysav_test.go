package game

import (
	"encoding/binary"
	"reflect"
	"testing"

	"againrom/pkg/formats/sav"
)

// townActor is one actor of a town SAV as its Player's groups list it.
type townActor struct {
	Class    string
	Identity uint32
	Runtime  uint32
	Row      byte
	Word     uint16
}

func townActorGroups(t *testing.T, raw []byte) [][]townActor {
	t.Helper()
	file, err := sav.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	city, err := file.CityProvenance()
	if err != nil {
		t.Fatal(err)
	}
	data := city.Data()
	if len(data.Players) != 1 || data.Objects[data.Players[0]-1].Player == nil {
		t.Fatal("town SAV has no single Player")
	}
	var out [][]townActor
	for _, group := range data.Objects[data.Players[0]-1].Player.Groups {
		var actors []townActor
		for _, a := range group.Actors {
			o := data.Objects[a-1]
			tok := o.Unit.Token
			actors = append(actors, townActor{Class: o.Class, Identity: binary.LittleEndian.Uint32(tok[29:33]),
				Runtime: binary.LittleEndian.Uint32(tok[12:16]), Row: tok[16], Word: binary.LittleEndian.Uint16(tok[17:19])})
		}
		out = append(out, actors)
	}
	return out
}

// A hire of two types is real actors in the Player's groups: one fresh group
// per hired type in hire order, each Human holding his row's word (PARTY-040,
// SAV-617, SAV-1474). LOAD rebuilds them from the file's groups with the
// runtime ids and words the records hold, and the next SAVE writes them back
// unchanged (SAV-GRPLOAD-560, SAV-TOKEN-034). The ids 17 to 21 and the word
// 0x18 stand for a file the engine did not write: ids the original's
// allocator gave and a word another install's row gives.
func TestTwoHiredTypesSaveAsTwoGroupsAndLoadWithTheirSavedIDsAndWords(t *testing.T) {
	f, newFront := cityRosterHiredFixture(t, []int{4, 3}, []int{2, 3})
	first := townActorGroups(t, cityProjectionSave(t, f))
	if len(first) != 3 || len(first[1]) != 2 || len(first[2]) != 3 {
		t.Fatalf("groups %+v, want the party's group then a type-4 group of 2 and a type-3 group of 3", first)
	}
	for g, group := range first[1:] {
		for _, a := range group {
			if a.Class != "Human" || a.Row != group[0].Row || a.Word != 0x17 {
				t.Fatalf("hire group %d actor %+v, want a Human of one row with the row's word 0x17", g, a)
			}
		}
	}
	if first[1][0].Row == first[2][0].Row {
		t.Fatal("the two hired types share one row")
	}

	raw := cityProjectionSave(t, f)
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	hired := map[uint32]bool{}
	for _, group := range first[1:] {
		for _, a := range group {
			hired[a.Identity] = true
		}
	}
	want := slicesOfGroups(first)
	next := uint32(17)
	for g := 1; g < len(want); g++ {
		for i := range want[g] {
			want[g][i].Runtime = next
			next++
		}
	}
	want[2][0].Word = 0x18
	for i := range doc.Objects {
		r := &doc.Objects[i]
		identity, err := savedStructureValue(r, "Identity")
		if err != nil || !hired[identity] {
			continue
		}
		for _, group := range want[1:] {
			for _, a := range group {
				if a.Identity == identity {
					mustSetValue(r, "RuntimeID", a.Runtime)
					mustSetValue(r, "T0E", uint32(a.Word))
				}
			}
		}
	}
	patched, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := townActorGroups(t, patched); !reflect.DeepEqual(got, want) {
		t.Fatalf("patched file %+v, want %+v", got, want)
	}

	cold := cityProjectionLoad(t, patched, newFront)
	if len(cold.Town.cityGroups) != 3 || len(cold.Town.cityGroups[1].Members) != 2 || len(cold.Town.cityGroups[2].Members) != 3 {
		t.Fatalf("loaded groups %+v, want the file's three groups", cold.Town.cityGroups)
	}
	for _, id := range cold.Town.cityGroups[2].Members[:1] {
		for _, m := range cold.Carried {
			if m.ID == id && m.Class != 0x18 {
				t.Fatalf("loaded hire %s holds word %#x, want the saved 0x18", id, m.Class)
			}
		}
	}
	if got := townActorGroups(t, cityProjectionSave(t, cold)); !reflect.DeepEqual(got, want) {
		t.Fatalf("SAVE after LOAD wrote %+v, want %+v", got, want)
	}
}

func slicesOfGroups(in [][]townActor) [][]townActor {
	out := make([][]townActor, len(in))
	for i, g := range in {
		out[i] = append([]townActor(nil), g...)
	}
	return out
}

// A hire after a LOAD takes an id no loaded Token holds; the loaded Humans 1
// and 2 keep theirs beside Items and Effects 3 to 7 (SAV-1371, SAV-617).
func TestHiresAfterLoadTakeRuntimeIDsNoLoadedTokenHolds(t *testing.T) {
	renumber := func(raw []byte) []byte {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		humans, others := uint32(0), uint32(2)
		for i := range doc.Objects {
			r := &doc.Objects[i]
			switch r.Class {
			case "Human":
				humans++
				mustSetValue(r, "RuntimeID", humans)
			case "Weapon", "Effect":
				others++
				mustSetValue(r, "RuntimeID", others)
			}
		}
		if humans != 2 || others != 7 {
			t.Fatalf("source holds %d Humans and Items and Effects up to %d, want 2 and 7", humans, others)
		}
		out, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	f, _ := cityRosterFixtureOver(t, []int{3}, []int{2}, true, renumber)
	doc, err := sav.DecodeDocumentData(cityProjectionSave(t, f))
	if err != nil {
		t.Fatal(err)
	}
	held := map[uint32]string{}
	var humans []uint32
	for i := range doc.Objects {
		r := &doc.Objects[i]
		if r.Class != "Human" && r.Class != "Weapon" && r.Class != "Effect" {
			continue
		}
		id, err := savedStructureValue(r, "RuntimeID")
		if err != nil {
			t.Fatal(err)
		}
		if other, dup := held[id]; dup {
			t.Fatalf("id %d is held by %s and %s", id, other, r.Class)
		}
		held[id] = r.Class
		if r.Class == "Human" {
			humans = append(humans, id)
		}
	}
	if len(humans) != 4 || humans[0] != 1 || humans[1] != 2 {
		t.Fatalf("Human ids %v, want the loaded 1 and 2 then two hires", humans)
	}
	for _, id := range humans[2:] {
		if id <= 7 {
			t.Fatalf("hire took id %d, held by a loaded Item or Effect", id)
		}
	}
}
