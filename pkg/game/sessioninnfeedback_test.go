package game

import (
	"image"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// Census of the session Inn page's controls: every plaque names an on
// picture and shows it while a press holds it, with or without a card
// chosen, and each control requests the sound the second game's Inn
// requests for its kind: the card the seat grid's helper.wav, Exit out.wav
// at its press, About quest talk.wav at its release, Get none
// (R2-ENGINE-3930).
func TestSessionInnControlsShowTheirPressAndSound(t *testing.T) {
	c := visitCasesOf(67)[1]
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7}}})
	}
	v := visitEnter(t, c)
	s := v.f.townUI
	w, owner := v.f.live.world, s.visit.owner
	policy := w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: 9, Count: 2}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	rec := addRoomSounds(v.f)
	if d, ok := s.composedTown(); ok {
		room := s.displayRoom()
		s.composed.art[d.Town+"/"+room] = &townRoomArt{scene: &town.Art{Frames: map[string][]image.Image{}}, page: recordPageArt(d.Room(room))}
	}
	d, room, ok := s.composedRoom()
	if !ok || !s.questPage() {
		t.Fatal("the session Inn shows no composed quest page")
	}
	addSceneSounds(v.f, d, room)
	r := s.pageRoom(d.Room(room))
	page := s.roomArt(d, room).page
	plaque := map[string]image.Rectangle{}
	for _, b := range r.Buttons {
		if b.On == "" || page.Picture(b.On) == nil || page.Picture(b.On) == page.Picture(b.Off) {
			t.Errorf("plaque %s has no on picture of its own (off %q, on %q)", b.Name, b.Off, b.On)
		}
		plaque[b.Name] = b.Rect.Rectangle()
	}
	pointer := func(action string, at image.Point) {
		t.Helper()
		x, y, ok := v.app.HeadlessNativePoint(at)
		if !ok {
			t.Fatalf("%v is not in the window", at)
		}
		if err := v.app.HeadlessPointer(action, x, y); err != nil {
			t.Fatal(err)
		}
	}
	centre := func(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }
	paint := func() *image.RGBA {
		dst := image.NewRGBA(image.Rect(0, 0, 640, 480))
		s.roomView(room).Paint(dst)
		return dst
	}
	same := func(a, b *image.RGBA, r image.Rectangle) bool {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
					return false
				}
			}
		}
		return true
	}
	// press holds the named plaque, reports whether the page shows it held
	// and the sounds it requested, then leaves the panel and returns.
	press := func(name string) (bool, []string) {
		t.Helper()
		at := centre(plaque[name])
		pointer("move", at)
		rest := paint()
		from := len(rec.requests)
		pointer("press", at)
		keys := rec.keys(from)
		rec.endAll()
		held := s.composed.held > 0 && !same(rest, paint(), plaque[name])
		pointer("move", image.Pt(481, 10))
		if s.composed.held == 0 {
			t.Fatalf("%s forgotten inside the panel", name)
		}
		pointer("move", image.Pt(320, 240))
		if s.composed.held != 0 {
			t.Fatalf("%s still held outside the panel", name)
		}
		pointer("move", at)
		pointer("release", at)
		if s.composed.held != 0 {
			t.Fatalf("the release left plaque %d held", s.composed.held)
		}
		return held, keys
	}
	if held, keys := press("get"); !held || len(keys) != 0 {
		t.Errorf("Get with no card chosen: held %v, sounds %v; want its press and no sound", held, keys)
	}
	from := len(rec.requests)
	s.SelectTownSquare(1)
	if !requested(rec, from, "town/inn/helper.wav") {
		t.Errorf("choosing a card requested %v, want town/inn/helper.wav", rec.keys(from))
	}
	for _, want := range []struct {
		name  string
		sound []string
	}{{"get", nil}, {"about", nil}, {"leave", []string{"inn-interior:out.wav"}}} {
		held, keys := press(want.name)
		if !held || len(keys) != len(want.sound) {
			t.Errorf("plaque %s: held %v, sounds %v; want its on picture and %v", want.name, held, keys, want.sound)
		}
	}
	if !s.MissionShopOpen() {
		t.Fatal("a cancelled press left the Inn")
	}
	// Get acts on the chosen card; the action lists the page's rows again,
	// the offer added above among them. Exit then acts on its release.
	// About quest requests talk.wav on its release over the plaque.
	at := centre(plaque["about"])
	pointer("move", at)
	pointer("press", at)
	from = len(rec.requests)
	pointer("release", at)
	if !requested(rec, from, "talk.wav") {
		t.Errorf("About quest released on its plaque requested %v, want talk.wav", rec.keys(from))
	}
	// A kind with no text of its own says the default one in a box.
	if s.TownBox() == "" {
		t.Error("About quest opened no box")
	}
	s.CloseTownBox()
	for _, name := range []string{"get", "leave"} {
		at := centre(plaque[name])
		pointer("move", at)
		from = len(rec.requests)
		pointer("press", at)
		if name == "leave" && !requested(rec, from, "out.wav") {
			t.Errorf("Exit pressed requested %v, want out.wav", rec.keys(from))
		}
		from = len(rec.requests)
		pointer("release", at)
	}
	if requested(rec, from, "out.wav") || s.MissionShopOpen() {
		t.Errorf("Exit released on its plaque requested %v, Inn open %v; want no second sound and the Inn left", rec.keys(from), s.MissionShopOpen())
	}
}
