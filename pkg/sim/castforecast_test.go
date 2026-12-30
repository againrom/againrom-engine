package sim

import (
	"slices"
	"testing"
)

// middleRolls answers every draw with the middle of its width and counts them.
type middleRolls struct{ drawn int }

func (m *middleRolls) draw(n int32) int32 {
	m.drawn++
	return n / 2
}

func TestForecastMatchesTheCastAtTheMiddleRolls(t *testing.T) {
	bolt := SpellRule{ID: 1, ManaCost: 3, School: 1, MaxRange: 9, TargetsUnit: true, Damaging: true,
		DamageMin: 10, DamageMax: 17, Delivery: 2, EffectSpeed: 96}
	ball := SpellRule{ID: 2, ManaCost: 3, School: 1, MaxRange: 9, Area: true, Damaging: true, Radius: 1,
		AreaHits: AreaHitsAll, DamageMin: 40, DamageMax: 61, Delivery: 2, EffectSpeed: 96, TargetsUnit: true}
	wall := SpellRule{ID: 3, ManaCost: 3, School: 1, MaxRange: 9, Area: true, Damaging: true, Radius: 1,
		AreaHits: AreaHitsAll, Distribution: distributionWall, AreaDuration: 5, DamageMin: 6, DamageMax: 11, TargetsUnit: true}
	stream := SpellRule{ID: 9, ManaCost: 3, School: 2, MaxRange: 9, Area: true, Damaging: true, Radius: 1,
		AreaHits: AreaHitsAll, Distribution: distributionStaged, DamageMin: 9, DamageMax: 20, TargetsUnit: true}
	drain := SpellRule{ID: 11, ManaCost: 3, School: 5, MaxRange: 9, DamageMin: 7, DamageMax: 15, TargetsUnit: true}
	fan := SpellRule{ID: PrismaticSpellID, ManaCost: 3, School: 1, MaxRange: 9, TargetsUnit: true, Damaging: true,
		DamageMin: 8, DamageMax: 13, Delivery: 2, EffectSpeed: 96}
	// The poison cloud bites as it lands and again in the same step.
	poison := SpellRule{ID: 8, ManaCost: 3, School: 2, MaxRange: 9, Area: true, Radius: 1, TargetsUnit: true,
		Distribution: distributionDiamond, AreaDuration: 15, SpellDuration: 5, EffectKind: 1, EffectMode: 2,
		EffectMagnitude: -2, EffectDuration: 128}
	storm := stream
	storm.ID = 21
	all := []SpellRule{bolt, ball, wall, stream, drain, fan, poison, storm}

	// The mage, three enemies abreast, one of them two cells wide, and an ally.
	field := func(t *testing.T, second bool, spells ...SpellRule) *World {
		var known uint32
		for _, r := range spells {
			known |= 1 << r.ID
		}
		mage := acCaster(1, 9, 14, 500, known, 0)
		mage.Owner, mage.MaxMana, mage.HP, mage.MaxHP = SelfSlot, 500, 900, 900
		mage.AttackCharge, mage.AttackRelax, mage.Skill[1], mage.Skill[2] = 4, 4, 20, 40
		ents := []Entity{mage}
		for i, at := range [][2]int32{{15, 14}, {15, 15}, {16, 13}} {
			e := spEnt(EntityID(2+i), at[0], at[1])
			e.Owner, e.HP, e.MaxHP, e.TokenSize = 2, 400, 400, 1
			e.Protection = [5]int32{30, -20, 0, 0, 15}
			ents = append(ents, e)
		}
		ents[3].TokenSize = 2
		friend := spEnt(9, 14, 14)
		friend.Owner, friend.HP, friend.MaxHP = SelfSlot, 400, 400
		rel := acEnemies(t)
		w, err := NewStockedSpelledWorld(7, Bounds{Width: 40, Height: 40}, ModeCanonical, Terrain{},
			append(ents, friend), nil, rel, nil, nil, spells)
		if err != nil {
			t.Fatal(err)
		}
		setTestGame(w, second)
		w.SetMainHeroes([]EntityID{1})
		return w
	}
	forecast := func(w *World) map[uint16][]RuleAttack {
		budget := castBudget{left: 16384}
		w.walk.castBudget = &budget
		spells := w.castOptions(0, ruleCasting)
		w.walk.castBudget = nil
		offers, ok := w.castForecast(0, &budget, spells)()
		if !ok || budget.left < 0 {
			t.Fatal("forecast past the limit")
		}
		by := map[uint16][]RuleAttack{}
		for _, o := range offers {
			by[o.Spell] = append(by[o.Spell], o)
		}
		return by
	}
	enemyHP := func(w *World) (sum int64) {
		for _, e := range w.entities {
			if e.Owner == 2 {
				sum += int64(e.HP)
			}
		}
		return sum
	}
	// land casts and runs to the first tick that takes enemy health.
	land := func(t *testing.T, w *World, cmd Command) int64 {
		before := enemyHP(w)
		cmds := []Command{cmd}
		for range 200 {
			Step(w, cmds)
			cmds = nil
			if now := enemyHP(w); now != before {
				return before - now
			}
		}
		return 0
	}

	eachGame(t, func(t *testing.T, second bool) {
		for _, rule := range all[:7] {
			w := field(t, second, rule)
			rolls := &middleRolls{}
			w.rng.scripted = rolls
			hash, state := w.Hash(), w.RandomState()
			by := forecast(w)
			if rolls.drawn != 0 || w.RandomState() != state || w.Hash() != hash {
				t.Fatalf("spell %d: the forecast drew %d or wrote", rule.ID, rolls.drawn)
			}
			offers := by[rule.ID]
			if len(offers) == 0 {
				t.Fatalf("spell %d: no offer", rule.ID)
			}
			for _, o := range offers {
				live := field(t, second, rule)
				live.rng.scripted = &middleRolls{}
				got := land(t, live, Cast(1, EntityID(o.Target), SpellID(rule.ID)))
				if o.Lead || o.Damage <= 0 || got != o.Damage {
					t.Fatalf("spell %d target %d: forecast %d, cast %d (%+v)", rule.ID, o.Target, o.Damage, got, o)
				}
			}
		}

		// Staged cells drawn at random are not told; an ally in a blast is.
		w := field(t, second, ball, storm)
		by := forecast(w)
		if len(by[storm.ID]) != 0 || len(by[ball.ID]) == 0 {
			t.Fatalf("offers %+v", by)
		}
		if second {
			at := slices.IndexFunc(by[ball.ID], func(o RuleAttack) bool { return o.Target == 2 })
			if at < 0 || by[ball.ID][at].Friends != 1 {
				t.Fatalf("friends %+v", by[ball.ID])
			}
		}

		// A burning area in sight is told of the offers it crosses.
		w = field(t, second, bolt, wall)
		if by = forecast(w); by[bolt.ID][0].Overlap {
			t.Fatalf("overlap with no area %+v", by[bolt.ID])
		}
		w.landArea(wall, 0, 1, true, 9, 14, 15, 14, nil)
		if by = forecast(w); !by[bolt.ID][0].Overlap {
			t.Fatalf("no overlap %+v", by[bolt.ID])
		}

		// The least heal the mage could be asked for.
		cheap, dear := SpellRule{ID: 6, ManaCost: 5, Restorative: true, Defensive: true, TargetsUnit: true,
			DamageMin: 4, DamageMax: 8, MaxRange: 7}, SpellRule{ID: 22, ManaCost: 2, TargetsUnit: true, Damaging: true,
			DamageMin: 1, DamageMax: 1, MaxRange: 7}
		if got := field(t, second, cheap, dear).reserveHealCost(0); got != 5 {
			t.Fatal("heal cost", got)
		}
		if got := field(t, second, dear).reserveHealCost(0); got != 0 {
			t.Fatal("heal cost with no heal in the book", got)
		}
	})

	// A lead reaches a walking enemy where a cast at his present cell does not.
	eachGame(t, func(t *testing.T, second bool) {
		narrow := ball
		narrow.Radius, narrow.EffectSpeed = 0, 32
		walk := func(to int32) *World {
			mage := acCaster(1, 10, 10, 500, 1<<narrow.ID, 0)
			mage.Owner, mage.MaxMana, mage.HP, mage.MaxHP = SelfSlot, 500, 900, 900
			mage.AttackCharge, mage.AttackRelax = 4, 4
			foe := spEnt(2, 16, 9)
			foe.Owner, foe.HP, foe.MaxHP, foe.TokenSize, foe.Speed, foe.RotationSpeed = 2, 400, 400, 1, 20, 64
			w, err := NewStockedSpelledWorld(3, Bounds{Width: 40, Height: 40}, ModeCanonical, Terrain{},
				[]Entity{mage, foe}, nil, acEnemies(t), nil, nil, []SpellRule{narrow})
			if err != nil {
				t.Fatal(err)
			}
			setTestGame(w, second)
			w.SetMainHeroes([]EntityID{1})
			w.rng.scripted = &middleRolls{}
			Step(w, []Command{MoveTo(2, CellPoint{X: 16, Y: to})})
			for range 40 {
				Step(w, nil)
			}
			return w
		}
		by := forecast(walk(30))
		at := slices.IndexFunc(by[narrow.ID], func(o RuleAttack) bool { return o.Lead })
		if at != 1 || by[narrow.ID][1].Y <= by[narrow.ID][0].Y+1 && by[narrow.ID][1].Y <= 10 {
			t.Fatalf("offers %+v", by[narrow.ID])
		}
		led := by[narrow.ID][at]
		if short := forecast(walk(14))[narrow.ID]; len(short) != 2 || short[1].Y != 14 {
			t.Fatalf("a lead past the destination %+v", short)
		}
		direct := walk(30)
		if got := land(t, direct, Cast(1, 2, SpellID(narrow.ID))); got != 0 {
			t.Fatalf("the direct cast took %d from a walking enemy", got)
		}
		w := walk(30)
		castWithSetting(w, func(e RuleEvent) int64 {
			offers, ok := e.Attacks()
			if !ok || len(offers) != 2 || !offers[1].Lead {
				t.Fatalf("offers %+v", offers)
			}
			return int64(offers[1].Spell)<<32 | int64(offers[1].Target) | 1<<48
		})
		w.walk.mage, w.walk.mageTurn = w.castingMage()
		if !w.castByRule(0, ruleCasting) || len(w.bookCasts) != 1 || !w.bookCasts[0].AtCell || w.bookCasts[0].X != led.X || w.bookCasts[0].Y != led.Y {
			t.Fatalf("led cast %+v, offer %+v", w.bookCasts, led)
		}
		if w.LiveValue(1, 0) != 1 {
			t.Fatal("the accepted lead lost its setting change")
		}
		w.SetRules(w.Rules().WithDecision(ruleCasting, RuleDecision{}))
		before := enemyHP(w)
		for range 200 {
			Step(w, nil)
			if enemyHP(w) != before {
				break
			}
		}
		if got := before - enemyHP(w); got != led.Damage || got == 0 {
			t.Fatalf("led %+v took %d", led, got)
		}

		// Friends standing where the walker is led to leave no aim ahead.
		crowded := walk(30)
		for i, at := range [][2]int32{{led.X - 1, led.Y}, {led.X + 1, led.Y}} {
			friend := spEnt(EntityID(20+i), at[0], at[1])
			friend.Owner, friend.TokenSize = SelfSlot, 1
			crowded.entities = append(crowded.entities, friend)
		}
		if offers := forecast(crowded)[narrow.ID]; second && len(offers) != 1 {
			t.Fatalf("an aim ahead into friends %+v", offers)
		}
	})

	// An area that takes time to strike leads by that time, and no lead is
	// offered where the walker would reach it after the step he is in.
	eachGame(t, func(t *testing.T, second bool) {
		wide := poison
		wide.Radius = 2
		for _, rule := range []SpellRule{wall, stream, poison, wide} {
			for _, speed := range []int32{16, 32} {
				walk := func(phase int) *World {
					mage := acCaster(1, 8, 10, 500, 1<<rule.ID, 0)
					mage.Owner, mage.MaxMana, mage.HP, mage.MaxHP = SelfSlot, 500, 900, 900
					mage.AttackCharge, mage.AttackRelax = 4, 4
					foe := spEnt(2, 12, 10)
					foe.Owner, foe.HP, foe.MaxHP, foe.TokenSize, foe.Speed, foe.RotationSpeed = 2, 400, 400, 1, speed, 64
					w, err := NewStockedSpelledWorld(3, Bounds{Width: 40, Height: 40}, ModeCanonical, Terrain{},
						[]Entity{mage, foe}, nil, acEnemies(t), nil, nil, []SpellRule{rule})
					if err != nil {
						t.Fatal(err)
					}
					setTestGame(w, second)
					w.SetMainHeroes([]EntityID{1})
					w.rng.scripted = &middleRolls{}
					Step(w, []Command{MoveTo(2, CellPoint{X: 30, Y: 10})})
					for range phase {
						Step(w, nil)
					}
					return w
				}
				led := 0
				for phase := 4; phase < 20; phase++ {
					offers := forecast(walk(phase))[rule.ID]
					at := slices.IndexFunc(offers, func(o RuleAttack) bool { return o.Lead })
					if at < 0 {
						continue
					}
					led++
					w, o := walk(phase), offers[at]
					if got := land(t, w, CastAt(1, SpellID(rule.ID), CellPoint{X: o.X, Y: o.Y})); got != o.Damage || got == 0 {
						t.Fatalf("spell %d speed %d phase %d: led %+v took %d", rule.ID, speed, phase, o, got)
					}
				}
				// A fast walker gets round the wall or a small cloud in its wait.
				if late := speed == 32 && (rule.ID == wall.ID || rule.ID == poison.ID && rule.Radius == 1); late != (led == 0) {
					t.Fatalf("spell %d speed %d: %d leads", rule.ID, speed, led)
				}
			}
		}
	})
}
