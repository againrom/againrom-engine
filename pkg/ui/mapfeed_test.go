package ui

import (
	"fmt"
	"slices"
	"testing"
)

func TestMapRefreshKeepsTheHostsChoiceThroughTheLastBatch(t *testing.T) {
	for name, a := range multiplayerApps(t) {
		t.Run(name, func(t *testing.T) {
			a.SetMapChoiceWords(MapChoiceWords{Extras: name == "second"})
			items := mapChoiceSampleItems()
			host := &testNetMapGame{items: items, lobby: NetLobby{Host: true, Ready: true}}
			a.flow.openNetMapChoice("host.chr", host)
			a.flow.loadList.Select(2)
			a.flow.pollMapChoice()
			refresh := func() chan MapChoiceItem {
				ch := make(chan MapChoiceItem, 2)
				a.flow.refreshMapChoiceFeed(MapChoiceFeed{First: items[:1], Items: ch}, host.selected)
				a.flow.pollMapChoice()
				if host.selected != items[2].Source {
					t.Fatalf("published %q while looking for %q", host.selected, items[2].Source)
				}
				return ch
			}
			ch := refresh()
			if err := a.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
			if host.started != "" || !a.flow.controlBlocked(a.flow.loadView(), saveWriteControl) {
				t.Fatalf("allowed start on a temporary row: %q", host.started)
			}
			ch <- items[1]
			ch <- items[2]
			close(ch)
			a.flow.pollMapChoice()
			if got := a.HeadlessListSelection(); got != 2 || host.selected != items[2].Source {
				t.Fatalf("after close selected %d, published %q", got, host.selected)
			}
			if err := a.HeadlessKey("enter"); err != nil || host.started != items[2].Source {
				t.Fatalf("after refresh started %q: %v", host.started, err)
			}
			ch = refresh()
			a.flow.loadUI.pressRow(a.flow.loadList, true, true, 0, false)
			ch <- items[2]
			close(ch)
			a.flow.pollMapChoice()
			if host.selected != items[0].Source {
				t.Fatalf("ignored a press on the first row, published %q", host.selected)
			}
			a.flow.loadList.Select(1)
			a.flow.pollMapChoice()
			ch = refresh()
			ch <- items[1]
			a.flow.pollMapChoice()
			a.flow.loadList.Select(1)
			a.flow.pollMapChoice()
			ch <- items[2]
			close(ch)
			a.flow.pollMapChoice()
			if got := a.HeadlessListSelection(); got != 1 || host.selected != items[1].Source {
				t.Fatalf("new choice lost, selected %d, published %q", got, host.selected)
			}
		})
	}
}

