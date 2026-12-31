package mod

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/town"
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

	// Point tables stand between the rows with their comments: an edit writes
	// the one value, a removed table goes alone and a new one ends the file.
	head := "# north\n[[mission-point]]\nnumber = 20 # home\nmap-point = { object = 4 } # there\n\n"
	tail := "\n# south\n[[mission-point]]\nnumber = 30\nmap-point = { object = 6 }\n"
	source = []byte(head + goodMission + tail)
	points := func(d MissionData, change func([]MissionPoint) []MissionPoint) string {
		t.Helper()
		next := d
		next.Points = change(CloneMissionPoints(d.Points))
		out, err := writeMissionFile(source, d, next)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if before, err = ParseMissions("m", MissionsFile, source, missionText, "ru"); err != nil || len(before.Points) != 2 {
		t.Fatalf("%+v %v", before.Points, err)
	}
	if out := points(before, func(p []MissionPoint) []MissionPoint { return p }); out != string(source) {
		t.Fatalf("no-op changed the tables:\n%s", out)
	}
	if out := points(before, func(p []MissionPoint) []MissionPoint { p[0].MapPoint.Object = 5; return p }); out != strings.Replace(string(source), "{ object = 4 } # there", "{ object = 5 } # there", 1) {
		t.Fatalf("point edit:\n%s", out)
	}
	out := points(before, func(p []MissionPoint) []MissionPoint { return p[:1] })
	if !strings.HasPrefix(out, head+goodMission) || strings.Contains(out, "number = 30") {
		t.Fatalf("point removal:\n%s", out)
	}
	out = points(before, func(p []MissionPoint) []MissionPoint {
		return append(p, MissionPoint{Number: 40, MapPoint: town.MapPoint{Point: []int{300, 210}, Rect: []int{290, 200, 20, 20}}})
	})
	back, err := ParseMissions("m", MissionsFile, []byte(out), missionText, "ru")
	if err != nil || !strings.HasPrefix(out, string(source)) || len(back.Missions) != 1 || len(back.Points) != 3 || back.Points[2].Number != 40 ||
		!reflect.DeepEqual(back.Points[2].MapPoint.Point, []int{300, 210}) {
		t.Fatalf("point added: %+v %v\n%s", back.Points, err, out)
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
		Adjust: []Adjustment{{Character: "npc23", Stats: [4]AdjustValue{{On: true, AtLeast: true, N: 45}, {}, {On: true, Add: true, N: -5}},
			Skills:     [5]AdjustValue{{On: true, Add: true, N: 10}, {On: true, AtLeast: true, N: 100}},
			Experience: [5]AdjustValue{{On: true, Add: true, N: 5000}, {On: true, Add: true, N: 1}, {On: true, Add: true, N: 2}, {On: true, Add: true, N: 3}, {On: true, Add: true, N: 2147483647}},
			RowGear:    RowGear{Pack: []string{"Hard Leather Mail"}, Wear: []string{"Iron Short Sword"}}}, {Character: PartyHero, Stats: [4]AdjustValue{3: {On: true, N: 30}}}}}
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
	if !reflect.DeepEqual(d.Missions[0].Adjust, a.Adjust) || !strings.Contains(string(src), `adjust = [{ character = "npc23", body = ">=45", mind = "-5", blade = "+10", axe = ">=100", blade_experience = "+5000", axe_experience = "+1", bludgeon_experience = "+2", pike_experience = "+3", shooting_experience = "+2147483647", pack = ["Hard Leather Mail"], wear = ["Iron Short Sword"] }, { hero = true, spirit = 30 }]`) {
		t.Fatalf("adjust did not round-trip:\n%s\n%+v", src, d.Missions[0].Adjust)
	}
	mage := strings.NewReplacer("blade_experience", "fire_experience", "axe_experience", "water_experience", "bludgeon_experience", "air_experience", "pike_experience", "earth_experience", "shooting_experience", "astral_experience")
	other, err := ParseMissions("m", MissionsFile, []byte(mage.Replace(string(src))), nil, "en")
	if err != nil || !reflect.DeepEqual(other.Missions[0].Adjust, a.Adjust) {
		t.Fatalf("mage experience names: %v, %v", other.Missions, err)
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

func TestAuthorCommentsSurviveRowAndDialogueEdits(t *testing.T) {
	for _, tc := range []struct {
		name, nl string
	}{{"LF", "\n"}, {"CRLF", "\r\n"}} {
		t.Run(tc.name, func(t *testing.T) {
			nl := tc.nl
			join := func(lines ...string) string {
				return strings.Join(lines, nl) + nl
			}
			src := join(
				"# first mission",
				"[[mission]]",
				`key     = "first"`,
				"number  = 25",
				`map     = "first.alm"`,
				"after   = 20",
				`party   = "npc22"`,
				"gold    = 50 # purse",
				"",
				"# between missions",
				"[[mission]]",
				`key     = "second"`,
				"number  = 27",
				`map     = "second.alm"`,
				"after   = 25",
				`party   = "npc24"`,
				"",
				"# end of file",
			)
			d, err := ParseMissions("m", MissionsFile, []byte(src), nil, "en")
			if err != nil {
				t.Fatal(err)
			}
			if got, err := WriteMissions([]byte(src), d.Missions, d.Missions); err != nil || string(got) != src {
				t.Fatalf("no-op: %v\n%q\nwant\n%q", err, got, src)
			}

			edited := []Mission{CloneMission(d.Missions[0]), CloneMission(d.Missions[1])}
			edited[0].Gold = 75
			edited[0].Passage = PassageBrief
			edited[1].Gold = 10
			got, err := WriteMissions([]byte(src), d.Missions, edited)
			wantEdited := join(
				"# first mission",
				"[[mission]]",
				`key     = "first"`,
				"number  = 25",
				`map     = "first.alm"`,
				"after   = 20",
				`party   = "npc22"`,
				"gold    = 75 # purse",
				`passage = "brief"`,
				"",
				"# between missions",
				"[[mission]]",
				`key     = "second"`,
				"number  = 27",
				`map     = "second.alm"`,
				"after   = 25",
				`party   = "npc24"`,
				"gold = 10",
				"",
				"# end of file",
			)
			if err != nil || string(got) != wantEdited {
				t.Fatalf("edit+add keys: %v\n%q\nwant\n%q", err, got, wantEdited)
			}
			if back, err := WriteMissions(got, edited, d.Missions); err != nil || string(back) != src {
				t.Fatalf("undo keys: %v\n%q\nwant\n%q", err, back, src)
			}

			mid := Mission{Kind: MissionGuest, Key: "mid", Number: 26, Map: "mid.alm", After: 21, Party: []GuestMember{{Character: "npc23"}}}
			withMid := []Mission{d.Missions[0], mid, d.Missions[1]}
			got, err = WriteMissions([]byte(src), d.Missions, withMid)
			wantMid := join(
				"# first mission",
				"[[mission]]",
				`key     = "first"`,
				"number  = 25",
				`map     = "first.alm"`,
				"after   = 20",
				`party   = "npc22"`,
				"gold    = 50 # purse",
				"[[mission]]",
				`key     = "mid"`,
				"number  = 26",
				`map     = "mid.alm"`,
				"after   = 21",
				`party = "npc23"`,
				"",
				"# between missions",
				"[[mission]]",
				`key     = "second"`,
				"number  = 27",
				`map     = "second.alm"`,
				"after   = 25",
				`party   = "npc24"`,
				"",
				"# end of file",
			)
			if err != nil || string(got) != wantMid {
				t.Fatalf("insert between: %v\n%q\nwant\n%q", err, got, wantMid)
			}
			if back, err := WriteMissions(got, withMid, d.Missions); err != nil || string(back) != src {
				t.Fatalf("undo insert between: %v\n%q\nwant\n%q", err, back, src)
			}

			extra := Mission{Kind: MissionGuest, Key: "third", Number: 28, Map: "third.alm", After: 27, Party: []GuestMember{{Character: "npc25"}}}
			withExtra := []Mission{d.Missions[0], d.Missions[1], extra}
			got, err = WriteMissions([]byte(src), d.Missions, withExtra)
			wantExtra := join(
				"# first mission",
				"[[mission]]",
				`key     = "first"`,
				"number  = 25",
				`map     = "first.alm"`,
				"after   = 20",
				`party   = "npc22"`,
				"gold    = 50 # purse",
				"",
				"# between missions",
				"[[mission]]",
				`key     = "second"`,
				"number  = 27",
				`map     = "second.alm"`,
				"after   = 25",
				`party   = "npc24"`,
				"[[mission]]",
				`key     = "third"`,
				"number  = 28",
				`map     = "third.alm"`,
				"after   = 27",
				`party = "npc25"`,
				"",
				"# end of file",
			)
			if err != nil || string(got) != wantExtra {
				t.Fatalf("append: %v\n%q\nwant\n%q", err, got, wantExtra)
			}
			if back, err := WriteMissions(got, withExtra, d.Missions); err != nil || string(back) != src {
				t.Fatalf("undo append: %v\n%q\nwant\n%q", err, back, src)
			}

			got, err = WriteMissions([]byte(src), d.Missions, []Mission{d.Missions[0], extra})
			wantReplaceLast := join(
				"# first mission",
				"[[mission]]",
				`key     = "first"`,
				"number  = 25",
				`map     = "first.alm"`,
				"after   = 20",
				`party   = "npc22"`,
				"gold    = 50 # purse",
				"",
				"# between missions",
				"[[mission]]",
				`key     = "third"`,
				"number  = 28",
				`map     = "third.alm"`,
				"after   = 27",
				`party = "npc25"`,
				"",
				"# end of file",
			)
			if err != nil || string(got) != wantReplaceLast {
				t.Fatalf("delete last + append: %v\n%q\nwant\n%q", err, got, wantReplaceLast)
			}

			talk := join(
				"# intro node",
				"[[node]]",
				"id = 1 # start",
				`en = "Bring 3 coins" # global 3`,
				"",
				"# offer reply",
				"[[reply]]",
				`en = "Here are 3"`,
				"once = true",
				"mark = 12 # once mark",
				"when = [ # conditions",
				"  # fame at least 3",
				"  { global = 3, value = 3, cmp = 4 }, # keep value 3",
				"  { global = 3, value = 2 }, # default cmp",
				"  { hero = 'mage' }, # single-quoted",
				"  { won = 32 }, # mission 32",
				"]",
				"set = [",
				"  { value = 3, global = 3 }, # keep order and value",
				"]",
			)
			dlg, err := ParseDialogue("talk.toml", []byte(talk))
			if err != nil {
				t.Fatal(err)
			}
			if same, err := WriteDialogue(dlg, []byte(talk)); err != nil || string(same) != talk {
				t.Fatalf("dialogue no-op: %v\n%q\nwant\n%q", err, same, talk)
			}
			dlg.Nodes[0].Replies[0].Mark = 45
			dlg.Nodes[0].Replies[0].When[0].Offer.Global.ID = 9
			dlg.Nodes[0].Replies[0].When[1].Offer.Global.ID = 9
			dlg.Nodes[0].Replies[0].When[3].Offer.Won = 34
			dlg.Nodes[0].Replies[0].Set[0].ID = 9
			gotTalk, err := WriteDialogue(dlg, []byte(talk))
			wantTalk := join(
				"# intro node",
				"[[node]]",
				"id = 1 # start",
				`en = "Bring 3 coins" # global 3`,
				"",
				"# offer reply",
				"[[reply]]",
				`en = "Here are 3"`,
				"once = true",
				"mark = 45 # once mark",
				"when = [ # conditions",
				"  # fame at least 3",
				"  { global = 9, value = 3, cmp = 4 }, # keep value 3",
				"  { global = 9, value = 2 }, # default cmp",
				"  { hero = 'mage' }, # single-quoted",
				"  { won = 34 }, # mission 32",
				"]",
				"set = [",
				"  { value = 3, global = 9 }, # keep order and value",
				"]",
			)
			if err != nil || string(gotTalk) != wantTalk {
				t.Fatalf("dialogue: %v\n%q\nwant\n%q", err, gotTalk, wantTalk)
			}

			offerSrc := join(
				"# offers",
				"[[shop]]",
				"town = 1",
				"chapter = 30",
				"mission = 32",
				"when = [ # conditions",
				"  # fame at least 3",
				"  { global = 3, value = 3, cmp = 4 }, # keep value 3",
				"  { won = 31 },",
				"]",
			)
			_, offers, err := ParseTowns("m", TownsFile, []byte(offerSrc))
			if err != nil {
				t.Fatal(err)
			}
			afterOffers := append([]OfferRecord(nil), offers...)
			afterOffers[0].Row.When = append([]town.OfferCondition(nil), offers[0].Row.When...)
			afterOffers[0].Row.When[0].Global.ID = 9
			gotOffers, err := WriteOfferRows([]byte(offerSrc), offers, afterOffers)
			wantOffers := strings.Replace(offerSrc, "global = 3", "global = 9", 1)
			if err != nil || string(gotOffers) != wantOffers {
				t.Fatalf("offer when: %v\n%q\nwant\n%q", err, gotOffers, wantOffers)
			}

			manTable := join(
				"# head",
				`id = "sample"`,
				`title = "Sample" # name`,
				"",
				"# extra section",
				"[extra]",
				"x = 1",
			)
			gotMan, err := WriteManifest([]byte(manTable), map[string]any{"version": "1"})
			wantManTable := join(
				"# head",
				`id = "sample"`,
				`title = "Sample" # name`,
				`version = "1"`,
				"",
				"# extra section",
				"[extra]",
				"x = 1",
			)
			if err != nil || string(gotMan) != wantManTable {
				t.Fatalf("manifest table: %v\n%q\nwant\n%q", err, gotMan, wantManTable)
			}

			manEOF := join(
				`id = "sample"`,
				`title = "Sample"`,
				"",
				"# end of manifest",
			)
			gotManEOF, err := WriteManifest([]byte(manEOF), map[string]any{"version": "1"})
			wantManEOF := join(
				`id = "sample"`,
				`title = "Sample"`,
				`version = "1"`,
				"",
				"# end of manifest",
			)
			if err != nil || string(gotManEOF) != wantManEOF {
				t.Fatalf("manifest eof: %v\n%q\nwant\n%q", err, gotManEOF, wantManEOF)
			}

			strSrc := join(
				"# strings head",
				`"a" = "First" # keep`,
				"",
				"# end of strings",
			)
			rel := StringsFile("en")
			gotStr, err := writeStrings(rel, []byte(strSrc), Data{Strings: map[string]Strings{"en": {"a": "First", "b": "Second"}}})
			wantStr := join(
				"# strings head",
				`"a" = "First" # keep`,
				`"b" = "Second"`,
				"",
				"# end of strings",
			)
			if err != nil || string(gotStr) != wantStr {
				t.Fatalf("strings add: %v\n%q\nwant\n%q", err, gotStr, wantStr)
			}
			if backStr, err := writeStrings(rel, gotStr, Data{Strings: map[string]Strings{"en": {"a": "First"}}}); err != nil || string(backStr) != strSrc {
				t.Fatalf("strings undo: %v\n%q\nwant\n%q", err, backStr, strSrc)
			}

			creatureSrc := join(
				"# creatures",
				"[[creature]]",
				`key = "orc"`,
				`class = { Width = 2 } # size`,
			)
			creatures, err := ParseCreatures("m", CreaturesFile, []byte(creatureSrc))
			if err != nil {
				t.Fatal(err)
			}
			creatures.Creatures[0].Class = append(creatures.Creatures[0].Class, CreatureClassKey{Name: "Height", Int: 0})
			ck, _ := WrittenKind(CreaturesFile)
			gotCreature, err := ck.Write(CreaturesFile, []byte(creatureSrc), Data{Creatures: creatures})
			wantCreature := strings.Replace(creatureSrc, "{ Width = 2 }", "{ Width = 2, Height = 0 }", 1)
			if err != nil || string(gotCreature) != wantCreature {
				t.Fatalf("creature zero key: %v\n%q\nwant\n%q", err, gotCreature, wantCreature)
			}
		})
	}
}
