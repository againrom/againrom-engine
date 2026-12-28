package sim

import "testing"

func csRule() SpellRule {
	return SpellRule{ID: 25, ManaCost: 2, TargetsUnit: true, MaxRange: 4}
}

func TestControlSpiritLeavesTheNextFallenUnitNeutralAndHealable(t *testing.T) {
	corpse := spEnt(1, 2, 2)
	corpse.HP, corpse.Decay = -10, DecayBones
	neutral := spEnt(2, 12, 12)
	neutral.Owner, neutral.HP, neutral.Decay, neutral.HealthRegenPeriod = 5, 0, DecayFallen, 100
	caster := effectMage(3, 1, 1, 1<<25)
	healer := effectMage(4, 11, 12, 1<<6)
	raise, heal := csRule(), hlHeal()
	raise.Delivery, heal.Defensive = 1, true
	w := hlGhostWorld(t, 35, []SpellRule{raise, heal}, hlGhostTemplate(), corpse, neutral, caster, healer)
	w.ImportAutoHealing(healer.Owner, 100)

	events := spRunCast(w, Cast(caster.ID, corpse.ID, 25))
	if _, present := w.Entity(corpse.ID); present || len(events) != 1 || spAt(t, w, events[0].Target).Class != hlGhostTemplate().Class {
		t.Fatalf("Control Spirit did not replace the corpse with a ghost: %v", actorKinds(w))
	}
	got := spAt(t, w, neutral.ID)
	if got.HP != 0 || got.Decay != DecayFallen || got.HasKillCredit || w.attackNoticeAt(indexOfEntity(w.entities, got.ID)).Cell != 0 {
		t.Errorf("neutral unit after the raise: HP %d, stage %d, attacker %d, spell %d", got.HP, got.Decay, got.KillCreditSource, got.KillCreditSpell)
	}
	if r := w.Relations(); r.Byte(caster.Owner, neutral.Owner) != 0 || r.Byte(neutral.Owner, caster.Owner) != 0 {
		t.Error("raising a corpse changed diplomacy with a different unit's owner")
	}
	spRunCast(w, Cast(healer.ID, neutral.ID, 6))
	if got := spAt(t, w, neutral.ID); got.HP <= 0 || got.Decay != DecayNone {
		t.Fatalf("Heal left the neutral unit at HP %d, stage %d", got.HP, got.Decay)
	}
}

func TestScrollOrderTargetsAnUnplacedSavedBody(t *testing.T) {
	caster := spEnt(1, 1, 1)
	caster.Owner, caster.AttackCharge, caster.AttackRelax = 7, 4, 2
	w := hlGhostWorld(t, 34, []SpellRule{csRule()}, hlGhostTemplate(), caster)
	body := deadInput(9, 2, -14)
	body.Source.MapUnitID, body.Source.State.Cell = 0, 0x0202
	body.Source.MaxHP, body.Source.MaxHPPresent = 120, true
	if err := w.ImportOriginalDeadActors([]OriginalDeadActor{body}); err != nil {
		t.Fatal(err)
	}
	item := ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 25 | 60<<16}}}
	w.carried[0] = []ItemStack{StackItem(item, 1)}
	pack := w.carried[0]
	w.carried[0] = make([]ItemStack, 65537)
	w.carried[0][65536] = pack[0]
	if w.resolveTargetOrder([]Command{UseScroll(1, 65536, body.ID)}, 0, newOrderRuns(1), nil) {
		t.Fatal("wide scroll index lost the saved body")
	}
	w.carried[0] = pack
	Step(w, []Command{UseScroll(1, 1, body.ID).ForItem(item)})
	if casts := w.ScrollCasts(); len(casts) != 1 || !casts[0].AtCell || casts[0].X != 2 || casts[0].Y != 2 {
		t.Fatalf("scroll lost the saved body cell: %+v", casts)
	}
	w = cloneWorld(t, w)
	for tick := 0; tick < 60 && len(w.ScrollCasts()) != 0; tick++ {
		Step(w, nil)
	}
	rows := w.OriginalDeadActors()
	if len(w.entities) != 2 || w.entities[1].MaxHP != 60 || len(rows) != 1 || rows[0].Current.Stage != 5 {
		t.Fatalf("scroll did not raise the saved body: %v", actorKinds(w))
	}
}

