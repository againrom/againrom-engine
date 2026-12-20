package game

import (
	"testing"

	"againrom/pkg/sim"
)

// A companion the betrayal script gave to Veglud's player is no longer one of
// the local player's characters: her own Light cast still trains her school,
// but the message line states no skill increase for her.
func TestBetrayedCompanionCastPostsNoSkillNotice(t *testing.T) {
	x := startBetrayal130(t, false)
	x.prerequisite(t, false)
	x.transfer(t, false)
	const light = sim.SpellID(15)
	w := x.f.live.world
	if rows := x.f.live.skillRises(); rows != nil {
		t.Fatalf("before the cast: %q", rows)
	}
	before := x.entity(t, x.companion)
	var rows []string
	risen := false
	for i := 0; i < 400 && !risen; i++ {
		var cmds []sim.Command
		if i%100 == 0 {
			cmds = []sim.Command{sim.Cast(x.companion, x.companion, light)}
		}
		sim.Step(w, cmds)
		rows = append(rows, x.f.live.skillRises()...)
		risen = x.entity(t, x.companion).Skill != before.Skill
	}
	after := x.entity(t, x.companion)
	if !risen || after.Owner != 8 {
		t.Fatalf("control: the former companion's cast raised no skill: owner %d, skills %v -> %v", after.Owner, before.Skill, after.Skill)
	}
	if rows != nil {
		t.Fatalf("owner %d raised %v -> %v and posted %q, want no notice", after.Owner, before.Skill, after.Skill, rows)
	}
}
