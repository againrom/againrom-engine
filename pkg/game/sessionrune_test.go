package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/a2c"
	"againrom/pkg/formats/alm"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
)

// runeCase is the second game's session on a map with two start cells, its
// item table holding the two runes and each character file 3 points.
func runeCase(starts [2]sim.CellPoint) sessionCase {
	c := sessionCases()[1]
	c.mapB = func(t *testing.T) []byte {
		content := secondMissionContent{gate: 2, level: 1}
		for i, at := range starts {
			n := alm.ScriptNode{Opcode: 0x10002, ID: uint32(i + 1)}
			n.Value[0], n.Value[1] = uint32(at.X), uint32(at.Y)
			content.actions = append(content.actions, n)
		}
		return secondMissionMapOf(64, 64, content)
	}
	record := c.record
	c.record = func(t *testing.T) []byte {
		file, err := a2c.Read(record(t))
		if err != nil {
			t.Fatal(err)
		}
		file.E.Player[2] = 3
		b, err := a2c.Write(file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	made := c.front
	c.front = func(t *testing.T) *FrontEnd {
		f := made(t)
		rows := dbCollection{{}, {name: "Quest_RuneF", params: make([]int32, 8)}, {name: "Quest_RuneA", params: make([]int32, 8)}}
		f.Table.MagicItems = rows
		return f
	}
	return c
}

// runeCell is where team's rune, row team+1 of runeCase's item table, lies on
// the ground.
func runeCell(mw *mapWorld, team int) (sim.CellPoint, bool) {
	for _, s := range mw.world.Sacks() {
		if slices.Contains(s.Items, uint16(0x0e01+team)) {
			return sim.CellPoint{X: s.X, Y: s.Y}, true
		}
	}
	return sim.CellPoint{}, false
}

// Two engines play teamplay by the founder's points for a rune: each hero
// starts at his team's cell, the runes appear when both players are ready, the
// host carries the other team's rune home for his and his team's points under
// its picture, and a carrier who falls leaves the rune in his bag. The points begin at the
// character file's and are written to it. Both machines hold one World.
func TestNetworkSessionCarriesARuneHome(t *testing.T) {
	starts := [2]sim.CellPoint{{X: 16, Y: 16}, {X: 34, Y: 16}}
	s := newRulesSession(t, runeCase(starts), [2]string{"[Settings]\r\nGameType=TEAMPLAY\r\nFlagScore=5\r\n", ""})
	told := [2][]string{}
	until := func(what string, done func(*mapWorld) bool) {
		t.Helper()
		for last := s.f[0].live.world.Tick() + 4000; !done(s.f[0].live) || !done(s.f[1].live); {
			tick := s.f[0].live.world.Tick() + 8
			if tick > last {
				t.Fatalf("%s never came; sacks %+v, told %q", what, s.f[0].live.world.Sacks(), told[0][max(0, len(told[0])-3):])
			}
			for i, lines := range s.play(t, [2]uint64{tick, tick}) {
				told[i] = slices.Compact(append(told[i], lines...))
			}
			s.sameWorld(t, what)
		}
	}
	host := s.f[0].live
	hero := netPlayHero(t, host, host.localSlot).ID
	for i, f := range s.f {
		mw := f.live
		e := netPlayHero(t, mw, mw.localSlot)
		if d := max(e.X-starts[i].X, starts[i].X-e.X, e.Y-starts[i].Y, starts[i].Y-e.Y); d > 4 {
			t.Errorf("player %d starts at (%d,%d), want his team's cell %v", mw.localSlot, e.X, e.Y, starts[i])
		}
	}
	host.chatCommand("#ready")
	until("the first word", func(mw *mapWorld) bool { return mw.world.Tick() >= 32 })
	if at, ok := runeCell(host, 0); ok {
		t.Fatalf("a rune lies at %v before both players are ready", at)
	}
	s.f[1].live.chatCommand("#ready")
	until("the runes", func(mw *mapWorld) bool {
		a, _ := runeCell(mw, 0)
		b, _ := runeCell(mw, 1)
		return a == starts[0] && b == starts[1]
	})

	take := func() {
		t.Helper()
		host.pending = append(host.pending, sim.PickUp(hero, starts[1]))
		until("the taking", func(mw *mapWorld) bool { _, ok := runeCell(mw, 1); return !ok })
	}
	flags := func(what string, ground, over int) {
		t.Helper()
		for i, f := range s.f {
			f.live.projectiles = &terrain.EffectSet{Flags: [2]*terrain.EffectSheet{{Frames: []*terrain.EffectFrame{{}}}, {Frames: []*terrain.EffectFrame{{}}}}}
			f.live.push()
			carried := f.live.view.UnitFlags()
			if lying := f.live.sackFlags(); len(lying) != ground || len(carried) != over || over != 0 && carried[0].ID != uint32(hero) {
				t.Errorf("%s: peer %d draws %d runes on the ground and %+v over units", what, i, len(lying), carried)
			}
		}
	}
	flags("the start", 2, 0)
	take()
	flags("the taking", 1, 1)
	host.pending = append(host.pending, sim.MoveTo(hero, starts[0]))
	until("the rune's way home", func(mw *mapWorld) bool { return mw.world.TeamScore(0) != 0 })
	for i, f := range s.f {
		scores := f.live.world.PlayerScores()
		if at, _ := runeCell(f.live, 1); at != starts[1] || f.live.world.TeamScore(0) != 5 || f.live.world.TeamScore(1) != 0 ||
			len(scores) != 2 || scores[0] != (sim.PlayerScore{Player: host.localSlot, Points: 8}) || scores[1].Points != 3 {
			t.Errorf("peer %d: rune at %v, teams %d and %d, players %+v", i, at, f.live.world.TeamScore(0), f.live.world.TeamScore(1), scores)
		}
		if text, teams := f.live.scoreText(host.localSlot), f.live.teamLines(); text != "8" || len(teams) != 2 ||
			!strings.HasPrefix(teams[0], "team 1: 5 - ") || !strings.HasPrefix(teams[1], "team 2: 0 - ") {
			t.Errorf("peer %d lists the host's score as %q and the teams as %q", i, text, teams)
		}
		for _, want := range []string{"The blue flag is back at its base.", "has taken the blue flag.", "has brought the blue flag to the red base."} {
			if !slices.ContainsFunc(told[i], func(line string) bool { return strings.Contains(line, want) }) {
				t.Errorf("peer %d was never told %q: %q", i, want, told[i])
			}
		}
	}

	host.mission.buildings.fell(host)
	b, err := os.ReadFile(filepath.Join(s.dir[0], "10.a2c"))
	if err != nil {
		t.Fatal(err)
	}
	if file, err := a2c.Read(b); err != nil || file.E.Player[2] != 8 {
		t.Errorf("the written character holds %d points (%v), want 8", file.E.Player[2], err)
	}

	take()
	for _, f := range s.f {
		f.live.world.CheatKillPlayer(host.localSlot)
	}
	until("the carrier's bag", func(mw *mapWorld) bool { _, ok := runeCell(mw, 1); return ok })
	if at, _ := runeCell(host, 1); host.world.TeamScore(0) != 5 {
		t.Errorf("the fallen carrier's rune lies at %v and his team has %d points", at, host.world.TeamScore(0))
	}
	if !slices.ContainsFunc(told[1], func(line string) bool { return strings.Contains(line, "has lost the blue flag.") }) {
		t.Errorf("the fall of the carrier was not told: %q", told[1])
	}
	for i, f := range s.f {
		f.live.refreshScoreCard()
		var score []string
		for _, l := range s.app[i].HeadlessTextLines() {
			if l.Place == "score" {
				score = append(score, l.Text)
			}
		}
		if len(score) != 5 || score[0] != "Score" || score[1] != "Red 5" || score[2] != "Blue 0" || !strings.HasSuffix(score[3], " 8") {
			t.Errorf("peer %d's score panel is %q", i, score)
		}
	}
}
