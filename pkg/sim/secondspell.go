package sim

import (
	"cmp"
	"slices"

	"againrom/pkg/rules"
)

// AssignSecondGameArms marks every row of a second-game table with its arm
// It runs where the table is loaded or decoded.
func AssignSecondGameArms(table []SpellRule) {
	for i := range table {
		table[i].Arm = SecondGameSpellArm(table[i].ID)
	}
	AssignBroughtArms(rules.SpellGameSecond, table)
}

// secondDrawSpan is the span of the second game's 1..n draw: a spread of 0
// still draws 1 (R2-ENGINE-026).
func secondDrawSpan(spread int64) int32 {
	return int32(max(spread, 1) - 1)
}

// secondBlankCurse is the second game's Stone Curse whose Effects string
// parses to no kind. Its cast attaches a blank timed effect under the row's
// own id (R2-ENGINE-453): kind none, magnitude 0. The record alone holds its
// target, by the first game's Stone Curse hold (stoneCursed; R2-ENGINE-454).
func secondBlankCurse(s *spellRow, rule SpellRule) bool {
	return s.second(rule).blankCurse && rule.EffectKind == EffectNone
}

// blankEffectRow reports whether the table row id attaches a blank effect.
func (w *World) blankEffectRow(id uint16) bool { return blankEffectRowOf(w.spellRow(), w.spells, id) }

// BlankEffectRow is blankEffectRow for the SAV importer.
func (w *World) BlankEffectRow(id uint16) bool { return w.blankEffectRow(id) }

func blankEffectRowOf(s *spellRow, spells []SpellRule, id uint16) bool {
	for _, r := range spells {
		if r.ID == id {
			return secondBlankCurse(s, r)
		}
	}
	return false
}

// secondCurseCeiling is the signed n of the second game's Stone Curse
// duration draw: the word (P*240*m)/100, m 2 for a spell cast and 1 for an
// item cast, times 100 less the target's signed Earth protection, over 100
// (R2-ENGINE-025, R2-ENGINE-2232, R2-ENGINE-4702). A negative power wraps in
// the word; Earth above 100 gives a negative n.
func secondCurseCeiling(power, earth int32, item bool) int32 {
	m := int64(2)
	if item {
		m = 1
	}
	d0 := int64(uint16(int64(power) * 240 * m / 100))
	return int32(scaleByResistance(d0, int16(earth)))
}

// curseCeilingWord is n where a duration word stands for the ceiling.
func curseCeilingWord(n int32) uint16 {
	return uint16(min(max(n, 0), durationTickCeiling))
}

// effectRenewal is what the record of an effect holds after its spell landed on
// its target again. restarts: the magnitude comes off and goes on anew.
type effectRenewal struct {
	magnitude int32
	duration  uint16
	restarts  bool
}

// renewal is the meeting of two effects of one spell on one target. The first
// game's record takes the second's time and, unless the second is continuous,
// its magnitude, smaller ones too (MAGIC-940). The second game's keeps the
// larger of each and starts again, but for Poison Cloud (R2-ENGINE-6252).
func (s *spellRow) renewal(rule SpellRule, held ActiveEffect, magnitude int32, duration uint16, mode EffectMode) effectRenewal {
	switch {
	case keepsLargerOnRepeat(s, rule):
		return effectRenewal{renewedMagnitude(s, rule, held.Magnitude, magnitude), max(held.Remaining, duration), !areaRow(rule.arm()).poison}
	case mode&EffectContinuous != 0:
		return effectRenewal{held.Magnitude, duration, false}
	}
	return effectRenewal{magnitude, duration, true}
}

// keepsLargerOnRepeat is a row whose repeat cast keeps the larger signed
// magnitude and the larger duration: every second-game arm (R2-ENGINE-986).
func keepsLargerOnRepeat(s *spellRow, rule SpellRule) bool {
	return s.second(rule).keepsLarger
}

// renewedMagnitude is the magnitude a renewal keeps of the standing old and
// the incoming next: the larger as the original signs it. A row that keeps
// the deeper cut holds the original's positive magnitude as a negative delta,
// so the smaller delta is the larger magnitude.
func renewedMagnitude(s *spellRow, rule SpellRule, old, next int32) int32 {
	if s.second(rule).keepsDeeperCut {
		return min(old, next)
	}
	return max(old, next)
}

// SpellCreature is one actor a spell creates, built by the loader from the
// Units row Name names: the actor, its pack and what it wears.
type SpellCreature struct {
	Name  string
	Actor Entity
	Pack  []ItemStack
	Worn  [EquipSlots]ItemInstance
	// Positions is what it wears in the places a mod adds.
	Positions []Position
}

