package sim

// AutoCastSetting is one Player's automatic-casting preference byte: a level
// mask and three target bits (R2-ENGINE-345, R2-ENGINE-360, R2-ENGINE-361).
// Both games read this one setting (DIV-3006).
type AutoCastSetting uint8

const (
	AutoCastOwn     AutoCastSetting = 1
	AutoCastAllies  AutoCastSetting = 2
	AutoCastNeutral AutoCastSetting = 4
	autoCastTargets                 = AutoCastOwn | AutoCastAllies | AutoCastNeutral

	AutoCastMinimum AutoCastSetting = 0x08
	AutoCastAverage AutoCastSetting = 0x18
	AutoCastMaximum AutoCastSetting = 0x38
	autoCastLevels                  = AutoCastMaximum

	// DefaultAutoCast is the preference constructor's value: Average, Own
	// (R2-ENGINE-345). A second-game Player without a stored setting reads it.
	DefaultAutoCast = AutoCastAverage | AutoCastOwn
)

// PlayerParameterAutoCast carries a whole setting byte in the command value.
const PlayerParameterAutoCast PlayerParameter = 5

// autoCastLevelList lists the three levels in order; AutoCastLevel numbers them
// 1 to 3 after Off, 0.
var autoCastLevelList = [...]AutoCastSetting{AutoCastMinimum, AutoCastAverage, AutoCastMaximum}

// Level returns the level mask, or zero when the byte names none of the three.
func (s AutoCastSetting) Level() AutoCastSetting {
	switch l := s & autoCastLevels; l {
	case AutoCastMinimum, AutoCastAverage, AutoCastMaximum:
		return l
	}
	return 0
}

// Targets returns the three target bits.
func (s AutoCastSetting) Targets() AutoCastSetting { return s & autoCastTargets }

// LevelNumber is 0 for Off and 1, 2 or 3 for Minimum, Average or Maximum.
func (s AutoCastSetting) LevelNumber() int {
	for i, l := range autoCastLevelList {
		if s.Level() == l {
			return i + 1
		}
	}
	return 0
}

// AutoCastLevel is the level LevelNumber numbers; 0 and any other number is
// Off.
func AutoCastLevel(number int) AutoCastSetting {
	if number >= 1 && number <= len(autoCastLevelList) {
		return autoCastLevelList[number-1]
	}
	return 0
}

// WithLevel keeps the target bits and replaces the level; a zero level is
// Off.
func (s AutoCastSetting) WithLevel(level AutoCastSetting) AutoCastSetting {
	return s.Targets() | level.Level()
}

// AutoCast returns the Player's setting. A Player without a stored setting
// reads Off with the Own target bit in the first game (DIV-3006), so a level
// chosen later keeps the constructor's target, and the constructor's
// DefaultAutoCast in the second. Off casts nothing by level.
func (w *World) AutoCast(player uint32) AutoCastSetting {
	if player < w.players() {
		if s := w.autoCastSetting[player]; s.Level() != 0 {
			return s
		}
	}
	return autoCastDefaultBodies[w.game.autoCastDefault]()
}

// autoCastDefaultRule selects the setting a Player without a stored one reads.
type autoCastDefaultRule uint8

const (
	autoCastDefaultTargets autoCastDefaultRule = iota
	autoCastDefaultFull
)

// autoCastDefaultBodies holds the default each autoCastDefaultRule reads.
var autoCastDefaultBodies = [...]func() AutoCastSetting{
	autoCastDefaultTargets: func() AutoCastSetting { return DefaultAutoCast.Targets() },
	autoCastDefaultFull:    func() AutoCastSetting { return DefaultAutoCast },
}

// AutoCastStored reports whether the Player carries a stored setting.
func (w *World) AutoCastStored(player uint32) bool {
	return player < w.players() && w.autoCastSetting[player].Level() != 0
}

// SetAutoCast stores a setting. A byte without a level clears the stored
// setting, so the Player reads its game's default again: Off in the first
// game. A byte carrying bits outside the level and target masks, or a level
// mask that is none of the three, is refused.
func (w *World) SetAutoCast(player uint32, s AutoCastSetting) bool {
	if player >= w.players() || s&^(autoCastLevels|autoCastTargets) != 0 || s&autoCastLevels != 0 && s.Level() == 0 {
		return false
	}
	if s.Level() == 0 {
		s = 0
	}
	w.autoCastSetting[player] = s
	return true
}

