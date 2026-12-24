package game

import (
	"testing"

	"againrom/pkg/sim"
)

// A second-game player enters while a bowman draws, before his shot leaves and
// again after it, and both engines go on from one world: the shot leaves on one
// tick and once.
func TestAPlayerEntersWhileABowmanDraws(t *testing.T) {
	const delay, charge = 90, 250
	c := visitCasesOf(66)[1]
	made := c.front
	c.front = func(t *testing.T) *FrontEnd {
		f := made(t)
		units, set := shotArchive(t)
		units.Classes[shotClassArcher].ShootDelay = delay
		f.Units, f.Projectiles = units, set
		return f
	}
	s := openRulesSession(t, c, [2]string{})
	if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
		t.Fatal(err)
	}
	s.step(t, "the host alone", func() bool { return s.f[0].live != nil && s.f[0].live.world.Tick() > 20 })
	host := s.f[0].live
	hero := netPlayHero(t, host, host.localSlot)
	summon := func(e sim.Entity, x int32) sim.EntityID {
		t.Helper()
		id, err := host.world.CheatSummon(e, nil, [sim.EquipSlots]sim.ItemInstance{}, hero.X+x, hero.Y+3)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	bowman := summon(sim.Entity{Owner: host.localSlot, Class: shotClassArcher, HP: 200, MaxHP: 200, Reach: 8, DyingTime: 8,
		AttackCharge: charge, AttackRelax: 8, HealthRegenPeriod: 100}, 1)
	victim := summon(sim.Entity{Owner: 3, Class: shotClassPlain, HP: 30000, MaxHP: 30000, Reach: 1, DyingTime: 8}, 5)
	host.strike(uint32(bowman), uint32(victim))
	s.step(t, "the draw", func() bool { n, ok := host.world.WindUpElapsed(bowman); return ok && n > 0 })
	shots := func() int { return len(host.world.SavedProjectiles().Items) }

	for round, when := range []string{"before the shot", "after the shot"} {
		s.joinRunning(t, when)
		n, ok := host.world.WindUpElapsed(bowman)
		if !ok || (n > delay) != (round == 1) {
			t.Fatalf("%s: the player was taken in at tick %d of the draw (%v)", when, n, ok)
		}
		flew := false
		tick := max(host.world.Tick(), s.f[1].live.world.Tick())
		for end := tick + charge; tick < end && (round == 1 || !flew); tick += LockstepTurnTicks {
			s.play(t, [2]uint64{tick, tick})
			s.sameWorld(t, "a turn "+when)
			flew = flew || shots() != 0
		}
		if !flew {
			t.Fatalf("%s: no shot was seen", when)
		}
		for i, f := range s.f {
			if l := f.live.lockstep; l.end != SessionPlaying || l.hashes.mismatch != nil {
				t.Fatalf("%s: peer %d's session ended %d, mismatch %v", when, i, l.end, l.hashes.mismatch)
			}
		}
		if round == 0 {
			_ = s.f[1].live.lockstep.transport.Close()
			s.step(t, "his window", func() bool {
				if s.app[1].HeadlessNoticeOpen() {
					sessionKey(t, s.app[1], "enter")
				}
				_, open := s.app[1].HeadlessConnection()
				return open
			})
		}
	}
}
