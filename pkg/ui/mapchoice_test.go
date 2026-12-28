package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"
)

// The map choice page's control rectangles, written out so the tests do not
// read the geometry they check from the code under test.
var (
	testMapOKRect          = image.Rect(154, 338, 250, 362)
	testMapCancelRect      = image.Rect(398, 338, 494, 362)
	testMapExtraOKRect     = image.Rect(160, 396, 256, 420)
	testMapExtraCancelRect = image.Rect(384, 396, 480, 420)
)

func clickMapChoiceRect(t *testing.T, a *App, r image.Rectangle, now time.Time) {
	t.Helper()
	x, y, ok := a.nativeFrameToWindow(r.Min.Add(r.Size().Div(2)))
	if !ok {
		t.Fatalf("map choice button at %v is not in the window", r)
	}
	a.step(appInput{CursorX: x, CursorY: y}, now)
	clickAt(a, now, image.Pt(x, y))
}

func mapChoiceSampleItems() []MapChoiceItem {
	return []MapChoiceItem{
		{Source: "alpha.alm", Row: PickerRow{Text: "alpha.alm - Alpha", Choosable: true}},
		{Source: "beta.alm", Row: PickerRow{Text: "beta.alm - Beta", Choosable: true}},
		{Source: "gamma.alm", Row: PickerRow{Text: "gamma.alm - Gamma", Choosable: true}},
	}
}