// autoCastTiers lists, per level bit, the first-game arms the level adds:
// Heal and Shield (R2-ENGINE-346); Bless and Haste; the four protections and
// Invisibility (R2-ENGINE-347). Second-game rows reach them through their arm.
// blessPaused: the level skips a candidate a Bless was prepared at within
// blessPauseTicks (R2-ENGINE-1200, R2-ENGINE-349); the Maximum level's ally
// attempts carry the same test, its self Invisibility none (R2-ENGINE-3550).
var autoCastTiers = [...]struct {
	bit         AutoCastSetting
	mana        int32
	arms        []uint16
	blessPaused bool
}{
	{0x08, 5, autoCastArmsAt(1), false},
	{0x10, 10, autoCastArmsAt(2), true},
	{0x20, 40, autoCastArmsAt(3), true},
}

// AutoCastLevelOfArm is the level whose list holds arm, or zero.
func AutoCastLevelOfArm(arm uint16) AutoCastSetting {
	if l := spellArmOf(arm).autoCast.level; l > 0 {
		return autoCastLevelList[l-1]
	}
	return 0
}

// AutoCastLevelOfSpell is AutoCastLevelOfArm for a table row id.
func (w *World) AutoCastLevelOfSpell(id uint16) AutoCastSetting {
	return AutoCastLevelOfArm(w.spellArm(id))
}

type supportCastPolicy struct {
	minimumMana  int32
	requiresHeal bool
	// freeHeal: the Heal arms ask no cost. A Heal the caster cannot pay for
	// ends the attempt (AI-963, R2-ENGINE-2041).
	freeHeal bool
	idleOnly bool
	// pick: candidates are Heal's area list, and support past Heal goes to one
	// drawn candidate (AI-785, AI-786, R2-ENGINE-1244).
	pick           supportPickRule
	groundSlotOnly bool // AI-866, R2-ENGINE-2003
	shield         supportShield
}

// supportHeld is the idle-only policy's hold: the caster's own cast or attack
// target (AI-353, R2-ENGINE-1420), so a unit that fights by casts is held
// through its cast and its recovery (computerSupportArm).
func (w *World) supportHeld(ci int) bool {
	return w.castHolds(ci, waitIdleHeal) || w.entities[ci].HasAttackTarget && w.healProgramme(ci) != programmeSupport
}

// healProgramme is the Group programme a computer healer's heal follows, or 0
// for a player's unit, an ungrouped one and a game whose heal follows none.
func (w *World) healProgramme(ci int) uint8 {
	_, computer := w.computerSupport(w.entities[ci])
	g := w.savedGroupFor(w.entities[ci].ID)
	if !computer || g == nil {
		return 0
	}
	return g.AI[0x20]
}

// healsOnTheMove reports a programme whose healer heals away from any post, so
// its Group's walk does not hold it (R2-ENGINE-1420, R2-ENGINE-3818).
func (w *World) healsOnTheMove(ci int) bool {
	switch w.healProgramme(ci) {
	case orderStandGround, orderSwarm2, programmeSupport, programmeNone:
		return true
	}
	return false
}

// supportOffPost reports a member of a Group at order 1, 2 or, in the second
// game, 18 that does not stand centred on its order cell: such a member walks
// there and enters no support (AI-776, AI-910, R2-ENGINE-1420).
func (w *World) supportOffPost(ci int) bool {
	g := w.savedGroupFor(w.entities[ci].ID)
	if g == nil {
		return false
	}
	e := w.entities[ci]
	at := cell{x: int32(g.AI[10]), y: int32(g.AI[11])}
	switch w.savedRoute(g) {
	case orderGuard:
		at = cell{x: e.PostX, y: e.PostY}
	case orderSwarm:
	default:
		return false
	}
	return at != (cell{}) && (cellOf(&e) != at || e.Transit != 0)
}

// supportShield is where the sequence tries Shield at the caster.
type supportShield uint8

const (
	shieldBeforeCandidates supportShield = iota
	shieldAfterCandidateHeal
	shieldNone
)

