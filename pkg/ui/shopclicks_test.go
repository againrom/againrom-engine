package ui

import (
	"image"
	"reflect"
	"testing"
	"time"
)

// TestShopCellClicksActOnTheDoubleClickOrWithShift: in the shop one click on
// a pack or trade-table cell crosses nothing. A double click on one cell
// crosses once, a tremor in its second press included, and a click with Shift
// crosses with the whole stack. Two late clicks, the click after a Shift click
// and an item returned to its cell by one press cross nothing.
func TestShopCellClicksActOnTheDoubleClickOrWithShift(t *testing.T) {
	type tap struct {
		at      image.Point
		after   time.Duration
		shift   bool
		tremble image.Point
		away    bool
	}
	cells := []struct {
		kind ShopControlKind
		rect func(int) image.Rectangle
	}{{ShopControlPackCell, firstShopLayout.PackCellRect}, {ShopControlTableCell, ShopTableCellRect}}
	const soon, late = 100 * time.Millisecond, time.Second
	far := image.Pt(TapSlop, TapSlop)
	for _, cell := range cells {
		mid := cell.rect(1).Min.Add(image.Pt(20, 20))
		one := []ShopControl{{Kind: cell.kind, Index: 1}}
		whole := []ShopControl{{Kind: cell.kind, Index: 1, Shift: true}}
		for _, c := range []struct {
			name string
			taps []tap
			want []ShopControl
		}{
			{"one click", []tap{{at: mid}}, nil},
			{"one click that trembles", []tap{{at: mid, tremble: far}}, nil},
			{"double click", []tap{{at: mid}, {at: mid, after: soon}}, one},
			{"double click that trembles", []tap{{at: mid}, {at: mid, after: soon, tremble: far}}, one},
			{"returned drag then click", []tap{{at: mid, away: true}, {at: mid, after: soon}}, nil},
			{"third click", []tap{{at: mid}, {at: mid, after: soon}, {at: mid, after: soon}}, one},
			{"two late clicks", []tap{{at: mid}, {at: mid, after: late}}, nil},
			{"Shift click", []tap{{at: mid, shift: true}}, whole},
			{"click after a Shift click", []tap{{at: mid, shift: true}, {at: mid, after: soon}}, whole},
		} {
			a, town := shopDragTestApp(t)
			now := time.Unix(1_700_000_000, 0)
			for _, p := range c.taps {
				now = now.Add(p.after)
				a.step(appInput{CursorX: p.at.X, CursorY: p.at.Y, PrimaryPressed: true, ShiftHeld: p.shift}, now)
				if p.away {
					a.step(appInput{CursorX: p.at.X + 100, CursorY: p.at.Y}, now)
				}
				up := p.at.Add(p.tremble)
				a.step(appInput{CursorX: up.X, CursorY: up.Y, PrimaryReleased: true, ShiftHeld: p.shift}, now)
			}
			if !reflect.DeepEqual(town.controls, c.want) || len(town.dragged) != 0 {
				t.Errorf("control kind %d, %s: clicked %+v, dragged %+v; want %+v", cell.kind, c.name, town.controls, town.dragged, c.want)
			}
		}
	}
}
