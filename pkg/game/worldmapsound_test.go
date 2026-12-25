package game

import (
	"image"
	"slices"
	"testing"

	"againrom/pkg/town"
	"againrom/pkg/ui"
)

type routeVoice struct{ playing bool }

func (v *routeVoice) Playing() bool { return v.playing }
func (v *routeVoice) Stop()         { v.playing = false }

// secondTravel is a second-game map with a travel running and every sound
// request recorded with its voice.
func secondTravel(t *testing.T) (*worldMapState, *[]string, *[]*routeVoice) {
	t.Helper()
	a, b := image.Pt(20, 50), image.Pt(620, 50)
	s := secondMapState(t, secondMapSelect, image.Pt(320, 300), secondRecord(1, 21, a), secondRecord(2, 2, b))
	s.aim(image.Pt(619, 50))
	s.startTravel(s.hovered)
	s.route = make([]image.Point, 10*worldMapRouteReveal)
	var keys []string
	var voices []*routeVoice
	s.play = func(key string) town.Voice {
		v := &routeVoice{playing: true}
		keys, voices = append(keys, key), append(voices, v)
		return v
	}
	return s, &keys, &voices
}

// While the route grows, Point2 starts first and each later start is the
// other sound once the current one has no channel; none starts while the
// current one plays or once the reveal has reached the route's end
// (R2-ENGINE-463).
func TestSecondMapRouteSoundsAlternateFromPointTwo(t *testing.T) {
	s, keys, voices := secondTravel(t)
	if len(s.route) < 4*worldMapRouteReveal {
		t.Fatalf("the route has %d points, too short to alternate", len(s.route))
	}
	s.tick()
	if !slices.Equal(*keys, []string{"point2.wav"}) {
		t.Fatalf("first tick requests %v, want point2.wav", *keys)
	}
	s.tick()
	s.tick()
	if len(*keys) != 1 {
		t.Fatalf("a playing sound was followed by %v", *keys)
	}
	(*voices)[0].playing = false
	s.tick()
	(*voices)[1].playing = false
	s.tick()
	(*voices)[2].playing = false
	s.tick()
	want := []string{"point2.wav", "point1.wav", "point2.wav", "point1.wav"}
	if !slices.Equal(*keys, want) {
		t.Fatalf("requests %v, want %v", *keys, want)
	}
	for i := 0; i < len(s.route); i++ {
		for _, v := range *voices {
			v.playing = false
		}
		if s.tick() {
			break
		}
	}
	n := len(*keys)
	for _, v := range *voices {
		v.playing = false
	}
	s.tick()
	if len(*keys) != n {
		t.Fatalf("a sound started with the reveal past the route's end")
	}
	// A travel to the place the party stands at asks for no sound.
	s, keys, _ = secondTravel(t)
	s.route = s.route[:2]
	s.tick()
	if len(*keys) != 0 {
		t.Fatalf("a travel to the same place requests %v", *keys)
	}
}

// The first game asks for a last sound until one point is left. The second
// tests the counter its paint has reached, 16 points on, and so stops earlier
// (TOWN-815, R2-ENGINE-463, R2-ENGINE-5162).
func TestTheLastRoutePointSoundsInTheSecondGameAlone(t *testing.T) {
	for game, silent := range map[string]int{"rom1": 1, "rom2": 17} {
		for left, want := range map[int]int{silent: 0, silent + 1: 1} {
			s, keys, _ := secondTravel(t)
			s.assets.desc = worldMapDescriptions[game]
			s.shown = len(s.route) - left
			if s.routeSound(); len(*keys) != want {
				t.Fatalf("%s: with %d points left the map asks for %v, want %d sounds", game, left, *keys, want)
			}
		}
	}
}

// Leaving the map stops both sounds and forgets them.
func TestSecondMapLeaveStopsRouteSounds(t *testing.T) {
	s, _, voices := secondTravel(t)
	s.tick()
	(*voices)[0].playing = true
	s.stopSounds(func(v town.Voice) { v.Stop() })
	if (*voices)[0].playing || s.voices[0] != nil || s.voices[1] != nil {
		t.Fatal("a route sound outlived the map")
	}
}