// computerSupportSetting admits every non-hostile owner.
const computerSupportSetting = AutoCastMinimum | AutoCastOwn | AutoCastAllies | AutoCastNeutral

// computerSupportPolicy is the computer mage's support policy of both games;
// the profile gives its Shield step alone.
var computerSupportPolicy = supportCastPolicy{minimumMana: 11, requiresHeal: true, freeHeal: true,
	idleOnly: true, pick: supportPicksDrawn, groundSlotOnly: true}

// computerSupport is that policy for e, and whether e is a computer's unit.
func (w *World) computerSupport(e Entity) (supportCastPolicy, bool) {
	p := computerSupportPolicy
	p.shield = w.game.computerShield
	return p, w.computerControlledUnit(e)
}

// supportCast shares the self-support prefix and book admission with the
// computer policy (R2-ENGINE-1244, AI-785).
func (w *World) supportCast(ci int) {
	w.visitSupport(ci, nil)
}

func (w *World) visitSupport(ci int, offers *castOffers) {
	caster := w.entities[ci]
	s := w.AutoCast(caster.Owner)
	policy := supportCastPolicy{minimumMana: autoCastTiers[0].mana}
	if computer, ok := w.computerSupport(caster); ok {
		// The computer heal and support stand behind the mage bit (AI-784,
		// R2-ENGINE-3551).
		if !skillMage(caster) {
			return
		}
		policy, s = computer, computerSupportSetting
	} else if !w.HumanOwner(caster.Owner) {
		return
	}
	if !manaWordCovers(caster.Mana, policy.minimumMana) || s&autoCastTiers[0].bit == 0 || policy.idleOnly && w.supportHeld(ci) {
		return
	}
	// A computer unit whose withdrawal step walks or casts it now prepares no
	// heal: the step overwrites it on the pass (AI-WITHDRAW-026, R2-ENGINE-1442).
	if policy.idleOnly && (w.withdrawalHolds(ci) || w.supportOffPost(ci)) {
		return
	}
	heal := autoCastRoleArm(autoCastHealer)
	var healRule SpellRule
	if policy.requiresHeal {
		id := w.spellIDOfArm(heal)
		rule, ok := w.bookSpell(caster, uint32(id))
		if !ok || !knowsSpell(caster, uint32(id)) {
			return
		}
		healRule = rule
	}
	if caster.HP != caster.MaxHP && w.trySupport(ci, ci, heal, false, policy.freeHeal, offers) {
		return
	}
	if policy.shield == shieldBeforeCandidates && w.trySupport(ci, ci, autoCastRoleArm(autoCastShielder), true, false, offers) {
		return
	}
	pick := supportPicks[policy.pick]
	candidates := pick.candidates(w, ci, s, healRule, policy)
	if ti, ok := pick.patient(w, ci, candidates); ok && w.trySupport(ci, ti, heal, false, policy.freeHeal, offers) {
		return
	}
	pick.finish(w, ci, s, candidates, policy, offers)
}

// firstHurt is the heal arms' patient past the caster: the first candidate
// in list order whose integer health quotient is below 1 and that has a
// health system (AI-785, AI-789, MAGIC-485). inReach keeps only candidates
// within the caster's Heal reach by the automatic choice's reach test
// (R2-ENGINE-1793).
func (w *World) firstHurt(ci int, candidates []int, inReach bool) (int, bool) {
	caster := w.entities[ci]
	rule, known := w.bookSpell(caster, uint32(w.spellIDOfArm(autoCastRoleArm(autoCastHealer))))
	if !w.walk.castBudget.visit(len(candidates)) {
		return -1, false
	}
	asksPeriod := w.spellRow().playerHealAsksPeriod && !w.computerControlledUnit(caster)
	for _, ti := range candidates {
		t := w.entities[ti]
		if t.MaxHP <= 0 || t.HP/t.MaxHP >= 1 || asksPeriod && int16(t.HealthRegenPeriod) == 0 {
			continue
		}
		if inReach && (!known || !w.withinCastReach(&caster, &t, w.castReachOf(caster, rule), reachChoice)) {
			continue
		}
		return ti, true
	}
	return -1, false
}

