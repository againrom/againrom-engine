package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"againrom/pkg/random"
	"againrom/pkg/words"
)

func TestServerWaitsForCharacterChoiceAndShowsAddressFailure(t *testing.T) {
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			a.flow.menuFont = gameMenuTestFont()
			calls := &characterStoreCalls{}
			files := fakeCharacterFiles(calls)
			files.New = func() *ChargenEntry {
				return &ChargenEntry{Model: NewChargen(chargenNamedSetup()), Begin: func(res ChargenResult) (MapOpener, error) {
					calls.rows = append(calls.rows, SaveEntry{Name: "b.chr", Label: res.Name})
					return nil, nil
				}}
			}
			var asked, kept string
			files.Maps = func(character string) []MapChoiceItem {
				asked = character
				return []MapChoiceItem{{Source: "m.alm", Row: PickerRow{Text: "Map", Choosable: true}}}
			}
			files.Enter = func(string, string) (MapOpener, error) { return nil, nil }
			files.KeepAddress = func(address string) error {
				kept = address
				return fmt.Errorf("cannot save address")
			}
			a.SetCharacterFiles(files)
			a.flow.openCharacters(true)
			enter := func() {
				t.Helper()
				if err := a.HeadlessKey("enter"); err != nil {
					t.Fatal(err)
				}
			}
			enter()
			calls.rows = []SaveEntry{{Name: "a.chr", Label: "Other"}}
			acceptChargen(t, a)
			if _, open := a.HeadlessConnection(); open || !a.CharacterList() || !slices.Equal(rowTexts(a), []string{"Other", "Hero", "New Character"}) {
				t.Fatalf("connection open %v with rows %q, want both characters available for selection", open, rowTexts(a))
			}
			if err := a.HeadlessKey("up"); err != nil {
				t.Fatal(err)
			}
			enter()
			enter()
			if err := a.HeadlessType("host", false); err != nil {
				t.Fatal(err)
			}
			enter()
			if asked != "b.chr" || kept != "host" || a.flow.loadUI.connect.address != kept || !slices.Equal(rowTexts(a), []string{"Map"}) {
				t.Fatalf("maps for %q at %q, tried to save %q, rows %q", asked, a.flow.loadUI.connect.address, kept, rowTexts(a))
			}
			if got := a.HeadlessMessage(); got != "cannot save address" {
				t.Fatalf("map page message = %q, want address failure", got)
			}
		})
	}
}

// noticeCornerClear is the side of a window's corner ornament an answer
// must stay clear of.
const noticeCornerClear = 36

// clickConnectionAnswer presses and releases the open box's answer i.
func clickConnectionAnswer(t *testing.T, a *App, i int, now time.Time) {
	t.Helper()
	l := a.flow.loadUI.connect.run.layout(a.flow.menuFont, a.flow.loadPage().Panel)
	if i >= len(l.Answers) {
		t.Fatalf("answer %d of %d", i, len(l.Answers))
	}
	r := l.Answers[i]
	x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Size().Div(2)))
	if !ok {
		t.Fatalf("answer %d at %v is not in the window", i, r)
	}
	a.step(appInput{CursorX: x, CursorY: y}, now)
	clickAt(a, now, image.Pt(x, y))
}

