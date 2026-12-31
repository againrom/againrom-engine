package game

import (
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/sim"
)

// A companion the betrayal script gave to Veglud's player is no longer one of
// the local player's characters: a cast from her own book still trains its school,
// but the message line states no skill increase for her.
func TestBetrayedCompanionCastPostsNoSkillNotice(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	x := startBetrayal130(t, false)
	x.prerequisite(t, false)
	x.transfer(t, false)
	w := x.f.live.world
	var own sim.SpellID
	var school uint32
	for id := uint32(1); id < 32 && own == 0; id++ {
		if rule, ok := w.Spell(id); ok && x.entity(t, x.companion).KnownSpells&(1<<id) != 0 && sim.SpellMayTargetCaster(rule) {
			own, school = sim.SpellID(id), uint32(rule.School)
		}
	}
	if own == 0 {
		t.Fatal("her book has no spell she can cast at herself")
	}
	if rows := x.f.live.skillRises(); rows != nil {
		t.Fatalf("before the cast: %q", rows)
	}
	before := x.entity(t, x.companion)
	var rows []string
	risen := false
	for i := 0; i < 2400 && !risen; i++ {
		var cmds []sim.Command
		// A repeated cast order waits for the group pass again (AI-356).
		_, casting := runningBook(x.f, x.companion)
		if now := x.entity(t, x.companion); !casting && !now.PendingOrder.IsCastRow() {
			cmds = []sim.Command{sim.Cast(x.companion, x.companion, own)}
		}
		sim.Step(w, cmds)
		rows = append(rows, x.f.live.skillRises()...)
		risen = x.entity(t, x.companion).Skill[school] > before.Skill[school]
	}
	after := x.entity(t, x.companion)
	if !risen || after.Owner != 8 {
		t.Fatalf("control: the former companion's cast raised no skill: owner %d, skills %v -> %v", after.Owner, before.Skill, after.Skill)
	}
	if rows != nil {
		t.Fatalf("owner %d raised %v -> %v and posted %q, want no notice", after.Owner, before.Skill, after.Skill, rows)
	}
}
