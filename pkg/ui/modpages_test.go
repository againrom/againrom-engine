package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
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
	"againrom/pkg/rules"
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

func (t *modTownFixture) ModAct() modui.Act    { return nil }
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

func TestTownEntryNeedsAnExplicitGameRow(t *testing.T) {
	a := newTestApp(t, appRows(3), okLoader(t))
	a.SetTown(&modTownFixture{place: "town", value: 1})
	f := a.flow
	if !f.showTown("") {
		t.Fatal("town")
	}
	f.openGameMenu(ScreenTown)
	base := f.menuRows()
	entry := modui.Entry{Place: "town", Mod: "practice", Name: "page", Caption: "Page", Hero: "any", Fill: func(v modui.View) (modui.Row, error) {
		if !v.HasHero || len(v.Live) != 1 || v.Live[0] != 1 {
			t.Fatal("missing town snapshot", v)
		}
		return modui.Row{Kind: "window", Label: "Page"}, nil
	}}
	if err := a.SetModScreens(nil, entry); err != nil {
		t.Fatal(err)
	}
	if rows := f.menuRows(); !slices.EqualFunc(base, rows, func(l, r gameMenuRow) bool { return l.Action == r.Action && l.Label == r.Label && l.Mod == r.Mod }) {
		t.Fatal("town entry changed menu", rows)
	}
	game := entry
	game.Place = "game"
	if err := a.SetModScreens(nil, entry, game); err != nil {
		t.Fatal(err)
	}
	rows := f.menuRows()
	at := slices.IndexFunc(rows, func(row gameMenuRow) bool { return row.Action == gameMenuModScreen && row.Mod == 2 })
	if len(rows) != len(base)+1 || at < 0 {
		t.Fatal("game row", rows)
	}
	f.menuList.Select(at)
	a.chooseGameMenu()
	if a.Screen() != ScreenMod || f.modUI.dynamic.page.Label != "Page" {
		t.Fatal("game window")
	}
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
		f.changeLive(callHost{mod: "practice", options: f.pageOptions}, modui.Row{Kind: "set", ID: "show", Value: 1 - town.value})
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
	if ids := f.modScreenIndexes(true); len(ids) != 0 {
		t.Fatal("shop in menu", ids)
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

type pageParty struct {
	modui.Units
	hp, stat, x int32
	worn, pack  int64
}

func (u *pageParty) Open() rules.UnitSource { return u }
func (*pageParty) Close()                   {}
func (*pageParty) Party() []uint32          { return []uint32{1, 2} }
func (u *pageParty) Unit(id uint32) (rules.Unit, bool) {
	return rules.Unit{ID: id, HP: u.hp}, id == 2
}
func (u *pageParty) Number(_ uint32, field rules.UnitField) int64 {
	if field == rules.UnitX {
		return int64(u.x)
	}
	return 0
}
func (u *pageParty) Ratings(id uint32) (r rules.Ratings) {
	r.Known = id == 2
	r.Stats[0].Value = u.stat
	return r
}
func (*pageParty) Items(id uint32, _ bool) int {
	if id == 2 {
		return 1
	}
	return 0
}
func (u *pageParty) Item(ref rules.ItemRef) rules.ItemFacts {
	if ref.Worn {
		return rules.ItemFacts{Price: u.worn}
	}
	return rules.ItemFacts{Count: u.pack}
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
    if v.mission == 7:
        other = v.party[1]
        score = other.hp + other.stats[0].value + other.worn[0].price + other.pack[0].count
        return ui.window("Watch",ui.value("Sum",score),ui.button("press","Press"))
    if v.kills == 3:
        fail("bad page")
    done = ui.button("done", "Done")
    if v.kills >= 5:
        done = ui.button("done", "Done", on_press=ui.close)
    return ui.window("Hunt", done,
        ui.tabs("page", ui.page("Stats", ui.progress("Score", v.kills, 10)),
            ui.page("List", ui.list("members", ["Alex", "Sam"]))))

def on_press(p):
    if p.id == "press":
        if p.hero.hp != 11 or p.view.hero.hp != 11 or p.view.party[1].hp != 14: fail("old press")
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
	tick++
	a.step(appInput{}, atAt)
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

	other := &pageParty{}
	bound := rules.Unit{ID: 1, HP: 10}
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) {
		return tick, modui.Snapshot{Mission: 7, HasHero: true, Hero: bound, Units: other}
	})
	watch := res.Views[0]
	watch.Hero = "any"
	if err := a.SetModScreens(nil, watch); err != nil {
		t.Fatal(err)
	}
	f.openModScreen(0, ScreenMap, 0)
	if f.screen != ScreenMod || f.modUI.dynamic.page.Read == nil {
		t.Fatal("no watched page", f.msg)
	}
	for i, change := range []func(){func() { other.hp++ }, func() { other.stat++ }, func() { other.worn++ }, func() { other.pack++ }} {
		change()
		tick++
		if !f.refreshView() || f.modUI.dynamic.page.Children[0].Labels[0] != fmt.Sprint(i+1) {
			t.Fatal("missed change", i, f.msg)
		}
	}
	other.x++
	tick++
	if f.refreshView() {
		t.Fatal("unread position refilled the page")
	}
	buttonRow := f.modUI.dynamic.page.Children[1]
	bound.HP, other.hp = 11, 14
	current, ok := f.pressedView(&watch)
	if !ok {
		t.Fatal("lost recipient")
	}
	if answer, err := watch.Press(current, buttonRow, -1, modui.Press{}); err != nil || len(answer.Children) != 1 || answer.Children[0].Kind != "close" {
		t.Fatal(answer, err)
	}
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return tick, modui.Snapshot{} })
	if _, ok := f.pressedView(&watch); ok {
		t.Fatal("pressed for a hero who left")
	}
	f.closeModScreen()
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return tick, modui.Snapshot{Kills: uint32(tick)} })

	labels := []string{"Alex 3", "Sam 5", "Max 7"}
	pick := modui.Entry{Mod: "hunt", Name: "pick", Place: "panel", Caption: "Pick", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "window", Label: "Pick", Children: []modui.Row{{Kind: "list", ID: "who", Labels: labels}, {Kind: "button", ID: "take", Label: "Take"}}}, nil
	}, Press: func(view modui.View, row modui.Row, _ int, _ modui.Press) (modui.Row, error) {
		id := row.ID
		if view.Local["who"] != 2 {
			t.Fatalf("%s got row %d of a list lit at 2", id, view.Local["who"])
		}
		return modui.Row{Children: []modui.Row{{Kind: "reset"}}}, nil
	}}
	bad := modui.Entry{Mod: "hunt", Name: "bad", Place: "main", Caption: "Bad", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{}, errors.New("bad page")
	}}
	if err := a.SetModScreens(nil, pick, bad); err != nil {
		t.Fatal(err)
	}
	f.openModScreen(0, ScreenMap, 0)
	words := a.HeadlessModPage()
	if words == nil || words.Title != "Pick" || len(words.Lines) != 2 ||
		!slices.Equal(words.Lines[0].Rows, []HeadlessPageRow{{Text: "Alex 3", Chosen: true}, {Text: "Sam 5"}, {Text: "Max 7"}}) ||
		words.Lines[1].ID != "take" || words.Lines[1].Text != "Take" || words.Lines[1].On == nil || !*words.Lines[1].On {
		t.Fatalf("the words of the page are %+v", words)
	}
	for i, name := range []string{"who:2", "max 7"} {
		if err := a.HeadlessActivate(name); err != nil {
			t.Fatal(err)
		}
		if rows := a.HeadlessModPage().Lines[0].Rows; !rows[i+1].Chosen {
			t.Fatalf("activate %q left the rows %+v", name, rows)
		}
	}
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