// DeclareSpellCreatures installs the actors a Summon cast can create. A
// World with none refuses the cast before it is paid.
func (w *World) DeclareSpellCreatures(creatures []SpellCreature) {
	w.spellCreatures = nil
	for _, c := range creatures {
		c.Pack, c.Positions = cloneStacks(c.Pack), ClonePositions(c.Positions)
		w.spellCreatures = append(w.spellCreatures, c)
	}
}

// SpellCreatures is the declared creature list, for a rebuild to carry.
func (w *World) SpellCreatures() []SpellCreature {
	out := make([]SpellCreature, len(w.spellCreatures))
	for i, c := range w.spellCreatures {
		c.Pack, c.Positions = cloneStacks(c.Pack), ClonePositions(c.Positions)
		out[i] = c
	}
	return out
}

func (w *World) spellCreature(name string) (SpellCreature, bool) {
	for _, c := range w.spellCreatures {
		if c.Name == name {
			return c, true
		}
	}
	return SpellCreature{}, false
}

// SummonCreatureNames are the Units row names a second-game Summon builds
// from: kind roll 1, 2 and 3, each bare at level 1 and with `.` and the level
// digit above it (R2-ENGINE-455, R2-ASSET-107).
var SummonCreatureNames = [...]string{"Squirrel", "Turtle", "Foot_Animated"}

// summonSkill is the Astral skill slot the Summon level reads.
const summonSkill = 5

// summonCreation is how Summon's creature is built: from a finished unit of
// the reuse list when there is one (R2-ENGINE-455), with the summoned mark, in a Group
// under the guard setter (R2-ENGINE-788).
var summonCreation = actorCreationProfile{suppressRewards: true, guards: true, pooled: true}

// summonRadius is the radius of the placement search around the caster.
const summonRadius = 6

// SummonCreatureName is the Units row a Summon by a caster of the given Astral
// skill builds for kind roll k in 1..3: level clamp(astral/25 + 1, 1, 4)
// (R2-ENGINE-026), the level appended above 1, so `.5` is never built.
func SummonCreatureName(astral, k int32) string {
	level := min(max(astral/25+1, 1), 4)
	name := SummonCreatureNames[k-1]
	if level > 1 {
		name += "." + string(rune('0'+level))
	}
	return name
}

// castSummon is the second game's Summon arm (R2-ENGINE-455): it rolls the
// kind 1..3, builds the creature its level names for the caster's Player and
// places it alone in a new group by the positioning search around the
// caster's cell. A failed placement aborts the cast; the cost is already paid
// at the cast's entry (R2-ENGINE-544). The creature carries the caster's key,
// so the world pass caps it (summonCapPass) and the summoned mark, so its
// death pays and drops nothing (R2-ENGINE-535). It takes a finished unit of
// the reuse list first, whose id the creature keeps (poolCreation).
func (w *World) castSummon(ci int) bool {
	caster := w.entities[ci]
	k := 1 + w.uniform(secondDrawSpan(int64(len(SummonCreatureNames))))
	c, ok := w.spellCreature(SummonCreatureName(caster.Skill[summonSkill], k))
	if !ok {
		return false
	}
	actor := c.Actor
	actor.Owner, actor.summonKey = caster.Owner, summonKeyOf(caster.ID)
	id, err := w.createActor(actor, c.Pack, c.Worn, caster.X, caster.Y, secondPlacement(caster.X, caster.Y, summonRadius), true, w.poolCreation(summonCreation))
	if err != nil {
		return false
	}
	w.dressAdded(id, c.Positions)
	w.castObservation.recordCreatedActor(id, c.Name)
	w.recountROM2Activity()
	return true
}

// listIDs are the ids at indices ci and ti before a row whose payload changes
// the unit list applies, nil for every other row: a creature that reuses a
// pooled id stands before the actors above it in id order, and a raise takes
// its corpse out. listIndices finds both again.
func (w *World) listIDs(rule SpellRule, ci, ti int) []EntityID {
	if arm := spellArmOf(rule.arm()); !arm.summon && !arm.controlSpirit {
		return nil
	}
	ids := []EntityID{^EntityID(0), ^EntityID(0)}
	for k, i := range []int{ci, ti} {
		if i >= 0 && i < len(w.entities) {
			ids[k] = w.entities[i].ID
		}
	}
	return ids
}

