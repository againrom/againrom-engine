package sim

import (
	"encoding/binary"
	"fmt"
	"sort"

	"againrom/pkg/rules"
)

// EffectKind is the installed spell-effect vocabulary this simulation
// consumes. Singular spell arms still select by spell id.
type EffectKind uint8

const (
	EffectNone EffectKind = iota
	EffectHealth
	EffectSpeed
	EffectScanRange
	EffectAbsorption
	EffectProtectionFire
	EffectProtectionWater
	EffectProtectionAir
	EffectProtectionEarth
	EffectBless
	EffectCurse
	EffectInvisible
	EffectHealthRegeneration
	EffectManaRegeneration
	EffectBody
	EffectMind
	EffectReaction
	EffectSpirit
)

type EffectMode uint8

const (
	EffectDuration   EffectMode = 1
	EffectContinuous EffectMode = 2
	EffectCharges    EffectMode = 4
	EffectSingleUse  EffectMode = 8
)

// SpellRule is this package's own stdlib-only record of one row of the spell
// table: the id, the mana cost, the school, the maximum range, the damage
// pair, and the two flags a cast reads. It is a PLAIN VALUE — no pointer,
// no slice — so it is copied by assignment and a world holding one holds
// nothing that still reaches into pkg/data, which this package may not
// import (the determinism wall, AGENTS.md).
//
// School selects the target's elemental Protection byte for a damaging
// spell. The field is canonical because all three consumers affect
// deterministic simulation.
type SpellRule struct {
	// Zero retains the timing of native saves written before form95.
	Delivery, EffectSpeed int32
	ID                    uint16
	Complication          uint8
	ManaCost              int32
	School                uint8
	MaxRange              uint8
	DamageMin             int32
	DamageMax             int32
	TargetsUnit           bool
	Damaging              bool
	Defensive             bool
	// Transient book resolution; these fields never enter the table/wire.
	bookInstance  bool
	bookDefensive uint8
	// itemCast marks a scroll or weapon release, which the second game's
	// Stone Curse duration reads (R2-ENGINE-025).
	itemCast bool

	// Restorative is the row's own healing flag, the exact complement of
	// Damaging over the one row that carries damage columns and heals with
	// them. The two are never both true, and a row that is neither is one this
	// build has no arm for and refuses.
	Restorative bool

	// Area is the row's SHAPE: true for a row that lands an area effect
	// standing on a cell, false for one that lands a point effect on a unit. It
	// is the `Distribution system` column reduced to the one bit
	// MAGIC-SHAPE-008 decodes — value 1 is a point effect, anything else an
	// area effect.
	//
	// IT IS NOT TargetsUnit. That is a different column of the same row and
	// the two disagree on shipped rows: Shield is a point effect whose
	// `Spell Target` is 2. TargetsUnit gates a COMMANDED cast's choice of
	// victim; Area decides what an APPLIED cast leaves behind.
	Area         bool
	Distribution uint8
	Radius       uint8

	// AreaDuration is the first term of an area effect's own lifetime in
	// ticks: `(AreaDuration << 4) + (power << 4)/10`, the second term added
	// only for a non-zero power. Read only on a row whose Area is true.
	AreaDuration    int32
	SpellDuration   int32
	EffectKind      EffectKind
	EffectMode      EffectMode
	EffectMagnitude int32
	EffectDuration  uint16

	HealHostile bool     `json:",omitempty"`
	SelfCast    bool     `json:",omitempty"`
	AreaHits    AreaHits `json:",omitempty"`

	// Rays is a mod's Prismatic Spray cap; zero keeps the power rule.
	Rays uint8 `json:",omitempty"`

	// Arm names the singular behaviour the row runs, as the first game's id
	// of that behaviour. Zero means the row's own ID, which is every first-game
	// row. ArmNone is a row with no singular behaviour. The World's game
	// chooses how a row runs (spellRows).
	Arm uint16 `json:",omitempty"`
}

// ArmNone is the arm of a row that runs no singular behaviour: its damage
// pair and its effect record are all it carries.
const ArmNone = rules.SpellArmNone

// ArmID is the first-game id of the behaviour the row runs.
func (r SpellRule) ArmID() uint16 { return r.arm() }

// SpellArmOfID is the arm of the table row id, or id itself when no row has it.
func SpellArmOfID(table []SpellRule, id uint32) uint32 {
	for _, r := range table {
		if uint32(r.ID) == id {
			return uint32(r.arm())
		}
	}
	return id
}

func (w *World) spellArm(id uint16) uint16 {
	return uint16(SpellArmOfID(w.spells, uint32(id)))
}

const MaxRays = 100

// RayLimit is the one ray-count rule, a maximum.
func (r SpellRule) RayLimit(power int32) int {
	if r.Rays != 0 {
		return int(r.Rays)
	}
	return int(max(min(power/20+2, 7), 0))
}

type AreaHits uint8

const (
	AreaHitsAll AreaHits = iota
	AreaHitsNotOwn
	AreaHitsHostile
)

// GhostTemplate is the actor definition a Control Spirit cast raises, the
// `Ghost` Units row as pkg/mapload resolves it (MAGIC-249). The raise replaces
// the corpse stores (raisedGhost). A saved policy older than the whole row
// leaves the added columns zero.
type GhostTemplate ActorDefinition

// Raisable reports whether the template names a class at all. A world built
// against no definition table, or one whose table ships no `Ghost` row, holds
// the zero value and raises nothing — the cast is refused at admission rather
// than producing an actor no front end can draw.
func (g GhostTemplate) Raisable() bool { return g.Class != 0 }

// fault refuses a template whose raised actor the decoder would refuse.
func (g GhostTemplate) fault() error {
	if !g.Domain.defined() {
		return fmt.Errorf("movement domain %d is not defined", uint8(g.Domain))
	}
	if err := experienceSlotFault(g.XPSlot); err != nil {
		return err
	}
	if err := g.NativeBasis.Validate(); err != nil {
		return err
	}
	if err := g.Book.Validate(g.KnownSpells); err != nil {
		return err
	}
	return secondaryDamageFault(g.SecondaryDamage)
}

type durationScale uint8

const (
	durationSlow durationScale = iota
	durationFast
)

// Q56 samples of 1.025^p and 1.05^p for p=0..100. The simulation package
// admits no floating point; fixed samples keep the decoded duration expression
// deterministic while preserving every reachable power.
var durationSlowQ56 = [101]uint64{
	72057594037927936, 73859033888876128, 75705509736098032, 77598147479500464, 79538101166487968,
	81526553695650160, 83564717538041408, 85653835476492448, 87795181363404736, 89990060897489856,
	92239812419927088, 94545807730425264, 96909452923685888, 99332189246778016, 101815493977947472,
	104360881327396144, 106969903360581040, 109644150944595552, 112385254718210432, 115194886086165680,
	118074758238319808, 121026627194277808, 124052292874134736, 127153600195988096, 130332440200887776,
	133590751205909968, 136930519986057696, 140353782985709136, 143862627560351856, 147459193249360640,
	151145673080594624, 154924314907609504, 158797422780299712, 162767358349807200, 166836542308552352,
	171007455866266144, 175282642262922784, 179664708319495840, 184156326027483232, 188760234178170272,
	193479240032624512, 198316221033440128, 203274126559276096, 208355979723257984, 213564879216339424,
	218904001196747904, 224376601226666560, 229986016257333216, 235735666663766528, 241629058330360672,
	247669784788619648, 253861529408335136, 260208067643543488, 266713269334632064, 273381101067997824,
	280215628594697760, 287221019309565184, 294401544792304256, 301761583412111872, 309305622997414592,
	317038263572349952, 324964220161658688, 333088325665700096, 341415533807342592, 349950922152526144,
	358699695206339264, 367667187586497728, 376858867276160128, 386280338958064064, 395937347432015616,
	405835781117816000, 415981675645761344, 426381217536905344, 437040747975327936, 447966766674711104,
	459165935841578880, 470645084237618304, 482411211343558720, 494471491627147648, 506833278917826304,
	519504110890771904, 532491713663041152, 545804006504617088, 559449106667232512, 573435334333913280,
	587771217692260992, 602465498134567552, 617527135587931648, 632965313977629824, 648789446827070592,
	665009182997747328, 681634412572690944, 698675272887008128, 716142154709183232, 734045708576912768,
	752396851291335552, 771206772573618816, 790486941887959296, 810249115435158144, 830505343321037056,
	851267976904062848,
}

var durationFastQ56 = [101]uint64{
	72057594037927936, 75660473739824336, 79443497426815552, 83415672298156336, 87586455913064160,
	91965778708717376, 96564067644153248, 101392271026360912, 106461884577678960, 111784978806562912,
	117374227746891056, 123242939134235616, 129405086090947408, 135875340395494784, 142669107415269536,
	149802562786033024, 157292690925334656, 165157325471601408, 173415191745181472, 182085951332440576,
	191190248899062592, 200749761344015744, 210787249411216544, 221326611881777376, 232392942475866240,
	244012589599659584, 256213219079642560, 269023880033624704, 282475074035305952, 296598827737071296,
	311428769123924864, 327000207580121088, 343350217959127168, 360517728857083520, 378543615299937728,
	397470796064934656, 417344335868181376, 438211552661590464, 460122130294670016, 483128236809403520,
	507284648649873728, 532648881082367424, 559281325136485824, 587245391393310208, 616607660962975744,
	647438044011124480, 679809946211680768, 713800443522264832, 749490465698378112, 786964988983297024,
	826313238432461952, 867628900354085120, 911010345371789312, 956560862640378880, 1004388905772397824,
	1054608351061017728, 1107338768614068736, 1162705707044772096, 1220840992397010944, 1281883042016861440,
	1345977194117704704, 1413276053823589888, 1483939856514769408, 1558136849340507904, 1636043691807533312,
	1717845876397910272, 1803738170217805824, 1893925078728696064, 1988621332665131008, 2088052399298387712,
	2192455019263307264, 2302077770226472704, 2417181658737796096, 2538040741674686464, 2664942778758420480,
	2798189917696342016, 2938099413581158912, 3085004384260217344, 3239254603473228288, 3401217333646889472,
	3571278200329234432, 3749842110345696256, 3937334215862981120, 4134200926656130560, 4340910972988937216,
	4557956521638384128, 4785854347720303616, 5025147065106319360, 5276404418361634816, 5540224639279717376,
	5817235871243703296, 6108097664805889024, 6413502548046183424, 6734177675448493056, 7070886559220917248,
	7424430887181964288, 7795652431541062656, 8185435053118115840, 8594706805774021632, 9024442146062723072,
	9475664253365860352,
}

// spellPowerMax is the highest power a cast reaches: the sum of school skill
// and Mind less 30, clamped to 0..spellPowerMax.
const spellPowerMax = 255

// durationTickCeiling is the largest duration word an effect can hold. A longer
// result saturates there.
const durationTickCeiling = 65535

// pointEffectNeedsOwner reports a PointEffect payload whose tick skips its
// child when the target unit has no owner (MAGIC-483, R2-ENGINE-2233).
// Unique arms (Heal, Drain Life, Teleport, Control Spirit, Summon) and area
// effects do not travel in a PointEffect.
func pointEffectNeedsOwner(rule SpellRule) bool {
	if rule.Area || rule.Restorative {
		return false
	}
	arm := spellArmOf(rule.arm())
	return !arm.drain && !arm.teleport && !arm.controlSpirit && !arm.summon
}

// ownerlessPointTarget is the owner check both spell paths share. A point
// effect on a target with no owner skips its child and only attributes the
// cast: handled is true then, and applied reports whether the target took it.
func (w *World) ownerlessPointTarget(ci, ti int, rule SpellRule) (handled, applied bool) {
	if !pointEffectNeedsOwner(rule) || ti < 0 || ti >= len(w.entities) || w.entities[ti].Owner != 0 {
		return false, false
	}
	if !w.spellActsOn(w.entities[ti], rule) {
		return true, false
	}
	w.pointAttribution(ci, ti, rule)
	return true, true
}

func (w *World) ordinaryEffect(ci, ti int, rule SpellRule, power int32) bool {
	if rule.Delivery == 2 {
		return w.queuePointDelivery(ci, ti, rule, power)
	}
	if rule.Delivery == 1 {
		if handled, applied := w.ownerlessPointTarget(ci, ti, rule); handled {
			return applied
		}
	}
	ids := w.summonIDs(rule, ci, ti)
	applied := w.ordinaryEffectPayload(ci, ti, rule, power, blowDirect)
	if applied {
		ci, ti = w.summonIndices(ids, ci, ti)
		w.pointAttribution(ci, ti, rule)
	}
	return applied
}

// ordinaryAreaEffect shares the payload with an ordinary point application but
// runs AreaEffect's distinct post-payload attribution programme.
func (w *World) ordinaryAreaEffect(ci, ti int, rule SpellRule, power int32) bool {
	blow := blowArea
	if areaRow(rule.arm()).footprint {
		// Fire Ball applies a copy of its damage object, which carries the
		// caster to the blow resolver as a direct hit (R2-ENGINE-3572).
		blow = blowDirect
	}
	applied := w.ordinaryEffectPayload(ci, ti, rule, power, blow)
	if applied {
		w.areaAttribution(ci, ti, rule)
	}
	return applied
}

func (w *World) ordinaryEffectPayload(ci, ti int, rule SpellRule, power int32, blow blowHookKind) bool {
	if ti < 0 || ti >= len(w.entities) {
		return false
	}
	// One gate serves direct, area, script and item application (spellActsOn):
	// restorative Heal may revive above -10, and Control Spirit owns its
	// explicit corpse route.
	if !w.spellActsOn(w.entities[ti], rule) {
		return false
	}
	if rule.Restorative {
		// The apply arm refuses a target the caster's player is hostile to
		// (MAGIC-TARGET-017). The cast itself is admitted and paid, and
		// its marks and event are produced; only the health stays unchanged.
		// A script cast has no caster and no side.
		if !rule.HealHostile && ci >= 0 && ci < len(w.entities) && w.entities[ti].Owner != w.entities[ci].Owner &&
			w.hostileTo(&w.entities[ci], &w.entities[ti]) {
			return true
		}
		w.applySpellHealing(ci, ti, rule, power)
		return true
	}
	arm := spellArmOf(rule.arm())
	if arm.drain && !rule.Damaging {
		w.applyDrainLife(ci, ti, rule, power)
		return true
	}
	if rule.Damaging {
		blowRelationRules[w.game.blowRelation].damagePayload(w, ci, ti, blow)
		before := w.entities[ti].HP
		w.applySpellDamage(ci, ti, rule, power)
		// The direct-damage resolver precedes the envelope tail. The temporary
		// kind is the spell's damage/school kind; a normal point or area tail
		// replaces it with the actual spell id after this payload returns.
		w.resolveDamageAttribution(ci, ti, int8(rule.School))
		if removed := int64(before) - int64(w.entities[ti].HP); removed > 0 {
			w.awardSpellDamage(ci, ti, rule, removed)
		}
		return true
	}
	switch {
	case arm.teleport:
		if ci < 0 {
			return false
		}
		// The cast has been admitted and paid. A relocation veto does not
		// undo that cast or suppress its presentation (MAGIC-TELEPORT-174).
		w.relocateActor(ci, w.entities[ti].X, w.entities[ti].Y, w.castObservation)
		return true
	case arm.controlSpirit:
		if ci < 0 || w.corpseRaiseProfile().prefer && !bonesCorpse(w.entities[ti]) || w.controlSpiritCorpseAt(w.entities[ti].X, w.entities[ti].Y) < 0 {
			return false
		}
		consumed, _ := w.raiseControlSpirit(ci, ti)
		return consumed
	case arm.summon:
		return ci >= 0 && w.castSummon(ci)
	}
	kind, mag, duration, mode := w.pointEffect(ti, rule, power)
	if w.spellRow().second(rule).drawnDuration {
		// The second game's Stone Curse keeps the low word of its draw over
		// the signed ceiling; 0 attaches nothing and a word above 9600 never
		// counts down (R2-ENGINE-025, R2-ENGINE-4702).
		n := secondCurseCeiling(power, w.entities[ti].Protection[3], rule.itemCast)
		if duration = uint16(w.uniform(n)); duration == 0 {
			return false
		}
	}
	if kind == EffectNone && !secondBlankCurse(w.spellRow(), rule) {
		return false
	}
	applied := w.applyPointEffect(ci, ti, rule, kind, mag, duration, mode)
	if applied && effectIsTimed(mode) && arm.attachAward && w.game.skillAward.attachAward {
		w.awardSpellDamage(ci, ti, rule, int64(w.entities[ti].MaxHP)*3/100)
	}
	return applied
}