// Both descriptions name the two route sounds. The first game's alone names
// card sounds, the second's alone the sheets that wrap the counters.
func TestMapDescriptionsNameSoundsAndCycles(t *testing.T) {
	for game, want := range map[string]struct {
		cards []string
		cycle WorldMapCycle
	}{
		"rom1": {cards: []string{"scrollup.wav", "scrolldn.wav"}},
		"rom2": {cycle: WorldMapCycle{Markers: "flag1", Party: "flag"}},
	} {
		d := worldMapDescriptions[game]
		if d.Sounds == nil || !slices.Equal(d.Sounds.Route, []string{"point1.wav", "point2.wav"}) || !slices.Equal(d.Sounds.Cards, want.cards) {
			t.Fatalf("%s sounds = %+v", game, d.Sounds)
		}
		if d.Cycle != want.cycle {
			t.Fatalf("%s cycle = %+v", game, d.Cycle)
		}
	}
}

// A card sounds as it opens and as it closes, never over its own playing
// sound, and a chosen card is silent (TOWN-815).
func TestFirstMapCardsSoundOpeningAndClosing(t *testing.T) {
	s := secondMapState(t, secondMapSelect, image.Pt(200, 300), secondRecord(1, 21, image.Pt(100, 200)))
	s.assets.desc = worldMapDescriptions["rom1"]
	s.current = s.home() // the cards show only while the party stands in its town
	var keys []string
	var voices []*routeVoice
	s.play = func(key string) town.Voice {
		v := &routeVoice{playing: true}
		keys, voices = append(keys, key), append(voices, v)
		return v
	}
	card, off := ui.WorldMapCardRect(0).Min.Add(image.Pt(5, 5)), image.Pt(400, 400)
	step := func(p image.Point, want ...string) {
		t.Helper()
		worldMapHover(scrollCampaign{s}, p, true)
		if !slices.Equal(keys, want) {
			t.Fatalf("at %v requests %v, want %v", p, keys, want)
		}
	}
	step(off)
	step(card, "scrollup.wav")
	step(card.Add(image.Pt(1, 0)), "scrollup.wav")
	step(off, "scrollup.wav", "scrolldn.wav")
	step(card, "scrollup.wav", "scrolldn.wav")
	for _, v := range voices {
		v.playing = false
	}
	step(off, "scrollup.wav", "scrolldn.wav", "scrolldn.wav")
	step(card, "scrollup.wav", "scrolldn.wav", "scrolldn.wav", "scrollup.wav")
	s.selected, s.crossOnly = 0, true
	step(off, "scrollup.wav", "scrolldn.wav", "scrolldn.wav", "scrollup.wav")
}

// Marker frames follow Flag1's frame count and the party's frames Flag's,
// whatever the drawn sheet's own length (R2-ENGINE-430).
func TestSecondMapFramesWrapByTheNamedSheets(t *testing.T) {
	s := secondMapState(t, secondMapSelect, image.Pt(200, 300), secondRecord(1, 21, image.Pt(100, 100)))
	s.assets.markCycle, s.assets.partyCycle = 3, 2
	s.aim(image.Pt(100, 100))
	for tick := 0; tick < 12; tick++ {
		wantMark := s.assets.rules[0][tick%3%len(s.assets.rules[0])]
		if got, _ := s.marker(0); got != image.Image(wantMark) {
			t.Fatalf("tick %d: marker is not frame %d of Flag1's cycle of 3", tick, tick%3)
		}
		party := s.assets.mode(s.mode).party
		if got := s.assets.flagFrame(s.mode, s.frame); got != party[tick%2] {
			t.Fatalf("tick %d: party is not frame %d of Flag's cycle of 2", tick, tick%2)
		}
		s.tick()
	}
}

// The first game's counters wrap by the drawn sheet's own frame count.
func TestFirstMapFramesWrapByTheirOwnSheet(t *testing.T) {
	s := secondMapState(t, secondMapSelect, image.Pt(200, 300))
	s.assets.desc = worldMapDescriptions["rom1"]
	party := s.assets.mode(s.mode).party
	for n := 0; n < 10; n++ {
		if s.assets.flagFrame(s.mode, n) != party[n%len(party)] {
			t.Fatalf("frame %d does not wrap by the sheet's %d frames", n, len(party))
		}
	}
}
