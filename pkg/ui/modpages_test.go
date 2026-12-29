package ui

import (
	"againrom/pkg/rules"
	"errors"
	"fmt"
	"image"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/formats/textinput"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
	"againrom/pkg/video"
	"againrom/pkg/words"
)

func TestScriptAndFileShareRowsAndHits(t *testing.T) {
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"count"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		base, lang, label string
		size              image.Point
	}{
		{"rom1-en", "en", "Monsters killed", image.Pt(640, 480)},
		{"rom2-ru", "ru", "Убито монстров", image.Pt(1280, 960)},
	} {
		res, err := modrt.Load(mods, tc.base, nil, modrt.Options{})
		if err != nil || len(res.Views) != 3 {
			t.Fatalf("%s: %v, %d views", tc.base, err, len(res.Views))
		}
		fill := res.Views[1].Fill
		res.Views[1].Fill = func(v modui.View) (modui.Row, error) {
			row, err := fill(v)
			row.Children = row.Children[:1]
			return row, err
		}
		src := []byte("[[screen]]\nkey='tally'\nkind='table'\ntitle='title'\nmenu='title'\nplace='game'\nrows=[['title','value']]\n")
		data, err := mod.ParseScreens("count", "data/screens.toml", src, func(key string) (string, bool) {
			if key == "value" {
				return "7", true
			}
			return tc.label, true
		}, tc.lang)
		if err != nil {
			t.Fatal(err)
		}
		s := data.Screens[0]
		a, v, _ := atOnMap(t)
		a.Layout(tc.size.X, tc.size.Y)
		a.flow.menuFont = gameMenuTestFont()
		v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return 5, modui.Snapshot{Kills: 7} })
		file := ModScreen{Mod: s.Mod, Kind: ModScreenTable, Title: s.Title, MenuLabel: s.MenuLabel, Rows: s.Rows, Game: true}
		if err := a.SetModScreens([]ModScreen{file}, res.Views...); err != nil {
			t.Fatal(err)
		}
		a.updateModLines(v)
		if row := a.flow.modUI.dynamic.hud[0].row; row.Label != tc.label || row.Labels[0] != "7" {
			t.Fatal(row)
		}
		f := a.flow
		f.openModScreen(0, ScreenMap, 0)
		static := f.modPage().layout(a)
		f.closeModScreen()
		f.openModScreen(1, ScreenMap, 0)
		if f.screen != ScreenMod {
			t.Fatal(f.msg)
		}
		live := f.modPage().layout(a)
		if len(live.controls) != len(static.controls) || !reflect.DeepEqual(a.formWindow(static).Controls, a.formWindow(live).Controls) {
			t.Fatal("different hits")
		}
		for i, c := range live.controls {
			ref := static.controls[i]
			if c.kind != ref.kind || c.label != ref.label || c.value != ref.value || c.rect != ref.rect || c.labelAt != ref.labelAt {
				t.Fatalf("different row %d", i)
			}
		}
		pressHandSetRows(t, tc.base, tc.lang, tc.size)
	}
}

