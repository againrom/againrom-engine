package sim

import (
	"reflect"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "Summoner")
	slices.Sort(worldMethods)
	worldArgReaders["Summoner"] = []reflect.Value{reflect.ValueOf(EntityID(7))}
}

// secondRow is a second-game row as the loader hands it over: its arm set from
// the second game's table.
func secondRow(r SpellRule) SpellRule {
	rows := []SpellRule{r}
	AssignSecondGameArms(rows)
	return rows[0]
}

func TestSecondGameArmsFollowThePublishedTable(t *testing.T) {
	want := map[uint16]uint16{1: 1, 4: 5, 5: ArmNone, 6: 8, 7: 21, 10: 13, 11: 14, 12: 15,
		15: 12, 16: ArmNone, 18: 20, 22: 25, 23: 26, 24: 6, 25: armSummon, 26: 11, 27: 18, 28: 27, 29: 28,
		0: ArmNone, 30: 4, 31: 7, 32: ArmNone}
	for id, arm := range want {
		if got := SecondGameSpellArm(id); got != arm {
			t.Errorf("SecondGameSpellArm(%d) = %d, want %d", id, got, arm)
		}
	}
	first := SpellRule{ID: 24}
	if first.ArmID() != 24 {
		t.Errorf("a first-game row runs arm %d, want its own id", first.ArmID())
	}
}

func TestSecondHealDrawsOneToSpread(t *testing.T) {
	heal := secondRow(SpellRule{ID: 24, School: 5, DamageMin: 8, DamageMax: 16, TargetsUnit: true, Restorative: true})
	target := spEnt(2, 1, 0)
	target.HP, target.HealthRegenPeriod = 10, 100
	w := spSecondWorld(t, 7, []SpellRule{heal}, spEnt(1, 0, 0), target)
	base, spread := SpellColumnDamage(heal.DamageMin, heal.DamageMax, 0)
	probe := w.rng
	want := int32(10 + base + 1 + int64(probe.uniform(int32(spread-1))))
	w.applySpellHealing(0, 1, heal, 0)
	if got := w.entities[1].HP; got != want {
		t.Fatalf("second-game Heal left health %d, want %d (base %d + U[1,%d])", got, want, base, spread)
	}

	none := secondRow(SpellRule{ID: 24, School: 5, DamageMin: 8, DamageMax: 8, TargetsUnit: true, Restorative: true})
	w = spSecondWorld(t, 7, []SpellRule{none}, spEnt(1, 0, 0), target)
	w.applySpellHealing(0, 1, none, 0)
	if got := w.entities[1].HP; got != 10+8+1 {
		t.Fatalf("second-game Heal with spread 0 left health %d, want 19 (a spread of 0 still draws 1)", got)
	}
}

func TestSecondDrainLifeIsCutByAstralResistance(t *testing.T) {
	if got := spellRowOf(testSecondGame).drainAfter(4+1+1, 25); got != (4+1+1)*75/100 {
		t.Errorf("Drain Life 4+1+1 under astral 25 = %d, want %d", got, (4+1+1)*75/100)
	}
	if got := spellRowOf(testSecondGame).drainAfter(4+1, 150); got != (4+1)*(100-150)/100 {
		t.Errorf("astral resistance above 100 left %d, want %d", got, (4+1)*(100-150)/100)
	}
	drain := secondRow(SpellRule{ID: 26, School: 5, DamageMin: 40, DamageMax: 60, TargetsUnit: true})
	if drain.Damaging || drain.ArmID() != 11 {
		t.Fatalf("second-game Drain Life row runs arm %d damaging=%v, want arm 11 not damaging", drain.ArmID(), drain.Damaging)
	}
	caster, victim := spEnt(1, 0, 0), spEnt(2, 1, 0)
	caster.HP = 50
	victim.Protection[4] = 50
	w := spSecondWorld(t, 9, []SpellRule{drain}, caster, victim)
	base, spread := SpellColumnDamage(drain.DamageMin, drain.DamageMax, 0)
	probe := w.rng
	amount := spellRowOf(testSecondGame).drainAfter(base+1+int64(probe.uniform(secondDrawSpan(spread))), 50)
	if !w.ordinaryEffectPayload(0, 1, drain, 0) {
		t.Fatal("second-game Drain Life did not land")
	}
	if got := w.entities[1].HP; int64(got) != 100-amount {
		t.Errorf("victim health %d, want %d", got, 100-amount)
	}
	if got := w.entities[0].HP; int64(got) != 50+amount {
		t.Errorf("caster health %d, want %d", got, 50+amount)
	}
}

