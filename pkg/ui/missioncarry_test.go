package ui

import "testing"

// The hero panel's face the player turned stays for the next mission; a save
// that holds the face sets its own (R2-ENGINE-6853). A new game and the list of
// network characters bring the figure back, also while the map before still has
// its viewer (TOWN-351, MENU-168).
func TestTheHeroPanelFaceStaysForTheNextMission(t *testing.T) {
	for _, tc := range []struct {
		name     string
		between  func(a *App)
		restored bool
		figure   bool
	}{
		{"next mission", func(a *App) { a.flow.leaveMap() }, false, false},
		{"load", func(a *App) { a.flow.leaveMap() }, true, true},
		{"new game", func(a *App) { a.activateNewGame(); a.flow.leaveMap() }, false, true},
		{"new game after the map", func(a *App) { a.flow.leaveMap(); a.activateNewGame() }, false, true},
		{"new hero", func(a *App) {
			a.flow.armChargen(NewChargen(chargenNamedSetup()), nil, ScreenMenu)
			a.flow.leaveMap()
		}, false, true},
		{"network characters", func(a *App) { a.flow.leaveMap(); a.OpenCharacters() }, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewApp("t", nil, flowFixture(), nil)
			f := a.flow
			enter := func(restored bool) *Viewer {
				v := missionTipViewer(t)
				v.applicationRestored = restored
				f.enter(v, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				return v
			}
			v := enter(false)
			if !v.hudShown(hudPanelDoll) {
				t.Fatal("the first mission opens without the figure")
			}
			v.toggleHudPanel(hudPanelDoll)
			f.setScreen(ScreenMenu)
			tc.between(a)
			if v = enter(tc.restored); v.hudShown(hudPanelDoll) != tc.figure {
				t.Fatalf("the map opens with the figure %v, want %v", v.hudShown(hudPanelDoll), tc.figure)
			}
		})
	}
}
