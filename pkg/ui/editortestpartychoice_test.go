package ui

import (
	"image"
	"testing"
	"time"
)

// A choice row is a select: a press opens the card's values with the one
// held marked, a click on a value sets it and closes, Escape closes it
// unchanged; an old profile's tick reads as the row's last value.
func TestPartyChoiceRowIsASelectAndReadsOldTick(t *testing.T) {
	card := TestPlayCard{Hero: true, Offered: [TestPlayMostRows]bool{true}, Picks: [TestPlayMostRows]uint8{1<<2 | 1<<3 | 1<<5}}
	look := image.NewRGBA(image.Rect(0, 0, 4, 4))
	card.Looks[3] = look
	p := &partyEdits{mapPanelEdits: mapPanelEdits{facts: playable()}, cards: []TestPlayCard{card}, rows: []TestPlayRow{gearRow()}}
	e := partyEditor(t, p, "en")
	e.Layout(1920, 1080)
	if err := e.Key("testplay"); err != nil {
		t.Fatal(err)
	}
	row := gearRow()
	if m := testPartyMemberOf(map[string]int{"best": testPartyTicked}, []TestPlayRow{row}); m.Rows[0] != 5 {
		t.Fatalf("an old tick reads as %d, want best", m.Rows[0])
	}
	partyClick(t, e, 1, 0)
	d, ok := e.promptDropdown()
	if !ok || !d.Open || d.List.Len() != 4 || d.List.Selection() != 0 {
		t.Fatalf("the press opened %+v", d)
	}
	for _, want := range []string{"Off", "starting", "monastery", "best"} {
		found := false
		for _, r := range d.List.Rows() {
			found = found || r.Text == want
		}
		if !found {
			t.Fatalf("the select lacks %q: %+v", want, d.List.Rows())
		}
	}
	pick := func(d dropdown, row int) image.Point {
		f := d.listFrame(e.bodyFont())
		for y := f.Min.Y; y < f.Max.Y; y++ {
			p := image.Pt((f.Min.X+f.Max.X)/2, y)
			if part, n := d.hit(e.bodyFont(), p); part == dropdownRow && n == row {
				return p
			}
		}
		t.Fatalf("row %d is not on the list", row)
		return image.Point{}
	}
	if err := e.Key("escape"); err != nil || e.prompt.party.gear != nil || e.TestPartyChoice()[0].Rows[0] != 0 || !e.TestPartyOpen() {
		t.Fatalf("Escape left the select open or changed it: %v", err)
	}
	partyClick(t, e, 1, 0)
	d, _ = e.promptDropdown()
	editorClickAt(e, pick(d, 2), time.Now())
	if e.prompt.party.gear != nil || e.TestPartyChoice()[0].Rows[0] != 3 {
		t.Fatalf("a click on monastery gave %+v", e.TestPartyChoice())
	}
	s, _ := e.promptSpec()
	if c := s.Grid.Cells[len(s.Grid.Cells)-1]; c.Label != "monastery v" || !c.Ticked || s.Grid.Cells[0].Icon != look {
		t.Fatalf("the cell shows %+v", c)
	}
	if m := (TestPlayMember{Rows: [TestPlayMostRows]uint8{4}}).offered(TestPlayCard{Offered: [TestPlayMostRows]bool{true}, Picks: [TestPlayMostRows]uint8{1<<2 | 1<<3 | 1<<5}}); m.Rows[0] != 0 {
		t.Fatalf("a value the card does not take stays: %d", m.Rows[0])
	}
}

func gearRow() TestPlayRow {
	return TestPlayRow{Label: "gear", Profile: "best", Values: []string{"own", "starting", "monastery", "prisoner", "best"}}
}