// Accept on a character row, and the new character's Accept, open Select
// Connection over the character page with the one protocol row. Ok goes on to
// TCP/IP Settings, whose field keeps its text, then to Create or Join Game,
// whose two lists are empty; Games and Join change nothing, Create opens the
// character's map choice. Cancel and Escape go one box back each time, and
// Select Connection's goes back to the character page.
func TestConnectionBoxesLeadFromAcceptToTheMapChoice(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			a.flow.menuFont = gameMenuTestFont()
			calls := &characterStoreCalls{rows: []SaveEntry{{Name: "b.chr", Label: "Beta"}}}
			files := fakeCharacterFiles(calls)
			var asked []string
			files.Maps = func(character string) []MapChoiceItem {
				asked = append(asked, character)
				return []MapChoiceItem{{Source: "m.alm", Row: PickerRow{Text: "Map", Choosable: true}}}
			}
			files.Enter = func(string, string) (MapOpener, error) { return nil, fmt.Errorf("no map") }
			files.New = func() *ChargenEntry {
				return &ChargenEntry{Model: NewChargen(chargenNamedSetup()), Begin: func(res ChargenResult) (MapOpener, error) {
					calls.rows = append([]SaveEntry{{Name: "a.chr", Label: res.Name}}, calls.rows...)
					return nil, nil
				}}
			}
			var kept []string
			files.KeepAddress = func(address string) error { kept = append(kept, address); return nil }
			a.SetCharacterFiles(files)
			a.SetConnectionWords(ConnectionWords{Protocol: "TCP/IP", Prompt: "Enter#name"})
			key := func(k string) {
				t.Helper()
				if err := a.HeadlessKey(k); err != nil {
					t.Fatal(err)
				}
			}
			box := func(title string) HeadlessConnection {
				t.Helper()
				got, open := a.HeadlessConnection()
				if !open || got.Title != title || !a.CharacterList() {
					t.Fatalf("box %v %q over the character list %v, want %q", open, got.Title, a.CharacterList(), title)
				}
				if _, err := a.composeListPage(); err != nil {
					t.Fatal(err)
				}
				return got
			}
			closed := func() {
				t.Helper()
				if _, open := a.HeadlessConnection(); open || !a.CharacterList() || a.HeadlessListSelection() != 0 {
					t.Fatalf("box %v, character list %v row %d, want the page on row 0", open, a.CharacterList(), a.HeadlessListSelection())
				}
			}
			if err := a.HeadlessActivate("multi player"); err != nil {
				t.Fatal(err)
			}
			key("enter")
			if got := box("Select Connection for Multiplayer Game"); !slices.Equal(got.Rows, []string{"TCP/IP"}) ||
				!slices.Equal(got.Answers, []string{"Ok", "Cancel"}) || a.flow.loadUI.connect.under != nil {
				t.Fatalf("Select Connection %+v over a generator %v, want it over the character page", got, a.flow.loadUI.connect.under != nil)
			}
			key("escape")
			closed()
			key("enter")
			clickConnectionAnswer(t, a, 1, now)
			closed()
			key("enter")
			key("enter")
			if got := box("TCP/IP Settings"); !slices.Equal(got.Rows, []string{"Enter name"}) || got.Field != "" {
				t.Fatalf("TCP/IP Settings %+v", got)
			}
			// The prompt stands at the left of the text box, as the original's.
			set := a.flow.loadUI.connect.run.layout(a.flow.menuFont, a.flow.loadPage().Panel)
			if n := len(set.Lines); n < 2 || set.Lines[n-1].At.X != set.Text.Min.X || set.Lines[0].Ink != connectInk {
				t.Fatalf("TCP/IP Settings lines %+v, want the title grey and the prompt at %d", set.Lines, set.Text.Min.X)
			}
			if err := a.HeadlessType("host 1", false); err != nil {
				t.Fatal(err)
			}
			key("escape")
			box("Select Connection for Multiplayer Game")
			key("enter")
			if got := box("TCP/IP Settings"); got.Field != "host1" {
				t.Fatalf("the field holds %q, want the typed host1 kept", got.Field)
			}
			clickConnectionAnswer(t, a, 1, now)
			box("Select Connection for Multiplayer Game")
			key("enter")
			clickConnectionAnswer(t, a, 0, now)
			games := box("Create or Join Game")
			// Ok alone keeps the address (MENU-558).
			if !slices.Equal(kept, []string{"host1"}) {
				t.Fatalf("addresses kept %q, want host1 once", kept)
			}
			if !slices.Equal(games.Heads, []string{"Games", "Players"}) || len(games.Rows) != 0 ||
				!slices.Equal(games.Answers, []string{"Games", "Join", "Create", "Cancel"}) {
				t.Fatalf("Create or Join Game %+v", games)
			}
			// Both lists stand inside the box body, under the heads, above the
			// answers.
			lay := a.flow.loadUI.connect.run.layout(a.flow.menuFont, a.flow.loadPage().Panel)
			wells := []image.Rectangle{lay.List.Rect.Inset(-1)}
			for _, w := range lay.Wells {
				wells = append(wells, w.Rect)
			}
			for i, w := range wells {
				if !w.In(lay.Body) || w.Min.Y <= lay.HeadingBox.Max.Y || w.Max.Y > lay.Answers[0].Min.Y {
					t.Fatalf("list %d at %v is not inside the box body %v under its head %v", i, w, lay.Body, lay.HeadingBox)
				}
			}
			// Each list is nine framed rows, and the answers stand clear of
			// the corner ornaments (owner's picture of the original).
			if lay.List.Rows != 9 || len(lay.Wells) != 18 || lay.Wells[0].Rect.Dy() != lay.List.Pitch-1 {
				t.Fatalf("lists of %d rows, %d row frames, want two lists of nine framed rows", lay.List.Rows, len(lay.Wells))
			}
			const parts = "world.res (data.bin, map.reg, ai.reg, itemname.pkt), scenario.res (npc.reg), main.res (heropicture.txt), graphics.res (projectiles.reg, units.reg)"
			for _, lang := range []string{"english", "russian"} {
				w := words.For(lang)
				for _, line := range []string{w.Text("connect.othermods"), fmt.Sprintf(w.Text("connect.otherdata"), parts)} {
					c := a.flow.loadUI.connect
					c.showRefusal(a.flow.menuText(line))
					font := a.flow.menuFont
					layout := c.run.layout(font, a.flow.loadPage().Panel)
					n := len(c.run.noticeLines(font, layout, connectDisplay))
					if n < 1 || n > layout.List.Rows || layout.List.Rect.Max.Y > layout.Answers[0].Min.Y {
						t.Fatalf("%s: %q needs %d lines in %v", lang, line, n, layout.List)
					}
				}
			}
			saved := a.flow.loadUI.connect
			host := &testNetMapGame{lobby: NetLobby{Host: true, Map: "Arena", Players: []string{"Keeper"}}}
			a.flow.hostGame(saved.character, host)
			w := words.For("english")
			for _, line := range []string{fmt.Sprintf(w.Text("connect.otherdata"), parts), w.Text("session.net.left"), ""} {
				host.lobby.Said = line
				a.flow.pollGame()
				got := box("Create or Join Game")
				rows := []string{host.lobby.Map}
				if line != "" {
					rows = append(rows, a.flow.menuText(line))
				}
				if !slices.Equal(got.Heads, games.Heads) || !slices.Equal(got.Rows, rows) || !slices.Equal(got.Players, host.lobby.Players) {
					t.Fatalf("host lobby with %q: %+v", line, got)
				}
			}
			a.flow.closeGame()
			a.flow.loadUI.connect = saved
			// The title and Players head grey, the Games head gold.
			inks := map[string]color.RGBA{}
			for _, ln := range lay.Lines {
				if len(ln.Runs) > 0 {
					inks[ln.Runs[0].Text] = ln.Ink
				}
			}
			if inks["Create or Join Game"] != connectInk || inks["Games"] != connectGold || inks["Players"] != connectInk {
				t.Fatalf("Create or Join Game inks %v", inks)
			}
			b, side := lay.Body, image.Pt(noticeCornerClear, noticeCornerClear)
			for i, r := range lay.Answers {
				for _, at := range []image.Point{b.Min, {b.Max.X - side.X, b.Min.Y}, {b.Min.X, b.Max.Y - side.Y}, b.Max.Sub(side)} {
					if r.Overlaps(image.Rectangle{Min: at, Max: at.Add(side)}) {
						t.Fatalf("answer %d at %v reaches a corner of %v", i, r, lay.Body)
					}
				}
			}
			clickConnectionAnswer(t, a, 0, now)
			clickConnectionAnswer(t, a, 1, now)
			if box("Create or Join Game"); len(asked) != 0 {
				t.Fatalf("Games or Join asked for maps of %q", asked)
			}
			clickConnectionAnswer(t, a, 3, now)
			box("TCP/IP Settings")
			key("enter")
			key("escape")
			box("TCP/IP Settings")
			key("enter")
			clickConnectionAnswer(t, a, 2, now)
			if _, open := a.HeadlessConnection(); open || a.CharacterList() || !slices.Equal(rowTexts(a), []string{"Map"}) ||
				!slices.Equal(asked, []string{"b.chr"}) {
				t.Fatalf("Create left box %v list %v rows %q asked %q, want the map choice", open, a.CharacterList(), rowTexts(a), asked)
			}
			key("escape")
			closed()
			a.flow.loadList.Select(1)
			clickPageButton(t, a, loadOKButton, now)
			model := a.flow.chargen
			acceptChargen(t, a)
			box("Select Connection for Multiplayer Game")
			if rows := rowTexts(a); !slices.Equal(rows, []string{"Hero", "Beta", "New Character"}) {
				t.Fatalf("rows under the box %q", rows)
			}
			// After the generator's Accept the box stands over its last page.
			if a.flow.loadUI.connect.under == nil || a.flow.loadUI.connect.under != model {
				t.Fatal("Select Connection after the generator's Accept does not stand over the generator's page")
			}
			key("enter")
			if got := box("TCP/IP Settings"); got.Field != "host1" {
				t.Fatalf("the field holds %q after a map choice, want host1", got.Field)
			}
			key("enter")
			key("enter")
			if !slices.Equal(asked, []string{"b.chr", "a.chr"}) {
				t.Fatalf("the new character's Create asked %q", asked)
			}
		})
	}
}

