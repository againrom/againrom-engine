package game

import "testing"

// A placed guard's record is what the original constructs: no name, no book
// and its constructor's mover. The original's guard searches the radius the
// mover holds (R2-ENGINE-1438, R2-ENGINE-2875) and speakers are picked among
// the named actors (HERO-NAME-079).
func TestSavedGuardRecordHoldsWhatTheOriginalConstructs(t *testing.T) {
	f, _, raw := startSecondMissionFixture(t, secondGuardMission())
	doc := checkSecondMissionFile(t, raw, 10)
	for _, id := range []uint16{7, 8} {
		e := poolEntity(t, f.live.world, id)
		at := secondActorRecordAt(t, &doc, "Human", e.X, e.Y)
		if m := at.mover; m[8] != 5 || m[9] != 0xff || moverWord(m, 0x82) != uint16(e.X)|uint16(e.Y)<<8 || moverWord(m, 0x84) != 0x8080 {
			t.Errorf("guard %d: radius %d, +9 %#x, entry %#x %#x", id, m[8], m[9], moverWord(m, 0x82), moverWord(m, 0x84))
		}
		if book, err := savedStructureValue(at.r, "HasSpellbook"); err != nil || book != 0 {
			t.Errorf("guard %d: book %d, %v", id, book, err)
		}
		for _, text := range at.r.Texts {
			if text.Name == "Name" && text.Value != "" {
				t.Errorf("guard %d: name %q", id, text.Value)
			}
		}
	}
}