// blessPauseTicks is how long after a Bless is prepared at a unit the
// support level leaves Bless and Haste at it (R2-ENGINE-349).
const blessPauseTicks = 20

// blessPaused reports a unit a Bless was prepared at within blessPauseTicks.
func (w *World) blessPaused(ti int) bool {
	at := w.entities[ti].blessPrepared
	return at != 0 && w.tick-(at-1) <= blessPauseTicks
}

// notePreparedCast is the target's record of the last cast prepared at it:
// the one cast preparer writes the spell and the clock on its target
// (R2-ENGINE-1143), and only a Bless is ever read back.
func (w *World) notePreparedCast(c bookCast) {
	ti := indexOfEntity(w.entities, c.Target)
	if c.AtCell || ti < 0 {
		return
	}
	w.entities[ti].blessPrepared, w.entities[ti].teleportPrepared = 0, 0
	if c.Spell == w.blessingSpell() {
		w.entities[ti].blessPrepared = w.tick + 1
	} else if ci := indexOfEntity(w.entities, c.Caster); ci >= 0 && w.orderedTeleport(w.entities[ci], c.Target, c.Spell) {
		w.entities[ti].teleportPrepared = w.tick + 1
	}
}

// PreparedCast is the record of a cast prepared at Target: its spell and the
// clock (R2-ENGINE-1143).
type PreparedCast struct {
	Target EntityID
	Spell  uint16
	Clock  uint32
}

// PreparedCasts is that record for each target this World still knows it of:
// a Bless mark, and each book cast at a target in its wind-up.
func (w *World) PreparedCasts() []PreparedCast {
	var out []PreparedCast
	for _, e := range w.entities {
		if e.teleportPrepared != 0 {
			out = append(out, PreparedCast{Target: e.ID, Spell: w.spellIDOfArm(teleportArm), Clock: uint32(e.teleportPrepared - 1)})
		}
		if e.blessPrepared != 0 {
			out = append(out, PreparedCast{Target: e.ID, Spell: w.blessingSpell(), Clock: uint32(e.blessPrepared - 1)})
		}
	}
	for _, c := range w.bookCasts {
		ci := indexOfEntity(w.entities, c.Caster)
		if ci < 0 || c.AtCell || c.Phase != bookCharging {
			continue
		}
		charge := castWindupTicks(w.entities[ci])
		out = append(out, PreparedCast{Target: c.Target, Spell: c.Spell, Clock: w.fineClock() - uint32(charge-min(c.Remaining, charge))})
	}
	return out
}

// supportPickRule selects how support past Heal chooses its target: every
// candidate in turn, or one drawn candidate.
type supportPickRule uint8

const (
	supportPicksAll supportPickRule = iota
	supportPicksDrawn
)

// supportPick holds a supportPickRule's candidate list and its cast past Heal.
// patient is Heal's patient past the caster: tested against Heal's reach, or
// for the drawn rule taken from a list that holds only candidates within it.
type supportPick struct {
	candidates func(w *World, ci int, s AutoCastSetting, heal SpellRule, policy supportCastPolicy) []int
	finish     func(w *World, ci int, s AutoCastSetting, candidates []int, policy supportCastPolicy, offers *castOffers)
	patient    func(w *World, ci int, candidates []int) (int, bool)
}

