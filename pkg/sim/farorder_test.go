package sim

import "testing"

func TestAnOrderFarOffTheMapEnds(t *testing.T) {
	for _, c := range [][2]CellPoint{
		{{X: 2, Y: -2147483648}, {X: 2, Y: -40}},
		{{X: 2147483647, Y: 3}, {X: 40, Y: 3}},
	} {
		var end [2]CellPoint
		for i, at := range c {
			w := mustWorld(t, 1, Bounds{Width: 8, Height: 8}, []Entity{{ID: 1, X: 3, Y: 5}})
			Step(w, []Command{MoveTo(1, at)})
			for range 100 {
				Step(w, nil)
			}
			e := w.Entities()[0]
			end[i] = CellPoint{X: e.X, Y: e.Y}
		}
		if end[0] != end[1] {
			t.Errorf("ordered %+v ended %+v, ordered %+v ended %+v", c[0], end[0], c[1], end[1])
		}
	}
}

func TestAUnitFarOffTheMapSettlesNearItself(t *testing.T) {
	w := mustWorld(t, 1, Bounds{Width: 8, Height: 8}, nil)
	var s routeScratch
	s.plane = make([]uint64, 64)
	start := cell{x: 16711700, y: 5}
	for _, c := range []struct {
		target cell
		ok     bool
	}{{cell{x: 16711697, y: 5}, true}, {cell{x: 16711680, y: 20}, false}} {
		if got, ok := w.settleFor(&s, 0, settleOrdered, start, c.target); ok != c.ok || ok && got != start {
			t.Errorf("ordered to %+v it settles on %+v, %v", c.target, got, ok)
		}
	}
}
