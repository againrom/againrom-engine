package game

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

func sessionDefinitions(t *testing.T, p base.Profile, change string) *mapload.Table {
	t.Helper()
	fs := &vfs.FS{}
	addRuleFile := func(path string, b []byte) {
		read := false
		fs.Overlay(path, func() ([]byte, error) {
			if read {
				t.Fatalf("read %s twice", path)
			}
			read = true
			return b, nil
		})
	}
	number := func(key string, value int32) synth.RegNode {
		if change == key {
			value++
		}
		return synth.RegNode{Name: key, Kind: 2, Int: value}
	}
	section := func(name string, keys ...synth.RegNode) []byte {
		return synth.Reg(0x11, []synth.RegNode{{Name: name, Kind: 1, Children: keys}})
	}
	label, picture, sound := "Captain", "bolt", int32(7)
	if change == "art" {
		label, picture, sound = "Guard", "arrow", 8
	}
	var db synth.DataBin
	db.Titles = []string{label}
	db.Rows[synth.DataBinBuildings] = []synth.DataBinRow{{Name: label, Params: []int32{2, 2, 3, 10, number("Blocking", 5).Int, 1}}}
	unit := make([]int32, 48)
	unit[45] = number("Units[45]", 0).Int
	db.Rows[synth.DataBinUnits] = []synth.DataBinRow{{Name: "unit", Params: unit}}
	db.Rows[synth.DataBinHumans] = []synth.DataBinRow{{Name: "hero", Params: make([]int32, 26)}}
	if change == "row key" {
		db.Rows[synth.DataBinHumans][0].Name = "guard"
	}
	addRuleFile(tableAddress, db.Bytes())
	addRuleFile(terrainCostsAddress, section("Terrain", number("CostSand", 14)))
	if change != "absent" {
		addRuleFile(guardRangeAddress, section("Scanning", number("MinimalGuardRan", 8)))
	}
	addRuleFile(NPCRegistry, section("npc1", number("DataBinID", 9), synth.RegNode{Name: "Name", Str: label}))
	fs.Overlay(npcNamesPath, func() ([]byte, error) { return []byte(label), nil })
	body := "swordsman"
	if change == "body class" {
		body = "axeman"
	}
	addRuleFile(HeroPictureAddress, []byte(body))
	addRuleFile(ProjectileRegistry, synth.ProjectilesReg(1, []synth.RegNode{number("ID", 4), number("Phases", 2),
		number("Homing", 0), {Name: "File", Str: picture}}))
	addRuleFile(UnitRegistry, synth.UnitsReg(nil, []synth.RegNode{number("ID", 9), number("ShootDelay", 2),
		number("TileSize", 1), {Name: "Sound", Kind: 6, Ints: []int32{sound}}, {Name: "DescText", Str: label}}))
	if addr := filesOf(p.GameOf()).itemPacket; addr != "" {
		packet := append(make([]byte, 9), 7, 0, 0, 0, byte(number("Flags", 2).Int), 0, 5, 1, byte(number("Price", 3).Int), 0, 0, 0)
		addRuleFile(addr, packet)
	}
	d, err := LoadDefinitionsOf(fs, p)
	if err != nil {
		t.Fatal(err)
	}
	return d.Table
}