// pressHandSetRows opens the weapon-set example and presses its rows: the
// arrows, the set buttons and the page's own swap button.
func pressHandSetRows(t *testing.T, base, lang string, size image.Point) {
	t.Helper()
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"hands"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(mods, base, nil, modrt.Options{Report: func(s string) { t.Error(s) }})
	if err != nil {
		t.Fatal(err)
	}
	gear := slices.IndexFunc(res.Views, func(e modui.Entry) bool { return e.Name == "gear" })
	if gear < 0 || res.Views[gear].Place != "inventory" || !res.Views[gear].Key {
		t.Fatal("no weapon-set page", res.Views)
	}
	a, v, _ := atOnMap(t)
	a.Layout(size.X, size.Y)
	a.flow.menuFont = gameMenuTestFont()
	if lang == "ru" {
		a.flow.words.Engine = words.For("russian")
		a.flow.menuFont.Selector = text.SelectorConverting
		a.flow.encodeMenuKey = func(r rune) (byte, bool) { return textinput.EncodeRune(r, text.SelectorConverting) }
	}
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) {
		return 5, modui.Snapshot{Hero: rules.Unit{ID: 1, HP: 5, MaxHP: 5}, HasHero: true}
	})
	var pressed []string
	a.flow.gameOptions.Kit = func(id string, actor uint32, set int) (KitRow, bool) {
		note := func(what string) func() {
			return func() { pressed = append(pressed, fmt.Sprint(what, set)) }
		}
		row := KitRow{Record: note("record"), Swap: note("swap"), Recorded: true, Worn: set == 1}
		if set == 2 {
			row.Clear, row.Take = note("clear"), note("take")
			row.Cells[0] = KitCell{Cell: modui.Cell{Icon: image.NewRGBA(image.Rect(0, 0, 80, 80)), Info: []string{"Bow"}}, Next: note("next")}
		}
		return row, id == "hands" && actor == 1
	}
	if err := a.SetModScreens(nil, res.Views[gear]); err != nil {
		t.Fatal(err)
	}
	f := a.flow
	f.openModScreen(0, ScreenMap, 1)
	// Every button that answers is pressed once, scrolling one line at a time.
	labels := map[string]bool{}
	captions := map[string]bool{}
	seen := map[string]bool{}
	for top := 0; top <= a.modMaxTop(); top++ {
		f.modUI.top = top
		page := f.modPage()
		a.settingsPicture(page)
		for _, c := range page.layout(a).controls {
			if c.kind == settingsValue {
				// A value is encoded when drawn.
				captions[f.menuDisplayText(c.label)] = true
			}
			if c.kind != settingsPush || c.label == f.menuWord("menu.mod_close") {
				continue
			}
			labels[c.label] = true
			key := fmt.Sprint(c.label, c.rect.Min.X, c.rect.Min.Y+top*a.modLineHeight())
			if c.disabled || seen[key] {
				continue
			}
			seen[key] = true
			// The fixture widens its window after the viewer took its placement.
			v.place = frame.Fit(v.frameW, v.frameH, v.frameW, v.frameH)
			x, y, ok := a.nativeFrameToWindow(midOf(c.rect))
			if !ok {
				t.Fatal("off the window", c.label, c.rect)
			}
			a.clicks.armed = false // each press is a click of its own
			click(a, image.Pt(x, y))
			if f.screen != ScreenMod {
				t.Fatal("closed by", c.label, c.rect, f.msg)
			}
		}
	}
	for _, want := range []string{"record1", "record2", "clear2", "take2", "next2", "swap1"} {
		if !slices.Contains(pressed, want) {
			t.Fatal(lang, "no press reached", want, pressed, labels)
		}
	}
	for _, n := range []string{" I", " II"} {
		if want := f.menuWord("mods.set.name") + n; !captions[want] {
			t.Fatalf("%s: no set caption %q as drawn in %q", lang, want, slices.Collect(maps.Keys(captions)))
		}
	}
	if slices.Contains(pressed, "take1") || slices.Contains(pressed, "clear1") {
		t.Fatal("a disabled button ran", pressed)
	}
}

type modTownFixture struct {
	fakeTownDialogue
	place   string
	value   int
	waiting bool
}

func (t *modTownFixture) ModTurnWaiting() bool { return t.waiting }
func (t *modTownFixture) ModPlace() string     { return t.place }
func (t *modTownFixture) TownModSnapshot(hero bool) (uint64, modui.Snapshot) {
	return 0, modui.Snapshot{HasHero: hero, Live: []int32{int32(t.value)}}
}
func (t *modTownFixture) TownModOptions(hero bool, _ uint32) []LiveOption {
	if hero {
		return nil
	}
	return []LiveOption{{Mod: "practice", Key: "show", Boolean: true, Max: 1, Value: t.value, Set: func(n int) { t.value = n }}}
}