type roomParty struct {
	plate ModPlateArt
	modTownFixture
	member uint32
}

func (*roomParty) ModTownKey() (int, string) { return 1, "kaarg" }
func (r *roomParty) ModPlate() ModPlateArt   { return r.plate }
func (r *roomParty) ModSquares(visit func(ModSquare)) {
	visit(ModSquare{ID: 1, Key: "kaarg", Plate: r.ModPlate})
}
func (r *roomParty) NewModRoom(string) ModRoom { return r }
func (r *roomParty) Pick(step int) bool {
	if step != 0 {
		r.member = 3 - r.member
	}
	return true
}
func (r *roomParty) Snapshot() modui.Snapshot {
	return modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: r.member}}
}
func (*roomParty) Mode()            {}
func (*roomParty) Scroll(int)       {}
func (*roomParty) Book(bool) string { return "" }
func (*roomParty) Frame(_ modui.Row, buttons []TownSurfaceButton, pack bool) (TownRoomView, *TownPackView) {
	var v TownRoomView
	v.Hero.MemberCount = 2
	for i := range buttons {
		v.Page.Buttons = append(v.Page.Buttons, image.Rect(480, 260+i*50, 620, 300+i*50))
	}
	if pack {
		return v, &TownPackView{TownPack: &TownPack{}, Layout: FirstShopLayout().TownPackLayout}
	}
	return v, nil
}