// A second-game Drain Life hit writes the caster and the spell as the victim's
// killer (R2-ENGINE-1767); the first game's arm writes none.
func TestSecondDrainLifeWritesTheKiller(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rule   SpellRule
		second bool
		want   bool
	}{
		{"second game", secondRow(SpellRule{ID: 26, School: 5, DamageMin: 40, DamageMax: 60, TargetsUnit: true}), true, true},
		{"first game", SpellRule{ID: 11, School: 5, DamageMin: 40, DamageMax: 60, TargetsUnit: true}, false, false},
	} {
		caster, victim := spEnt(1, 0, 0), spEnt(2, 1, 0)
		w := spWorld(t, 9, []SpellRule{tc.rule}, caster, victim)
		if tc.second {
			w = spSecondWorld(t, 9, []SpellRule{tc.rule}, caster, victim)
		}
		if !w.ordinaryEffectPayload(0, 1, tc.rule, 0) {
			t.Fatalf("%s: Drain Life did not land", tc.name)
		}
		got := w.entities[1]
		if tc.want {
			if !got.HasKillCredit || got.KillCreditSource != 1 || got.KillCreditSpell != int8(tc.rule.ID) {
				t.Errorf("%s: killer %d spell %d held %v, want the caster and spell %d", tc.name, got.KillCreditSource, got.KillCreditSpell, got.HasKillCredit, tc.rule.ID)
			}
		} else if got.HasKillCredit {
			t.Errorf("%s: killer %d written, want none", tc.name, got.KillCreditSource)
		}
	}
}

func TestSecondPoisonCloudAndInvisibilityTakeTheirOwnFormulas(t *testing.T) {
	poison := secondRow(SpellRule{ID: 6, School: 2, Area: true, Distribution: 3, SpellDuration: 5,
		EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 8})
	w := spSecondWorld(t, 1, []SpellRule{poison}, spEnt(1, 0, 0))
	_, mag, duration, _ := w.pointEffect(0, poison, 90)
	if mag != -6 {
		t.Errorf("second-game Poison Cloud magnitude at P 90 = %d, want -6 (-2 * (90/45 + 1))", mag)
	}
	if duration != 8 {
		t.Errorf("second-game Poison Cloud duration at P 90 = %d, want the Effects counter 8 (R2-ENGINE-1575)", duration)
	}
	first := poison
	first.ID, first.Arm = 8, 0
	if _, mag, duration, _ := spWorld(t, 1, []SpellRule{first}, spEnt(1, 0, 0)).pointEffect(0, first, 90); mag != -8 || duration != 8 {
		t.Errorf("first-game Poison Cloud at P 90 = %d for %d ticks, want -8 for 8", mag, duration)
	}

	invisible := secondRow(SpellRule{ID: 12, School: 3, TargetsUnit: true, SpellDuration: 10})
	if _, _, duration, _ := w.pointEffect(0, invisible, 70); duration != 70<<4 {
		t.Errorf("second-game Invisibility duration at P 70 = %d, want %d (P << 4)", duration, 70<<4)
	}
}

func TestSecondPoisonCloudRepeatKeepsTheLargerRemainderAndMagnitude(t *testing.T) {
	poison := secondRow(SpellRule{ID: 6, School: 2, Area: true, Distribution: 3, SpellDuration: 5,
		EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -2, EffectDuration: 8})
	caster, target := spEnt(1, 0, 0), spEnt(2, 1, 0)
	w := spSecondWorld(t, 1, []SpellRule{poison}, caster, target)
	if !w.ordinaryAreaEffect(0, 1, poison, 90) {
		t.Fatal("first Poison Cloud did not land")
	}
	strong := w.ActiveEffects()[0]
	if !w.ordinaryAreaEffect(0, 1, poison, 30) {
		t.Fatal("repeat Poison Cloud did not land")
	}
	got := w.ActiveEffects()
	if len(got) != 1 || got[0].Remaining != strong.Remaining || got[0].Magnitude != -3 {
		t.Fatalf("after the weaker repeat %+v, want one record of remainder %d and larger magnitude -3 (first %+v)", got, strong.Remaining, strong)
	}
}