func TestMapChoiceFeedAppendsKeepsSelectionScrollStopsAndReopens(t *testing.T) {
	for _, tc := range []struct {
		name   string
		extras bool
	}{
		{"first", false},
		{"second", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := multiplayerApps(t)[tc.name]
			a.SetWords(AuthoredWords(), chargenTestFont(), nil)
			a.SetMapChoiceWords(MapChoiceWords{
				Extras: tc.extras,
				Title:  "Select Map",
				OK:     "OK",
				Cancel: "Cancel",
				Empty:  "No maps",
			})

			item := func(i int) MapChoiceItem {
				text := fmt.Sprintf("map%02d.alm - Map %02d", i, i)
				if tc.extras {
					text = fmt.Sprintf("Map %02d\t64x64\tEasy", i)
				}
				return MapChoiceItem{
					Source: fmt.Sprintf("map%02d.alm", i),
					Row:    PickerRow{Text: text, Choosable: true},
				}
			}

			// Open with an active channel holding no rows yet, then feed rows by channel.
			ch := make(chan MapChoiceItem, 16)
			stopped := 0
			var res MapChoiceResult
			a.OpenMapChoiceFeed(MapChoiceFeed{
				Items: ch,
				Stop:  func() { stopped++ },
			}, ScreenMenu, func(r MapChoiceResult) { res = r })
			if len(a.HeadlessRows()) != 0 {
				t.Fatalf("rows before first arrival = %d, want 0", len(a.HeadlessRows()))
			}
			if a.HeadlessMessage() == "No maps" {
				t.Fatalf("empty message shown while feed is still open")
			}

			// First row arrives and becomes selected (row 0, with icon when Extras is set).
			ch <- item(1)
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			rows := a.HeadlessRows()
			if len(rows) != 1 || a.HeadlessListSelection() != 0 {
				t.Fatalf("after first row: len=%d sel=%d, want 1 and 0", len(rows), a.HeadlessListSelection())
			}
			if tc.extras && rows[0].Icon == nil {
				t.Fatalf("second game: first row did not get selection icon")
			}

			// Append enough rows to scroll, plus a duplicate source that must be ignored.
			for i := 2; i <= 12; i++ {
				ch <- item(i)
			}
			ch <- item(3)
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			if len(a.HeadlessRows()) != 12 {
				t.Fatalf("after batch: len=%d, want 12 (no lost or duplicate rows)", len(a.HeadlessRows()))
			}

			// Move selection and scroll window, then append more rows: both must stay put.
			for range 11 {
				if err := a.HeadlessKey("down"); err != nil {
					t.Fatal(err)
				}
			}
			selBefore := a.HeadlessListSelection()
			topBefore, _ := a.flow.loadList.Visible()
			if selBefore != 11 || topBefore == 0 {
				t.Fatalf("before late rows: sel=%d top=%d, want sel=11 and scrolled top>0", selBefore, topBefore)
			}
			for i := 13; i <= 16; i++ {
				ch <- item(i)
			}
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			topAfter, _ := a.flow.loadList.Visible()
			if len(a.HeadlessRows()) != 16 || a.HeadlessListSelection() != selBefore || topAfter != topBefore {
				t.Fatalf("after late rows: len=%d sel=%d top=%d, want 16, %d, %d",
					len(a.HeadlessRows()), a.HeadlessListSelection(), topAfter, selBefore, topBefore)
			}

			// Leaving the page stops the feed immediately; further channel sends are ignored.
			if err := a.HeadlessKey("escape"); err != nil {
				t.Fatal(err)
			}
			if a.Screen() != ScreenMenu || res.OK || stopped != 1 {
				t.Fatalf("escape left screen=%v ok=%v stopped=%d, want ScreenMenu false 1", a.Screen(), res.OK, stopped)
			}
			ch <- item(17)
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			if len(a.flow.saves) != 16 {
				t.Fatalf("row arrived after close: saves len=%d, want 16", len(a.flow.saves))
			}

			// Empty feed closing shows the empty message and disables OK.
			emptyCh := make(chan MapChoiceItem)
			a.OpenMapChoiceFeed(MapChoiceFeed{Items: emptyCh}, ScreenMenu, nil)
			close(emptyCh)
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			if a.HeadlessMessage() != "No maps" || len(a.HeadlessRows()) != 0 {
				t.Fatalf("empty feed left msg=%q rows=%d, want %q and 0", a.HeadlessMessage(), len(a.HeadlessRows()), "No maps")
			}
			if err := a.HeadlessKey("escape"); err != nil {
				t.Fatal(err)
			}

			// Reopening through CharacterFiles.MapsFeed starts a fresh search each time.
			calls := &characterStoreCalls{rows: []SaveEntry{{Name: "h.chr", Label: "Hero"}}}
			files := fakeCharacterFiles(calls)
			var feedStarts, feedStops int
			files.MapsFeed = func(string) MapChoiceFeed {
				feedStarts++
				c := make(chan MapChoiceItem, 2)
				c <- item(feedStarts*10 + 1)
				return MapChoiceFeed{
					First: []MapChoiceItem{item(feedStarts * 10)},
					Items: c,
					Stop:  func() { feedStops++ },
				}
			}
			files.Enter = func(string, string) (MapOpener, error) { return nil, fmt.Errorf("stop") }
			a.SetCharacterFiles(files)
			a.OpenCharacters()
			a.flow.chooseCharacterMap("h.chr")
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			gotFirst := []string{a.flow.saves[0].Name, a.flow.saves[1].Name}
			if !slices.Equal(gotFirst, []string{"map10.alm", "map11.alm"}) {
				t.Fatalf("first open = %v, want [map10.alm map11.alm]", gotFirst)
			}
			if err := a.HeadlessKey("escape"); err != nil {
				t.Fatal(err)
			}
			if feedStops != 1 {
				t.Fatalf("stops after first close = %d, want 1", feedStops)
			}
			a.flow.chooseCharacterMap("h.chr")
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			gotSecond := []string{a.flow.saves[0].Name, a.flow.saves[1].Name}
			if feedStarts != 2 || !slices.Equal(gotSecond, []string{"map20.alm", "map21.alm"}) {
				t.Fatalf("reopen starts=%d rows=%v, want 2 and [map20.alm map21.alm]", feedStarts, gotSecond)
			}
			if err := a.HeadlessKey("escape"); err != nil {
				t.Fatal(err)
			}
			if feedStops != 2 {
				t.Fatalf("stops after second close = %d, want 2", feedStops)
			}
		})
	}
}
