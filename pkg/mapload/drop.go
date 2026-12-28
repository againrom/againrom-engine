package mapload

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// Cell is a whole-tile position: a column and a row of a map's grid.
//
// It is a type of this package rather than a pair of ints because a drop cell,
// a party member's cell and the report that carries both are one thing said
// three times otherwise, and the two coordinates are the one pair a caller must
// not get the wrong way round.
type Cell struct {
	X, Y int32
}

func ScriptDropCell(n alm.ScriptNode) Cell {
	return Cell{X: int32(byte(n.Value[0])), Y: int32(byte(n.Value[1]))}
}

func (c Cell) packed() uint16     { return uint16(c.X) | uint16(c.Y)<<8 }
func (c Cell) UsesFallback() bool { return c.X == 0 || c.Y == 0 }

// DropCells is every cell the map's script authorises as a start position, in
// node order.
//
// A cell is the LOW BYTE of each of the node's first two stored values — the
// original packs them into one word as `(y << 8) | x` and unpacks them again, so
// the byte is the whole of the coordinate and a value above 255 loses its high
// half rather than reaching the grid.
//
// The nodes come through the format's one walk of the type-7 framing, which
// REQUIRES THE FRAMING TO TILE THE PAYLOAD EXACTLY; a payload it refuses
// answers no cell at all. That the payload is three counted arrays is a
// reading taken from a corpus rather than from a consuming instruction, and
// the exact tiling is what makes it falsifiable per file at load. A map it
// does not fit contributes nothing, rather than a cell read at an offset a
// walk drifted to.
//
// A map with no trigger record, one with a truncated payload, and one whose count
// words overrun it are the same answer by the same path: no cells. The caller
// tells "the script authorises none" from "there is no script" by asking the map,
// not by asking here.
//
// A nil map is no cells, for the reason every derivation in this package is
// total: the signature has no error a caller could act on.
func DropCells(m *alm.Map) []Cell {
	var out []Cell
	walkDrops(m, func(_ int, d Cell) { out = append(out, d) })
	return out
}

func walkDrops(m *alm.Map, visit func(int, Cell)) {
	if m == nil {
		return
	}
	sc, err := m.Triggers.Decode(alm.ScriptLabelText)
	if err != nil {
		return
	}
	for i, n := range sc.Actions {
		if n.Opcode == ScriptDropOpcode {
			visit(i, ScriptDropCell(n))
		}
	}
}

type DropIssue struct {
	Cell
	Action  int
	Outside bool
}

type DropReport struct {
	Count, Fallbacks int
	Low, High        int32
	Lost, Total      int
	Issues           []DropIssue
}

// CheckDrops tests the authored starts and the fallback square on the same ground plane.
// A zero coordinate sends only that pick to the square (MISSION-DROP-002, DIV-3212).
func CheckDrops(m *alm.Map, t *Table) DropReport {
	var report DropReport
	if m == nil {
		return report
	}
	plane := PassabilityWith(m, t)
	bad := func(d Cell) (outside, blocked bool) {
		x, y := int(d.X), int(d.Y)
		if x < 0 || y < 0 || x >= m.Width || y >= m.Height {
			return true, false
		}
		return false, len(plane) == m.Width*m.Height && sim.DomainGround.BlockedBy(plane[y*m.Width+x])
	}
	walkDrops(m, func(i int, d Cell) {
		report.Count++
		if d.UsesFallback() {
			report.Fallbacks++
		}
		if outside, blocked := bad(d); outside || blocked {
			report.Issues = append(report.Issues, DropIssue{Cell: d, Action: i, Outside: outside})
		}
	})
	if report.Count == 0 || report.Fallbacks > 0 {
		report.Low, report.High = FallbackDropRange()
		for y := report.Low; y <= report.High; y++ {
			for x := report.Low; x <= report.High; x++ {
				report.Total++
				if outside, blocked := bad(Cell{X: x, Y: y}); outside || blocked {
					report.Lost++
				}
			}
		}
	}
	return report
}