func TestPoisonCloudRepeatControls(t *testing.T) {
	first := SpellRule{ID: 8, School: 2, Area: true, Distribution: 3, EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -4, EffectDuration: 128}
	w := spWorld(t, 1, []SpellRule{first}, spEnt(1, 0, 0), spEnt(2, 1, 0))
	w.attachEffect(2, 1, first, EffectHealth, -8, 128, EffectContinuous)
	w.attachEffect(2, 1, first, EffectHealth, -4, 64, EffectContinuous)
	if got := w.ActiveEffects(); len(got) != 1 || got[0].Remaining != 64 || got[0].Magnitude != -8 {
		t.Fatalf("first-game Poison repeat left %+v, want remainder 64 and magnitude -8", got)
	}

	protection := secondRow(SpellRule{ID: 4, School: 1, MaxRange: 8, TargetsUnit: true, Defensive: true,
		EffectKind: EffectProtectionFire, EffectMode: EffectDuration, EffectMagnitude: 10, SpellDuration: 5})
	w = spSecondWorld(t, 1, []SpellRule{protection}, spEnt(1, 0, 0), spEnt(2, 1, 0))
	w.attachEffect(2, 1, protection, EffectProtectionFire, 10, 500, EffectDuration)
	w.attachEffect(2, 1, protection, EffectProtectionFire, 10, 100, EffectDuration)
	if got := w.ActiveEffects(); len(got) != 1 || got[0].Remaining != 500 {
		t.Fatalf("second-game Protection repeat left %+v, want the kept record with the larger remainder 500", got)
	}
}

func TestSecondStoneCurseWithNoEffectKindAttachesABlankHold(t *testing.T) {
	curse := secondRow(SpellRule{ID: 18, School: 4, TargetsUnit: true, SpellDuration: 10})
	w := spSecondWorld(t, 3, []SpellRule{curse}, spEnt(1, 0, 0), spEnt(2, 1, 0))
	if r := w.pointEffectRefusal(0, 1, curse, 50); r != "" {
		t.Fatalf("second-game Stone Curse refused: %s", r)
	}
	before := w.entities[1]
	if !w.ordinaryEffectPayload(0, 1, curse, 50) {
		t.Fatal("second-game Stone Curse did not land")
	}
	if len(w.attached) != 1 || w.attached[0].Kind != EffectNone || !w.stoneCursed(1) || w.entities[1].HP != before.HP {
		t.Errorf("second-game Stone Curse attached %+v, want one blank hold", w.ActiveEffects())
	}
	first := curse
	first.ID, first.Arm = 20, 0
	if r := spWorld(t, 3, []SpellRule{first}, spEnt(1, 0, 0), spEnt(2, 1, 0)).pointEffectRefusal(0, 1, first, 50); r == "" {
		t.Error("a first-game Stone Curse row with no effect kind was admitted")
	}
}

func TestSpellRuleLandsRefusesAStagedAreaWithNoProgram(t *testing.T) {
	blizzard := secondRow(SpellRule{ID: 7, School: 2, Area: true, Distribution: distributionStaged, Radius: 4, DamageMin: 10, DamageMax: 30, Damaging: true})
	if !SpellRuleLands(blizzard) {
		t.Error("Blizzard, which runs the sampled staged program, does not land")
	}
	staged := secondRow(SpellRule{ID: 16, School: 2, Area: true, Distribution: distributionStaged, Radius: 4, DamageMin: 10, DamageMax: 30, Damaging: true})
	if SpellRuleLands(staged) {
		t.Error("a staged row with no arm and so no cell program lands")
	}
	acid := secondRow(SpellRule{ID: 9, School: 2, Area: true, Distribution: distributionStaged, Radius: 3, DamageMin: 10, DamageMax: 14, Damaging: true})
	if !SpellRuleLands(acid) {
		t.Error("Acid Stream, which runs the first-game staged program, does not land")
	}
	ice := secondRow(SpellRule{ID: 5, School: 2, TargetsUnit: true, DamageMin: 5, DamageMax: 10, Damaging: true})
	if !SpellRuleLands(ice) {
		t.Error("Ice Missile does not land")
	}
	summon := secondRow(SpellRule{ID: 25, School: 5})
	if !SpellRuleLands(summon) {
		t.Error("Summon, which runs its own arm, does not land")
	}
}

// The tests below hold every consumer of an attached effect to the row's arm:
// a second-game effect is stored under its own row id.

