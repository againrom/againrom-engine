package mod

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func readPartyRows(t *testing.T, source string) ([]Mission, error) {
	t.Helper()
	d, err := ParseMissions("m", MissionsFile, []byte(source), missionText, "ru")
	return d.Missions, err
}

func partyRow(t *testing.T, extra string) Mission {
	t.Helper()
	rows, err := readPartyRows(t, "[[mission]]\nkey = \"mill\"\nnumber = 21\nmap = \"mill.alm\"\nafter = 20\n"+extra+"\n")
	if err != nil || len(rows) != 1 {
		t.Fatalf("%q reads %v, %v", extra, rows, err)
	}
	rows[0].PartyLine = 0
	return rows[0]
}

// Each party form reads to the value of its older equivalent: one installed
// character plays as the party of one, as guest = N lands the same companion.
func TestPartyFormsReadAsTheirOlderEquivalents(t *testing.T) {
	older := partyRow(t, "guest = 22")
	table := partyRow(t, "party = [{ character = \"npc22\" }]")
	str := partyRow(t, "party = \"npc22\"")
	list := partyRow(t, "party = [\"npc22\"]")
	if !reflect.DeepEqual(str, table) || !reflect.DeepEqual(list, table) {
		t.Fatalf("the string reads %+v, the list of one %+v, the table of one %+v", str.Party, list.Party, table.Party)
	}
	if str.Companion() != 22 || older.Companion() != 22 || str.Guest != 0 {
		t.Fatalf("party = \"npc22\" lands %d, guest = 22 lands %d", str.Companion(), older.Companion())
	}
	two := partyRow(t, "party = [\"npc22\", \"sellsword\"]")
	tables := partyRow(t, "party = [{ character = \"npc22\" }, { character = \"sellsword\" }]")
	if !reflect.DeepEqual(two.Party, tables.Party) || len(two.Party) != 2 || two.Guest != 0 {
		t.Fatalf("a list of two reads %+v, the tables read %+v", two.Party, tables.Party)
	}
	if one := partyRow(t, "party = \"sellsword\""); len(one.Party) != 1 || one.Party[0].Character != "sellsword" || one.Guest != 0 {
		t.Fatalf("a mod character key reads %+v", one)
	}
	rows, err := readPartyRows(t, "[[mission]]\nkind = \"campaign\"\nkey = \"mill\"\nnumber = 21\nmap = \"mill.alm\"\nparty = \"main\"\n")
	if err != nil || len(rows) != 1 || !rows[0].MainParty {
		t.Fatalf("party = \"main\" reads %+v, %v", rows, err)
	}
}

// A row that names who plays in both fields is refused at its file and line.
func TestGuestAndPartyTogetherRefuse(t *testing.T) {
	for _, extra := range []string{"guest = 22\nparty = \"npc22\"", "party = \"npc22\"\nguest = 22", "guest = 22\nparty = [{ character = \"npc23\" }]"} {
		_, err := readPartyRows(t, "[[mission]]\nkey = \"mill\"\nnumber = 21\nmap = \"mill.alm\"\nafter = 20\n"+extra+"\n")
		if err == nil || !strings.Contains(err.Error(), MissionsFile) {
			t.Errorf("%q: error %v", extra, err)
		}
	}
	_, err := readPartyRows(t, "[[mission]]\nkey = \"mill\"\nnumber = 21\nmap = \"mill.alm\"\nkind = \"campaign\"\nguest = 22\nparty = \"npc22\"\n")
	if err == nil {
		t.Error("a campaign row with guest and party loads")
	}
}

// The writer names a companion in party only, and a row written with the
// older guest key stays as written until its party changes.
func TestMissionWriterWritesPartyNotGuest(t *testing.T) {
	m := Mission{Key: "m1", Number: 50, Map: "maps/m1.alm", After: 1, Guest: 22, Carry: CarryJoin}
	out, err := WriteMissions(nil, nil, []Mission{m})
	if err != nil || strings.Contains(string(out), "guest") || !strings.Contains(string(out), "party = \"npc22\"") {
		t.Fatalf("a companion row is written as %s (%v)", out, err)
	}
	m.Party = []GuestMember{{Character: "npc22"}}
	m.Guest = 0
	if again, err := WriteMissions(nil, nil, []Mission{m}); err != nil || !bytes.Equal(again, out) {
		t.Fatalf("a party of one is written as %s (%v)", again, err)
	}
	m.Party, m.Guest = nil, 22
	m.Guest, m.Party = 0, []GuestMember{{Character: "sellsword"}, {Character: "npc23"}}
	out, err = WriteMissions(nil, nil, []Mission{m})
	if err != nil || !strings.Contains(string(out), "party = [\"sellsword\", \"npc23\"]") {
		t.Fatalf("a list row is written as %s (%v)", out, err)
	}
	level := 2
	m.Party = []GuestMember{{Character: "npc22", Level: level}}
	out, err = WriteMissions(nil, nil, []Mission{m})
	if err != nil || !strings.Contains(string(out), "party = [{ character = \"npc22\", level = 2 }]") {
		t.Fatalf("a row with a level is written as %s (%v)", out, err)
	}
	main := Mission{Key: "m2", Number: 51, Map: "maps/m2.alm", Kind: MissionCampaign, MainParty: true}
	out, err = WriteMissions(nil, nil, []Mission{main})
	if err != nil || !strings.Contains(string(out), "party = \"main\"") || strings.Contains(string(out), "guest") {
		t.Fatalf("a main party row is written as %s (%v)", out, err)
	}
}