func TestTownRoomFromSquareToExit(t *testing.T) {
	a := newTestApp(t, appRows(3), okLoader(t))
	town := &roomParty{member: 1}
	town.place = "town"
	a.SetTown(town)
	f := a.flow
	if !f.showTown("") {
		t.Fatal("town")
	}
	a.Layout(640, 480)
	at := image.Pt(550, 40)
	fills := 0
	e := modui.Entry{Place: "town", Mod: "trainer", Name: "room", Town: "kaarg", Source: "main.star:4", Caption: strings.Repeat("W", 40), At: &at,
		Fill: func(v modui.View) (modui.Row, error) {
			fills++
			if !v.HasHero {
				return modui.Row{}, errors.New("no hero in the window")
			}
			return modui.Row{Kind: "room", Pack: true, Book: true, Children: []modui.Row{
				{Kind: "panel", Rect: image.Rect(16, 10, 448, 90), Children: []modui.Row{
					{Kind: "heading", Label: "Skills"},
					{Kind: "row", Children: []modui.Row{{Kind: "value", Label: "Skill", Labels: []string{"1"}}, {Kind: "button", ID: "lesson", Label: "50"}}},
				}},
				{Kind: "button", ID: "next", Label: "Hello"},
			}}, nil
		},
		Press: func(v modui.View, row modui.Row, i int, _ modui.Press) (modui.Row, error) {
			id := row.ID
			if id != "next" || v.Hero.ID != 2 {
				t.Fatalf("%s member %d", id, v.Hero.ID)
			}
			return modui.Row{Messages: []string{"Hello"}}, nil
		}}
	if err := a.SetModScreens(nil, e); err == nil || !strings.Contains(err.Error(), "trainer/main.star:4") {
		t.Fatal("wide button", err)
	}
	at = image.Pt(100, 50)
	e.Caption = "Trainer"
	other := e
	other.Name = "other"
	if err := a.SetModScreens(nil, e, other); err != nil || len(a.ModEntryWarnings()) != 1 {
		t.Fatal(err, a.ModEntryWarnings())
	}
	a.stepTownMods(appInput{CursorX: 110, CursorY: 60, PrimaryPressed: true})
	a.stepTownMods(appInput{CursorX: 110, CursorY: 60, PrimaryReleased: true})
	if !f.inModRoom() || fills != 2 {
		t.Fatal(a.Screen(), fills, f.msg)
	}
	for range 100 {
		a.step(appInput{}, atAt)
	}
	if !f.inModRoom() || fills != 2 {
		t.Fatal("idle room", fills, f.msg)
	}
	page := f.modPage()
	clipped := false
	page.room.cut = func(n int, name string) {
		if n == 1 && name == "lesson" {
			clipped = true
		}
	}
	page.layout(a)
	if !clipped {
		t.Fatal("preview missed the clipped lesson button")
	}
	activate := func(key string) {
		t.Helper()
		if err := a.HeadlessActivateRoom(key); err != nil {
			t.Fatal(key, err)
		}
	}
	activate("next")
	activate("previous")
	if f.modUI.dynamic.view.Hero.ID != 1 {
		t.Fatal("previous member")
	}
	activate("next")
	activate("character")
	if f.modUI.dynamic.view.Hero.ID != 2 {
		t.Fatal("next member")
	}
	activate("pack")
	if !f.modUI.dynamic.pack {
		t.Fatal("pack")
	}
	activate("book")
	if !f.modUI.dynamic.book {
		t.Fatal("book")
	}
	a.step(appInput{Escape: true}, atAt)
	if !f.modUI.dynamic.pack || f.modUI.dynamic.book {
		t.Fatal("book above pack")
	}
	a.step(appInput{Escape: true}, atAt)
	if f.modUI.dynamic.pack || !f.inModRoom() {
		t.Fatal("close pack")
	}
	if err := a.HeadlessActivate("next"); err != nil || a.HeadlessModMessage() != "Hello" {
		t.Fatal(err, f.msg)
	}
	a.step(appInput{Escape: true}, atAt)
	if a.Screen() != ScreenTown {
		t.Fatal(a.Screen())
	}
	box := shopButtonRects[1].Sub(shopButtonRegion.Min)
	menu := image.NewRGBA(image.Rectangle{Max: shopButtonRegion.Size()})
	rim := box.Inset(5)
	rim.Min.X += 1
	rim.Max.X -= 1
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			c := color.RGBA{128, 100, 60, 255}
			dx, dy := min(x-rim.Min.X, rim.Max.X-1-x), min(y-rim.Min.Y, rim.Max.Y-1-y)
			if dx >= 0 && dy >= 0 && dx+dy >= 5 {
				c = color.RGBA{byte(x), byte(y), 40, 255}
				if dx == 0 || dy == 0 || dx+dy == 5 {
					c = color.RGBA{A: 255}
				}
			}
			menu.SetRGBA(x, y, c)
		}
	}
	town.plate.Menu = menu
	e.Style = "plate"
	e.Caption = "Go"
	if err := a.SetModScreens(nil, e); err != nil {
		t.Fatal(err)
	}
	run, _ := a.townEntries(f.modUI.dynamic.town, "town")
	if len(run.Controls) != 2 || run.Controls[1].Rect.Size() != image.Pt(80, rim.Dy()) {
		t.Fatal(run.Controls)
	}
	btn := a.entryButton(0, run.Controls[1].Rect, true, true)
	if btn.Face == nil || !btn.Face.Over || btn.Face.Sink != image.Pt(0, 1) || btn.ink() != plaqueCommandInk.Hover || !btn.sunk() {
		t.Fatal(btn)
	}
	pic := btn.Face.Pictures[plaqueRest].(*image.RGBA)
	if pic.RGBAAt(0, 0).A != 0 || pic.RGBAAt(5, 0).A != 255 || pic.RGBAAt(39, 12) != menu.RGBAAt(rim.Min.X+39, rim.Min.Y+12) || pic.RGBAAt(40, 12) != menu.RGBAAt(rim.Max.X-40, rim.Min.Y+12) {
		t.Fatal("carved ends")
	}
	long := strings.Repeat("W", 100)
	wide, tip := a.modPush("plate", long, "2", image.Rect(0, 0, 300, 60))
	if wide.Rect.Size() != rim.Size() || tip != long || len(wide.Face.Captions) != 2 {
		t.Fatal("plate caption", wide, tip)
	}
	outline, _ := a.modPush("frame", "Go", "", btn.Rect)
	if outline.Plate.A != 0 || outline.Face != nil {
		t.Fatal(outline)
	}
	town.plate.Menu = nil
	plain, _ := a.modPush("plate", "Go", "", btn.Rect)
	if plain.Plate != editShade || plain.Face != nil {
		t.Fatal(plain)
	}

	town.member = 1
	level := 3
	e.Fill = func(v modui.View) (modui.Row, error) {
		names := []string{"A", "B", "C"}
		if v.Hero.ID == 2 {
			names = names[:2]
		}
		values := []string{"1", "2", fmt.Sprint(level)}
		at := v.Local["skill"]
		if at >= len(names) {
			return modui.Row{}, errors.New("skill outside list")
		}
		return modui.Row{Kind: "room", Children: []modui.Row{
			{Kind: "panel", Rect: image.Rect(12, 12, 420, 290), Children: []modui.Row{{Kind: "list", ID: "skill", Labels: names, Values: values[:len(names)]}}},
			{Kind: "button", Style: "frame", ID: "raise", Label: names[at] + values[at]},
		}}, nil
	}
	e.Press = func(v modui.View, row modui.Row, i int, _ modui.Press) (modui.Row, error) {
		id := row.ID
		if id != "raise" || v.Local["skill"] != 2 {
			t.Fatal(id, v.Local)
		}
		level++
		return modui.Row{}, nil
	}
	if err := a.SetModScreens(nil, e); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessActivate("mod:trainer/room"); err != nil {
		t.Fatal(err)
	}
	selection := func(n int, command string) settingsControl {
		t.Helper()
		p := f.modPage()
		m := p.layout(a)
		if p.room == nil || len(m.controls) < 2 || m.controls[0].kind != settingsList || m.controls[0].list.Selection() != n || m.controls[1].label != command || p.room.view.Page.Panel.custom[0] == nil {
			t.Fatal("selection", n, command, f.msg, f.modUI.dynamic.view.Local)
		}
		return m.controls[0]
	}
	list := selection(0, "A1")
	if text := list.text(1, 180); !slices.Equal(list.box.Columns, []int{3, 1}) || text != "B\t2" {
		t.Fatal(text)
	}
	x, y, ok := a.nativeFrameToWindow(midOf(list.box.Row(1)))
	if !ok {
		t.Fatal("row position")
	}
	a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true}, atAt)
	selection(1, "B2")
	a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true}, atAt)
	a.step(appInput{Down: true}, atAt)
	selection(2, "C3")
	if err := a.HeadlessActivate("raise"); err != nil {
		t.Fatal(err)
	}
	selection(2, "C4")
	activate("next")
	selection(1, "B2")
	activate("previous")
	selection(1, "B2")
	a.step(appInput{Escape: true}, atAt)
	t.Run("list bars stay inside their columns", func(t *testing.T) {
		entry := e
		panel := image.Rect(0, 0, 464, 480)
		labels := []string{"A", "B", "C", "D", "E", "F", "G", "H"}
		list := func(id string, n int) modui.Row {
			return modui.Row{Kind: "list", ID: id, Labels: labels[:n], Max: 4}
		}
		entry.Fill = func(v modui.View) (modui.Row, error) {
			right := len(labels) - v.Local["left"]%2
			return modui.Row{Kind: "room", Children: []modui.Row{
				{Kind: "panel", Rect: panel, Children: []modui.Row{
					{Kind: "row", Children: []modui.Row{list("left", 8), list("right", right)}},
					list("edge", 8),
					{Kind: "row", Children: []modui.Row{list("full", 4), list("empty", 0)}},
				}},
			}}, nil
		}
		if err := a.SetModScreens(nil, entry); err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessActivate("mod:trainer/room"); err != nil {
			t.Fatal(err)
		}
		defer a.step(appInput{Escape: true}, atAt)
		controls := f.modPage().layout(a).controls
		body := (frameSpec{Kind: frameWindow, Rect: panel}).body().Inset(20)
		if len(controls) < 5 || controls[0].rect.Overlaps(controls[1].rect) || controls[2].rect.Max.X != body.Max.X {
			t.Fatal(controls)
		}
		current := func(i int) settingsControl { return f.modPage().layout(a).controls[i] }
		pointer := func(at image.Point) appInput {
			t.Helper()
			x, y, ok := a.nativeFrameToWindow(at)
			if !ok {
				t.Fatal(at)
			}
			return appInput{CursorX: x, CursorY: y}
		}
		click := func(at image.Point) {
			in := pointer(at)
			in.PrimaryPressed = true
			a.step(in, atAt)
			in.PrimaryPressed, in.PrimaryReleased = false, true
			a.step(in, atAt)
		}
		for i := range 5 {
			c := current(i)
			bar := c.box.Bar()
			if i >= 3 {
				if !bar.Empty() || c.box.Rect != c.rect {
					t.Fatal(i, c.box, c.rect)
				}
				continue
			}
			if bar.Empty() || !bar.In(body) || !bar.In(c.rect) || bar.Overlaps(c.box.Rect) {
				t.Fatal(i, bar, c.rect)
			}
			for range c.box.Rows {
				click(midOf(listBar(c.box, c.list).bottom()))
				c = current(i)
			}
			if top, _ := c.list.Visible(); top != 1 || f.modUI.dynamic.view.Local[c.row.ID] != c.box.Rows {
				t.Fatal(i, top, f.modUI.dynamic.view.Local)
			}
			click(midOf(c.box.Row(0)))
			c = current(i)
			if top, _ := c.list.Visible(); top != 1 || c.list.Selection() != 1 || f.modUI.dynamic.view.Local[c.row.ID] != 1 {
				t.Fatal(i, top, c.list.Selection(), f.modUI.dynamic.view.Local)
			}
			if i == 0 && current(1).list.Len() != 7 {
				t.Fatal("the neighbouring list did not shrink")
			}
			in := pointer(midOf(listBar(c.box, c.list).Thumb()))
			in.PrimaryPressed, in.Viewer.PrimaryDown = true, true
			a.step(in, atAt)
			last := c.list.Selection()
			for _, y := range []int{bar.Min.Y + bar.Dy()/2, bar.Min.Y + bar.Dy()*3/5, bar.Max.Y - 1} {
				in = pointer(image.Pt(midOf(bar).X, y))
				in.Viewer.PrimaryDown = true
				a.step(in, atAt)
				c = current(i)
				if got := c.list.Selection(); got <= last || f.modUI.dynamic.view.Local[c.row.ID] != got {
					t.Fatal("drag", i, last, got, f.modUI.dynamic.view.Local)
				}
				last = c.list.Selection()
			}
			in.Viewer.PrimaryDown, in.PrimaryReleased = false, true
			a.step(in, atAt)
		}
	})
	root := t.TempDir()
	dir := filepath.Join(root, "practice")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, src := range map[string]string{
		mod.ManifestName: "id='practice'\ntitle='Practice'\nversion='1'\napi=2\n",
		mod.SettingsName: "[show]\nscope='mod'\ntype='bool'\ndefault=false\n",
		modrt.EntryName: `def skills(v):
    if v.hero == None:
        return ui.room()
    if v.hero.id == 1:
        return ui.room(ui.panel((10,10),(430,300),ui.button("sword","Sword",on_press=leave),ui.button("bow","Bow",on_press=back)))
    return ui.room(ui.panel((10,10),(430,300),ui.heading("Magic"),ui.button("fire","Fire",on_press=again),ui.button("ice","Ice",on_press=show)))
def back(p):
    return ui.close()
def leave(p):
    ui.close()
def show(p):
    ui.set("show", True)
    ui.message("changed")
    ui.close()
    fail("after close")
def again(p):
    ui.close()
    ui.open(skills)
ui.entry("town","Skills",skills)
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mods, err := mod.Resolve(root, []string{"practice"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetModScreens(nil, result.Views...); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"sword", "bow", "ice"} {
		if err := a.HeadlessActivate("mod:practice/skills"); err != nil || !f.inModRoom() {
			t.Fatal(id, err, f.msg)
		}
		if id == "ice" {
			m := f.modPage().layout(a)
			m.focus.Select(1)
			activate("next")
			m = f.modPage().layout(a)
			at := m.focus.Selection()
			if at < 0 || at >= len(m.controls) || m.controls[at].row == nil || m.controls[at].row.ID != id {
				t.Fatal("focus after changing member", at, f.modUI.dynamic.focused)
			}
			a.step(appInput{Enter: true}, atAt)
			if town.value != 1 || !strings.Contains(f.msg, "changed") || !strings.Contains(f.msg, "after close") {
				t.Fatal("setting before close", town.value, f.msg)
			}
		} else if err := a.HeadlessActivate(id); err != nil {
			t.Fatal(id, err)
		}
		if a.Screen() != ScreenTown {
			t.Fatal(id, a.Screen(), f.msg)
		}
	}
	if err := a.HeadlessActivate("mod:practice/skills"); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessActivate("fire"); err != nil || !f.inModRoom() {
		t.Fatal("last open", err, f.msg)
	}
	a.step(appInput{Escape: true}, atAt)
	for _, kind := range []string{"window", "room"} {
		e.Fill = func(v modui.View) (modui.Row, error) {
			if kind == "window" && v.HasHero {
				return modui.Row{Kind: "window", Label: "OK"}, nil
			}
			return modui.Row{}, fmt.Errorf("broken %s", kind)
		}
		if err := a.SetModScreens(nil, e); err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessActivate("mod:trainer/room"); err != nil || !strings.Contains(a.HeadlessModMessage(), "broken "+kind) {
			t.Fatal(err, f.msg)
		}
	}
}
