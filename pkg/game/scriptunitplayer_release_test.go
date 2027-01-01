package game

import (
	"fmt"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
)

// A script's unit given to a player of the map who had no unit and stood in no
// player list is the same unit after SAVE and a cold LOAD.
// The Hashes of the played and the loaded World may differ: their fields are compared.
func TestReleaseSecondScriptUnitOfAPlayerWithNoUnitSurvivesSAVE(t *testing.T) {
	secondGameRoot(t)
	for _, tc := range []struct {
		mission int
		owner   string
		slot    uint32
	}{{10, ", 2", 2}, {72, ", 3", 3}} {
		t.Run(fmt.Sprint(tc.mission), func(t *testing.T) {
			rules := unitScripts(t, modrt.Options{Report: func(s string) { t.Error(s) }}, `def on_mission_started(e):
    h = e.party[0]
    for dx in range(2, 14):
        c = cell(h.x + dx, h.y, "Foot_Animated")
        if c.passable and c.free:
            spawn_unit("Foot_Animated", h.x + dx, h.y`+tc.owner+`)
            return
    fail("no free cell")
`)
			front := func() *FrontEnd {
				f := secondGameFront(t)
				if err := f.SetMods(rules, mod.Set{}, false); err != nil {
					t.Fatal(err)
				}
				return f
			}
			f := front()
			app := f.App("a unit for a player with no unit")
			app.Layout(1024, 768)
			if err := app.HeadlessActivate("new game"); err != nil {
				t.Fatal(err)
			}
			f.Town.second = secondCampaignAt(tc.mission, tc.mission)
			f.Town.second.current = partyPlace{}
			if err := app.OpenMission(f.MissionOpener(tc.mission)); err != nil {
				t.Fatal(err)
			}
			w := f.live.world
			before := map[sim.EntityID]bool{}
			held := map[uint32]bool{}
			for _, e := range w.Entities() {
				before[e.ID], held[e.Owner] = true, true
			}
			dismissSecondMissionDialogue(t, app, f.live)
			var made sim.Entity
			for range 40 {
				f.live.tick()
				for _, e := range w.Entities() {
					if !before[e.ID] && !held[e.Owner] && made.ID == 0 {
						made = e
					}
				}
			}
			if made.ID == 0 || tc.slot != 0 && made.Owner != tc.slot {
				t.Fatalf("no unit of a player with no unit: %d, players with units %v", made.Owner, held)
			}
			slot := made.Owner
			dismissSecondMissionDialogue(t, app, f.live)
			var saved []byte
			if err := f.captureSave(captureCommitted, true, func(s Snapshot, label string) (err error) {
				saved, err = f.ExportCurrentSave(s, label)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			g := front()
			open, town, err := g.RestoreOriginal(saved)
			if err != nil || town {
				t.Fatal("cold LOAD", town, err)
			}
			cold := g.App("cold LOAD of the unit")
			cold.Layout(1024, 768)
			if err := cold.OpenMission(open); err != nil {
				t.Fatal(err)
			}
			dismissSecondMissionDialogue(t, cold, g.live)
			c := g.live.world
			same := func(when int) {
				t.Helper()
				_, ok := w.Entity(made.ID)
				if _, held := c.Entity(made.ID); !ok || !held {
					t.Fatalf("after %d ticks the unit stands %v, loaded %v", when, ok, held)
				}
				assertCurrentWorldEqual(t, w, c, fmt.Sprintf("after %d ticks", when))
				for _, pair := range [][2]uint32{{sim.SelfSlot, slot}, {slot, sim.SelfSlot}} {
					x, y := w.Relations(), c.Relations()
					if x.Byte(pair[0], pair[1]) != y.Byte(pair[0], pair[1]) || !y.Hostile(pair[0], pair[1]) {
						t.Fatalf("after %d ticks relation %v is %d, loaded %d", when, pair, x.Byte(pair[0], pair[1]), y.Byte(pair[0], pair[1]))
					}
				}
			}
			same(0)
			for tick := 1; tick <= 400; tick++ {
				f.live.tick()
				g.live.tick()
				if tick%20 == 0 {
					same(tick)
				}
			}
			e, _ := c.Entity(made.ID)
			t.Logf("mission %d: unit %d of player %d, at %d,%d hp %d after 400 ticks", tc.mission, made.ID, slot, e.X, e.Y, e.HP)
		})
	}
}
