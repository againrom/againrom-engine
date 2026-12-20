package game

import (
	"testing"

	"againrom/pkg/ui"
)

// The tavern and school refusals post no message line. A hire refused for its
// price raises the tavern's hire-short room event and nothing else does
// (TAVERN-LINES-022).
func TestTownRefusalsPostNoLineAndHireRefusalRequestsItsSlot(t *testing.T) {
	f := shellFrontEnd()
	s := f.townUI
	rec := addRoomSounds(f)

	if act := s.townSurfaceButton(tavernButtonSleep); act.Msg != "" {
		t.Fatalf("Sleep = %q, want no line even without a shop to restock", act.Msg)
	}

	s.TownSurfaceClick(ui.TownSurfaceControl{Kind: ui.TownSurfaceControlCell, Index: 0}, false)
	f.Town.mercPool[3], f.Town.gold = 2, 49
	from := len(rec.requests)
	if act := s.townSurfaceButton(tavernButtonHire); act.Msg != "" {
		t.Fatalf("refused hire posted %q", act.Msg)
	}
	if keys := rec.keys(from); len(keys) != 1 || !requested(rec, from, "town/shop/nofit.wav") {
		t.Fatalf("hire refusal room sounds = %v, want the tavern hire-short request once", keys)
	}
	from = len(rec.requests)
	act := s.TownSurfaceClick(ui.TownSurfaceControl{Kind: ui.TownSurfaceControlCell, Index: 0}, true)
	if keys := rec.keys(from); act.Msg != "" || len(keys) != 1 || !requested(rec, from, "town/shop/nofit.wav") {
		t.Fatalf("double-click refusal = %q, room sounds %v; want the tavern hire-short request once", act.Msg, keys)
	}
	if f.Town.MercenaryHired(3) || f.Town.Gold() != 49 {
		t.Fatal("refused hire changed the purse or the roster")
	}

	// A hire within the purse still posts its line and raises the hire event,
	// not the refusal.
	f.Town.gold = 1000
	from = len(rec.requests)
	if act := s.townSurfaceButton(tavernButtonHire); act.Msg != "" || !f.Town.MercenaryHired(3) {
		t.Fatalf("hire = %q hired %v", act.Msg, f.Town.MercenaryHired(3))
	}
	if keys := rec.keys(from); len(keys) != 1 || !requested(rec, from, "add.wav") {
		t.Fatalf("hire room sounds = %v, want the tavern hire request once", keys)
	}

	// Training: no selection and a purse below the price post no line and
	// raise no room sound.
	s.room, s.schoolCell = roomSchool, schoolNoSelection
	if act := s.townSurfaceButton(0); act.Msg != "" {
		t.Fatalf("Train without selection = %q", act.Msg)
	}
	s.schoolCell = 0
	f.Town.gold = 0
	level := f.Carried[0].Hero.Skill[1]
	from = len(rec.requests)
	if act := s.townSurfaceButton(0); act.Msg != "" || f.Carried[0].Hero.Skill[1] != level {
		t.Fatalf("Train past the purse = %q, level %d -> %d", act.Msg, level, f.Carried[0].Hero.Skill[1])
	}
	if keys := rec.keys(from); len(keys) != 0 {
		t.Fatalf("training past the purse requested room sounds %v, want none", keys)
	}
	f.Town.gold = 10000
	if act := s.townSurfaceButton(0); act.Msg == "" || f.Carried[0].Hero.Skill[1] != level+1 {
		t.Fatalf("Train within the purse = %q, level %d", act.Msg, f.Carried[0].Hero.Skill[1])
	}
}
