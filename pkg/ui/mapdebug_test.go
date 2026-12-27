package ui

import (
	"image"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/words"
)

type mapDebugWorld struct {
	network, closed bool
	reads           int
	stamp           uint64
	orders          map[uint32]MapUnitOrder
	cells           map[uint32]image.Point
	undetected      []MapEntity
	areas           []MapTriggerArea
}

func (w *mapDebugWorld) Stamp() uint64             { return w.stamp }
func (w *mapDebugWorld) Network() bool             { return w.network }
func (w *mapDebugWorld) Allowed() bool             { return !w.closed }
func (w *mapDebugWorld) Undetected() []MapEntity   { return w.undetected }
func (w *mapDebugWorld) Areas() []MapTriggerArea   { return w.areas }
func (w *mapDebugWorld) AreaHolds(int) (_, _ bool) { return true, true }
func (w *mapDebugWorld) Order(id uint32) (MapUnitOrder, image.Point, bool) {
	w.reads++
	o, ok := w.orders[id]
	return o, w.cells[id], ok
}
func (w *mapDebugWorld) Unit(id uint32) (MapUnitDebug, bool) {
	w.reads++
	o, ok := w.orders[id]
	return MapUnitDebug{Cell: w.cells[id], Orders: []MapUnitOrder{o, {Order: "MOVE", Cell: image.Pt(7, 7), HasCell: true, Sent: true}}, Wait: "pass", WaitCount: 5, Reach: 1, Sight: 6}, ok
}
func (w *mapDebugWorld) StructureScript(uint32) (uint32, bool) { return 0, false }
func (w *mapDebugWorld) Sack(image.Point) (int, int64, bool)   { return 0, 0, false }