func TestSecondBlessLeavesItsTargetFreeToMove(t *testing.T) {
	bless := secondRow(SpellRule{ID: 20, TargetsUnit: true, SpellDuration: 10})
	actor := effectMage(1, 2, 2, 1<<20)
	actor.Speed = 4
	w := spSecondWorld(t, 1, []SpellRule{bless}, actor)
	if !w.ordinaryEffectPayload(0, 0, bless, 30) {
		t.Fatal("Bless did not attach")
	}
	Step(w, []Command{MoveTo(1, CellPoint{X: 8, Y: 2})})
	got, _ := w.Entity(1)
	if w.stoneCursed(0) || !got.HasTarget && got.X == 2 && got.Y == 2 {
		t.Fatalf("Bless froze the actor: stoneCursed=%v target=%v at %d,%d", w.stoneCursed(0), got.HasTarget, got.X, got.Y)
	}
	curse := secondRow(SpellRule{ID: 18, TargetsUnit: true, SpellDuration: 10, EffectKind: EffectAbsorption, EffectMode: EffectDuration, EffectMagnitude: 5})
	w = spSecondWorld(t, 1, []SpellRule{curse}, effectMage(1, 2, 2, 1<<18))
	if !w.ordinaryEffectPayload(0, 0, curse, 30) || !w.stoneCursed(0) {
		t.Fatal("a second-game Stone Curse with an effect kind does not hold its target")
	}
}

func TestSecondInvisibilityHidesItsTargetUntilItAttacks(t *testing.T) {
	invisible := secondRow(SpellRule{ID: 12, TargetsUnit: true, SpellDuration: 10})
	caster, enemy := effectMage(1, 2, 2, 1<<12), spEnt(2, 6, 2)
	enemy.Owner, enemy.ScanRange = 2, 12
	w := spSecondWorld(t, 1, []SpellRule{invisible}, caster, enemy)
	if !w.ordinaryEffectPayload(0, 0, invisible, 30) {
		t.Fatal("Invisibility did not attach")
	}
	if !w.InvisibleTo(1, 2) || !w.invisibleToActor(1, 0) || !w.HasEffectArm(1, 15) {
		t.Fatalf("Invisibility attached but its target is visible: InvisibleTo=%v invisibleToActor=%v", w.InvisibleTo(1, 2), w.invisibleToActor(1, 0))
	}
	w.relations.Set(SelfSlot, 2, relationVision)
	if w.InvisibleTo(1, 2) {
		t.Fatal("an invisible unit is hidden from a viewer its owner shares his sight with")
	}
	w.relations.Set(SelfSlot, 2, 0)
	if !w.InvisibleTo(1, 2) {
		t.Fatal("an invisible unit stays shown to a viewer its owner shares no sight with")
	}
	if !w.removeAttachedSpell(1, w.armSpellID(15)) || w.InvisibleTo(1, 2) {
		t.Fatal("the cancellation lookup does not find the second-game Invisibility")
	}
}

func TestSecondBlessAndCurseAnnihilate(t *testing.T) {
	bless := secondRow(SpellRule{ID: 20, TargetsUnit: true, SpellDuration: 10})
	curse := secondRow(SpellRule{ID: 28, TargetsUnit: true, SpellDuration: 10})
	w := spSecondWorld(t, 1, []SpellRule{bless, curse}, spEnt(1, 2, 2))
	if !w.ordinaryEffectPayload(0, 0, bless, 30) || !w.ordinaryEffectPayload(0, 0, curse, 30) {
		t.Fatal("an effect did not attach")
	}
	if len(w.attached) != 0 {
		t.Fatalf("Bless and Curse coexist: %+v", w.ActiveEffects())
	}
}

func TestSecondBlessAndCurseControlPhysicalDamage(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   uint16
		want int32
	}{{"Bless", 20, 30}, {"Curse", 28, 10}} {
		t.Run(tc.name, func(t *testing.T) {
			rule := secondRow(SpellRule{ID: tc.id, SpellDuration: 10})
			a, v := spEnt(1, 2, 2), spEnt(2, 3, 2)
			a.Owner, a.DamageBase, a.DamageSpread, a.AlwaysHits, a.Reach = SelfSlot, 10, 20, true, 1
			w := spSecondWorld(t, 1, []SpellRule{rule}, a, v)
			if !w.ordinaryEffectPayload(0, 0, rule, 100) {
				t.Fatal("effect did not attach")
			}
			w.rng.state = 0x1001
			w.resolveBlow(0, 1, nil)
			if got := int32(100) - w.entities[1].HP; got != tc.want {
				t.Fatalf("%s damage %d, want %d", tc.name, got, tc.want)
			}
		})
	}
}

