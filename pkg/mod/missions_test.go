package mod

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/herokind"
)

const goodMission = `# one mission
[[mission]]
key      = "prologue"
number   = 25
map      = "mission/{lang}/map.alm"
texts    = "mission/{lang}/text"
title    = "t"
briefing = "b"
after    = 20
guest    = 22
chapter  = 30
gold     = 50
carry    = "join"
`

func missionText(key string) (string, bool) {
	v, ok := map[string]string{"t": "Title", "b": "Briefing"}[key]
	return v, ok
}

func TestParseMissionsReadsAMission(t *testing.T) {
	d, err := ParseMissions("m", MissionsFile, []byte(goodMission), missionText, "ru")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Missions) != 1 || d.Empty() {
		t.Fatalf("%+v", d)
	}
	m := d.Missions[0]
	if m.Mod != "m" || m.Line != 2 || m.Key != "prologue" || m.Number != 25 || m.Map != "mission/ru/map.alm" ||
		m.Texts != "mission/ru/text" || m.Title != "Title" || m.Brief != "Briefing" || m.After != 20 ||
		m.Guest != 22 || m.Chapter != 30 || m.Gold != 50 || m.Carry != CarryJoin {
		t.Fatalf("%+v", m)
	}
	if got, ok := d.AfterWin(20, herokind.FemaleMage); !ok || got.Key != "prologue" {
		t.Fatalf("AfterWin: %+v %v", got, ok)
	}
	if _, ok := d.AfterWin(10, herokind.MaleFighter); ok {
		t.Fatal("AfterWin answered for a mission no declaration names")
	}
	if got, ok := d.Find("m", "prologue"); !ok || got.Number != 25 {
		t.Fatalf("Find: %+v %v", got, ok)
	}
	if _, ok := d.Find("other", "prologue"); ok {
		t.Fatal("Find answered for another mod")
	}
}

