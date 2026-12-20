package ui

import (
	"fmt"
	"image"
	"testing"
)

func TestMenuPageAddedAsRowOpensAppliesAndClosesThroughTheOnePath(t *testing.T) {
	const openAction gameMenuAction = 9000
	stored := "initial"
	draft := ""
	failKeep := false
	opens, keeps, drops := 0, 0, 0

	dialog := newDialogGeometry(360, 220)
	page := gameMenuPage(len(gameMenuPages))
	gameMenuPages = append(gameMenuPages, menuPageRow{
		openAction: openAction,
		rows: func(*flow) []gameMenuRow {
			rows := make([]gameMenuRow, 0, 9)
			for i := range 7 {
				rows = append(rows, gameMenuRow{Label: fmt.Sprintf("Item %d", i+1), Literal: true, Status: true})
			}
			return append(rows,
				gameMenuRow{Label: "OK", Fallback: 'O', Action: gameMenuPageReturn, Enabled: true},
				gameMenuRow{Label: "Cancel", Fallback: 'C', Action: gameMenuOptionsCancel, Enabled: true},
			)
		},
		open: func(*flow) {
			opens++
			draft = stored
		},
		keep: func(f *flow, _ int) bool {
			if failKeep {
				f.sayEngine("save refused")
				return false
			}
			keeps++
			stored = draft
			return true
		},
		drop: func(*flow) {
			drops++
			draft = ""
		},
		listWindow: menuWindowAll,
		settings: func(*flow) (settingsPage, bool) {
			return settingsPage{
				dialog:    dialog,
				titleSpan: dialog.Body().Dx(),
				title:     func(*flow) string { return "Mod Settings" },
				control: func(_ *App, row gameMenuRow) settingsControl {
					if row.Status {
						return settingsControl{kind: settingsHidden}
					}
					r := dialog.Rect(40, 140, 140, 164)
					if row.Action == gameMenuOptionsCancel {
						r = dialog.Rect(180, 140, 280, 164)
					}
					return settingsControl{kind: settingsPush, rect: r, label: row.Label, literal: row.Literal, disabled: !row.Enabled}
				},
			}, true
		},
		view: menuSettingsView,
	})
	t.Cleanup(func() { gameMenuPages = gameMenuPages[:page] })

	a := newTestApp(t, appRows(1), okLoader(t))
	a.Layout(640, 480)
	f := a.flow
	f.menuFont = gameMenuTestFont()
	f.openGameMenu(ScreenTown)

	// Open through the shared action and rebuild path.
	f.applyGameMenuAction(openAction)
	if f.menuPage != page || opens != 1 || draft != "initial" {
		t.Fatalf("open: page=%v opens=%d draft=%q", f.menuPage, opens, draft)
	}
	if _, visible := f.menuList.Visible(); visible != 9 {
		t.Fatalf("list window visible = %d, want 9", visible)
	}
	if !f.settingsShown() || f.shownWindow() != windowSettings || a.GameMenuPanel() == nil {
		t.Fatalf("settings presentation: shown=%v window=%v panel=%v", f.settingsShown(), f.shownWindow(), a.GameMenuPanel() != nil)
	}
	if got := a.GameMenuPanel().Bounds(); got != image.Rect(0, 0, 640, 480) {
		t.Fatalf("panel bounds = %v, want 640x480", got)
	}

	// Failed keep stays on the page with its draft intact.
	draft = "edited"
	failKeep = true
	f.applyGameMenuAction(gameMenuPageReturn)
	if f.menuPage != page || draft != "edited" || stored != "initial" || keeps != 0 || drops != 0 || f.msg != "save refused" {
		t.Fatalf("failed keep: page=%v draft=%q stored=%q keeps=%d drops=%d msg=%q", f.menuPage, draft, stored, keeps, drops, f.msg)
	}

	// Succeeding keep writes the draft and drops it on leaving to root.
	failKeep = false
	f.applyGameMenuAction(gameMenuPageReturn)
	if f.menuPage != gameMenuRoot || stored != "edited" || draft != "" || keeps != 1 || drops != 1 {
		t.Fatalf("apply: page=%v stored=%q draft=%q keeps=%d drops=%d", f.menuPage, stored, draft, keeps, drops)
	}

	// Escape drops the draft without applying.
	f.applyGameMenuAction(openAction)
	draft = "discarded"
	f.escape()
	if f.menuPage != gameMenuRoot || stored != "edited" || draft != "" || opens != 2 || keeps != 1 || drops != 2 {
		t.Fatalf("escape: page=%v stored=%q draft=%q opens=%d keeps=%d drops=%d", f.menuPage, stored, draft, opens, keeps, drops)
	}

	// closeGameMenu drops the draft without applying.
	f.applyGameMenuAction(openAction)
	draft = "closed"
	f.closeGameMenu()
	if f.screen != ScreenTown || f.menuPage != gameMenuRoot || stored != "edited" || draft != "" || opens != 3 || keeps != 1 || drops != 3 {
		t.Fatalf("close: screen=%v page=%v stored=%q draft=%q opens=%d keeps=%d drops=%d", f.screen, f.menuPage, stored, draft, opens, keeps, drops)
	}
}
