package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/formats/a2c"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// Rename edits the clan in the selected row: Enter stores it, a number after a
// colon is cut off and stored in its own byte, Escape stores nothing, and every
// other byte of the file stays.
func TestRenameEditsTheClanInTheListRow(t *testing.T) {
	c := sessionCases()[1]
	stored, err := a2c.Read(c.record(t))
	if err != nil {
		t.Fatal(err)
	}
	stored.A.Name, stored.A.Rest = []byte("Sto\xffd|Old"), [7]byte{3, 2, 4, 7, 9, 8, 6}
	for i := range stored.Hotkeys {
		stored.Hotkeys[i] = byte(i)
	}
	record := func(*testing.T) []byte {
		b, err := a2c.Write(stored)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	c.record = record
	_, app, dir := sessionApp(t, c)
	// The list is ordered by the files' times, so a kept time keeps the row.
	place := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, c.file), place, place); err != nil {
		t.Fatal(err)
	}
	profile, _ := base.Find(base.ROM2EN)
	l, board := GeneratorDescription(profile), image.NewRGBA(image.Rect(0, 0, 4, 4))
	app.SetCharacterPage(ui.CharacterPage{New: "New", Delete: true, Frame: &ui.CharacterFrame{
		Art: &ui.ChargenPresentation{Layout: l, Font: missionFont(), LoaderPlate: board, LoaderColumn: board}, Words: [8]string{2: "Rename"}}})
	app.OpenCharacters()

	r := l.Detail.Commands[2].Rect.Rectangle()
	x, y, ok := app.HeadlessNativePoint(r.Min.Add(r.Size().Div(2)))
	if !ok {
		t.Fatalf("the Rename plaque %v is not in the window", r)
	}
	for _, step := range []struct {
		name   string
		erase  int
		typed  string
		key    string
		clan   string
		number byte
	}{
		{"a clan and a number", 3, "New:12", "enter", "|New", 12},
		{"cancel", 1, "x:3", "escape", "|New", 12},
		{"no colon keeps the number", 0, " one", "enter", "|New one", 12},
		{"the field stops at the name's bytes", 7, strings.Repeat("w", 40) + ":16", "enter", "|" + strings.Repeat("w", 25), 16},
		{"a number past 16", 25, "Z:17", "enter", "|Z", 0},
		{"no clan", 1, ":1", "enter", "", 1},
	} {
		// The right press keeps this click and the one before from pairing.
		for _, edge := range []string{"right-press", "right-release", "press", "release"} {
			if err := app.HeadlessPointer(edge, x, y); err != nil {
				t.Fatal(err)
			}
		}
		for range step.erase {
			if err := app.HeadlessType("", true); err != nil {
				t.Fatal(err)
			}
		}
		if err := app.HeadlessType(step.typed, false); err != nil {
			t.Fatal(err)
		}
		sessionKey(t, app, step.key)
		stored.A.Name, stored.A.Rest[3] = []byte("Sto\xffd"+step.clan), step.number
		got, err := os.ReadFile(filepath.Join(dir, c.file))
		if err != nil {
			t.Fatal(err)
		}
		if want := record(t); !bytes.Equal(got, want) {
			g, _ := a2c.Read(got)
			t.Fatalf("%s: the file holds %q, A %x; want %q, A %x and no other change: %s",
				step.name, g.A.Name, g.A.Rest, stored.A.Name, stored.A.Rest, app.HeadlessMessage())
		}
		if info, err := os.Stat(filepath.Join(dir, c.file)); err != nil || !info.ModTime().Equal(place) {
			t.Fatalf("%s: the row lost its place in the list: %v", step.name, err)
		}
		if rows := app.HeadlessRows(); !app.CharacterList() || app.HeadlessListSelection() != 0 || !strings.HasSuffix(rows[0].Text, "d"+step.clan) {
			t.Fatalf("%s: list %v row %d of %+v", step.name, app.CharacterList(), app.HeadlessListSelection(), rows)
		}
	}
	// The closed field gives the list its keys again.
	sessionKey(t, app, "down")
	if app.HeadlessListSelection() != 1 {
		t.Fatal("the list takes no key after Rename")
	}
}

