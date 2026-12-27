package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/render/frame"
	"againrom/pkg/render/text"
	"againrom/pkg/words"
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
	kept, refuses := 0, false
	f.viewer.SetGameMenuContext(func() GameMenuContext {
		return GameMenuContext{Campaign: true, Exit: GameMenuExitLeavesMap, Relations: state,
			Diplomacy: func(r []GameMenuRelation) bool {
				if !refuses {
					kept, state = kept+1, r
				}
				return !refuses
			}}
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
			controls = append(controls, diplomacyPage(f).at(a, r))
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
	refuses = true
	click(enemy)
	click(controls[len(controls)-2].rect)
	if again := open(); !again[len(words)].on || !f.menuContext.Relations[1].Marks[DiplomacyEnemy] {
		t.Fatal("the window opened after a refused change does not show the mark that holds")
	}
	// A player who enters the map makes the open window anew: his bar stands
	// there and the marks without OK stay (DIV-7404). They go with their player.
	click(controls[len(words)+1].rect)
	marked := f.diplomacy.relations[1]
	if !marked.Marks[DiplomacyAlliance] {
		t.Fatal("the mark before the entry was not taken")
	}
	state = append(slices.Clone(state), GameMenuRelation{Slot: 7, Name: "Late"})
	a.step(appInput{}, now)
	want = slices.Clone(state)
	want[1] = marked
	if !slices.Equal(f.diplomacy.relations, want) || len(f.menuRows()) != len(want)*len(words)+2 {
		t.Fatalf("after an entry the window holds %+v in %d rows, want %+v", f.diplomacy.relations, len(f.menuRows()), want)
	}
	state = slices.Delete(slices.Clone(state), 1, 2)
	a.step(appInput{}, now)
	if !slices.Equal(f.diplomacy.relations, state) || len(f.menuRows()) != len(state)*len(words)+2 {
		t.Fatalf("after a leave the window holds %+v in %d rows, want %+v", f.diplomacy.relations, len(f.menuRows()), state)
	}
	f.pages.menu = GameMenuProfile{}
	if f.rebuildGameMenu(gameMenuDiplomacyPage, 0); len(f.menuRows()) != len(state)*4+2 {
		t.Fatalf("first game: %d rows, want four columns per player", len(f.menuRows()))
	}
}

// The points of a player with the longest name end before his first checkbox and
// stay whole, the name being cut; the teams stand in the bars after the players
// and end inside them.
func TestDiplomacyWindowKeepsPointsOffTheMarks(t *testing.T) {
	a := nativeMenuApp(t, image.Pt(1024, 768))
	f := a.flow
	f.words = installedWords()
	f.words.DiplomacyHeader = "    Player           enemy  alliance  visible  silent"
	long := strings.Repeat("W", connectNameLimit)
	f.viewer.SetGameMenuContext(func() GameMenuContext {
		return GameMenuContext{Campaign: true, Exit: GameMenuExitLeavesMap,
			Relations: []GameMenuRelation{{Slot: 2, Name: long, Score: "-999"}, {Slot: 5, Name: "Hi", Score: "7"}},
			Teams:     []string{"team 1: 5 - " + long + ", " + long + ", " + long, "team 2: 0"}}
	})
	f.openGameMenu(ScreenMap) // reads the context
	for i, font := range []*text.Font{gameMenuTestFont(), wrapperControlFont()} {
		f.menuFont = font
		f.rebuildGameMenu(gameMenuDiplomacyPage, 0)
		mark := diplomacyPage(f).at(a, f.menuRows()[0]).rect
		bars := a.diplomacyExtras()[1:]
		for p, score := range []string{"-999", "7"} {
			label := bars[p].label
			if end := bars[p].rect.Min.X + settingsBarInset + font.Advance(label); end > mark.Min.X || !strings.HasSuffix(label, " "+score) {
				t.Errorf("font %d: bar %d ends at %d, the mark begins at %d: %q", i, p, end, mark.Min.X, label)
			}
		}
		for p, team := range []string{"team 1: 5 - ", "team 2: 0"} {
			b := bars[2+p]
			if end := b.rect.Min.X + settingsBarInset + font.Advance(b.label); end > b.rect.Max.X || !strings.HasPrefix(b.label, team) {
				t.Errorf("font %d: team bar %d ends at %d of %d: %q", i, p, end, b.rect.Max.X, b.label)
			}
		}
	}
}

// The scroll bar brings the ninth player into the window, and a click marks
// the player shown on the bar, not the one who stood there before.
func TestDiplomacyWindowScrollsPastItsBars(t *testing.T) {
	a := nativeMenuApp(t, image.Pt(1024, 768))
	f := a.flow
	f.words = installedWords()
	var state []GameMenuRelation
	for i := range diplomacyBars + 2 {
		state = append(state, GameMenuRelation{Slot: uint32(i + 1), Name: string(rune('A' + i))})
	}
	f.viewer.SetGameMenuContext(func() GameMenuContext {
		return GameMenuContext{Campaign: true, Exit: GameMenuExitLeavesMap, Relations: state,
			Diplomacy: func([]GameMenuRelation) bool { return true }}
	})
	f.openGameMenu(ScreenMap) // reads the context
	f.rebuildGameMenu(gameMenuDiplomacyPage, 0)
	owner, ok := a.diplomacyScroll()
	if !ok || owner.Bar.Count != 3 {
		t.Fatalf("bar %v over %d places, want 3", ok, owner.Bar.Count)
	}
	now := time.Now()
	click := func(p image.Point) {
		x, y, _ := a.nativeFrameToWindow(p)
		a.step(appInput{CursorX: x, CursorY: y, PrimaryPressed: true}, now)
		a.step(appInput{CursorX: x, CursorY: y, PrimaryReleased: true}, now)
	}
	click(owner.Bar.Rect.Max.Sub(image.Pt(12, 12)))
	if f.diplomacy.first != 1 {
		t.Fatalf("the down arrow shows row %d first, want 1", f.diplomacy.first)
	}
	if last := a.diplomacyExtras()[diplomacyBars]; last.label != "I" || last.rect.Max.X > owner.Bar.Rect.Min.X {
		t.Fatalf("last bar %q %v, want I beside the bar %v", last.label, last.rect, owner.Bar.Rect)
	}
	mark := diplomacyPage(f).at(a, f.menuRows()[0]).rect
	click(mark.Min.Add(image.Pt(12, 12)))
	if f.diplomacy.relations[0].Marks[DiplomacyEnemy] || !f.diplomacy.relations[1].Marks[DiplomacyEnemy] {
		t.Fatal("a click on the first bar did not mark the second player")
	}
}

// The eighth bar makes the frame taller, and the buttons stand under the bars
// and clear of the frame's bottom edge.
func TestDiplomacyButtonsStandInsideTheFrame(t *testing.T) {
	if h := diplomacyFrame(diplomacyBaseBars).Dy(); h != 360 {
		t.Fatalf("the frame of %d bars is %d tall, want 360", diplomacyBaseBars, h)
	}
	body, last := diplomacyFrame(diplomacyBars).Body(), diplomacyBarRect(diplomacyBars, diplomacyBars-1)
	if !body.In(image.Rect(0, 0, frame.W, frame.H)) {
		t.Fatalf("the frame %v leaves the screen", body)
	}
	rows := (&flow{}).diplomacyRows()
	if len(rows) != 2 {
		t.Fatalf("expected OK and Cancel, got %+v", rows)
	}
	for _, row := range rows {
		if r := row.bounds; r.Min.Y < last.Max.Y || r.Max.Y > body.Max.Y-gameMenuBottomMargin {
			t.Errorf("button %v: %v, want under the bar %v and inside the frame %v", row.Action, r, last, body)
		}
	}
}

func TestFirstGameDiplomacyWindowAddsVisibleColumn(t *testing.T) {
	for _, h := range []struct{ header, next string }{
		{AuthoredWords().DiplomacyHeader, "SILENT"},
		{"    Player           enemy  alliance  silent", "silent"},
	} {
		for _, lang := range []string{"english", "russian"} {
			a := nativeMenuApp(t, image.Pt(1024, 768))
			f := a.flow
			w := installedWords()
			w.Engine = words.For(lang)
			w.DiplomacyHeader = ""
			if h.header != AuthoredWords().DiplomacyHeader {
				w.DiplomacyHeader = h.header
			}
			f.words = w
			f.pages.menu = gameMenuProfiles[0].profile
			// The word stands in the header in the bytes the font draws.
			visible := map[string]string{"english": "visible", "russian": "\xa2\xa8\xa4\xa8\xe2"}[lang]
			f.encodeMenuKey = func(r rune) (byte, bool) {
				if r >= 'а' && r <= 'п' {
					return byte(0xa0 + r - 'а'), true
				}
				if r >= 'р' && r <= 'я' {
					return byte(0xe0 + r - 'р'), true
				}
				return defaultMenuKeyEncode(r)
			}
			wantHeader := strings.Replace(h.header, h.next, visible+"  "+h.next, 1)
			state := []GameMenuRelation{{Slot: 2, Name: "Hi"}}
			kept := 0
			f.viewer.SetGameMenuContext(func() GameMenuContext {
				return GameMenuContext{Campaign: true, Exit: GameMenuExitLeavesMap, Relations: state,
					Diplomacy: func(r []GameMenuRelation) bool { kept, state = kept+1, r; return true }}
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
			f.closeGameMenu()
			f.openGameMenu(ScreenMap)
			a.step(appInput{Typed: "d"}, now)
			if _, ok := f.settingsPage(); !ok || f.menuPage != gameMenuDiplomacyPage {
				t.Fatalf("d opened page %v", f.menuPage)
			}
			if got := f.diplomacyHeader(); got != wantHeader {
				t.Fatalf("%s %q: header %q, want %q", lang, h.header, got, wantHeader)
			}
			if extras := a.diplomacyExtras(); extras[0].label != wantHeader {
				t.Fatalf("%s %q: caption %q, want %q", lang, h.header, extras[0].label, wantHeader)
			}
			var controls []settingsControl
			for _, r := range f.menuRows() {
				controls = append(controls, diplomacyPage(f).at(a, r))
			}
			if len(controls) != len(state)*4+2 {
				t.Fatalf("%s %q: %d controls, want four checkboxes per player, OK and Cancel", lang, h.header, len(controls))
			}
			fields := strings.Fields(wantHeader)
			centres := f.diplomacyColumnCentres(4)
			for c := 0; c+1 < len(centres); c++ {
				if need := (f.menuFont.Advance(fields[c+1]) + f.menuFont.Advance(fields[c+2]) + 1) / 2; centres[c+1]-centres[c] < need {
					t.Fatalf("%s %q: columns %q and %q overlap: centres %v", lang, h.header, fields[c+1], fields[c+2], centres)
				}
			}
			for i, c := range controls[:len(controls)-2] {
				word := fields[1+i%4]
				at := strings.Index(wantHeader, word)
				centre := diplomacyHeaderAt(diplomacyBars).X + f.menuFont.Advance(wantHeader[:at]) + f.menuFont.Advance(word)/2
				if c.kind != settingsCheck || (c.rect.Min.X+c.rect.Max.X)/2 != centre || !c.rect.In(diplomacyBarRect(diplomacyBars, i/4)) || c.on {
					t.Fatalf("%s %q: checkbox %d (%s) = %+v, want on its player's bar under x %d", lang, h.header, i, word, c, centre)
				}
			}
			click(controls[2].rect)
			if !f.diplomacy.relations[0].Marks[DiplomacyVisible] || state[0].Marks[DiplomacyVisible] || kept != 0 {
				t.Fatalf("%s %q: a click did not mark the window's Visible copy alone", lang, h.header)
			}
			click(controls[len(controls)-2].rect)
			if f.menuPage != gameMenuRoot || kept != 1 || !state[0].Marks[DiplomacyVisible] {
				t.Fatalf("%s %q: OK page %v, kept %d, state %+v", lang, h.header, f.menuPage, kept, state)
			}
		}
	}
}

// The Diplomacy window opens on the map as it is then, not as it was when the
// menu came up. While it stands the points and the team lines follow the map, and
// a mark without OK stays. The question names the player it was asked about, not
// one who has his place since.
func TestDiplomacyWindowFollowsTheMap(t *testing.T) {
	a := nativeMenuApp(t, image.Pt(1024, 768))
	f := a.flow
	f.words = installedWords()
	state := []GameMenuRelation{{Slot: 1, Name: "Host", Score: "0"}}
	teams := []string{"team 1: 0"}
	var out [][2]uint32
	f.viewer.SetGameMenuContext(func() GameMenuContext {
		return GameMenuContext{Campaign: true, Exit: GameMenuExitLeavesMap, Relations: state, Teams: teams,
			Diplomacy:  func([]GameMenuRelation) bool { return true },
			Disconnect: func(slot, entry uint32) { out = append(out, [2]uint32{slot, entry}) }}
	})
	now := time.Unix(0, 0)
	f.openGameMenu(ScreenMap)
	guest := GameMenuRelation{Slot: 2, Name: "Guest", Score: "0", Removable: true, Entry: 1}
	state = append(slices.Clone(state), guest)
	f.rebuildGameMenu(gameMenuDiplomacyPage, 0)
	if !slices.Equal(f.diplomacy.relations, state) {
		t.Fatalf("the window opened on %+v, want %+v", f.diplomacy.relations, state)
	}

	f.toggleDiplomacyMark(len(diplomacyColumns) + slices.Index(diplomacyColumns, DiplomacyAlliance))
	state = slices.Clone(state)
	state[1].Score, teams = "15", []string{"team 1: 5"}
	a.step(appInput{}, now)
	bars := a.diplomacyExtras()[1:]
	if !strings.HasSuffix(bars[1].label, " 15") || bars[2].label != "team 1: 5" || !f.diplomacy.relations[1].Marks[DiplomacyAlliance] {
		t.Fatalf("after the points moved the window shows %q and %q with the marks %v", bars[1].label, bars[2].label, f.diplomacy.relations[1].Marks)
	}

	f.askDisconnect(1)
	state = slices.Clone(state)
	state[1].Name, state[1].Entry = "Next", 2
	a.step(appInput{}, now)
	f.confirmDisconnect()
	if len(out) != 1 || out[0] != [2]uint32{guest.Slot, guest.Entry} {
		t.Fatalf("the answer put out %v, want the slot and entry asked about", out)
	}
}
