package sim

import "testing"

// A wide entry stops after the first held cell, in both games (AI-887,
// R2-ENGINE-3013).
func TestWideEntryStopsAtTheFirstHeldCell(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		want   []uint8
	}{
		{"second game", true, []uint8{1, 2}},
		{"first game", false, []uint8{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := SpellRule{ID: 13, School: 3, DamageMin: 20, DamageMax: 20, Damaging: true, TargetsUnit: true}
			mover := Entity{ID: 7, X: 2, Y: 3, HP: 1000, MaxHP: 1000, Domain: DomainGround, TokenSize: 2}
			blocker := Entity{ID: 8, X: 4, Y: 3, HP: 100, MaxHP: 100, Domain: DomainGround}
			var script *Script
			if tc.second {
				script = secondGameScript(t, nil, nil, nil)
			}
			w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{},
				[]Entity{mover, blocker}, script, Relations{}, nil, nil, []SpellRule{rule})
			if err != nil {
				t.Fatal(err)
			}
			if playsSecondGame(w) != tc.second {
				t.Fatalf("fixture: second game %v, want %v", playsSecondGame(w), tc.second)
			}
			if err := w.DeclareCellTails([]CellTail{
				{X: 3, Y: 3, Bytes: [6]byte{13, 1}},
				{X: 4, Y: 3, Bytes: [6]byte{13, 2}},
				{X: 3, Y: 4, Bytes: [6]byte{13, 3}},
			}); err != nil {
				t.Fatal(err)
			}
			w.requestFootprintCasts(0, 3, 3)
			var got []uint8
			for _, c := range w.casts {
				got = append(got, uint8(c.Power))
			}
			if len(got) != len(tc.want) {
				t.Fatalf("cells fired %v, want %v", got, tc.want)
			}
			for k := range got {
				if got[k] != tc.want[k] {
					t.Fatalf("cells fired %v, want %v", got, tc.want)
				}
			}
		})
	}
}
