package game

import (
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// A town SAVE with a hired creature whose damage passes its record is SAVX,
// and the hire keeps the whole pair over a LOAD under the same rows.
func TestReleaseTownSaveWithAWideHiredCreatureIsSAVX(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	widen := func(f *FrontEnd) {
		for i := 1; i < f.Table.Units.Len(); i++ {
			if f.Table.Units.EntryName(i) == "Catapult" {
				p := f.Table.Units.EntryParams(i)
				p[11], p[12] = 1000, 3000
			}
		}
	}
	pair := func(f *FrontEnd) (int32, int32) {
		for _, m := range f.Carried {
			if m.UnitMember() && m.MercenaryType == 1 {
				hire, err := mapload.SiegeHireActor(m, f.Table, 0)
				if err != nil {
					t.Fatal(err)
				}
				return hire.Basis.DamageBase, hire.Basis.DamageSpread
			}
		}
		t.Fatal("no hired catapult")
		return 0, 0
	}
	f := hireSiegeSquads(t, "Wide Siege")
	widen(f)
	base, spread := pair(f)
	if base < 256 || spread < 256 {
		t.Fatalf("widened catapult pair %d+%d", base, spread)
	}
	raw := currentTownSave(t, f)
	if ext := saveExtOf(raw); ext != ".savx" {
		t.Fatalf("town save with a wide hired creature is %s, want .savx", ext)
	}
	cold := releaseFront(t)
	widen(cold)
	store := SaveStore{Dir: t.TempDir()}
	if _, err := store.WriteOriginal("", raw); err != nil {
		t.Fatal(err)
	}
	app := cold.App("wide siege LOAD")
	cold.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	if err := headlessOpenLoad(app); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessActivate("@first"); err != nil || app.Screen() != ui.ScreenTown {
		t.Fatal("town LOAD through the main menu", err, app.Screen())
	}
	if gotBase, gotSpread := pair(cold); gotBase != base || gotSpread != spread {
		t.Fatalf("after LOAD the pair is %d+%d, want %d+%d", gotBase, gotSpread, base, spread)
	}
	if ext := saveExtOf(currentTownSave(t, cold)); ext != ".savx" {
		t.Fatalf("the loaded town saves %s, want .savx", ext)
	}
}
