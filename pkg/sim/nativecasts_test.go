package sim

import "testing"

// A native stride's crossing requests the entered footprint's trigger casts
// inside the occupation, in cell order: a taken slot ends the occupation after
// its own cast, so the later cells of the footprint request none.
func TestNativeStrideCastsFollowTheSlotBranches(t *testing.T) {
	w, err := NewSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, nil,
		[]Entity{{ID: 7, X: 1, Y: 1, HP: 1000, MaxHP: 1000, Domain: DomainGround, TokenSize: 2, Speed: 16}}, nil,
		[]SpellRule{{ID: 13, School: 3, DamageMin: 20, DamageMax: 20, Damaging: true, TargetsUnit: true}})
	if err != nil {
		t.Fatal(err)
	}
	var tails []CellTail
	for _, c := range [][2]int32{{2, 1}, {3, 1}, {2, 2}, {3, 2}} {
		tails = append(tails, CellTail{X: c[0], Y: c[1], Bytes: [6]byte{13, byte(c[0]), 9, 10, 11, 12}})
	}
	if err := w.DeclareCellTails(tails); err != nil {
		t.Fatal(err)
	}
	Step(w, []Command{MoveTo(7, CellPoint{X: 2, Y: 1})})
	s := w.Entities()[0].Stride
	if !s.Present {
		t.Fatal("no native stride")
	}
	// Another actor's slot on the second cell of the entered footprint.
	w.cellRecords = []SavedActorCell{{Cell: cellKey(3, 1), Ground: SavedActorSlot{Key: 0x1234}}}
	for i := 0; i < 40 && len(w.casts) == 0; i++ {
		Step(w, nil)
	}
	if len(w.casts) != 2 || w.casts[0].Power != 2 || w.casts[1].Power != 3 {
		t.Fatalf("casts = %+v, want the first two cells in order", w.casts)
	}
}