func TestTownModButtonAndList(t *testing.T) {
	a := newTestApp(t, appRows(3), okLoader(t))
	town := &modTownFixture{}
	a.SetTown(town)
	f := a.flow
	if !f.showTown("") {
		t.Fatal("town")
	}
	var entries []modui.Entry
	fills := 0
	for _, place := range []string{"town", "shop", "tavern", "school", "world"} {
		entries = append(entries, modui.Entry{Place: place, Mod: "practice", Name: place, Caption: "Practice", Fill: func(v modui.View) (modui.Row, error) {
			fills++
			return modui.Row{Kind: "window", Label: place, Children: []modui.Row{
				{Kind: "value", Label: "Show", Labels: []string{fmt.Sprint(v.Live[0])}},
				{Kind: "field", ID: "note", Label: "Note"},
			}}, nil
		}})
	}
	if err := a.SetModScreens(nil, entries...); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		town.place = entry.Place
		a.Layout(640, 480)
		if !a.townModRect().Empty() {
			t.Fatal("button over the picture")
		}
		if err := a.HeadlessKey("alt-m"); err != nil || a.Screen() != ScreenMod || f.modUI.list == nil || f.modUI.list.Len() != 1 {
			t.Fatal("missing room list", entry.Place, err)
		}
		a.step(appInput{Enter: true}, atAt)
		if f.modUI.dynamic.page.Label != entry.Place {
			t.Fatal(entry.Place)
		}
		a.step(appInput{Escape: true}, atAt)
		a.step(appInput{Escape: true}, atAt)
		a.Layout(1600, 900)
		h, x, y := a.townModPicture()
		if h == nil || h.pic == nil || x < 1400 || x+float64(h.pic.Rect.Dx())*a.place.Scale() > 1600 {
			t.Fatal("right margin", entry.Place, x)
		}
		if entry.Place == "town" {
			wide, _, err := a.headlessWindowFrame()
			if err != nil {
				t.Fatal(err)
			}
			town.place = ""
			plain, _, err := a.headlessWindowFrame()
			if err != nil {
				t.Fatal(err)
			}
			town.place = entry.Place
			changed := false
			for y := 0; y < wide.Rect.Dy(); y++ {
				for x := 0; x < wide.Rect.Dx(); x++ {
					if wide.RGBAAt(x, y) != plain.RGBAAt(x, y) {
						if x < 1400 {
							t.Fatal("covered room", x, y)
						}
						changed = true
					}
				}
			}
			if !changed {
				t.Fatal("missing button")
			}
		}
		before := fills
		atTapPoint(a, int(x)+10, int(y)+10)
		if a.Screen() != ScreenMod || f.modUI.list != nil || f.modUI.dynamic.page.Label != entry.Place || fills != before+1 {
			t.Fatal("direct open", entry.Place, a.Screen())
		}
		if f.menuPlacement().backdrop != townBackdrop {
			t.Fatal("lost room backdrop")
		}
		f.changeLive("practice", modui.Row{Kind: "set", ID: "show", Value: 1 - town.value})
		a.step(appInput{}, atAt)
		a.step(appInput{}, atAt)
		if fills != before+2 || f.modUI.dynamic.page.Children[0].Labels[0] != fmt.Sprint(town.value) {
			t.Fatal("stale setting or repeated fill", entry.Place)
		}
		town.pic = image.NewRGBA(image.Rect(0, 0, 320, 200))
		a.step(appInput{}, atAt)
		if a.Screen() != ScreenTown || f.modUI.dynamic.suspended == nil {
			t.Fatal("dialogue did not take the window")
		}
		town.pic = nil
		a.step(appInput{}, atAt)
		if a.Screen() != ScreenMod || f.modUI.dynamic.page.Label != entry.Place {
			t.Fatal("lost the room after dialogue")
		}
		if entry.Place == "tavern" {
			a.step(appInput{Typed: "bow"}, atAt)
			town.waiting, town.place = true, ""
			a.step(appInput{}, atAt)
			if a.Screen() != ScreenTown || f.modUI.dynamic.suspended == nil {
				t.Fatal("network wait did not suspend the window")
			}
			a.step(appInput{AltLetter: 'M'}, atAt)
			if a.Screen() != ScreenTown {
				t.Fatal("window opened during network wait")
			}
			town.waiting, town.place = false, entry.Place
			a.step(appInput{}, atAt)
			if note := f.modUI.dynamic.fields["note"]; a.Screen() != ScreenMod || note == nil || note.state.Text != "bow" {
				t.Fatal("lost the draft after network wait")
			}
		}
		town.place = ""
		a.step(appInput{}, atAt)
		town.place = entry.Place
		a.step(appInput{}, atAt)
		if a.Screen() != ScreenTown || f.modUI.open != -1 {
			t.Fatal("room exit", entry.Place)
		}
	}
	town.pic = image.NewRGBA(image.Rect(0, 0, 320, 200))
	if err := a.HeadlessKey("alt-m"); err != nil || a.Screen() != ScreenTown {
		t.Fatal("dialogue", err)
	}
	town.pic = nil
	town.place = "shop"
	for _, screen := range []Screen{ScreenSave, ScreenLoad, ScreenTown} {
		f.screen = screen
		if screen == ScreenTown {
			a.cutscene = new(video.Player)
		}
		if h, _, _ := a.townModPicture(); h != nil || a.stepTownMods(appInput{AltLetter: 'M'}) {
			t.Fatal("covered button", screen)
		}
		a.cutscene = nil
	}
	f.openGameMenu(ScreenTown)
	if ids := f.modScreenIndexes(true); !slices.Equal(ids, []int{1}) {
		t.Fatal("other rooms in menu", ids)
	}
	f.closeGameMenu()
	mage := entries[1]
	mage.Hero = "mage"
	if err := a.SetModScreens(nil, mage); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessKey("alt-m"); err != nil || a.Screen() != ScreenTown || f.msg != f.menuWord("mods.town.mage") {
		t.Fatal("mage requirement in the shop", err, f.msg)
	}
	if err := a.SetModScreens(nil, entries[1], entries[1]); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessKey("alt-m"); err != nil || f.modUI.list == nil || f.modUI.list.Len() != 2 {
		t.Fatal("shared button", err)
	}
}