const guestKeyMissions = `[[mission]]
key    = "mill"
number = 21
map    = "mill.alm"
after  = 20
guest  = 22
gold   = 5
`

func TestUntouchedGuestRowSurvivesASave(t *testing.T) {
	source := []byte(guestKeyMissions)
	before, err := readPartyRows(t, guestKeyMissions)
	if err != nil {
		t.Fatal(err)
	}
	got, err := WriteMissions(source, before, before)
	if err != nil || !bytes.Equal(got, source) {
		t.Fatalf("an untouched row changed: %v\n%s", err, got)
	}
	edited := []Mission{CloneMission(before[0])}
	edited[0].Gold = 9
	got, err = WriteMissions(source, before, edited)
	if err != nil || !strings.Contains(string(got), "guest  = 22") || !strings.Contains(string(got), "gold   = 9") {
		t.Fatalf("a row edited elsewhere changed its guest line: %v\n%s", err, got)
	}
	edited[0].Gold, edited[0].Guest = 5, 23
	got, err = WriteMissions(source, before, edited)
	if err != nil || strings.Contains(string(got), "guest") || !strings.Contains(string(got), "party = \"npc23\"") {
		t.Fatalf("an edited companion is written as %v\n%s", err, got)
	}
	if after, err := readPartyRows(t, string(got)); err != nil || after[0].Companion() != 23 {
		t.Fatalf("the edited row reads %+v, %v", after, err)
	}
}

// party = "hero" is the main hero alone, the member { hero = true } names; a
// list holds him once.
func TestPartyHeroWord(t *testing.T) {
	table := partyRow(t, "party = [{ hero = true }]")
	if word := partyRow(t, "party = \"hero\""); !reflect.DeepEqual(word, table) {
		t.Fatalf("party = \"hero\" reads %+v, the table reads %+v", word, table)
	}
	list := partyRow(t, "party = [\"hero\", \"npc22\", \"sellsword\"]")
	tables := partyRow(t, "party = [{ hero = true }, { character = \"npc22\" }, { character = \"sellsword\" }]")
	if !reflect.DeepEqual(list.Party, tables.Party) || len(list.Party) != 3 || !list.Party[0].Hero {
		t.Fatalf("the list with the hero reads %+v, the tables read %+v", list.Party, tables.Party)
	}
	for _, extra := range []string{"party = [\"hero\", \"hero\"]", "party = [\"hero\", \"main\"]"} {
		if _, err := readPartyRows(t, "[[mission]]\nkey = \"mill\"\nnumber = 21\nmap = \"mill.alm\"\nafter = 20\n"+extra+"\n"); err == nil {
			t.Errorf("%s loads", extra)
		}
	}
	out, err := WriteMissions(nil, nil, []Mission{{Key: "m1", Number: 50, Map: "maps/m1.alm", After: 1, Party: list.Party}})
	if err != nil || !strings.Contains(string(out), "party = [\"hero\", \"npc22\", \"sellsword\"]") {
		t.Fatalf("the hero list is written as %s (%v)", out, err)
	}
}

// A mod character cannot take a word of a mission's party for its key.
func TestCharacterKeyRefusesPartyWords(t *testing.T) {
	for _, key := range []string{"main", "hero"} {
		src := "[[character]]\nkey = \"" + key + "\"\nrow = \"NPC06\"\nname = \"n\"\n"
		_, err := ParseCharacters("m", CharactersFile, []byte(src), textOf(map[string]string{"n": "N"}), "en")
		var fe *ItemFileError
		if !errors.As(err, &fe) || fe.File != CharactersFile || fe.Line != 2 {
			t.Errorf("key %q: %v", key, err)
		}
	}
}

// A row that leaves the older guest form for the main party loses its guest
// line.
func TestGuestRowMadeMainPartyLosesGuestLine(t *testing.T) {
	source := "[[mission]]\nkind = \"campaign\"\nkey = \"mill\"\nnumber = 21\nmap = \"mill.alm\"\nguest = 22\n"
	before, err := readPartyRows(t, source)
	if err != nil {
		t.Fatal(err)
	}
	edited := []Mission{CloneMission(before[0])}
	edited[0].Guest, edited[0].MainParty = 0, true
	got, err := WriteMissions([]byte(source), before, edited)
	if err != nil || strings.Contains(string(got), "guest") || !strings.Contains(string(got), "party = \"main\"") {
		t.Fatalf("the main party row is written as %v\n%s", err, got)
	}
}

// A row with a chapter has no party form: it keeps its guest pair when edited.
func TestGuestRowWithAChapterKeepsGuest(t *testing.T) {
	source := "[[mission]]\nkey = \"mill\"\nnumber = 21\nmap = \"mill.alm\"\nafter = 20\nguest = 22\nchapter = 3\n"
	before, err := readPartyRows(t, source)
	if err != nil {
		t.Fatal(err)
	}
	edited := []Mission{CloneMission(before[0])}
	edited[0].Guest = 23
	got, err := WriteMissions([]byte(source), before, edited)
	if err != nil || !strings.Contains(string(got), "guest = 23") || strings.Contains(string(got), "party") {
		t.Fatalf("an edited chapter row is written as %v\n%s", err, got)
	}
}
