package sim

import "testing"

// Second-game area rows and their arms (R2-ENGINE-3950, R2-ENGINE-3951).

var (
	sacPoison   = SpellRule{ID: 6, Arm: 8, Area: true, Distribution: distributionDiamond, Radius: 1, AreaDuration: 40}
	sacDarkness = SpellRule{ID: 14, Arm: 17, Area: true, Distribution: distributionDiamond, Radius: 1, AreaDuration: 40}
	sacWall     = SpellRule{ID: 17, Arm: 19, Area: true, Distribution: distributionWall, Radius: 1, AreaDuration: 40}
)

const sacBase = 8

func sacWorld(t *testing.T, ents []Entity) *World {
	t.Helper()
	b := Bounds{Width: 24, Height: 20}
	cost := make([]byte, int(b.Width)*int(b.Height))
	for i := range cost {
		cost[i] = sacBase
	}
	w, err := NewStockedSpelledWorld(1, b, ModeCanonical, Terrain{Cost: cost}, ents,
		secondGameScript(t, nil, nil, nil), engRel(t), nil, nil, []SpellRule{sacPoison, sacDarkness, sacWall})
	if err != nil {
		t.Fatalf("NewStockedSpelledWorld: %v", err)
	}
	wakeGroups(w)
	if !playsSecondGame(w) {
		t.Fatal("fixture: the world does not play the second game")
	}
	return w
}

func sacWalker(x, y int32) Entity {
	e := engFighterOne(1, SelfSlot, x, y)
	e.Speed, e.HP, e.MaxHP = 16, 1000, 1000
	return e
}

func sacLand(t *testing.T, w *World, rule SpellRule, x, y int32) []uint16 {
	t.Helper()
	before := len(w.effects)
	if !w.landArea(rule, 0, 0, false, x-3, y, x, y, nil) || len(w.effects) != before+1 {
		t.Fatalf("row %d did not land at (%d,%d)", rule.ID, x, y)
	}
	return w.effects[len(w.effects)-1].Cells
}

// sacWalk orders the walker to (tx, ty) and returns every cell it stood in.
func sacWalk(t *testing.T, w *World, tx, ty int32) map[uint16]bool {
	t.Helper()
	seen := map[uint16]bool{}
	cmds := []Command{acMove(1, tx, ty)}
	for tick := 0; tick < 400; tick++ {
		Step(w, cmds)
		cmds = nil
		e := w.entities[indexOfEntity(w.entities, 1)]
		seen[cellKey(e.X, e.Y)] = true
		if e.X == tx && e.Y == ty {
			return seen
		}
	}
	e := w.entities[indexOfEntity(w.entities, 1)]
	t.Fatalf("the walker did not reach (%d,%d): at (%d,%d) transit %d", tx, ty, e.X, e.Y, e.TransitTotal)
	return nil
}

func TestASecondGameGroundRouteGoesRoundAPoisonCloudAndAWallOfEarthClosesItsCells(t *testing.T) {
	t.Parallel()
	walker := func() []Entity { return []Entity{sacWalker(4, 10)} }

	plain := sacWorld(t, walker())
	if !sacWalk(t, plain, 16, 10)[cellKey(10, 10)] {
		t.Fatal("control: without a cloud the walker does not cross (10,10)")
	}

	w := sacWorld(t, walker())
	cloud := sacLand(t, w, sacPoison, 10, 10)
	Step(w, nil)
	for _, k := range cloud {
		x, y := keyCell(k)
		if got := w.RouteCost(x, y); got != sacBase<<2 {
			t.Errorf("cloud cell (%d,%d) route cost %d, want %d", x, y, got, sacBase<<2)
		}
	}
	seen := sacWalk(t, w, 16, 10)
	for _, k := range cloud {
		if seen[k] {
			x, y := keyCell(k)
			t.Errorf("the walker stepped into cloud cell (%d,%d)", x, y)
		}
	}
	for tick := 0; tick < 2000 && len(w.effects) != 0; tick++ {
		Step(w, nil)
	}
	if len(w.effects) != 0 {
		t.Fatal("the cloud did not end")
	}
	for _, k := range cloud {
		x, y := keyCell(k)
		if got := w.RouteCost(x, y); got != sacBase {
			t.Errorf("after the cloud, cell (%d,%d) route cost %d, want %d", x, y, got, sacBase)
		}
	}

	w = sacWorld(t, nil)
	wall := sacLand(t, w, sacWall, 12, 6)
	Step(w, nil)
	for _, k := range wall {
		x, y := keyCell(k)
		i, _ := w.cellIndex(x, y)
		if !DomainGround.BlockedBy(w.grid[i]) || !DomainGhost.BlockedBy(w.grid[i]) || DomainAir.BlockedBy(w.grid[i]) {
			t.Errorf("wall cell (%d,%d) grid %#x: want closed to ground and ghost, open to air", x, y, w.grid[i])
		}
		if got := w.RouteCost(x, y); got != sacBase<<2 {
			t.Errorf("wall cell (%d,%d) route cost %d, want %d", x, y, got, sacBase<<2)
		}
	}

	w = sacWorld(t, walker())
	sacLand(t, w, sacPoison, 10, 10)
	Step(w, nil)
	if !sacWalk(t, w, 10, 10)[cellKey(10, 10)] {
		t.Error("the walker did not enter the cloud that holds its goal")
	}
}

func TestASecondGameStepSpeedUnderOneAndTwoAreas(t *testing.T) {
	t.Parallel()
	rate := func(rules ...SpellRule) int32 {
		w := sacWorld(t, []Entity{sacWalker(10, 10)})
		for _, r := range rules {
			sacLand(t, w, r, 10, 10)
		}
		Step(w, nil)
		v, _, adjacent, ok := w.StepRate(1, 11, 10)
		if !ok || !adjacent {
			t.Fatal("fixture: no step rate onto (11,10)")
		}
		return v
	}
	mult := sacWorld(t, nil).pathFinding().SpeedMultiplier
	plain := rate()
	if want := newGameProfile(ScriptROM2).rateOf(DomainGround, mult, 16, sacBase, sacBase, 0, 0); plain != want {
		t.Fatalf("plain ground rate %d, want %d", plain, want)
	}
	if got := rate(sacPoison); got != plain {
		t.Errorf("one area: rate %d, want the plain %d", got, plain)
	}
	two := uint8(sacBase<<4) >> 2
	want := newGameProfile(ScriptROM2).rateOf(DomainGround, mult, 16, two, two, 0, 0)
	if got := rate(sacPoison, sacDarkness); got != want || got >= plain {
		t.Errorf("two areas: rate %d, want %d (plain %d)", got, want, plain)
	}
}