// csItemWorld: caster (1,1), target 2 and bones corpse 3 both at (2,2).
func csItemWorld(t *testing.T, targetDomain Domain) *World {
	t.Helper()
	caster := effectMage(1, 1, 1, 1<<25)
	caster.Owner = 7
	target := spEnt(2, 2, 2)
	target.Domain, target.TokenSize = targetDomain, 1
	corpse := spEnt(3, 2, 2)
	corpse.Reaction, corpse.Mind, corpse.Spirit = 41, 37, 29
	corpse.ToHit, corpse.Defence = 71, 73
	w := hlGhostWorld(t, 30, []SpellRule{csRule()}, hlGhostTemplate(), caster, target, corpse)
	w.entities[2].HP, w.entities[2].Decay = -10, DecayBones
	return w
}

// The arm finds the corpse by the target's cell; the target is unchanged.
func TestItemReleaseOfControlSpiritRaisesFromTheCorpseAtTheTargetCell(t *testing.T) {
	w := csItemWorld(t, DomainAir)
	targetBefore := w.entities[1]
	if !w.weaponSpellApply(0, 1, csRule(), 0, nil) {
		t.Fatal("weaponSpellApply refused Control Spirit, want it raised")
	}
	Step(w, nil)
	if len(w.entities) != 3 {
		t.Fatalf("entities = %d, want caster, target and one raised actor", len(w.entities))
	}
	if got := w.entities[1]; got.ID != 2 || got.HP != targetBefore.HP || got.SpellFX != targetBefore.SpellFX || got.Domain != targetBefore.Domain {
		t.Errorf("target object changed: %+v", got)
	}
	g := w.entities[2]
	if g.ID == 3 || g.Class != hlGhostTemplate().Class || g.Owner != 7 || g.X != 2 || g.Y != 2 {
		t.Fatalf("raised actor = %+v, want the owner-7 template actor in the corpse cell", g)
	}
	if g.ToHit != 71 || g.Defence != 73 || g.Reaction != 21 || g.Mind != 37 || g.Spirit != 29 {
		t.Errorf("corpse stores = to-hit %d defence %d reaction %d mind %d spirit %d", g.ToHit, g.Defence, g.Reaction, g.Mind, g.Spirit)
	}
}

// Each raised Ghost stands alone in a Group of its own (MAGIC-249).
func TestEachRaisedGhostHasItsOwnGroup(t *testing.T) {
	caster := effectMage(1, 1, 1, 1<<25)
	caster.Owner, caster.Group = 7, 4
	first, second := spEnt(2, 2, 2), spEnt(3, 4, 2)
	first.HP, first.Decay = -10, DecayBones
	second.HP, second.Decay = -10, DecayBones
	w := hlGhostWorld(t, 31, []SpellRule{csRule()}, hlGhostTemplate(), caster, first, second)
	var ghosts [2]EntityID
	for i, corpse := range []EntityID{2, 3} {
		if _, ghosts[i] = w.raiseControlSpirit(0, indexOfEntity(w.entities, corpse)); ghosts[i] == 0 {
			t.Fatalf("no Ghost raised from corpse %d", corpse)
		}
	}
	a, b := w.savedGroupFor(ghosts[0]), w.savedGroupFor(ghosts[1])
	if a == nil || b == nil || a.ID == b.ID || len(a.Members) != 1 || len(b.Members) != 1 {
		t.Fatalf("the Groups of the two Ghosts are %+v and %+v, want one each", a, b)
	}
	cloneWorld(t, w)
}

// csConsumedOnly fails unless corpse id is gone with its stage-5 row and
// no actor of the Ghost template stands.
func csConsumedOnly(t *testing.T, w *World, corpse EntityID) {
	t.Helper()
	for _, e := range w.entities {
		if e.ID == corpse || e.Class == hlGhostTemplate().Class {
			t.Fatalf("actors %v, want corpse %d consumed and nothing raised", actorKinds(w), corpse)
		}
	}
	terminal := w.CurrentTerminalActors()
	if len(terminal) != 1 || terminal[0].ID != corpse || terminal[0].HP != controlSpiritCorpseHP || terminal[0].Stage != consumedCorpseStage {
		t.Fatalf("terminal rows %+v, want corpse %d at stage 5", terminal, corpse)
	}
	cloneWorld(t, w)
}