// Each end of a network game opens the page of the player's side: Change Map
// and a won map the map choice for the host and Create or Join Game for the
// joined player, the exit the main menu, a host gone Create or Join Game. The
// character is written, and a refused write is told once before the page. The
// two whose map ends for a map choice are asked instead: a refused retry asks
// again, and leaving without saving opens Create or Join Game.
func TestEachEndOfANetworkGameOpensItsPage(t *testing.T) {
	c := sessionEndCases()[1]
	const onMap, menu, choice, window = "map", "main menu", "map choice", "Create or Join Game"
	page := func(app *ui.App) string {
		box, open := app.HeadlessConnection()
		_, chooses := app.HeadlessMapChoice()
		switch {
		case app.Screen() == ui.ScreenMenu:
			return menu
		case open && app.CharacterList() && len(box.Heads) == 2 && len(box.Players) == 0:
			return window
		case chooses:
			return choice
		case app.Screen() == ui.ScreenMap:
			return onMap
		}
		return app.Screen().String()
	}
	for _, tc := range []struct {
		name  string
		peer  int
		end   func(*testing.T, *FrontEnd, *ui.App)
		pages [2]string
	}{
		{"joined player changes map", 1, sessionChangeMap, [2]string{onMap, window}},
		{"joined player wins", 1, sessionWin, [2]string{onMap, window}},
		{"joined player exits", 1, sessionExit, [2]string{onMap, menu}},
		{"host changes map", 0, sessionChangeMap, [2]string{choice, choice}},
		{"host wins", 0, sessionWin, [2]string{choice, choice}},
		{"host exits", 0, sessionExit, [2]string{menu, window}},
		{"lost link", 0, func(t *testing.T, f *FrontEnd, _ *ui.App) {
			_ = f.live.lockstep.transport.Close()
		}, [2]string{onMap, window}},
	} {
		for _, refused := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, write refused %v", tc.name, refused), func(t *testing.T) {
				s := newRulesSession(t, c, [2]string{})
				maps := t.TempDir()
				for _, name := range []string{"arena.alm", c.mapAt} {
					if err := os.WriteFile(filepath.Join(maps, name), c.mapB(t), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				loose, err := vfs.Open(nil, []string{maps})
				if err != nil {
					t.Fatal(err)
				}
				dm, err := DirMaps(maps, loose)
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range s.f {
					f.Maps = BuildMapList(dm, nil)
				}
				if at := slices.IndexFunc(s.f[0].Maps, func(e MapEntry) bool { return e.Source == c.mapAt }); at != 1 {
					t.Fatalf("setup: the map just played is row %d", at)
				}
				host, joinSlot := s.f[0].live, s.f[1].live.localSlot
				var purse [2]uint32
				var before [2][]byte
				for i, f := range s.f {
					if !host.world.CheatAddGold(f.live.localSlot, 50) || !s.f[1].live.world.CheatAddGold(f.live.localSlot, 50) {
						t.Fatal("setup refused the purse")
					}
					purse[i] = f.live.world.Purse(f.live.localSlot)
					path := filepath.Join(s.dir[i], c.file)
					b, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if before[i] = b; refused {
						// One of the two stops the replacement on each system.
						t.Cleanup(func() { _, _ = os.Chmod(path, 0o600), os.Chmod(s.dir[i], 0o700) })
						if err := errors.Join(os.Chmod(path, 0o400), os.Chmod(s.dir[i], 0o500)); err != nil {
							t.Fatal(err)
						}
					}
				}
				var told [2]string
				var asked [2]int
				pages := tc.pages
				for i := range pages {
					if refused && pages[i] == choice {
						pages[i] = window
					}
				}
				tc.end(t, s.f[tc.peer], s.app[tc.peer])
				s.step(t, "the pages", func() bool {
					// The joined player's notice names why the game ended.
					if tc.peer == 0 && s.app[1].HeadlessNoticeOpen() {
						sessionKey(t, s.app[1], "enter")
					}
					for i, app := range s.app {
						if w, open := app.HeadlessModMismatch(); open {
							told[i] += strings.Join(w.Rows, "\n")
							sessionKey(t, app, "enter")
						}
						if app.Screen() != ui.ScreenMap || s.f[i].live == nil {
							continue
						}
						d, open := s.f[i].live.view.ShownDialogue()
						if !open || len(d.Replies) != 2 {
							continue
						}
						if asked[i]++; asked[i] == 1 {
							told[i] += d.Text
							sessionKey(t, app, "enter")
						} else if err := app.HeadlessActivate(d.Replies[1]); err != nil {
							t.Fatal(err)
						}
					}
					return page(s.app[0]) == pages[0] && page(s.app[1]) == pages[1]
				})
				for i, app := range s.app {
					left := pages[i] != onMap
					if want := map[bool]int{true: 2}[pages[i] != tc.pages[i]]; asked[i] != want {
						t.Errorf("peer %d was asked to retry %d times, want %d", i, asked[i], want)
					}
					if strings.Count(told[i], "was not written") != map[bool]int{true: 1}[left && refused] || !refused && told[i] != "" {
						t.Errorf("peer %d was told %q", i, told[i])
					}
					b, err := os.ReadFile(filepath.Join(s.dir[i], c.file))
					if err != nil {
						t.Fatal(err)
					}
					if file, err := a2c.Read(b); err != nil || left && !refused && file.E.Money != purse[i] || refused && !bytes.Equal(b, before[i]) {
						t.Errorf("peer %d's file holds money %d (%v), want %d", i, file.E.Money, err, purse[i])
					}
					if pages[i] == choice && (app.HeadlessListSelection() != 0 || len(app.HeadlessRows()) != 2) {
						t.Errorf("peer %d's map choice stands on row %d of %d, want the first of 2", i, app.HeadlessListSelection(), len(app.HeadlessRows()))
					}
				}
				if tc.pages[0] == onMap {
					s.step(t, "the host playing on", func() bool {
						if tc.name == "lost link" {
							return host.world.PlayerLeaving(joinSlot) && unitsOf(host.world, joinSlot) != 0
						}
						return unitsOf(host.world, joinSlot) == 0
					})
					if s.f[0].live != host || host.lockstep.end != SessionPlaying {
						t.Errorf("the host's game ended with the joined player's: %d", host.lockstep.end)
					}
				}
			})
		}
	}
}