const effectTimedModes = EffectDuration | EffectContinuous

func effectIsTimed(mode EffectMode) bool { return mode&effectTimedModes != 0 }

func (w *World) applyPointEffect(ci, ti int, rule SpellRule, kind EffectKind, mag int32, duration uint16, mode EffectMode) bool {
	if !effectIsTimed(mode) {
		if mode&7 != 0 {
			mag = int32(int16(mag))
		}
		if !w.landEffectDeltaMode(ti, rule, kind, mag, mode) {
			return false
		}
		w.clearFelled(ti)
		return true
	}
	casterID := ^EntityID(0)
	if ci >= 0 && ci < len(w.entities) {
		casterID = w.entities[ci].ID
	}
	return w.attachEffect(w.entities[ti].ID, casterID, rule, kind, mag, duration, mode)
}

// pointEffect gives admission and apply the same magnitude and duration.
// Stone Curse reads the victim's Earth protection (MAGIC-SING-019).
func (w *World) pointEffect(ti int, rule SpellRule, power int32) (EffectKind, int32, uint16, EffectMode) {
	arm := spellArmOf(rule.arm())
	// Magnitudes read the low byte; Poison and durations the signed word.
	low := int32(uint8(power))
	if own := arm.own; own.kind != EffectNone {
		if (own.kind == EffectBless || own.kind == EffectCurse) && w.sessionBlessRules() {
			return own.kind, 0, uint16(power << 4), EffectDuration
		}
		mag := int32(1)
		if own.scaled {
			mag = ownScaledMagnitude(low)
			if m, ok := magnitudeUnder(w.rules, rule, low); ok {
				mag = m
			}
		}
		return own.kind, mag, spellDurationOf(w.spellRow(), w.rules, rule, power, durationEffect), EffectDuration
	}
	kind, mode := rule.EffectKind, rule.EffectMode
	mag, duration := rule.EffectMagnitude, spellDurationOf(w.spellRow(), w.rules, rule, power, durationEffect)
	if arm.magnitude != nil {
		mag = arm.magnitude(mag, low)
	}
	if arm.poisonScaled {
		mag = w.spellRow().poisonOf(mag, power)
	}
	if arm.stoneCurse {
		// The magnitude is the row's own column (MAGIC-EFFECT-015); Earth
		// protection scales the duration (MAGIC-SING-019).
		if ti >= 0 && ti < len(w.entities) && !w.spellRow().second(rule).drawnDuration {
			// MAGIC-303, MAGIC-482: the word times 100 less the signed Earth
			// resistance, divided by 100, kept as a word; zero is one.
			duration = uint16(scaleByResistance(int64(duration), int16(w.entities[ti].Protection[3])))
			if duration == 0 {
				duration = 1
			}
		} else if ti >= 0 && ti < len(w.entities) {
			// The second game's duration is drawn at the apply up to this
			// ceiling, and the effect is timed whatever its row parsed to
			// (R2-ENGINE-025, R2-ENGINE-453).
			duration = curseCeilingWord(secondCurseCeiling(power, w.entities[ti].Protection[3], rule.itemCast))
			mode |= EffectDuration
		}
	}
	if m, ok := magnitudeUnder(w.rules, rule, low); ok && arm.formulaMagnitude {
		mag = m
	}
	if second := w.spellRow().second(rule); second.versusTicks && w.sessionBlessRules() {
		duration = uint16(power << 4)
		if second.versusMagnitude != nil {
			mag = second.versusMagnitude(low)
		}
	}
	return kind, mag, duration, mode
}

// pointEffectRefusal names the row-specific condition an ordinary apply
// requires of its victim, or the empty string when the apply will land.
//
// Control Spirit still requires a bones corpse. Teleport placement is an
// application-time veto after admission and payment (MAGIC-TELEPORT-174).
//
// IT IS READ-ONLY AND ROLLS NOTHING, which is what lets the same function
// answer for BookSpellRefusal, the lawful real-save instrument, and for the
// pre-cost gate inside castSpell.
func (w *World) controlSpiritCellRefusal(ci int, x, y int32) string {
	if ci < 0 {
		return "control spirit has no caster"
	}
	corpse := w.controlSpiritCorpseAt(x, y)
	if corpse < 0 {
		return "control spirit target is not a bones corpse"
	}
	if _, available := w.NextEntityID(); !available {
		return "no entity id left to raise into"
	}
	if _, ok := w.raiseTemplate(w.entities[corpse]); !ok {
		return "no ghost template loaded"
	}
	return ""
}

func (w *World) pointEffectRefusal(ci, vi int, rule SpellRule, power int32) string {
	arm := spellArmOf(rule.arm())
	if rule.Area || rule.Damaging || rule.Restorative || arm.drain || arm.prismatic {
		return ""
	}
	switch {
	case arm.controlSpirit:
		if r := w.controlSpiritCellRefusal(ci, w.entities[vi].X, w.entities[vi].Y); r != "" {
			return r
		}
		if w.corpseRaiseProfile().prefer && !bonesCorpse(w.entities[vi]) {
			return "control spirit target is not a bones corpse"
		}
		return ""
	case arm.teleport:
		if ci < 0 {
			return "teleport has no caster"
		}
		return ""
	case arm.summon:
		if ci < 0 {
			return "summon has no caster"
		}
		if _, available := w.NextEntityID(); !available {
			return "no entity id left to summon into"
		}
		if len(w.spellCreatures) == 0 {
			return "no summon creature loaded"
		}
		return ""
	}
	if secondBlankCurse(w.spellRow(), rule) {
		return ""
	}
	kind, _, duration, mode := w.pointEffect(vi, rule, power)
	if kind == EffectNone {
		return "row carries no effect kind"
	}
	if effectIsTimed(mode) && duration == 0 && !w.spellRow().pulseBeforeFreeze {
		return "effect duration is zero"
	}
	return ""
}

// raisedGhost overlays the profile's corpse stores on its resolved template
// (MAGIC-249, R2-ENGINE-781). Untouched fields stay the template's. With
// initialised the stores read the template, as when the corpse is the unit
// the init loaded the template into.
func (w *World) raisedGhost(ci, ti int, id EntityID, initialised bool) (Entity, bool) {
	src, caster := w.entities[ti], w.entities[ci]
	p := w.corpseRaiseProfile()
	k, _ := p.kind(src)
	c, ok := w.raiseTemplate(src)
	if !ok {
		return Entity{}, false
	}
	e := c.Actor
	e.ID, e.X, e.Y, e.Owner = id, src.X, src.Y, caster.Owner
	if p.creation.inherited {
		e.Group, e.Facing, e.DesiredFacing = caster.Group, src.Facing, src.Facing
	}
	if initialised {
		src = c.Actor
	}
	// The corpse's maximum halved toward zero, with no floor: a maximum of 0,
	// 1 or -1 raises a health-0 actor (MAGIC-570).
	e.HP, e.MaxHP = max(src.MaxHP/2, p.healthFloor), max(src.MaxHP/2, p.healthFloor)
	if k.fullHealth {
		e.HP, e.MaxHP = src.MaxHP, src.MaxHP
	}
	if p.fallAtZero && e.MaxHP == 0 {
		e.deferFall()
	}
	e.ToHit, e.Defence = src.ToHit, src.Defence
	e.Reaction, e.Mind, e.Spirit = src.Reaction/2+1, src.Mind, src.Spirit
	if k.body != 0 {
		body := int32(int16(src.NativeBasis.Body))
		if src.ActorLoad.Source.Class != 0 {
			body = int32(int16(src.ActorLoad.Source.Stats[0]))
		}
		if k.body == 2 {
			body = body/2 + 1
		}
		if e.ActorLoad.Source.Class != 0 {
			e.ActorLoad.Source.Stats[0] = uint16(body)
		} else {
			e.NativeBasis = e.NativeBasis.WithBody(uint16(body))
		}
	}
	e.GainsXP, e.summonKey = false, 0
	if e.ActorLoad.Source.Class != 0 {
		s := &e.ActorLoad.Source
		s.Stats[1], s.Stats[2], s.Stats[3] = uint16(e.Reaction), uint16(e.Mind), uint16(e.Spirit)
		s.Stats[8], s.Stats[9] = uint16(e.HP), uint16(e.MaxHP)
		binary.LittleEndian.PutUint16(s.Attack[:], uint16(e.ToHit))
		binary.LittleEndian.PutUint16(s.Defence[:], uint16(e.Defence))
	}
	if e.Reach == 0 {
		e.Reach = 1
	}
	if e.TokenSize == 0 {
		e.TokenSize = 1
	}
	if p.creation.inherited {
		w.constructFacing(&e)
	}
	e.standAtPost()
	return e, true
}

func spellApplicable(rule SpellRule) bool {
	// A zero-speed flight does not fire: every route that asks whether a row
	// can be cast refuses it before payment or scroll use (R2-ENGINE-1567).
	if flightWithoutSpeedRefusal(rule) != "" {
		return false
	}
	return rule.Area || rule.Damaging || rule.Restorative || rule.EffectKind != EffectNone || spellArmOf(rule.arm()).applies
}

// castsAtActor reports a row a book cast aims at an actor: a unit-target or
// area row, or one of the arms that land on the actor named whatever the
// row's target column says. Admission and release ask it alike.
func castsAtActor(rule SpellRule) bool {
	return rule.Area || rule.TargetsUnit || spellArmOf(rule.arm()).atActor
}

// SpellMayTargetCaster reports a row a commanded book cast may name its own
// caster as victim: the row lands on an actor and is not a damage row without
// the self-cast flag. The cast admission refuses the rest by the same terms.
func SpellMayTargetCaster(rule SpellRule) bool {
	return spellApplicable(rule) && castsAtActor(rule) && (!rule.Damaging || rule.SelfCast)
}

// normaliseSpells is the constructor's own act over a caller's spell table:
// a COPY, in the caller's own order — unlike normaliseSacks this does not
// sort, because that order is the order a front end reads a book's spells
// out in, and reordering it here would take it away from whoever built the
// table.
//
// IT IS A LINEAR SCAN AND NOT A MAP, on normaliseSacks' own ground
// (sack.go): the table this build ever reads holds 28 rows, and a map here
// would put Go's randomised iteration order on a path that builds canonical
// state, for no benefit a scan does not already give at this size.
func normaliseSpells(in []SpellRule) ([]SpellRule, error) {
	out := append([]SpellRule(nil), in...)
	for i, sp := range out {
		if sp.bookInstance || sp.bookDefensive != 0 {
			return nil, fmt.Errorf("sim: resolved book instance is not a table row")
		}
		if sp.ID == 0 {
			return nil, fmt.Errorf("sim: spell at index %d is id 0, which names no row", i)
		}
		if sp.ManaCost < 0 {
			return nil, fmt.Errorf("sim: spell %d has a negative mana cost %d", sp.ID, sp.ManaCost)
		}
		if sp.HealHostile && !sp.Restorative || sp.SelfCast && !sp.Damaging || sp.AreaHits > AreaHitsHostile || sp.AreaHits != AreaHitsAll && !sp.Area ||
			sp.Rays != 0 && (!spellArmOf(sp.arm()).prismatic || sp.Rays > MaxRays) {
			return nil, fmt.Errorf("sim: spell %d sets a target filter its row has no arm for", sp.ID)
		}
		if sp.DamageMin < 0 || sp.DamageMax < 0 {
			return nil, fmt.Errorf("sim: spell %d has a negative damage column (%d, %d)",
				sp.ID, sp.DamageMin, sp.DamageMax)
		}
		for j := 0; j < i; j++ {
			if out[j].ID == sp.ID {
				return nil, fmt.Errorf("sim: spell id %d is repeated", sp.ID)
			}
		}
	}
	return out, nil
}

// Spells returns the world's spell table as a fresh copy, in the world's own
// order: mutating the result, or a caller reusing the slice beneath it,
// cannot reach the world it came from — Entities' and Sacks' own rule
// (world.go, sack.go). SpellRule is a plain value, so the slice copy alone
// is the whole of the guarantee; there is no inner slice or pointer a
// shallow copy could still share.
func (w *World) Spells() []SpellRule {
	return append([]SpellRule(nil), w.spells...)
}

// Ghost returns the world's ghost template. GhostTemplate is a plain value
// with no slice or pointer in it, so the return is already a copy and a caller
// that mutates it cannot reach the world it came from — Spells' own rule.
//
// It exists for pkg/mapload's mission REBUILDS (start.go), which read the
// spell table back off the world FromALMWith already built rather than
// resolving the definition table a second time. The template travels the same
// way for the same reason.
func (w *World) Ghost() GhostTemplate { return w.ghost }

func (w *World) findSpell(id uint32) (SpellRule, bool) {
	for _, sp := range w.spells {
		if uint32(sp.ID) == id {
			return sp, true
		}
	}
	return SpellRule{}, false
}

// isMage reports whether e is a mage: an entity with a mana pool (DECODED).
// The predicate is one expression in one place, matching the routine the
// game's own class bit is itself set from — it is derived rather than
// chosen, and there is nowhere else in this package it could come to differ
// from this.
func isMage(e Entity) bool { return e.MaxMana > 0 }

func weaponSpellFor(spells []SpellRule, e Entity) (SpellRule, bool) {
	if e.WeaponSpell == 0 || !isMage(e) {
		return SpellRule{}, false
	}
	for _, sp := range spells {
		if uint32(sp.ID) == uint32(e.WeaponSpell) {
			return sp, true
		}
	}
	return SpellRule{}, false
}

func (w *World) weaponSpell(e Entity) (SpellRule, bool) {
	if !w.wornWeaponHoldsSpell(e) {
		return SpellRule{}, false
	}
	return weaponSpellFor(w.spells, e)
}

// wornWeaponHoldsSpell reports whether e's worn Weapon, the source of its
// weapon spell, holds the Spell an equip builds. In the first game a Weapon
// without it, classed or plain, neither replaces the attack with a cast nor
// rides the strike (MAGIC-379, MAGIC-AUTOCAST-020) until an equip builds it;
// an innate spell has no Weapon to hold one.
func (w *World) wornWeaponHoldsSpell(e Entity) bool {
	return weaponSpellBodies[w.game.weaponSpell](w, e)
}

