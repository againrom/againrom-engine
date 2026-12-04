package toolwalk

import (
	"strings"
	"testing"

	"againrom/pkg/ui"
)

type rowScreen struct {
	ui.TownScreen
	rows   []ui.TownRow
	chosen int
}

func (s *rowScreen) Rows() []ui.TownRow { return s.rows }

func (s *rowScreen) Choose(i int) ui.TownAction {
	s.chosen = i
	return ui.TownAction{}
}

// TestEnterRoomChoosesTheRowTheContainsWalkChose proves the one door walk
// opens the same row the tools' former substring walks opened, for every row
// list a square lists.
func TestEnterRoomChoosesTheRowTheContainsWalkChose(t *testing.T) {
	squares := [][]ui.TownRow{
		{{Text: "TAVERN", Choosable: true}, {Text: "SHOP", Choosable: true}, {Text: "SCHOOL", Choosable: true}, {Text: "GATES", Choosable: true}},
		{{Text: "TAVERN  (open)", Choosable: true}, {Text: "SHOP", Choosable: true}, {Text: "GATES"}},
		{{Text: "TAVERN", Choosable: true}, {Text: "GATES", Choosable: true}},
		{{Text: "TAVERN", Choosable: true}, {Text: "SHOPKEEPER", Choosable: true}, {Text: "SHOP", Choosable: true}},
	}
	for n, rows := range squares {
		for _, name := range []string{"SCHOOL", "TAVERN", "SHOP"} {
			want := -1
			for i, row := range rows {
				if row.Choosable && strings.Contains(strings.ToUpper(row.Text), name) {
					want = i
					break
				}
			}
			s := &rowScreen{rows: rows, chosen: -1}
			pressed, err := EnterRoom(s, name)
			if err != nil {
				t.Fatal(err)
			}
			if pressed != (want >= 0) || s.chosen != want {
				t.Errorf("square %d door %s: chose %d (pressed %v), the substring walk chose %d", n, name, s.chosen, pressed, want)
			}
		}
	}
}