func TestInstalledRuleFiles(t *testing.T) {
	w := words.For("english")
	now := SessionStart{Game: "game", Build: "1" + netProtocol, Mods: "a", Name: "Keeper", Data: mapload.RuleDigest{Map: 1}}
	var old SessionStart
	if err := json.Unmarshal([]byte(`{"Game":"game","Build":"1/6","Mods":"a","Name":"Keeper"}`), &old); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(now)
	if err != nil {
		t.Fatal(err)
	}
	var peer SessionStart
	if err := json.Unmarshal(wire, &peer); err != nil || peer.Data != now.Data {
		t.Fatalf("rule sums on the wire: %+v, %v", peer.Data, err)
	}
	for _, junk := range []string{strings.Repeat("x", 600), strings.Repeat("x\":1,\"", 200)} {
		if err := json.Unmarshal([]byte(`{"Data":{"`+junk+`":1}}`), &peer); err == nil {
			t.Fatal("oversized rule object accepted")
		}
	}
	var unknown SessionStart
	if err := json.Unmarshal([]byte(`{"Data":{"foreign":1,"Map":3}}`), &unknown); err != nil {
		t.Fatal(err)
	}
	if got := differentFiles(mapload.RuleDigest{}, unknown.Data); got != "world.res (map.reg)" {
		t.Fatalf("received names changed the refusal: %q", got)
	}
	var legacy struct{ Game, Build, Mods, Name string }
	if err := json.Unmarshal(wire, &legacy); err != nil || legacy.Build != "1/7" {
		t.Fatalf("old reader: %+v, %v", legacy, err)
	}
	seen := SessionStart{Game: legacy.Game, Build: legacy.Build, Mods: legacy.Mods, Name: legacy.Name}
	if got, want := old.unlike(seen, w), fmt.Sprintf(w.Text("connect.otherbuild"), "1/6", "1/7"); got != want {
		t.Fatalf("old peer reads %q, want %q", got, want)
	}
	for _, tc := range []struct {
		peer SessionStart
		want string
	}{
		{SessionStart{Game: "other"}, w.Text("connect.othergame")},
		{SessionStart{Game: now.Game, Mods: "a"}, fmt.Sprintf(w.Text("connect.otherbuild"), "1/7", "?")},
		{old, fmt.Sprintf(w.Text("connect.otherbuild"), "1/7", "1/6")},
		{SessionStart{Game: now.Game, Build: now.Build, Name: now.Name}, w.Text("connect.othermods")},
		{SessionStart{Game: now.Game, Build: now.Build, Mods: "a", Name: now.Name}, fmt.Sprintf(w.Text("connect.otherdata"), "world.res (map.reg)")},
		{now, w.Text("connect.samename")},
		{SessionStart{Game: now.Game, Build: now.Build, Mods: "a", Data: now.Data}, ""},
	} {
		if got := now.unlike(tc.peer, w); got != tc.want {
			t.Errorf("peer %+v: %q, want %q", tc.peer, got, tc.want)
		}
	}
	for _, id := range []string{base.ROM1EN, base.ROM2RU} {
		p, _ := base.Find(id)
		first := sessionDefinitions(t, p, "")
		want := first.Installed
		for field, part := range map[string]string{
			"art":             "",
			"absent":          "",
			"Units[45]":       "world.res (data.bin)",
			"Blocking":        "world.res (data.bin)",
			"row key":         "world.res (data.bin)",
			"CostSand":        "world.res (map.reg)",
			"MinimalGuardRan": "world.res (ai.reg)",
			"DataBinID":       "scenario.res (npc.reg)",
			"body class":      "main.res (heropicture.txt)",
			"Homing":          "graphics.res (projectiles.reg)",
			"Phases":          "graphics.res (projectiles.reg)",
			"ShootDelay":      "graphics.res (units.reg)",
			"TileSize":        "graphics.res (units.reg)",
			"Flags":           "world.res (itemname.pkt)",
			"Price":           "world.res (itemname.pkt)",
		} {
			if (field == "Price" || field == "Flags") && filesOf(p.GameOf()).itemPacket == "" {
				continue
			}
			got := sessionDefinitions(t, p, field).Installed
			if diff := differentFiles(want, got); diff != part || (got == want) != (part == "") {
				t.Errorf("%s %s changed %q, want %q", id, field, diff, part)
			}
		}
		f := &FrontEnd{InstallResources: InstallResources{Table: first}}
		mark := f.modDigest()
		for _, set := range []mod.Set{
			{Mods: []mod.SetEntry{{ID: "gear"}}},
			{Mods: []mod.SetEntry{{ID: "art", StateFree: true}}},
			{},
		} {
			if err := f.SetMods(first.Rules, set, false); err != nil {
				t.Fatal(err)
			}
			if first.Installed != want || (f.modDigest() == mark) != set.Marked().Empty() {
				t.Fatalf("%s switched mods changed the wrong comparison", id)
			}
		}
	}
}

func TestSessionChecksInstalledRulesBeforeEntry(t *testing.T) {
	for _, c := range sessionEndCases() {
		t.Run(c.name, func(t *testing.T) {
			makeFront := c.front
			edition := ""
			c.front = func(t *testing.T) *FrontEnd {
				f := makeFront(t)
				table := sessionDefinitions(t, f.Base().Profile, edition)
				f.Table.Installed = table.Installed
				f.Table.Build.MinimalGuardRange = table.Build.MinimalGuardRange
				edition = "art"
				return f
			}
			t.Run("equal lobby", func(t *testing.T) {
				players := newRulesSession(t, c, [2]string{})
				players.turns(t, 2)
			})
			edition = ""
			s := openRulesSession(t, c, [2]string{})
			guest := s.f[1]
			changed := sessionDefinitions(t, guest.Base().Profile, "MinimalGuardRan")
			equal, floor := guest.Table.Installed, guest.Table.Build.MinimalGuardRange
			if equal != s.f[0].Table.Installed {
				t.Fatal("presentation changed the rules")
			}
			guest.Table.Installed, guest.Table.Build.MinimalGuardRange = changed.Installed, changed.Build.MinimalGuardRange
			want := fmt.Sprintf(guest.Words.Engine.Text("connect.otherdata"), "world.res (ai.reg)")
			refused := func(where string) {
				t.Helper()
				if err := s.app[1].HeadlessConnectionAnswer(1); err != nil {
					t.Fatal(err)
				}
				s.step(t, where, func() bool {
					box, open := s.app[1].HeadlessConnection()
					return open && slices.Contains(box.Rows, s.app[1].HeadlessMessage()) && s.app[1].HeadlessMessageText() == want
				})
				if guest.live != nil {
					t.Fatal("guest entered with another guard range")
				}
			}
			refused("lobby")
			s.step(t, "host refusal", func() bool { return s.app[0].HeadlessMessageText() == want })
			if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
				t.Fatal(err)
			}
			s.step(t, "host starts", func() bool { return s.f[0].live != nil })
			host := s.f[0].live
			refused("running map")
			at := host.world.Tick()
			s.step(t, "host continues", func() bool { return host.world.Tick() > at+4 })
			if host.lockstep.end != SessionPlaying || len(host.world.HumanOwners()) != 1 {
				t.Fatal("refusal changed the host's session")
			}
			guest.Table.Installed, guest.Table.Build.MinimalGuardRange = equal, floor
			s.joinRunning(t, "only words, pictures and sounds differ")
			s.turns(t, 2)
		})
	}
}