// Off, the debug mode of the map reads and draws nothing. On, it draws the way
// and the label of a unit nobody selected, reads the world once while it
// stands, and says the selected unit's orders in the box. In a network game
// another player's unit has no way, no label and no box, and a goal the player
// does not see has no number, no cell and no line. A felled unit and one that is
// invisible to the player have a label. The pointer inside triggers' areas has
// the box tell the triggers, the smallest area first. The box makes room for
// the traffic box. The mode its key switched on stays on in the next mission,
// and a host that does not allow it keeps the key from switching it.
func TestMapDebugShowsEveryUnitsOrder(t *testing.T) {
	v := litViewer(t)
	v.SetWords(Words{Engine: words.For("en")})
	v.SetLocalOwner(1)
	const own, foreign, hidden, felled = 1, 2, 3, 4
	world := &mapDebugWorld{orders: map[uint32]MapUnitOrder{
		own:     {Order: "IDLE"},
		foreign: {Order: "ATTACK", Goal: InspectionSubject{InspectionUnit, own}, Cell: image.Pt(2, 2), HasCell: true},
	}, cells: map[uint32]image.Point{own: {2, 2}, foreign: {8, 5}, hidden: {5, 1}, felled: {5, 8}}}
	v.SetMapDebugSource(world)
	v.SetEntities([]MapEntity{
		{ID: own, Owner: 1, Cell: image.Pt(2, 2), Name: "OWN", Life: LifeAlive, HP: 9, MaxHP: 9},
		{ID: foreign, Owner: 2, Cell: image.Pt(8, 5), Name: "FOE", Life: LifeAlive, HP: 9, MaxHP: 9, Route: []image.Point{{7, 4}, {6, 3}}},
	})
	shown := func() (legs int, labels []string, rows []string) {
		legs = len(v.displayedPathSegments())
		for _, p := range v.placeMapDebug() {
			if p.label != nil {
				labels = append(labels, p.label.text)
			}
		}
		if _, _, ok := v.mapDebugBoxPresent(); ok {
			for _, it := range v.mapDebugBox().items {
				rows = append(rows, it.label+": "+it.value)
			}
		}
		return legs, labels, rows
	}
	if legs, labels, rows := shown(); legs != 0 || labels != nil || rows != nil || world.reads != 0 {
		t.Fatalf("off: %d legs, labels %q, box %q, %d reads", legs, labels, rows, world.reads)
	}
	v.ToggleMapDebug()
	legs, labels, rows := shown()
	// Two legs, a mark of two on the last cell and the line to the target.
	if want := []string{"IDLE 2,2", "ATTACK #1 8,5 -> 2,2"}; legs != 5 || !slices.Equal(labels, want) || rows != nil {
		t.Fatalf("on: %d legs, labels %q, box %q", legs, labels, rows)
	}
	reads := world.reads
	if shown(); world.reads != reads {
		t.Fatal("a standing world was read again")
	}
	v.sel = selection{foreign}
	_, _, rows = shown()
	for _, want := range []string{": FOE #2", "Order: ATTACK OWN #1 2,2, distance 6", "Next: MOVE 7,7 (on its way)",
		"Waits: the group reads the order, steps left: 5", "Range: sight 6, blow 1"} {
		if !slices.Contains(rows, want) {
			t.Errorf("the box %q lacks %q", rows, want)
		}
	}
	world.network, world.stamp = true, 1
	if legs, labels, rows = shown(); legs != 0 || !reflect.DeepEqual(labels, []string{"IDLE 2,2"}) || rows != nil {
		t.Fatalf("network: %d legs, labels %q, box %q", legs, labels, rows)
	}

	for _, goal := range []InspectionSubject{{InspectionUnit, 77}, {InspectionStructure, 7}} {
		world.stamp++
		world.orders[own] = MapUnitOrder{Order: "ATTACK", Goal: goal, Cell: image.Pt(9, 9), HasCell: true}
		v.sel = selection{own}
		if legs, labels, rows = shown(); !reflect.DeepEqual(labels, []string{"ATTACK 2,2"}) || !slices.Contains(rows, "Order: ATTACK") {
			t.Fatalf("a hidden goal %v: %d legs, labels %q, box %q", goal, legs, labels, rows)
		}
		x, y := v.pathCellCentre(image.Pt(9, 9))
		if slices.ContainsFunc(v.displayedPathSegments(), func(s pathSegment) bool { return s.X1 == x && s.Y1 == y }) {
			t.Fatalf("a line leads to the hidden goal %v", goal)
		}
	}

	world.network, world.stamp = false, world.stamp+1
	world.orders[own], world.orders[hidden], world.orders[felled] = MapUnitOrder{Order: "IDLE"}, MapUnitOrder{Order: "GUARD"}, MapUnitOrder{Order: "DOWN"}
	delete(world.orders, foreign)
	world.undetected = []MapEntity{{ID: hidden, Owner: 2, Cell: image.Pt(5, 1), Name: "GHOST", Life: LifeAlive}, {ID: felled, Owner: 2, Cell: image.Pt(5, 8), Life: LifeDowned}}
	if _, labels, _ = shown(); !slices.Contains(labels, "GUARD 5,1") || !slices.Contains(labels, "DOWN 5,8") {
		t.Fatalf("labels %q lack the invisible unit or the felled one", labels)
	}
	if _, picked := v.entityByID(hidden); picked {
		t.Fatal("the invisible unit joined the units of the view")
	}

	v.sel, world.stamp, world.undetected = nil, world.stamp+1, nil
	world.areas = []MapTriggerArea{
		{Trigger: 4, Name: "T5 WIDE", Cells: image.Rect(3, 3, 9, 9), Told: true},
		{Trigger: 1, Name: "T2 GATE", Cells: image.Rect(4, 5, 7, 7), Told: true, Once: true, Fired: true},
		{Trigger: 2, Name: "T3 AWAY"},
	}
	x, y := v.cellScreenCentre(image.Pt(5, 6))
	v.cursorX, v.cursorY, v.hasCursor = int(x), int(y), true
	_, labels, rows = shown()
	if want := []string{": T2 GATE", "State: has fired", "Fires: once", "Condition: 4,5 - 6,6, holds now", ": T5 WIDE", "State: waits", "Fires: each time it holds", "Condition: 3,3 - 8,8, holds now"}; !slices.Equal(rows, want) {
		t.Errorf("the triggers' box %q, want %q", rows, want)
	}
	if !slices.Contains(labels, "T5 WIDE") || !slices.Contains(labels, "T2 GATE") || slices.Contains(labels, "T3 AWAY") {
		t.Errorf("the areas' labels %q", labels)
	}
	if world.areas[1].ink() != paleInk(areaInk(1)) || world.areas[0].ink() != areaInk(4) || world.areas[2].ink() == areaInk(2) {
		t.Error("the ink of an area does not tell its state")
	}
	v.SetNetTraffic(func() [3]uint64 { return [3]uint64{} })
	v.trafficShown = true
	v.trafficPresent()
	if pic, at, ok := v.mapDebugBoxPresent(); !ok || v.trafficRect().Empty() || v.trafficRect().Overlaps(pic.Rect.Add(at)) {
		t.Error("the box lies on the traffic box")
	}

	a, on := mkOnMap(t)
	closed := &mapDebugWorld{network: true, closed: true}
	on.SetWords(Words{Engine: words.For("en")})
	on.SetMapDebugSource(closed)
	press := func() {
		t.Helper()
		if err := a.HeadlessKey("ctrl-shift-f9"); err != nil {
			t.Fatal(err)
		}
	}
	if press(); on.MapDebugShown() || len(on.MessageLines()) != 1 {
		t.Fatalf("the host does not allow the mode: shown %v, lines %v", on.MapDebugShown(), on.MessageLines())
	}
	closed.closed = false
	if press(); !on.beginMapDebug() {
		t.Error("the host allows the mode and it is closed")
	}
	if closed.closed = true; on.beginMapDebug() || !a.flow.mapDebugShown {
		t.Error("the mode left on shows in a game whose host does not allow it, or is forgotten")
	}
	next := litViewer(t)
	a.flow.enter(next, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if !next.MapDebugShown() {
		t.Error("the next mission opened with the mode off")
	}
}
