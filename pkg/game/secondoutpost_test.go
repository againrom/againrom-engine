package game

import (
	"bytes"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A second-game mission whose map opens the type-10 gate builds the knights'
// Outpost at mission start. Our SAVE writes no Outpost field: the file equals
// the one of the same mission without the gate and the entry, and a LOAD of
// it holds the Outpost in its loaded state, no member, group 0 and reload
// 120 (R2-SESSION-502, R2-SESSION-503).
func TestSecondMissionOutpostSavesNothingAndLoadsEmpty(t *testing.T) {
	hostile := map[[2]int]uint16{{0, 1}: 1, {1, 0}: 1}
	c := secondGuardMission()
	c.gate, c.outposts, c.stances = 4, [][4]uint32{{5, 7, 2, 0}}, hostile
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), c)
	secondBagEnter(t, f, app, screen)
	built := f.live.world.Outposts()
	if len(built) != 1 || built[0].Owner != 2 || built[0].Group != 5 || built[0].Reload != 7 || len(built[0].Members) != 2 {
		t.Fatalf("mission start Outposts = %+v, want Player 2's Group 5 with reload 7", built)
	}
	raw := secondPageSave(t, f, app)

	plain := secondGuardMission()
	plain.stances = hostile
	pf, papp, pscreen, _ := secondBagFrontOf(t, secondBagSample(), plain)
	secondBagEnter(t, pf, papp, pscreen)
	if len(pf.live.world.Outposts()) != 0 {
		t.Fatalf("a map without the gate built %+v", pf.live.world.Outposts())
	}
	if !bytes.Equal(raw, secondPageSave(t, pf, papp)) {
		t.Fatal("the SAVE of the Outpost mission differs from the one without it")
	}

	cold := secondMissionLoadBytesOf(t, c, raw)
	if cold.live == nil {
		t.Fatal("the file does not LOAD")
	}
	loaded := cold.live.world.Outposts()
	if len(loaded) != 1 || loaded[0].Owner != 2 || loaded[0].Group != 0 || loaded[0].Reload != 120 || loaded[0].Counting || len(loaded[0].Members) != 0 {
		t.Fatalf("LOAD Outposts = %+v, want the loaded state", loaded)
	}

	// A session map authors the local slot as a computer and names Player 2
	// Self; where the table builds Players, the entry seats the local slot as
	// human before the Self loop.
	sc := secondGuardMission()
	sc.with = func(f *FrontEnd) { f.Table.FreshPlayers = mapload.SlotPlayers }
	local := sc.units[0]
	local.Owner, local.UnitID, local.GroupID, local.X = 1, 9, 0, 44<<8|0x80
	sc.gate, sc.units = 4, append(sc.units, local)
	sc.names, sc.participants = map[int]string{0: "Local", 1: "Self"}, map[int]uint32{0: 1}
	sf, sapp, _, _ := secondBagFrontOf(t, secondBagSample(), sc)
	address, _ := MissionMap(10)
	fill := sessionEntry(&mapSession{entry: MapEntry{Source: address}, end: func(*Mission) string { return "" }})
	fill.mapFile = mapInContainer
	req := missionRequest{n: 10, party: sf.Carried, town: sf.Town, fill: fill}
	if err := sapp.OpenMission(sf.requestOpener(req)); err != nil || sf.live == nil {
		t.Fatalf("session entry: %v %s", err, sapp.HeadlessMessage())
	}
	for _, e := range sf.live.world.Entities() {
		if e.Owner == sim.SelfSlot && e.SuppressRewards {
			t.Fatalf("the session's local unit %d took the Self mark", e.ID)
		}
	}
}
