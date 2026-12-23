package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/base"
)

// On an installed mission of either game Ctrl+4 binds the party, a SAVE with
// nothing selected and a cold LOAD keep the group, and the key 4 selects it.
func TestReleaseBoundGroupAnswersItsDigitAfterLoad(t *testing.T) {
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	app := f.App("bound-group")
	app.Layout(1024, 768)
	// The second game saves a mission of its campaign only.
	if f.Archives.Game() == base.GameROM2 {
		enterSecondCampaignMission(t, app)
	} else if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 16 && app.HeadlessNoticeOpen(); i++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	if got := liveGroups(t, f); !reflect.DeepEqual(got, savedGroups{}) {
		t.Fatalf("a new mission has groups %v", got)
	}
	for _, key := range []string{"select-all", "ctrl-4"} {
		if err := app.HeadlessKey(key); err != nil {
			t.Fatal(err)
		}
	}
	want := app.HeadlessSelection()
	if got := liveGroups(t, f)[4]; len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("Ctrl+4 bound %v, want the selection %v", got, want)
	}
	s, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	s.ApplicationState.View.Selection = nil
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	cold := releaseFront(t)
	cold.SetDeterministicFrames(true)
	open, town, err := cold.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatalf("LOAD: town %v, %v", town, err)
	}
	loaded := cold.App("bound-group-load")
	loaded.Layout(1024, 768)
	if err := loaded.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if got := loaded.HeadlessSelection(); len(got) != 0 {
		t.Fatalf("the file selects %v, want none", got)
	}
	if err := loaded.HeadlessKey("4"); err != nil {
		t.Fatal(err)
	}
	if got := loaded.HeadlessSelection(); !slices.Equal(got, want) {
		t.Fatalf("the key 4 selects %v after LOAD, want %v", got, want)
	}
}
