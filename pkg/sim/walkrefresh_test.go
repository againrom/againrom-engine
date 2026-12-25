package sim

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func waitingWalkerWorld(t *testing.T, dialect ScriptDialect) *World {
	t.Helper()
	w := mustWorld(t, 1, Bounds{Width: 32, Height: 32}, []Entity{
		{ID: 1, Owner: SelfSlot, X: 10, Y: 10, HP: 100, MaxHP: 100, Speed: 1000, Facing: 64, DesiredFacing: 64, TokenSize: 1, RotationSpeed: 100},
		{ID: 2, Owner: SelfSlot, X: 11, Y: 10, HP: 100, MaxHP: 100, Speed: 1000, Facing: 64, DesiredFacing: 64, TokenSize: 1, RotationSpeed: 100,
			Transit: 8, TransitTotal: 10},
	})
	if dialect == ScriptROM2 {
		asSecondGame(t, w)
	}
	w.entities[0].HasTarget, w.entities[0].TargetX, w.entities[0].TargetY = true, 15, 10
	w.routes[0] = []cell{{x: 11, y: 10}, {x: 12, y: 10}, {x: 13, y: 10}, {x: 14, y: 10}, {x: 15, y: 10}}
	w.entities[0].Walk = WalkRefresh{Searches: 2}
	return w
}

func TestCentredWalkerWaitingWithoutListedStepCountsAgeAndSaves(t *testing.T) {
	eachGame(t, waitingWalkerCountsAndSaves)
}

func waitingWalkerCountsAndSaves(t *testing.T, second bool) {
	w := waitingWalkerWorld(t, map[bool]ScriptDialect{false: ScriptROM1, true: ScriptROM2}[second])
	for pass := uint8(1); pass <= 3; pass++ {
		w.endBlockedWaits() // the Group pass, which sends the walk again
		Step(w, nil)
		Step(w, nil) // a wait counts no walk pass
		e := w.entities[0]
		if e.Walk.Listed || !e.Walk.Waited || e.Walk.Age != pass || e.Walk.Searches != 2 {
			t.Fatalf("pass %d: walk %+v, want unlisted waited age %d searches 2", pass, e.Walk, pass)
		}
	}
	form := mustMarshal(t, w)
	var cold World
	if err := cold.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(form, mustMarshal(t, &cold)) || cold.Hash() != w.Hash() || cold.entities[0].Walk != w.entities[0].Walk {
		t.Fatalf("saved waiting walk did not round-trip: live=%+v cold=%+v", w.entities[0].Walk, cold.entities[0].Walk)
	}
	for _, waiting := range []*World{w, &cold} {
		waiting.endBlockedWaits()
		Step(waiting, nil)
	}
	if cold.Hash() != w.Hash() || w.entities[0].Walk.Age != 4 {
		t.Fatalf("next tick after reload diverged: live=%+v cold=%+v", w.entities[0].Walk, cold.entities[0].Walk)
	}
}

// A unit goes round one that walks in vain: to the cell the asker stands on or
// to one a third unit holds. It waits for one whose goal is open (MOVE-132,
// MOVE-181, AI-1221).
func TestAWalkRefusedBesideItsGoalHoldsNobodyUp(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name string
			goal cell
			want uint8
		}{
			{"the cell of the asker", cell{x: 10, y: 10}, 0},
			{"the cell of a third unit", cell{x: 11, y: 11}, 0},
			{"an open cell", cell{x: 11, y: 9}, 2},
		} {
			for _, asker := range []EntityID{1, 3} {
				w := mustWorld(t, 1, Bounds{Width: 32, Height: 32}, []Entity{
					{ID: asker, Owner: SelfSlot, X: 10, Y: 10, HP: 100, MaxHP: 100, Speed: 1000, Facing: 64, DesiredFacing: 64, TokenSize: 1, RotationSpeed: 100},
					{ID: 2, Owner: SelfSlot, X: 11, Y: 10, HP: 100, MaxHP: 100, Speed: 1000, TokenSize: 1, RotationSpeed: 100},
					{ID: 4, Owner: SelfSlot, X: 11, Y: 11, HP: 100, MaxHP: 100, Speed: 1000, TokenSize: 1, RotationSpeed: 100},
				})
				if second {
					asSecondGame(t, w)
				}
				i, j := indexOfEntity(w.entities, asker), indexOfEntity(w.entities, 2)
				a, b := &w.entities[i], &w.entities[j]
				a.HasTarget, a.TargetX, a.TargetY = true, 15, 10
				b.HasTarget, b.TargetX, b.TargetY = true, tc.goal.x, tc.goal.y
				if got := w.blockedVerdict(nil, i, cell{x: 11, y: 10}); got != tc.want {
					t.Errorf("asker %d before a walk to %s: verdict %d, want %d", asker, tc.name, got, tc.want)
				}
			}
		}
	})
}