// supportPicks holds the body each supportPickRule runs.
var supportPicks = [...]supportPick{
	supportPicksAll: {
		candidates: func(w *World, ci int, s AutoCastSetting, _ SpellRule, _ supportCastPolicy) []int {
			return w.autoCastCandidates(ci, s, false)
		},
		finish: func(w *World, ci int, s AutoCastSetting, candidates []int, _ supportCastPolicy, offers *castOffers) {
			for _, l := range autoCastTiers[1:] {
				if s&l.bit == 0 || w.entities[ci].Mana < l.mana {
					return
				}
				for _, ti := range candidates {
					if l.blessPaused && w.blessPaused(ti) {
						continue
					}
					for _, arm := range l.arms {
						if spellArmOf(arm).autoCast.role == autoCastHider && (ti == ci || w.autoCastNeutral(ci, ti)) {
							continue
						}
						if w.trySupport(ci, ti, arm, true, false, offers) {
							return
						}
					}
				}
			}
			w.trySupport(ci, ci, autoCastRoleArm(autoCastHider), true, false, offers)
		},
		patient: func(w *World, ci int, candidates []int) (int, bool) {
			return w.firstHurt(ci, candidates, true)
		},
	},
	supportPicksDrawn: {
		candidates: func(w *World, ci int, s AutoCastSetting, heal SpellRule, policy supportCastPolicy) []int {
			return w.areaListOrder(ci, w.autoCastCandidates(ci, s, heal.HealHostile), int64(heal.MaxRange), policy.groundSlotOnly)
		},
		finish: func(w *World, ci int, _ AutoCastSetting, candidates []int, policy supportCastPolicy, _ *castOffers) {
			// This Shield arm compares no cost: an unpaid Shield ends the
			// attempt and no other spell is drawn (R2-ENGINE-4544).
			if policy.shield == shieldAfterCandidateHeal && w.autoCastAt(ci, ci, autoCastRoleArm(autoCastShielder), true, true) {
				return
			}
			w.supportDraw(ci, candidates, policy)
		},
		patient: func(w *World, ci int, candidates []int) (int, bool) {
			return w.firstHurt(ci, candidates, false)
		},
	},
}

// autoCastAt attempts arm on the actor at ti. A buff whose effect stands on
// the target is not attempted. A free attempt asks no cost and reports an
// unpaid arm as done.
func (w *World) autoCastAt(ci, ti int, arm uint16, buff, free bool) bool {
	return w.trySupport(ci, ti, arm, buff, free, nil)
}

func (w *World) trySupport(ci, ti int, arm uint16, buff, free bool, offers *castOffers) bool {
	if !w.walk.castBudget.visit(1) {
		return false
	}
	rule, ok := w.autoCastAdmits(ci, ti, arm, free)
	if !ok {
		return false
	}
	id := rule.ID
	if _, standing := effectIndex(w.attached, w.entities[ti].ID, id); buff && standing {
		return false
	}
	if offers != nil {
		if ti == ci || w.withinCastReach(&w.entities[ci], &w.entities[ti], w.castReachOf(w.entities[ci], rule), reachChoice) {
			offers.add(w, ci, ti, rule)
		}
		return false
	}
	if w.unsafeUnorderedArea(ci, ti, rule) {
		return false
	}
	if free && !bookAffords(w.entities[ci], rule) {
		return true
	}
	return w.startUnbidden(ci, Cast(w.entities[ci].ID, w.entities[ti].ID, SpellID(id)), w.castOrder)
}

// autoCastAdmits is autoCastAt's book, cost and target admission of arm.
func (w *World) autoCastAdmits(ci, ti int, arm uint16, free bool) (SpellRule, bool) {
	id := w.spellIDOfArm(arm)
	rule, ok := w.bookSpell(w.entities[ci], uint32(id))
	if !ok || !rule.runsArm(arm) || !knowsSpell(w.entities[ci], uint32(id)) || !free && !manaWordCovers(w.entities[ci].Mana, rule.ManaCost) {
		return SpellRule{}, false
	}
	return rule, w.autoCastArmAdmits(arm, w.entities[ti])
}

// supportDraw is the computer's support past Heal: one drawn candidate of the
// caster's owner gets Heal when hurt, and at full mana one drawn Defensive
// book row unless its effect stands (AI-786, R2-ENGINE-1244). Nothing kept
// casts nothing (DIV-4951).
func (w *World) supportDraw(ci int, candidates []int, policy supportCastPolicy) {
	if len(candidates) == 0 {
		return
	}
	ti := candidates[w.rng.aiRange(int32(len(candidates)))]
	caster, t := w.entities[ci], w.entities[ti]
	heal, shield := autoCastRoleArm(autoCastHealer), autoCastRoleArm(autoCastShielder)
	if t.Owner != caster.Owner || t.HP != t.MaxHP && w.autoCastAt(ci, ti, heal, false, policy.freeHeal) || caster.Mana != caster.MaxMana {
		return
	}
	var kept []uint16
	for _, row := range w.spells {
		arm := row.arm()
		if arm == heal || arm == shield && policy.shield != shieldNone || !autoCastable(row) {
			continue
		}
		if rule, ok := w.autoCastAdmits(ci, ti, arm, false); ok && rule.ID == row.ID && rule.Defensive {
			kept = append(kept, arm)
		}
	}
	if len(kept) > 0 {
		w.autoCastAt(ci, ti, kept[w.rng.aiRange(int32(len(kept)))], true, false)
	}
}

