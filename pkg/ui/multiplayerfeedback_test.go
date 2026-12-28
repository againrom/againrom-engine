package ui

import (
	"image"
	"image/color"
	"testing"
	"time"
)

// Census of the multiplayer pages' push controls: the character page's
// plaques and the connection boxes' answers draw through the one push-button
// painter with their hover and pressed states, the character page's plaques
// never draw disabled, a connection answer that cannot act draws disabled and
// takes no press and one that can requests the common control sound at its
// press (R2-ENGINE-3932, R2-ENGINE-3933).
func TestMultiplayerPageControlsShowTheirStatesAndSounds(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			a.flow.menuFont = gameMenuTestFont()
			l := secondTestGenerator(t)
			board := color.RGBA{40, 30, 20, 255}
			art := &ChargenPresentation{Layout: l, Font: chargenTestFont(),
				LoaderPlate:  panelTestPicture(image.Rect(0, 0, 160, 238), board),
				LoaderColumn: panelTestPicture(image.Rect(0, 0, 320, 480), board)}
			words := [8]string{"Accept", "Delete", "Rename", "Cancel", "GOLD", "MONSTERS", "PLAYERS", "DIED"}
			a.SetCharacterPage(CharacterPage{Title: "Characters", OK: "Accept", New: "New Character", Delete: true,
				Sounds: CharacterSounds{Accept: "Click_Ok.wav", Delete: "Delete.wav", Cancel: "Undo.wav", Rename: "Rename.wav"},
				Frame:  &CharacterFrame{Art: art, Words: words, Empty: [2]string{"No units", "selected"}}})
			files := fakeCharacterFiles(&characterStoreCalls{rows: []SaveEntry{{Name: "b.a2c", Label: "Beta"}}})
			files.Rename = func(string, string) error { return nil }
			a.SetCharacterFiles(files)
			if err := a.HeadlessActivate("multi player"); err != nil {
				t.Fatal(err)
			}
			// drawn composes the page and answers each recorded push button
			// by its rectangle.
			drawn := func() map[image.Rectangle]pushButton {
				t.Helper()
				out := map[image.Rectangle]pushButton{}
				widgetRecord = func(c widgetCall) {
					if b, ok := c.state.(pushButton); ok && c.kind == widgetPushButton {
						out[c.rect] = b
					}
				}
				defer func() { widgetRecord = nil }()
				if _, err := a.composeListPage(); err != nil {
					t.Fatal(err)
				}
				return out
			}
			window := func(r image.Rectangle) image.Point {
				t.Helper()
				x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Size().Div(2)))
				if !ok {
					t.Fatalf("%v is not in the window", r)
				}
				return image.Pt(x, y)
			}
			if v := a.flow.loadView(); len(v.page.pressSounds) == 0 {
				t.Error("the character page names no press sounds of its own, so its controls would click")
			}
			plaque := func(i int) image.Rectangle { return l.Detail.Commands[i].Rect.Rectangle() }
			for _, row := range []struct {
				name string
				row  int
				off  [characterCommands]bool
			}{{"Beta", 0, [characterCommands]bool{}}, {"New Character", 1, [characterCommands]bool{}}} {
				a.flow.loadList.Select(row.row)
				got := drawn()
				for i := range characterCommands {
					b, ok := got[plaque(i)]
					if !ok || b.Disabled != row.off[i] {
						t.Errorf("on %s plaque %d drawn %v disabled %v, want disabled %v", row.name, i, ok, b.Disabled, row.off[i])
					}
				}
			}
			// No plaque draws disabled, so Delete takes its press on the New
			// Character row, and the sounds are the original's (R2-ENGINE-3932).
			a.flow.loadList.Select(1)
			del := window(plaque(characterDelete))
			a.step(appInput{CursorX: del.X, CursorY: del.Y}, now)
			a.step(appInput{CursorX: del.X, CursorY: del.Y, PrimaryPressed: true}, now)
			if b := drawn()[plaque(characterDelete)]; !b.sunk() {
				t.Errorf("Delete on the New Character row not held: %+v", b)
			}
			a.step(appInput{CursorX: 0, CursorY: 0}, now)
			a.step(appInput{CursorX: 0, CursorY: 0, PrimaryReleased: true}, now)
			page := a.flow.loadView().page
			for control, member := range map[saveControl]string{saveWriteControl: "Click_Ok.wav", saveDeleteControl: "Delete.wav", saveCancelControl: "Undo.wav"} {
				if page.pressSounds[control] != member {
					t.Errorf("control %d press sound %q, want %q", control, page.pressSounds[control], member)
				}
			}
			if page.releaseSounds[saveRenameControl] != "Rename.wav" || len(page.releaseSounds) != 1 {
				t.Errorf("release sounds %v, want Rename.wav on Rename only", page.releaseSounds)
			}
			a.flow.loadList.Select(0)
			at := window(plaque(characterAccept))
			a.step(appInput{CursorX: at.X, CursorY: at.Y}, now)
			a.step(appInput{CursorX: at.X, CursorY: at.Y, PrimaryPressed: true}, now)
			if b := drawn()[plaque(characterAccept)]; !b.sunk() || !b.Hover {
				t.Errorf("Accept held: %+v, want it hovered and sunk", b)
			}
			a.step(appInput{CursorX: 0, CursorY: 0}, now)
			a.step(appInput{CursorX: 0, CursorY: 0, PrimaryReleased: true}, now)

			c := &a.flow.loadUI.connect
			c.character = "b.a2c"
			a.flow.showConnection(connectGames)
			lay := c.run.layout(a.flow.menuFont, a.flow.loadPage().Panel)
			got := drawn()
			for i, r := range lay.Answers {
				if b, ok := got[r]; !ok || b.Disabled != (i < connectCreate) {
					t.Errorf("answer %d %q drawn %v disabled %v, want Games and Join disabled", i, c.run.Answers[i], ok, b.Disabled)
				}
			}
			for i, want := range []bool{false, false, true} {
				at := window(lay.Answers[i])
				a.step(appInput{CursorX: at.X, CursorY: at.Y}, now)
				a.step(appInput{CursorX: at.X, CursorY: at.Y, PrimaryPressed: true}, now)
				b := drawn()[lay.Answers[i]]
				if c.run.press.Pressed(i) != want || b.sunk() != want || c.run.took != want {
					t.Errorf("answer %d held %v drawn sunk %v sound %v, want %v", i, c.run.press.Pressed(i), b.sunk(), c.run.took, want)
				}
				a.step(appInput{CursorX: 0, CursorY: 0}, now)
				a.step(appInput{CursorX: 0, CursorY: 0, PrimaryReleased: true}, now)
			}
			if _, open := a.HeadlessConnection(); !open {
				t.Error("a press let go off the answers closed the box")
			}
			a.flow.pages.characterFiles.Join = func(string, string) (NetGame, error) { return &testNetMapGame{}, nil }
			c.address = "host"
			a.flow.showConnection(connectGames)
			if b, ok := drawn()[lay.Answers[connectJoin]]; !ok || !b.Disabled {
				t.Fatalf("direct Join drawn %v, disabled %v, want it dark", ok, b.Disabled)
			}
			if err := a.HeadlessConnectionAnswer(connectJoin); err != nil || c.stage != connectLobby {
				t.Fatalf("direct Join left stage %v, error %v", c.stage, err)
			}
		})
	}
}
