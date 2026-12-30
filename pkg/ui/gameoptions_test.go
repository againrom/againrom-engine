package ui

import (
	"errors"
	"image"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/modui"
	"againrom/pkg/ui/widgetkit"
)

type optionWrite struct {
	option GameOption
	value  int
}

func draftByRows(write func(bool, GameOption, int) error) func(bool, []GameOption, GameOptionValues) error {
	return func(onMap bool, order []GameOption, v GameOptionValues) (first error) {
		for _, o := range order {
			if err := write(onMap, o, v[o]); first == nil {
				first = err
			}
		}
		return first
	}
}

// optionsApp opens Game Options over a map with every write recorded in order.
func optionsApp(t *testing.T, values *GameOptionValues, log *[]optionWrite, fail *bool) *App {
	t.Helper()
	a := NewApp("options", appAssets(t), appRows(1), nil)
	a.Layout(640, 480)
	a.flow.viewer, a.flow.screen = fiViewer(t), ScreenMap
	a.flow.menuFont = gameMenuTestFont()
	write := func(onMap bool, o GameOption, v int) error {
		if !onMap {
			t.Fatal("map menu lost its owning screen")
		}
		if fail != nil && *fail {
			return errors.New("read-only profile")
		}
		(*values)[o] = v
		*log = append(*log, optionWrite{o, v})
		return nil
	}
	a.SetGameOptionControls(GameOptionControls{
		Read:  func(bool) GameOptionValues { return *values },
		Write: write, WriteDraft: draftByRows(write),
		Words: GameOptionWords{Title: "Game Options", Tips: "Tips", OK: "OK", Cancel: "Cancel", Speed: "Game Speed",
			Labels:  [gameOptionCount]string{"Day/Night", "Health", "Damage", "Formation", "Retreat", "Pathfinding", "Smoothing", "Shadows", "Lighting", "Animation", "AutoHealing", "Loot dots", "AutoCast", "Names"},
			Choices: [gameOptionCount][4]string{GameOptionFormation: {"Off", "Auto", "On"}, GameOptionRetreat: {"Never", "Low", "Medium"}, GameOptionAutoHealing: {"No", "Standard", "Often"}, GameOptionAutoCast: {"Off", "Minimum", "Average", "Maximum"}}},
	})
	if err := a.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessGameMenuAction("game-options"); err != nil {
		t.Fatal(err)
	}
	return a
}

// reopenMenu opens the menu again after a window of it closed it.
func reopenMenu(a *App) { a.flow.openGameMenu(a.flow.menuBack) }

func clickRect(t *testing.T, a *App, r image.Rectangle) {
	t.Helper()
	p := r.Min.Add(r.Size().Div(2))
	a.clicks.armed = false // each press is a click of its own
	if err := a.HeadlessPointer("press", p.X, p.Y); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessPointer("release", p.X, p.Y); err != nil {
		t.Fatal(err)
	}
}

func TestGameOptionsKeepTheMapShortcutsImmediate(t *testing.T) {
	values := GameOptionValues{1, 1, 1, 1, 0}
	var log []optionWrite
	a := optionsApp(t, &values, &log, nil)
	a.HeadlessKey("escape")
	for _, key := range []string{"ctrl-n", "ctrl-h", "ctrl-l", "ctrl-f", "ctrl-w"} {
		if err := a.HeadlessKey(key); err != nil {
			t.Fatal(err)
		}
	}
	if values != (GameOptionValues{0, 0, 0, 2, 1}) || len(log) != 5 {
		t.Fatal("shortcuts missed the shared writer", values, log)
	}
}