// weaponSpellRule selects whether a worn Weapon always holds its spell.
type weaponSpellRule uint8

const (
	weaponSpellBuiltAtEquip weaponSpellRule = iota
	weaponSpellKept
)

// weaponSpellBodies holds how each weaponSpellRule answers wornWeaponHoldsSpell.
var weaponSpellBodies = [...]func(w *World, e Entity) bool{
	weaponSpellBuiltAtEquip: func(w *World, e Entity) bool {
		if e.WeaponSpellSource != WeaponSpellItem {
			return true
		}
		i := indexOfEntity(w.entities, e.ID)
		if i < 0 {
			return true
		}
		return w.equipment[i][slotWeapon].SourceEquipment.Spell.Present
	},
	weaponSpellKept: func(*World, Entity) bool { return true },
}

// weaponRiderSpellFor answers the FIGHTER's rider arm of a weapon-borne
// spell (R3-B3, MAGIC-ITEM-007): the exact negation of weaponSpellFor's own
// isMage gate, so a caster's replacement arm and a fighter's rider arm can
// never both claim the same strike. `L05093` is the fighter predicate, and
// `HERO-CLASS-020` fixes it as the exact negation of the mage test
// weaponSpellFor reads.
func weaponRiderSpellFor(spells []SpellRule, e Entity) (SpellRule, bool) {
	if e.WeaponSpell == 0 || isMage(e) {
		return SpellRule{}, false
	}
	for _, sp := range spells {
		if uint32(sp.ID) == uint32(e.WeaponSpell) {
			return sp, true
		}
	}
	return SpellRule{}, false
}

// WeaponSpellCharacteristics is the state-free spell projection used by item
// and character presentation. Damage uses the same powered pair as the live
// apply, duration uses the same pre-target point-effect clock, and MaxRange is
// the raw weapon-release reach rather than a book cast's power-adjusted range.
// RayCount is SpellRule.RayLimit; Arm is SpellRule.ArmID.
type WeaponSpellCharacteristics struct {
	SpellID, Arm         uint16
	DamageMin, DamageMax int64
	DurationTicks        uint16
	// DurationCeilingTicks is the top of the second game's Stone Curse draw
	// for an item cast at the stored power, before Earth protection.
	DurationCeilingTicks   uint16
	MaxRange               uint8
	RayCount               uint8
	HasDamage, HasDuration bool
}

func weaponSpellCharacteristics(game rules.SpellGame, r Rules, rule SpellRule, power int32) (WeaponSpellCharacteristics, bool) {
	arm := spellArmOf(rule.arm())
	if arm.controlSpirit || !spellApplicable(rule) {
		return WeaponSpellCharacteristics{}, false
	}
	// Drain Life projects its transfer interval without the damaging flag;
	// Stone Curse projects duration instead of damage.
	if !rule.Damaging && !arm.drain && !arm.stoneCurse {
		return WeaponSpellCharacteristics{}, false
	}
	if rule.Damaging && !rule.TargetsUnit && !arm.prismatic {
		return WeaponSpellCharacteristics{}, false
	}

	out := WeaponSpellCharacteristics{SpellID: rule.ID, Arm: rule.arm(), MaxRange: rule.MaxRange}
	if rule.Damaging || arm.drain {
		out.DamageMin, out.DamageMax = SpellDamagePair(game, r, rule, power)
		out.HasDamage = true
	}
	if arm.stoneCurse {
		out.DurationTicks = spellDurationOf(spellRowOf(game), r, rule, power, durationEffect)
		out.HasDuration = true
		out.DurationCeilingTicks = curseCeilingWord(secondCurseCeiling(power, 0, true))
	}
	if arm.prismatic {
		out.RayCount = uint8(rule.RayLimit(power))
	}
	return out, true
}

// WeaponSpellCharacteristicsFor resolves e's caster-item arm and projects the
// exact row at the attachment's unclamped power. A fighter rider is excluded
// by weaponSpellFor's mage gate; it is not the tooltip route described here.
func WeaponSpellCharacteristicsFor(game rules.SpellGame, r Rules, e Entity, spells []SpellRule) (WeaponSpellCharacteristics, bool) {
	rule, ok := weaponSpellFor(spells, e)
	if !ok {
		return WeaponSpellCharacteristics{}, false
	}
	return weaponSpellCharacteristics(game, r, rule, e.WeaponSpellLevel)
}

// WeaponSpellDamageFor reports the damage interval a weapon-borne spell would
// use for e against spells. It is retained for combat and older presentation
// callers; the richer characteristics projection owns lookup and arithmetic.
func WeaponSpellDamageFor(game rules.SpellGame, r Rules, e Entity, spells []SpellRule) (base, spread int64, ok bool) {
	characteristics, ok := WeaponSpellCharacteristicsFor(game, r, e, spells)
	if !ok || !characteristics.HasDamage {
		return 0, 0, false
	}
	return characteristics.DamageMin,
		characteristics.DamageMax - characteristics.DamageMin, true
}

// WeaponSpellDamage reports the record damage pair used when id's current
// attack is replaced by its weapon-borne spell. It reaches the same
// weaponSpell lookup and record arithmetic as releaseWeaponSpell, including
// the live path's negative-spread fold; the first game's Drain Life draws
// one above this base. A physical attack or a spell without a projected
// interval answers false.
func (w *World) WeaponSpellDamage(id EntityID) (base, spread int64, ok bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return 0, 0, false
	}
	return WeaponSpellDamageFor(w.game.spellGame, w.rules, w.entities[i], w.spells)
}

// knowsSpell reports whether e's book has learned id: bit id of KnownSpells
// set (FR-4b). id is unsigned throughout its one caller's chain, built from
// a command's Y by an unsigned conversion, so the shift count is never
// negative; and a shift PAST the mask's own 32 bits answers false rather
// than panicking — Go's shift is total over any non-negative count — so an
// id no bit of this mask could ever carry is simply not known.
func knowsSpell(e Entity, id uint32) bool {
	return e.Book.State != BookAbsent && e.KnownSpells&(uint32(1)<<id) != 0
}

func spellPower(level, mind int32) int32 {
	p := level + mind - 30
	switch {
	case p < 0:
		return 0
	case p > spellPowerMax:
		return spellPowerMax
	}
	return p
}

