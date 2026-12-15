package base

import (
	"strings"
	"testing"

	"againrom/pkg/rowtable"
)

func TestRootGameComesFromItsFiles(t *testing.T) {
	cases := []struct {
		name    string
		extra   []string
		lang    string
		id      string
		game    Game
		profile string
	}{
		{"russian second game", []string{"allods2.exe", "Scenario.DLL"}, "russian", ROM2RU, GameROM2, ROM2RU},
		{"english second game", []string{"ALLODS2.EXE", "scenario.dll"}, "english", ROM2EN, GameROM2, ROM2EN},
		{"second game, unknown language", []string{"allods2.exe", "scenario.dll"}, "", ROM2, GameROM2, ROM2},
		{"first game", nil, "russian", ROM1RU, GameROM1, ROM1RU},
		{"one marker is not the second game", []string{"allods2.exe"}, "english", ROM1EN, GameROM1, ROM1EN},
		{"the other marker alone is not the second game", []string{"scenario.dll"}, "russian", ROM1RU, GameROM1, ROM1RU},
		{"the five archives alone are the first game", nil, "english", ROM1EN, GameROM1, ROM1EN},
	}
	for _, c := range cases {
		root := fixture(t, "unknown-main", c.extra...)
		m, err := Detect(root, lang(c.lang))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if m.ID() != c.id || m.Exact || m.Profile.GameOf() != c.game {
			t.Errorf("%s: match = %+v, want inexact %s of %s", c.name, m, c.id, c.game)
		}
	}
}

func TestSecondGameProfilesStateTheirLimits(t *testing.T) {
	for _, id := range []string{ROM2EN, ROM2RU, ROM2} {
		p, ok := Find(id)
		if !ok || p.GameOf() != GameROM2 {
			t.Fatalf("Find(%s) = %+v, %v", id, p, ok)
		}
		if p.Mission() != 10 || p.Limits.NoCharacterGeneration || p.Limits.OriginalSaveRefusal != "" || len(p.Limits.Notes) != 0 {
			t.Errorf("%s: limits %+v", id, p.Limits)
		}
	}
	for _, p := range Profiles {
		if p.GameOf() == GameROM1 && p.Game != "" && p.Game != GameROM1 {
			t.Errorf("%s: game %q", p.ID, p.Game)
		}
	}
}

func TestSecondGameMatchStatement(t *testing.T) {
	loose := Match{Profile: unrecognisedROM2}.String()
	if !strings.Contains(loose, "unrecognised build and language") {
		t.Fatalf("statement = %q", loose)
	}
}

func TestStraightConeRowsBelongToTheEnglishSecondGameBuild(t *testing.T) {
	en, _ := Find(ROM2EN)
	ru, _ := Find(ROM2RU)
	if got := en.StraightCone[2]; len(got) != 5 || got[0] != -1 || got[1] != -1 || got[4] != 2 {
		t.Errorf("english pulse 2 row = %v, want -1 -1 0 1 2", got)
	}
	for stage, row := range ru.StraightCone {
		if row != nil {
			t.Errorf("russian pulse %d row = %v, want none", stage, row)
		}
	}
}

// Only the Russian second-game build raises a hero body on the corpse walk
// (R2-ENGINE-1825) and skips the session blow hook (R2-ENGINE-4426); both second-game builds bound the sack merge.
func TestCorpseRulesBelongToTheSecondGameBuilds(t *testing.T) {
	for _, id := range []string{ROM1EN, ROM1RU, ROM2EN, ROM2RU, ROM2} {
		p, _ := Find(id)
		ru, second := id == ROM2RU, id == ROM2EN || id == ROM2RU
		if p.HeroBodyRaise != ru || (p.DeathSackCap == 1024) != second || !second && p.DeathSackCap != 0 || p.InnEnchantOvershoot != (id == ROM2EN) || p.QuietSessionBlows != ru {
			t.Errorf("%s: hero body raise %v, death sack cap %d, inn enchant overshoot %v, quiet session blows %v", id, p.HeroBodyRaise, p.DeathSackCap, p.InnEnchantOvershoot, p.QuietSessionBlows)
		}
	}
}

func TestCreatureResistanceHeadingFollowsEdition(t *testing.T) {
	if got := (Profile{}).CreatureResistanceHeading(); !got {
		t.Fatal("the default profile does not keep the first game's creature heading")
	}
	for _, tc := range []struct {
		id   string
		want bool
	}{
		{ROM1EN, true}, {ROM1RU, true}, {ROM1Demo, true},
		{ROM2EN, false}, {ROM2RU, false}, {ROM2, false},
	} {
		profile, ok := Find(tc.id)
		if !ok {
			t.Fatalf("profile %s is absent", tc.id)
		}
		if got := profile.Edition().CreatureResistanceHeading; got != tc.want {
			t.Errorf("profile %s creature resistance heading = %v, want %v", tc.id, got, tc.want)
		}
		if got := profile.CreatureResistanceHeading(); got != tc.want {
			t.Errorf("profile %s creature resistance heading accessor = %v, want %v", tc.id, got, tc.want)
		}
	}
}