// A click changes the dialog's own copy and nothing else (MENU-074).
func TestGameOptionsClicksWriteNothingUntilOK(t *testing.T) {
	values := GameOptionValues{1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1}
	var log []optionWrite
	a := optionsApp(t, &values, &log, nil)
	if got := len(a.HeadlessRows()); got != 21 || a.GameMenuPanel() == nil {
		t.Fatal("complete options panel unavailable", got)
	}
	clickRect(t, a, gameOptionChoiceRect(gameMenuFormation, 0))
	clickRect(t, a, gameOptionChoiceRect(gameMenuRetreat, 2))
	for _, action := range []gameMenuAction{gameMenuDayNight, gameMenuHealth, gameMenuDamage, gameMenuAnimation} {
		clickRect(t, a, gameOptionRect(action))
	}
	if len(log) != 0 || values != (GameOptionValues{1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1}) {
		t.Fatal("a click reached the stored options", values, log)
	}
	if got := a.flow.optionValues(); got != (GameOptionValues{0, 0, 0, 0, 2, 0, 1, 1, 1, 0, 1}) {
		t.Fatal("the dialog's copy did not take the clicks", got)
	}
	// Cancel writes nothing, and reopening shows the stored values again.
	clickRect(t, a, gameOptionRect(gameMenuOptionsCancel))
	if a.flow.menuPage != gameMenuRoot || len(log) != 0 || values[GameOptionDayNight] != 1 {
		t.Fatal("Cancel wrote or stayed", a.flow.menuPage, log)
	}
	reopenMenu(a)
	if err := a.HeadlessGameMenuAction("game-options"); err != nil {
		t.Fatal(err)
	}
	if a.flow.optionValues() != values {
		t.Fatal("a cancelled copy came back", a.flow.optionValues())
	}
	// Escape discards the copy as Cancel does.
	clickRect(t, a, gameOptionRect(gameMenuDayNight))
	a.HeadlessKey("escape")
	if a.flow.menuPage != gameMenuRoot || len(log) != 0 {
		t.Fatal("Escape wrote the copy", log)
	}
}

// OK writes in the claim's order, forces Lighting 0 under Animation 0 and sends
// the three party commands whether or not they changed (MENU-074).
func TestGameOptionsOKWritesInOrderAndForcesLighting(t *testing.T) {
	values := GameOptionValues{1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1}
	var log []optionWrite
	a := optionsApp(t, &values, &log, nil)
	clickRect(t, a, gameOptionRect(gameMenuAnimation))
	clickRect(t, a, gameOptionRect(gameMenuPageReturn))
	if a.Screen() != ScreenMap || a.flow.viewer.menuUp {
		t.Fatal("OK did not return to the map")
	}
	want := []optionWrite{{GameOptionDayNight, 1}, {GameOptionSmoothing, 1}, {GameOptionShadows, 1},
		{GameOptionLighting, 0}, {GameOptionAnimation, 0}, {GameOptionHealth, 1}, {GameOptionDamage, 1},
		{GameOptionPathfinding, 0}, {GameOptionFormation, 1}, {GameOptionRetreat, 0}, {GameOptionAutoHealing, 1}, {GameOptionLootDots, 0}, {GameOptionAutoCast, 0}, {GameOptionNames, 0}}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("OK wrote %v want %v", log, want)
	}
	// The commands go out again on an OK that changed nothing.
	log = nil
	reopenMenu(a)
	if err := a.HeadlessGameMenuAction("game-options"); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessGameMenuAction("page-return"); err != nil {
		t.Fatal(err)
	}
	var commands int
	for _, w := range log {
		if w.option == GameOptionFormation || w.option == GameOptionRetreat || w.option == GameOptionAutoHealing {
			commands++
		}
	}
	if commands != 3 {
		t.Fatal("an unchanged OK skipped a party command", log)
	}
}