func TestMapChoiceSelectOkAndCancel(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	apps := multiplayerApps(t)
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			a := apps[name]
			a.SetWords(AuthoredWords(), chargenTestFont(), nil)
			a.SetMapChoiceWords(MapChoiceWords{Title: "Select Map", OK: "OK", Cancel: "Cancel", Empty: "No maps"})

			// Choosing a map with Down + Ok button returns it to the caller.
			var got MapChoiceResult
			called := 0
			open := func(items []MapChoiceItem, stale MapChoiceResult) {
				got, called = stale, 0
				a.OpenMapChoice(items, ScreenMenu, func(res MapChoiceResult) {
					got = res
					called++
				})
			}
			open(mapChoiceSampleItems(), MapChoiceResult{})
			if rows := a.HeadlessRows(); len(rows) != 3 || rows[1].Text != "beta.alm - Beta" {
				t.Fatalf("rows = %+v, want 3 sample rows", rows)
			}
			if err := a.HeadlessKey("down"); err != nil {
				t.Fatal(err)
			}
			clickMapChoiceRect(t, a, testMapOKRect, now)
			if a.Screen() != ScreenMenu || called != 1 || !got.OK || got.Chosen != "beta.alm" {
				t.Fatalf("Ok returned screen=%v called=%d result=%+v, want ScreenMenu beta.alm", a.Screen(), called, got)
			}

			// HeadlessActivate picks a row by text and confirms with Enter.
			open(mapChoiceSampleItems(), MapChoiceResult{})
			if err := a.HeadlessActivate("gamma.alm - Gamma"); err != nil {
				t.Fatal(err)
			}
			if a.Screen() != ScreenMenu || called != 1 || !got.OK || got.Chosen != "gamma.alm" {
				t.Fatalf("Enter returned screen=%v called=%d result=%+v, want ScreenMenu gamma.alm", a.Screen(), called, got)
			}

			// Cancel button returns nothing chosen.
			open(mapChoiceSampleItems(), MapChoiceResult{Chosen: "stale", OK: true})
			clickMapChoiceRect(t, a, testMapCancelRect, now)
			if a.Screen() != ScreenMenu || called != 1 || got.OK || got.Chosen != "" {
				t.Fatalf("Cancel returned screen=%v called=%d result=%+v, want ScreenMenu none", a.Screen(), called, got)
			}

			// Escape also cancels with nothing chosen.
			open(mapChoiceSampleItems(), MapChoiceResult{Chosen: "stale", OK: true})
			if err := a.HeadlessKey("escape"); err != nil {
				t.Fatal(err)
			}
			if a.Screen() != ScreenMenu || called != 1 || got.OK || got.Chosen != "" {
				t.Fatalf("Escape returned screen=%v called=%d result=%+v, want ScreenMenu none", a.Screen(), called, got)
			}

			// Empty list disables Ok and keeps the page open until Cancel.
			open(nil, MapChoiceResult{})
			shown := a.Screen()
			clickMapChoiceRect(t, a, testMapOKRect, now)
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if a.Screen() != shown || called != 0 {
				t.Fatalf("Ok on empty list left screen=%v called=%d, want %v and 0", a.Screen(), called, shown)
			}
			clickMapChoiceRect(t, a, testMapCancelRect, now)
			if a.Screen() != ScreenMenu || called != 1 || got.OK {
				t.Fatalf("Cancel on empty list returned screen=%v called=%d result=%+v", a.Screen(), called, got)
			}

			// Unavailable row is greyed and cannot be chosen; typing into chat
			// appends the line on Enter; the computer icon marks the selected
			// row and follows the selection; the map name cell is the title;
			// players stand in slot order with the local one in blue and chat
			// works, while a non-host mirrors the host's selection and cannot
			// start.
			a.SetMapChoiceWords(MapChoiceWords{Extras: true, Title: "Select map to play", OK: "OK", Cancel: "Cancel", Empty: "No maps"})
			iconInk := func(row int) int {
				view := a.flow.loadView()
				box := a.pageListBox(view)
				pix, err := a.composeScreen()
				if err != nil {
					t.Fatal(err)
				}
				// The mark starts 4 right of the row's edge and 2 above its top,
				// 30 left of the name (R2-ENGINE-5859, R2-ENGINE-5862). The
				// row's last two lines may hold the next row's mark.
				r := box.Row(row)
				n := 0
				for y := r.Min.Y; y < r.Max.Y-2; y++ {
					for x := r.Min.X + 4; x < r.Min.X+4+30; x++ {
						if pix.RGBAAt(x, y) != pix.RGBAAt(r.Min.X+2, y) {
							n++
						}
					}
				}
				corner := mapChoiceHostIconImage().RGBAAt(0, 0)
				if at := r.Min.Add(image.Pt(4, -2)); n > 0 && pix.RGBAAt(at.X, at.Y) != corner {
					t.Fatalf("row %d: the mark's corner is not at %v", row, at)
				}
				return n
			}
			playersBlue := func() []int {
				box := a.mapChoicePlayersBox()
				pix, err := a.composeScreen()
				if err != nil {
					t.Fatal(err)
				}
				counts := make([]int, 2)
				for row := range counts {
					r := box.Row(row)
					for y := r.Min.Y; y < r.Max.Y; y++ {
						for x := r.Min.X; x < r.Max.X; x++ {
							if pix.RGBAAt(x, y) == mapChoiceLocalInk {
								counts[row]++
							}
						}
					}
				}
				return counts
			}
			colItems := []MapChoiceItem{
				{Source: "alpha.alm", Row: PickerRow{Text: "Alpha\t240x240\tEasy", Choosable: true}},
				{Source: "beta.alm", Row: PickerRow{Text: "Beta\t128x128\tHorror!", Choosable: false}},
			}
			open(colItems, MapChoiceResult{})
			rows := a.HeadlessRows()
			if len(rows) != 2 || rows[1].Choosable || rows[1].Ink != mapUnavailableInk {
				t.Fatalf("unavailable row = %+v, want unchoosable greyed ink", rows)
			}
			if iconInk(0) == 0 || iconInk(1) != 0 {
				t.Fatalf("icon pixels on rows = [%d, %d], want [>0, 0] before moving", iconInk(0), iconInk(1))
			}
			if err := a.HeadlessKey("down"); err != nil {
				t.Fatal(err)
			}
			if iconInk(0) != 0 || iconInk(1) == 0 {
				t.Fatalf("icon pixels on rows = [%d, %d], want [0, >0] after moving to row 1", iconInk(0), iconInk(1))
			}
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if a.Screen() != ScreenLoad || called != 0 {
				t.Fatalf("Enter on unavailable row left screen=%v called=%d, want ScreenLoad 0", a.Screen(), called)
			}
			if err := a.HeadlessType("hello", false); err != nil {
				t.Fatal(err)
			}
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if st, ok := a.HeadlessMapChoice(); !ok || !slices.Equal(st.Chat, []string{"hello"}) {
				t.Fatalf("single-player chat state = %+v (%v), want [hello]", st, ok)
			}
			clickMapChoiceRect(t, a, testMapExtraCancelRect, now)

			stub := &testNetMapGame{
				items: colItems,
				lobby: NetLobby{
					Players:    []string{"Host", "Guest"},
					LocalSlot:  0,
					CurrentMap: "beta.alm",
					Selected:   "alpha.alm",
					Host:       true,
					Ready:      true,
				},
			}
			a.flow.openNetMapChoice("host.chr", stub)
			a.flow.loadList.Select(1)
			a.flow.pollMapChoice()
			if stub.selected != "alpha.alm" {
				t.Fatalf("disabled row changed the offer to %q", stub.selected)
			}
			a.flow.loadList.Select(0)
			a.flow.pollMapChoice()
			netRows := a.HeadlessRows()
			if len(netRows) != 2 || netRows[0].Icon == nil || netRows[1].Icon != nil {
				t.Fatalf("selected-row icon on rows = [%v, %v], want [true, false]", netRows[0].Icon != nil, netRows[1].Icon != nil)
			}
			view := a.flow.loadView()
			for i, want := range [][]string{{"Alpha", "240x240", "Easy"}, {"Beta", "128x128", "Horror!"}} {
				if got := strings.Split(a.pageRowText(view, i, 300), "\t"); !slices.Equal(got, want) {
					t.Fatalf("row %d drawn cells = %q, want %q", i, got, want)
				}
			}
			if iconInk(0) == 0 || iconInk(1) != 0 {
				t.Fatalf("icon pixels on rows = [%d, %d], want [>0, 0] on the host page", iconInk(0), iconInk(1))
			}
			if blue := playersBlue(); blue[0] == 0 || blue[1] != 0 {
				t.Fatalf("blue player pixels on rows = %v, want the local row 0 blue alone", blue)
			}
			if st, ok := a.HeadlessMapChoice(); !ok || !slices.Equal(st.Players, []string{"Host", "Guest"}) || st.LocalPlayer != 0 || !st.Host {
				t.Fatalf("host map choice state = %+v (%v)", st, ok)
			}
			if err := a.HeadlessType("hi", false); err != nil {
				t.Fatal(err)
			}
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(stub.sentChat, []string{"hi"}) {
				t.Fatalf("sent chat = %v, want [hi]", stub.sentChat)
			}
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if stub.started != "alpha.alm" {
				t.Fatalf("host StartMap = %q, want alpha.alm", stub.started)
			}

			// Non-host mirrors host selection, highlights slot 1, and cannot start.
			joinStub := &testNetMapGame{
				items: []MapChoiceItem{
					{Source: "alpha.alm", Row: PickerRow{Text: "Alpha\t240x240\tEasy", Choosable: true}},
					{Source: "beta.alm", Row: PickerRow{Text: "Beta\t128x128\tMedium", Choosable: true}},
				},
				lobby: NetLobby{
					Players:    []string{"Host", "Guest"},
					LocalSlot:  1,
					CurrentMap: "alpha.alm",
					Selected:   "beta.alm",
					Host:       false,
				},
			}
			a.flow.openNetMapChoice("guest.chr", joinStub)
			if st, ok := a.HeadlessMapChoice(); !ok || st.LocalPlayer != 1 || st.Host {
				t.Fatalf("joiner map choice state = %+v (%v)", st, ok)
			}
			if a.flow.loadList.Selection() != 1 {
				t.Fatalf("joiner selection = %d, want 1 (host's beta.alm)", a.flow.loadList.Selection())
			}
			if iconInk(0) != 0 || iconInk(1) == 0 {
				t.Fatalf("icon pixels on rows = [%d, %d], want [0, >0] on the joiner page", iconInk(0), iconInk(1))
			}
			if blue := playersBlue(); blue[0] != 0 || blue[1] == 0 {
				t.Fatalf("blue player pixels on rows = %v, want the local row 1 blue alone", blue)
			}
			// The host's map is found in any case, and a map the joiner lacks
			// leaves his choice, in a new list too.
			for _, c := range []struct {
				host, current string
				row           int
			}{{"none.alm", "alpha.alm", 1}, {"ALPHA.alm", "alpha.alm", 0}, {"BETA.alm", "beta.alm", 1}, {"none.alm", "none.alm", 1}} {
				joinStub.lobby.Selected, joinStub.lobby.CurrentMap = c.host, c.current
				a.flow.pollMapChoice()
				if got := a.flow.loadList.Selection(); got != c.row {
					t.Fatalf("the host's choice of %s left the joiner on row %d, want %d", c.host, got, c.row)
				}
			}
			clickMapChoiceRect(t, a, testMapExtraOKRect, now)
			if joinStub.started != "" {
				t.Fatalf("non-host Ok started %q, want none", joinStub.started)
			}
		})
	}
}

