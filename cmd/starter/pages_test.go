package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	basepkg "againrom/pkg/base"
	"againrom/pkg/installinfo"
	"againrom/pkg/launch"
)

// TestPagesInEveryState goes over every page on the sheet: the folders of no
// game, of either and of both, the sheet of a game or the starter's own, the
// words in each language, long names and more rows than fit. In each the lines
// stand on the sheet clear of each other, every choice answers where it stands,
// and the seal and Escape lead one page back. Every setting has a line that says
// what it does.
func TestPagesInEveryState(t *testing.T) {
	all := basepkg.Games()[:frontGameCount]
	long := strings.Repeat("a rather long name of its own ", 5)
	pages := []struct {
		name string
		show func(a *app)
	}{
		{"mods", func(a *app) { a.showGames(viewMods) }},
		{"the end of the mods", func(a *app) { a.showGames(viewMods); a.wheel(99) }},
		{"the other mods", func(a *app) { a.showGames(viewMods); a.tab = 1 - a.tab }},
		{"missions", func(a *app) { a.showGames(viewMissions) }},
		{"mod settings", func(a *app) { a.showGames(viewMods); a.setUp(1) }},
		{"check", func(a *app) { a.showGames(viewCheck); a.check(); a.poll() }},
		{"settings", func(a *app) { a.setView(viewSettings) }},
		{"game settings", func(a *app) { onTab(a, 0) }},
		{"advanced settings", func(a *app) { onTab(a, 1) }},
		{"starter settings", func(a *app) { onTab(a, 2) }},
		{"about", func(a *app) { a.setView(viewAbout) }},
		{"a typed path", func(a *app) { a.setView(viewSettings); a.open(fFolder0); a.typed(long) }},
		{"a crash", func(a *app) {
			a.setView(viewSettings)
			a.showFailure("exit status 2\n" + filepath.Join(long, "crash-starter-2026-01-02-030405.txt"))
		}},
	}
	sheet := image.Rect(76, 58, 572, 424)
	explained := map[string]bool{}
	for _, set := range [][]basepkg.Game{nil, {all[0]}, {all[1]}, all} {
		for _, read := range []bool{true, false} {
			for _, lang := range []string{"ru", "en"} {
				r, a := frontApp(t, set...)
				a.s.Language = lang
				for i := range 6 {
					id := fmt.Sprintf("m%d", i)
					writeMissionMod(t, filepath.Join(r.dir, "mods"), id, i)
					writeModFiles(t, filepath.Join(r.dir, "mods", id), map[string]string{
						"mod.toml":      fmt.Sprintf("id = %q\ntitle = %q\nversion = \"1.0\"\ndescription = %q\napplies-to = [\"common\"]\nrequires = [\"%s\"]\n", id, long, long, strings.Repeat("m9", i%2)+strings.Repeat("m0", 1-i%2)),
						"settings.toml": manySettings,
					})
					a.s.Mods[0].On, a.s.Mods[1].On = append(a.s.Mods[0].On, id), append(a.s.Mods[1].On, id)
				}
				a.rescan()
				if read && len(set) > 0 {
					a.front.pics[0].sheet = image.NewRGBA(image.Rect(0, 0, frontW, frontH))
				}
				for _, page := range pages {
					at := fmt.Sprintf("%v read %v %s, %s", set, read, lang, page.name)
					page.show(a)
					a.render()
					var words []item
					for _, it := range a.layout() {
						if a.view == viewAllSettings && it.tip != "" {
							explained[it.text] = true
						}
						if it.kind != iWord || it.act == backTo && it.text == "○" {
							continue
						}
						if a.view == viewAllSettings && it.word.y < tipY && it.word.y > tipY-26 {
							t.Errorf("%s: %q at %d stands less than a row above the line under the page at %d", at, it.text, it.word.y, tipY)
						}
						if ink := frontInk(it); !ink.In(sheet) {
							t.Errorf("%s: %q leaves the sheet at %v", at, it.text, ink)
						}
						for _, o := range words {
							if frontInk(o).Overlaps(frontInk(it)) && !(it.text == "✓" || it.text == "●") {
								t.Errorf("%s: %q at %v lies on %q at %v", at, it.text, frontInk(it), o.text, frontInk(o))
							}
						}
						words = append(words, it)
					}
					for _, act := range a.choices() {
						var there action
						for _, it := range a.layout() {
							if it.act == act {
								middle := it.rect.Min.Add(it.rect.Size().Div(2))
								for _, o := range a.layout() {
									if o.act.kind != aNone && middle.In(o.rect) {
										there = o.act
									}
								}
								break
							}
						}
						if there != act {
							t.Errorf("%s: a click on %+v does %+v", at, act, there)
						}
					}
					view := a.view
					for a.focus != fNone || a.message() != nil {
						a.escape()
					}
					a.escape()
					if up := a.view; up != pageUp[view] {
						t.Errorf("%s: Escape leads to view %v", at, up)
					}
					page.show(a)
					a.front.noted = true
					a.focus = fNone
					if do(t, a, backTo); a.view != pageUp[view] {
						t.Errorf("%s: the seal leads to view %v", at, a.view)
					}
				}
			}
		}
	}
	for _, st := range launch.Settings {
		if a := (&app{}); !explained[a.labelText(st, viewOf(st.Key))] {
			t.Errorf("no page explains %s", st.Key)
		}
	}
	lostAmongSeveral(t, all)
}