func TestSessionBlessBlowAndSpell(t *testing.T) {
	bless := secondRow(SpellRule{ID: 20, SpellDuration: 10})
	bolt := secondRow(SpellRule{ID: 1, Damaging: true, DamageMin: 33, DamageMax: 67, School: 1, TargetsUnit: true})
	for _, tc := range []struct {
		name           string
		mode           GameType
		human, blessed bool
		blow, spell    int32
		draws          []int32
	}{
		{"cooperative", GameCooperative, true, true, 16, 71, []int32{100, 6, 200, 100, 200, 68}},
		{"deathmatch", GameDeathmatch, true, true, 46, 13, []int32{100, 24, 200, 100, 200, 16}},
		{"teamplay", GameTeamplay, true, true, 46, 13, []int32{100, 24, 200, 100, 200, 16}},
		{"arena", GameArena, true, true, 16, 71, []int32{100, 6, 200, 100, 200, 68}},
		{"creature", GameTeamplay, false, true, 16, 13, []int32{100, 6, 200, 100, 200, 16}},
		{"unblessed", GameDeathmatch, true, false, 16, 71, []int32{6, 200, 200, 68}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, v := spEnt(1, 2, 2), spEnt(2, 3, 2)
			a.Humanoid, a.DamageBase, a.DamageSpread, a.SecondBase = tc.human, 10, 6, 3
			a.AlwaysHits, a.Reach, a.Owner, v.Owner = true, 1, SelfSlot, 2
			w := spSecondWorld(t, 1, []SpellRule{bolt, bless}, a, v)
			w.SetBuildRules(BuildRules{SessionMap: true, GameType: tc.mode, SessionBless: true})
			if tc.blessed && !w.ordinaryEffect(0, 0, bless, 30) {
				t.Fatal("Bless did not attach")
			}
			if tc.blessed && tc.spell == 13 {
				if e := w.attached[0]; e.Magnitude != 0 || e.Remaining != 480 {
					t.Errorf("Bless chance %d and duration %d, want 0 and 480", e.Magnitude, e.Remaining)
				}
			}
			script := &scriptedDraws{answers: map[int32][]int32{100: {100}, 6: {3}, 24: {3}, 68: {5}, 16: {5}}}
			w.rng.scripted = script
			w.resolveBlow(0, 1, nil)
			if got := v.HP - w.entities[1].HP; got != tc.blow {
				t.Errorf("blow took %d, want %d", got, tc.blow)
			}
			before := w.entities[1].HP
			if !w.ordinaryEffect(0, 1, bolt, 30) {
				t.Fatal("bolt did not land")
			}
			if got := before - w.entities[1].HP; got != tc.spell || !slices.Equal(script.widths, tc.draws) {
				t.Errorf("bolt took %d, draws %v, want %d and %v", got, script.widths, tc.spell, tc.draws)
			}
			// Heal and Drain Life read the same pair, 34 and 35 of 34 to 69 at
			// power 0, under the x4 in 8 bits (R2-ENGINE-5610); both draw from
			// 1 to the spread, here 1 and the least draw.
			heal := secondRow(SpellRule{ID: 24, School: 5, DamageMin: 34, DamageMax: 69, TargetsUnit: true, Restorative: true})
			drain := secondRow(SpellRule{ID: 26, School: 5, DamageMin: 34, DamageMax: 69, TargetsUnit: true})
			want := int32(34 + 1)
			if tc.spell == 13 {
				want = 34*4 + 1
			}
			for _, arm := range []SpellRule{heal, drain} {
				w.entities[1].HP, w.entities[1].MaxHP, w.entities[1].HealthRegenPeriod = 1000, 2000, 100
				w.rng.scripted = &scriptedDraws{}
				if !w.ordinaryEffectPayload(0, 1, arm, 0) {
					t.Fatalf("spell %d did not land", arm.ID)
				}
				if got := w.entities[1].HP - 1000; got != want && got != -want {
					t.Errorf("spell %d changed the target by %d, want %d", arm.ID, got, want)
				}
			}
		})
	}
}