func TestGameOptionsFailedWriteKeepsThePageOpen(t *testing.T) {
	values := GameOptionValues{1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1}
	var log []optionWrite
	fail := true
	a := optionsApp(t, &values, &log, &fail)
	a.SetTooltipDelayPreference(500, func(ms int) error {
		if fail {
			return errors.New("read-only profile")
		}
		return nil
	})
	if err := a.HeadlessGameMenuAction("tooltip-delay"); err != nil {
		t.Fatal(err)
	}
	clickRect(t, a, gameOptionRect(gameMenuHealth))
	if err := a.HeadlessGameMenuAction("page-return"); err != nil {
		t.Fatal(err)
	}
	if a.flow.menuPage != gameMenuGameOptionsPage || !strings.Contains(a.HeadlessMessage(), "read-only profile") {
		t.Fatal("a failed OK left the page or hid the error", a.flow.menuPage, a.HeadlessMessage())
	}
	if a.flow.optionValues()[GameOptionHealth] != 0 {
		t.Fatal("the copy was lost with the failure")
	}
	if a.TooltipDelay() != 500 || a.flow.gameOptions.draft.delay != 0 {
		t.Fatal("failed OK applied or discarded the proposed delay")
	}
	fail = false
	for range 5 {
		if err := a.HeadlessGameMenuAction("tooltip-delay"); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.HeadlessKey("ctrl-o"); err != nil {
		t.Fatal(err)
	}
	if a.flow.optionValues()[GameOptionSmoothing] != 0 || values[GameOptionSmoothing] != 1 {
		t.Fatal("shortcut did not stage smoothing")
	}
	if err := a.HeadlessGameMenuAction("page-return"); err != nil {
		t.Fatal(err)
	}
	if a.Screen() != ScreenMap || a.TooltipDelay() != 500 || values[GameOptionSmoothing] != 0 {
		t.Fatal("retried OK did not apply the displayed values")
	}
	a.flow.screen, a.flow.msg = ScreenMap, ""
	a.ReportOptionsWrite(errors.New("disk full"))
	if !a.flow.viewer.NoticeOpen() || !strings.Contains(a.HeadlessMessage(), "disk full") {
		t.Fatal("a key's failed write stayed silent", a.HeadlessMessage())
	}
	a.flow.viewer.ClearNotice()
	a.ReportOptionsWrite(errors.New("disk full"))
	if a.flow.viewer.NoticeOpen() {
		t.Fatal("the second key told the same failure again")
	}
	a.ReportOptionsWrite(nil)
	a.ReportOptionsWrite(errors.New("disk full"))
	if !a.flow.viewer.NoticeOpen() {
		t.Fatal("a failure after a kept write stayed silent")
	}
	ended := []error{nil, errors.New("disk full")}
	a.flow.gameOptions.Kept = func() []error { out := ended; ended = nil; return out }
	if !a.pollTimedAutosave(true, false) {
		t.Fatal("the game left before the player saw that the last write failed")
	}
	ended = []error{errors.New("disk full")}
	if a.pollTimedAutosave(true, false) {
		t.Fatal("a failure told before held the exit again")
	}
}

func TestGameOptionsSpeedSliderIsStagedAndStepsLevels(t *testing.T) {
	values := GameOptionValues{}
	var log []optionWrite
	a := optionsApp(t, &values, &log, nil)
	a.HeadlessKey("escape")
	a.flow.rung = 7
	reopenMenu(a)
	if err := a.HeadlessGameMenuAction("game-options"); err != nil {
		t.Fatal(err)
	}
	d := a.flow.gameOptions.draft
	if d.speed != 5 {
		t.Fatalf("slider starts at %d, want the default level 5", d.speed)
	}
	track := gameOptionRect(gameMenuSpeedDown)
	press := func(x int) {
		a.HeadlessPointer("press", x, track.Min.Y+4)
		a.HeadlessPointer("release", x, track.Min.Y+4)
	}
	// MENU-118: x maps to trunc(N*(x-L-H-2)/(W-2H-4)) on the track; the
	// endcaps step by one.
	press(track.Min.X + 26)
	if d.speed != 0 {
		t.Fatalf("track start is level %d", d.speed)
	}
	press(track.Max.X - 25)
	if d.speed != gameSpeedLevels {
		t.Fatalf("track end is level %d", d.speed)
	}
	press(track.Min.X + 2)
	if d.speed != gameSpeedLevels-1 {
		t.Fatalf("left endcap stepped to level %d", d.speed)
	}
	press(track.Max.X - 2)
	if d.speed != gameSpeedLevels {
		t.Fatalf("right endcap stepped to level %d", d.speed)
	}
	a.HeadlessKey("escape")
	if a.flow.rung != 7 {
		t.Fatal("Escape applied the slider", a.flow.rung)
	}
	reopenMenu(a)
	if err := a.HeadlessGameMenuAction("game-options"); err != nil {
		t.Fatal(err)
	}
	track = gameOptionRect(gameMenuSpeedDown)
	press(track.Min.X + 26)
	if err := a.HeadlessGameMenuAction("page-return"); err != nil {
		t.Fatal(err)
	}
	if a.flow.rung != 7 || !a.flow.stopped {
		t.Fatal("OK did not pause while preserving the resume rung", a.flow.rung, a.flow.stopped)
	}
}

// TestEnterPressesOKInTheFirstGamesOptions: Enter over a focused check box
// writes the options and closes the page, in both games (MENU-748).
func TestEnterPressesOKInTheFirstGamesOptions(t *testing.T) {
	values := GameOptionValues{}
	var log []optionWrite
	a := optionsApp(t, &values, &log, nil)
	clickRect(t, a, gameOptionRect(gameMenuHealth))
	if err := a.HeadlessKey("enter"); err != nil {
		t.Fatal(err)
	}
	if values[GameOptionHealth] != 1 || a.flow.viewer.menuUp {
		t.Fatal("Enter did not press OK", values, log)
	}
}

// TestGameOptionTableBuildsThePageKeysAndCommit is the one option table: the
// profile keys of the existing options are unchanged, the page lists the
// options in the table's focus order with each rectangle its row's, and the
// automatic-casting row is a push button that steps through its game's
// offers, shows the chosen caption and commits before the names row alone.
func TestGameOptionTableBuildsThePageKeysAndCommit(t *testing.T) {
	keys := []string{"ShowTimeFlow", "ShowAllHitPoints", "ShowFlyingHP", "FormationMode", "WimpyMode", "ShowPathfinding",
		"Smoothing", "Shadows", "Lighting", "Animation", "AutoCasting", "LootDots", "AutoCastMode", "MessageColours", "ShowUnitNames"}
	for i, o := range GameOptions() {
		if o.Key() != keys[i] {
			t.Errorf("option %d key %q, want %q", o, o.Key(), keys[i])
		}
		if n, ok := gameOptionNamed(gameOptionTable[o].name); !ok || n != o {
			t.Errorf("option %d headless name %q", o, gameOptionTable[o].name)
		}
		if gameOptionRect(optionAction(o)).Sub(gameOptionsDialog.Min) != gameOptionTable[o].rect {
			t.Errorf("option %d rectangle is not its row's", o)
		}
		if o != GameOptionAutoCast && o != GameOptionAutoHealing && o != GameOptionMessageColours && (o.stepping() || !reflect.DeepEqual(o.Offers("rom1"), o.Offers("rom2"))) {
			t.Errorf("option %d offers differ per game", o)
		}
	}
	if GameOptionAutoCast.Choices() != 4 || !isGameOptionButton(gameMenuAutoCast) || isRadioAction(gameMenuAutoCast) || isGameOptionCheck(gameMenuAutoCast) {
		t.Fatal("automatic casting is not a four-value push button")
	}
	for _, tc := range []struct {
		column string
		steps  []int
	}{{"", []int{2, 3, 0, 1}}, {"rom1", []int{2, 3, 0, 1}}, {"rom2", []int{2, 3, 1, 2}}} {
		values := GameOptionValues{1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1, 0, 1}
		var log []optionWrite
		a := optionsApp(t, &values, &log, nil)
		c := a.flow.gameOptions
		c.Column = tc.column
		a.SetGameOptionControls(c)
		var page []gameMenuAction
		for _, row := range a.flow.menuRows() {
			if _, ok := actionOption(row.Action); ok {
				page = append(page, row.Action)
			}
		}
		want := []gameMenuAction{gameMenuDayNight, gameMenuSmoothing, gameMenuShadows, gameMenuLighting, gameMenuAnimation,
			gameMenuHealth, gameMenuDamage}
		if tc.column != "rom2" {
			want = append(want, gameMenuAutoHealing)
		}
		want = append(want, gameMenuPathfinding, gameMenuFormation, gameMenuRetreat, gameMenuLootDots, gameMenuAutoCast)
		if tc.column == "rom2" {
			want = append(want, gameMenuMessageColours)
		}
		want = append(want, gameMenuNames)
		if !reflect.DeepEqual(page, want) {
			t.Fatalf("page options %v, want %v", page, want)
		}
		if hint := a.flow.gameOptions.Words.Hints[GameOptionAutoCast]; hint == "" || strings.Contains(hint, "Off:") != (tc.column != "rom2") {
			t.Errorf("column %q: the row's hint is %q", tc.column, hint)
		}
		captions := [...]string{"Off", "Minimum", "Average", "Maximum"}
		for _, step := range tc.steps {
			clickRect(t, a, gameOptionRect(gameMenuAutoCast))
			if len(log) != 0 || a.flow.optionValues()[GameOptionAutoCast] != step {
				t.Fatalf("column %q: a click wrote or reached %d, want %d", tc.column, a.flow.optionValues()[GameOptionAutoCast], step)
			}
			found := false
			for _, row := range a.HeadlessRows() {
				found = found || row.Text == "Auto support: "+captions[step]
			}
			if !found {
				t.Fatalf("column %q: no row shows %q", tc.column, captions[step])
			}
		}
		clickRect(t, a, gameOptionRect(gameMenuPageReturn))
		last := tc.steps[len(tc.steps)-1]
		if len(log) < 2 || log[len(log)-2] != (optionWrite{GameOptionAutoCast, last}) || log[len(log)-1] != (optionWrite{GameOptionNames, 0}) {
			t.Fatal("OK did not commit the level and the names last", log)
		}
	}
}

func gameOptionRect(action gameMenuAction) image.Rectangle {
	f := flow{words: AuthoredWords()}
	f.gameOptions.Column = "rom2"
	if action == gameMenuAutoHealing {
		f.gameOptions.Column = "rom1"
	}
	f.gameOptions.draft = &gameOptionsDraft{}
	f.gameOptions.Autosave.Read = func() TimedAutosaveSettings { return TimedAutosaveSettings{} }
	for _, r := range f.gameOptionsPageRows() {
		if r.Action == action && !r.Status {
			return r.bounds
		}
	}
	return image.Rectangle{}
}

func gameOptionChoiceRect(action gameMenuAction, choice int) image.Rectangle {
	return choiceGroup{Rect: optionRadioRows(gameOptionRect(action))}.RowRect(choice)
}

func TestGameOptionHints(t *testing.T) {
	var values GameOptionValues
	var log []optionWrite
	a := optionsApp(t, &values, &log, nil)
	a.tooltip.baseFont = a.flow.menuFont
	w := &a.flow.gameOptions.Words
	w.SpeedHint, w.TipsHint = "speed", "tips"
	w.Hints[GameOptionDamage] = "damage"
	w.Hints[GameOptionDayNight] = "day"
	w.Hints[GameOptionFormation] = "formation"
	for _, tc := range []struct {
		at   image.Point
		want string
	}{
		{gameOptionRect(gameMenuSpeedDown).Min, "speed"},
		{gameOptionRect(gameMenuDayNight).Min, "day"},
		{gameOptionRect(gameMenuDamage).Min, "damage"},
		{gameOptionRect(gameMenuToggleTips).Min, "tips"},
		{gameOptionChoiceRect(gameMenuFormation, 0).Min, "formation"},
		{gameOptionChoiceRect(gameMenuFormation, 2).Min, "formation"},
		{gameOptionRect(gameMenuFormation).Min, ""},
	} {
		if got := strings.Join(a.settingsTooltip(tc.at).lines, "#"); got != tc.want {
			t.Errorf("hint at %v = %q, want %q", tc.at, got, tc.want)
		}
	}
}

func TestSettingsRowsCarryTheDraftAndUseThePageControls(t *testing.T) {
	v := GameOptionValues{GameOptionHealth: 1, GameOptionFormation: 2}
	var log []optionWrite
	a := optionsApp(t, &v, &log, nil)
	f := a.flow
	p, _ := f.settingsPage()
	m := p.layout(a)
	if m.focus != f.menuList || len(m.controls) != len(f.menuRows()) {
		t.Fatal("focus and row count differ")
	}
	seen := 0
	for i, r := range f.menuRows() {
		c := m.controls[i]
		if c.rect != r.bounds {
			t.Fatalf("row %d: %v vs %v", i, c.rect, r.bounds)
		}
		switch r.Action {
		case gameMenuSpeedDown:
			if c.kind != settingsSlider || c.slider.Pos != f.gameOptions.draft.speed {
				t.Fatal("speed")
			}
			seen++
		case gameMenuHealth:
			if c.kind != settingsCheck || !c.on {
				t.Fatal("health")
			}
			seen++
		case gameMenuFormation:
			if c.kind != settingsRadio || c.group.Selected != 2 {
				t.Fatal("formation")
			}
			seen++
		}
	}
	if seen != 3 || len(log) != 0 {
		t.Fatalf("%d rows, writes %+v", seen, log)
	}

	var field widgetkit.TextInputState
	field.Rules.Limit = 8
	choices := dropdown{List: NewPicker([]PickerRow{{Text: "A", Choosable: true}, {Text: "B", Choosable: true}})}
	tab, choice := 0, 0
	g := gameOptionsDialog
	form := settingsPage{dialog: g, focus: NewPicker(nil), rows: func(*App) []settingsControl {
		return []settingsControl{
			{kind: settingsPicture, rect: g.Rect(30, 40, 80, 90), picture: image.NewRGBA(image.Rect(0, 0, 20, 20))},
			{kind: settingsField, rect: g.Rect(40, 100, 300, 128), field: &field},
			{kind: settingsTabs, rect: g.Rect(40, 134, 300, 160), tabs: tabStrip{Captions: []string{"One", "Two"}, Active: tab}, set: func(n int) int { tab = n; return n }},
			{kind: settingsDropdown, rect: g.Rect(40, 168, 300, 192), drop: &choices, set: func(n int) int { choice = n; return n }},
		}
	}}
	for _, in := range []appInput{{Typed: "draft"}, {PaneMode: true}, {Right: true}, {PaneMode: true}, {Enter: true}, {Down: true}, {Enter: true}} {
		a.stepSettingsPage(form, in)
		a.settingsPicture(form)
	}
	if field.Text != "draft" || tab != 1 || choice != 1 || choices.Open || len(log) != 0 {
		t.Fatalf("field %q tab %d choice %d open %v", field.Text, tab, choice, choices.Open)
	}

	draft := f.gameOptions.draft
	live := []LiveOption{{Mod: "practice", Label: "Enable", Boolean: true, Max: 1}, {Mod: "practice", Label: "Credit", Max: 100}, {Mod: "practice", Label: "Mode", Choices: []string{"off", "on"}, Value: 1}}
	for i := range 2 {
		live[i].Set = func(n int) { live[i].Value = n }
	}
	f.gameOptions.Live = func(bool, uint32) []LiveOption { return live }
	if err := a.SetModScreens(nil, modui.Entry{Place: "settings", Live: true}, modui.Entry{Place: "hero", Hero: "any", Live: true}); err != nil {
		t.Fatal(err)
	}
	f.rebuildGameMenu(gameMenuGameOptionsPage, 0)
	for i, r := range f.menuRows() {
		if r.Action == gameMenuModScreen {
			f.menuList.Select(i)
			f.chooseGameMenu()
			break
		}
	}
	if f.screen != ScreenMod {
		t.Fatal("missing Mods page")
	}
	page, _ := f.settingsPage()
	rows := page.layout(a).controls
	if len(rows) != 6 || rows[0].kind != settingsCheck || rows[1].kind != settingsSlider || rows[3].kind != settingsDropdown || !rows[3].disabled {
		t.Fatal("live controls")
	}
	page.focus.Select(0)
	a.stepSettingsPage(page, appInput{Enter: true})
	page.focus.Select(1)
	a.stepSettingsPage(page, appInput{Right: true})
	if live[0].Value != 1 || live[1].Value != 1 {
		t.Fatal("settings not committed")
	}
	orders := 0
	live[1].Set = func(n int) { live[1].Value, orders = n, orders+1 }
	slide := func(x int, in appInput) {
		at := page.layout(a).controls[1].slider.Rect
		in.CursorX, in.CursorY = x, (at.Min.Y+at.Max.Y)/2
		in.Viewer.PrimaryDown = !in.PrimaryReleased
		a.stepSettingsPage(page, in)
	}
	slide(page.layout(a).controls[1].slider.Knob().Min.X+2, appInput{PrimaryPressed: true})
	slide(420, appInput{})
	shown := f.settingsHold.value
	slide(5000, appInput{})
	if orders != 0 || shown < 2 {
		t.Fatalf("a drag sent %d orders and shows %d", orders, shown)
	}
	slide(5000, appInput{PrimaryReleased: true})
	if orders != 1 || live[1].Value != shown {
		t.Fatalf("a release outside the frame sent %d orders of %d, want one of %d", orders, live[1].Value, shown)
	}
	page.focus.Select(4)
	a.stepSettingsPage(page, appInput{Enter: true})
	page.focus.Select(5)
	a.stepSettingsPage(page, appInput{Enter: true})
	if live[0].Value != 0 || live[1].Value != 0 || live[2].Value != 1 || f.gameOptions.draft != draft || f.screen != ScreenGameMenu || len(log) != 0 {
		t.Fatal("defaults changed a rule-only value or the draft")
	}

	pane := panelViewer(t)
	pane.SetEntities([]MapEntity{panelEntity(1, "Warrior", 63, 100, 12, 34)})
	pane.SetFont(panelFont())
	pane.sel, pane.host = selection{1}, a
	f.viewer, f.screen = pane, ScreenMap
	f.setMenuUp(false)
	box, ok := pane.panelRect()
	var snap modui.Snapshot
	snap.Hero.ID, snap.HasHero = 1, true
	pane.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return 0, snap })
	buttons := a.modButtons(pane).Controls
	if !ok || len(buttons) != 1 || buttons[0].Rect.Max.X > box.Min.X {
		t.Fatalf("hero button %v beside the pane %v", buttons, box)
	}
	b := buttons[0].Rect
	a.stepModOverlay(pane, appInput{})
	pic, at, _ := pane.modPresent()
	if corner := b.Min.Sub(at); pic == nil || pic.RGBAAt(corner.X, corner.Y).A == 0 {
		t.Fatalf("the button is not drawn at %v of a picture at %v", b, at)
	}
	x, y := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2
	press := appInput{CursorX: x, CursorY: y, PrimaryPressed: true}
	if !a.stepModOverlay(pane, appInput{CursorX: x, CursorY: y, SecondaryPressed: true}) {
		t.Fatal("the button lets a right click through to the map")
	}
	if !a.stepModOverlay(pane, press) || !f.modUI.dynamic.overlay.press.Holds() {
		t.Fatal("the button took no press")
	}
	pane.SetNotice("Stop", NoticeDialogue)
	if a.stepModOverlay(pane, appInput{CursorX: x, CursorY: y}); f.modUI.dynamic.overlay.press.Holds() {
		t.Fatal("a message left the press held")
	}
	pane.ClearNotice()
	if !a.stepModOverlay(pane, press) || f.screen != ScreenMap ||
		!a.stepModOverlay(pane, appInput{CursorX: x, CursorY: y, PrimaryReleased: true}) || f.screen != ScreenMod || !f.modUI.live.hero {
		t.Fatal("the hero's button did not open his page")
	}
	f.closeModScreen()
	if f.screen != ScreenMap {
		t.Fatalf("the hero's page closed to screen %v", f.screen)
	}
}
