package game

import (
	"fmt"
	"image"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// The debug mode has the areas of the triggers' conditions as the running world
// holds them: a box of a trigger that has fired, a square that goes with its
// unit and is gone with it, and the answer whether each condition holds. In a
// network game there are none, the orders on their way stand as they will run,
// and the host's setting alone, not the joined player's, opens the mode.
func TestMapDebugShowsTheTriggersAreas(t *testing.T) {
	conditions := []scriptNode{
		{label: "In the box", opcode: 2, id: 1, values: []uint32{91, 14, 15, 17, 18}, tags: []uint32{4, 5, 6, 5, 6}},
		{label: "One", opcode: 0x10002, id: 2, values: []uint32{1}, tags: []uint32{1}},
		{label: "Near", opcode: 6, id: 3, values: []uint32{91, 91}, tags: []uint32{4, 4}},
		{label: "Three", opcode: 0x10002, id: 4, values: []uint32{3}, tags: []uint32{1}},
	}
	actions := []scriptNode{
		{label: "Drop location", opcode: dropActionOpcode, id: 99, values: []uint32{26, 26}, tags: []uint32{5, 6}},
		{label: "Set120", opcode: 3, id: 1, values: []uint32{120, 1}, tags: []uint32{1, 1}},
	}
	m, err := alm.AppendScriptRecord(synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Units: extendedUnits, Type7Payload: scriptPayload(actions, conditions)}),
		alm.ScriptRecord{Variables: 150, Triggers: []alm.ScriptTrigger{
			{Name: "Gate", Once: 1, Group: []uint32{0}, Left: []uint32{1}, Right: []uint32{2}, Cmp: []uint32{0}, Acts: []uint32{1}},
			{Name: "Round", Group: []uint32{0}, Left: []uint32{3}, Right: []uint32{4}, Cmp: []uint32{2}, Acts: []uint32{1}},
		}})
	if err != nil {
		t.Fatal(err)
	}
	f := extendedScriptFront(t, m)
	w := openExtendedMission(t, f, 0)
	src := &mapDebugSource{mw: f.live}
	if a := src.Areas(); len(a) != 2 || !a[0].Told || !a[0].Once || a[0].Fired || a[0].Cells != image.Rect(14, 15, 18, 19) || a[0].Name != "T1 Gate" ||
		!a[1].Told || a[1].Once || a[1].Cells != image.Rect(12, 13, 19, 20) {
		t.Fatalf("before the first check: %+v", a)
	}
	for range 40 {
		f.live.tick()
	}
	a := src.Areas()
	if holds, told := src.AreaHolds(0); !a[0].Fired || a[1].Fired || !holds || !told {
		t.Fatalf("after a check: %+v, the box holds %v (told %v)", a, holds, told)
	}
	if holds, _ := src.AreaHolds(1); holds {
		t.Error("the square's condition holds")
	}
	unit := src.areasAt[1].check.Unit
	for range 200 {
		sim.Step(w, []sim.Command{sim.MoveTo(unit, sim.CellPoint{X: 25, Y: 16})})
	}
	e, _ := w.Entity(unit)
	if a = src.Areas(); e.X == 15 || a[1].Cells != image.Rect(int(e.X)-3, int(e.Y)-3, int(e.X)+4, int(e.Y)+4) {
		t.Errorf("the unit walked to %d,%d, its square is %v", e.X, e.Y, a[1].Cells)
	}
	f.live.netMapDebug = false
	if !src.Allowed() {
		t.Error("a game of one player asks for the host's setting")
	}

	for _, host := range []bool{false, true} {
		t.Run(fmt.Sprintf("host %v", host), func(t *testing.T) {
			c := visitCasesOf(66)[0]
			made, fronts := c.front, 0
			c.front = func(t *testing.T) *FrontEnd {
				f := made(t)
				f.SetNetworkMapDebug(host == (fronts == 0))
				fronts++
				return f
			}
			s := openRulesSession(t, c, [2]string{})
			if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
				t.Fatal(err)
			}
			s.step(t, "the host alone", func() bool { return s.f[0].live != nil && s.f[0].live.world.Tick() > 20 })
			s.joinRunning(t, "the entry")
			for i, f := range s.f {
				if err := s.app[i].HeadlessKey("ctrl-shift-f9"); err != nil {
					t.Fatal(err)
				}
				src := &mapDebugSource{mw: f.live}
				if !src.Network() || src.Allowed() != host || f.live.view.MapDebugShown() != host || src.Areas() != nil || src.Undetected() != nil {
					t.Errorf("player %d: allowed %v, shown %v", i, src.Allowed(), f.live.view.MapDebugShown())
				}
			}
			mw := s.f[0].live
			hero, l := netPlayHero(t, mw, mw.localSlot).ID, mw.lockstep
			move := func(x int32) []sim.Command { return []sim.Command{sim.MoveTo(hero, sim.CellPoint{X: x, Y: 1})} }
			mw.pending, l.unsent.Commands = move(4), move(3)
			for turn := uint64(1); turn <= 2; turn++ {
				l.packets[l.nextTurn+100+turn] = map[uint32]TurnPacket{l.localSlot: {Commands: move(int32(turn))}}
			}
			var last []int32
			for _, c := range mw.ordersNotCarried() {
				last = append(last, c.X)
			}
			if n := len(last); n < 4 || fmt.Sprint(last[n-4:]) != "[1 2 3 4]" {
				t.Errorf("the orders on their way run in the order %v", last)
			}
		})
	}
}
