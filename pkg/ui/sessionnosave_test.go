package ui

import "testing"

func TestSessionMapHasNoSaveAndNoLoad(t *testing.T) {
	h := newHaltFix(t, haltOpts{})
	ctx := GameMenuContext{Campaign: true, Exit: GameMenuExitLeavesMap}
	h.a.flow.viewer.SetGameMenuContext(func() GameMenuContext { return ctx })
	h.a.flow.menuContext = ctx
	h.a.flow.menuCanLoad = true
	for _, row := range h.a.flow.menuRows() {
		if row.Action == gameMenuSave || row.Action == gameMenuLoad {
			t.Fatalf("session menu lists %q", row.Label)
		}
	}
	spy := &spySaveSeams{entries: []SaveEntry{{Name: "generated.sav"}}}
	spy.install(h.a)
	h.frame(appInput{SaveGame: true})
	h.frame(appInput{QuickSave: true})
	if len(spy.saved) != 0 {
		t.Fatalf("session map saved: %v", spy.saved)
	}
	at := h.a.flow.screen
	h.frame(appInput{LoadGame: true})
	h.frame(appInput{QuickLoad: true})
	if len(spy.loaded) != 0 || h.a.flow.screen != at {
		t.Fatalf("session map loads: %v, screen %v, want %v", spy.loaded, h.a.flow.screen, at)
	}
}
