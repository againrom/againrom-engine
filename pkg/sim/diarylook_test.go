package sim

import (
	"slices"
	"testing"
)

// Two Units rows of one look are counted apart, a row without a number of its
// own under the look's first, and every body of the look reads the sum; a
// decode keeps the counts where they stand.
func TestDiaryCountsEachRowAndTheCardReadsTheLook(t *testing.T) {
	units := map[uint16]DiaryUnit{2: {Row: 70, Face: 2}, 3: {Row: 72, Face: 2}, 4: {Row: 68, Face: 2}, 5: {Row: 72, Face: 2}, 6: {Row: 80, Face: 2}}
	w := diaryWorld(t, units, diaryHero(1), diaryBody(2, 66, 1), diaryBody(3, 66, 1), diaryBody(4, 66, 1), diaryBody(5, 66, 1), diaryBody(6, 66, 1))
	w.SetDiaryFold(map[uint16]uint16{70: 68, 72: 68}, map[uint16]uint16{70: 68})
	for id := EntityID(2); id <= 5; id++ {
		diaryKill(w, id)
		w.entities[indexOfEntity(w.entities, id)].Decay = DecayFallen
	}
	want := []SavedDiaryEntry{{Index: 68, Count: 2, Remaining: 1022}, {Index: 72, Count: 2, Remaining: 1022}}
	if d, ok := w.playerDiary(); !ok || !slices.Equal(d.Entries, want) {
		t.Fatalf("Player diary after four kills = %+v, want %+v", d, want)
	}
	data, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	cold.CopyDiaryUnits(w)
	if err := cold.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if d, ok := cold.playerDiary(); !ok || !slices.Equal(d.Entries, want) {
		t.Fatalf("decoded Diary = %+v, want %+v", d, want)
	}
	for id := EntityID(2); id <= 6; id++ {
		level := 2
		if id == 6 {
			level = 0
		}
		if l := cold.knowledgeLevelOf(id); l != level {
			t.Fatalf("entity %d level %d, want %d", id, l, level)
		}
	}
}
