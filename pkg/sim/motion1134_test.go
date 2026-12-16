package sim

import "testing"

// TestSavedMotion1134OutOfBoundsRouteCellRefusesAdmission proves a saved
// route naming a cell the native map does not have marks the motion
// Issue/inactive rather than being consumed uncontested and indexing outside
// the map later (MOVE-ROUTE-004's packed cell, confirmed by SAV-630's own
// save/load arm reading; savedMotionFixture's map is Bounds{32,32}).
func TestSavedMotion1134OutOfBoundsRouteCellRefusesAdmission(t *testing.T) {
	const wantIssue = "saved route names a cell outside the native map"
	for _, tc := range []struct {
		name  string
		apply func(*SavedActorMotion)
	}{
		{"static-x", func(m *SavedActorMotion) { m.StaticRoute = []uint16{250} }},          // x=250
		{"static-y", func(m *SavedActorMotion) { m.StaticRoute = []uint16{250 << 8} }},     // y=250
		{"dynamic", func(m *SavedActorMotion) { m.DynamicRoute = []uint16{250<<8 | 250} }}, // x=250,y=250
		{"second-element", func(m *SavedActorMotion) { m.StaticRoute = append(m.StaticRoute, 250) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m, cs, bs := savedMotionFixture(t, 224, 128, 32, 0, 2, 3, 8)
			tc.apply(&m)
			importSavedMotion(t, w, m, cs, bs)
			motions, _, _, present := w.SavedActorMotions()
			if !present || len(motions) != 1 {
				t.Fatalf("motion not carried: present=%v n=%d", present, len(motions))
			}
			if motions[0].Active || motions[0].Issue != wantIssue {
				t.Fatalf("out-of-bounds route cell: active=%v issue=%q", motions[0].Active, motions[0].Issue)
			}
			if _, err := w.MarshalBinary(); err != nil {
				t.Fatalf("unsupported route state lost native saveability: %v", err)
			}
			// An inactive, issue-marked motion must not be silently advanced.
			Step(w, nil)
			after, _, _, _ := w.SavedActorMotions()
			if after[0].Active {
				t.Fatal("Step activated a motion admission had refused")
			}
		})
	}
}

// Map-edge route cells at (0,0) and (31,31) are admitted without bounds
// refusal. Because the lone dynamic cell (31,31) is more than 2 cells from
// (15,16) and has at most 5 nodes, continuation hands native movement one step
// toward it while leaving the carried lists untouched (DIV-953, MOVE-283).
func TestSavedMotion1134InBoundsRouteCellsAtTheMapEdgeAdmit(t *testing.T) {
	w, m, cs, bs := savedMotionFixture(t, 128, 128, 0, 0, 0, 0, 0)
	w.entities[0].ActorState = actorStatePatrol
	m.StaticRoute = []uint16{0}
	m.DynamicRoute = []uint16{uint16(31)<<8 | 31}
	importSavedMotion(t, w, m, cs, bs)
	motions, _, _, present := w.SavedActorMotions()
	if !present || motions[0].Issue != "native movement continues the imported route" || motions[0].Current || motions[0].Active {
		t.Fatalf("map-edge route cells should admit and continue: present=%v issue=%q current=%v active=%v",
			present, motions[0].Issue, motions[0].Current, motions[0].Active)
	}
	if len(motions[0].StaticRoute) != 1 || motions[0].StaticRoute[0] != 0 {
		t.Fatalf("carried static route should be untouched: %v", motions[0].StaticRoute)
	}
	if len(motions[0].DynamicRoute) != 1 || motions[0].DynamicRoute[0] != uint16(31)<<8|31 {
		t.Fatalf("carried dynamic route should be untouched: %v", motions[0].DynamicRoute)
	}
	at := indexOfEntity(w.entities, motions[0].Entity)
	e := w.entities[at]
	if !e.HasTarget || e.TargetX != 16 || e.TargetY != 17 {
		t.Fatalf("far 1-node edge route should target one step (16,17): hasTarget=%v x=%d y=%d", e.HasTarget, e.TargetX, e.TargetY)
	}
	if got := w.routes[at]; len(got) != 1 || got[0] != (cell{x: 16, y: 17}) {
		t.Fatalf("far 1-node edge route should hold one step [(16,17)]: %v", got)
	}
}

// TestSavedMotion1134DomainBlockedRouteCellIsKept proves a saved route naming a
// cell the unit's own domain cannot cross is admitted and handed to native
// movement like any other route. MOVE-ROUTE-004 states the original's own
// route extractor "does not re-test passability", so a blocked cell in a saved
// route is expected input, and the world that holds it must still Save.
func TestSavedMotion1134DomainBlockedRouteCellIsKept(t *testing.T) {
	w, m, cs, bs := savedMotionFixture(t, 128, 128, 0, 0, 0, 0, 0)
	idx, ok := w.cellIndex(16, 16) // savedMotionFixture's own StaticRoute[0] and DynamicRoute[0]
	if !ok {
		t.Fatal("fixture cell (16,16) is unexpectedly out of bounds")
	}
	w.grid[idx] = blockGround // entity 7 names no domain, so it is DomainGround
	importSavedMotion(t, w, m, cs, bs)
	motions, _, _, present := w.SavedActorMotions()
	if !present || motions[0].Issue != "native movement continues the imported route" {
		t.Fatalf("domain-blocked route cell: present=%v issue=%q", present, motions[0].Issue)
	}
	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatalf("a domain-blocked saved route must still let the world Save: %v", err)
	}
	var back World
	if err := back.UnmarshalBinary(form); err != nil {
		t.Fatalf("the saved world did not load: %v", err)
	}
	at := indexOfEntity(w.entities, motions[0].Entity)
	if len(w.routes[at]) == 0 || len(back.routes[at]) != len(w.routes[at]) {
		t.Fatalf("the route crossing the closed cell was not kept and saved: %v, loaded %v", w.routes[at], back.routes[at])
	}
}
