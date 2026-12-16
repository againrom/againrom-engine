package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"
)

// A multiplayer map's menu lists Diplomacy and neither Save nor Load, each
// row keyed as its label marks it (the second game's session menu); a campaign
// map's menu keeps Save and Load and lists no Diplomacy.
func TestSessionMapMenuListsDiplomacyAndNoSave(t *testing.T) {
	for _, c := range []struct {
		exit GameMenuExit
		want string
	}{
		{GameMenuExitLeavesMap, "[Diplomacy/d Game Options/o Sound Options/n keys/k Quest Objectives/q End Quest/e Return to Game/r]"},
		{GameMenuExitToMain, "[Save Game/s Load Game/l Game Options/o Sound Options/n keys/k Quest Objectives/q End Quest/e Return to Game/r]"},
	} {
		for _, p := range gameMenuProfiles {
			f := openMissionMenu(t)
			f.words = installedWords()
			f.pages.menu = p.profile
			f.menuContext = GameMenuContext{Campaign: true, Exit: c.exit}
			f.menuCanLoad = true
			f.rebuildGameMenu(gameMenuRoot, 0)
			var got []string
			for _, r := range f.menuRows() {
				key, _ := r.accelerator(f.menuSelector())
				label := gameMenuLabelText(r.Label)
				if r.Action == gameMenuKeys {
					label = "keys"
				}
				got = append(got, fmt.Sprintf("%s/%c", label, key))
			}
			if fmt.Sprint(got) != c.want {
				t.Fatalf("%s game, exit %v: rows %v\nwant %s", p.game, c.exit, got, c.want)
			}
		}
	}
}

// The Diplomacy Settings window shows each player's bar with a checkbox under
// every column word of the header, then OK and Cancel. A click marks the
// window's copy only; Cancel drops it, OK hands the changed relations to the
// map, and the window opened again shows them.
func TestDiplomacyWindowColumnsOkAndCancel(t *testing.T) {
	a := nativeMenuApp(t, image.Pt(1024, 768))
	f := a.flow
	f.words = installedWords()
	f.words.DiplomacyHeader = "    Player           enemy  alliance  visible  silent"
	f.pages.menu = gameMenuProfiles[1].profile
	state := []GameMenuRelation{{Slot: 2, Name: "Hi", Marks: [DiplomacyColumnKinds]bool{DiplomacyAlliance: true}}, {Slot: 5, Name: "Monsters"}}
	kept := 0
	f.viewer.SetGameMenuContext(func() GameMenuContext {
		return GameMenuContext{Campaign: true, Exit: GameMenuExitLeavesMap, Relations: state,
			Diplomacy: func(r []GameMenuRelation) { kept, state = kept+1, r }}
	})
	now := time.Unix(0, 0)
	click := func(r image.Rectangle) {
		x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Size().Div(2)))
		if !ok {
			t.Fatalf("control %v not on the window", r)
		}
		a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true}, now)
		a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true}, now)
	}
	open := func() []settingsControl {
		f.closeGameMenu()
		f.openGameMenu(ScreenMap)
		a.step(appInput{Typed: "d"}, now)
		if _, ok := f.settingsPage(); !ok || f.menuPage != gameMenuDiplomacyPage {
			t.Fatalf("d opened page %v", f.menuPage)
		}
		var controls []settingsControl
		for _, r := range f.menuRows() {
			controls = append(controls, a.diplomacyControl(r))
		}
		return controls
	}
	controls := open()
	words := []string{"enemy", "alliance", "visible", "silent"}
	if len(controls) != len(state)*len(words)+2 {
		t.Fatalf("%d controls, want a checkbox per player and column, OK and Cancel", len(controls))
	}
	header := f.words.DiplomacyHeader
	for i, c := range controls[:len(controls)-2] {
		word := words[i%len(words)]
		at := strings.Index(header, word)
		centre := diplomacyHeaderAt(diplomacyBars).X + f.menuFont.Advance(header[:at]) + f.menuFont.Advance(word)/2
		if c.kind != settingsCheck || (c.rect.Min.X+c.rect.Max.X)/2 != centre || !c.rect.In(diplomacyBarRect(diplomacyBars, i/len(words))) ||
			c.on != (i == 1) {
			t.Fatalf("checkbox %d (%s) = %+v, want on its player's bar under x %d", i, word, c, centre)
		}
	}
	extras := a.diplomacyExtras()
	if extras[0].label != header || len(extras) != 1+diplomacyBars || extras[1].label != "Hi" || extras[2].label != "Monsters" || extras[3].label != "" {
		t.Fatalf("header and bars %+v", extras)
	}
	enemy := controls[len(words)].rect
	click(enemy)
	if !f.diplomacy.relations[1].Marks[DiplomacyEnemy] || state[1].Marks[DiplomacyEnemy] || kept != 0 {
		t.Fatal("a click did not mark the window's copy alone")
	}
	click(controls[len(controls)-1].rect)
	if f.screen != ScreenMap || kept != 0 || state[1].Marks[DiplomacyEnemy] {
		t.Fatalf("Cancel: screen %v, kept %d, state %+v", f.screen, kept, state)
	}
	open()
	click(enemy)
	click(controls[len(controls)-2].rect)
	want := []GameMenuRelation{state[0], {Slot: 5, Name: "Monsters", Marks: [DiplomacyColumnKinds]bool{DiplomacyEnemy: true}}}
	if f.screen != ScreenMap || kept != 1 || !slices.Equal(state, want) {
		t.Fatalf("OK: screen %v, kept %d, state %+v", f.screen, kept, state)
	}
	if again := open(); !again[len(words)].on {
		t.Fatal("the window opened again does not show the kept mark")
	}
	f.pages.menu = GameMenuProfile{}
	if f.rebuildGameMenu(gameMenuDiplomacyPage, 0); len(f.menuRows()) != len(state)*3+2 {
		t.Fatalf("first game: %d rows, want three columns per player", len(f.menuRows()))
	}
}