// lostAmongSeveral: a gone folder among several, the keys, a late click and
// a closing window.
func lostAmongSeveral(t *testing.T, all []basepkg.Game) {
	r, a := frontApp(t, all...)
	first := a.s.Bases[0].Path
	for _, name := range []string{"gone", "third"} {
		root := filepath.Join(r.dir, name)
		writeModFiles(t, root, map[string]string{"file": ""})
		r.fakes.validRoots[root] = r.fakes.validRoots[first]
		a.takeFolder(filepath.ToSlash(root) + "/")
	}
	lost, third := a.s.Bases[2].Path, a.s.Bases[3].Path
	a.selectBase(a.s.Bases[0].Key)
	delete(r.fakes.validRoots, lost)
	if err := os.RemoveAll(lost); err != nil {
		t.Fatal(err)
	}
	a.setView(viewSettings)
	looks, inspect := 0, a.deps.inspect
	a.deps.inspect = func(root string) installinfo.Info { looks++; return inspect(root) }
	for x := range 64 {
		a.point(image.Pt(x*10, 137))
		a.render()
	}
	a.open(fFolder0)
	a.typed("x")
	a.render()
	if looks != 0 {
		t.Errorf("drawing read a folder %d times", looks)
	}
	a.escape()
	next := func() {
		for _, act := range a.choices() {
			if act.kind == aSelectBase {
				do(t, a, act)
				return
			}
		}
		t.Fatal("no link to the next folder")
	}
	for _, want := range []struct{ shown, chosen string }{{lost, first}, {third, third}, {first, first}, {lost, first}} {
		next()
		b, _ := a.shownFolder(0)
		if b.Path != want.shown || a.selected().Path != want.chosen {
			t.Fatalf("shown %s chosen %s, want %+v", b.Path, a.selected().Path, want)
		}
	}
	word := a.errText(folderProblem(a.infos[lost]))
	if !slices.ContainsFunc(a.layout(), func(it item) bool { return it.tip == strings.Join(a.answer(lost, a.infos[lost]), " ") }) {
		t.Errorf("no word %q on the gone folder: %q", word, texts(a))
	}
	a.takeFolder(first)
	if len(a.s.Bases) != 4 {
		t.Fatalf("naming a folder left %v", a.s.Bases)
	}
	next()
	do(t, a, action{aRemoveBase, 2})
	if b, _ := a.shownFolder(0); len(a.s.Bases) != 3 || a.s.hasPath(lost) || b.Path != first {
		t.Errorf("remove left %v", a.s.Bases)
	}

	onTab(a, 1)
	seen := map[action]bool{}
	for range a.choices() {
		a.step(1)
		seen[a.front.hot] = true
	}
	if len(seen) != len(a.choices()) {
		t.Errorf("Tab reaches %d of %d", len(seen), len(a.choices()))
	}
	for i := range 6 {
		writeModFolder(t, filepath.Join(r.dir, "mods"), fmt.Sprintf("m%d", i), goodMod(fmt.Sprintf("m%d", i)))
	}
	a.rescan()
	a.showGames(viewMods)
	for a.front.hot != (action{aToggleMod, 5}) {
		a.step(1)
	}
	a.enter()
	a.enter()
	if len(a.s.Mods[0].On) != 0 {
		t.Errorf("a second Enter left %q on", a.s.Mods[0].On)
	}
	a.enter()
	a.typed("x")
	a.open(fModsDir)
	a.draft = filepath.Join(r.dir, "empty")
	clickOn(t, a, action{aToggleMod, 0})
	if len(a.s.Mods[0].On) != 1 {
		t.Errorf("a click on a row that left ticked %q", a.s.Mods[0].On)
	}

	onTab(a, 1)
	a.open(fShopStockMultiplier)
	a.typed("0000")
	if a.mayClose() || a.message() == nil || !a.mayClose() {
		t.Error("a refused value was closed without a word")
	}
	a.setView(viewSettings)
	a.open(fVolume)
	a.typed("40")
	if !a.mayClose() || !strings.Contains(string(mustRead(t, r.ini)), "volume = 40") {
		t.Error("closing lost a typed value")
	}
}