func TestSecondShieldDoesNotActAsCurse(t *testing.T) {
	shield := secondRow(SpellRule{ID: 27, SpellDuration: 20, EffectKind: EffectAbsorption, EffectMode: EffectDuration})
	a, v := spEnt(1, 2, 2), spEnt(2, 3, 2)
	a.DamageBase, a.DamageSpread, a.AlwaysHits, a.Reach = 10, 20, true, 1
	w := spSecondWorld(t, 1, []SpellRule{shield}, a, v)
	if !w.ordinaryEffectPayload(0, 0, shield, 100) {
		t.Fatal("Shield did not attach")
	}
	// A seed whose damage draw is above 0 and whose next draw would admit a
	// Curse of Shield's magnitude.
	var state uint64
	var draw int32
	for state = 1; state < 1000; state++ {
		probe := rng{state: state}
		draw = probe.uniform(20)
		if chance := probe.uniform(100); draw > 0 && chance < 13 {
			break
		}
	}
	if state == 1000 {
		t.Fatal("no witness seed")
	}
	w.rng.state = state
	w.resolveBlow(0, 1, nil)
	if got := int32(100) - w.entities[1].HP; got != 10+draw {
		t.Fatalf("Shield changed its wearer's own damage: seed %d got %d want %d", state, got, 10+draw)
	}
}

func TestSecondInvisibilityRecordDurationIsItsAppliedDuration(t *testing.T) {
	rule := secondRow(SpellRule{ID: 12, TargetsUnit: true, SpellDuration: 10})
	record := SpellCharacteristicsFor(testSecondGame, Rules{}, Entity{Mind: 100}, rule)
	w := spSecondWorld(t, 1, []SpellRule{rule}, spEnt(1, 2, 2))
	_, _, applied, _ := w.pointEffect(0, rule, 70)
	if record.Duration != applied || applied != 70<<4 {
		t.Fatalf("Invisibility at P70: record %d, applied %d, want %d", record.Duration, applied, 70<<4)
	}
}

func TestSecondArmsSurviveAColdBinaryLoad(t *testing.T) {
	rows := []SpellRule{secondRow(SpellRule{ID: 12, TargetsUnit: true, SpellDuration: 10}),
		secondRow(SpellRule{ID: 24, Restorative: true, TargetsUnit: true, DamageMin: 8, DamageMax: 16})}
	script, err := NewROM2Script(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, nil, []Entity{spEnt(1, 2, 2)}, script, rows)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err = cold.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	for i, r := range cold.Spells() {
		if r.Arm != rows[i].Arm {
			t.Fatalf("row %d lost its arm: %+v", r.ID, r)
		}
	}
}

// TestFirstGameEffectLookupsKeepTheirIDs: a first-game table resolves every
// arm to the same id, and a second-game arm no row runs to no id at all.
func TestFirstGameEffectLookupsKeepTheirIDs(t *testing.T) {
	first := spWorld(t, 1, []SpellRule{{ID: 15}, {ID: 20}, {ID: 23}, {ID: 27}}, spEnt(1, 2, 2))
	for _, arm := range []uint16{15, 20, 23, 27, 4} {
		if got := first.armSpellID(arm); got != arm {
			t.Errorf("first-game armSpellID(%d) = %d", arm, got)
		}
	}
	second := spSecondWorld(t, 1, []SpellRule{secondRow(SpellRule{ID: 12}), secondRow(SpellRule{ID: 21})}, spEnt(1, 2, 2))
	if got := second.armSpellID(15); got != 12 {
		t.Errorf("second-game armSpellID(15) = %d, want row 12", got)
	}
	if got := second.armSpellID(21); got != ArmNone {
		t.Errorf("second-game armSpellID(21) = %d, want no row (row 21 runs arm 24)", got)
	}
}

// The creatures a Summon builds are install-derived and not in the byte form,
// so the living-actor import's staging receiver carries them; without them
// every Summon after an original-format LOAD is refused.
func TestImportOriginalLivingActorsStagingCarriesSpellCreatures(t *testing.T) {
	w, err := NewWorld(1, Bounds{Width: 4, Height: 4}, ModeCanonical, nil, nil)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	w.DeclareSpellCreatures([]SpellCreature{{Name: "Squirrel", Actor: Entity{HP: 5, MaxHP: 5}}})
	if err := w.ImportOriginalLivingActors(nil); err != nil {
		t.Fatalf("ImportOriginalLivingActors: %v", err)
	}
	if got := w.SpellCreatures(); len(got) != 1 || got[0].Name != "Squirrel" || got[0].Actor.MaxHP != 5 {
		t.Fatalf("spell creatures after the staging: %+v", got)
	}
}