func TestBareOriginalMoverImportHydratesWalkRefreshCounters(t *testing.T) {
	t.Run("claimed step refresh boundary", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			age          uint8
			wantSearches uint8
		}{
			{name: "kept at threshold", age: 31, wantSearches: 5},
			{name: "refreshed past threshold", age: 32, wantSearches: 6},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w, m, cs, bs := savedMotionFixture(t, 128, 128, 0, 0, 0, 0, 0)
				m.DynamicRoute = []uint16{uint16(16)<<8 | 16, uint16(16)<<8 | 17}
				m.StaticRoute = nil
				m.Mover[0x09], m.Mover[0x78] = 5, tc.age
				m.Mover[0], m.Mover[1], m.Mover[10] = 64, 96, 100
				importSavedMotion(t, w, m, cs, bs)
				w.savedOrder(7).Raw[9] = 0
				Step(w, nil)
				got := w.entities[0].Walk
				if !got.Listed || got.Age != tc.age || got.Searches != 5 || got.NextX != 16 || got.NextY != 16 {
					t.Fatalf("hydrated walk = %+v, want listed (16,16) age %d searches 5", got, tc.age)
				}
				Step(w, nil)
				if after := w.entities[0].Walk; after.Searches != tc.wantSearches {
					t.Fatalf("after one pass searches = %d, want %d (walk=%+v)", after.Searches, tc.wantSearches, after)
				}
			})
		}
	})

	t.Run("static refresh boundary", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			searches     uint8
			wantSearches uint8
		}{
			{name: "one pass before static refresh", searches: 16, wantSearches: 17},
			{name: "past static refresh", searches: 17, wantSearches: 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w, m, cs, bs := savedMotionFixture(t, 128, 128, 0, 0, 0, 0, 0)
				m.StaticRoute = []uint16{uint16(16)<<8 | 16, uint16(16)<<8 | 17, uint16(16)<<8 | 18}
				m.DynamicRoute = nil
				m.Mover[0x09], m.Mover[0x78] = tc.searches, 4
				m.Mover[0], m.Mover[1] = 64, 64
				importSavedMotion(t, w, m, cs, bs)

				if got := w.entities[0].Walk; got.Listed || got.Age != 4 || got.Searches != tc.searches {
					t.Fatalf("hydrated static walk = %+v, want unlisted age 4 searches %d", got, tc.searches)
				}
				Step(w, nil)
				if after := w.entities[0].Walk; after.Searches != tc.wantSearches {
					t.Fatalf("after one pass searches = %d, want %d (walk=%+v)", after.Searches, tc.wantSearches, after)
				}
			})
		}
	})

	// A second-game walker loaded mid-step finishes the saved step with no
	// walk call and no route request, and requests its first route after the
	// step ends (R2-ENGINE-3279).
	t.Run("second game finishes the saved step before its first route request", func(t *testing.T) {
		w, m, cs, bs := savedMotionFixture(t, 224, 128, 32, 0, 2, 3, 8)
		w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		m.StaticRoute = []uint16{0x1010, 0x1011, 0x1012, 0x1013}
		m.DynamicRoute = []uint16{0x1010, 0x1011, 0x1012}
		m.Mover[0x09], m.Mover[0x78] = 2, 4
		importSavedMotion(t, w, m, cs, bs)
		stepEnd, request := -1, -1
		for k := 0; k < 12 && request < 0; k++ {
			got, _, _, _ := w.SavedActorMotions()
			if stepEnd < 0 && got[0].Position.FineX == 128 && !w.ActorMotionActive(7) {
				stepEnd = k
			}
			// The arrival hands over the saved route with its saved counts; a
			// near search lists a step or raises the count.
			if e := w.entities[0]; e.Walk.Listed || e.Walk.Searches > 2 {
				request = k
			}
			Step(w, nil)
		}
		if stepEnd < 0 || request < 0 || request <= stepEnd {
			t.Fatalf("saved step ended at tick %d, first route request at tick %d, want the step first", stepEnd, request)
		}
	})

	// A second-game mover keeps its saved counts and refreshes on the first
	// walk call only past the thresholds (R2-ENGINE-2880).
	t.Run("second game keeps the saved counts", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			searches     uint8
			wantSearches uint8
		}{
			{name: "one pass before static refresh", searches: 16, wantSearches: 17},
			{name: "past static refresh", searches: 17, wantSearches: 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w, m, cs, bs := savedMotionFixture(t, 128, 128, 0, 0, 0, 0, 0)
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
				m.StaticRoute = []uint16{uint16(16)<<8 | 16, uint16(16)<<8 | 17, uint16(16)<<8 | 18}
				m.DynamicRoute = nil
				m.Mover[0x09], m.Mover[0x78] = tc.searches, 4
				m.Mover[0], m.Mover[1] = 64, 64
				importSavedMotion(t, w, m, cs, bs)
				if got := w.entities[0].Walk; got.Listed || got.Age != 4 || got.Searches != tc.searches {
					t.Fatalf("second game hydrated walk = %+v, want unlisted age 4 searches %d", got, tc.searches)
				}
				Step(w, nil)
				if after := w.entities[0].Walk; after.Searches != tc.wantSearches {
					t.Fatalf("after one pass searches = %d, want %d (walk=%+v)", after.Searches, tc.wantSearches, after)
				}
			})
		}
	})
}