func TestCastNeedsSightFollowsEdition(t *testing.T) {
	for _, tc := range []struct {
		id   string
		want bool
	}{
		{ROM1EN, true}, {ROM1RU, true}, {ROM1Demo, true},
		{ROM2EN, false}, {ROM2RU, false}, {ROM2, false},
	} {
		profile, ok := Find(tc.id)
		if !ok {
			t.Fatalf("profile %s is absent", tc.id)
		}
		if got := profile.CastNeedsSight(); got != tc.want {
			t.Errorf("profile %s cast needs sight = %v, want %v", tc.id, got, tc.want)
		}
	}
}

// The second game plays its two logo movies and then its intro, cutpaths
// row 0, before the menu (R2-ENGINE-338, R2-ENGINE-423, DIV-4098); the first
// game keeps its logos and intro.
func TestStartupCutscenesFollowEdition(t *testing.T) {
	for _, tc := range []struct {
		id          string
		first, last string
		count       int
	}{
		{ROM1EN, "logos/buka.smk", "intro/99.smk", 102},
		{ROM2EN, "logos/publisher.smk", "intro/99.smk", 101},
		{ROM2RU, "logos/publisher.smk", "intro/99.smk", 101},
	} {
		profile, ok := Find(tc.id)
		if !ok {
			t.Fatalf("profile %s is absent", tc.id)
		}
		got := profile.Edition().StartupCutscenes
		if len(got) != tc.count || got[0] != tc.first || got[len(got)-1] != tc.last {
			t.Errorf("profile %s plays %d startup movies %v, want %d from %s to %s", tc.id, len(got), got, tc.count, tc.first, tc.last)
		}
	}
}

// A third game is one more row of the game table: detection, its edition,
// Known, Find, Nameable, the build statement, the slot words and the mod
// family read it with no other change, and the two games keep their answers.
func TestAThirdGameIsOneMoreRow(t *testing.T) {
	kept := games
	t.Cleanup(func() { games = kept })
	third := GameRow{
		Game:         "rom3",
		Marks:        []string{"allods2.exe", "scenario.dll", "allods3.dat"},
		Edition:      Edition{SlotWord: "rom3", Game: "rom3", Files: "rom3", Script: "rom2"},
		Unrecognised: Profile{ID: "rom3", Title: "Third game, unrecognised build", Game: "rom3"},
		ModFamily:    []string{"rom3"},
	}
	games = append(append([]GameRow(nil), kept...), third)

	// A name no table row carries is refused where the table is checked; a
	// row for it makes the third game one more row of each table.
	rowtable.New("files", "Files", rowtable.Row[int]{Name: "rom1"}, rowtable.Row[int]{Name: "rom2"}, rowtable.Row[int]{Name: "rom3"})
	if err := CheckEditions(); err != nil {
		t.Fatalf("a third game with its row: %v", err)
	}
	rowtable.New("files", "Files", rowtable.Row[int]{Name: "rom1"}, rowtable.Row[int]{Name: "rom2"})
	if err := CheckEditions(); err == nil || !strings.Contains(err.Error(), `"rom3"`) {
		t.Fatalf("a third game naming a files row a table lacks: %v", err)
	}

	for _, c := range []struct {
		extra []string
		game  Game
		id    string
	}{
		{[]string{"allods2.exe", "scenario.dll", "allods3.dat"}, "rom3", "rom3"},
		{[]string{"allods2.exe", "scenario.dll"}, GameROM2, ROM2},
		{[]string{"allods3.dat"}, GameROM1, ROM1},
		{nil, GameROM1, ROM1},
	} {
		m, err := Detect(fixture(t, "unknown-main", c.extra...), lang(""))
		if err != nil || m.Profile.GameOf() != c.game || m.ID() != c.id {
			t.Errorf("root with %v: %+v, %v; want %s of %s", c.extra, m, err, c.id, c.game)
		}
		if c.game == "rom3" && !strings.Contains(m.String(), "unrecognised build and language") {
			t.Errorf("third game's statement %q", m.String())
		}
	}
	if e := Game("rom3").Edition(); e.Files != "rom3" || e.Script != "rom2" || e.SlotWord != "rom3" {
		t.Errorf("third game's edition %+v", e)
	}
	if !Game("rom3").Known() || Game("rom4").Known() || !GameROM2.Known() || !Game("").Known() {
		t.Error("Known does not read the table")
	}
	if Game("rom4").Edition().Game != GameROM1 || Game("").Normal() != GameROM1 {
		t.Error("a game without a row is not the default game")
	}
	if p, ok := Find("rom3"); !ok || p.GameOf() != "rom3" || !Nameable("rom3") || Nameable(ROM1) {
		t.Errorf("Find(rom3) = %+v, %v", p, ok)
	}
	if got := strings.Join(SlotWords(), ","); got != "rom1,rom2,rom3" {
		t.Errorf("slot words %s", got)
	}
	if got := strings.Join(AppliesTo("rom3"), ","); got != "rom3,rom3" || ModFamilyOf("rom3") != "rom3" {
		t.Errorf("third game applies to %s", got)
	}
	if got := strings.Join(AppliesTo(ROM2RU), ","); got != "rom2-ru,rom2" {
		t.Errorf("second game applies to %s", got)
	}
	if got := Games(); len(got) != 3 || got[2] != "rom3" {
		t.Errorf("games %v", got)
	}
}