// A living ground actor on the corpse's cell refuses the radius-zero
// placement after the corpse is consumed (MAGIC-539, Medium).
func TestItemReleaseOfControlSpiritOnAGroundTargetsCellConsumesTheCorpseOnly(t *testing.T) {
	w := csItemWorld(t, DomainGround)
	if !w.weaponSpellApply(0, 1, csRule(), 0, nil) {
		t.Fatal("weaponSpellApply refused Control Spirit")
	}
	Step(w, nil)
	if len(w.entities) != 2 || w.entities[1].ID != 2 {
		t.Fatalf("actors %v, want caster and target", actorKinds(w))
	}
	csConsumedOnly(t, w, 3)
}

// A book cast at a corpse under a living ground actor consumes the corpse
// and raises nothing.
func TestBookCastOfControlSpiritUnderAGroundActorConsumesTheCorpseOnly(t *testing.T) {
	caster := effectMage(1, 1, 1, 1<<25)
	caster.Owner = 7
	corpse := spEnt(2, 2, 2)
	other := spEnt(3, 2, 2)
	other.TokenSize, other.Owner = 1, 5
	w := hlGhostWorld(t, 33, []SpellRule{csRule()}, hlGhostTemplate(), caster, corpse, other)
	w.entities[1].HP, w.entities[1].Decay = -10, DecayBones
	spRunCast(w, Cast(1, 2, 25))
	if len(w.entities) != 2 || w.entities[1].ID != 3 {
		t.Fatalf("actors %v, want caster and the ground actor", actorKinds(w))
	}
	csConsumedOnly(t, w, 2)
	if spAt(t, w, other.ID).HasKillCredit || w.relations.Hostile(caster.Owner, other.Owner) {
		t.Fatal("a blocked raise hit the unit standing over the corpse")
	}

	// Cell-ordered Control Spirit (AI-1306 cell 17 = 0) raises a bones corpse
	// at the targeted cell.
	wCell := hlGhostWorld(t, 34, []SpellRule{csRule()}, hlGhostTemplate(), caster, corpse)
	wCell.entities[1].HP, wCell.entities[1].Decay = -10, DecayBones
	spRunCast(wCell, CastAt(1, 25, CellPoint{X: 2, Y: 2}))
	if len(wCell.entities) != 2 || wCell.entities[1].ID == 2 || wCell.entities[1].Class != hlGhostTemplate().Class || wCell.entities[1].X != 2 || wCell.entities[1].Y != 2 {
		t.Fatalf("cell Control Spirit actors = %+v, want caster and raised ghost at (2,2)", wCell.entities)
	}
}

// With no bones body on the cell, a body at a later stage there is not
// taken and nothing is stored.
func TestControlSpiritTakesNoBodyPastBonesAtTheCell(t *testing.T) {
	w := csItemWorld(t, DomainAir)
	w.entities[2].Decay = decayDarkStage
	before := w.Hash()
	if w.weaponSpellApply(0, 1, csRule(), 0, nil) || w.ordinaryEffectPayload(0, 2, w.spells[0], 17) || w.Hash() != before {
		t.Fatal("a body past bones was taken or the World changed")
	}
}

// No corpse in the target's cell: nothing is raised.
func TestItemReleaseOfControlSpiritWithoutACorpseAtTheCellDoesNothing(t *testing.T) {
	w := csItemWorld(t, DomainAir)
	w.entities[2].X = 5
	if w.weaponSpellApply(0, 1, csRule(), 0, nil) {
		t.Fatal("applied with no corpse at the target cell")
	}
}

// One corpse serves one release in a tick.
func TestTwoItemReleasesShareOneCorpseOnce(t *testing.T) {
	w := csItemWorld(t, DomainAir)
	if !w.weaponSpellApply(0, 1, csRule(), 0, nil) || w.weaponSpellApply(0, 1, csRule(), 0, nil) {
		t.Fatal("want the first release raised and the second refused")
	}
}

