package game

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"againrom/pkg/sim"
)

// sessionAward has the hero kill one more monster of its own kind word, so
// the repeat-kill cut leaves its pay whole, and answers once the hero's
// experience has risen.
func sessionAward(t *testing.T, f *FrontEnd, kind uint16) {
	t.Helper()
	w, mw := f.live.world, f.live
	hero := secondMissionActor(t, w)
	victim, err := w.CheatSummon(sim.Entity{Owner: 3, HP: 1, MaxHP: 1, DyingTime: 8, XPValue: 40, KindWord: 100 + kind},
		nil, [sim.EquipSlots]sim.ItemInstance{}, hero.X+1, hero.Y)
	if err != nil {
		t.Fatal(err)
	}
	for tick := 0; tick < 3000 && secondMissionActor(t, w).SkillXP == hero.SkillXP; tick++ {
		mw.strike(uint32(hero.ID), uint32(victim))
		mw.tick()
	}
	if secondMissionActor(t, w).SkillXP == hero.SkillXP {
		t.Fatalf("the kill paid no experience, still %v", hero.SkillXP)
	}
}

// In both games a session's experience award writes the character file when
// more than 15000 ms (strictly) have passed since the file was last written,
// and the first award writes it. The second game writes the gold the kill pays
// at once (R2-ENGINE-4444); with that off its award keeps the same gap.
func TestSessionExperienceWritesTheFileAfterMoreThanFifteenSeconds(t *testing.T) {
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			now := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
			sessionNow = func() time.Time { return now }
			t.Cleanup(func() { sessionNow = nil })
			f, _, dir, _, _ := returnSession(t, c)
			path := filepath.Join(dir, c.file)
			old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			stamp := func() {
				if err := os.Chtimes(path, old, old); err != nil {
					t.Fatal(err)
				}
			}
			written := func() bool {
				fi, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				return !fi.ModTime().Equal(old)
			}
			stamp()
			sessionAward(t, f, 9)
			if got, want := written(), f.files().characters.purse; got != want || want != (c.name == "rom2-en") {
				t.Fatalf("a kill that pays gold, at +0s: file written %v, want %v", got, want)
			}
			f.live.mission.buildings.stepped = dealNothing
			sessionAward(t, f, 8)
			// The setup's kill is the first award: the session wrote the
			// file at that moment, which starts the gap.
			stamp()
			for n, step := range []struct {
				after time.Duration
				write bool
			}{
				{10 * time.Second, false},
				{5 * time.Second, false},
				{time.Millisecond, true},
				{15 * time.Second, false},
				{time.Millisecond, true},
			} {
				now = now.Add(step.after)
				sessionAward(t, f, uint16(n))
				if got := written(); got != step.write {
					t.Fatalf("award %d at +%v: file written %v, want %v", n+1, step.after, got, step.write)
				}
				stamp()
			}
		})
	}
}
