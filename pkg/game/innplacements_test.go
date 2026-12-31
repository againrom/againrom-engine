package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// After a LOAD an Inn's roles stay on the units that had them at the entry.
func TestInnRolesStayOnTheirUnitsAfterALoad(t *testing.T) {
	for _, c := range []struct {
		name            string
		numbers         []uint16
		ids             []sim.EntityID
		escorts, levels []int
	}{
		{"nobody left the list", []uint16{0, 11, 11, 13}, []sim.EntityID{0, 1, 2, 3}, []int{0, 1, 2}, []int{5, 6, 7, 8}},
		{"numbered anew", []uint16{0, 11, 11, 13}, []sim.EntityID{4, 2, 3, 0}, nil, []int{8}},
		{"a unit is gone", []uint16{0, 11, 13, 14}, []sim.EntityID{0, 1, 2}, []int{0, 1, 2}, []int{5, 6, 7, 8}},
		{"no numbered unit left", []uint16{0, 11, 12, 13}, []sim.EntityID{0}, []int{0, 1, 2}, []int{5, 6, 7, 8}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var units []alm.Unit
			var entities []sim.Entity
			for i, n := range c.numbers {
				units = append(units, alm.Unit{UnitID: n})
				if i < len(c.ids) {
					entities = append(entities, sim.Entity{ID: c.ids[i], MapUnitID: n})
				}
			}
			got := moveInnPlacements(sim.InnMap{Escorts: []sim.EntityID{0, 1, 2}, Levels: []uint8{5, 6, 7, 8}}, units, entities, true)
			var escorts, levels []int
			for _, id := range got.Escorts {
				escorts = append(escorts, int(id))
			}
			for _, level := range got.Levels {
				levels = append(levels, int(level))
			}
			if !slices.Equal(escorts, c.escorts) || !slices.Equal(levels, c.levels) {
				t.Errorf("escorts %v levels %v, want %v and %v", escorts, levels, c.escorts, c.levels)
			}
		})
	}
	// Loads by rows, with the saved ids, and by records.
	for _, way := range []string{"rows", "saved ids", "records"} {
		t.Run("shared numbers, "+way, func(t *testing.T) {
			c := secondMissionContent{side: 128, creatures: map[int]dbEntry{}, objects: []alm.Object{{X: 58 << 8, Y: 100 << 8, Kind: 67, Field0C: 1, Field12: 7, Field0E: 1}, {X: 68 << 8, Y: 100 << 8, Kind: 67, Field0C: 1, Field12: 9}},
				buildings: make(dbCollection, 68), main: []synth.File{{Path: "text/quest.txt", Data: []byte("#quest4\r\nEscort the knight\r\n")}}}
			for i, n := range []uint16{11, 11, 13, 14} {
				p := make([]int32, 62)
				for j := range p {
					p[j] = -1
				}
				p[4], p[29], p[30], p[37], p[55] = 1, 71, 1, 100, int32(9201+i)
				c.creatures[2+i] = dbEntry{name: "Kind" + string(rune('A'+i)), params: p}
				u := alm.Unit{X: uint32(60+2*i)<<8 | 0x80, Y: 96<<8 | 0x80, ClassID: 9, ClassSubID: 1, ServerID: uint32(9201 + i), Owner: 1, UnitID: n}
				if i == 2 {
					u.DefID = 4 // the escort role
				}
				c.units = append(c.units, u)
			}
			c.buildings[67] = dbEntry{name: "Inn", params: []int32{1, 1, 0, 100, 1, 1}}
			f, app, screen, _ := secondBagFrontOf(t, nil, c)
			secondBagEnter(t, f, app, screen)
			raw := secondPageSave(t, f, app)
			switch way {
			case "saved ids":
				raw = withoutTownLeaf(t, raw, sav.NativeSessionPath)
			case "records":
				raw = withoutEngineDocument(t, raw)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0600); err != nil {
				t.Fatal(err)
			}
			f, app = secondMissionLoadOf(t, c, dir, "game0001.sav")
			if f.live == nil {
				t.Fatal(app.HeadlessMessage())
			}
			// A unit in the party is out of the loaded list.
			full := f.live.mission.state.authoredMap().Units
			shortened := *f.live.mission.state.Map
			shortened.Units = slices.Concat(full[:2], full[3:])
			joined := loadedInnPlacements(&Mission{Map: &shortened, authoredUnits: full}, f.Table, []sim.Entity{{ID: 40, MapUnitID: 13}})
			if !slices.Equal(joined.Escorts, []sim.EntityID{40}) {
				t.Errorf("escorts %v with the unit in the party, want [40]", joined.Escorts)
			}
			screen = f.TownScreen().(*townScreen)
			hero := f.live.mission.ids[0]
			for i := range 2400 {
				var cmds []sim.Command
				if i == 0 {
					cmds = []sim.Command{sim.UseStructure(hero, 0)}
				}
				if r := sim.StepReported(f.live.world, cmds); len(r.Visits) > 0 {
					f.live.observeVisits(r.Visits)
					break
				}
			}
			f.live.push()
			if !screen.OpenMissionShop() {
				t.Fatal("the inn did not open")
			}
			quests := f.live.world.CurrentPolicy().ROM2.InnQuests
			if len(quests) == 0 {
				t.Fatal("the inn offers no quest")
			}
			for _, q := range quests {
				if e, ok := f.live.world.Entity(sim.EntityID(q.Subject)); !ok || e.MapUnitID != 13 {
					t.Errorf("quest kind %d names entity %d, map unit %d, want map unit 13", q.Kind, q.Subject, e.MapUnitID)
				}
			}
		})
	}
}