// TestFoldersKeepTheirGameAndTheirOldSpelling: a folder seen as a game keeps
// that game when its disk is off, a folder typed again with a slash and a "."
// part is not added twice, and a folder never seen stays with the first game.
func TestFoldersKeepTheirGameAndTheirOldSpelling(t *testing.T) {
	all := basepkg.Games()[:frontGameCount]
	r, a := frontApp(t, all[1])
	first := a.s.Bases[0]
	root := filepath.Join(r.dir, "second copy")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	r.fakes.validRoots[root] = r.fakes.validRoots[first.Path]
	a.takeFolder(root)
	a.keep()
	other := a.s.Bases[len(a.s.Bases)-1]
	if other.Key == first.Key || a.gameIndex(other) != 1 {
		t.Fatalf("the second folder of the second game is %+v", other)
	}
	a.selectBase(first.Key)
	a.keep()
	n := len(a.s.Bases)
	a.takeFolder(filepath.ToSlash(other.Path) + "/./")
	if len(a.s.Bases) != n || a.s.Bases[n-1].Path != other.Path {
		t.Fatalf("the same folder was added again: %+v", a.s.Bases)
	}
	delete(r.fakes.validRoots, other.Path)
	if err := os.RemoveAll(other.Path); err != nil {
		t.Fatal(err)
	}
	b := newApp(r.ini, r.self, "windows", "0.1.0", r.fakes.deps())
	lost := base{Key: other.Key, Path: other.Path}
	if b.gameIndex(lost) != 1 || len(b.gameFolders(1)) != 2 || len(b.gameFolders(0)) != 0 {
		t.Fatalf("a folder whose disk is off is listed as game %d: %+v", b.gameIndex(lost), b.gameFolders(1))
	}
	unseen := base{Key: "unseen", Path: filepath.Join(r.dir, "unseen")}
	if b.gameIndex(unseen) != 0 {
		t.Fatalf("a folder never seen is game %d", b.gameIndex(unseen))
	}
	var s settings
	old := filepath.Join(r.dir, "old") + string(filepath.Separator)
	s.addBase(old)
	if key := s.addBase(filepath.Clean(old)); key != "old" || len(s.Bases) != 1 || s.Bases[0].Path != old {
		t.Fatalf("an old spelling changed: %+v", s.Bases)
	}
}

// TestTypedNumber types numbers into the one kind of field every number has. One
// within its range is taken with Enter and with a click elsewhere, one outside
// stays open and the page tells the range, Escape brings the old one back, and
// the signs beside the field step it.
func TestTypedNumber(t *testing.T) {
	_, a := panelRig(t, "")
	cap := func() string { v, _ := a.s.modValue("skill-cap", "skill_cap"); return v }
	for _, f := range []struct {
		id        fieldID
		value     func() string
		show      func()
		good, bad string
		told      string
		up, down  string // one step from good
	}{
		{fVolume, func() string { return a.s.Volume }, func() { a.setView(viewSettings) }, "40", "101", "A whole number from 0 to 100, or empty.", "50", "30"},
		{fMission, func() string { return a.s.Mission }, func() { onTab(a, 1) }, "1", "0", "A whole number, 1 or more, or empty.", "2", ""},
		{fShopStockMultiplier, func() string { return a.s.ShopStockMultiplier }, func() { onTab(a, 1) }, "1000", "1001", "A whole number from 1 to 1000.", "1000", "999"},
		{fSetting0, cap, func() { a.setView(viewModSettings) }, "120", "99", "A whole number from 100 to 150.", "121", "119"},
	} {
		f.show()
		for _, bad := range []string{f.bad, "1x", "-5"} {
			before := f.value()
			typeInto(t, a, f.id, bad)
			a.enter()
			a.click(image.Pt(1, 1))
			if a.step(1); a.focus != f.id || f.value() != before || !containsText(a, f.told) {
				t.Errorf("%s: focus %v, value %q, the page shows %q", bad, a.focus, f.value(), texts(a))
			}
			if a.escape(); a.focus != fNone || f.value() != before {
				t.Errorf("Escape from %s left %q", bad, f.value())
			}
		}
		typeInto(t, a, f.id, f.good)
		if a.enter(); f.value() != f.good || a.focus != fNone {
			t.Errorf("Enter left %q, want %q", f.value(), f.good)
		}
		do(t, a, action{aUp, int(f.id)})
		if f.value() != f.up {
			t.Errorf("up from %s is %q, want %q", f.good, f.value(), f.up)
		}
		typeInto(t, a, f.id, f.good)
		if a.click(image.Pt(1, 1)); f.value() != f.good || a.focus != fNone {
			t.Errorf("a click elsewhere left %q, want %q", f.value(), f.good)
		}
		if do(t, a, action{aDown, int(f.id)}); f.value() != f.down {
			t.Errorf("down from %s is %q, want %q", f.good, f.value(), f.down)
		}
	}
}
