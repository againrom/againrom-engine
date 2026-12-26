package game

import (
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/ui"
)

type gatedMapReader struct {
	names   []string
	data    map[string][]byte
	gates   map[string]chan struct{}
	entered map[string]chan struct{}
	reads   atomic.Int32
}

func (r *gatedMapReader) Names() []string { return slices.Clone(r.names) }

func (r *gatedMapReader) Read(name string) ([]byte, error) {
	r.reads.Add(1)
	if ch := r.entered[name]; ch != nil {
		close(ch)
	}
	if ch := r.gates[name]; ch != nil {
		<-ch
	}
	b, ok := r.data[name]
	if !ok {
		return nil, errors.New("missing map")
	}
	return b, nil
}

func TestMultiplayerMapFeedStreamsInDiscoveryOrderAndStops(t *testing.T) {
	levels := [4]string{"Easy", "Medium", "Hard", "Horror!"}
	for _, tc := range []struct {
		name   string
		game   base.Game
		makeMP func(*testing.T, string, uint32, uint32) []byte
		bounds levelBounds
	}{
		{"first", base.GameROM1, synthFirstMap, levelBounds{}},
		{"second", base.GameROM2, synthSecondMap, levelBounds{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := MultiplayerMapRuleOf(tc.game)

			// Unsorted discovery order with corrupt, single-player, bounded and late entries.
			gateSecond := make(chan struct{})
			enteredSecond := make(chan struct{})
			reader := &gatedMapReader{
				names: []string{
					"z_first.alm",
					"corrupt.alm",
					"solo.alm",
					"a_second.alm",
					"m_third.alm",
				},
				data: map[string][]byte{
					"z_first.alm":  tc.makeMP(t, "First", 4, 1),
					"corrupt.alm":  []byte("not a valid map"),
					"solo.alm":     tc.makeMP(t, "Solo", 1, 1),
					"a_second.alm": tc.makeMP(t, "Second", 2, 4),
					"m_third.alm":  tc.makeMP(t, "Third", 4, 2),
				},
				gates:   map[string]chan struct{}{"a_second.alm": gateSecond},
				entered: map[string]chan struct{}{"a_second.alm": enteredSecond},
			}

			feed := StartMultiplayerMapFeed(reader, "", "", 0, rule, levels, "Level %d", tc.bounds)
			if len(feed.First) != 1 || feed.First[0].Source != "z_first.alm" {
				t.Fatalf("First = %+v, want [z_first.alm]", feed.First)
			}
			// Wait deterministically until the goroutine reached the gated second map.
			<-enteredSecond
			// Nothing else is delivered while a_second.alm is gated.
			select {
			case got := <-feed.Items:
				t.Fatalf("unexpected row before gate release: %+v", got)
			default:
			}
			close(gateSecond)

			var got []ui.MapChoiceItem
			got = append(got, feed.First...)
			for it := range feed.Items {
				got = append(got, it)
			}
			sources := make([]string, len(got))
			for i, it := range got {
				sources[i] = it.Source
			}
			want := []string{"z_first.alm", "a_second.alm", "m_third.alm"}
			if !slices.Equal(sources, want) {
				t.Fatalf("discovery order = %v, want %v", sources, want)
			}
			if tc.game == base.GameROM2 && got[1].Row.Choosable {
				t.Fatalf("late level-4 map %+v should not be choosable under bounds %+v", got[1], tc.bounds)
			}
			if !got[2].Row.Choosable {
				t.Fatalf("late admitted map %+v should be choosable", got[2])
			}

			// Whole-list BuildMapList drains the same feed and keeps sorted order.
			whole := BuildMapList(&gatedMapReader{names: reader.names, data: reader.data}, nil)
			var wholeSources []string
			for _, e := range whole {
				wholeSources = append(wholeSources, e.Source)
			}
			wantWhole := []string{"a_second.alm", "corrupt.alm", "m_third.alm", "solo.alm", "z_first.alm"}
			if !slices.Equal(wholeSources, wantWhole) {
				t.Fatalf("BuildMapList order = %v, want %v", wholeSources, wantWhole)
			}

			// Stop halts discovery immediately before reading further files.
			gateStop := make(chan struct{})
			enteredStop := make(chan struct{})
			stopReader := &gatedMapReader{
				names: []string{"z_first.alm", "a_second.alm", "m_third.alm"},
				data: map[string][]byte{
					"z_first.alm":  tc.makeMP(t, "First", 4, 1),
					"a_second.alm": tc.makeMP(t, "Second", 4, 1),
					"m_third.alm":  tc.makeMP(t, "Third", 4, 1),
				},
				gates:   map[string]chan struct{}{"a_second.alm": gateStop},
				entered: map[string]chan struct{}{"a_second.alm": enteredStop},
			}
			stopped := StartMultiplayerMapFeed(stopReader, "", "", 0, rule, levels, "Level %d", tc.bounds)
			<-enteredStop
			stopped.Stop()
			close(gateStop)
			for range stopped.Items {
			}
			if n := stopReader.reads.Load(); n != 2 {
				t.Fatalf("reads after Stop = %d, want 2 (m_third.alm never read)", n)
			}

			// Empty source closes cleanly with no rows.
			empty := StartMultiplayerMapFeed(&gatedMapReader{}, "", "", 0, rule, levels, "Level %d", tc.bounds)
			if len(empty.First) != 0 || empty.Items != nil {
				t.Fatalf("empty feed = %+v, want empty closed feed", empty)
			}
		})
	}
}
