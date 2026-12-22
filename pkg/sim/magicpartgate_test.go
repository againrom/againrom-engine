package sim

import "testing"

// blowRollSeed is the first seed whose blow roll, the first draw of a
// resolveBlow at spread 0 with no Bless or Curse, satisfies want.
func blowRollSeed(t *testing.T, want func(roll int64) bool) uint64 {
	t.Helper()
	for seed := uint64(1); seed < 5000; seed++ {
		probe := cbWorld(t, seed, cbEnt(1, 0, 0), cbEnt(2, 1, 0)).rng
		if roll := int64(probe.uniform(hitRollSpan)) + hitRollFloor; want(roll) {
			return seed
		}
	}
	t.Fatal("no seed below 5000 gives the wanted roll")
	return 0
}

// TestTheMagicPartNeedsAHitByTheRoll is MAGIC-455 and R2-ENGINE-478 step 5 at
// the one resolver: a blow that lands by the band or by
// AlwaysHits keeps its physical part (absorption skipped under AlwaysHits)
// and loses its magic part; a hit by to-hit plus the roll, or an empty
// physical pair, keeps it. Every part here has spread 0, so the roll is the one
// draw.
func TestTheMagicPartNeedsAHitByTheRoll(t *testing.T) {
	isBand := func(r int64) bool { return r >= autoHitRoll }
	isLow := func(r int64) bool { return r < 0 }
	cases := []struct {
		name        string
		band        bool
		base, toHit int32
		alwaysHits  bool
		second      uint8
		want        int32
	}{
		{"band hit", true, 10, 0, false, 0, 93},
		{"band hit with second pair", true, 10, 0, false, 5, 88},
		{"always hits", false, 10, 0, true, 0, 90},
		{"hit by the roll", false, 10, 2000, false, 0, 73},
		{"empty physical pair on a miss", false, 0, 0, false, 0, 80},
	}
	for _, tc := range cases {
		for _, second := range []bool{false, true} {
			name := tc.name + "/first game"
			if second {
				name = tc.name + "/second game"
			}
			roll := isLow
			if tc.band {
				roll = isBand
			}
			seed := blowRollSeed(t, roll)
			t.Run(name, func(t *testing.T) {
				a := cbEnt(1, 0, 0)
				a.DamageBase, a.ToHit, a.AlwaysHits = tc.base, tc.toHit, tc.alwaysHits
				a.SecondBase = tc.second
				a.SecondaryDamage = SecondaryDamage{Base: 20, Selector: 0}
				v := cbEnt(2, 1, 0)
				v.Defence, v.Absorption = 1000, 3
				w := cbWorld(t, seed, a, v)
				if second {
					w.game = newGameProfile(ScriptROM2)
				}
				before := w.rng.state

				w.resolveBlow(0, 1, nil)

				if got := cbAt(t, w, 2).HP; got != tc.want {
					t.Errorf("target HP = %d, want %d", got, tc.want)
				}
				if got := cbDraws(t, before, w.rng.state); got != 1 {
					t.Errorf("resolver draws = %d, want the roll alone", got)
				}
			})
		}
	}
}