// A blow that does not kill casts no Control Spirit, though a corpse lies on
// the struck unit's cell (DIV-7024).
func TestAWoundingBlowOfControlSpiritLeavesTheCorpseUnderTheTarget(t *testing.T) {
	caster := wpnCaster(1, 1, 1, 25, 30, 1, 0)
	caster.MaxMana, caster.Mana = 0, 0
	caster.Owner, caster.DamageBase, caster.AlwaysHits = 7, 5, true
	target := spEnt(2, 2, 2)
	target.TokenSize, target.Owner = 1, 3
	corpse := spEnt(3, 2, 2)
	w := hlGhostWorld(t, 31, []SpellRule{csRule()}, hlGhostTemplate(), caster, target, corpse)
	w.entities[2].HP, w.entities[2].Decay = -10, DecayBones
	Step(w, []Command{cbOrder(1, 2)})
	for range 30 {
		Step(w, nil)
	}
	if len(w.entities) != 3 || w.entities[2].ID != 3 || w.entities[1].HP >= 100 {
		t.Fatalf("actors %v, want an ordinary blow and the corpse left", actorKinds(w))
	}
}

// A Scroll of Control Spirit uses the same cell-found corpse, read at a unit on
// the cell or, where the spell's row names a cell, at the cell itself.
func TestScrollOfControlSpiritRaisesFromTheCorpseAtTheTargetCell(t *testing.T) {
	atCell := csRule()
	atCell.TargetsUnit = false
	scrollOfControlSpiritRaises(t, csRule(), UseScroll(1, 0, 2))
	scrollOfControlSpiritRaises(t, atCell, UseScrollAt(1, 0, CellPoint{X: 2, Y: 2}))
}

func scrollOfControlSpiritRaises(t *testing.T, rule SpellRule, order Command) {
	t.Helper()
	caster := spEnt(1, 1, 1)
	caster.Owner, caster.AttackCharge, caster.AttackRelax = 7, 4, 2
	target := spEnt(2, 2, 2)
	target.Domain, target.TokenSize = DomainAir, 1
	corpse := spEnt(3, 2, 2)
	w := hlGhostWorld(t, 32, []SpellRule{rule}, hlGhostTemplate(), caster, target, corpse)
	w.entities[2].HP, w.entities[2].Decay = -10, DecayBones
	item := ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 25 | 60<<16}}}
	w.carried[0] = []ItemStack{StackItem(item, 1)}
	Step(w, []Command{order})
	if len(w.ScrollCasts()) != 1 {
		t.Fatal("scroll not admitted")
	}
	for tick := 0; tick < 60 && len(w.ScrollCasts()) != 0; tick++ {
		Step(w, nil)
	}
	for _, e := range w.entities {
		if e.ID == 3 {
			t.Fatal("corpse not consumed")
		}
	}
	if len(w.entities) != 3 || w.entities[2].Class != hlGhostTemplate().Class || w.entities[2].Owner != 7 {
		t.Fatalf("entities = %+v, want caster, target and the raised actor", w.entities)
	}
}

// The scroll consumes the first corpse of the dead list on the target's
// cell, not the target (MAGIC-539): 3 tore down before the target 2.
func TestScrollOfControlSpiritConsumesTheFirstCorpseOfTheDeadList(t *testing.T) {
	caster := spEnt(1, 1, 1)
	caster.Owner, caster.AttackCharge, caster.AttackRelax = 7, 4, 2
	own := spEnt(2, 2, 2)
	first := spEnt(3, 2, 2)
	w := hlGhostWorld(t, 34, []SpellRule{csRule()}, hlGhostTemplate(), caster, own, first)
	for _, i := range []int{1, 2} {
		w.entities[i].HP, w.entities[i].Decay = -10, DecayBones
	}
	w.entities[2].deadRank, w.entities[1].deadRank = 1, 2
	item := ItemInstance{Code: 0xe10, Kind: 4, Price: 50, Effects: []ItemEffect{{Kind: 41, Operand: 25 | 60<<16}}}
	w.carried[0] = []ItemStack{StackItem(item, 1)}
	Step(w, []Command{UseScroll(1, 0, 2)})
	for tick := 0; tick < 60 && len(w.ScrollCasts()) != 0; tick++ {
		Step(w, nil)
	}
	var left []EntityID
	for _, e := range w.entities {
		left = append(left, e.ID)
	}
	if indexOfEntity(w.entities, 2) < 0 || indexOfEntity(w.entities, 3) >= 0 || len(left) != 3 {
		t.Fatalf("entities left = %v, want the target kept and the dead list's first corpse consumed", left)
	}
}

