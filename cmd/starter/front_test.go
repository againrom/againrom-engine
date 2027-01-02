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
	"againrom/pkg/locale"
	"againrom/pkg/pathdialog"
	"againrom/pkg/starterart"
)

// frontApp is a starter on its front page with a folder of each game named.
func frontApp(t *testing.T, games ...basepkg.Game) (*rig, *app) {
	t.Helper()
	t.Setenv(launch.AssetsEnv, "")
	text := "[bases]\n"
	r := newRig(t, "")
	delete(r.fakes.validRoots, r.root)
	for _, g := range games {
		root := filepath.Join(r.dir, "folder of "+string(g))
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		info := installinfo.Info{Language: "russian"}
		info.Base.Profile.Game = g
		r.fakes.validRoots[root] = info
		text += string(g) + " = " + root + "\n"
	}
	if err := os.WriteFile(r.ini, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp(r.ini, r.self, "windows", "0.1.0", r.fakes.deps())
	a.poll()
	return r, a
}

// clickOn clicks the item that does act and takes in what came of it.
func clickOn(t *testing.T, a *app, act action) {
	t.Helper()
	for _, it := range a.layout() {
		if it.act == act {
			a.click(it.rect.Min.Add(it.rect.Size().Div(2)))
			a.poll()
			return
		}
	}
	t.Fatalf("view %d has nothing that does %+v", a.view, act)
}

// frontInk is the place of a line on the page without the tails of its letters.
func frontInk(it item) image.Rectangle {
	half, x, size := int(it.word.letters(it.text, false).Width()/2), int(it.word.x), it.word.size
	return image.Rect(x-half, it.word.y-int(14*size)+1, x+half, it.word.y)
}

// TestFrontPageStates goes over every state of the front page: the folders of
// no game, of either and of both, their pictures read or not, the words in each
// language. In each the lines stand in the window clear of each other and every
// choice answers where it stands. The folder of a grey game leads to the next
// state, also when it holds the other game.
func TestFrontPageStates(t *testing.T) {
	all := basepkg.Games()[:frontGameCount]
	sets := [][]basepkg.Game{nil, {all[0]}, {all[1]}, all}
	page := func(set []basepkg.Game, read bool, lang string) (*rig, *app) {
		r, a := frontApp(t, set...)
		a.s.Language = lang
		for i := range a.front.pics {
			if art := &a.front.pics[i]; read && art.root != "" {
				art.logo, art.frame = image.NewRGBA(image.Rect(0, 0, 420, 190)), image.NewRGBA(image.Rect(0, 0, frontW, frontH))
			}
		}
		return r, a
	}
	for _, set := range sets {
		for _, read := range []bool{true, false} {
			for _, lang := range []string{"ru", "en"} {
				at := fmt.Sprintf("%v read %v %s", set, read, lang)
				_, a := page(set, read, lang)
				rest := starterart.Violet
				if len(set) == 1 && set[0] == all[1] {
					rest = starterart.Turquoise
				}
				for _, hot := range []struct {
					act  action
					glow starterart.Glow
				}{{action{aFrontGame, 0}, starterart.Violet}, {action{aFrontGame, 1}, starterart.Turquoise}, {action{}, rest}} {
					if a.heat(hot.act); a.glow() != hot.glow {
						t.Errorf("%s: the light is %v with %+v under the pointer", at, a.glow(), hot.act)
					}
				}
				lines, titles := []item{}, 0
				for _, it := range a.layout() {
					if !it.rect.In(image.Rect(0, 0, frontW, frontH)) {
						t.Errorf("%s: %q stands at %v", at, it.text, it.rect)
					}
					if it.kind == iLogo {
						titles++
					}
					if it.kind != iWord {
						continue
					}
					for _, o := range lines {
						if frontInk(o).Overlaps(frontInk(it)) {
							t.Errorf("%s: %q at %v lies on %q at %v", at, it.text, frontInk(it), o.text, frontInk(o))
						}
					}
					lines = append(lines, it)
				}
				if read && titles != len(set) || !read && titles != 0 {
					t.Errorf("%s: %d logos", at, titles)
				}
				want := len(frontRows) + frontGameCount + len(locale.All())
				for _, row := range frontRows {
					if len(set) == 0 && row.games {
						want-- // grey: no choice
					}
				}
				if a.render(); len(a.choices()) != want {
					t.Errorf("%s: choices %v", at, a.choices())
				}
				for _, act := range a.choices() {
					r, a := page(set, read, lang)
					asked := ""
					a.deps.pathDialog = func(req pathdialog.Request) (pathdialog.Result, error) {
						asked = req.Title
						return pathdialog.Result{Cancelled: true}, nil
					}
					clickOn(t, a, act)
					a.pollFolderDialog()
					none, ok := len(set) == 0, false
					switch act.kind {
					case aFrontGame:
						if slices.Contains(set, all[act.i]) {
							ok = len(r.fakes.started) == 1
						} else {
							ok = asked == caption(lang, cNameTheFolder, caption(lang, frontGames[act.i].name))
						}
					case aFrontMods, aFrontMissions:
						ok = !none && a.view == map[actionKind]viewKind{aFrontMods: viewMods, aFrontMissions: viewMissions}[act.kind]
					case aFrontEditor:
						ok = !none && len(r.fakes.started) == 1
					case aFrontSettings:
						ok = a.view == viewSettings
					case aLanguage:
						ok = a.lang() == locale.All()[act.i].Code
					case aExit:
						ok = a.closing
					}
					if !ok {
						t.Errorf("%s: a click on %+v left view %d, %q, asked %q and started %v", at, act, a.view, a.status, asked, r.fakes.started)
					}
				}
			}
		}
		for i, asked := range all {
			for given, game := range all {
				if slices.Contains(set, asked) {
					continue
				}
				r, a := page(set, false, "en")
				root := filepath.Join(r.dir, "a new folder")
				if err := os.MkdirAll(root, 0o755); err != nil {
					t.Fatal(err)
				}
				info := installinfo.Info{Language: "russian"}
				info.Base.Profile.Game = game
				r.fakes.validRoots[root] = info
				a.deps.pathDialog = func(pathdialog.Request) (pathdialog.Result, error) { return pathdialog.Result{Path: root}, nil }
				clickOn(t, a, action{aFrontGame, i})
				a.pollFolderDialog()
				again := newApp(r.ini, r.self, "windows", "0.1.0", r.fakes.deps())
				told := a.status == caption("en", cFolderOther, caption("en", frontGames[given].name))
				if b, ok := again.gameBase(given); !ok || b.Path != root || a.view != viewFront || told != (given != i) {
					t.Errorf("%v, asked for %s and given %s: the next starter has %v, this one says %q", set, asked, game, again.s.Bases, a.status)
				}
			}
		}
	}
}

// TestFrontPageChoices goes through what follows a click: a logo starts its own
// game and one click opens the editor, with no question; a folder that is no game
// is refused in full. The language pair changes the words alone, and starter.ini
// keeps it.
func TestFrontPageChoices(t *testing.T) {
	first, second := basepkg.GameROM1, basepkg.GameROM2
	last := func(r *rig) string {
		if n := len(r.fakes.started); n > 0 {
			return strings.Join(r.fakes.started[n-1], " ")
		}
		return ""
	}

	r, a := frontApp(t, first, second)
	if a.view != viewFront || len(a.s.Mods[0].On) != 0 {
		t.Fatalf("a new starter opens view %d with mods %v on", a.view, a.s.Mods)
	}
	for i, g := range []basepkg.Game{first, second} {
		a.launched(false)
		clickOn(t, a, action{aFrontGame, i})
		if got := last(r); !strings.Contains(got, "folder of "+string(g)) || strings.Contains(got, " -editor ") {
			t.Fatalf("the logo of %s started %q", g, got)
		}
	}
	started := len(r.fakes.started)
	selected := a.selected()
	a.launched(false)
	clickOn(t, a, action{kind: aFrontEditor})
	if got := last(r); len(r.fakes.started) != started+1 || !strings.Contains(got, "folder of "+string(second)) || !strings.Contains(got, " -editor ") || a.selected() != selected {
		t.Fatalf("with two games one click started %q and selected %v", got, a.selected())
	}
	// The selected folder is gone: the editor starts over the other game's.
	delete(r.fakes.validRoots, selected.Path)
	a.launched(false)
	clickOn(t, a, action{kind: aFrontEditor})
	if got := last(r); !strings.Contains(got, "folder of "+string(first)) || !strings.Contains(got, " -editor ") || a.message() != nil {
		t.Fatalf("with one of two folders left the editor started %q and the page says %q", got, a.message())
	}
	a.launched(false)
	clickOn(t, a, action{aFrontGame, 0})
	clickOn(t, a, action{kind: aLanguage})
	if !containsText(a, caption("en", cFrontMods)) || a.baseLang(a.selected()) != "ru" {
		t.Fatalf("English words show %q over a base of %q", texts(a), a.baseLang(a.selected()))
	}
	if again := newApp(r.ini, r.self, "windows", "0.1.0", r.fakes.deps()); again.lang() != "en" {
		t.Fatalf("the next starter speaks %q", again.lang())
	}
	clickOn(t, a, action{kind: aFrontSettings})
	if !containsText(a, caption("en", cAllSettings)) || a.view != viewSettings {
		t.Fatalf("the settings show %q", texts(a))
	}
	if a.escape(); a.view != viewFront {
		t.Fatalf("Escape goes from the settings to view %d", a.view)
	}

	r, a = frontApp(t, second)
	clickOn(t, a, action{kind: aFrontEditor})
	if got := last(r); !strings.Contains(got, "folder of "+string(second)) || !strings.Contains(got, " -editor ") {
		t.Fatalf("with one game the editor started %q", got)
	}
	asked, chosen := pathdialog.Request{}, filepath.Join(r.dir, "nothing here")
	a.deps.pathDialog = func(req pathdialog.Request) (pathdialog.Result, error) {
		asked = req
		return pathdialog.Result{Path: chosen}, nil
	}
	if err := os.MkdirAll(chosen, 0o755); err != nil {
		t.Fatal(err)
	}
	clickOn(t, a, action{aFrontGame, 0})
	a.pollFolderDialog()
	if name := caption("ru", cNameFirst); !strings.Contains(asked.Title, name) || len(a.s.Bases) != 1 || a.message() == nil {
		t.Fatalf("a grey game asked %q, took %v and says %q", asked.Title, a.s.Bases, a.message())
	}
	a.enter() // on the game the message hides
	if a.message() != nil || len(r.fakes.started) != 1 {
		t.Fatalf("Enter leaves %q and started %v", a.message(), r.fakes.started)
	}

	// A first start speaks the language of the computer and takes the folder it
	// found with a click.
	r, _ = frontApp(t)
	speaks := r.fakes.deps()
	speaks.speaks = func() string { return "ru" }
	r.fakes.validRoots[r.root] = installinfo.Info{Language: "russian"}
	t.Setenv(launch.AssetsEnv, r.root)
	a = newApp(r.ini, r.self, "windows", "0.1.0", speaks)
	if !containsText(a, caption("ru", cClickTake)) || !containsText(a, caption("ru", cClickName)) {
		t.Fatalf("without a folder the page shows %q", texts(a))
	}
	if clickOn(t, a, action{aFrontGame, 0}); a.games() != 1 {
		t.Fatalf("the found folder gave %v", a.s.Bases)
	}
}
