package mod

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestMissionWriterKeepsSourceAndChangesOnlyTheSelectedValue(t *testing.T) {
	source := []byte("\xef\xbb\xbf" + strings.ReplaceAll(goodMission, "gold     = 50", "gold     = 50 # purse"))
	before, err := ParseMissions("m", MissionsFile, source, missionText, "ru")
	if err != nil {
		t.Fatal(err)
	}
	got, err := WriteMissions(source, before.Missions, before.Missions)
	if err != nil || !bytes.Equal(got, source) {
		t.Fatalf("no-op changed source: %v\n%s", err, got)
	}
	after := []Mission{CloneMission(before.Missions[0])}
	after[0].Gold = 73
	got, err = WriteMissions(source, before.Missions, after)
	want := bytes.Replace(source, []byte("50 # purse"), []byte("73 # purse"), 1)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("value edit: %v\n%s", err, got)
	}
	if _, err := ParseMissions("m", MissionsFile, got, missionText, "ru"); err != nil {
		t.Fatal(err)
	}
}

func TestMissionWriterKeepsHeroWordsOfAReplacingMission(t *testing.T) {
	m := Mission{Kind: MissionReplace, Key: "m10", Number: 10, Map: "maps/m10.almx", MainParty: true, Class: "mage", Sex: "female"}
	got, err := WriteMissions(nil, nil, []Mission{m})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(got, []byte("class")) || !bytes.Contains(got, []byte("sex")) {
		t.Fatalf("replacing mission lost its hero words:\n%s", got)
	}
	m.Kind, m.After = MissionGuest, 5
	got, err = WriteMissions(nil, nil, []Mission{m})
	if err != nil || !bytes.Contains(got, []byte(`class = "mage"`)) && !bytes.Contains(got, []byte(`class   = "mage"`)) {
		t.Fatalf("guest lost its class: %v\n%s", err, got)
	}
}

func TestMissionWriterPartyOptionalsAndReorder(t *testing.T) {
	empty := ""
	a := Mission{Kind: MissionGuest, Key: "first", Number: 25, Map: "a.alm", After: 20, Party: []GuestMember{{Character: "npc22", RowGear: RowGear{Weapon: &empty, Armour: []string{}}}},
		Adjust: []Adjustment{{Character: "npc23", Stats: [4]AdjustValue{{On: true, N: 45}, {}, {On: true, Add: true, N: -5}},
			Skills: [5]AdjustValue{{On: true, Add: true, N: 10}}, RowGear: RowGear{Pack: []string{"Hard Leather Mail"}, Wear: []string{"Iron Short Sword"}}}, {Character: PartyHero, Stats: [4]AdjustValue{3: {On: true, N: 30}}}}}
	b := Mission{Kind: MissionGuest, Key: "second", Number: 26, Map: "b.alm", After: 25, Party: []GuestMember{{Character: "sellsword", Level: 2}}}
	src, err := WriteMissions(nil, nil, []Mission{a, b})
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseMissions("m", MissionsFile, src, nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	if d.Missions[0].Party[0].Armour == nil || d.Missions[0].Party[0].Weapon == nil || d.Missions[1].Party[0].Weapon != nil {
		t.Fatal("lost absence or empty")
	}
	if !reflect.DeepEqual(d.Missions[0].Adjust, a.Adjust) || !strings.Contains(string(src), `adjust = [{ character = "npc23", body = 45, mind = "-5", blade = "+10", pack = ["Hard Leather Mail"], wear = ["Iron Short Sword"] }, { hero = true, spirit = 30 }]`) {
		t.Fatalf("adjust did not round-trip:\n%s\n%+v", src, d.Missions[0].Adjust)
	}
	reordered, err := WriteMissions(src, d.Missions, []Mission{d.Missions[1], d.Missions[0]})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := ParseMissions("m", MissionsFile, reordered, nil, "en")
	if err != nil || reopened.Missions[0].Key != "second" || reopened.Missions[0].After != 25 {
		t.Fatalf("reorder changed chain: %v", err)
	}
	clone := CloneMission(d.Missions[0])
	*clone.Party[0].Weapon = "changed"
	clone.Adjust[0].Pack[0] = "changed"
	if *d.Missions[0].Party[0].Weapon != "" || d.Missions[0].Adjust[0].Pack[0] != "Hard Leather Mail" {
		t.Fatal("clone aliases optional")
	}
}

// A removed middle row leaves with its header and pairs alone: the blank
// line and the comment that head the next row stay, in the missions file
// and in the towns file the same writer serves.
func TestRowWriterRemovingAMiddleRowKeepsTheNextRowsComment(t *testing.T) {
	a := Mission{Kind: MissionGuest, Key: "first", Number: 25, Map: "a.alm", After: 20, Party: []GuestMember{{Character: "npc22"}}}
	b := Mission{Kind: MissionGuest, Key: "second", Number: 26, Map: "b.alm", After: 25, Party: []GuestMember{{Character: "npc23"}}}
	c := Mission{Kind: MissionGuest, Key: "third", Number: 27, Map: "c.alm", After: 26, Party: []GuestMember{{Character: "npc24"}}}
	plain, err := WriteMissions(nil, nil, []Mission{a, b, c})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(plain), "[[mission]]\n")
	if len(parts) != 4 || parts[0] != "" {
		t.Fatalf("three tables expected:\n%s", plain)
	}
	middle := "[[mission]]\n" + parts[2]
	src := "# head\n[[mission]]\n" + parts[1] + "\n# The second.\n" + middle + "\n# The third.\n[[mission]]\n" + parts[3]
	d, err := ParseMissions("m", MissionsFile, []byte(src), nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	got, err := WriteMissions([]byte(src), d.Missions, []Mission{d.Missions[0], d.Missions[2]})
	want := strings.Replace(src, middle, "", 1)
	if err != nil || string(got) != want {
		t.Fatalf("missions: %v\n%s\nwant\n%s", err, got, want)
	}

	const towns = "# The tavern.\n[[tavern]]\ntown = 1\nchapter = 30\nnpc = 8\nmission = 32\n\n# The shop.\n[[shop]]\ntown = 1\nchapter = 30\nmission = 31\n\n# keep me: the school row\n[[school]]\ntown = 1\nchapter = 30\nmission = 32\n"
	_, before, err := ParseTowns("m", TownsFile, []byte(towns))
	if err != nil {
		t.Fatal(err)
	}
	got, err = WriteOfferRows([]byte(towns), before, []OfferRecord{before[0], before[2]})
	want = strings.Replace(towns, "[[shop]]\ntown = 1\nchapter = 30\nmission = 31\n", "", 1)
	if err != nil || string(got) != want {
		t.Fatalf("towns: %v\n%s\nwant\n%s", err, got, want)
	}
}

func TestManifestTitleWriterKeepsCommentsAndMetadata(t *testing.T) {
	src := []byte("id = 'm'\r\ntitle = 'Old' # keep\r\nversion = '7'\r\nauthor = 'Owner'\r\nentry = 'custom.star'\r\n")
	got, err := WriteManifestTitle(src, "Новый")
	want := bytes.Replace(src, []byte("'Old'"), []byte(`"Новый"`), 1)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("manifest: %v\n%s", err, got)
	}
}

