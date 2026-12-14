package sim

import "testing"

// A profile that takes the other game's value of one column answers as that
// game through the column's one routine: the fog stamp's owner gate, the heal
// arm takers, the Self loop, the pickup index write and the recovery byte.
func TestEachProfileColumnTakesTheOtherGamesValue(t *testing.T) {
	columns := []struct {
		name   string
		take   func(p *gameProfile, from gameProfile)
		answer func(w *World) any
	}{
		{"fogOwners", func(p *gameProfile, from gameProfile) { p.fogOwners = from.fogOwners }, func(w *World) any {
			w.relations.Set(1, 2, relationVision)
			return w.fogRevealed(2, 1)
		}},
		{"healArm", func(p *gameProfile, from gameProfile) { p.healArm = from.healArm }, func(w *World) any {
			return w.healArmRules(w.entities[0])
		}},
		{"selfMark", func(p *gameProfile, from gameProfile) { p.selfMark = from.selfMark }, func(w *World) any {
			w.MarkSelfDiplomacy(true, SelfSlot)
			return w.entities[1].SuppressRewards
		}},
		{"pickupIndex", func(p *gameProfile, from gameProfile) { p.pickupIndex = from.pickupIndex }, func(w *World) any {
			a := &w.entities[0].ActorLoad
			a.Present, a.ContainerPresent, a.InsertIndex = true, true, 0
			pickupIndexWrites[w.game.pickupIndex](w, 0, 7)
			return a.InsertIndex
		}},
		{"castRecovery", func(p *gameProfile, from gameProfile) { p.castRecovery = from.castRecovery }, func(w *World) any {
			return w.RecoverySteps(0)
		}},
	}
	games := []ScriptDialect{ScriptROM1, ScriptROM2}
	for _, c := range columns {
		for k, own := range games {
			other := games[1-k]
			answer := func(p gameProfile) any {
				w := outpostWorld(t)
				w.game = p
				return c.answer(w)
			}
			mine, theirs := answer(newGameProfile(own)), answer(newGameProfile(other))
			if mine == theirs {
				t.Fatalf("%s: both games answer %v; the column decides nothing here", c.name, mine)
			}
			p := newGameProfile(own)
			c.take(&p, newGameProfile(other))
			if got := answer(p); got != theirs {
				t.Errorf("%s: dialect %d's profile with dialect %d's value answers %v, want %v", c.name, own, other, got, theirs)
			}
		}
	}
}
