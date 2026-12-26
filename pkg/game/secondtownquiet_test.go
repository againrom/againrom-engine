package game

import (
	"encoding/binary"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/itemvalue"
	"againrom/pkg/sim"
)

func quietDoc(t *testing.T, raw []byte) sav.DocumentData {
	t.Helper()
	doc, err := sav.DecodeDocumentData(withoutEngineDocument(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func quietBytes(t *testing.T, doc sav.DocumentData) []byte {
	t.Helper()
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// quietTown is the records of a town with the hero, two companions, worn
// pieces and bags.
func quietTown(t *testing.T) sav.DocumentData {
	t.Helper()
	return quietDoc(t, exportTown(t, coldIdentityTown(t, druidsTownFile())))
}

func quietHero(t *testing.T, doc *sav.DocumentData) *sav.DocumentRecordData {
	t.Helper()
	i, err := secondTownHeroRecord(*doc)
	if err != nil {
		t.Fatal(err)
	}
	return &doc.Objects[i-1]
}

func quietSelection(t *testing.T, doc *sav.DocumentData, keys ...uint32) {
	t.Helper()
	st := &doc.State
	if _, err := patchStateLeaf(st.RootKind, st.DirectoryRecords, st.ValueRecords, "/Objects/Selection", func(leaf *sav.CityStateValueData) error {
		leaf.Bytes = nil
		for _, k := range keys {
			leaf.Bytes = binary.LittleEndian.AppendUint32(leaf.Bytes, k)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func quietSet(t *testing.T, r *sav.DocumentRecordData, name string, v uint32) {
	t.Helper()
	if err := savedStructureSetValue(r, name, v); err != nil {
		t.Fatal(err)
	}
}

func quietValue(t *testing.T, r *sav.DocumentRecordData, name string) uint32 {
	t.Helper()
	v, err := savedStructureValue(r, name)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

type quietFields struct {
	Index, Weight, Total uint32
	Preference, Selected []byte
	Words                map[uint32][][2]uint32
	Cells                [9]sav.SecondBuffer
	Places               []sav.SecondLocation
}

func quietRead(t *testing.T, doc *sav.DocumentData) quietFields {
	t.Helper()
	hero := quietHero(t, doc)
	player := &doc.Objects[doc.Players[0]-1]
	leaf, _, err := doc.State.ReadLeaf("/Objects/Selection")
	if err != nil {
		t.Fatal(err)
	}
	out := quietFields{Index: quietValue(t, hero, "Inventory1C"), Weight: quietValue(t, hero, "Inventory20"), Total: quietValue(t, player, "F48"),
		Preference: documentRawBytes(t, player, "PRaw36"), Selected: append([]byte{}, leaf.Bytes...),
		Words: map[uint32][][2]uint32{}, Cells: doc.SecondTail.Buffers, Places: doc.SecondTail.Locations}
	for i := range out.Cells {
		out.Cells[i].Data = append([]byte{}, out.Cells[i].Data...)
	}
	for i := range doc.Objects {
		if doc.Objects[i].Class != "Human" {
			continue
		}
		id := quietValue(t, &doc.Objects[i], "U148") & 0xffff
		for _, name := range []string{sav.HeldWeaponField, sav.HeldShieldField, sav.WornField, "Inventory"} {
			for _, slot := range doc.Objects[i].RefSlots {
				for _, ref := range slot.Objects {
					if slot.Name == name && ref != 0 {
						r := &doc.Objects[ref-1]
						out.Words[id] = append(out.Words[id], [2]uint32{quietValue(t, r, "F40"), quietValue(t, r, "T0E")})
					}
				}
			}
		}
	}
	return out
}

func catalogPoint(x, y uint32) (out [16]byte) {
	for i, v := range []uint32{x, y, x, y} {
		binary.LittleEndian.PutUint32(out[4*i:], v)
	}
	return out
}

// A town LOADed from its records alone and SAVEd writes every loaded field
// back, and so does the SAVE after a LOAD of that file's engine document.
func TestSecondTownQuietSaveKeepsTheLoadedFields(t *testing.T) {
	doc := quietTown(t)
	hero := quietHero(t, &doc)
	quietSet(t, hero, "Inventory1C", 0)
	quietSet(t, hero, "Inventory20", quietValue(t, hero, "Inventory20")+5)
	player := &doc.Objects[doc.Players[0]-1]
	quietSet(t, player, "F48", 17)
	copyRaw := slices.Clone(documentRawBytes(t, player, "PRaw36"))
	copy(copyRaw[32:], []byte{0x19, 1, 2, 3})
	copyRaw[3], copyRaw[0x1e], copyRaw[0x1f] = 0x44, 0x45, 1
	mustSetRaw(player, "PRaw36", copyRaw)
	quietSelection(t, &doc)
	words := uint32(100)
	for i := range doc.Objects {
		switch doc.Objects[i].Class {
		case "Weapon", "Armor", "Shield", "Item":
			quietSet(t, &doc.Objects[i], "T0E", words)
			words++
		}
	}
	if words == 100 {
		t.Fatal("the fixture holds no piece")
	}
	doc.SecondTail.Buffers[3] = sav.SecondBuffer{A: 1, B: 0x22, Data: []byte{7, 8, 9}}
	doc.SecondTail.Locations[0].Raw = catalogPoint(1, 2)
	want := quietRead(t, &doc)
	want.Places = []sav.SecondLocation{{ID: 3, Kind: 2, Raw: catalogPoint(194, 225)}, {ID: 32, Kind: 1, Raw: catalogPoint(457, 202)}}
	load := func(raw []byte) *FrontEnd {
		cold, _, _ := secondCampaignFixtureFiles(t, false, identityNames())
		cold.Table = identityDollTable()
		cold.Table.Units = killGradeTable().Units
		if _, town, err := cold.RestoreOriginal(raw); err != nil || !town {
			t.Fatal("cold town LOAD", town, err)
		}
		return cold
	}
	cold := load(quietBytes(t, doc))
	cold.Town.second.available = append(cold.Town.second.available, partyPlace{1, 32})
	first := exportTown(t, cold)
	again := exportTown(t, load(first))
	for name, raw := range map[string][]byte{"the resave": first, "its resave": again} {
		got := quietDoc(t, raw)
		if g := quietRead(t, &got); !reflect.DeepEqual(g, want) {
			t.Fatalf("%s:\n%+v\nwant\n%+v", name, g, want)
		}
	}
}

// quietEqualPieces sets words on hero 21's and companion 22's pieces in
// quietRead's order.
func quietEqualPieces(t *testing.T, doc *sav.DocumentData, words map[uint32][]uint32) {
	t.Helper()
	for i := range doc.Objects {
		if doc.Objects[i].Class != "Human" {
			continue
		}
		left := words[quietValue(t, &doc.Objects[i], "U148")&0xffff]
		for _, name := range []string{sav.HeldWeaponField, sav.HeldShieldField, sav.WornField, "Inventory"} {
			for _, slot := range doc.Objects[i].RefSlots {
				for _, ref := range slot.Objects {
					if slot.Name == name && ref != 0 && len(left) != 0 {
						quietSet(t, &doc.Objects[ref-1], "T0E", left[0])
						left = left[1:]
					}
				}
			}
		}
		if len(left) != 0 {
			t.Fatalf("%d words name no piece", len(left))
		}
	}
}

// Pieces of one ID keep their own words, zero included, through a LOAD of
// the records and of the engine's document.
func TestSecondTownEqualPiecesKeepTheirWords(t *testing.T) {
	for name, words := range map[string]map[uint32][]uint32{
		"worn zero":    {21: {0, 0, 777, 777}, 22: {0, 777}},
		"worn word":    {21: {777, 777, 0, 0}, 22: {777, 0}},
		"worn and bag": {21: {0, 777, 33, 0}, 22: {0x21, 0xffff}},
	} {
		doc := quietTown(t)
		quietEqualPieces(t, &doc, words)
		want := quietRead(t, &doc).Words
		first := exportTown(t, coldIdentityTown(t, quietBytes(t, doc)))
		again := exportTown(t, coldIdentityTown(t, first))
		for _, raw := range [][]byte{first, again} {
			got := quietDoc(t, raw)
			if g := quietRead(t, &got).Words; !reflect.DeepEqual(g, want) {
				t.Errorf("%s: words %v, want %v", name, g, want)
			}
		}
	}
}

// The +0x47 of each loaded piece, worn and carried, comes back through a
// LOAD of the records and of the engine's document (R2-ENGINE-210).
func TestSecondTownPiecesKeepTheirLastByte(t *testing.T) {
	doc := quietTown(t)
	want := map[uint32]uint32{}
	for i := range doc.Objects {
		if r := &doc.Objects[i]; slices.Contains([]string{"Item", "Weapon", "Armor", "Shield"}, r.Class) {
			last := 108 + uint32(len(want))
			quietSet(t, r, "F47", last)
			want[last]++
		}
	}
	if len(want) < 3 {
		t.Fatalf("%d pieces", len(want))
	}
	first := exportTown(t, coldIdentityTown(t, quietBytes(t, doc)))
	again := exportTown(t, coldIdentityTown(t, first))
	for _, raw := range [][]byte{first, again, exportTown(t, coldIdentityTown(t, withoutEngineDocument(t, again)))} {
		file, got := quietDoc(t, raw), map[uint32]uint32{}
		for i := range file.Objects {
			if r := &file.Objects[i]; slices.Contains([]string{"Item", "Weapon", "Armor", "Shield"}, r.Class) {
				got[quietValue(t, r, "F47")]++
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("+0x47 %v, want %v", got, want)
		}
	}
}

// Four bag units of one ID with words 0, 0, 777, 777 leave and come back
// each with its own; the two cells hold them.
func TestSecondTownBagUnitsKeepTheirWords(t *testing.T) {
	cold := coldIdentityTown(t, druidsTownFile())
	bag := cold.Town.second.heroBag()
	unit := (*bag)[0].Clone()
	*bag = nil
	for _, w := range []itemvalue.Bytes{0, 0, 777, 777} {
		unit.LoadedWord = w
		*bag = append(*bag, unit.Clone())
	}
	for range 2 {
		raw := exportTown(t, cold)
		doc := quietDoc(t, raw)
		var got [][3]uint32
		refs, _ := savedObjectRefs(quietHero(t, &doc), "Inventory")
		for _, ref := range refs {
			r := &doc.Objects[ref-1]
			got = append(got, [3]uint32{quietValue(t, r, "F40"), quietValue(t, r, "F42"), quietValue(t, r, "T0E")})
		}
		if code := uint32(unit.Code); !reflect.DeepEqual(got, [][3]uint32{{code, 2, 0}, {code, 2, 777}}) {
			t.Fatalf("bag cells %v", got)
		}
		cold = coldIdentityTown(t, quietBytes(t, doc))
	}
	var words []itemvalue.Bytes
	for _, u := range *cold.Town.second.heroBag() {
		if back, ok := secondPartyItems.keptForm(secondPartyItems.missionForm(u, cold.Table), cold.Table); ok {
			words = append(words, back.LoadedWord)
		}
	}
	if !slices.Equal(words, []itemvalue.Bytes{0, 0, 777, 777}) {
		t.Fatalf("a mission and home again: words %v", words)
	}
}

// A bought unit holds 0 or the word of the bag unit it joins, and offered
// units come back with the first one's word.
func TestSecondShopUnitsTakeTheirWords(t *testing.T) {
	c := secondShopSample()
	s, bag, gold := &c.shop, c.heroBag(), 1000
	words := func() []itemvalue.Bytes {
		var out []itemvalue.Bytes
		for _, u := range *bag {
			out = append(out, u.LoadedWord)
		}
		return out
	}
	buy := func() {
		if !s.take(0) || !s.buyBag(bag, &gold) {
			t.Fatal("no purchase")
		}
	}
	for i, w := range []itemvalue.Bytes{5, 5, 7, 7} {
		(*bag)[i].LoadedWord = w
	}
	buy()
	(*bag)[4].LoadedWord = 9
	buy()
	if got := words(); !slices.Equal(got, []itemvalue.Bytes{5, 5, 7, 7, 9, 9}) {
		t.Fatalf("bought beside a loaded unit: %v", got)
	}
	s.offer(bag, 0)
	s.leave(bag)
	if got := words(); !slices.Equal(got, []itemvalue.Bytes{9, 9, 5, 5, 5, 5}) {
		t.Fatalf("offered and taken back: %v", got)
	}
	*bag = (*bag)[2:]
	buy()
	if got := words(); got[len(got)-1] != 0 {
		t.Fatalf("bought alone: %v", got)
	}
}

// A bag's stored weight rises by the inserted unit's weight alone.
func TestSecondBagOperationMovesTheStoredWeight(t *testing.T) {
	weights := func(excess uint32) (uint32, uint32) {
		doc := quietTown(t)
		hero := quietHero(t, &doc)
		quietSet(t, hero, "Inventory20", quietValue(t, hero, "Inventory20")+excess)
		cold := coldIdentityTown(t, quietBytes(t, doc))
		quiet := quietDoc(t, exportTown(t, cold))
		bag := cold.Town.second.heroBag()
		*bag = append(*bag, (*bag)[0].Clone())
		grown := quietDoc(t, exportTown(t, cold))
		return quietValue(t, quietHero(t, &quiet), "Inventory20"), quietValue(t, quietHero(t, &grown), "Inventory20")
	}
	base, grown := weights(0)
	kept, keptGrown := weights(9)
	if kept != base+9 || keptGrown != grown+9 {
		t.Fatalf("weights %d then %d, with 9 more stored %d then %d", base, grown, kept, keptGrown)
	}
}

// A total 17 beside a grade 14 stays 17, and a counted kill makes it 18.
func TestSecondKillTotalStaysIndependentOfTheGrades(t *testing.T) {
	doc := quietDoc(t, killGradeTownSave(t, killGradeDiary70(14)))
	quietSet(t, &doc.Objects[doc.Players[0]-1], "F48", 17)
	cold, _, _ := secondCampaignFixtureFiles(t, false)
	cold.Table = killGradeTable()
	if _, _, err := cold.RestoreOriginal(quietBytes(t, doc)); err != nil {
		t.Fatal(err)
	}
	total := func() uint32 {
		got := quietDoc(t, exportTown(t, cold))
		return quietValue(t, &got.Objects[got.Players[0]-1], "F48")
	}
	if got := total(); got != 17 {
		t.Fatalf("a quiet resave writes %d kills, want 17", got)
	}
	cold.Town.knowledge = []sim.SavedDiary{{Owner: sim.SavedDiaryOwner{Player: true}, Length: 100, Entries: []sim.SavedDiaryEntry{{Index: 70, Count: 14, Remaining: 1009}}}}
	if got := total(); got != 18 {
		t.Fatalf("after one more kill the SAVE writes %d, want 18", got)
	}
}

// A companion's selection entry stays the companion's.
func TestSecondTownSaveKeepsTheCompanionSelection(t *testing.T) {
	doc := quietTown(t)
	key := uint32(0)
	for i := range doc.Objects {
		if doc.Objects[i].Class == "Human" && quietValue(t, &doc.Objects[i], "U148")&0xffff == 22 {
			key = quietValue(t, &doc.Objects[i], "RuntimeID")
		}
	}
	quietSelection(t, &doc, key)
	got := quietDoc(t, exportTown(t, coldIdentityTown(t, quietBytes(t, doc))))
	if g := quietRead(t, &got); key == 0 || binary.LittleEndian.Uint32(g.Selected) != key || len(g.Selected) != 4 {
		t.Fatalf("selection % x, want the companion's %d", g.Selected, key)
	}
}

func TestSecondTownReadsGroupAndSelectionWords(t *testing.T) {
	doc := quietTown(t)
	key := quietValue(t, quietHero(t, &doc), "RuntimeID")
	if key == 0 || key > 255 {
		t.Fatalf("need a hero with a byte ID, got %d", key)
	}
	var group []uint32
	for i := range doc.Objects {
		if doc.Objects[i].Class == "Human" {
			group = append(group, quietValue(t, &doc.Objects[i], "RuntimeID"))
		}
	}
	slices.Reverse(group)
	stored := slices.Clone(group)
	for i := range stored {
		stored[i] |= 1 << 16
	}
	quietSelection(t, &doc, stored...)
	sav.SetObjectGroup(&doc.State, 2, stored)
	sav.SetObjectGroup(&doc.State, 5, []uint32{key})
	for i := range doc.State.ValueRecords {
		r := &doc.State.ValueRecords[i]
		if r.Path == sav.ObjectGroupPath(5) {
			r.Value = sav.CityStateValueData{Kind: 2, Int32: int32(key | 1<<8)}
		}
	}
	raw := quietBytes(t, doc)
	for range 2 {
		f := coldIdentityTown(t, raw)
		if got := f.Carried[0].Digits; got != 1<<2|1<<5 {
			t.Fatalf("town LOAD kept groups %#x, want groups 2 and 5", got)
		}
		raw = exportTown(t, f)
		got := quietDoc(t, raw)
		for _, path := range []string{"/Objects/Selection", sav.ObjectGroupPath(2)} {
			if ids := appLeafInts(t, &got, path); !slices.Equal(ids, group) {
				t.Fatalf("town %s holds %v, want %v", path, ids, group)
			}
		}
	}
}

func TestSecondTailWithNoCurrentMatchWritesOrdinalZero(t *testing.T) {
	c := &currentSecondCampaign{Current: currentSecondLocation{2, 3}, Available: []currentSecondLocation{{2, 2}, {1, 30}}}
	tail, err := secondCampaignTail(Snapshot{second: c})
	if err != nil || tail.Current != 0 {
		t.Fatalf("tail %+v, %v", tail, err)
	}
}

// The availability list a LOAD rebuilds and the place its ordinal names.
func TestSecondTownLoadResolvesPlacesThroughTheCatalogue(t *testing.T) {
	for _, c := range []struct {
		name    string
		ordinal uint32
		saved   [][2]uint32 // ID, kind
		current currentSecondLocation
		want    []currentSecondLocation
	}{
		{"a mission outside the catalogue", 0, [][2]uint32{{30, 1}, {11, 1}}, currentSecondLocation{1, 30}, []currentSecondLocation{{1, 30}}},
		{"kind 3 is a town", 0, [][2]uint32{{30, 1}, {2, 3}}, currentSecondLocation{1, 30}, []currentSecondLocation{{1, 30}, {2, 2}}},
		{"a repeat", 0, [][2]uint32{{2, 2}, {30, 1}, {2, 2}}, currentSecondLocation{2, 2}, []currentSecondLocation{{2, 2}, {1, 30}}},
		{"a missing town between missions", 1, [][2]uint32{{30, 1}, {4, 2}, {31, 1}}, currentSecondLocation{1, 31}, []currentSecondLocation{{1, 30}, {1, 31}}},
		{"two early missions", 0, [][2]uint32{{10, 1}, {20, 1}}, currentSecondLocation{1, 10}, []currentSecondLocation{{1, 10}, {1, 20}}},
		{"town 1 after another place", 1, [][2]uint32{{30, 1}, {1, 2}}, currentSecondLocation{2, 1}, []currentSecondLocation{{1, 30}, {2, 1}}},
		{"the ordinal of the rebuilt list", 1, [][2]uint32{{2, 2}, {2, 2}, {30, 1}}, currentSecondLocation{1, 30}, []currentSecondLocation{{2, 2}, {1, 30}}},
		{"a long repeated list", 0, slices.Repeat([][2]uint32{{2, 2}}, 200), currentSecondLocation{2, 2}, []currentSecondLocation{{2, 2}}},
	} {
		s, err := secondFileSession(secondSavedFile(t, c.ordinal, c.saved...))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if s.Second.Current != c.current || !slices.Equal(s.Second.Available, c.want) {
			t.Errorf("%s: current %v of %v", c.name, s.Second.Current, s.Second.Available)
		}
		if got := s.Second.restore(); len(got.available) != len(c.want) || captureSecondCampaign(got).validate() != nil {
			t.Errorf("%s: the engine's campaign does not hold the loaded places", c.name)
		}
	}
}

func TestSecondDepartureRestoresTheAvailableList(t *testing.T) {
	for _, c := range []struct {
		bank776, bank781 int32
		arm              int
	}{{1, 1, 95}, {1, 0, 96}, {0, 1, 94}, {0, 0, 93}} {
		s := newSecondCampaign()
		s.current, s.available = partyPlace{1, 30}, []partyPlace{{1, 30}, {2, 1}}
		s.bank[768], s.bank[775], s.bank[776], s.bank[781] = 30, 1, c.bank776, c.bank781
		if err := captureSecondCampaign(s).validate(); err != nil {
			t.Fatal(err)
		}
		s.completeBank(s.bank)
		if s.bank[775] != 0 || len(s.available) != 42 || s.available[0] != (partyPlace{2, 2}) || s.available[2] != (partyPlace{1, 21}) ||
			s.has(partyPlace{1, 30}) || s.has(partyPlace{2, 1}) || s.available[36] != (partyPlace{1, c.arm}) || s.available[41] != (partyPlace{1, 110}) {
			t.Fatalf("bank %d/%d: %d places %v", c.bank776, c.bank781, len(s.available), s.available)
		}
	}
}