func plainMotion(id EntityID, x, y int32, face, desired byte, claim uint16, list ...uint16) (SavedActorMotion, SavedActorCell) {
	at := uint16(x) | uint16(y)<<8
	m := SavedActorMotion{Entity: id, Position: SavedActorPosition{Cell: at, PackedCell: at, FineX: 128, FineY: 128, TerrainKey: 1}, DynamicRoute: list}
	m.Mover[0], m.Mover[1], m.Mover[10] = face, desired, 100
	putWalkRefresh(&m.Mover, 2, 1)
	binary.LittleEndian.PutUint16(m.Mover[0x70:], at)
	binary.LittleEndian.PutUint16(m.Mover[0x80:], claim)
	c := SavedActorCell{Cell: at, Ground: SavedActorSlot{Key: uint32(id), Entity: id, Bound: true}}
	binary.LittleEndian.PutUint32(c.Payload[4:], uint32(id))
	return m, c
}

func TestLoadedWalkersWithOneHeadCellDoNotStall(t *testing.T) {
	const head = uint16(11) | uint16(11)<<8
	for _, tc := range []struct {
		name    string
		desired byte
		claim   uint16
	}{
		{"no claim", 64, 0},
		{"both claim and turn", 96, head},
	} {
		w := mustWorld(t, 1, Bounds{32, 32}, []Entity{
			{ID: 1, Owner: 1, X: 10, Y: 10, HP: 100, MaxHP: 100, Speed: 1000, Facing: 64, DesiredFacing: 64},
			{ID: 2, Owner: 1, X: 10, Y: 12, HP: 100, MaxHP: 100, Speed: 1000, Facing: 64, DesiredFacing: 64},
		})
		a, ac := plainMotion(1, 10, 10, 64, tc.desired, tc.claim, head, head+1, head+2)
		b, bc := plainMotion(2, 10, 12, 64, tc.desired, tc.claim, head, head+1, head+2)
		var orders []SavedActorOrder
		g := SavedGroup{ID: 1, Selector: 1, Members: []SavedGroupMember{{Archive: 1, Entity: 1, Bound: true}, {Archive: 2, Entity: 2, Bound: true}}}
		for _, id := range []EntityID{1, 2} {
			o := SavedActorOrder{Entity: id, State: 1}
			o.Raw[8], o.Raw[10], o.Raw[11] = 1, 13, 11
			orders = append(orders, o)
		}
		if err := w.ImportSavedGroups([]SavedGroup{g}, orders); err != nil {
			t.Fatal(err)
		}
		if err := w.ImportOriginalActorMotions([]SavedActorMotion{a, b}, []SavedActorCell{ac, bc}, nil); err != nil {
			t.Fatal(err)
		}
		for range 6 {
			Step(w, nil)
			p, q := w.claimOf(0), w.claimOf(1)
			pa, pheld := p.first()
			qa, qheld := q.first()
			if pheld && qheld && pa == qa {
				t.Fatalf("%s: both hold the claim %+v", tc.name, p)
			}
		}
		for i, y := range []int32{10, 12} {
			if e := w.entities[i]; e.X == 10 && e.Y == y && e.Transit == 0 {
				t.Errorf("%s: walker %d stalls, walk %+v", tc.name, e.ID, e.Walk)
			}
		}
	}
}