// clampByte is a damage component held in the byte the original's effect
// record carries. A value above 255 saturates, so a power above 100 never
// wraps a large roll to a small one. A negative value keeps its two's
// complement byte, as before.
func clampByte(v int64) uint8 {
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// SpellRecordDamage computes the byte damage pair at power in binary64
// (TEXT-096, MAGIC-301, MAGIC-481, R2-ENGINE-2230, DIV-1882).
func SpellRecordDamage(dmin, dmax, power int32) (base, spread uint8) {
	f := doubleQuo(int64(uint8(power)), 30).add(doubleFromInt(1))
	if dmin > 0 {
		base = uint8(doubleFromInt(int64(dmin)).mul(f).trunc())
	}
	if dmax > 0 {
		spread = uint8(doubleFromInt(int64(dmax)).mul(f).sub(doubleFromInt(int64(base))).trunc())
	}
	return base, spread
}

// SpellColumnDamage keeps mod columns above 255 whole (DIV-3002). Byte
// columns retain the original record pair, including binary64 rounding.
func SpellColumnDamage(dmin, dmax, power int32) (base, spread int64) {
	if dmin <= 255 && dmax <= 255 {
		b, s := SpellRecordDamage(dmin, dmax, power)
		return int64(b), int64(s)
	}
	f := doubleQuo(int64(uint8(power)), 30).add(doubleFromInt(1))
	if dmin > 0 {
		base = doubleFromInt(int64(dmin)).mul(f).trunc()
	}
	if dmax > 0 {
		spread = doubleFromInt(int64(dmax)).mul(f).sub(doubleFromInt(base)).trunc()
	}
	return base, spread
}

// poisonMagnitude computes Poison Cloud's signed magnitude in binary64
// (MAGIC-302, MAGIC-481 divisor 30; R2-ENGINE-2230 divisor 45).
func poisonMagnitude(magnitude, power, divisor int32) int32 {
	f := doubleQuo(int64(power), int64(divisor)).add(doubleFromInt(1))
	return int32(int16(doubleFromInt(int64(int16(magnitude))).mul(f).trunc()))
}

// PoisonMagnitude is the first game's Poison Cloud magnitude at power.
func PoisonMagnitude(magnitude, power int32) int32 {
	return poisonMagnitude(magnitude, power, 30)
}

// scaleByResistance scales v by (100 - r) / 100 with signed r unbounded,
// truncating toward zero (MAGIC-482, R2-ENGINE-2232).
func scaleByResistance(v int64, r int16) int64 {
	return v * (100 - int64(r)) / 100
}

// ResistedSpellDamage is the first game's elemental component v after the
// signed resistance r: v itself at r zero, else trunc(v*(100-r)/100 + 0.75).
// The integer form is exact: the binary64 quotient lands on a quarter or
// stays at least a hundredth away from an integer (MAGIC-301).
func ResistedSpellDamage(v int64, r int16) int64 {
	if r == 0 {
		return v
	}
	return (v*(100-int64(r)) + 75) / 100
}

// SpellCharacteristics is the actor-dependent projection consumed by the
// spellbook popup. It is rebuilt from current canonical actor state and the
// immutable spell row; no UI cache or second copy of power/range/damage
// arithmetic can become stale after training, equipment or an attached effect.
//
// Power is the level a cast by this actor takes, and every figure here is
// formed at it. Range and Duration are the spell record's byte and word at
// that power (TEXT-096). DamageMin and DamageMax are the pair the cast's
// damage roll takes, from the cast's own spellDamageUnder; the original's
// record level reads 100 for a sum below 30 (TEXT-097), the owner's popup
// states the cast instead (DIV-1882).
type SpellCharacteristics struct {
	SkillLevel, SkillXP int32
	Power               int32
	ManaCost            int32
	Range               int64
	Duration            uint16
	Radius              uint8
	DamageMin           int64
	DamageMax           int64
	Magnitude           int32
	HasMagnitude        bool
}

func SpellCharacteristicsFor(game rules.SpellGame, r Rules, e Entity, rule SpellRule) SpellCharacteristics {
	if resolved, ok := BookRuleFor(e, rule); ok {
		rule = resolved
	}
	var level, xp int32
	if rule.School < skillSlots {
		level, xp = e.Skill[rule.School], e.SkillXP[rule.School]
	}
	power := spellPowerUnder(r, rule, level, e.Mind)
	c := SpellCharacteristicsAtPower(game, r, rule, power)
	c.SkillLevel, c.SkillXP = level, xp
	return c
}

// SpellCharacteristicsAtPower projects a spell at an item's fixed cast power.
func SpellCharacteristicsAtPower(game rules.SpellGame, r Rules, rule SpellRule, power int32) SpellCharacteristics {
	c := SpellCharacteristics{Power: power,
		ManaCost: rule.ManaCost, Range: spellRangeOf(r, rule, power, rangeRecord),
		Duration: spellDurationOf(spellRowOf(game), r, rule, power, durationRecord), Radius: rule.Radius}
	c.DamageMin, c.DamageMax = SpellDamagePair(game, r, rule, power)
	c.Magnitude, c.HasMagnitude = magnitudeUnder(r, rule, power)
	return c
}

// castSource is the row a cast lands from: an actor's book cast, or a map
// script's temporary caster, which has no actor (ci -1, no caster id) and
// flies from the cells its record names.
type castSource struct {
	ci           int
	caster       EntityID
	hasCaster    bool
	fromX, fromY int32
	facing       uint8
	fixedFacing  bool
	aim          areaAim
	// fanPrepared: a flying Prismatic Spray whose fan was queued at
	// admission (MAGIC-CASTCLOCK-171) lands nothing more here.
	fanPrepared bool
}

// landCast is the one landing of an admitted cast: an area row at (x, y), a
// point row on entity vi. It returns the prismatic victims and whether
// anything landed. Admission, cost, marks and awards stay with the source.
func (w *World) landCast(src castSource, rule SpellRule, power int32, vi int, x, y int32, obs *castObs) ([]CellPoint, bool) {
	switch {
	case rule.Area:
		return nil, w.landAreaAimed(src.aim, rule, uint16(power), src.caster, src.hasCaster, src.fromX, src.fromY, x, y, src.facing, src.fixedFacing, obs)
	case src.fanPrepared:
		return nil, true
	case spellArmOf(rule.arm()).prismatic:
		return w.applyPrismatic(src.ci, vi, rule, power), true
	case rule.Delivery == 2 && !src.hasCaster:
		w.queueSpellDelivery(spellDelivery{Target: w.entities[vi].ID, X: x, Y: y, FromX: src.fromX, FromY: src.fromY, Rule: rule, Power: power})
		return nil, true
	}
	return nil, w.ordinaryEffect(src.ci, vi, rule, power)
}

func (w *World) castSpell(ci int, victim EntityID, spellID uint32, obs *castObs) bool {
	caster := &w.entities[ci]
	casterID := caster.ID
	castFromX, castFromY := caster.X, caster.Y
	// 1. held by the world is already true — ci came from the lookup the
	// caller (stepWorld) already made. What is left is alive.
	if !caster.Alive() {
		return false
	}
	// 2. a mage, and one that knows this spell.
	if !bookCaster(*caster) || !knowsSpell(*caster, spellID) {
		return false
	}
	// 3. the spell id must name a row of the world's own table.
	rule, ok := w.bookSpell(*caster, spellID)
	if !ok {
		return false
	}
	// 4. The row must name one of the decoded ordinary effect arms. Point and
	// area delivery both converge here; the applicability table therefore owns
	// protections, modifiers, healing and damage instead of a caller-specific
	// allow-list.
	if !spellApplicable(rule) {
		return false
	}
	if !castsAtActor(rule) {
		return false
	}
	vi := indexOfEntity(w.entities, victim)
	if vi < 0 || !rule.Restorative && !w.spellActsOn(w.entities[vi], rule) {
		return false
	}
	if victim == caster.ID && rule.Damaging && !rule.SelfCast {
		return false
	}
	target := &w.entities[vi]
	// An area row cast at an actor lands where the actor stands at the
	// release, so each repeat follows it (MAGIC-428).
	aimX, aimY := unitAimCell(target)
	healthBefore := target.HP
	var level int32
	if rule.School < skillSlots {
		level = caster.Skill[rule.School]
	}
	power := spellPowerUnder(w.rules, rule, level, caster.Mind)
	if !castPayRules[w.game.castPay].payAndCheck(w, ci, rule, w.bookAlreadyPaid(caster.ID, spellID), castRefusals{
		heal:  func() string { return castUnitHealRefusal(*target, rule) },
		apply: func() string { return w.castUnitApplyRefusal(ci, vi, rule, power, aimX, aimY) },
	}) {
		return false
	}
	w.refreshAppliedBook(ci, spellID)
	w.castStartHiding(caster.ID, victim, false)

	arm := spellArmOf(rule.arm())
	w.burst.raised = 0
	summoned := w.summonIDs(rule, ci, vi)
	// An area landing's refusal was answered before the cost; its result is
	// not read here.
	victims, landed := w.landCast(castSource{ci: ci, caster: caster.ID, hasCaster: true,
		fromX: caster.X, fromY: caster.Y, facing: caster.Facing, fixedFacing: true,
		aim:         areaAim{Target: victim, Has: true},
		fanPrepared: arm.prismatic && rule.Delivery == 2 && w.bookAlreadyPaid(caster.ID, spellID)},
		rule, power, vi, aimX, aimY, obs)
	if !landed && !rule.Area {
		return false
	}
	if arm.controlSpirit {
		w.finishControlSpiritCast(casterID, rule, castFromX, castFromY, obs)
		w.recountROM2Activity()
		return true
	}
	ci, vi = w.summonIndices(summoned, ci, vi)

	w.markSpellEffect(ci, rule.ID)
	if rule.Delivery != 2 {
		w.markSpellEffect(vi, rule.ID)
	}
	// AND THE WAIT IS RELOADED ON EVERY APPLIED BOOK CAST, commanded or
	// unbidden alike, which is what makes the floor a property of the caster
	// rather than of the arm that reached it.
	if w.entities[ci].Alive() {
		w.entities[ci].CastWait = uint16(w.castRecoveryTicks(ci, originEstimate, rule))
	}
	// AND THE OBSERVATION BESIDE THE MARK, on the same "applied only" terms:
	// the mark says a unit was touched and the observation says by whom, which
	// is the one thing the mark cannot carry (castevent.go). It is recorded
	// HERE, where both indices and the row are in hand, and it changes no state
	// — obs is nil on every unobserved step.
	restored := int32(0)
	if rule.Restorative && w.entities[vi].HP > healthBefore {
		restored = w.entities[vi].HP - healthBefore
	}
	if !(arm.prismatic && rule.Delivery == 2 && w.bookAlreadyPaid(casterID, spellID)) && !w.presentedAtAdmission(rule) {
		obs.recordFromResult(w, ci, vi, rule, false, castFromX, castFromY, restored)
		obs.recordVictims(victims)
	}

	// MAGIC-TRAIN-018, MAGIC-501, R2-ENGINE-2256
	if !arm.prismatic {
		w.awardBookCast(ci, rule.ID)
	}
	w.recountROM2Activity()
	return true
}

func (w *World) finishControlSpiritCast(casterID EntityID, rule SpellRule, castFromX, castFromY int32, obs *castObs) {
	ci := indexOfEntity(w.entities, casterID)
	vi := indexOfEntity(w.entities, w.burst.raised)
	w.burst.raised = 0
	if ci < 0 {
		return
	}
	w.markSpellEffect(ci, rule.ID)
	if vi >= 0 {
		w.markSpellEffect(vi, rule.ID)
	}
	if w.entities[ci].Alive() {
		w.entities[ci].CastWait = uint16(w.castRecoveryTicks(ci, originEstimate, rule))
	}
	if vi >= 0 {
		obs.recordFrom(w, ci, vi, rule, false, castFromX, castFromY)
	}
	w.awardBookCast(ci, rule.ID)
}

// castBookAt is the point-target counterpart of castSpell. Area effects land
// at the point; Teleport moves its caster there; Control Spirit raises at the
// cell. All use the same book, power-scaled range, cadence and cost.
func (w *World) castBookAt(ci int, x, y int32, spellID uint32, obs *castObs) bool {
	caster := &w.entities[ci]
	casterID := caster.ID
	castFromX, castFromY := caster.X, caster.Y
	if !caster.Alive() || !bookCaster(*caster) || !knowsSpell(*caster, spellID) {
		return false
	}
	rule, ok := w.bookSpell(*caster, spellID)
	arm := spellArmOf(rule.arm())
	if !ok || (!rule.Area && !arm.pointTarget && !arm.controlSpirit) || !spellApplicable(rule) {
		return false
	}
	var level int32
	if rule.School < skillSlots {
		level = caster.Skill[rule.School]
	}
	power := spellPowerUnder(w.rules, rule, level, caster.Mind)
	if _, inside := cellIndexIn(w.bounds, x, y); !inside {
		return false
	}
	if !castPayRules[w.game.castPay].payAndCheck(w, ci, rule, w.bookAlreadyPaid(caster.ID, spellID), castRefusals{
		heal: noRefusal,
		apply: func() string {
			if arm.controlSpirit {
				return w.controlSpiritCellRefusal(ci, x, y)
			}
			return w.areaLandingRefusal(rule, uint16(power), x, y)
		},
	}) {
		return false
	}
	w.refreshAppliedBook(ci, spellID)
	if arm.teleport {
		if !w.presentedAtAdmission(rule) {
			obs.recordAt(w, ci, rule, x, y)
		}
		w.relocateActor(ci, x, y, obs)
	} else if arm.controlSpirit {
		corpse := w.controlSpiritCorpseAt(x, y)
		if corpse < 0 {
			return false
		}
		w.burst.raised = 0
		if consumed, _ := w.raiseControlSpirit(ci, corpse); !consumed {
			return false
		}
		w.finishControlSpiritCast(casterID, rule, castFromX, castFromY, obs)
		return true
	} else {
		if !w.landArea(rule, uint16(power), caster.ID, true, caster.X, caster.Y, x, y, obs) {
			return false
		}
		obs.recordAt(w, ci, rule, x, y)
	}
	w.markSpellEffect(ci, rule.ID)
	if w.entities[ci].Alive() {
		w.entities[ci].CastWait = uint16(w.castRecoveryTicks(ci, originEstimate, rule))
	}
	// THE CELL FORM PAYS THE SAME ONE CAST AWARD THE UNIT FORM DOES (DIV-238).
	// It used to pay for Teleport alone, which is the one row reaching this arm
	// without landing an area effect; every area row landed here and trained
	// through applyAreaCells or not at all.
	w.awardBookCast(ci, rule.ID)
	return true
}

// payloadPair is the base and spread a damage, heal or drain cast of ci rolls
// at power. Under the session's Bless rules a blessed caster's pair is four
// times as large in 8 bits, before any of the three arms reads it
// (R2-ENGINE-4264, R2-ENGINE-5610).
func (w *World) payloadPair(ci int, rule SpellRule, power int32) (base, spread int64) {
	base, spread = w.spellRow().damageUnder(w.rules, rule, power)
	if ci >= 0 && ci < len(w.entities) && w.sessionBlessRules() {
		if _, blessed := w.attachedMagnitude(w.entities[ci].ID, w.blessingSpell()); blessed {
			return (base * 4) & 0xff, (max(spread, 0) * 4) & 0xff
		}
	}
	return base, spread
}

func (w *World) applySpellDamage(ci, vi int, rule SpellRule, power int32) {
	target := &w.entities[vi]
	before := *target
	base, spread := w.payloadPair(ci, rule, power)
	if spread < 0 {
		spread = 0
	}
	amount := w.spellRow().damageAmount(w, ci, vi, base, spread, rule.School)
	target.loseHealth(amount)
	w.reportHealthLoss(before, vi)
	// A blow that fells its victim leaves the same residue any other one
	// does — clearFelled is the one rule for that, called here on its own
	// terms (step.go).
	w.clearFelled(vi)
}

// damageAmount rolls a direct-damage payload's amount under the row
// (MAGIC-301, R2-ENGINE-1830). Under physicalStep the physical step runs on
// the payload's empty pair first and takes its draws: the spread draw, the
// source's Bless and Curse rolls and the accuracy roll. None of them vetoes
// or changes the elemental part, and a zero pair answers 0. The pair draws
// base plus 0..spread inclusive; a school in 1..5 scales it by its signed
// protection word, unbounded, by (100-r)/100 with the 0.75 bias. A resisted
// result below 0 is 0, and so is an unresisted one under clampUnresisted.
func (s *spellRow) damageAmount(w *World, ci, vi int, base, spread int64, school uint8) int64 {
	if s.physicalStep {
		w.uniform(0)
		if ci >= 0 && ci < len(w.entities) {
			source := w.entities[ci].ID
			blessed := false
			if chance, ok := w.attachedMagnitude(source, w.blessingSpell()); ok {
				blessed = w.uniform(100) < chance
			}
			if _, ok := w.attachedMagnitude(source, w.cursingSpell()); ok && !blessed {
				w.uniform(100)
			}
		}
		w.uniform(hitRollSpan)
		if base == 0 && spread == 0 {
			return 0
		}
	}
	v := base + int64(w.uniform(int32(spread)))
	if school >= 1 && school <= 5 {
		return max(ResistedSpellDamage(v, int16(w.entities[vi].Protection[school-1])), 0)
	}
	if s.clampUnresisted {
		return max(v, 0)
	}
	return v
}

func (w *World) weaponSpellApply(ai, ti int, rule SpellRule, power int32, obs *castObs) bool {
	rule.itemCast = true
	arm := spellArmOf(rule.arm())
	if arm.prismatic || !spellApplicable(rule) {
		return false
	}
	if arm.controlSpirit {
		if ai < 0 || ai >= len(w.entities) || ti < 0 || ti >= len(w.entities) {
			return false
		}
		corpse := w.controlSpiritCorpseAt(w.entities[ti].X, w.entities[ti].Y)
		if corpse < 0 || w.corpseRaiseProfile().prefer && !bonesCorpse(w.entities[corpse]) {
			return false
		}
		if _, ok := w.raiseTemplate(w.entities[corpse]); !ok {
			return false
		}
		if _, ok := w.NextEntityID(); !ok {
			return false
		}
		casterID := w.entities[ai].ID
		consumed, raised := w.raiseControlSpirit(ai, ti)
		if consumed && raised != 0 {
			if ci := indexOfEntity(w.entities, casterID); ci >= 0 {
				w.markSpellEffect(ci, w.controlSpiritSpell())
			}
			if ri := indexOfEntity(w.entities, raised); ri >= 0 {
				w.markSpellEffect(ri, w.controlSpiritSpell())
			}
		}
		return consumed
	}
	if rule.Area {
		t := w.entities[ti]
		ax, ay := unitAimCell(&t)
		if w.areaLandingRefusal(rule, uint16(power), ax, ay) != "" {
			return false
		}
		a := w.entities[ai]
		// The area's direction is the sector from the caster's cell to the
		// struck cell, not the releaser's facing (MAGIC-571).
		return w.landAreaAimed(areaAim{Target: t.ID, Has: true}, rule, uint16(power), a.ID, true, a.X, a.Y, ax, ay, a.Facing, false, obs)
	}
	if w.pointEffectRefusal(ai, ti, rule, power) != "" {
		return false
	}
	return w.ordinaryEffect(ai, ti, rule, power)
}

func (w *World) releaseWeaponSpell(ai, ti int, rule SpellRule, obs *castObs) {
	a, t := &w.entities[ai], &w.entities[ti]
	casterID, targetID := a.ID, t.ID
	// 1. the victim must still accept this weapon's spell row.
	if !w.spellActsOn(*t, rule) {
		return
	}
	// 2. and must not be the caster itself.
	if t.ID == a.ID {
		return
	}
	// 3. neither reach nor sight is tested again: the attack admitted the cast
	// at weaponCastInRange, and a victim that has walked off since is still
	// hit, as a book cast's release is (R2-ENGINE-1138; first game MAGIC-403).
	// 4. and the row must actually land: weaponSpellApply's own refusals.
	if spellArmOf(rule.arm()).prismatic {
		victims := w.applyPrismaticItem(ai, ti, rule, a.WeaponSpellLevel, true)
		if len(victims) == 0 {
			return
		}
		w.markSpellEffect(ai, rule.ID)
		if rule.Delivery != 2 {
			w.markSpellEffect(ti, rule.ID)
		}
		obs.record(w, ai, ti, rule, true)
		obs.recordVictims(victims)
		return
	}
	if !w.weaponSpellApply(ai, ti, rule, a.WeaponSpellLevel, obs) {
		return
	}

	ai, ti = indexOfEntity(w.entities, casterID), indexOfEntity(w.entities, targetID)
	if ai >= 0 {
		w.markSpellEffect(ai, rule.ID)
	}
	if ti >= 0 && rule.Delivery != 2 && !spellArmOf(rule.arm()).controlSpirit {
		w.markSpellEffect(ti, rule.ID)
	}
	if ai >= 0 && ti >= 0 {
		obs.record(w, ai, ti, rule, true)
	}

	// There is deliberately no half-mana award here. Event producers inside the
	// apply have already paid any damage or pseudo-damage training they caused.
}

// weaponRiderApply is MAGIC-ITEM-007's rider arm (R3-B3): after a landed
// blow, a FIGHTER whose weapon carries a known row applies it at the struck
// target — the exact complement of releaseWeaponSpell's caster arm
// (MAGIC-AUTOCAST-020). It is called from resolveBlow's own tail
// (combat.go), once the blow's damage has already reduced the target's
// health, and it asks almost none of releaseWeaponSpell's own admission: the
// strike that reached it already proved reach and sight, and `L05098`
// requires only that the weapon carry a spell. The owner-directed -10 cutoff
// is enforced by resolveBlow before this function is reached (`DIV-442`),
// except that the Fire Ball rider is called past it (MAGIC-475).
//
// weaponSpellApply's own Area branch needs no second target check: Fire Ball is
// a blast and the caller has already retained or refused the target. A point row
// converges on ordinaryEffect's same -10 boundary.
func (w *World) weaponRiderApply(ai, ti int, positiveLivingHit bool, obs *castObs) {
	a := w.entities[ai]
	casterID, targetID := a.ID, w.entities[ti].ID
	rule, ok := weaponRiderSpellFor(w.spells, a)
	if !ok || !w.wornWeaponHoldsSpell(a) {
		return
	}
	if !positiveLivingHit && !areaRow(rule.arm()).onMiss {
		return
	}
	if !w.weaponSpellApply(ai, ti, rule, a.WeaponSpellLevel, obs) {
		return
	}
	ai, ti = indexOfEntity(w.entities, casterID), indexOfEntity(w.entities, targetID)
	if ai >= 0 {
		w.markSpellEffect(ai, rule.ID)
	}
	if ti >= 0 && rule.Delivery != 2 && !spellArmOf(rule.arm()).controlSpirit {
		w.markSpellEffect(ti, rule.ID)
	}
	if ai >= 0 && ti >= 0 {
		obs.record(w, ai, ti, rule, true)
	}
}

// applySpellHealing rolls a restorative cast of ci, below 0 for a cast with no
// caster (MAGIC-302, MAGIC-485, R2-ENGINE-2235), skipping before the draw when
// MaxHP <= 0 or HealthRegenPeriod == 0, and caps the gain at MaxHP - HP.
func (w *World) applySpellHealing(ci, vi int, rule SpellRule, power int32) {
	target := &w.entities[vi]
	if target.MaxHP <= 0 || int16(target.HealthRegenPeriod) == 0 {
		return
	}
	before := target.HP
	base, spread := w.payloadPair(ci, rule, power)
	if spread < 0 {
		spread = 0
	}
	amount := w.spellRow().healAmount(w, base, spread)
	if cap := int64(target.MaxHP) - int64(target.HP); amount > cap {
		amount = cap
	}
	target.setCurrentHealth(int32(int64(target.HP) + amount))
	w.restoreAfterHealthGain(vi, before)
}

// spellFXLife is how many ticks a spell effect mark stands. It is AUTHORED:
// MAGIC-PIC-027 fixes that a direct cast gives the caster a cast action
// rather than a map object, and says nothing about how long that action
// runs. Four ticks is a quarter of the sixteen-tick cycle the mission script
// runs on, which is long enough to read at the pace the game is played at
// and short enough that two casts in a row do not merge into one mark.
const spellFXLife = 4

// castPeriod is the FLOOR ON A BOOK CAST'S WIND-UP. The original applies a
// spell when the actor's charge counter reaches zero, then observes the
// actor's separate recovery counter (MAGIC-CASTTICK-030). Eight is also the
// owner's minimum visible swing, so a shorter or absent installed charge is
// widened to eight rather than making a one-tick projectile feed.
//
// It agrees with the decode rather than contradicting it. `MAGIC-CASTTICK-030`
// fixes the original's own wind-up `actor+0x134` at a default of 8 ticks, and
// `MAGIC-CASTANIM-029` measures the shortest expanded Attack timeline over the
// 34 shipped classes at 8 frames. The floor and both of those are one number.
//
// A WEAPON-BORNE RELEASE IS NOT HELD TO IT. Its cadence is the attack cycle's
// own wind-up, which always has a swing behind it by construction, and refusing
// a release would leave exactly the swing-without-a-projectile his rule forbids.
const castPeriod = 8

type bookPhase uint8

const (
	bookPending bookPhase = iota
	bookCharging
	bookRelaxing
	bookBoundaryOne
	bookBoundaryTwo
	// bookApproach is a cast order that is out of range: the caster walks
	// into range and the order stays armed until it is in range or another
	// order replaces it.
	bookApproach
)

// bookCast is one spellbook lifecycle. A retained player or group order re-enters
// after the two boundaries; an unbidden autocast is one-shot and returns target
// selection to its producer after recovery. Pending records survive insufficient
// mana only for retained orders.
type bookCast struct {
	Caster    EntityID
	Target    EntityID
	Spell     uint16
	X, Y      int32
	Remaining uint8
	Phase     bookPhase
	Progress  uint8
	Complete  bool
	AtCell    bool
	Retained  bool
	Paid      bool
	// Flight is the actor's cast in flight once a draw has rewritten the
	// order under it (HoldsFlight); the fields above are the order's.
	Flight      ActorCast
	HoldsFlight bool
}

func castWindupTicks(e Entity) uint8 {
	n := e.AttackCharge
	if n < castPeriod {
		n = castPeriod
	}
	if n > 255 {
		n = 255
	}
	return uint8(n)
}

// castOrigin names what a cast spends, which decides what its recovery adds.
type castOrigin uint8

const (
	// originBook is a cast from the caster's own book: the only source whose
	// recovery adds the spell's Complication (MAGIC-CADENCE-126,
	// R2-ENGINE-1261).
	originBook castOrigin = iota
	// originStaff is a cast released by a worn weapon's spell.
	originStaff
	// originScroll is a cast from a scroll item; the item pointer it holds at
	// recovery keeps the Complication out (HERO-196, MAGIC-317).
	originScroll
	// originBlow is a physical blow; it shares the staff cast's count.
	originBlow
	// originEstimate is the fixed part of the count with no draw, for the
	// activity estimate.
	originEstimate
)

// castRecoveryTicks is the one builder of the recovery count after a cast: the
// relax, a 0..3 draw and the equipped-Humanoid penalty, plus the spell's
// Complication on a book cast. A cast's count is a byte in both games; the
// second game keeps its low byte (R2-ENGINE-1261), and a low byte of 0 counts
// wrappedRecovery steps (R2-ENGINE-3040, R2-ENGINE-3273); the first clamps a
// book or scroll count at 255 and leaves a staff or blow count whole.
func (w *World) castRecoveryTicks(ci int, src castOrigin, rule SpellRule) int64 {
	e := w.entities[ci]
	if src == originEstimate {
		return min(relaxTicks(e), 255)
	}
	n := relaxTicks(e) + int64(w.uniform(relaxJitter)) + w.humanoidPenalty(ci)
	if src == originBook {
		n += int64(rule.Complication)
	}
	return castRecoveryRules[w.game.castRecovery](n, src)
}

type castRecoveryRule uint8

const (
	castRecoveryClamped castRecoveryRule = iota
	castRecoveryLowByte
)

var castRecoveryRules = [...]func(n int64, src castOrigin) int64{
	castRecoveryClamped: clampCastRecovery,
	castRecoveryLowByte: lowByteCastRecovery,
}

func clampCastRecovery(n int64, src castOrigin) int64 {
	if (src == originBook || src == originScroll) && n > 255 {
		return 255
	}
	return n
}

func lowByteCastRecovery(n int64, _ castOrigin) int64 {
	return int64(lowByteRecoverySteps(uint8(n)))
}

// wrappedRecovery is the steps a stored recovery byte of 0 lasts where the
// arm decrements before its zero test.
const wrappedRecovery = 256

func lowByteRecoverySteps(b uint8) uint16 {
	if b == 0 {
		return wrappedRecovery
	}
	return uint16(b)
}

// castRecoveryBytes reads a recovery byte as the steps it lasts, by the
// game's rule: the first game's 0 is no wait.
var castRecoveryBytes = [...]func(uint8) uint16{
	castRecoveryClamped: func(b uint8) uint16 { return uint16(b) },
	castRecoveryLowByte: lowByteRecoverySteps,
}

// RecoverySteps is how many steps a saved recovery byte +0x6c in phase 7
// lasts in this World's game.
func (w *World) RecoverySteps(b uint8) uint16 {
	return castRecoveryBytes[w.game.castRecovery](b)
}

// relaxSteps is the steps a relaxing record still owes: its byte, where 0
// is wrappedRecovery.
func (c bookCast) relaxSteps() uint16 {
	if c.Remaining == 0 {
		return wrappedRecovery
	}
	return uint16(c.Remaining)
}

func (w *World) bookCastIndex(caster EntityID) (int, bool) {
	i := sort.Search(len(w.bookCasts), func(i int) bool { return w.bookCasts[i].Caster >= caster })
	return i, i < len(w.bookCasts) && w.bookCasts[i].Caster == caster
}

// castReachTest names who asks the unit-target cast gate.
type castReachTest uint8

const (
	// reachOrder: a book order's admission and release.
	reachOrder castReachTest = iota
	// reachChoice: the automatic cast's candidate test and a scroll cast.
	reachChoice
)

// unitAimCell is the cell a cast at unit t aims at: the cell of its body's
// centre less one sub-unit, half the side less one cells in from the anchor
// (MAGIC-449 for the first game, R2-ENGINE-1138 for the second). A body of one
// cell aims at its own cell. The original's point also carries a fine part
// that the engine does not hold (DIV-5042).
func unitAimCell(t *Entity) (int32, int32) {
	off := (footprintSide(t.TokenSize) - 1) >> 1
	return t.X + off, t.Y + off
}

// withinCastReach is the unit-target cast gate. The caster itself is always
// in reach and any other target is within the cast's reach when the
// footprint-gap distance of the two bodies does not exceed it (MAGIC-REACH-179;
// R2-ENGINE-1143 for the second game's order). The second game's candidate
// test keeps the whole-cell maximum axis between the two anchor cells
// (R2-ENGINE-348). A cast at a cell measures the whole-cell maximum axis in
// both games (MAGIC-REACH-180).
func (w *World) withinCastReach(caster, target *Entity, reach int64, test castReachTest) bool {
	a := castReachEnd{id: caster.ID, x: caster.X, y: caster.Y, size: caster.TokenSize}
	b := castReachEnd{id: target.ID, x: target.X, y: target.Y, size: target.TokenSize}
	if test != reachChoice {
		return withinFootprintCastReach(a, b, reach)
	}
	return castReachRules[w.game.castReach](a, b, reach)
}

type castReachRule uint8

const (
	castReachFootprint castReachRule = iota
	castReachCell
)

type castReachEnd struct {
	id   EntityID
	x, y int32
	size uint8
}

var castReachRules = [...]func(a, b castReachEnd, reach int64) bool{
	castReachFootprint: withinFootprintCastReach,
	castReachCell:      withinCellCastReach,
}

func withinFootprintCastReach(a, b castReachEnd, reach int64) bool {
	return a.id == b.id || int64(edgeDistanceCells(a.x, a.y, a.size, b.x, b.y, b.size)) <= reach
}

type castPayRule uint8

const (
	castPayAfterRefusal castPayRule = iota
	castPayBeforeRefusal
)

type castPayPolicy struct {
	admitRefusal func(applyRefusal func() string) string
	payAndCheck  func(w *World, ci int, rule SpellRule, alreadyPaid bool, refusals castRefusals) bool
	dropsTarget  func(target Entity, rule SpellRule) bool
}

// castPayRules orders application refusals against the mana debit
// (R2-ENGINE-544, R2-ENGINE-026, R2-ENGINE-791, R2-ENGINE-018).
var castPayRules = [...]castPayPolicy{
	castPayAfterRefusal: {
		admitRefusal: func(f func() string) string { return f() },
		payAndCheck:  castPayAfterApplyRefusal,
		dropsTarget:  func(target Entity, rule SpellRule) bool { return !spellTargetable(target, rule) },
	},
	castPayBeforeRefusal: {
		admitRefusal: func(func() string) string { return "" },
		payAndCheck:  castPayBeforeApplyRefusal,
		dropsTarget:  func(target Entity, rule SpellRule) bool { return !rule.Restorative && !spellTargetable(target, rule) },
	},
}

// castRefusals are the two application refusals of a cast: heal is the
// restorative arm's own (a target at -10 or below, or with no health system),
// apply is every other one. A pay-order row says which of them stands before
// the mana debit.
type castRefusals struct{ heal, apply func() string }

func noRefusal() string { return "" }

// castUnitHealRefusal is the restorative arm's refusal of its target
// (MAGIC-TARGET-017, MAGIC-485, R2-ENGINE-026, R2-ENGINE-2235).
func castUnitHealRefusal(target Entity, rule SpellRule) string {
	if rule.Restorative {
		if !spellTargetable(target, rule) {
			return "target state refuses spell"
		}
		if target.MaxHP <= 0 {
			return "heal target has no health system"
		}
	}
	return ""
}

func (w *World) castUnitApplyRefusal(ci, vi int, rule SpellRule, power, aimX, aimY int32) string {
	if r := w.pointEffectRefusal(ci, vi, rule, power); r != "" {
		return r
	}
	return w.areaLandingRefusal(rule, uint16(power), aimX, aimY)
}

func castPayAfterApplyRefusal(w *World, ci int, rule SpellRule, alreadyPaid bool, refusals castRefusals) bool {
	if refusals.apply() != "" {
		return false
	}
	caster := &w.entities[ci]
	if w.orderState(caster).recoveryWaiting() || !alreadyPaid && !bookAffords(*caster, rule) {
		return false
	}
	if !alreadyPaid {
		debitBook(caster, rule)
	}
	return refusals.heal() == ""
}

func castPayBeforeApplyRefusal(w *World, ci int, rule SpellRule, alreadyPaid bool, refusals castRefusals) bool {
	caster := &w.entities[ci]
	if w.orderState(caster).recoveryWaiting() || !alreadyPaid && !bookAffords(*caster, rule) {
		return false
	}
	if !alreadyPaid {
		debitBook(caster, rule)
	}
	return refusals.heal() == "" && refusals.apply() == ""
}

func withinCellCastReach(a, b castReachEnd, reach int64) bool {
	return (cell{x: a.x, y: a.y}).chebyshevTo(cell{x: b.x, y: b.y}) <= reach
}

// chargeBookCast pays the book cast of actor ci, unless its castPayTime waits
// for the caster's turn, and starts its action.
func (w *World) chargeBookCast(ci int, rule SpellRule) {
	w.admitBookPayment(ci, rule)
	w.presentCastStart(w.entities[ci].ID)
}

// admitFacingPayment pays the cast of record c, whose flight is f, at its
// admission and reports whether it stands: paid, or a row that pays at its
// release.
func (w *World) admitFacingPayment(ci int, c *bookCast, f ActorCast) bool {
	rule, _ := w.bookSpell(w.entities[ci], uint32(f.Spell))
	w.admitBookPayment(ci, rule)
	return rule.Delivery == 0 || c.Paid
}

// refuseCastMana is record i's mana refusal: a one-shot cast ends and a
// retained order waits pending for the cost (MAGIC-340). It reports whether
// the record was removed.
func (w *World) refuseCastMana(i int) bool {
	c := &w.bookCasts[i]
	if !c.Retained {
		w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
		return true
	}
	c.Phase, c.Progress, c.Complete = bookPending, 0, false
	return false
}

// presentAdmittedCasts presents each cast that this tick held and whose
// countdown starts on the next one. The original admits a cast only once its
// caster's facing equals the heading (MOVE-107, MAGIC-340), and the countdown
// runs from that admission (MAGIC-TELEPORT-370), so the release falls charge
// ticks after the presentation in every direction.
func (w *World) presentAdmittedCasts() {
	if w.castObservation == nil {
		return
	}
	for _, id := range w.castObservation.held {
		w.presentCastStart(id)
	}
}

// presentCastStart reports actor id's cast if this tick admitted it.
func (w *World) presentCastStart(id EntityID) {
	start, elapsed, ok := w.CastWindUp(id)
	if !ok || elapsed != 0 || w.castObservation == nil {
		return
	}
	w.castObservation.recordCastStart(start)
	ci := indexOfEntity(w.entities, id)
	if s := w.orderStateAt(ci); s.charging() {
		c := w.bookCasts[s.bookAt]
		if rule, known := w.bookSpell(w.entities[ci], uint32(start.Spell)); known {
			w.presentBookCast(ci, c, rule)
		}
	}
}

// paidAtAdmission reports a record whose payment was its admission.
func (w *World) paidAtAdmission(c bookCast) bool {
	return w.game.castPayTime == payAtAdmission && c.Paid
}

// stepHoldsCast reports a loaded step the wind-up waits for. A Stone Curse
// holds an admitted cast and does not undo its admission.
func (w *World) stepHoldsCast(ci int) bool {
	a := w.admission(ci)
	a.hold = false
	return a.waits(executeCast)
}

// holdWaitingStart keeps a cast that a step or a curse holds, unless its
// start was reported already.
func (w *World) holdWaitingStart(obs *castObs, id EntityID) {
	if _, _, admitted := w.CastWindUp(id); !admitted {
		obs.holdStart(id)
	}
}

// bookAdmitted reports a charging record whose cost is met: paid, a row that
// pays at its release, or one the next tick's wind-up start can pay.
func (w *World) bookAdmitted(ci int, c bookCast, rule SpellRule) bool {
	return w.game.castPayTime == payAtOrder || rule.Delivery == 0 || c.Paid ||
		w.game.castPayTime == payAtWindUp && bookAffords(w.entities[ci], rule)
}

// castHeldNextTick reports whether charging record c waits past the next turn
// step: off heading, motion-held, or turning past the next step (MOVE-107).
func (w *World) castHeldNextTick(ci int, c bookCast) bool {
	e := w.entities[ci]
	f := c.flight()
	if !f.AtCell && f.Target == c.Caster {
		return false
	}
	if w.game.castPayTime == payAtAdmission && (e.RotationSpeed > 0 && !w.castFacesAim(ci, f) || w.motionActive(e.ID)) {
		return true
	}
	return w.turnHeldNextTick(ci)
}

// turnHeldNextTick reports a turn that lasts past the next turn step.
func (w *World) turnHeldNextTick(ci int) bool {
	e := w.entities[ci]
	if !e.Turning() {
		return false
	}
	advances := e.Alive() && !e.OffMap && !w.stoneCursed(ci) && !w.motionActive(e.ID)
	return !(advances && e.Facing == e.DesiredFacing)
}

// presentBookCast reports record c of actor ci at its admission when its row
// is presented there (MAGIC-TELEPORT-371): the caster's cell and the
// destination, which for a unit target is that unit's cell now.
func (w *World) presentBookCast(ci int, c bookCast, rule SpellRule) {
	if !w.presentedAtAdmission(rule) {
		return
	}
	f := c.flight()
	x, y := f.X, f.Y
	if !f.AtCell {
		ti := indexOfEntity(w.entities, f.Target)
		if ti < 0 {
			return
		}
		x, y = w.entities[ti].X, w.entities[ti].Y
	}
	w.castObservation.recordAdmission(w, ci, f.Target, f.AtCell, rule, x, y)
}

// presentedAtAdmission reports a row whose records are built at admission
// rather than at the release: Teleport, in the first game (MAGIC-TELEPORT-371)
// and in the second, whose cast routine pays and sends it before the wind-up
// (R2-ENGINE-705).
func (w *World) presentedAtAdmission(rule SpellRule) bool {
	return spellArmOf(rule.arm()).teleport
}

func (w *World) queueBookCast(c bookCast) bool {
	i, exists := w.bookCastIndex(c.Caster)
	if exists {
		return false
	}
	w.bookCasts = append(w.bookCasts, bookCast{})
	copy(w.bookCasts[i+1:], w.bookCasts[i:])
	w.bookCasts[i] = c
	w.noteCommandOrder(c.Caster)
	w.notePreparedCast(c)
	return true
}

// beginBookSpell performs every refusal that can be known at admission without
// rolling or mutating the world, then records the wind-up. Installed rules
// pay at admission; pre-form95 native rules retain payment at release.
func (w *World) beginBookSpell(ci int, victim EntityID, spellID uint32) bool {
	return w.beginBookSpellMode(ci, victim, spellID, true)
}

func (w *World) beginBookSpellOnce(ci int, victim EntityID, spellID uint32) bool {
	return w.beginBookSpellMode(ci, victim, spellID, false)
}

func (w *World) beginBookSpellMode(ci int, victim EntityID, spellID uint32, retained bool) bool {
	caster := w.entities[ci]
	if w.castBeginRefusal(ci, spellID, castAim{target: victim}, retained) != "" {
		return false
	}
	rule, _ := w.bookSpell(caster, spellID)
	target := w.entities[indexOfEntity(w.entities, victim)]
	c := bookCast{Caster: caster.ID, Target: victim, Spell: uint16(spellID), X: target.X, Y: target.Y,
		Retained: retained}
	if bookAffords(caster, rule) {
		c.Phase, c.Remaining = bookCharging, castWindupTicks(caster)
	}
	if !w.queueBookCast(c) {
		return false
	}
	w.entities[ci].AdmittedBookSpell = uint16(spellID)
	// Facing is part of admission: a refusal above writes nothing, and target
	// movement during wind-up cannot restart or retarget this action.
	w.turnToCastAim(ci, victim, false, 0, 0)
	if c.Phase == bookCharging {
		w.chargeBookCast(ci, rule)
	}
	return true
}

// RestoreOneShotPlayerCasts normalizes retained manual orders written before
// explicit commands became one-shot. A player cast still charging may release
// once. A completed or refused retained order is removed; an unfinished
// recovery becomes the ordinary one-shot CastWait. Non-player retained AI
// orders and already-one-shot records are unchanged.
func (w *World) RestoreOneShotPlayerCasts() int {
	if w == nil {
		return 0
	}
	out := w.bookCasts[:0]
	repaired := 0
	for _, cast := range w.bookCasts {
		ci := indexOfEntity(w.entities, cast.Caster)
		if !cast.Retained || ci < 0 || !w.HumanOwner(w.entities[ci].Owner) ||
			w.computerControlledUnit(w.entities[ci]) || w.entities[ci].hasCreatureSpells() ||
			cast.Phase == bookApproach && w.approachHeld(ci, cast) {
			out = append(out, cast)
			continue
		}
		repaired++
		if cast.Phase == bookCharging {
			cast.Retained = false
			out = append(out, cast)
			continue
		}
		if cast.Phase == bookRelaxing && w.entities[ci].CastWait < cast.relaxSteps() {
			w.entities[ci].CastWait = cast.relaxSteps()
		}
	}
	w.bookCasts = out
	return repaired
}

// BookSpellRefusal is the read-only admission explanation for one explicit
// player cast. No roll, queue or field is changed.
func (w *World) BookSpellRefusal(casterID, victim EntityID, spellID uint32) string {
	ci := indexOfEntity(w.entities, casterID)
	if ci < 0 {
		return "caster absent"
	}
	if w.entities[ci].OffMap {
		return "caster off map"
	}
	return w.castRefusal(castRequest{issuer: castManual, caster: ci, spell: spellID, aim: castAim{target: victim}}, false)
}

// BookSpellCellRefusal is BookSpellRefusal for the CELL form: why a cast of
// spellID at (x, y) would be refused, or "" when beginBookSpellAt will accept
// it. No roll, queue or field is changed.
//
// IT IS A SECOND ENTRY POINT AND NOT A WIDENED FIRST ONE, because the two forms
// take different arguments and answer about different admissions: the unit form
// asks about a victim, the cell form about a cell with no victim at all. A
// single signature would have to accept a meaningless victim for half its
// callers.
func (w *World) BookSpellCellRefusal(casterID EntityID, x, y int32, spellID uint32) string {
	ci := indexOfEntity(w.entities, casterID)
	if ci < 0 {
		return "caster absent"
	}
	if w.entities[ci].OffMap {
		return "caster off map"
	}
	return w.castRefusal(castRequest{issuer: castManual, caster: ci, spell: spellID,
		aim: castAim{x: x, y: y, atCell: true}}, false)
}

// bookSpellCellAdmissionRange is the cell form of the book admission, asked
// through castAdmission: beginBookSpellAt asks the same verdict the read-only
// instrument reports, so the two cannot disagree about one cast. Both read
// areaLandingRefusal for the landing's own half. The range test is optionally
// skipped, for the caller that asks whether a cast is refused for range alone.
func (w *World) bookSpellCellAdmissionRange(ci int, x, y int32, spellID uint32, allowInsufficient bool, gate castGate, skipRange bool) string {
	caster := w.entities[ci]
	if !caster.Alive() {
		return "caster not alive"
	}
	if !bookCaster(caster) {
		return "caster has no mana pool"
	}
	if !knowsSpell(caster, spellID) {
		return "spell not known"
	}
	rule, ok := w.bookSpell(caster, spellID)
	if !ok {
		return "spell row absent"
	}
	arm := spellArmOf(rule.arm())
	if !rule.Area && !arm.pointTarget && !arm.controlSpirit {
		return "spell does not target a cell"
	}
	if !spellApplicable(rule) {
		return "spell has no applicable arm"
	}
	if _, inside := cellIndexIn(w.bounds, x, y); !inside {
		return "cell outside the map"
	}
	var level int32
	if rule.School < skillSlots {
		level = caster.Skill[rule.School]
	}
	power := spellPowerUnder(w.rules, rule, level, caster.Mind)
	if !skipRange && (cell{x: caster.X, y: caster.Y}).chebyshevTo(cell{x: x, y: y}) > spellRangeOf(w.rules, rule, power, rangeCast) {
		return refusalCellOutOfRange
	}
	if r := castPayRules[w.game.castPay].admitRefusal(func() string {
		if arm.controlSpirit {
			return w.controlSpiritCellRefusal(ci, x, y)
		}
		return w.areaLandingRefusal(rule, uint16(power), x, y)
	}); r != "" {
		return r
	}
	if w.stoneCursed(ci) || w.castActionBusy(ci, gate) {
		return refusalCasterBusy
	}
	if !allowInsufficient && !bookAffords(caster, rule) {
		return refusalNoMana
	}
	return ""
}

// bookSpellAdmissionRange is the unit form of the book admission, asked
// through castAdmission, with the sight and range tests optionally skipped,
// for the caller that asks whether a walk would admit it, and the sight test
// alone skipped when askSight is false.
func (w *World) bookSpellAdmissionRange(ci int, victim EntityID, spellID uint32, allowInsufficient bool, gate castGate, skipRange, askSight bool) string {
	caster := w.entities[ci]
	if !caster.Alive() {
		return "caster not alive"
	}
	if !bookCaster(caster) {
		return "caster has no mana pool"
	}
	if !knowsSpell(caster, spellID) {
		return "spell not known"
	}
	rule, ok := w.bookSpell(caster, spellID)
	if !ok {
		return "spell row absent"
	}
	if !spellApplicable(rule) {
		return "spell has no applicable arm"
	}
	if !castsAtActor(rule) {
		return "spell does not target a unit"
	}
	vi := indexOfEntity(w.entities, victim)
	if vi < 0 {
		return "target absent"
	}
	target := w.entities[vi]
	if !rule.Restorative && !w.spellOrderable(target, rule) {
		return "target state refuses spell"
	}
	if victim == caster.ID && rule.Damaging && !rule.SelfCast {
		return "damaging self target"
	}
	var level int32
	if rule.School < skillSlots {
		level = caster.Skill[rule.School]
	}
	power := spellPowerUnder(w.rules, rule, level, caster.Mind)
	inReach := w.withinCastReach(&caster, &target, spellRangeOf(w.rules, rule, power, rangeCast), reachOrder)
	// A target the computer mage's Group sees is refused for range alone, so
	// out of range the mage walks into range with the cast armed (AI-760).
	if !skipRange && askSight && castSightBodies[w.game.castSight].unseen(w, ci, vi) {
		return refusalTargetNotVisible
	}
	if !skipRange && !inReach {
		return refusalTargetOutOfRange
	}
	aimX, aimY := unitAimCell(&target)
	if r := castPayRules[w.game.castPay].admitRefusal(func() string {
		return w.castUnitApplyRefusal(ci, vi, rule, power, aimX, aimY)
	}); r != "" {
		return r
	}
	if w.stoneCursed(ci) || w.castActionBusy(ci, gate) {
		return refusalCasterBusy
	}
	if !allowInsufficient && !bookAffords(caster, rule) {
		return refusalNoMana
	}
	return ""
}

// castSightRule selects whether a book cast at a unit asks sight.
type castSightRule uint8

const (
	castSightAsked castSightRule = iota
	castSightUnasked
)

// castSightBody holds how a castSightRule judges a target unseen and whether a
// computer mage's Group sees it.
type castSightBody struct {
	unseen    func(w *World, ci, vi int) bool
	groupSees func(w *World, ci, vi int) bool
}

// castSightBodies holds the body each castSightRule runs.
var castSightBodies = [...]castSightBody{
	castSightAsked: {
		unseen: func(w *World, ci, vi int) bool {
			return !w.castSeesEntity(ci, vi) && !w.groupSeesTarget(ci, vi)
		},
		groupSees: (*World).groupSeesTarget,
	},
	castSightUnasked: {
		unseen:    func(*World, int, int) bool { return false },
		groupSees: func(*World, int, int) bool { return false },
	},
}

func (w *World) computerMageGroupSees(ci, vi int) bool {
	return castSightBodies[w.game.castSight].groupSees(w, ci, vi)
}

func (w *World) groupSeesTarget(ci, vi int) bool {
	caster, target := w.entities[ci], w.entities[vi]
	if !w.computerControlledUnit(caster) || !isMage(caster) {
		return false
	}
	members := w.groupLivingMembers(caster.Owner, effectiveGroup(&caster))
	return w.sightShows(w.membersSight(members, false), cellOf(&target)) && w.perceives(perception{purpose: perceiveGroup, members: members, target: vi})
}

func (w *World) beginBookSpellAt(ci int, x, y int32, spellID uint32) bool {
	return w.beginBookSpellAtMode(ci, x, y, spellID, false)
}

func (w *World) beginBookSpellAtMode(ci int, x, y int32, spellID uint32, retained bool) bool {
	// The refusals are the cell admission's, asked once and stated there
	// rather than here, on beginBookSpell's own shape for the unit form. That
	// is what makes the read-only instrument report what this function will do:
	// a cast the instrument calls admissible and this one drops, or the other
	// way round, is the disagreement the two exist to prevent.
	if w.castBeginRefusal(ci, spellID, castAim{x: x, y: y, atCell: true}, retained) != "" {
		return false
	}
	caster := w.entities[ci]
	rule, _ := w.bookSpell(caster, spellID)
	c := bookCast{Caster: caster.ID, Spell: uint16(spellID), X: x, Y: y, AtCell: true, Retained: retained}
	if bookAffords(caster, rule) {
		c.Phase, c.Remaining = bookCharging, castWindupTicks(caster)
	}
	if !w.queueBookCast(c) {
		return false
	}
	w.entities[ci].AdmittedBookSpell = uint16(spellID)
	w.turnToCastAim(ci, 0, true, x, y)
	if c.Phase == bookCharging {
		w.chargeBookCast(ci, rule)
	}
	return true
}

// stepBookCasts advances each admitted cast once. The returned set names casts
// that released this tick so the later autocast sweep does not consume one
// recovery tick immediately or begin another cast when recovery is zero.
func (w *World) stepBookCasts(obs *castObs, interrupted map[EntityID]bool) map[EntityID]bool {
	var released map[EntityID]bool
	for i := 0; i < len(w.bookCasts); {
		c := &w.bookCasts[i]
		if interrupted[c.Caster] {
			i++
			continue
		}
		ci := indexOfEntity(w.entities, c.Caster)
		if ci < 0 || !w.entities[ci].Alive() {
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			continue
		}
		if w.admission(ci).waits(executeCast) {
			if c.Phase == bookCharging {
				w.holdWaitingStart(obs, c.Caster)
			}
			i++
			continue
		}
		switch c.Phase {
		case bookBoundaryOne:
			c.Phase = bookBoundaryTwo
			i++
			continue
		case bookBoundaryTwo:
			c.Phase = bookPending
			fallthrough
		case bookPending:
			if c.Complete && c.Progress == 3 {
				c.Progress = 0
				i++
				continue
			}
			refusal := w.retainedBookRefusal(ci, *c)
			if isManaRefusal(refusal) {
				if !c.Retained {
					w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
					continue
				}
				if c.Complete {
					c.Progress++
				}
				i++
				continue
			}
			if w.rearmCastApproach(ci, c, refusal) {
				i++
				continue
			}
			if refusal != "" {
				w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
				continue
			}
			if w.crossingDefersCast(ci) {
				// A repeat does not cut a step: it begins at the cell centre
				// (MAGIC-429).
				i++
				continue
			}
			c.Phase, c.Remaining, c.Progress, c.Complete = bookCharging,
				castWindupTicks(w.entities[ci]), 0, false
			c.installFlight()
			rule, _ := w.bookSpell(w.entities[ci], uint32(c.Spell))
			// A retained order re-entering faces its aim again, as each
			// install passes the facing gate.
			w.turnToCastAim(ci, c.Target, c.AtCell, c.X, c.Y)
			w.chargeBookCast(ci, rule)
			i++
			continue
		case bookRelaxing:
			// The byte decrements before its zero test, so a relaxing byte of
			// 0 lasts wrappedRecovery steps (R2-ENGINE-3040).
			c.Remaining--
			if c.Remaining == 0 {
				c.Phase = bookBoundaryOne
			}
			i++
			continue
		case bookApproach:
			refusal := w.approachRefusal(ci, *c)
			held := w.approachHeld(ci, *c)
			switch {
			case w.approachTargetGone(*c):
				w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
				if held && !w.castApproachPursues(w.entities[ci]) {
					w.standCaster(ci)
				}
				continue
			case refusal == "":
				// A caster still crossing into a cell starts at its centre
				// (AI-350, MAGIC-239, R2-ENGINE-546).
				if !w.crossingDefersCast(ci) {
					w.startApproachedCast(ci, c)
				}
			case isManaRefusal(refusal) && held && c.Retained && w.castApproachPursues(w.entities[ci]):
				// In reach without the mana, a retained order waits for it as
				// the admission retries (MAGIC-340, AI-554).
				w.standForCreatureCast(ci)
				c.Phase, c.Progress, c.Complete = bookPending, 0, false
			case held && c.Retained && w.castStrikeWaits(retainedRequest(ci, *c), refusal):
				// The order waits for the loaded strike to end.
			case !held || !w.approachWalksOn(ci, refusal):
				w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
				if held && !w.castApproachPursues(w.entities[ci]) {
					w.standCaster(ci)
				}
				continue
			default:
				w.walkApproach(ci, c)
			}
			i++
			continue
		case bookCharging:
		default:
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			continue
		}
		// The wind-up runs on the actor's own operands (AI-1093).
		f := c.flight()
		aimed := f.AtCell || f.Target != c.Caster
		held := aimed && w.entities[ci].Turning()
		if aimed && w.game.castPayTime == payAtAdmission && !c.Paid && c.Remaining == castWindupTicks(w.entities[ci]) {
			if w.faceCastAim(ci, f) {
				held = true
			}
		}
		if held {
			// The admission pays on the tick the turn ends the hold
			// (castPayTime).
			started := w.paidAtAdmission(*c)
			if w.game.castPayTime == payAtAdmission && !c.Paid && !w.castHeldNextTick(ci, *c) &&
				!w.admitFacingPayment(ci, c, f) && w.refuseCastMana(i) {
				continue
			}
			if !started {
				obs.holdStart(c.Caster)
			}
			i++
			continue
		}
		unpaid := w.game.castPayTime != payAtOrder && !c.Paid && c.Remaining == castWindupTicks(w.entities[ci])
		if unpaid && !w.admitFacingPayment(ci, c, f) {
			if w.game.castPayTime == payAtAdmission && !w.castHeldNextTick(ci, *c) && w.refuseCastMana(i) {
				continue
			}
			obs.holdStart(c.Caster)
			i++
			continue
		}
		if unpaid && w.paidAtAdmission(*c) {
			// A step held the cast until now, so this step admits it.
			w.presentCastStart(c.Caster)
		}
		if c.Remaining > 0 {
			c.Remaining--
		}
		if c.Remaining > 0 {
			i++
			continue
		}
		state := *c
		refusal := w.releaseBookRefusal(ci, state)
		f = state.flight()
		if isManaRefusal(refusal) {
			if w.refuseCastMana(i) {
				continue
			}
			i++
			continue
		}
		if w.rearmCastApproach(ci, c, refusal) {
			i++
			continue
		}
		if refusal != "" {
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			continue
		}
		applied := false
		if f.AtCell {
			applied = w.castBookAt(ci, f.X, f.Y, uint32(f.Spell), obs)
		} else {
			applied = w.castSpell(ci, f.Target, uint32(f.Spell), obs)
		}
		if !applied {
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			continue
		}
		castIndex, castExists := w.bookCastIndex(state.Caster)
		ci = indexOfEntity(w.entities, state.Caster)
		if ci < 0 {
			i = castIndex
			continue
		}
		rule, _ := w.findSpell(uint32(f.Spell))
		recovery := uint16(w.castRecoveryTicks(ci, originBook, rule))
		// Application can fell any set of book casters in an area. clearFelled
		// removes their records at the damage site, so the releasing record can
		// move to another index or be removed. Rebind it by caster id before any
		// later mutation. The recovery draw above remains part of every applied
		// book action.
		if !w.entities[ci].Alive() {
			w.clearFelled(ci)
			i, _ = w.bookCastIndex(state.Caster)
			continue
		}
		if !castExists {
			i = castIndex
			continue
		}
		if !state.Retained || w.entities[ci].HasTarget {
			w.entities[ci].CastWait = recovery
			w.bookCasts = append(w.bookCasts[:castIndex], w.bookCasts[castIndex+1:]...)
			if released == nil {
				released = make(map[EntityID]bool)
			}
			released[state.Caster] = true
			i = castIndex
			continue
		}
		w.entities[ci].CastWait = 0
		c = &w.bookCasts[castIndex]
		c.Paid = false
		// The record holds the byte; a relaxing byte of 0 is wrappedRecovery.
		c.Remaining, c.Progress, c.Complete = uint8(recovery), 0, true
		if recovery == 0 {
			c.Phase = bookBoundaryOne
		} else {
			c.Phase = bookRelaxing
		}
		if released == nil {
			released = make(map[EntityID]bool)
		}
		released[state.Caster] = true
		i = castIndex + 1
	}
	return released
}

// releaseBookRefusal is what the end of a wind-up asks before application.
// A release repeats no mana, reach, facing or sight gate (MAGIC-403,
// MAGIC-406), so it keeps only the target's state and the application's own
// checks (MAGIC-404): a cast whose range test passed when it was decided
// lands on a target that has since left the range, and a creature arms no
// approach at release. This holds for both games.
func (w *World) releaseBookRefusal(ci int, c bookCast) string {
	return w.castRefusal(c.flightRequest(ci), true)
}

func (w *World) retainedBookRefusal(ci int, c bookCast) string {
	return w.castRefusal(retainedRequest(ci, c), false)
}

// approachRefusal is the admission an armed approach asks on each step. A
// walking caster, a player's book order, asks the spell's range and no sight,
// so it stops where the range first covers the target: the original's gate
// tests facing and edge distance against the order's spell range and its
// admission tests no sight (MAGIC-340, MAGIC-348, MAGIC-REACH-178).
func (w *World) approachRefusal(ci int, c bookCast) string {
	r := retainedRequest(ci, c)
	r.sightUnasked = !w.castApproachPursues(w.entities[ci])
	return w.castRefusal(r, false)
}

// markSpellEffect puts the spell effect mark on one entity: the full life,
// and the row's own id so the front end can resolve what drew it. A second
// cast on an entity already marked REPLACES the mark rather than extending
// it, so the mark always names the most recent spell to touch it.
//
// THE ID IS NARROWED TO A BYTE. The id space is 1..28 (MAGIC-SPELL-001), and a
// table row whose id does not fit a byte marks with 0 — "no spell" — rather
// than with some other row's number, which is what a truncation would have
// done.
func (w *World) markSpellEffect(i int, id uint16) {
	e := &w.entities[i]
	e.SpellFX = spellFXLife
	if id > 0xff {
		e.SpellFXSpell = 0
		return
	}
	e.SpellFXSpell = uint8(id)
}

// decaySpellEffects is the mark's whole life past its birth: one tick off
// every live mark, and the spell id cleared with the last of them.
//
// CLEARING THE ID TOO IS WHAT MAKES AC-5 TRUE. A world whose marks have run
// out must be byte-identical to one that never carried any, and a residual id
// beside a zero count would be a byte that remembered a cast nobody can see.
func (w *World) decaySpellEffects() {
	for i := range w.entities {
		e := &w.entities[i]
		if e.SpellFX == 0 {
			e.SpellFXSpell = 0
			continue
		}
		e.SpellFX--
		if e.SpellFX == 0 {
			e.SpellFXSpell = 0
		}
	}
}

func (w *World) stepAutoCasts(released map[EntityID]bool) {
	activity := w.rom2ActivityMask()
	for i := range w.entities {
		if !activity.actorActive(&w.entities[i]) {
			continue
		}
		// AN ARMED ROW AUTOMATIC SELECTION MAY NOT RUN IS CLEARED WHERE IT IS
		// FOUND. autoCastable alone would leave the player looking at the
		// dashed border on a cell that never fires — the front end reads
		// Entity.AutoSpell for that border and derives nothing — and a stored
		// setting also reaches this build from an older save and from a
		// script. Clearing is the one act that makes what the player sees and
		// what the simulation will do agree.
		if id := w.entities[i].AutoSpell; id != 0 {
			if rule, ok := w.findSpell(uint32(id)); ok && !autoCastable(rule) {
				w.entities[i].AutoSpell = 0
			}
		}
		if released[w.entities[i].ID] || !w.autoCastMoment(i) {
			continue
		}
		w.autoCast(i)
	}
}

// autoCastMoment reports the moment a player's cast order would act at once:
// no order phase of any kind (no step, strike, cast, scroll or queued cast),
// no move order in force and no attack order waiting. The automatic cast acts
// only then, so no unit casts on the move (owner).
func (w *World) autoCastMoment(i int) bool {
	e := &w.entities[i]
	if e.HasPendingAttackTarget || e.HasTarget && !e.HasAttackTarget {
		return false
	}
	return w.orderStateAt(i).phase() == orderPhaseNone
}

// autoCastable reports whether AUTOMATIC selection may pick rule at all. A
// player's own KindCast command reaches castSpell without asking.
//
// TELEPORT (26) IS EXCLUDED (owner). It has no sensible automatic behaviour:
// the shipped row carries `Spell Defensive` and is not restorative, and
// autoCastTarget answers such a row with the CASTER'S OWN id — so an
// unbidden Teleport aims the caster at the cell it already stands on.
// terrainOpen admits that cell, the arm writes the same X and Y back, clears
// the caster's own walk order and route, and the row's 60 mana leaves the
// pool for a move of zero. The route-following autocast that would have
// given the row a use unbidden is deferred by the same ruling and is not
// built here.
func autoCastable(rule SpellRule) bool { return !spellArmOf(rule.arm()).manualOnly }

func (w *World) ageCastRecovery(released map[EntityID]bool) {
	for i := range w.entities {
		if !w.entities[i].Alive() || released[w.entities[i].ID] || w.entities[i].CastWait == 0 {
			continue
		}
		w.entities[i].CastWait--
	}
}

// autoHealReserve is the share of its own mana pool an entity keeps back
// from an UNBIDDEN, UNARMED heal: a quarter, so a caster that heals the
// party between fights arrives at the next one with at least a quarter of
// its pool. It is AUTHORED — the original has no book-spell autocast to
// take a reserve from — and it is stated as a share rather than as a count
// so it scales with the caster rather than with the shipped Heal row's cost.
//
// IT APPLIES TO THE UNARMED HEAL ALONE. The reserve is measured BEFORE the
// cast: an attempt that would leave the caster under it is not made.
const autoHealReserveNum, autoHealReserveDen = 1, 4

// inCombat is the owner-directed active-engagement predicate for idle healing.
// Mere proximity is not participation: the caster is busy when it holds an
// attack target, is winding up or recovering from a spell, or a living hostile
// is actively attacking it. A movement/order target is handled separately by
// underCommand, so an idle-heal decision cannot consume that order either.
//
// A human participant's unit in the first game takes the heal arm's own
// condition (AI-349, AI-353, AI-REACH-072): only a hostile the stand-ground
// pick could name within its reach, a held victim within reach, or a victim a
// player's attack order named keeps it from healing.
func (w *World) inCombat(ci int) bool {
	if w.castHolds(ci, waitIdleHeal) {
		return true
	}
	e := w.entities[ci]
	if w.healArmRules(e) {
		return w.holdsOrderedVictim(e) || w.victimInReach(e) || w.hostileInReach(ci)
	}
	return w.engaged(ci)
}

// engaged reports whether ci holds an attack target or a living hostile holds
// it as its unit victim.
func (w *World) engaged(ci int) bool {
	e := w.entities[ci]
	if e.HasAttackTarget {
		return true
	}
	for i := range w.entities {
		if p := &w.entities[i]; !p.HasAttackTarget || p.AttackTargetKind != AttackTargetUnit || p.AttackTarget != e.ID {
			continue
		}
		t := w.entities[i]
		if t.ID == e.ID || !t.Alive() || !w.hostileTo(&e, &t) {
			continue
		}
		return true
	}
	return false
}

// healArmRules reports whether e takes the heal arm's reach condition and the
// listed Heal patient order, by the profile's healArmRule.
func (w *World) healArmRules(e Entity) bool {
	return healArmTakers[w.game.healArm](w, e)
}

// healArmRule is which units take the heal arm's reach condition and its
// listed patient order; every other unit takes the combat gate of its attack
// route and the scored automatic choice.
type healArmRule uint8

const (
	healArmHumanUnits healArmRule = iota
	healArmNoUnit
)

// healArmTakers: the first game's human participant units (MAGIC-320,
// MAGIC-322, MENU-221); the second game's no unit.
var healArmTakers = [...]func(w *World, e Entity) bool{
	healArmHumanUnits: (*World).playerControlledUnit,
	healArmNoUnit:     func(*World, Entity) bool { return false },
}

// victimInReach reports whether e holds a unit victim it can strike from
// where it stands.
func (w *World) victimInReach(e Entity) bool {
	if !e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit {
		return false
	}
	vi := indexOfEntity(w.entities, e.AttackTarget)
	return vi >= 0 && inReachFrom(castStandReachSource, e, w.entities[vi])
}

// hostileInReach reports whether the stand-ground pick would name a target
// for ci: a candidate of its group that its scorer does not refuse as past
// reach (AI-STAND-076, AI-REACH-072).
func (w *World) hostileInReach(ci int) bool {
	e := w.entities[ci]
	members := w.groupLivingMembers(e.Owner, effectiveGroup(&e))
	if len(members) == 0 {
		members = []int{ci}
	}
	for _, ti := range w.groupCandidates(aiGroup{owner: e.Owner, group: effectiveGroup(&e), members: members}, false) {
		if ti != ci && w.candidateCost(ci, ti, orderStandGround) < scoreSeed {
			return true
		}
	}
	return false
}

// knownRestorative is the healing row ci KNOWS, lowest id first: the world's
// own table, filtered by the caster's own KnownSpells mask and by the row's
// own Restorative flag.
//
// NO SPELL ID IS COMPARED TO A LITERAL. Which row heals is the table's own
// flag, set by the table loader from the id it already names there, so this
// function knows nothing about which number Heal is. A caster knowing two
// restorative rows takes the LOWEST id, which is a total order over the
// shipped table and over any table a scenario can author.
func (w *World) knownRestorative(ci int) (SpellRule, bool) {
	e := w.entities[ci]
	var best SpellRule
	found := false
	for _, rule := range w.spells {
		if !rule.Restorative || !knowsSpell(e, uint32(rule.ID)) {
			continue
		}
		rule, _ = BookRuleFor(e, rule)
		if !found || rule.ID < best.ID {
			best, found = rule, true
		}
	}
	return best, found
}

func (w *World) autoCastOrder(ci int) []SpellRule {
	// A unit Retreat keeps walking away from a living hostile casts nothing
	// new: an automatic cast is not pre-existing action progress and must not
	// starve the next away decision. With no living hostile in the flee radius
	// the state runs the ordinary acquisition (AI-RETREAT-273) and the unit may
	// heal or buff. Keep AutoSpell armed; existing wind-up/recovery advances
	// independently.
	if w.retreatFleeing(ci) {
		return nil
	}
	// The sweep now visits every entity rather than only the armed ones, so the
	// cheapest statement of "this one can cast nothing unbidden" stands first:
	// nothing armed and an empty book leaves both arms below with nothing to
	// find, and it is the state every entity in every world built before this
	// story is in.
	if w.entities[ci].AutoSpell == 0 && w.entities[ci].KnownSpells == 0 {
		return nil
	}
	armed, hasArmed := SpellRule{}, false
	if id := w.entities[ci].AutoSpell; id != 0 {
		armed, hasArmed = w.bookSpell(w.entities[ci], uint32(id))
		// A row automatic selection may not pick is not armed as far as this
		// order is concerned (autoCastable, stepAutoCasts above).
		if hasArmed && !autoCastable(armed) {
			hasArmed = false
		}
	}
	if hasArmed && armed.Restorative {
		return []SpellRule{armed}
	}
	var order []SpellRule
	// An engaged mage tries its armed row first; the heal arm's mage never does.
	armedFirst := hasArmed && w.engaged(ci) && !w.healArmRules(w.entities[ci])
	if armedFirst {
		order = append(order, armed)
	}
	// A computer mage's unbidden heal is supportCast's (AI-963, R2-ENGINE-2041).
	_, computer := w.computerSupport(w.entities[ci])
	if heal, ok := w.unarmedHeal(ci); ok && !computer && !underCommand(w.entities[ci]) && !w.inCombat(ci) {
		order = append(order, heal)
	}
	if hasArmed && !armedFirst {
		order = append(order, armed)
	}
	return order
}

// affordsAutoHeal is the reserve, asked of the UNARMED out-of-battle heal
// alone: the cast must leave the caster at or above autoHealReserve of its
// own maximum mana. A caster with no mana maximum keeps no reserve, because
// a share of nothing is nothing and the cost test in castSpell already
// refuses it.
func (w *World) affordsAutoHeal(ci int, rule SpellRule) bool {
	e := w.entities[ci]
	if resolved, ok := BookRuleFor(e, rule); ok {
		rule = resolved
	}
	reserve := int64(e.MaxMana) * autoHealReserveNum / autoHealReserveDen
	return int64(e.Mana)-int64(rule.ManaCost) >= reserve
}

// autoCastRule orders rule at its chosen target and reports whether it did.
func (w *World) autoCastRule(ci int, rule SpellRule) bool {
	target, found := w.autoCastTarget(ci, rule)
	return found && w.castOrder(ci, Cast(w.entities[ci].ID, target, SpellID(rule.ID)))
}

// idleHealArm is a mage's unarmed heal at the idle choice's patient, the one
// arm the idle sweep and a participant's group pass reach (MAGIC-320).
func (w *World) idleHealArm(ci int) bool {
	if !isMage(w.entities[ci]) {
		return false
	}
	heal, ok := w.unarmedHeal(ci)
	return ok && w.autoCastRule(ci, heal)
}

// autoCast is one unbidden attempt. It chooses a target and then reaches
// castSpell — THE SAME ROUTINE A KindCast COMMAND REACHES — so an
// autocast can do nothing a player could not have ordered by hand, and the
// two cannot come to disagree about the refusals, the cost, the roll, the
// mark or the award. The armed row and the idle heal go first; the human
// player's mage then tries the Player's automatic-casting level, which is Off
// in a first-game state that stores none (DIV-3006).
func (w *World) autoCast(ci int) {
	if !isMage(w.entities[ci]) {
		return
	}
	if _, using := w.structureUseIndex(w.entities[ci].ID); using {
		return
	}
	order := w.autoCastOrder(ci)
	if w.entities[ci].ActorState == actorStateSupport {
		// Under L's order the caster runs the support routine alone (DIV-4894).
		order = nil
	}
	for _, rule := range order {
		if w.autoCastRule(ci, rule) {
			return
		}
	}
	if e := w.entities[ci]; e.KnownSpells != 0 && !w.retreatFleeing(ci) && !underCommand(e) && w.supportAllowed(ci) {
		w.supportCast(ci)
	}
}

// supportWhileAttacking is the attack route's support gate: an attacking mage
// tries support only while its attack range is below 2 (R2-ENGINE-397,
// DIV-3009). A mage without an attack target passes.
func (w *World) supportWhileAttacking(ci int) bool {
	return !w.entities[ci].HasAttackTarget || w.attackRange(ci) < 2
}

// supportAllowed is the level's combat gate. A first-game human participant's
// mage takes the heal arm's reach condition (owner); otherwise the attack
// route's range gate applies.
func (w *World) supportAllowed(ci int) bool {
	if w.healArmRules(w.entities[ci]) {
		return !w.inCombat(ci)
	}
	return w.supportWhileAttacking(ci)
}

// attackRange reads the eligible spell's range or the weapon reach (R2-ENGINE-397).
func (w *World) attackRange(ci int) int64 {
	e := w.entities[ci]
	if rule, ok := w.attackSpell(e); ok {
		return w.castReachOf(e, rule)
	}
	return int64(e.Reach)
}

// The second game reads the mage's payable selection (R2-ENGINE-2996).
// The first game's attack range excludes support spells.
func (w *World) attackSpell(e Entity) (SpellRule, bool) {
	id := uint32(e.AutoSpell)
	if id == 0 {
		return SpellRule{}, false
	}
	rule, ok := w.bookSpell(e, id)
	if !ok {
		return SpellRule{}, false
	}
	if w.game.orders.attackReach == attackReachLive {
		return rule, skillMage(e) && bookAffords(e, rule)
	}
	return rule, w.AutoCastLevelOfSpell(e.AutoSpell) == 0 && e.Mana >= rule.ManaCost
}

// castReachOf is the cast reach of rule for caster e at e's own power.
func (w *World) castReachOf(e Entity, rule SpellRule) int64 {
	var level int32
	if rule.School < skillSlots {
		level = e.Skill[rule.School]
	}
	return spellRangeOf(w.rules, rule, spellPowerUnder(w.rules, rule, level, e.Mind), rangeCast)
}

// autoCastRefreshNum and autoCastRefreshDen are the owner's own re-cast
// threshold: a standing buff is worth replacing once a tenth or less of a
// fresh cast's duration is left on it. It is AUTHORED — no claim states
// what the original tests before an unbidden buff — and it is stated as a
// share of the duration THIS cast would grant, so a caster whose skill grew
// measures against what it can do now rather than against a constant.
const autoCastRefreshNum, autoCastRefreshDen = 1, 10

// autoCastImproves reports whether an unbidden cast of rule at the actor in
// slot ti would improve that actor's state (owner).
//
// THE DEFECT IT WAS WRITTEN FOR: autocast re-cast a standing buff on every
// tick the recovery allowed, because nothing asked whether the effect was
// already there. Each re-cast removed the record and attached an identical one,
// and each paid training experience — so a mage left standing next to nothing
// levelled its school for free, and the mana went with it.
//
// THE THREE CONDITIONS ARE THE OWNER'S, IN HIS ORDER: the actor does not carry
// the effect; the effect is within a tenth of expiring; or the cast would land
// MORE than the standing record did, which is what a skill increase between the
// two casts buys.
//
// THE THIRD IS MEASURED AS WHAT WOULD LAND, NOT AS THE ROW'S NOMINAL
// MAGNITUDE. attachEffect removes the standing record before it attaches the
// new one, so the state the new cast meets is the state with that record's own
// delta reversed — and a protection already at the 100 clamp lands nothing from
// a second 30, which a nominal comparison would read as an improvement and
// re-cast for ever.
//
// A CONTINUOUS EFFECT IS NEVER AN IMPROVEMENT. Its stored magnitude is
// re-applied on every eighth tick rather than held as a reversible delta, so
// there is no landed amount to compare; only its remaining time can make a
// re-cast useful.
//
// AN UNSTORED EFFECT IS NEVER A CANDIDATE. A row whose mode carries none of the
// three timed bits is applied and forgotten (MAGIC-ATTACH-016), so nothing can
// see that it is already in force and an unbidden cast of it would repeat
// without bound. No shipped row is in that state.
//
// IT WRITES NOTHING. pointEffect is read-only and effectLanding takes the actor
// by value.
func (w *World) autoCastImproves(ti int, rule SpellRule, power int32) bool {
	kind, mag, duration, mode := w.pointEffect(ti, rule, power)
	if kind == EffectNone || duration == 0 || !effectIsTimed(mode) {
		return false
	}
	i, standing := effectIndex(w.attached, w.entities[ti].ID, rule.ID)
	if !standing {
		return true
	}
	e := w.attached[i]
	if int64(e.Remaining)*autoCastRefreshDen <= int64(duration)*autoCastRefreshNum {
		return true
	}
	if mode&EffectContinuous != 0 {
		return false
	}
	reversed, _, moves := effectLanding(w.entities[ti], kind, -e.Magnitude)
	if !moves {
		// A kind with no state field of its own — Invisibility's is a
		// parameter other code reads, not a delta. Presence and remaining time
		// are the whole test for it.
		return false
	}
	_, landed, _ := effectLanding(reversed, kind, mag)
	return landed > e.Magnitude
}

func (w *World) autoCastTarget(ci int, rule SpellRule) (EntityID, bool) {
	caster := w.entities[ci]
	if caster.Book.State != BookLegacy {
		var ok bool
		rule, ok = BookRuleFor(caster, rule)
		if !ok {
			return 0, false
		}
	}
	var level int32
	if rule.School < skillSlots {
		level = caster.Skill[rule.School]
	}
	power := spellPowerUnder(w.rules, rule, level, caster.Mind)
	return w.autoCastTargetWithin(ci, rule, spellRangeOf(w.rules, rule, power, rangeCast), power)
}

// computerHealRefuses reports a target outside a computer mage's automatic heal
// under the profile's rule: any owner but the caster's whose relation byte
// lacks the allied bit. The candidate filter tests that bit alone, so a
// relation that also carries the hostile bit keeps its unit (R2-ENGINE-3688,
// DIV-4756).
func (w *World) computerHealRefuses(caster, t Entity) bool {
	return w.computerHealOwnerRule(caster, t) && !w.relations.Locked(caster.Owner, t.Owner)
}

// computerHealKeeps reports a unit the allied bit keeps, hostile bit or not.
func (w *World) computerHealKeeps(caster, t Entity) bool {
	return w.computerHealOwnerRule(caster, t) && w.relations.Locked(caster.Owner, t.Owner)
}

func (w *World) computerHealOwnerRule(caster, t Entity) bool {
	return w.game.computerHealOwnSide && w.computerControlledUnit(caster) && t.Owner != caster.Owner
}

// listedHealPatient is a first-game participant mage's Heal patient: itself
// when hurt, else the first hurt non-hostile unit of the block around it,
// centre first then each ring out to the reach (MENU-221). The candidate side
// and sight are the support list's (autoCastCandidates); a candidate the
// spell cannot take is dropped.
func (w *World) listedHealPatient(ci int, rule SpellRule, reach int64) (EntityID, bool) {
	caster := w.entities[ci]
	if caster.MaxHP > 0 && caster.HP/caster.MaxHP < 1 {
		return caster.ID, true
	}
	var kept []int
	for _, ti := range w.autoCastCandidates(ci, autoCastTargets, rule.HealHostile) {
		if t := w.entities[ti]; spellTargetable(t, rule) {
			kept = append(kept, ti)
		}
	}
	ti, ok := w.firstHurt(ci, w.areaListOrder(ci, kept, reach, false), false)
	if !ok {
		return 0, false
	}
	return w.entities[ti].ID, true
}

func (w *World) autoCastTargetWithin(ci int, rule SpellRule, reach int64, power int32) (EntityID, bool) {
	caster := w.entities[ci]
	if rule.Restorative && !rule.Damaging && w.healArmRules(caster) {
		return w.listedHealPatient(ci, rule, reach)
	}
	row := w.spellRow().second(rule)
	scoreArea := row.scoreRadius > 0 && caster.AutoSpell == rule.ID && isMage(caster) && !w.computerControlledUnit(caster)
	keepVictim := scoreArea && caster.HasAttackTarget && caster.AttackTargetKind == AttackTargetUnit
	var sight autoChoiceSight
	var best EntityID
	var bestTier int
	var bestDistance int64
	var bestDeficit int64
	found := false
	for i := range w.entities {
		if !autoCastTargetAdmitted(w.entities[i]) || !w.autoCastArmAdmits(rule.arm(), w.entities[i]) {
			continue
		}
		// Legacy policy applies the spell's reach, health and primary-target rules.
		if !w.withinCastReach(&caster, &w.entities[i], reach, reachChoice) {
			continue
		}
		t := w.entities[i]
		if !spellTargetable(t, rule) {
			continue
		}
		if w.unsafeUnorderedArea(ci, i, rule) {
			continue
		}
		distance := (cell{x: caster.X, y: caster.Y}).chebyshevTo(cell{x: t.X, y: t.Y})
		var key int64
		tier := 0
		// Legacy policy selects bodies, friends or foes by the spell's arm.
		if spellArmOf(rule.arm()).controlSpirit {
			if t.Alive() || t.Decay != DecayBones {
				continue
			}
			key = distance
		} else if rule.Defensive && !rule.Restorative && !rule.Damaging {
			// Buffs require improvement and own or allied actors; range decides self-casting.
			if t.Owner != caster.Owner && !w.relations.Locked(caster.Owner, t.Owner) {
				continue
			}
			if !w.autoCastImproves(i, rule, power) {
				continue
			}
			if t.Owner != caster.Owner {
				tier = 1
			}
			key = distance
		} else if rule.Damaging || !rule.Restorative {
			if t.ID == caster.ID || !w.hostileTo(&caster, &t) {
				continue
			}
			// A unit fighting the enemy a player ordered it onto casts at that
			// enemy and at no other, however near another hostile stands.
			if (keepVictim || w.holdsOrderedVictim(caster)) && t.ID != caster.AttackTarget {
				continue
			}
			// Nearest wins, so the key ascends with the distance.
			key = distance
		} else {
			if t.Owner != caster.Owner && w.hostileTo(&caster, &t) && !rule.HealHostile && !w.computerHealKeeps(caster, t) || t.MaxHP <= 0 || t.HP >= t.MaxHP ||
				w.computerHealRefuses(caster, t) {
				continue
			}
			// Owner priority for idle healing is own team, then declared allies,
			// then neutrals. Inside a tier the decoded spell distance is the
			// stable first key and entity id the final tie-break. Deficit is kept
			// only after distance, so a nearer useful target is not skipped for a
			// farther one whose bar happens to be shorter.
			switch {
			case t.Owner == caster.Owner:
				tier = 0
			case w.relations.Locked(caster.Owner, t.Owner):
				tier = 1
			case w.hostileTo(&caster, &t):
				tier = 3
			default:
				tier = 2
			}
			key = int64(t.HP) - int64(t.MaxHP)
		}
		if !(keepVictim && w.build.AppendAreaTarget) && !w.autoChoiceSees(ci, i, &sight) {
			continue
		}
		better := !found
		switch {
		case rule.Restorative:
			better = better || tier < bestTier || tier == bestTier && (distance < bestDistance ||
				distance == bestDistance && (key < bestDeficit || key == bestDeficit && t.ID < best))
		case rule.Defensive && !rule.Damaging:
			// Tier, then distance, then id. There is no deficit term: a buff
			// either improves the actor or is not a candidate at all, so the
			// gate has already removed every target the restorative arm would
			// have ranked by how far short it fell.
			better = better || tier < bestTier || tier == bestTier && (distance < bestDistance ||
				distance == bestDistance && t.ID < best)
		default:
			better = better || key < bestDistance || key == bestDistance && t.ID < best
		}
		if better {
			best, bestTier, bestDistance, bestDeficit, found = t.ID, tier, distance, key, true
		}
	}
	if found && scoreArea && !w.positiveAreaScore(ci, best, row) {
		return 0, false
	}
	return best, found
}