func TestChatShowsMapReceivedWhileSending(t *testing.T) {
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			a.SetWords(AuthoredWords(), chargenTestFont(), nil)
			a.SetMapChoiceWords(MapChoiceWords{Extras: true})
			items := mapChoiceSampleItems()
			g := &testNetMapGame{
				items: items[:1],
				lobby: NetLobby{Players: []string{"Host", "Guest"}, LocalSlot: 1, CurrentMap: "alpha.alm", Selected: "beta.alm"},
			}
			a.flow.openNetMapChoice("guest.chr", g)
			g.lobby.Fetch = "Downloading Beta"
			if err := a.HeadlessType("hi", false); err != nil {
				t.Fatal(err)
			}
			if a.HeadlessMessage() != g.lobby.Fetch || len(a.HeadlessRows()) != 1 {
				t.Fatalf("before sending: %q, rows %q", a.HeadlessMessage(), rowTexts(a))
			}
			g.onSend = func() {
				g.items = items[:2]
				g.lobby.Fetch = ""
			}
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if st, ok := a.HeadlessMapChoice(); !ok || !slices.Equal(st.Chat, []string{"Guest: hi"}) {
				t.Fatalf("chat after sending = %q, open %v", st.Chat, ok)
			}
			if a.HeadlessMessage() != "" || len(a.HeadlessRows()) != 2 || a.HeadlessListSelection() != 1 {
				t.Fatalf("after sending: %q, rows %q, selection %d, want Beta selected", a.HeadlessMessage(), rowTexts(a), a.HeadlessListSelection())
			}
		})
	}
}