func TestTenPanelEntriesShareOneButton(t *testing.T) {
	for _, profile := range []string{"", "pickup-p"} {
		a, v, seam := atOnMap(t)
		a.SetMissionKeys(profile)
		a.flow.menuFont = gameMenuTestFont()
		var entries []modui.Entry
		var fills, lines int
		tick := uint64(0)
		v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return tick, modui.Snapshot{Kills: uint32(tick / 5)} })
		for i := range 10 {
			name := fmt.Sprintf("hunt%d", i)
			entries = append(entries, modui.Entry{Mod: name, Name: "show", Place: "panel", Caption: name, Key: true, Fill: func(view modui.View) (modui.Row, error) {
				fills++
				return modui.Row{Kind: "window", Label: name}, nil
			}}, modui.Entry{Mod: name, Place: "hud", Fill: func(modui.View) (modui.Row, error) {
				lines++
				return modui.Row{Kind: "text", Label: name}, nil
			}})
		}
		if err := a.SetModScreens(nil, entries...); err != nil {
			t.Fatal(err)
		}
		buttons := a.modButtons(v).Controls
		if len(buttons) != 1 {
			t.Fatal(buttons)
		}
		p := midOf(buttons[0].Rect)
		a.updateModLines(v)
		if v.gameAreaAt(p.X, p.Y) || !v.gameAreaAt(p.X, buttons[0].Rect.Max.Y+4) {
			t.Fatal("the map keeps the pointer under the button")
		}
		atTapPoint(a, p.X, p.Y)
		m := &a.flow.modUI
		if m.list == nil || m.list.Len() != 10 || a.Screen() != ScreenMod {
			t.Fatal("missing list")
		}
		if a.flow.savePlace(saveAutosave) != ScreenMap {
			t.Fatal("the window stops the timed save")
		}
		a.step(appInput{End: true}, atAt)
		a.step(appInput{Enter: true}, atAt)
		if m.open != 9 || m.dynamic.page.Label != "hunt9" {
			t.Fatal("tenth entry", m.open)
		}
		for tick = 1; tick <= 6; tick++ {
			a.step(appInput{}, atAt)
		}
		if fills != 2 || lines != 6 || len(seam.orders)+len(seam.attacks)+len(seam.grabs) != 0 || v.held || v.dragging {
			t.Fatalf("fills %d lines %d, map press leaked", fills, lines)
		}
		for range 2 {
			a.step(appInput{Escape: true}, atAt)
		}
		key := MissionKeyChord{Key: ebiten.KeyP}
		for _, i := range []int{9, 3} {
			if err := a.bindMissionKey(m.screens[i].pageKey(), key); err != nil {
				t.Fatal(err)
			}
		}
		a.player.keys = PlayerMissionKeysFrom(profile, a.player.keys.Entries(profile))
		if !a.player.keys[m.screens[9].pageKey()].None {
			t.Fatal("did not transfer")
		}
		a.step(pressOnMap(a, key), atAt)
		if a.Screen() != ScreenMod || m.open != 3 || len(seam.grabs) != 0 {
			t.Fatal("wrong shortcut")
		}
		if err := a.restoreMissionKeys(); err != nil || len(a.player.keys) != 0 {
			t.Fatal("defaults", err)
		}
	}
}

