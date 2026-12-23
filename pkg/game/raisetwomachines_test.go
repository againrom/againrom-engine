package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// A skill raised while its owner's window is open gives both machines of a
// network game the same numbers, from the experience the hero holds.
func TestARaisedSkillLeavesBothMachinesEqual(t *testing.T) {
	w1, m1 := undressMission(t, 1, nil)
	w2, m2 := undressMission(t, 2, nil)
	for _, w := range []*sim.World{w1, w2} {
		var levels [data.SkillSlots]int32
		e, _ := w.Entity(7)
		levels = e.Skill
		levels[2]++
		if !w.SetSkillLevels(7, levels) {
			t.Fatal("no raise")
		}
	}
	for range 2 {
		m1.tick()
		m2.tick()
	}
	a, _ := w1.Entity(7)
	b, _ := w2.Entity(7)
	if w1.Hash() != w2.Hash() {
		t.Fatalf("the machines part: maximum health %d and %d", a.MaxHP, b.MaxHP)
	}
}