// The raise gives the Ghost the corpse's health maximum halved toward zero
// with no floor: a maximum of 0, 1 or -1 raises a health-0 actor (MAGIC-570).
func TestControlSpiritRaiseHasNoHealthFloor(t *testing.T) {
	for _, tc := range []struct{ max, want int32 }{{0, 0}, {1, 0}, {-1, 0}, {3, 1}, {90, 45}, {-90, -45}} {
		w := csItemWorld(t, DomainAir)
		w.entities[2].MaxHP = tc.max
		got, ok := w.raisedGhost(0, 2, 12, false)
		if !ok {
			t.Fatal("template not raisable")
		}
		if got.HP != tc.want || got.MaxHP != tc.want {
			t.Errorf("corpse maximum %d: HP %d, MaxHP %d, want %d", tc.max, got.HP, got.MaxHP, tc.want)
		}
	}
}

func TestZeroHealthGhostFallsForItsRowsDyingTime(t *testing.T) {
	for _, tc := range []struct {
		maximum, duration int32
		fullTick          uint32
	}{{0, 13, 0}, {1, 12, 1}, {-1, 10, 1}} {
		w := csItemWorld(t, DomainAir)
		w.fullTick, w.ghost.DyingTime = tc.fullTick, tc.duration
		w.entities[2].MaxHP = tc.maximum
		_, id := w.raiseControlSpirit(0, 2)
		if id == 0 {
			t.Fatal("no Ghost raised")
		}
		if g, ok := w.Entity(id); !ok || !g.HealthOnly() || g.Decay != DecayNone || g.Defence != 73 || !counted(&g) {
			t.Fatal("the Ghost must hold the cell at stage zero before its first tick")
		}
		w = cloneWorld(t, w)
		for tick := int32(1); tick < tc.duration; tick++ {
			Step(w, []Command{MoveTo(id, CellPoint{X: 6, Y: 2})})
			g, ok := w.Entity(id)
			if !ok || !g.Downed() || !g.Dying() || g.Alive() || g.MaxHP != 0 || g.HP != 0 ||
				g.Dwell != uint16(tc.duration-tick) || g.Defence != 36 || g.HasTarget || g.X != 2 || g.Y != 2 {
				t.Fatalf("corpse max %d tick %d: present %t, HP %d/%d, stage %d, dwell %d, defence %d, moving %t",
					tc.maximum, tick, ok, g.HP, g.MaxHP, g.Decay, g.Dwell, g.Defence, g.HasTarget)
			}
			if tick == 6 {
				w = cloneWorld(t, w)
				hit := cloneWorld(t, w)
				a := &hit.entities[0]
				a.AlwaysHits, a.DamageBase, a.Reach, a.AttackCharge = true, 4, 3, 1
				// A strike under way: the group pass takes a body from an
				// attacker who has not begun (AI-374).
				a.HasAttackTarget, a.AttackTarget, a.AttackPhase, a.AttackCountdown = true, id, AttackCharging, 2
				Step(hit, nil)
				Step(hit, nil)
				victim, _ := hit.Entity(id)
				if victim.HP >= 0 || victim.Defence != 36 || victim.Dwell != g.Dwell-2 {
					t.Fatalf("blow during fall: HP %d, defence %d, dwell %d", victim.HP, victim.Defence, victim.Dwell)
				}
			}
		}
		// The pass that ends the dwell leaves the Ghost its cell; the next
		// tears it down (MOVE-133).
		Step(w, nil)
		if g, ok := w.Entity(id); !ok || !g.Dying() || g.Dwell != 0 {
			t.Fatalf("corpse max %d: Ghost present %t, dying %t, dwell %d at the dwell's end", tc.maximum, ok, g.Dying(), g.Dwell)
		}
		Step(w, nil)
		rows := w.CurrentTerminalActors()
		// The teardown finishes the body of a non-ground mover (UNIT-650).
		if _, ok := w.Entity(id); ok || len(rows) != 2 || rows[1].ID != id || rows[1].HP != controlSpiritCorpseHP || rows[1].Stage != consumedCorpseStage {
			t.Fatalf("corpse max %d: Ghost still present %t, terminal rows %+v", tc.maximum, ok, rows)
		}
	}
}
