package ui

import "testing"

func TestCampaignLoadReturnShowsTheMapAndOwesNoTime(t *testing.T) {
	h := newHaltFix(t, haltOpts{})
	entries := []SaveEntry{{Name: "refused.ags", Label: "refused save"}}
	h.a.SetSaveSeams(
		func(bool) (string, error) { return "saved.ags", nil },
		func() []SaveEntry { return entries },
		func(string) (MapOpener, bool, error) { return nil, false, errNotASave },
	)
	h.a.SetGameMenuSettings(nil, nil,
		func() (bool, int, bool) { return true, 75, true }, nil)

	h.a.flow.openGameMenu(ScreenMap)
	if !selectGameMenuAction(h.a.flow, gameMenuLoad) {
		t.Fatal("campaign root has no Load row")
	}
	h.a.flow.chooseGameMenu()
	if h.a.Screen() != ScreenLoad || h.v.menuUp {
		t.Fatalf("Load state = screen %v menuUp %v, want ScreenLoad/false", h.a.Screen(), h.v.menuUp)
	}
	h.a.flow.chooseLoad() // refusal keeps the player on the load screen
	if h.a.Screen() != ScreenLoad || h.a.flow.msg == "" {
		t.Fatalf("refusal state = screen %v message %q", h.a.Screen(), h.a.flow.msg)
	}

	worldBefore := h.w.world
	animBefore := h.v.AnimationCounter()
	for i := 0; i < haltRun; i++ {
		h.frame(haltNeutral())
	}
	if h.w.world != worldBefore || h.v.AnimationCounter() != animBefore {
		t.Fatal("the load screen advanced the map or ambient animation")
	}

	// Availability changes while the list is visible. The menu opened again
	// must read it afresh.
	h.a.SetSaveSeams(nil, func() []SaveEntry { return nil }, h.a.flow.loadGame)
	h.a.SetGameMenuSettings(nil, nil, nil, nil)
	h.frame(appInput{Escape: true})
	if h.a.Screen() != ScreenMap || h.v.menuUp || h.v.popupOpen() {
		t.Fatalf("return state = screen %v menuUp %v popup %v, want the map with the menu closed",
			h.a.Screen(), h.v.menuUp, h.v.popupOpen())
	}
	if h.w.world != worldBefore || h.v.AnimationCounter() != animBefore {
		t.Fatal("closing the load window repaid the time it was open")
	}
	h.a.flow.openGameMenu(ScreenMap)
	wantEnabled := map[gameMenuAction]bool{
		gameMenuSave: false, gameMenuLoad: false, gameMenuGameOptions: true,
		gameMenuSoundOptions: false, gameMenuKeys: true, gameMenuQuestObjectives: true,
		gameMenuEndQuest: true, gameMenuReturn: true,
	}
	rows := h.a.flow.menuRows()
	if len(rows) != len(wantEnabled) {
		t.Fatalf("campaign root has %d rows, want %d", len(rows), len(wantEnabled))
	}
	for _, row := range rows {
		want, ok := wantEnabled[row.Action]
		if !ok || row.Enabled != want {
			t.Errorf("rebuilt row action %d enabled=%v, want known=%v enabled=%v", row.Action, row.Enabled, ok, want)
		}
	}

}

func TestTownLoadReturnShowsTheTown(t *testing.T) {
	f := newFlow(NewPicker(nil), nil)
	f.saveList = func() []SaveEntry { return []SaveEntry{{Name: "town.ags", Label: "town"}} }
	f.loadGame = func(string) (MapOpener, bool, error) { return nil, false, errNotASave }
	f.openGameMenu(ScreenTown)
	selectGameMenuAction(f, gameMenuLoad)
	f.chooseGameMenu()
	f.chooseLoad()
	f.closeLoad()
	if f.screen != ScreenTown || f.menuList != nil {
		t.Fatalf("town return = screen %v menu %v, want the town with the menu closed", f.screen, f.menuList != nil)
	}
	f.openGameMenu(ScreenTown)
	want := []gameMenuAction{gameMenuSave, gameMenuLoad, gameMenuGameOptions, gameMenuSoundOptions, gameMenuAbortGame, gameMenuReturn}
	rows := f.menuRows()
	if len(rows) != len(want) {
		t.Fatalf("town root rows = %d, want %d", len(rows), len(want))
	}
	for i, action := range want {
		if rows[i].Action != action || !rows[i].Enabled {
			t.Errorf("town row %d = action %d enabled %v, want action %d enabled", i, rows[i].Action, rows[i].Enabled, action)
		}
	}
}

func TestLoadReturnControlsRemainUnchanged(t *testing.T) {
	t.Run("main menu escape", func(t *testing.T) {
		f := newFlow(NewPicker(nil), nil)
		f.openLoad(ScreenMenu)
		f.closeLoad()
		if f.screen != ScreenMenu || f.menuList != nil || f.menuPage != gameMenuRoot {
			t.Fatalf("main-menu return changed GameMenu state: screen=%v list=%v page=%v", f.screen, f.menuList, f.menuPage)
		}
	})
	t.Run("successful town load", func(t *testing.T) {
		f := newFlow(NewPicker(nil), nil)
		f.town = &stubTown{rows: []TownRow{{Text: "gates", Choosable: true}}}
		f.saveList = func() []SaveEntry { return []SaveEntry{{Name: "town.ags", Label: "town"}} }
		f.loadGame = func(string) (MapOpener, bool, error) { return nil, true, nil }
		f.openLoad(ScreenGameMenu)
		f.chooseLoad()
		if f.screen != ScreenTown {
			t.Fatalf("successful load landed on %v, want ScreenTown", f.screen)
		}
	})
	// A session's menu offers neither page; the one close takes them too.
	for i, role := range []func() *listRole{loadListRole, saveListRole} {
		h := newHaltFix(t, haltOpts{})
		f := h.a.flow
		f.openGameMenu(ScreenMap)
		f.saveScreen = &savePageState{page: firstSavePage()}
		f.openListPage(ScreenGameMenu, role())
		h.v.SetNetPoll(func() {})
		if h.frame(haltNeutral()); f.screen == ScreenMap {
			t.Fatalf("list page %d closed while the session ran", i)
		}
		h.v.RequestNetEnd(NetEndNotice)
		if h.frame(haltNeutral()); f.screen != ScreenMap || h.v.popupOpen() || f.menuList != nil {
			t.Errorf("list page %d after the session's end: screen %v, popup %v", i, f.screen, h.v.popupOpen())
		}
	}
}