const wrappedPartyMissions = `[[mission]]
key    = "mill"
number = 21
map    = "mill.alm"
after  = 20
party  = [ # the guests
  { character = "npc22", level = 2 },
  { character = "npc23", level = 2 }, # the second
]
gold   = 5
`

// A list that runs over lines is one pair: left alone it stays byte for
// byte, changed it is replaced as a whole, dropped it leaves no line of it.
func TestRowWriterTreatsAWrappedListAsOnePair(t *testing.T) {
	source := []byte(wrappedPartyMissions)
	read := func(b []byte) []Mission {
		d, err := ParseMissions("m", MissionsFile, b, missionText, "ru")
		if err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
		return d.Missions
	}
	before := read(source)
	if len(before[0].Party) != 2 {
		t.Fatalf("the wrapped party reads %+v", before[0].Party)
	}
	got, err := WriteMissions(source, before, before)
	if err != nil || !bytes.Equal(got, source) {
		t.Fatalf("no-op changed source: %v\n%s", err, got)
	}
	changed := []Mission{CloneMission(before[0])}
	changed[0].Party[1].Character = "npc24"
	got, err = WriteMissions(source, before, changed)
	if err != nil {
		t.Fatal(err)
	}
	if after := read(got); len(after[0].Party) != 2 || after[0].Party[1].Character != "npc24" || after[0].Gold != 5 {
		t.Fatalf("the changed party reads %+v\n%s", after[0], got)
	}
	if strings.Contains(string(got), "the second") {
		t.Fatalf("the old lines of the list stay:\n%s", got)
	}
	removed := []Mission{CloneMission(before[0])}
	removed[0].Party, removed[0].Guest, removed[0].Chapter = nil, 22, 30
	got, err = WriteMissions(source, before, removed)
	if err != nil {
		t.Fatal(err)
	}
	if after := read(got); len(after[0].Party) != 0 || after[0].Gold != 5 || after[0].After != 20 {
		t.Fatalf("the removed party reads %+v\n%s", after[0], got)
	}
	if strings.Contains(string(got), "npc24") || strings.Contains(string(got), "second") {
		t.Fatalf("lines of the removed list stay:\n%s", got)
	}
}

func TestRowWriterReordersTheFirstRecordOfAFileWithAByteOrderMark(t *testing.T) {
	a := Mission{Kind: MissionGuest, Key: "first", Number: 25, Map: "a.alm", After: 20, Party: []GuestMember{{Character: "npc22"}}}
	b := Mission{Kind: MissionGuest, Key: "second", Number: 26, Map: "b.alm", After: 25, Party: []GuestMember{{Character: "sellsword", Level: 2}}}
	plain, err := WriteMissions(nil, nil, []Mission{a, b})
	if err != nil {
		t.Fatal(err)
	}
	src := append(append([]byte{}, utf8BOM...), plain...)
	d, err := ParseMissions("m", MissionsFile, src, nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	out, err := WriteMissions(src, d.Missions, []Mission{d.Missions[1], d.Missions[0]})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, utf8BOM) || bytes.Count(out, utf8BOM) != 1 {
		t.Fatalf("byte order mark not kept once at the head: %q", out)
	}
	back, err := ParseMissions("m", MissionsFile, out, nil, "en")
	if err != nil || back.Missions[0].Key != "second" {
		t.Fatalf("reorder: %v", err)
	}
}