type testNetMapGame struct {
	items    []MapChoiceItem
	lobby    NetLobby
	selected string
	started  string
	sentChat []string
	onSend   func()
	closed   bool
}

func (g *testNetMapGame) Lobby() NetLobby         { return g.lobby }
func (g *testNetMapGame) Start()                  {}
func (g *testNetMapGame) Close()                  { g.closed = true }
func (g *testNetMapGame) SelectMap(src string)    { g.selected = src; g.lobby.Selected = src }
func (g *testNetMapGame) StartMap(src string)     { g.started = src }
func (g *testNetMapGame) MapsFeed() MapChoiceFeed { return MapChoiceFeed{First: g.items} }
func (g *testNetMapGame) SendChat(text string) {
	g.sentChat = append(g.sentChat, text)
	sender := "Host"
	if g.lobby.LocalSlot == 1 {
		sender = "Guest"
	}
	g.lobby.Chat = append(g.lobby.Chat, sender+": "+text)
	if g.onSend != nil {
		g.onSend()
	}
}

// TestMapChoiceDrawsEachCaptionAtItsOwnButton renders the page under swapped
// and single-changed captions and compares the pixels of the two button
// rectangles: each caption must change its own button and no other, and the
// button's disabled look must be OK's alone.
func TestMapChoiceDrawsEachCaptionAtItsOwnButton(t *testing.T) {
	render := func(items []MapChoiceItem, ok, cancel string) *image.RGBA {
		t.Helper()
		a := newTestApp(t, appRows(1), okLoader(t))
		a.SetWords(AuthoredWords(), chargenTestFont(), nil)
		a.SetMapChoiceWords(MapChoiceWords{Title: "Select Map", OK: ok, Cancel: cancel, Empty: "No maps"})
		a.OpenMapChoice(items, ScreenMenu, nil)
		pix, err := a.composeScreen()
		if err != nil {
			t.Fatal(err)
		}
		return pix
	}
	diff := func(a, b *image.RGBA, r image.Rectangle) int {
		n := 0
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
					n++
				}
			}
		}
		return n
	}
	items := mapChoiceSampleItems()
	base := render(items, "Okay", "No")
	swapped := render(items, "No", "Okay")
	if diff(base, swapped, testMapOKRect) == 0 || diff(base, swapped, testMapCancelRect) == 0 {
		t.Errorf("swapping the captions changed %d pixels at OK and %d at Cancel, want both changed",
			diff(base, swapped, testMapOKRect), diff(base, swapped, testMapCancelRect))
	}
	okOnly := render(items, "Okay and more", "No")
	if diff(base, okOnly, testMapOKRect) == 0 || diff(base, okOnly, testMapCancelRect) != 0 {
		t.Errorf("changing the OK caption changed %d pixels at OK and %d at Cancel, want OK only",
			diff(base, okOnly, testMapOKRect), diff(base, okOnly, testMapCancelRect))
	}
	noOnly := render(items, "Okay", "No and more")
	if diff(base, noOnly, testMapCancelRect) == 0 || diff(base, noOnly, testMapOKRect) != 0 {
		t.Errorf("changing the Cancel caption changed %d pixels at Cancel and %d at OK, want Cancel only",
			diff(base, noOnly, testMapCancelRect), diff(base, noOnly, testMapOKRect))
	}
	empty := render(nil, "Okay", "No")
	if diff(base, empty, testMapOKRect) == 0 || diff(base, empty, testMapCancelRect) != 0 {
		t.Errorf("an empty list changed %d pixels at OK and %d at Cancel, want OK only (disabled)",
			diff(base, empty, testMapOKRect), diff(base, empty, testMapCancelRect))
	}
}