// areaListOrder keeps the candidates within reach cells of actor ci in the
// order the area list of a Heal or a cover visits them: his cell, then each ring
// outward (AI-336, AI-866, R2-ENGINE-1245). A candidate stands once per cell
// of its footprint inside the square (AI-697, R2-ENGINE-1188, R2-ENGINE-1530).
func (w *World) areaListOrder(ci int, candidates []int, reach int64, groundSlotOnly bool) []int {
	centre := cellOf(&w.entities[ci])
	at := map[cell][]int{}
	for _, ti := range candidates {
		t := &w.entities[ti]
		if groundSlotOnly && lawDomain(t.Domain) == 3 {
			continue
		}
		w.listBody(at, ti, func(c cell) bool { return centre.chebyshevTo(c) <= reach })
	}
	out := at[centre]
	walkCellRings(centre, reach, cellRingWalk{}, func(x, y int64) bool {
		if !w.walk.castBudget.visit(1) {
			return true
		}
		out = append(out, at[cell{x: int32(x), y: int32(y)}]...)
		return false
	})
	return out
}

// listBody adds actor i to at under each cell of its footprint that it entered
// and keep admits.
func (w *World) listBody(at map[cell][]int, i int, keep func(cell) bool) {
	e := &w.entities[i]
	eachFootprintCell(e.TokenSize, e.X, e.Y, edgeKeepAll, func(cx, cy int32) bool {
		if c := (cell{x: cx, y: cy}); keep(c) && w.enteredCell(i, cx, cy) {
			at[c] = append(at[c], i)
		}
		return true
	})
}

func (w *World) autoCastNeutral(ci, ti int) bool {
	c, t := w.entities[ci], w.entities[ti]
	return c.Owner != t.Owner && !w.relations.Locked(c.Owner, t.Owner) && !w.hostileTo(&c, &t)
}

// supportAffinity reports whether the target boxes admit t: the relation byte
// decides, whose map diagonal 0x12 holds the ally bit, so the Allies box
// admits the caster's own units too (R2-ENGINE-1793).
func (w *World) supportAffinity(c, t *Entity, s AutoCastSetting) bool {
	rel := w.relations.Byte(c.Owner, t.Owner)
	return rel&(relationHostile|relationLocked) == 0 && s&AutoCastNeutral != 0 ||
		rel&relationLocked != 0 && s&AutoCastAllies != 0 || t.Owner == c.Owner && s&AutoCastOwn != 0
}

// autoCastCandidates lists living or raisable, non-hostile actors the
// automatic choice sees (autoChoiceSees) and the target bits admit, in entity order. The caster is always admitted
// (R2-ENGINE-360). Range is the cast's own admission. healsHostile keeps hostiles
// for a computer's Heal row that heals them.
func (w *World) autoCastCandidates(ci int, s AutoCastSetting, healsHostile bool) []int {
	caster := w.entities[ci]
	count := w.choiceCount()
	if !w.walk.castBudget.visit(count) {
		return nil
	}
	var sight autoChoiceSight
	var out []int
	for n := range count {
		i := w.choiceAt(n)
		t := w.entities[i]
		if !autoCastTargetAdmitted(t) {
			continue
		}
		// Support policy keeps living or raisable actors with health.
		if !t.Alive() && !(t.OrdinaryTargetable() && t.restorativeTargetable()) || t.MaxHP <= 0 {
			continue
		}
		// Support policy exempts self from target bits, hostility and sight.
		if i != ci {
			switch {
			case w.hostileTo(&caster, &t) && !w.computerHealKeeps(caster, t):
				if !healsHostile {
					continue
				}
			case !w.supportAffinity(&caster, &t, s):
				continue
			}
			if w.computerHealRefuses(caster, t) || !w.autoChoiceSees(ci, i, &sight) {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}