func TestParseMissionsRefusalsNameFileAndLine(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"outside", "key = \"a\"\n", "data/missions.toml:1: key is outside a table (this file holds [[mission]], [[mission-point]])"},
		{"unknown table", "[[join]]\n", `data/missions.toml:1: unknown table "join"`},
		{"unknown key", strings.Replace(goodMission, "gold     = 50", "gold     = 50\nwhen = 1", 1), `data/missions.toml:13: unknown key "when"`},
		{"point key", "[[mission-point]]\nnumber = 20\nkey = \"a\"\n", `data/missions.toml:3: unknown key "key" in [[mission-point]]`},
		{"point without place", "[[mission-point]]\nnumber = 20\n", "data/missions.toml:1: [[mission-point]] has no map-point"},
		{"point without number", "[[mission-point]]\nmap-point = { object = 4 }\n", "data/missions.toml:1: [[mission-point]] has no number"},
		{"point number", "[[mission-point]]\nnumber = 0\nmap-point = { object = 4 }\n", "data/missions.toml:2: number is 0; use 1 to 65535"},
		{"point twice", "[[mission-point]]\nnumber = 20\nmap-point = { object = 4 }\n[[mission-point]]\nnumber = 20\nmap-point = { object = 5 }\n", "data/missions.toml:4: mission 20 already has a map-point at line 1"},
		{"point of a row", goodMission + "map-point = { object = 4 }\n[[mission-point]]\nnumber = 25\nmap-point = { object = 5 }\n", "data/missions.toml:15: mission 25 already has a map-point at line 2"},
		{"zero number", strings.Replace(goodMission, "number   = 25", "number   = 0", 1), "data/missions.toml:4: number is 0; use 1 to 65535"},
		{"gold", strings.Replace(goodMission, "gold     = 50", "gold     = 2000000", 1), "data/missions.toml:12: gold is 2000000; use 0 to 1000000"},
		{"outside path", strings.Replace(goodMission, `"mission/{lang}/map.alm"`, `"../map.alm"`, 1), `data/missions.toml:5: map "../map.alm" is not a path inside the mod folder`},
		{"absolute path", strings.Replace(goodMission, `"mission/{lang}/map.alm"`, `"/map.alm"`, 1), `data/missions.toml:5: map "/map.alm" is not a path inside the mod folder`},
		{"text key", strings.Replace(goodMission, `title    = "t"`, `title    = "x"`, 1), `data/missions.toml:7: title names text key "x"`},
		{"carry", strings.Replace(goodMission, `"join"`, `"gold"`, 1), `data/missions.toml:13: carry is "gold"; use join`},
		{"chapter without guest", strings.Replace(goodMission, "guest    = 22\n", "", 1), "data/missions.toml:10: chapter belongs to a guest party; a row without party plays the main party"},
		{"adjust key", strings.Replace(goodMission, "gold     = 50", "gold     = 50\nadjust = [{ character = \"npc23\", luck = 5 }]", 1), `data/missions.toml:13: adjust entry 1: unknown key "luck"`},
		{"adjust value", strings.Replace(goodMission, "gold     = 50", "gold     = 50\nadjust = [{ hero = true, body = 101 }]", 1), `data/missions.toml:13: adjust entry 1: body is 101; set 1 to 100`},
		{"adjust slot", strings.Replace(goodMission, "gold     = 50", "gold     = 50\nadjust = [{ hero = true, fire = 5, blade = \"+1\" }]", 1), `data/missions.toml:13: adjust entry 1: fire and blade name one skill slot`},
		{"experience slot", strings.Replace(goodMission, "gold     = 50", "gold     = 50\nadjust = [{ hero = true, water_experience = \"+1\", axe_experience = \"+2\" }]", 1), `data/missions.toml:13: adjust entry 1: water_experience and axe_experience name one skill slot`},
		{"after itself", strings.Replace(goodMission, "after    = 20", "after    = 25", 1), "data/missions.toml:2: mission 25 cannot play after itself"},
		{"duplicate key", goodMission + strings.Replace(strings.Replace(goodMission, "25", "26", 1), "20", "21", 1), `data/missions.toml:15: mission key "prologue" is already used at line 2`},
		{"duplicate number", goodMission + strings.Replace(strings.Replace(goodMission, "prologue", "b", 1), "20", "21", 1), "data/missions.toml:15: mission number 25 is already used at line 2"},
		{"duplicate after", goodMission + strings.Replace(strings.Replace(goodMission, "prologue", "b", 1), "25", "26", 1), "data/missions.toml:15: a mission already plays after mission 20 at line 2"},
	}
	for _, field := range []string{`blade = ">=0"`, `body = ">=101"`, `axe = ">=+1"`, `fire = ">=-1"`} {
		src := strings.Replace(goodMission, "gold     = 50", "gold     = 50\nadjust = [{ hero = true, "+field+" }]", 1)
		_, err := ParseMissions("m", MissionsFile, []byte(src), missionText, "en")
		if err == nil || !strings.Contains(err.Error(), "data/missions.toml:13:") || !strings.Contains(err.Error(), `">=N"`) {
			t.Errorf("%s: %v", field, err)
		}
	}
	for _, value := range []string{"1", `"1"`, `"-1"`, `"+0"`, `">=1"`, `"+2147483648"`, `""`} {
		src := strings.Replace(goodMission, "gold     = 50", "gold     = 50\nadjust = [{ hero = true, blade_experience = "+value+" }]", 1)
		_, err := ParseMissions("m", MissionsFile, []byte(src), missionText, "en")
		if err == nil || !strings.Contains(err.Error(), `data/missions.toml:13: adjust entry 1: blade_experience must be written as "+N" with N from 1 to 2147483647`) {
			t.Errorf("blade_experience = %s: %v", value, err)
		}
	}
	for _, c := range cases {
		_, err := ParseMissions("m", MissionsFile, []byte(c.src), missionText, "en")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

func TestMissionReadsItsFilesFromTheModFolder(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := Mission{File: MissionsFile, Line: 2, Map: "mission/en/map.alm", Texts: "mission/en/text"}
	if err := m.ReadFiles(dir); err == nil || !strings.Contains(err.Error(), "data/missions.toml:2: map: mission/en/map.alm: no such file in the mod folder") {
		t.Fatalf("missing map: %v", err)
	}
	write("mission/en/map.alm", "MAP")
	if err := m.ReadFiles(dir); err == nil || !strings.Contains(err.Error(), "no such folder") {
		t.Fatalf("missing texts: %v", err)
	}
	write("mission/en/text/event01.txt", "E1")
	write("mission/en/text/tips01.txt", "T1")
	if err := m.ReadFiles(dir); err != nil {
		t.Fatal(err)
	}
	if string(m.MapBytes) != "MAP" || len(m.TextFiles) != 2 || string(m.TextFiles["event01.txt"]) != "E1" {
		t.Fatalf("%q %v", m.MapBytes, m.TextFiles)
	}
	for n := 3; n <= 150; n++ {
		write(fmt.Sprintf("mission/en/text/event%02d.txt", n), fmt.Sprint(n))
	}
	if err := m.ReadFiles(dir); err != nil || len(m.TextFiles) != 150 || string(m.TextFiles["event150.txt"]) != "150" {
		t.Fatalf("149 dialogs: %d files, %v", len(m.TextFiles), err)
	}
	write("mission/en/text/Event02.TXT", "x")
	if err := m.ReadFiles(dir); err == nil || !strings.Contains(err.Error(), "is not a mission text file name") {
		t.Fatalf("bad name: %v", err)
	}
}