func TestFailedPageReleasesMapPress(t *testing.T) {
	a, v, _ := atOnMap(t)
	f := a.flow
	f.menuFont = gameMenuTestFont()
	tick := uint64(1)
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return tick, modui.Snapshot{Kills: uint32(tick)} })
	root := t.TempDir()
	dir := filepath.Join(root, "hunt")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{
		"mod.toml": `id="hunt"
title="Hunt"
version="1.0"
api=2
`,
		"main.star": `def show(v):
    if v.kills == 3:
        fail("bad page")
    return ui.window("Hunt", ui.button("done", "Done"),
        ui.tabs("page", ui.page("Stats", ui.progress("Score", v.kills, 10)),
            ui.page("List", ui.list("members", ["Alex", "Sam"]))))

def on_press(p):
    if p.id == "done":
        return ui.close()
    return ui.open(show)

ui.entry("panel", "Hunt", show)
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mods, err := mod.Resolve(root, []string{"hunt"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetModScreens(nil, res.Views...); err != nil {
		t.Fatal(err)
	}
	p := midOf(a.modButtons(v).Controls[0].Rect)
	atTapPoint(a, p.X, p.Y)
	if f.screen != ScreenMod {
		t.Fatal(f.msg)
	}
	button := midOf(f.modPage().layout(a).controls[1].rect)
	x, y, ok := a.nativeFrameToWindow(button)
	if !ok {
		t.Fatal("button outside page")
	}
	a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true}, atAt)
	if !f.menuPress.Holds() {
		t.Fatal("no held press")
	}
	tick++
	a.step(appInput{CursorX: x, CursorY: y}, atAt)
	if !f.menuPress.Holds() || f.modUI.dynamic.view.Kills != 2 {
		t.Fatal("a refill dropped the press")
	}
	tick++
	a.step(appInput{}, atAt)
	if f.screen != ScreenMap || f.menuPress.Holds() || !strings.Contains(f.msg, "bad page") {
		t.Fatalf("failed page: %v %q", f.screen, f.msg)
	}
	a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true}, atAt)
	tick++
	atTapPoint(a, p.X, p.Y)
	if a.Screen() != ScreenMod {
		t.Fatal("could not reopen")
	}
	button = midOf(f.modPage().layout(a).controls[1].rect)
	x, y, ok = a.nativeFrameToWindow(button)
	if !ok {
		t.Fatal("reopened button outside page")
	}
	atTapPoint(a, x, y)
	if a.Screen() != ScreenMap {
		t.Fatal("next button failed")
	}
	if err := a.SetModScreens(nil, modui.Entry{Mod: "hunt", Name: "spells", Place: "panel", Caption: "Spells", Hero: "mage"}); err != nil {
		t.Fatal(err)
	}
	mapAtScaleOne(a)
	p = midOf(a.modButtons(v).Controls[0].Rect)
	atTapPoint(a, p.X, p.Y)
	if a.Screen() != ScreenMap || f.msg != f.menuWord("mods.need.mage") {
		t.Fatalf("no mage: %v %q", a.Screen(), f.msg)
	}

	labels := []string{"Alex 3", "Sam 5", "Max 7"}
	pick := modui.Entry{Mod: "hunt", Name: "pick", Place: "panel", Caption: "Pick", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "window", Label: "Pick", Children: []modui.Row{{Kind: "list", ID: "who", Labels: labels}, {Kind: "button", ID: "take", Label: "Take"}}}, nil
	}, Press: func(view modui.View, id string, _ int) (modui.Row, error) {
		if view.Local["who"] != 2 {
			t.Fatalf("%s got row %d of a list lit at 2", id, view.Local["who"])
		}
		return modui.Row{Kind: "reset"}, nil
	}}
	bad := modui.Entry{Mod: "hunt", Name: "bad", Place: "main", Caption: "Bad", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{}, errors.New("bad page")
	}}
	if err := a.SetModScreens(nil, pick, bad); err != nil {
		t.Fatal(err)
	}
	f.openModScreen(0, ScreenMap, 0)
	list := f.modPage().layout(a).controls[1]
	drag := func(row int, in appInput) {
		for y := list.rect.Min.Y; y < list.rect.Max.Y; y++ {
			at := image.Pt(list.rect.Min.X+20, y)
			if n, ok := list.entryAt(at); ok && n == row {
				in.CursorX, in.CursorY, _ = a.nativeFrameToWindow(at)
				break
			}
		}
		in.Viewer.PrimaryDown = !in.PrimaryReleased
		a.step(in, atAt)
	}
	drag(0, appInput{PrimaryPressed: true})
	labels = []string{"Alex 2", "Sam 4", "Max 6"}
	tick++
	drag(1, appInput{})
	drag(2, appInput{})
	drag(2, appInput{PrimaryReleased: true})
	page := f.modPage()
	form := page.layout(a)
	if row := form.controls[1].list; row.Selection() != 2 || row.Rows()[2].Text != "Max 6" {
		t.Fatalf("the list lights row %d, %q", row.Selection(), row.Rows()[2].Text)
	}
	page.focus.Select(2)
	a.stepSettingsPage(page, appInput{Enter: true})
	if a.Screen() != ScreenMod || f.msg != f.menuWord("mods.refused") || f.modPage().notice.Empty() {
		t.Fatalf("a refused change says %q on screen %v", f.msg, a.Screen())
	}
	f.closeModScreen()
	f.setScreen(ScreenMenu)
	f.openModScreen(1, ScreenMenu, 0)
	if b := f.menuBox; a.Screen() != ScreenMenu || b == nil || !strings.Contains(fmt.Sprint(b.Runs), "bad page") {
		t.Fatalf("a page failed over the main menu without a notice: %v", b)
	}
	f.menuBack = ScreenMap
	f.setScreen(ScreenGameMenu)
	f.openModScreen(1, ScreenGameMenu, 0)
	if a.Screen() != ScreenGameMenu || !strings.Contains(a.gameMenuAcknowledgement(), "bad page") {
		t.Fatalf("a page failed over the game menu without a line: %q", f.msg)
	}
}