// listIndices is ci and ti found again by the ids listIDs took, -1 for a unit
// that left the list. A raise leaves no target either: a session hero's body
// stays in the list, and the raise does not touch it (MAGIC-251); a corpse id
// taken over names the raised unit.
func (w *World) listIndices(rule SpellRule, ids []EntityID, ci, ti int) (int, int) {
	if ids == nil {
		return ci, ti
	}
	ci, ti = indexOfEntity(w.entities, ids[0]), indexOfEntity(w.entities, ids[1])
	if spellArmOf(rule.arm()).controlSpirit {
		ti = -1
	}
	return ci, ti
}

// summonKeyOf is the key a caster gives its creatures: the id plus one, so a
// real caster never yields 0, which means no key (R2-ENGINE-455 stores the
// caster's own nonzero word, and the original reads 0 as no key). The map is
// increasing, so the pass's ascending key order is ascending caster id.
func summonKeyOf(caster EntityID) EntityID { return caster + 1 }

// Summoner is the caster of summoned actor id, and whether it is a summoned one.
func (w *World) Summoner(id EntityID) (EntityID, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return 0, false
	}
	key := w.entities[i].summonKey
	if key == 0 {
		return 0, false
	}
	return key - 1, true
}

// summonCapSpan is the span of the world pass's draw per key: 1..100.
const summonCapSpan = 100

// summonedDeathHP is the health the cap pass and a keyed fall's dwell end
// store on a keyed actor (R2-ENGINE-776); it lies past the corpse ladder's
// last rung, so the body leaves the world when its dwell ends.
const summonedDeathHP = -10000

// summonCapPass is the second game's world pass cap on summoned actors
// (R2-ENGINE-776): count the keyed actors per key, draw r in 1..100 once per
// key in ascending key order and mark the key when r < n, then give the first
// keyed actor of each marked key, in ascending id, the death. So at most one
// actor per key leaves per pass, and a key with one actor never loses it.
func (w *World) summonCapPass() {
	type keyCount struct {
		key    EntityID
		n      int
		marked bool
	}
	var counts []keyCount
	find := func(key EntityID) (int, bool) {
		return slices.BinarySearchFunc(counts, key, func(c keyCount, k EntityID) int { return cmp.Compare(c.key, k) })
	}
	for i := range w.entities {
		if key := w.entities[i].summonKey; key != 0 && !w.removedNow(w.entities[i].ID) {
			j, found := find(key)
			if !found {
				counts = slices.Insert(counts, j, keyCount{key: key})
			}
			counts[j].n++
		}
	}
	for j := range counts {
		counts[j].marked = int(1+w.uniform(secondDrawSpan(summonCapSpan))) < counts[j].n
	}
	for i := range w.entities {
		if key := w.entities[i].summonKey; key != 0 && !w.removedNow(w.entities[i].ID) {
			if j, _ := find(key); counts[j].marked {
				counts[j].marked = false
				w.entities[i].summonKey = 0
				w.entities[i].setCurrentHealth(summonedDeathHP)
				w.clearFelled(i)
				// No body is drawn at this health, so none lies for a dwell
				// (R2-ENGINE-3271, R2-ENGINE-5139).
				w.entities[i].Dwell = 0
			}
		}
	}
}

// secondPlacement is the second game's positioning search around (x, y)
// (R2-ENGINE-531): the one placement search, run on the second game's row. It
// draws y then x, holds every candidate to 8..dimension-9, skips a row below 12
// on a session map (R2-ENGINE-2094), and passes where the actor's footprint is
// free. The Shop and Inn leave runs the same search through its row.
func secondPlacement(x, y, r int32) actorSearch { return freeCellSearch(x, y, r, secondGameSearch) }

// freeCellSearch is the positioning search by row s around (x, y) at radius
// r, passing where the actor's footprint is free.
func freeCellSearch(x, y, r int32, s placeSearch) actorSearch {
	return func(n *World, i int) (int32, int32, bool) {
		return n.placementCell(x, y, r, s, func(cx, cy int32) bool { return n.placeFree(i, cx, cy) })
	}
}

// SpellRuleLands reports a row this build can land: an applicable row that is
// not a staged area with no stage program. The census reads it; casting
// reaches the same refusal.
func SpellRuleLands(rule SpellRule) bool {
	if !spellApplicable(rule) {
		return false
	}
	return !rule.Area || areaModeFor(rule) != areaModeRing || ringStageCount(rule.arm()) != 0
}

// HasEffectArm reports whether target carries the lasting effect of the row
// running arm: presentation asks by arm, so a second-game row draws as its
// own effect and never as the first-game spell of the same id.
func (w *World) HasEffectArm(target EntityID, arm uint16) bool {
	return w.hasAttachedSpell(target, w.armSpellID(arm))
}

// SpellArm is the arm the table row id runs; an id no row carries is its own
// arm.
func (w *World) SpellArm(id uint16) uint16 { return w.spellArm(id) }
