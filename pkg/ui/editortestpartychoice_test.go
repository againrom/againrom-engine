package ui

import "testing"

// A choice row cycles through the values its card takes and then to none; an
// old profile's tick reads as the row's last value, and the cell names the
// value held.
func TestPartyChoiceRowCyclesAndReadsOldTick(t *testing.T) {
	row := TestPlayRow{Label: "gear", Profile: "best", Values: []string{"own", "starting", "monastery", "prisoner", "best"}}
	picks := uint8(1<<2 | 1<<3 | 1<<5)
	var seen []uint8
	for v := uint8(0); ; {
		v = testPartyNext(v, row, picks)
		seen = append(seen, v)
		if v == 0 || len(seen) > 6 {
			break
		}
	}
	if len(seen) != 4 || seen[0] != 2 || seen[1] != 3 || seen[2] != 5 || seen[3] != 0 {
		t.Fatalf("the values after none run %v", seen)
	}
	if m := testPartyMemberOf(map[string]int{"best": testPartyTicked}, []TestPlayRow{row}); m.Rows[0] != 5 {
		t.Fatalf("an old tick reads as %d, want best", m.Rows[0])
	}
	card := TestPlayCard{Offered: [TestPlayMostRows]bool{true}, Picks: [TestPlayMostRows]uint8{picks}}
	cell := testPartyCell(1, []TestPlayRow{row}, card, "x", TestPlayMember{Rows: [TestPlayMostRows]uint8{3}}, true, func(s string) string { return s })
	if !cell.Ticked || cell.Label != "monastery" {
		t.Fatalf("the cell shows %+v", cell)
	}
	if m := (TestPlayMember{Rows: [TestPlayMostRows]uint8{4}}).offered(card); m.Rows[0] != 0 {
		t.Fatalf("a value the card does not take stays: %d", m.Rows[0])
	}
}