// The menu's track plays on under the character list and the connection boxes.
// Cancel in a box and a refused join stop it once, the list and the boxes ask
// for none, and the main menu takes it up again, in both games (R2-ENGINE-6440,
// MENU-475).
func TestCancelInAConnectionBoxSilencesTheWayToANetworkGame(t *testing.T) {
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			files := fakeCharacterFiles(&characterStoreCalls{rows: []SaveEntry{{Name: "b.chr", Label: "Beta"}}})
			files.Maps = func(string) []MapChoiceItem { return nil }
			files.Enter = func(string, string) (MapOpener, error) { return nil, fmt.Errorf("no map") }
			files.Join = func(string, string) (NetGame, error) { return nil, fmt.Errorf("refused") }
			a.SetCharacterFiles(files)
			device := &recordingMusicDevice{}
			a.SetMusic(map[string]*MusicDescription{"first": firstMusic, "second": secondMusic}[name], &recordingMusicSource{}, device, random.NewStream(3))
			keys := func(keys ...string) {
				t.Helper()
				for _, k := range keys {
					if err := a.HeadlessKey(k); err != nil {
						t.Fatal(err)
					}
					a.syncMusic()
				}
			}
			heard := func(when string, want ...string) {
				t.Helper()
				if !slices.Equal(device.events, want) {
					t.Fatalf("%s: the music did %v, want %v", when, device.events, want)
				}
			}
			if err := a.HeadlessActivate("multi player"); err != nil {
				t.Fatal(err)
			}
			keys("enter", "enter")
			heard("two boxes on", "start:menu.wav")
			keys("escape")
			heard("after Cancel", "start:menu.wav", "stop")
			keys("enter", "escape", "escape")
			heard("on the character list", "start:menu.wav", "stop")
			keys("escape")
			if a.Screen() != ScreenMenu {
				t.Fatalf("the list leads to screen %v, want the main menu", a.Screen())
			}
			heard("in the main menu", "start:menu.wav", "stop", "start:menu.wav")
			a.flow.loadUI.connect.address = "host1"
			a.flow.joinGame()
			a.flow.setScreen(ScreenLoad)
			a.syncMusic()
			heard("after a refused join", "start:menu.wav", "stop", "start:menu.wav", "stop")
		})
	}
}