func TestPlainLoadOfAWalkKeepsItsRefreshCounts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rate   int32
		target int32
		cuts   []int
	}{
		{"crossing past its boundary and centred", 100, 28, []int{37, 38, 39, 42, 43, 44}},
		{"turning on a claimed step", 10, 4, []int{1, 2, 3}},
	} {
		for _, cut := range tc.cuts {
			ent := Entity{ID: 7, Owner: SelfSlot, X: 14, Y: 5, HP: 100, MaxHP: 100, Speed: 1000, Facing: 64, DesiredFacing: 64, RotationSpeed: tc.rate}
			if tc.target == 28 {
				ent.X = 4
			}
			w := mustWorld(t, 1, Bounds{32, 32}, []Entity{ent})
			w.ConstructMissionMovers(nil)
			Step(w, []Command{MoveTo(7, CellPoint{X: tc.target, Y: 5})})
			for range cut {
				Step(w, nil)
			}
			e := w.entities[0]
			if tc.target == 4 && !(e.Turning() && e.Walk.Listed) {
				t.Fatalf("%s cut %d: not turning on a listed step: %+v", tc.name, cut, e.Walk)
			}
			m, err := w.ProjectMotion(e, SavedActorMotion{Entity: 7}, true)
			if err != nil {
				t.Fatal(err)
			}
			cold := ent
			cold.X, cold.Y = int32(m.Position.Cell&255), int32(m.Position.Cell>>8)
			b := mustWorld(t, 1, Bounds{32, 32}, []Entity{cold})
			o := SavedActorOrder{Entity: 7, State: 1}
			o.Raw[8], o.Raw[10], o.Raw[11] = 1, byte(tc.target), 5
			if e.Transit > 0 {
				o.Raw[9] = 3
			}
			g := SavedGroup{ID: 1, Selector: 1, Members: []SavedGroupMember{{Archive: 1, Entity: 7, Bound: true}}}
			g.AI[0x45] = 1
			if err := b.ImportSavedGroups([]SavedGroup{g}, []SavedActorOrder{o}); err != nil {
				t.Fatal(err)
			}
			var cells []SavedActorCell
			var blocks []SavedActorBlock
			for x := uint16(0); x < 32; x++ {
				c := SavedActorCell{Cell: 5<<8 | x}
				if c.Cell == m.Position.Cell {
					c.Ground = SavedActorSlot{Key: 1, Entity: 7, Bound: true}
					binary.LittleEndian.PutUint32(c.Payload[4:], 1)
				}
				cells, blocks = append(cells, c), append(blocks, SavedActorBlock{Cell: c.Cell})
			}
			b.tick = w.tick
			if err := b.ImportOriginalActorMotions([]SavedActorMotion{m}, cells, blocks); err != nil {
				t.Fatal(err)
			}
			for n := range 40 {
				Step(w, nil)
				Step(b, nil)
				p, q := w.entities[0], b.entities[0]
				if b.motionActive(7) {
					continue
				}
				if p.X != q.X || p.Transit != q.Transit || p.Walk.Searches != q.Walk.Searches || p.Walk.Listed != q.Walk.Listed {
					t.Errorf("%s cut %d tick %d: live x %d transit %d %+v, loaded x %d transit %d %+v", tc.name, cut, n, p.X, p.Transit, p.Walk, q.X, q.Transit, q.Walk)
					break
				}
			}
		}
	}
}
