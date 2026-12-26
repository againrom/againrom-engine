package base

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/rowtable"
)

// worldOf is a world.res holding the named entries.
func worldOf(entries ...string) []byte {
	var files []synth.File
	for _, e := range entries {
		files = append(files, synth.File{Path: e, Data: []byte{1}})
	}
	return synth.Archive(files)
}

// markedRoot is a fixture whose world.res holds the named entries.
func markedRoot(t *testing.T, main string, entries []string, extra ...string) string {
	t.Helper()
	root := fixture(t, main, extra...)
	if err := os.WriteFile(filepath.Join(root, "world.res"), worldOf(entries...), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRootGameComesFromItsArchives(t *testing.T) {
	second := []string{"data/itemname.bin"}
	loose := []string{"allods2.exe", "scenario.dll"}
	cases := []struct {
		name    string
		entries []string
		extra   []string
		lang    string
		id      string
		game    Game
		profile string
	}{
		{"russian second game", second, nil, "russian", ROM2RU, GameROM2, ROM2RU},
		{"english second game", []string{"Data/ItemName.BIN"}, nil, "english", ROM2EN, GameROM2, ROM2EN},
		{"second game, unknown language", second, nil, "", ROM2, GameROM2, ROM2},
		{"first game", nil, nil, "russian", ROM1RU, GameROM1, ROM1RU},
		{"loose second-game files do not decide", []string{"data/data.bin"}, loose, "english", ROM1EN, GameROM1, ROM1EN},
		{"the five archives alone are the first game", nil, nil, "english", ROM1EN, GameROM1, ROM1EN},
	}
	for _, c := range cases {
		root := markedRoot(t, "unknown-main", c.entries, c.extra...)
		m, err := Detect(root, lang(c.lang))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if m.ID() != c.id || m.Exact || m.Profile.GameOf() != c.game {
			t.Errorf("%s: match = %+v, want inexact %s of %s", c.name, m, c.id, c.game)
		}
	}
}

// A known main archive settles the game, and a world.res of the other game
// beside it is reported as a mix rather than opened.
func TestKnownMainArchiveSettlesTheGame(t *testing.T) {
	build := func(s string) []Build { return []Build{{Size: int64(len(s)), SHA256: digestOf(s)}} }
	profiles := []Profile{
		{ID: "one", Builds: build("first-main")},
		{ID: "two", Game: GameROM2, Builds: build("second-main!")},
	}
	marked := []string{"data/itemname.bin"}
	for _, c := range []struct {
		main    string
		entries []string
		id      string // empty: a mix
	}{
		{"first-main", nil, "one"},
		{"second-main!", marked, "two"},
		{"first-main", marked, ""},
		{"second-main!", nil, ""},
	} {
		m, err := DetectIn(markedRoot(t, c.main, c.entries), profiles, nil)
		var mixed *MixedError
		if c.id == "" {
			if !errors.As(err, &mixed) || mixed.Main == mixed.Rest {
				t.Errorf("%s with %v: %+v, %v; want a mix", c.main, c.entries, m, err)
			}
		} else if err != nil || m.ID() != c.id || !m.Exact {
			t.Errorf("%s with %v: %+v, %v; want %s", c.main, c.entries, m, err, c.id)
		}
	}
	// A world.res that cannot be read says nothing against the digest.
	m, err := DetectIn(fixture(t, "second-main!"), profiles, nil)
	if err != nil || m.ID() != "two" {
		t.Errorf("unreadable world.res: %+v, %v", m, err)
	}
}

func TestSecondGameProfilesStateTheirLimits(t *testing.T) {
	for _, id := range []string{ROM2EN, ROM2RU, ROM2} {
		p, ok := Find(id)
		if !ok || p.GameOf() != GameROM2 {
			t.Fatalf("Find(%s) = %+v, %v", id, p, ok)
		}
		if p.Mission() != 10 || p.Limits.NoCharacterGeneration || len(p.Limits.Notes) != 0 {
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
		if p.HeroBodyRaise != ru || (p.DeathSackCap == 1024) != second || !second && p.DeathSackCap != 0 || p.InnEnchantOvershoot != (id == ROM2EN) || p.QuietSessionBlows != ru ||
			p.SessionFixedDiplomacy != ru || p.SessionSackEighth != ru || p.SessionPickupActs != ru || p.SessionRounds != ru || (p.CharacterFileLimit == 0xffff) != ru || (p.RenameLimit == 11) != ru {
			t.Errorf("%s: hero body raise %v, death sack cap %d, inn enchant overshoot %v, quiet session blows %v", id, p.HeroBodyRaise, p.DeathSackCap, p.InnEnchantOvershoot, p.QuietSessionBlows)
		}
	}
}

// The second game plays its two logo movies and then its intro, cutpaths
// row 0, before the menu (R2-ENGINE-338, R2-ENGINE-423); the first
// game's 1C logo leads (SESS-337).
func TestStartupCutscenesFollowEdition(t *testing.T) {
	for _, tc := range []struct {
		id          string
		first, last string
		count       int
	}{
		{ROM1EN, "logos/1c.smk", "intro/99.smk", 102},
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
		Marks:        []string{"world/data/itemname.bin", "world/data/third.bin"},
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
		entries []string
		game    Game
		id      string
	}{
		{[]string{"data/itemname.bin", "data/third.bin"}, "rom3", "rom3"},
		{[]string{"data/itemname.bin"}, GameROM2, ROM2},
		{[]string{"data/third.bin"}, GameROM1, ROM1},
		{nil, GameROM1, ROM1},
	} {
		m, err := Detect(markedRoot(t, "unknown-main", c.entries), lang(""))
		if err != nil || m.Profile.GameOf() != c.game || m.ID() != c.id {
			t.Errorf("root with %v: %+v, %v; want %s of %s", c.entries, m, err, c.id, c.game)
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
