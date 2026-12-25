package game

import (
	"testing"

	"againrom/pkg/sim"
)

// A right click on a book cell sets a mage to cast by himself, and he still
// does in the next mission (R2-ENGINE-2995). Both games.
func TestReleaseAnAutomaticSpellStaysForTheNextMission(t *testing.T) {
	const fireArrow = 1
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	f.Options = OptionsStore{}
	app := f.App("automatic spell")
	t.Cleanup(app.StopAudio)
	app.Layout(1024, 768)
	party := MissionPartyAs(true, f.StartWeapon.Value(), f.Bodies, f.Table)
	party[0].KnownSpells |= 1 << fireArrow
	n := f.NewGameMission()
	if err := app.OpenMission(f.MissionOpenerWith(n, party)); err != nil {
		t.Fatal(err)
	}
	live := f.live
	for i := 0; i < 16 && app.HeadlessNoticeOpen(); i++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	hero := live.mission.ids[0]
	spellbookShow(t, app, live, hero)
	pausedAutocastRightClick(t, app, fireArrow)
	live.stopped = false
	for range 4 {
		if err := attackMoveStep(app); err != nil {
			t.Fatal(err)
		}
	}
	if e, _ := live.entity(hero); e.AutoSpell != fireArrow {
		t.Fatalf("the right click set spell %d, want %d", e.AutoSpell, fireArrow)
	}
	state := live.mission.state
	if next, message := f.FinishMission(n, state.Party, live.world, state.Start.IDs); next < 0 {
		t.Fatal("mission return refused:", message)
	}
	carried := f.NextParty()
	if len(carried) == 0 || carried[0].AutoSpell != fireArrow {
		t.Fatalf("the town party lost the spell: %+v", carried)
	}
	if err := app.OpenMission(f.MissionOpenerWith(n, carried)); err != nil {
		t.Fatal(err)
	}
	if e, _ := f.live.entity(f.live.mission.ids[0]); e.AutoSpell != fireArrow || e.Owner != sim.SelfSlot {
		t.Fatalf("the next mission opened with spell %d for player %d, want %d", e.AutoSpell, e.Owner, fireArrow)
	}

	// A save may hold a spell no unit casts by itself: the mark goes, with words.
	for _, r := range f.live.world.Spells() {
		if sim.CastsUnbidden(r) {
			continue
		}
		carried[0].AutoSpell = r.ID
		if err := app.OpenMission(f.MissionOpenerWith(n, carried)); err != nil {
			t.Fatal(err)
		}
		e, _ := f.live.entity(f.live.mission.ids[0])
		if got := f.live.autocastShown(e.ID, e.AutoSpell); got != 0 || len(f.live.view.MessageLines()) == 0 {
			t.Errorf("spell %d stands as %d with messages %v", r.ID, got, f.live.view.MessageLines())
		}
	}
}
