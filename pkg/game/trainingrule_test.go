package game

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func practiceFront(t *testing.T) *FrontEnd {
	t.Helper()
	f := duelFront(t, 1000, 1, 1)
	f.SetRandomLaunch(42, true, false)
	row := f.Table.Units.(dbCollection)[1].params
	row[15], row[37] = 30000, 2000
	f.Table.Shapes, f.Table.Materials = emptyScale{}, emptyScale{}
	f.Table.Weapons = dbCollection{{}, {name: "Iron Short Sword", params: chargenWeaponParams(data.SkillBlade)}}
	return f
}

func TestPracticeFightStaysEqualThroughSaveAndLoad(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"practice"})
	if err != nil {
		t.Fatal(err)
	}
	type player struct {
		f      *FrontEnd
		misses int
	}
	newPlayer := func(percent string) *player {
		p := &player{f: practiceFront(t)}
		f := p.f
		opt := modrt.Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) {
			if strings.Contains(s, "miss 1") && strings.Contains(s, percent+"%, XP ") && !strings.HasSuffix(s, "XP 0") {
				p.misses++
			}
		}}
		res, err := modrt.Load(entries, "rom1-en", []mod.SettingFlag{{Mod: "practice", Key: "miss", Value: percent}}, opt)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetMods(res.Rules, res.Set, false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(ModCheckLines(res), "\n"), "on_training: practice/main.star:1") {
			t.Fatal("missing rule in Check")
		}
		return p
	}
	a, b := newPlayer("50"), newPlayer("50")
	if a.f.modDigest() != b.f.modDigest() || a.f.modDigest() == newPlayer("0").f.modDigest() {
		t.Fatal("wrong network settings digest")
	}
	for _, p := range []*player{a, b} {
		f := p.f
		party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
		if err := f.App("Practice").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatal(err)
		}
	}
	id := a.f.live.mission.ids[0]
	enemy := poolEntity(t, a.f.live.world, 91).ID
	fight := func(x, y *player) {
		before := generatedCampaignEntity(t, x.f, id)
		seen := x.misses
		cmds := []sim.Command{sim.Attack(id, enemy)}
		for range 600 {
			sim.Step(x.f.live.world, cmds)
			sim.Step(y.f.live.world, cmds)
			cmds = nil
			if x.f.live.world.Hash() != y.f.live.world.Hash() || x.misses != y.misses {
				t.Fatal("players disagree")
			}
			if x.misses > seen {
				after := generatedCampaignEntity(t, x.f, id)
				if before.XPSlot == 0 || after.SkillXP[before.XPSlot] <= before.SkillXP[before.XPSlot] {
					t.Fatal("no credit on miss")
				}
				return
			}
		}
		t.Fatal("no training on a miss")
	}
	fight(a, b)
	reload := func(p *player) *player {
		raw, _, _ := saveCurrentEffect(t, p.f)
		cold := newPlayer("50")
		open, town, err := cold.f.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatal("LOAD", town, err)
		}
		if err := cold.f.App("Practice loaded").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		assertCurrentWorldEqual(t, p.f.live.world, cold.f.live.world, "practice")
		return cold
	}
	fight(reload(a), reload(b))
}
