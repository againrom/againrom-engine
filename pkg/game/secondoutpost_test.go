package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func TestSecondMissionOutpostResumesItsCountdown(t *testing.T) {
	hostile := map[[2]int]uint16{{0, 1}: 1, {1, 0}: 1}
	c := secondGuardMission()
	c.gate, c.outposts, c.stances = 4, [][4]uint32{{5, 7, 2, 0}}, hostile
	f, app, screen, _ := secondBagFrontOf(t, secondBagSample(), c)
	secondBagEnter(t, f, app, screen)
	built := f.live.world.Outposts()
	if len(built) != 1 || built[0].Owner != 2 || built[0].Group != 5 || built[0].Reload != 7 || built[0].Countdown != 7 || len(built[0].Members) != 2 {
		t.Fatalf("mission start Outposts = %+v, want Player 2's Group 5 with reload 7", built)
	}
	for _, m := range built[0].Members {
		if err := f.live.world.HeadlessKill(m.ID); err != nil {
			t.Fatal(err)
		}
	}
	for range 20000 {
		sim.Step(f.live.world, nil)
		if _, ran := f.live.world.WorldPassJustRan(); ran && f.live.world.Outposts()[0].Countdown == 4 {
			break
		}
	}
	if o := f.live.world.Outposts()[0]; !o.Counting || o.Countdown != 4 {
		t.Fatal("the knights never started their countdown")
	}
	raw := secondPageSave(t, f, app)
	records, older := withoutEngineDocument(t, raw), beforeKeptRows(t, raw)
	end := binary.LittleEndian.Uint32(records[4:])
	label := make([]byte, 256)
	copy(label, "Server Multiplayer save file.")
	two := append(append(records[:end:end], label...), records[end:]...)
	if got, want := string(sav.LabelAt(two)), string(sav.LabelAt(records)); got != want {
		t.Fatalf("the second label reads %q, want %q", got, want)
	}
	for _, tc := range []struct {
		file []byte
		left int32
	}{{raw, 4}, {withoutEngineLeaf(t, raw), 4}, {older, 4}, {withoutEngineLeaf(t, older), 7}, {records, 7}, {two, 7}} {
		cold := secondMissionLoadBytesOf(t, c, tc.file)
		if cold.live == nil {
			t.Fatal("the file does not LOAD")
		}
		w := cold.live.world
		loaded := w.Outposts()
		if len(loaded) != 1 || loaded[0].Owner != 2 || loaded[0].Group != 5 || loaded[0].Reload != 7 || loaded[0].Countdown != tc.left || loaded[0].Counting != (tc.left == 4) || len(loaded[0].Members) != 2 {
			t.Fatalf("LOAD Outposts = %+v, want group 5 with %d passes left", loaded, tc.left)
		}
		for range 20000 {
			sim.Step(w, nil)
			if w.EntityAlive(loaded[0].Members[0].ID) && w.EntityAlive(loaded[0].Members[1].ID) {
				break
			}
		}
		if o := w.Outposts()[0]; o.Counting || o.Countdown != 7 || !w.EntityAlive(o.Members[0].ID) || !w.EntityAlive(o.Members[1].ID) {
			t.Fatalf("the knights did not return: %+v", o)
		}
	}

	plain := secondGuardMission()
	plain.stances = hostile
	pf, papp, pscreen, _ := secondBagFrontOf(t, secondBagSample(), plain)
	secondBagEnter(t, pf, papp, pscreen)
	if len(pf.live.world.Outposts()) != 0 {
		t.Fatalf("a map without the gate built %+v", pf.live.world.Outposts())
	}

	// A session map names Player 2 Self; the entry seats the character's player
	// as human before the Self loop, which marks a unit of the map's Player 1, a
	// computer, and not his.
	sc := secondGuardMission()
	sc.with = func(f *FrontEnd) { f.Table.FreshPlayers = mapload.SlotPlayers }
	local := sc.units[0]
	local.Owner, local.UnitID, local.GroupID, local.X = 1, 9, 0, 44<<8|0x80
	sc.gate, sc.units = 4, append(sc.units, local)
	sc.names, sc.participants = map[int]string{0: "Local", 1: "Self"}, map[int]uint32{0: 1}
	sf, sapp, _, _ := secondBagFrontOf(t, secondBagSample(), sc)
	address, _ := MissionMap(10)
	session := &mapSession{party: sf.Carried, entry: MapEntry{Source: address}, end: func(*Mission) string { return "" }}
	fill := sessionEntry(session)
	fill.mapFile = mapInContainer
	req := missionRequest{n: 10, party: session.startParty(), town: sf.Town, fill: fill}
	if err := sapp.OpenMission(sf.requestOpener(req)); err != nil || sf.live == nil {
		t.Fatalf("session entry: %v %s", err, sapp.HeadlessMessage())
	}
	for _, e := range sf.live.world.Entities() {
		if e.Owner == sessionSeat && e.SuppressRewards || e.Owner == sim.SelfSlot && !e.SuppressRewards {
			t.Fatalf("unit %d of player %d: Self mark %v", e.ID, e.Owner, e.SuppressRewards)
		}
	}
}
