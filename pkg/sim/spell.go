package sim

import (
	"fmt"
	"slices"
	"sort"

	"againrom/pkg/intmath"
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
	effectKindCount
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
	// Transient book resolution; it never enters the table/wire.
	bookInstance bool
	// itemCast marks a scroll or weapon release, which the second game's
	// Stone Curse duration reads (R2-ENGINE-025).
	itemCast bool
	// unbidden marks a release of a bookCast.Unbidden record.
	unbidden bool
	// pairFixed marks a pair already made: an area's, divided by the struck
	// unit's footprint, or a stored direct-damage one. The columns are the pair
	// itself, and no table or power scales it again. fixedBlessWhole is what
	// blessWhole answers for it.
	pairFixed, fixedBlessWhole bool
	// struckAlone marks a weapon's spell that lands its effect on the struck
	// unit without its area.
	struckAlone bool
	// earth is the victim's Earth protection when the script made the cast,
	// read where earthRead is set (curseEarth).
	earth     int32
	earthRead bool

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
	w.beginSpell(ci, ti, rule)
	w.pointAttribution(ci, ti, rule)
	w.endSpell(true)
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
	ids := w.listIDs(rule, ci, ti)
	applied := w.ordinaryEffectPayload(ci, ti, rule, power)
	if applied {
		ci, ti = w.listIndices(rule, ids, ci, ti)
		w.pointAttribution(ci, ti, rule)
	}
	return applied
}

// ordinaryAreaEffect shares the payload with an ordinary point application but
// runs AreaEffect's distinct post-payload attribution programme.
func (w *World) ordinaryAreaEffect(ci, ti int, rule SpellRule, power int32) bool {
	applied := w.ordinaryEffectPayload(ci, ti, rule, power)
	if applied {
		w.areaAttribution(ci, ti, rule)
	}
	return applied
}

func (w *World) ordinaryEffectPayload(ci, ti int, rule SpellRule, power int32) bool {
	if ti < 0 || ti >= len(w.entities) {
		return false
	}
	w.beginSpell(ci, ti, rule)
	applied := w.landPayload(ci, ti, rule, power)
	w.endSpell(applied)
	return applied
}

// applyKeptEffect lays the effect a save or an area holds built on unit ti.
func (w *World) applyKeptEffect(ci, ti int, rule SpellRule, kept savedPayload) bool {
	w.beginSpell(ci, ti, rule)
	applied := w.applyPointEffect(ci, ti, rule, kept.kind, kept.mag, kept.dur, kept.mode)
	w.endSpell(applied)
	return applied
}

func (w *World) landPayload(ci, ti int, rule SpellRule, power int32) bool {
	// One gate serves direct, area, script and item application (spellActsOn):
	// restorative Heal may revive above -10, and Control Spirit owns its
	// explicit corpse route.
	if !w.spellActsOn(w.entities[ti], rule) || w.runeStopsCast(ci, rule) {
		return false
	}
	arm := spellArmOf(rule.arm())
	payload := payloadOf(rule)
	if payload == payloadHeal {
		// The apply arm refuses a target the caster's player is hostile to,
		// his own people included (MAGIC-TARGET-017, R2-ENGINE-2235). The cast
		// is paid and shown; only the health stays unchanged.
		// A script cast has no caster and no side.
		if !rule.HealHostile && !rule.unbidden && ci >= 0 && ci < len(w.entities) &&
			w.hostileTo(&w.entities[ci], &w.entities[ti]) {
			w.scripted.facts.running = spellRun{}
			return true
		}
		w.applySpellHealing(ci, ti, rule, power)
		return true
	}
	if payload == payloadDrain {
		w.applyDrainLife(ci, ti, rule, power)
		return true
	}
	if payload == payloadDamage {
		w.flipOnResolvedBlow(ci, ti)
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
	switch payload {
	case payloadTeleport:
		if ci < 0 {
			return false
		}
		// The cast has been admitted and paid. A relocation veto does not
		// undo that cast or suppress its presentation (MAGIC-TELEPORT-174).
		w.teleportUnit(ci, w.entities[ti].X, w.entities[ti].Y, w.castObservation)
		return true
	case payloadRaise:
		if ci < 0 || w.corpseRaiseProfile().prefer && !bonesCorpse(w.entities[ti]) {
			return false
		}
		consumed, _ := w.raiseControlSpirit(ci, ti)
		return consumed
	case payloadSummon:
		return ci >= 0 && w.castSummon(ci)
	}
	kind, mag, duration, mode := w.builtEffect(ci, ti, rule, arm, power)
	if kind == EffectNone && !secondBlankCurse(w.spellRow(), rule) {
		return false
	}
	duration, lasts := w.drawnEffectDuration(ti, rule, power, duration)
	return lasts && w.applyPointEffect(ci, ti, rule, kind, mag, duration, mode)
}

// spellPayload is what one application of a spell does to a unit.
type spellPayload uint8

const (
	payloadEffect spellPayload = iota
	payloadHeal
	payloadDrain
	payloadDamage
	payloadTeleport
	payloadRaise
	payloadSummon
)

func payloadOf(rule SpellRule) spellPayload {
	arm := spellArmOf(rule.arm())
	switch {
	case rule.Restorative:
		return payloadHeal
	case arm.drain && !rule.Damaging:
		return payloadDrain
	case rule.Damaging:
		return payloadDamage
	case arm.teleport:
		return payloadTeleport
	case arm.controlSpirit:
		return payloadRaise
	case arm.summon:
		return payloadSummon
	}
	return payloadEffect
}

// builtEffect is the effect one application builds, before any drawn duration.
func (w *World) builtEffect(ci, ti int, rule SpellRule, arm spellArm, power int32) (EffectKind, int32, uint16, EffectMode) {
	kind, mag, duration, mode := w.pointEffect(ti, rule, power)
	if !rule.Area && arm.poisonScaled && w.sessionBlessed(ci) {
		mag = poisonMagnitudeUnder(w.spellRow(), w.rules, rule, power, 4)
	}
	return kind, mag, duration, mode
}

// drawnEffectDuration is the time a built effect takes: duration itself, or the
// second game's Stone Curse draw. That keeps the low word of the draw over the
// signed ceiling; 0 builds nothing and a word above 9600 never counts down
// (R2-ENGINE-025, R2-ENGINE-4702).
func (w *World) drawnEffectDuration(ti int, rule SpellRule, power int32, duration uint16) (uint16, bool) {
	if !w.spellRow().second(rule).drawnDuration {
		return duration, true
	}
	drawn := uint16(w.uniform(secondCurseCeiling(power, w.curseEarth(ti, rule), rule.itemCast)))
	return drawn, drawn != 0
}

const effectTimedModes = EffectDuration | EffectContinuous

func effectIsTimed(mode EffectMode) bool { return mode&effectTimedModes != 0 }

// applyPointEffect puts a built effect on entity ti and pays the caster what
// its attachment is worth.
func (w *World) applyPointEffect(ci, ti int, rule SpellRule, kind EffectKind, mag int32, duration uint16, mode EffectMode) bool {
	target, stood := w.entities[ti].ID, false
	if w.scripted.facts.running.on {
		_, stood = effectIndex(w.attached, target, rule.ID)
	}
	applied := false
	// Poison notes its own loss (applyPoisonAttachment).
	if kind == EffectHealth && !(areaRow(rule.arm()).poison && mode&EffectContinuous != 0) &&
		(w.scripted.facts.running.on || mag < 0 && w.rules.Listens(rules.Damage)) {
		before := w.entities[ti]
		applied = w.layPointEffect(ci, ti, rule, kind, mag, duration, mode)
		w.noteLoss(ci, ti, &before, lossEffect, rule.ID)
	} else {
		applied = w.layPointEffect(ci, ti, rule, kind, mag, duration, mode)
	}
	if r := &w.scripted.facts.running; r.on {
		_, r.stands = effectIndex(w.attached, target, rule.ID)
		r.laid = r.stands && !stood
	}
	if !applied || !effectIsTimed(mode) {
		return applied
	}
	if spellArmOf(rule.arm()).attachAward && w.game.skillAward.attachAward {
		w.awardSpellDamage(ci, ti, rule, int64(w.entities[ti].MaxHP)*3/100)
	}
	return true
}

func (w *World) layPointEffect(ci, ti int, rule SpellRule, kind EffectKind, mag int32, duration uint16, mode EffectMode) bool {
	if !effectIsTimed(mode) {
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

// curseEarth is the Earth protection of entity ti that Stone Curse reads.
func (w *World) curseEarth(ti int, rule SpellRule) int32 {
	if rule.earthRead {
		return rule.earth
	}
	return w.entities[ti].Protection[3]
}

// pointEffect gives admission and apply the same magnitude and duration.
// Stone Curse reads the victim's Earth protection (MAGIC-SING-019).
func (w *World) pointEffect(ti int, rule SpellRule, power int32) (EffectKind, int32, uint16, EffectMode) {
	arm := spellArmOf(rule.arm())
	low := int32(uint8(power))
	if own := arm.own; own.kind != EffectNone {
		if (own.kind == EffectBless || own.kind == EffectCurse) && w.sessionBlessRules() {
			return own.kind, 0, uint16(power << 4), EffectDuration
		}
		return own.kind, w.spellRow().pointMagnitude(w.rules, rule, power), spellDurationOf(w.spellRow(), w.rules, rule, power, durationEffect), EffectDuration
	}
	kind, mode := rule.EffectKind, rule.EffectMode
	mag, duration := w.spellRow().pointMagnitude(w.rules, rule, power), spellDurationOf(w.spellRow(), w.rules, rule, power, durationEffect)
	if arm.stoneCurse {
		// The magnitude is the row's own column (MAGIC-EFFECT-015); Earth
		// protection scales the duration (MAGIC-SING-019).
		if ti >= 0 && ti < len(w.entities) && !w.spellRow().second(rule).drawnDuration {
			// MAGIC-303, MAGIC-482: the word times 100 less the signed Earth
			// resistance, divided by 100, kept as a word; zero is one.
			duration = uint16(min(scaleByResistance(int64(duration), int16(w.curseEarth(ti, rule))), durationTickCeiling))
			if duration == 0 {
				duration = 1
			}
		} else if ti >= 0 && ti < len(w.entities) {
			// The second game's duration is drawn at the apply up to this
			// ceiling, and the effect is timed whatever its row parsed to
			// (R2-ENGINE-025, R2-ENGINE-453).
			duration = curseCeilingWord(secondCurseCeiling(power, w.curseEarth(ti, rule), rule.itemCast))
			mode |= EffectDuration
		}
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
	if _, ok := w.raiseTemplate(w.corpseAt(corpse)); !ok {
		return "no ghost template loaded"
	}
	return ""
}

func (w *World) pointEffectRefusal(ci, vi int, rule SpellRule, power int32) string {
	if !w.reachesUnit(&w.entities[vi]) {
		// An area aimed at the unit is not laid either (R2-ENGINE-6175).
		return "target is off the map"
	}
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
	if kind, _, _, _ := w.pointEffect(vi, rule, power); kind == EffectNone {
		return "row carries no effect kind"
	}
	return ""
}

// raisedGhost overlays the profile's corpse stores on its resolved template
// (MAGIC-249, R2-ENGINE-781). Untouched fields stay the template's. With
// initialised the stores read the template, as when the corpse is the unit
// the init loaded the template into.
func (w *World) raisedGhost(ci, ti int, id EntityID, initialised bool) (Entity, bool) {
	src, caster := w.corpseAt(ti), w.entities[ci]
	p := w.corpseRaiseProfile()
	k, _ := p.kind(src)
	c, ok := w.raiseTemplate(src)
	if !ok {
		return Entity{}, false
	}
	e := c.Actor
	e.ID, e.X, e.Y, e.Owner = id, src.X, src.Y, caster.Owner
	if p.creation.inherited {
		e.Facing, e.DesiredFacing = src.Facing, src.Facing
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
		body := src.NativeBasis.Body
		if src.ActorLoad.Source.Class != 0 {
			body = src.ActorLoad.Source.Number(NumberBody)
		}
		if k.body == 2 {
			body = body/2 + 1
		}
		if e.ActorLoad.Source.Class != 0 {
			e.ActorLoad.Source.SetNumber(NumberBody, body)
		} else {
			e.NativeBasis = e.NativeBasis.WithBody(body)
		}
	}
	e.GainsXP, e.summonKey = false, 0
	if e.ActorLoad.Source.Class != 0 {
		s := &e.ActorLoad.Source
		s.SetNumber(NumberReaction, e.Reaction)
		s.SetNumber(NumberMind, e.Mind)
		s.SetNumber(NumberSpirit, e.Spirit)
		s.SetNumber(NumberHealth, e.HP)
		s.SetNumber(NumberHealthMax, e.MaxHP)
		s.SetNumber(NumberToHit, e.ToHit)
		s.SetNumber(NumberDefence, e.Defence)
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

// castsAtCell reports a row a book cast aims at a cell.
func castsAtCell(rule SpellRule) bool {
	arm := spellArmOf(rule.arm())
	return rule.Area || arm.pointTarget || arm.controlSpirit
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
		if sp.bookInstance {
			return nil, fmt.Errorf("sim: resolved book instance is not a table row")
		}
		if sp.ID == 0 {
			return nil, fmt.Errorf("sim: spell at index %d is id 0, which names no row", i)
		}
		if sp.ManaCost < -1 {
			return nil, fmt.Errorf("sim: spell %d has a mana cost %d below -1", sp.ID, sp.ManaCost)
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
			// A mage strikes with a weapon whose spell takes the one it kills.
			return sp, spellArmOf(sp.arm()).weapon != weaponKillingBlow
		}
	}
	return SpellRule{}, false
}

func (w *World) weaponSpell(e Entity) (SpellRule, bool) {
	if !w.wornWeaponHoldsSpell(e) || w.mageStrikes(e) {
		return SpellRule{}, false
	}
	return weaponSpellFor(w.spells, e)
}

// laidAtInstall reports the staff spell whose rays leave as the swing at a unit
// begins, Prismatic Spray in both games (ANIM-789, MAGIC-487, R2-ENGINE-2236).
func laidAtInstall(rule SpellRule) bool {
	return spellArmOf(rule.arm()).prismatic && rule.Delivery == 2 && !rule.Area
}

// mageStrikes reports whether e's worn Weapon is one a mage strikes with
// instead of casting its spell in place of a blow.
func (w *World) mageStrikes(e Entity) bool {
	return w.weaponStrikesAlone(e) || w.weaponCastChance(e) != 0
}

// weaponCastChance is the per cent chance e's worn Weapon casts its spell with
// a blow, 0 for no chance set (DIV-7156).
func (w *World) weaponCastChance(e Entity) int {
	if e.WeaponSpellSource != WeaponSpellItem {
		return 0
	}
	i := indexOfEntity(w.entities, e.ID)
	if i < 0 {
		return 0
	}
	return w.equipment[i][slotWeapon].CastChance()
}

// weaponStrikesAlone reports whether e's worn Weapon puts its spell's effect
// on the unit it strikes without the spell's area (DIV-7054). A mage strikes
// with such a Weapon.
func (w *World) weaponStrikesAlone(e Entity) bool {
	if e.WeaponSpellSource != WeaponSpellItem || !spellArmOf(w.spellArm(e.WeaponSpell)).struckAlone {
		return false
	}
	i := indexOfEntity(w.entities, e.ID)
	return i >= 0 && w.equipment[i][slotWeapon].CastsOnStruck()
}

// wornWeaponHoldsSpell reports whether e's worn Weapon, the source of its
// weapon spell, holds the Spell an equip builds. A Weapon without it, classed
// or plain, neither replaces the attack with a cast nor rides the strike
// (MAGIC-379, MAGIC-AUTOCAST-020, R2-ENGINE-900) until an equip builds it; an
// innate spell has no Weapon to hold one.
func (w *World) wornWeaponHoldsSpell(e Entity) bool {
	if e.WeaponSpellSource != WeaponSpellItem {
		return true
	}
	i := indexOfEntity(w.entities, e.ID)
	return i < 0 || w.equipment[i][slotWeapon].SourceEquipment.Spell.Present
}

// weaponRiderSpellFor answers the rider arm of a weapon-borne spell
// (MAGIC-ITEM-007): the exact negation of weaponSpellFor, so a caster's
// replacement arm and the rider arm never both claim one strike. It is a
// fighter's (HERO-CLASS-020), and a mage's whose weapon he strikes with.
func weaponRiderSpellFor(spells []SpellRule, e Entity) (SpellRule, bool) {
	if e.WeaponSpell == 0 {
		return SpellRule{}, false
	}
	for _, sp := range spells {
		if uint32(sp.ID) == uint32(e.WeaponSpell) {
			return sp, !isMage(e) || spellArmOf(sp.arm()).weapon == weaponKillingBlow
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

// SpellColumnDamage is the damage pair of a row's columns at power in
// binary64 (TEXT-096, MAGIC-301, MAGIC-481, R2-ENGINE-2230). The original
// keeps the low byte of each; a pair above a byte, which no installed row
// reaches at any power, stays whole (DIV-3002).
func SpellColumnDamage(dmin, dmax, power int32) (base, spread int64) {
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
	return intmath.Clamp32(doubleFromInt(int64(magnitude)).mul(f).trunc())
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
// states the cast instead.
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
	aim          areaAim
	// fanPrepared: a flying Prismatic Spray whose fan was queued at
	// admission (MAGIC-CASTCLOCK-171) lands nothing more here.
	fanPrepared bool
}

// landCast is the one release of an admitted cast: an area row at (x, y), a
// point row on entity vi. It returns the prismatic victims and whether
// anything was built. Admission, cost, marks and awards stay with the source.
func (w *World) landCast(src castSource, rule SpellRule, power int32, vi int, x, y int32, obs *castObs) ([]CastVictim, bool) {
	switch {
	case rule.Area:
		return nil, w.layArea(src.aim, rule, uint16(power), src.caster, src.hasCaster, src.fromX, src.fromY, x, y, obs)
	case src.fanPrepared:
		return nil, true
	case spellArmOf(rule.arm()).prismatic:
		return w.applyPrismaticItem(src.ci, vi, rule, power, rule.itemCast), true
	case rule.Delivery == 2 && !src.hasCaster:
		w.queueSpellDelivery(spellDelivery{Target: w.entities[vi].ID, X: x, Y: y, FromX: src.fromX, FromY: src.fromY, Rule: rule, Power: power, aim: src.aim})
		return nil, true
	}
	return nil, w.layPoint(src.ci, vi, rule, power)
}

func (w *World) castSpell(ci int, victim EntityID, spellID uint32, obs *castObs) bool {
	caster := &w.entities[ci]
	casterID := caster.ID
	castFromX, castFromY := caster.X, caster.Y
	rule, power, refusal := w.bookCastRow(*caster, spellID, castAim{})
	if refusal != "" {
		return false
	}
	if s := w.orderStateAt(ci); s.book != castNone {
		rule.unbidden = w.bookCasts[s.bookAt].Unbidden
	}
	vi := indexOfEntity(w.entities, victim)
	if vi < 0 || !rule.Restorative && !w.spellReleasesAt(w.entities[vi], rule) {
		return false
	}
	if victim == caster.ID && rule.Damaging && !rule.SelfCast {
		return false
	}
	target := &w.entities[vi]
	// An area row cast at an actor lands where the actor stands at the
	// release, so each repeat follows it (MAGIC-428).
	aimX, aimY := w.unitAimCell(target)
	healthBefore := target.HP
	arm := spellArmOf(rule.arm())
	if !w.payBookCast(ci, rule, castAim{target: victim}) {
		return false
	}
	if rule.Area || !arm.prismatic {
		w.awardBookCast(ci, rule.ID)
	}
	if w.rules.Listens(rules.Experience) {
		ci, vi = indexOfEntity(w.entities, casterID), indexOfEntity(w.entities, victim)
		if ci < 0 || vi < 0 {
			return false
		}
		healthBefore = w.entities[vi].HP
	}
	if castUnitHealRefusal(w.entities[vi], rule) != "" || w.castUnitApplyRefusal(ci, vi, rule, power, aimX, aimY) != "" {
		return false
	}
	w.refreshAppliedBook(ci, spellID)

	w.burst.raised = nil
	listed := w.listIDs(rule, ci, vi)
	// An area landing's refusal was answered before the cost; its result is
	// not read here.
	fanPrepared := laidAtInstall(rule) && w.bookAlreadyPaid(casterID, rule.ID)
	victims, landed := w.landCast(castSource{ci: ci, caster: casterID, hasCaster: true,
		fromX: w.entities[ci].X, fromY: w.entities[ci].Y,
		aim:         areaAim{Target: victim, Has: true},
		fanPrepared: fanPrepared},
		rule, power, vi, aimX, aimY, obs)
	if !landed && !rule.Area {
		return false
	}
	if arm.controlSpirit {
		w.finishControlSpiritCast(casterID, rule, castFromX, castFromY, obs)
		w.recountROM2Activity()
		return true
	}
	ci, vi = w.listIndices(rule, listed, ci, vi)

	w.markBookCaster(ci, rule)
	if rule.Delivery != 2 {
		w.markSpellEffect(vi, rule.ID)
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
	if !fanPrepared && !w.presentedAtAdmission(rule) {
		obs.recordFromResult(w, ci, vi, rule, false, castFromX, castFromY, restored)
		obs.recordVictims(victims)
	}
	return true
}

func (w *World) finishControlSpiritCast(casterID EntityID, rule SpellRule, castFromX, castFromY int32, obs *castObs) {
	ci := indexOfEntity(w.entities, casterID)
	raised := w.burst.raised
	w.burst.raised = nil
	if ci < 0 {
		return
	}
	if rule.itemCast {
		w.markSpellEffect(ci, rule.ID)
	} else {
		w.markBookCaster(ci, rule)
	}
	if raised == nil {
		return
	}
	if vi := indexOfEntity(w.entities, *raised); vi >= 0 {
		w.markSpellEffect(vi, rule.ID)
		obs.recordFrom(w, ci, vi, rule, false, castFromX, castFromY)
	}
}

// markBookCaster ends every applied book cast, commanded or unbidden alike:
// the caster takes the spell's mark and its wait is reloaded.
func (w *World) markBookCaster(ci int, rule SpellRule) {
	w.markSpellEffect(ci, rule.ID)
	if w.entities[ci].Alive() {
		w.entities[ci].CastWait = uint16(w.castRecoveryTicks(ci, originEstimate, rule))
	}
}

// castBookAt is the point-target counterpart of castSpell. Area effects land
// at the point; Teleport moves its caster there; Control Spirit raises at the
// cell. All use the same book, power-scaled range, cadence and cost.
func (w *World) castBookAt(ci int, x, y int32, spellID uint32, obs *castObs) bool {
	caster := &w.entities[ci]
	casterID := caster.ID
	castFromX, castFromY := caster.X, caster.Y
	rule, power, refusal := w.bookCastRow(*caster, spellID, castAim{atCell: true, standing: true})
	if refusal != "" {
		return false
	}
	arm := spellArmOf(rule.arm())
	if _, inside := cellIndexIn(w.bounds, x, y); !inside {
		return false
	}
	if !w.payBookCast(ci, rule, castAim{atCell: true}) {
		return false
	}
	// The cell form pays the one cast award the unit form does (DIV-238).
	if rule.Area || !arm.prismatic {
		w.awardBookCast(ci, rule.ID)
	}
	if w.rules.Listens(rules.Experience) {
		ci = indexOfEntity(w.entities, casterID)
		if ci < 0 {
			return false
		}
	}
	if !castsAtCell(rule) {
		// The unit left: his missile still flies to the cell (AI-1896).
		if rule.Delivery != 2 || arm.prismatic {
			return false
		}
		w.refreshAppliedBook(ci, spellID)
		obs.recordAt(w, ci, rule, x, y)
		w.markBookCaster(ci, rule)
		return true
	}
	if arm.controlSpirit {
		refusal = w.controlSpiritCellRefusal(ci, x, y)
	} else {
		refusal = w.areaLandingRefusal(rule, uint16(power), x, y)
	}
	if refusal != "" {
		return false
	}
	w.refreshAppliedBook(ci, spellID)
	if arm.teleport {
		if !w.presentedAtAdmission(rule) {
			obs.recordAt(w, ci, rule, x, y)
		}
		if !w.runeStopsCast(ci, rule) {
			w.teleportUnit(ci, x, y, obs)
		}
	} else if arm.controlSpirit {
		corpse := w.controlSpiritCorpseAt(x, y)
		if corpse < 0 {
			return false
		}
		if consumed, _ := w.raiseCorpse(ci, corpse, false); !consumed {
			return false
		}
		w.finishControlSpiritCast(casterID, rule, castFromX, castFromY, obs)
		return true
	} else {
		if !w.layArea(areaAim{}, rule, uint16(power), casterID, true, w.entities[ci].X, w.entities[ci].Y, x, y, obs) {
			return false
		}
		obs.recordAt(w, ci, rule, x, y)
	}
	w.markBookCaster(ci, rule)
	return true
}

// payloadPair is the base and the spread, 0 at least, a damage, heal or drain cast of ci rolls
// at power. Under the session's Bless rules a blessed caster's pair is four
// times as large in 8 bits, before any of the three arms reads it
// (R2-ENGINE-4264, R2-ENGINE-5610). A whole mod pair stays whole (DIV-3002).
func (w *World) payloadPair(ci int, rule SpellRule, power int32) (base, spread int64) {
	base, spread = w.spellRow().damageUnder(w.rules, rule, power)
	spread = max(spread, 0)
	if w.sessionBlessed(ci) {
		if w.spellRow().blessWhole(w.rules, rule, power) {
			return base * 4, spread * 4
		}
		return (base * 4) & 0xff, (spread * 4) & 0xff
	}
	return base, spread
}

// sessionBlessed reports whether unit ci casts under the Bless of a session
// that multiplies its spells.
func (w *World) sessionBlessed(ci int) bool {
	if ci < 0 || ci >= len(w.entities) || !w.sessionBlessRules() {
		return false
	}
	_, blessed := w.attachedMagnitude(w.entities[ci].ID, w.blessingSpell())
	return blessed
}

func (w *World) applySpellDamage(ci, vi int, rule SpellRule, power int32) {
	target := &w.entities[vi]
	before := *target
	base, spread := w.payloadPair(ci, rule, power)
	amount := w.spellDamageAmount(ci, vi, base, spread, rule.School)
	target.loseHealth(amount)
	w.noteLoss(ci, vi, &before, lossSpell, rule.ID)
	w.reportHealthLoss(before, vi)
	// A blow that fells its victim leaves the same residue any other one
	// does — clearFelled is the one rule for that, called here on its own
	// terms (step.go).
	w.clearFelled(vi)
}

// spellDamageAmount rolls a direct-damage payload's amount through the blow
// resolver (MAGIC-301, R2-ENGINE-1148, R2-ENGINE-1149): the source's Bless and
// Curse draws and the accuracy roll of the payload's empty physical pair come
// first, change nothing, and a zero spell pair then draws and answers 0. The
// pair draws base plus 0..spread inclusive; a school in 1..5 scales it by its
// signed protection word, unbounded, by (100-r)/100 with the 0.75 bias. A sum
// below 0 is 0 (R2-ENGINE-1830).
func (w *World) spellDamageAmount(ci, vi int, base, spread int64, school uint8) int64 {
	if ci >= 0 && ci < len(w.entities) {
		w.blessCurseDraws(w.entities[ci])
	}
	w.uniform(hitRollSpan)
	return w.resolvedSpellDamage(vi, base, spread, school, w.uniform)
}

// resolvedSpellDamage is the resolver after its draws that change nothing: the
// pair's roll and the target's protection.
func (w *World) resolvedSpellDamage(vi int, base, spread int64, school uint8, roll drawBound) int64 {
	if base == 0 && spread == 0 {
		return 0
	}
	v := base + spreadUnder(roll, spread)
	if school >= 1 && school <= 5 {
		v = ResistedSpellDamage(v, int16(w.entities[vi].Protection[school-1]))
	}
	return max(v, 0)
}

func (w *World) weaponSpellApply(ai, ti int, rule SpellRule, power int32, obs *castObs) bool {
	rule.itemCast = true
	arm := spellArmOf(rule.arm())
	if !spellApplicable(rule) {
		return false
	}
	if arm.prismatic && !rule.Area {
		victims := w.applyPrismaticItem(ai, ti, rule, power, true)
		obs.holdFan(victims)
		return len(victims) != 0
	}
	if arm.controlSpirit {
		if ai < 0 || ai >= len(w.entities) || ti < 0 || ti >= len(w.entities) {
			return false
		}
		// The body named is taken when it can rise, else the one at its cell.
		corpse := ti
		if _, rises := w.corpseRaiseProfile().kind(w.entities[ti]); !rises {
			corpse = w.controlSpiritCorpseAt(w.unitAimCell(&w.entities[ti]))
		}
		if corpse < 0 || w.corpseRaiseProfile().prefer && !bonesCorpse(w.corpseAt(corpse)) {
			return false
		}
		if _, ok := w.raiseTemplate(w.corpseAt(corpse)); !ok {
			return false
		}
		if _, ok := w.NextEntityID(); !ok {
			return false
		}
		casterID := w.entities[ai].ID
		consumed, raised := w.raiseCorpse(ai, corpse, true)
		if consumed && raised != 0 {
			ci, ri := indexOfEntity(w.entities, casterID), indexOfEntity(w.entities, raised)
			if ci >= 0 {
				w.markSpellEffect(ci, w.controlSpiritSpell())
			}
			if ri >= 0 {
				w.markSpellEffect(ri, w.controlSpiritSpell())
			}
			if ci >= 0 && ri >= 0 {
				obs.record(w, ci, ri, rule, true)
			}
		}
		return consumed
	}
	a, t := w.entities[ai], w.entities[ti]
	x, y := w.unitAimCell(&t)
	if w.castUnitApplyRefusal(ai, ti, rule, power, x, y) != "" {
		return false
	}
	_, landed := w.landCast(castSource{ci: ai, caster: a.ID, hasCaster: true, fromX: a.X, fromY: a.Y,
		aim: areaAim{Target: t.ID, Has: true}}, rule, power, ti, x, y, obs)
	return landed
}

func (w *World) releaseWeaponSpell(ai, ti int, rule SpellRule, obs *castObs) {
	a, t := &w.entities[ai], &w.entities[ti]
	// 1. the victim must still accept this weapon's spell row.
	if !w.spellReleasesAt(*t, rule) {
		return
	}
	// 2. and must not be the caster itself.
	if t.ID == a.ID {
		return
	}
	// 3. neither reach nor sight is tested again: the attack admitted the cast
	// at withinAttackRange, and a victim that has walked off since is still
	// hit, as a book cast's release is (R2-ENGINE-1138; first game MAGIC-403).
	// 4. and the row must actually land: weaponSpellApply's own refusals.
	w.landWeaponSpell(ai, ti, rule, obs)
}

// landWeaponSpell applies the weapon spell of ai to ti and marks and reports
// what landed, for a mage's release and a blow's rider alike. An effect put on
// the struck unit alone is laid without the spell's area, with no cast to draw
// or hear.
func (w *World) landWeaponSpell(ai, ti int, rule SpellRule, obs *castObs) {
	power := w.entities[ai].WeaponSpellLevel
	if rule.struckAlone {
		rule.Area = false
		if w.layPoint(ai, ti, rule, power) {
			w.markSpellEffect(ti, rule.ID)
		}
		return
	}
	casterID, targetID := w.entities[ai].ID, w.entities[ti].ID
	if !w.weaponSpellApply(ai, ti, rule, power, obs) || spellArmOf(rule.arm()).controlSpirit {
		return // a raise has marked and reported the unit it raised
	}
	ai, ti = indexOfEntity(w.entities, casterID), indexOfEntity(w.entities, targetID)
	if ai >= 0 {
		w.markSpellEffect(ai, rule.ID)
	}
	if ti >= 0 && rule.Delivery != 2 {
		w.markSpellEffect(ti, rule.ID)
	}
	if ai >= 0 && ti >= 0 {
		obs.record(w, ai, ti, rule, true)
		obs.recordVictims(obs.takeFan())
	}

	// There is deliberately no half-mana award here. Event producers inside the
	// apply have already paid any damage or pseudo-damage training they caused.
}

// weaponBlows names the blows of a weapon that land the spell it carries.
type weaponBlows uint8

const (
	// weaponWoundingBlow: a blow that takes health and leaves the target
	// living (MAGIC-475, R2-ENGINE-1829).
	weaponWoundingBlow weaponBlows = iota
	// weaponEveryBlow: each blow that reaches the target, a killing one too
	// (DIV-7024).
	weaponEveryBlow
	// weaponKillingBlow: the blow that fells the target, cast on the body it
	// leaves (DIV-7024).
	weaponKillingBlow
)

// blowLanding is what a resolved blow did to its target.
type blowLanding uint8

const (
	blowMissed  blowLanding = iota
	blowStopped             // reached the target and took no health
	blowWounded
	blowKilled // took a living target's last health
	blowOnBody // took health from a body already down
)

// weaponSpellAnswers reports whether a weapon carrying rule casts it on a
// blow of that landing. The area arm's onMiss answers every strike.
func weaponSpellAnswers(rule SpellRule, landing blowLanding) bool {
	if areaRow(rule.arm()).onMiss {
		return true
	}
	switch spellArmOf(rule.arm()).weapon {
	case weaponEveryBlow:
		return landing != blowMissed
	case weaponKillingBlow:
		return landing == blowKilled
	}
	return landing == blowWounded
}

// weaponRiderApply is MAGIC-ITEM-007's rider arm: after a blow, its weapon's
// spell lands on the struck target, the exact complement of
// releaseWeaponSpell's caster arm (MAGIC-AUTOCAST-020). resolveBlow calls it
// once the blow's damage has reduced the target's health; a bow's shot
// resolves there too, on the update it lands. The strike already proved reach
// and sight. A spell cast on the body waits for the kill to pay
// (raiseWeaponKills).
func (w *World) weaponRiderApply(ai, ti int, landing blowLanding, obs *castObs) {
	a := w.entities[ai]
	rule, ok := weaponRiderSpellFor(w.spells, a)
	rule.struckAlone = w.weaponStrikesAlone(a)
	chance := w.weaponCastChance(a)
	if !ok && !rule.struckAlone && (chance == 0 || rule.ID == 0) || !w.wornWeaponHoldsSpell(a) ||
		!weaponSpellAnswers(rule, landing) || flightWithoutSpeedRefusal(rule) != "" {
		return
	}
	// Only a Weapon with a chance draws, so every other blow keeps its draws.
	if chance != 0 && w.uniform(99) >= int32(chance) {
		return
	}
	if spellArmOf(rule.arm()).weapon == weaponKillingBlow {
		w.burst.kills = append(w.burst.kills, weaponKill{caster: a.ID, victim: w.entities[ti].ID, rule: rule})
		return
	}
	w.landWeaponSpell(ai, ti, rule, obs)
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
	amount := w.spellRow().healAmount(w, base, spread)
	if cap := int64(target.MaxHP) - int64(target.HP); amount > cap {
		amount = cap
	}
	target.setCurrentHealth(int32(int64(target.HP) + amount))
	w.scripted.facts.running.add(int64(before) - int64(target.HP))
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
	// bookRefused is a player's cast order whose way was refused: its pending
	// kind is 0 until the next AI pass arms the approach again (retryRefusedCast).
	bookRefused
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
	// Repeats marks an order that repeats by itself (order +0x60): a loaded
	// one that casts at its cell again with no victim, and the Heal the group
	// pass stores for a player's healer, which keeps his Group's order.
	Repeats bool
	// Unbidden marks the automatic cast of a player who is his own enemy at
	// a unit of his (startUnbidden).
	Unbidden bool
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
// Complication on a book cast. The count is stored as its low byte, and a low
// byte of 0 counts wrappedRecovery steps (HERO-196, MAGIC-CADENCE-126,
// R2-ENGINE-1261, R2-ENGINE-3040, R2-ENGINE-3273).
func (w *World) castRecoveryTicks(ci int, src castOrigin, rule SpellRule) int64 {
	e := w.entities[ci]
	if src == originEstimate {
		return min(relaxTicks(e), 255)
	}
	n := relaxTicks(e) + int64(w.uniform(relaxJitter)) + w.humanoidPenalty(ci)
	if src == originBook {
		n += int64(rule.Complication)
	}
	return int64(RecoverySteps(uint8(n)))
}

// wrappedRecovery is the steps a stored recovery byte of 0 lasts where the
// arm decrements before its zero test.
const wrappedRecovery = 256

// RecoverySteps is how many steps a saved recovery byte +0x6c in phase 7
// lasts.
func RecoverySteps(b uint8) uint16 {
	if b == 0 {
		return wrappedRecovery
	}
	return uint16(b)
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
	// reachOrder: a book order's admission and release, and a scroll cast.
	reachOrder castReachTest = iota
	// reachChoice: the automatic cast's candidate test.
	reachChoice
)

// unitAimCell is the aimed cell; side 2 and up moves with the unit's fine
// position (MAGIC-449, R2-ENGINE-1138).
func (w *World) unitAimCell(t *Entity) (int32, int32) {
	if footprintSide(t.TokenSize) < 2 {
		return t.X, t.Y
	}
	x, y := w.unitAimPoint(t)
	return x >> 8, y >> 8
}

// wideOffset is how far past the fine position of a unit's near cell an area
// aims on each axis: its centre less one part when it is wider than one cell.
func wideOffset(token uint8) int32 {
	if side := footprintSide(token); side > 1 {
		return (side-1)*128 - 1
	}
	return 0
}

// unitAimPoint is the point, 256 to a cell, that an area spell takes from the
// unit it is cast at: his fine position, and for a footprint wider than one
// cell its centre less one part per axis. The flight, the waiting spell and
// the area all have it from here (MAGIC-245, MAGIC-449, R2-ENGINE-1138).
func (w *World) unitAimPoint(t *Entity) (int32, int32) {
	x, y := w.savedProjectileTargetPoint(*t)
	if off := wideOffset(t.TokenSize); off != 0 {
		x, y = x+off, y+off
	}
	return x, y
}

// AimFine is the place of an aimed point inside its cell: the byte of x low,
// that of y high, both turned so that 0 is the cell's centre, where a cast at
// a cell aims.
type AimFine uint16

const aimFineCentre = 0x8080

// AimFineOf is the place of the bytes x and y.
func AimFineOf(x, y uint8) AimFine { return AimFine((uint16(x) | uint16(y)<<8) ^ aimFineCentre) }

// Bytes is the place as the bytes of a position record.
func (f AimFine) Bytes() (x, y uint8) {
	v := uint16(f) ^ aimFineCentre
	return uint8(v), uint8(v >> 8)
}

// aimFine is the place inside cell (x, y) that aim gives an area: that of the
// unit aimed at while his point lies in the cell, else the one aim holds.
func (w *World) aimFine(aim areaAim, x, y int32) AimFine {
	if i := indexOfEntity(w.entities, aim.Target); aim.Has && i >= 0 {
		if px, py := w.unitAimPoint(&w.entities[i]); px>>8 == x && py>>8 == y {
			return AimFineOf(uint8(px), uint8(py))
		}
	}
	return aim.fine
}

// withinCastReach is the unit-target cast gate. The caster itself is always
// in reach and any other target is within the cast's reach when the gap of the
// two bodies at their fine points does not exceed it (MAGIC-REACH-179,
// R2-ENGINE-1143). The automatic cast's candidate test takes the bodies'
// cells in the first game, our choice (AI-1646 gates the ordered cast), and the
// anchor cells in the second (R2-ENGINE-348). A cast at a cell measures the whole-cell maximum axis
// (MAGIC-REACH-180).
func (w *World) withinCastReach(caster, target *Entity, reach int64, test castReachTest) bool {
	if test == reachChoice {
		a := castReachEnd{id: caster.ID, x: caster.X, y: caster.Y, size: caster.TokenSize}
		b := castReachEnd{id: target.ID, x: target.X, y: target.Y, size: target.TokenSize}
		return choiceReaches[w.game.choiceReach](a, b, reach)
	}
	return caster.ID == target.ID || int64(w.targetEdgeDistance(*caster, *target)) <= reach
}

// choiceReaches are the measures of the automatic cast's candidate: the gap of
// the two bodies, or their anchor cells.
const (
	choiceByFootprint uint8 = iota
	choiceByAnchor
)

var choiceReaches = [...]func(a, b castReachEnd, reach int64) bool{
	choiceByFootprint: withinFootprintCastReach,
	choiceByAnchor:    withinCellCastReach,
}

type castReachEnd struct {
	id   EntityID
	x, y int32
	size uint8
}

func withinFootprintCastReach(a, b castReachEnd, reach int64) bool {
	return a.id == b.id || int64(edgeDistanceCells(a.x, a.y, a.size, b.x, b.y, b.size)) <= reach
}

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

// payBookCast takes the cost of actor ci's released cast unless its admission
// took it, and reports whether the cast goes on. Mana alone refuses a cast
// here: the application's own refusals come after the payment and the school
// training, so a cast that then does nothing has cost its mana and trained
// (MAGIC-340, MAGIC-465, MAGIC-682, MAGIC-TRAIN-018, R2-ENGINE-544,
// R2-ENGINE-026, R2-ENGINE-791, R2-ENGINE-018, R2-ENGINE-1792).
func (w *World) payBookCast(ci int, rule SpellRule, aim castAim) bool {
	caster := &w.entities[ci]
	paid := w.bookAlreadyPaid(caster.ID, rule.ID)
	if w.orderState(caster).recoveryWaiting() || !paid && !bookAffords(*caster, rule) {
		return false
	}
	if !paid {
		debitBook(caster, rule)
		w.castStartHiding(caster.ID, aim.target, aim.atCell)
	}
	return true
}

func withinCellCastReach(a, b castReachEnd, reach int64) bool {
	return (cell{x: a.x, y: a.y}).chebyshevTo(cell{x: b.x, y: b.y}) <= reach
}

// chargeBookCast pays the book cast of actor ci, unless the payment waits
// (paymentWaits), and starts its action.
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

// retryShortCast turns the unpaid cast c of a player's caster who faces its
// aim into a pending order. A creature's order keeps asking for mana.
func (w *World) retryShortCast(ci int, c *bookCast, f ActorCast) {
	rule, _ := w.bookSpell(w.entities[ci], uint32(f.Spell))
	if rule.Delivery == 0 || c.Paid || c.HoldsFlight || !w.walksToCast(w.entities[ci]) ||
		w.castHeldNextTick(ci, *c) || bookAffords(w.entities[ci], rule) {
		return
	}
	c.Retained = true
	w.holdForMana(ci, c)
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

// bookAdmitted reports a charging record whose cost is met: paid, or a row
// that pays at its release.
func bookAdmitted(c bookCast, rule SpellRule) bool {
	return rule.Delivery == 0 || c.Paid
}

// castHeldNextTick reports whether charging record c waits past the next turn
// step: off heading, motion-held, or turning past the next step (MOVE-107).
func (w *World) castHeldNextTick(ci int, c bookCast) bool {
	e := w.entities[ci]
	f := c.flight()
	if !f.AtCell && f.Target == c.Caster {
		return false
	}
	if e.RotationSpeed > 0 && !w.castFacesAim(ci, f) || w.motionActive(e.ID) {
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
	advances := e.Alive() && !e.OffMap && !w.stoneHeld(ci) && !w.motionActive(e.ID)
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

// beginBookCast starts a book cast at a unit or a cell: every refusal that can
// be known at admission, without rolling or mutating the world, then the
// wind-up. Installed rules pay at admission; pre-form95 native rules retain
// payment at release.
func (w *World) beginBookCast(ci int, aim castAim, spellID uint32, retained bool) bool {
	if w.castBeginRefusal(ci, spellID, aim, retained) != "" {
		return false
	}
	caster := w.entities[ci]
	rule, _ := w.bookSpell(caster, spellID)
	c := bookCast{Caster: caster.ID, Spell: uint16(spellID), X: aim.x, Y: aim.y, AtCell: aim.atCell, Retained: retained}
	if !aim.atCell {
		target := w.entities[indexOfEntity(w.entities, aim.target)]
		c.Target, c.X, c.Y = target.ID, target.X, target.Y
	}
	if bookAffords(caster, rule) {
		c.Phase, c.Remaining = bookCharging, castWindupTicks(caster)
	}
	if !w.queueBookCast(c) {
		return false
	}
	w.entities[ci].AdmittedBookSpell = uint16(spellID)
	// Facing is part of admission: a refusal above writes nothing, and target
	// movement during wind-up cannot restart or retarget this action.
	w.turnToCastAim(ci, c.Target, c.AtCell, c.X, c.Y)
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
		if !cast.Retained || ci < 0 || !w.walksToCast(w.entities[ci]) ||
			cast.Phase == bookApproach && w.approachHeld(ci, cast) || cast.Phase == bookRefused ||
			cast.Phase == bookPending && cast.Repeats {
			out = append(out, cast)
			continue
		}
		repaired++
		if cast.Phase == bookCharging {
			cast.Retained, cast.Repeats = false, false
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
	if at, ok := w.heldCorpseCell(victim, int64(spellID)); ok {
		return w.BookSpellCellRefusal(casterID, at.X, at.Y, spellID)
	}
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
// spellID at (x, y) would be refused, or "" when beginBookCast will accept
// it. No roll, queue or field is changed.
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

// castSightRule selects what a book cast at a unit asks of its target. Neither
// game asks a player's or a creature's cast for sight of the target; the first
// refuses an invisible one its caster does not detect (DIV-3996, AI-718). A
// computer caster's detectors are its Group's, and terrain sight is not asked
// (MAGIC-340, MAGIC-428).
type castSightRule uint8

const (
	castSightAsked castSightRule = iota
	castSightUnasked
)

// castSightBody holds how a castSightRule judges a target unseen.
type castSightBody struct {
	unseen func(w *World, ci, vi int) bool
}

// castSightBodies holds the body each castSightRule runs.
var castSightBodies = [...]castSightBody{
	castSightAsked: {
		unseen: func(w *World, ci, vi int) bool {
			caster, target := &w.entities[ci], &w.entities[vi]
			if w.ownOrAllied(caster, target) {
				return false
			}
			if w.computerControlledUnit(*caster) {
				members := w.groupLivingMembers(caster.Owner, effectiveGroup(caster))
				return !w.perceives(perception{purpose: perceiveGroup, members: members, target: vi})
			}
			return w.invisibleToActor(ci, vi)
		},
	},
	castSightUnasked: {
		unseen: func(*World, int, int) bool { return false },
	},
}

// stepBookCast advances unit id's admitted cast once. It reports a release:
// the unit then begins no automatic cast in this step and its recovery stands.
func (w *World) stepBookCast(id EntityID, obs *castObs) (released bool) {
	i, found := w.bookCastIndex(id)
	if !found {
		return false
	}
	c := &w.bookCasts[i]
	ci := indexOfEntity(w.entities, c.Caster)
	if ci < 0 || !w.entities[ci].Alive() {
		w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
		return false
	}
	if c.Phase == bookCharging || c.Phase == bookRelaxing {
		w.holdSpell(c.Caster, c.flight().Spell)
	}
	// A petrified caster that finishes its cast starts no other one.
	gate := executeCast
	if c.Phase == bookPending || c.Phase == bookBoundaryTwo || c.Phase == bookApproach {
		gate = executeCastStart
	}
	if w.admission(ci).waits(gate) {
		if c.Phase == bookCharging {
			w.holdWaitingStart(obs, c.Caster)
		}
		return false
	}
	switch c.Phase {
	case bookBoundaryOne:
		c.Phase = bookBoundaryTwo
		return false
	case bookBoundaryTwo:
		c.Phase = bookPending
		fallthrough
	case bookPending:
		if w.flightHoldsCast(ci, *c) {
			return false
		}
		byHand := w.walksToCast(w.entities[ci])
		if e := w.entities[ci]; byHand && c.Complete && (e.HasTarget || e.HasAttackTarget) {
			// Another order replaced the cast.
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			return false
		}
		// RowAdmitted spent setup. Progress counts refusals since then
		// (MAGIC-541, R2-ENGINE-7860). Old saves can already hold three.
		limit := uint8(3)
		if byHand && !c.Repeats {
			limit = w.game.manualManaTries
		}
		if c.Complete && c.Progress >= limit {
			if byHand && !w.healAsksOn(ci, *c) {
				gone := *c
				w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
				// The player's order stood its caster in a Group of order 0;
				// an automatic cast leaves its Group's order (MAGIC-340).
				if g := w.savedGroupFor(gone.Caster); g == nil || g.AI[0x20] == orderNone {
					w.standCaster(ci, gone)
				}
				return false
			}
			c.Progress = 0
			return false
		}
		if (c.Complete || !byHand) && w.approachTargetGone(ci, *c) {
			// The caster looks for another target (R2-ENGINE-6175).
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			return false
		}
		refusal := w.retainedBookRefusal(ci, *c)
		if isManaRefusal(refusal) {
			if !c.Retained {
				w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
				return false
			}
			if c.Complete {
				c.Progress++
			}
			return false
		}
		if w.rearmCastApproach(ci, c, refusal) {
			return false
		}
		if refusal != "" {
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			return false
		}
		if w.crossingDefersCast(ci) {
			// A repeat does not cut a step: it begins at the cell centre
			// (MAGIC-429).
			return false
		}
		c.Phase, c.Remaining, c.Progress, c.Complete = bookCharging,
			castWindupTicks(w.entities[ci]), 0, false
		c.Retained, c.Repeats = c.Retained && !byHand, c.Repeats && !byHand
		c.installFlight()
		rule, _ := w.bookSpell(w.entities[ci], uint32(c.Spell))
		// A retained order re-entering faces its aim again, as each
		// install passes the facing gate.
		w.turnToCastAim(ci, c.Target, c.AtCell, c.X, c.Y)
		w.chargeBookCast(ci, rule)
		return false
	case bookRelaxing:
		// The byte decrements before its zero test, so a relaxing byte of
		// 0 lasts wrappedRecovery steps (R2-ENGINE-3040).
		c.Remaining--
		if c.Remaining == 0 {
			c.Phase = bookBoundaryOne
		}
		return false
	case bookRefused:
		if w.refusedCastEnded(ci, *c) {
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			return false
		}
		return false
	case bookApproach:
		refusal := w.approachRefusal(ci, *c)
		held := w.approachHeld(ci, *c)
		if !held && w.walkEndedShort(ci, *c) && w.approachWalksOn(ci, refusal) && w.refuseCastApproach(ci) {
			// The walk ended on the nearest cell its search could reach.
			return false
		}
		switch {
		case w.approachTargetGone(ci, *c):
			gone := *c
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			if held && !w.castApproachPursues(w.entities[ci]) {
				w.standCaster(ci, gone)
			}
			return false
		case refusal == "":
			// A caster still crossing into a cell starts at its centre
			// (AI-350, MAGIC-239, R2-ENGINE-546).
			switch {
			case w.crossingDefersCast(ci):
			case w.walkingCast(ci, *c) && w.walksToCast(w.entities[ci]) && !c.Repeats:
				w.installApproachedCast(ci, i)
			default:
				w.startApproachedCast(ci, c)
			}
		case isManaRefusal(refusal) && held && c.Retained && (w.castApproachPursues(w.entities[ci]) || w.walksToCast(w.entities[ci])):
			// In reach, a retained order waits for mana (MAGIC-340, AI-554).
			w.standForCreatureCast(ci)
			c.Phase, c.Progress, c.Complete = bookPending, 0, false
			w.entities[ci].AdmittedBookSpell = c.Spell
			if w.walksToCast(w.entities[ci]) {
				w.waitForMana(ci, c)
			}
		case held && c.Retained && w.castStrikeWaits(retainedRequest(ci, *c), refusal):
			// The order waits for the loaded strike to end.
		case !held || !w.approachWalksOn(ci, refusal):
			gone := *c
			w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
			if held && !w.castApproachPursues(w.entities[ci]) {
				w.standCaster(ci, gone)
			}
			return false
		}
		return false
	case bookCharging:
	default:
		w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
		return false
	}
	// The wind-up runs on the actor's own operands (AI-1093).
	f := c.flight()
	aimed := f.AtCell || f.Target != c.Caster
	held := aimed && w.entities[ci].Turning()
	if aimed && !c.Paid && c.Remaining == castWindupTicks(w.entities[ci]) && w.faceCastAim(ci, f) {
		held = true
	}
	if held {
		// The admission pays on the tick the turn ends the hold
		// (paymentWaits).
		if !c.Paid {
			if !w.admitFacingPayment(ci, c, f) {
				w.retryShortCast(ci, c, f)
			}
			obs.holdStart(c.Caster)
		}
		return false
	}
	unpaid := !c.Paid && c.Remaining == castWindupTicks(w.entities[ci])
	if unpaid && !w.admitFacingPayment(ci, c, f) {
		w.retryShortCast(ci, c, f)
		obs.holdStart(c.Caster)
		return false
	}
	if unpaid && c.Paid {
		// A step held the cast until now, so this step admits it.
		w.presentCastStart(c.Caster)
	}
	if c.Remaining > 0 {
		c.Remaining--
	}
	if c.Remaining > 0 {
		return false
	}
	state := *c
	refusal := w.releaseBookRefusal(ci, state)
	f = state.flight()
	if isManaRefusal(refusal) {
		if w.refuseCastMana(i) {
			return false
		}
		return false
	}
	if w.rearmCastApproach(ci, c, refusal) {
		return false
	}
	if refusal != "" && (!state.Paid || isBusyRefusal(refusal)) {
		w.bookCasts = append(w.bookCasts[:i], w.bookCasts[i+1:]...)
		return false
	}
	// The release reads no result of the application: a paid cast that
	// does nothing recovers as one that lands (MAGIC-540, MAGIC-406).
	switch {
	case refusal != "":
	case f.AtCell:
		w.castBookAt(ci, f.X, f.Y, uint32(f.Spell), obs)
	default:
		w.castSpell(ci, f.Target, uint32(f.Spell), obs)
	}
	castIndex, castExists := w.bookCastIndex(state.Caster)
	ci = indexOfEntity(w.entities, state.Caster)
	if ci < 0 {
		return false
	}
	rule, _ := w.findSpell(uint32(f.Spell))
	recovery := uint16(w.castRecoveryTicks(ci, originBook, rule))
	// Application can fell any set of book casters in an area. clearFelled
	// removes their records at the damage site, so the releasing record can
	// move to another index or be removed. Rebind it by caster id before any
	// later mutation. The recovery draw above remains part of every
	// released book action.
	if !w.entities[ci].Alive() {
		w.clearFelled(ci)
		return false
	}
	if !castExists {
		return false
	}
	if !state.Retained || w.entities[ci].HasTarget {
		w.entities[ci].CastWait = recovery
		w.bookCasts = append(w.bookCasts[:castIndex], w.bookCasts[castIndex+1:]...)
		return true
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
	return true
}

// releaseBookRefusal is what the end of a wind-up asks before application.
// A release repeats no mana, reach, facing or sight gate (MAGIC-403,
// MAGIC-406), so it keeps only the target's state and the application's own
// checks (MAGIC-404): a cast whose range test passed when it was decided
// lands on a target that has since left the range, and a creature arms no
// approach at release. This holds for both games.
func (w *World) releaseBookRefusal(ci int, c bookCast) string {
	r := c.flightRequest(ci)
	r.aim.anyState = w.handCast(ci, c)
	return w.castRefusal(r, true)
}

func (w *World) retainedBookRefusal(ci int, c bookCast) string {
	r := retainedRequest(ci, c)
	r.aim.anyState = w.handCast(ci, c)
	return w.castRefusal(r, false)
}

// approachRefusal is the admission an armed approach asks on each step. A
// walking caster, a player's book order, asks the spell's range and no sight,
// so it stops where the range first covers the target: the original's gate
// tests facing and edge distance against the order's spell range and its
// admission tests no sight (MAGIC-340, MAGIC-348, MAGIC-REACH-178).
func (w *World) approachRefusal(ci int, c bookCast) string {
	r := retainedRequest(ci, c)
	r.sightUnasked = !w.castApproachPursues(w.entities[ci]) || w.walkingCast(ci, c)
	r.aim.anyState = w.handCast(ci, c)
	return w.castRefusal(r, false)
}

// markSpellEffect puts the spell effect mark on one entity: the full life,
// and the row's own id so the front end can resolve what drew it. A second
// cast on an entity already marked REPLACES the mark rather than extending
// it, so the mark always names the most recent spell to touch it.
//
// The id space is 1..28 (MAGIC-SPELL-001); an id past a byte marks as 0, no
// spell.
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

func (w *World) stepAutoCast(i int, claimed bool, obs *castObs) {
	if !w.rom2ActivityMask().actorActive(&w.entities[i]) {
		return
	}
	// An armed row that may not run is cleared, so the front end's dashed
	// border, drawn from AutoSpells, stands on no cell that never fires.
	if e := &w.entities[i]; !e.AutoSpells.Empty() {
		e.AutoSpells = w.settledAutoSpells(*e)
	}
	if claimed || !w.autoCastMoment(i) || w.autoCastOrdered(i, obs) ||
		w.walk.mageTurn && w.walk.mage == w.entities[i].ID && w.castByRule(i, ruleCasting) {
		return
	}
	// An idle mage asks for support once a group pass; an attacking one
	// asks from its attack (R2-ENGINE-5790, R2-ENGINE-397).
	if w.entities[i].HasAttackTarget || tickClocks[w.game.tickClock].scriptPassStep(w) {
		w.autoCastSupport(i)
	}
}

// autoCastMoment reports the moment a player's cast order would act at once:
// no order phase of any kind (no step, strike, cast, scroll or queued cast),
// no move order in force and no attack order waiting. The automatic cast acts
// only then, so no unit casts on the move (owner).
func (w *World) autoCastMoment(i int) bool {
	e := &w.entities[i]
	return (!e.HasTarget || e.HasAttackTarget) && w.autoCastReady(i)
}

func (w *World) autoCastReady(i int) bool {
	e := &w.entities[i]
	return !e.PendingOrder.Stored && !e.HasPendingAttackTarget && w.orderStateAt(i).phase() == orderPhaseNone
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

// ageCastRecovery counts one step off unit i's recovery.
func (w *World) ageCastRecovery(i int) {
	if e := &w.entities[i]; e.Alive() && e.CastWait != 0 {
		e.CastWait--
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

// healArmIdles: the arm heals an idle mage; the second game's idle heal is
// the support choice's own first step (R2-ENGINE-5796).
var healArmIdles = [...]bool{healArmHumanUnits: true, healArmNoUnit: false}

// victimInReach reports whether e holds a unit victim it can strike from
// where it stands.
func (w *World) victimInReach(e Entity) bool {
	if !e.HasAttackTarget || e.AttackTargetKind != AttackTargetUnit {
		return false
	}
	vi := indexOfEntity(w.entities, e.AttackTarget)
	return vi >= 0 && w.edgeInReach(e, w.entities[vi])
}

// hostileInReach reports whether the stand-ground pick would name a target
// for ci: a candidate of its group that its scorer does not refuse as past
// reach (AI-STAND-076, AI-REACH-072).
func (w *World) hostileInReach(ci int) bool {
	if !w.walk.castBudget.visit(2 * len(w.entities)) {
		return false
	}
	e := w.entities[ci]
	members := w.groupLivingMembers(e.Owner, effectiveGroup(&e))
	if len(members) == 0 {
		members = []int{ci}
	}
	for _, ti := range w.groupCandidates(aiGroup{owner: e.Owner, group: effectiveGroup(&e), members: members}, false) {
		if ti != ci && w.candidateCostWithin(ci, ti, orderStandGround, int32(e.Reach)) < scoreSeed {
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
	return w.autoCastOrderAt(ci, false)
}

func (w *World) autoCastOrderAt(ci int, walking bool) []SpellRule {
	// A unit Retreat keeps walking away from a living hostile casts nothing
	// new: an automatic cast is not pre-existing action progress and must not
	// starve the next away decision. With no living hostile in the flee radius
	// the state runs the ordinary acquisition (AI-RETREAT-273) and the unit may
	// heal or buff. Keep AutoSpells armed; existing wind-up/recovery advances
	// independently.
	if w.retreatFleeing(ci) {
		return nil
	}
	// The sweep now visits every entity rather than only the armed ones, so the
	// cheapest statement of "this one can cast nothing unbidden" stands first:
	// nothing armed and an empty book leaves both arms below with nothing to
	// find, and it is the state every entity in every world built before this
	// story is in.
	if w.entities[ci].AutoSpells.Empty() && w.entities[ci].KnownSpells == 0 {
		return nil
	}
	armed := w.markedSpells(w.entities[ci])
	heals := slices.ContainsFunc(armed, func(r SpellRule) bool { return r.Restorative })
	if len(armed) > 1 {
		// A series looks for no target of a spell the mage cannot pay for.
		armed = slices.DeleteFunc(armed, func(r SpellRule) bool { return !bookAffords(w.entities[ci], r) })
	}
	if heals || walking && (!healArmIdles[w.game.healArm] || w.AutoCast(w.entities[ci].Owner).Level() != 0) {
		return armed
	}
	var order []SpellRule
	// Marked support goes before the unmarked heal (DIV-7968). An engaged mage
	// tries an armed attack first; the heal arm's mage never does.
	armedFirst := len(armed) != 0 && (walking || !attacksFoes(armed[0]) || w.engaged(ci) && !w.healArmRules(w.entities[ci]))
	if armedFirst {
		order = armed
	}
	// A computer mage's unbidden heal is supportCast's (AI-963, R2-ENGINE-2041).
	_, computer := w.computerSupport(w.entities[ci])
	mayHeal := func() bool {
		if walking {
			return w.supportAllowed(ci)
		}
		return !underCommand(w.entities[ci]) && !w.shortOfMove(ci) && !w.inCombat(ci)
	}
	if heal, ok := w.unarmedHeal(ci); ok && healArmIdles[w.game.healArm] && !computer && mayHeal() {
		order = append(order, heal)
	}
	if !armedFirst {
		order = append(order, armed...)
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
func (w *World) autoCastRule(ci int, rule SpellRule, obs *castObs) bool {
	var unsafe bool
	target, found := w.autoCastTarget(ci, rule, &unsafe)
	if !found && unsafe && obs != nil {
		if armed, ok := w.attackSpell(w.entities[ci]); ok && armed.ID == rule.ID {
			obs.recordAreaWait(w.entities[ci].ID)
		}
	}
	return found && w.startUnbidden(ci, Cast(w.entities[ci].ID, target, SpellID(rule.ID)), w.castOrder)
}

// startUnbidden starts the automatic cast c by start. A player's own unit is
// his friend there, whatever he is to himself; a computer's mage follows the
// apply arm.
func (w *World) startUnbidden(ci int, c Command, start func(int, Command) bool) bool {
	if !start(ci, c) {
		return false
	}
	if s := w.orderStateAt(ci); s.book != castNone && w.unbiddenOwnTarget(ci, EntityID(uint32(c.X))) {
		w.bookCasts[s.bookAt].Unbidden = true
	}
	return true
}

func (w *World) unbiddenOwnTarget(ci int, target EntityID) bool {
	e, ti := &w.entities[ci], indexOfEntity(w.entities, target)
	return ti >= 0 && w.entities[ti].Owner == e.Owner && w.hostileTo(e, e) && !w.computerControlledUnit(*e)
}

// idleHealArm is the group pass's Heal; a walking or short member keeps it
// (AI-383, AI-1259, AI-967).
func (w *World) idleHealArm(ci int) bool {
	if !isMage(w.entities[ci]) {
		return false
	}
	heal, ok := w.unarmedHeal(ci)
	target, found := EntityID(0), false
	if ok {
		target, found = w.autoCastTarget(ci, heal)
	}
	if !found {
		w.dropWaitingHeal(ci)
		return false
	}
	e := w.entities[ci]
	if s := w.orderStateAt(ci); s.book != castNone {
		if c := w.bookCasts[s.bookAt]; c.Retained && c.Spell == uint16(heal.ID) && c.Target == target {
			return true
		}
	}
	w.dropWaitingHeal(ci)
	cast := Cast(e.ID, target, SpellID(heal.ID))
	approach := func(ci int, c Command) bool { return w.beginCastApproach(ci, c, true) }
	// The cast replaces a walk.
	walking := w.motionActive(e.ID) || e.HasTarget
	if walking && w.walksToCast(e) && w.manualCastRefusal(cast) == "" {
		return w.startUnbidden(ci, cast, approach)
	}
	if w.startUnbidden(ci, cast, w.castOrder) {
		return true
	}
	return w.manualCastApproach(cast) && w.startUnbidden(ci, cast, approach)
}

// dropWaitingHeal ends the group pass's Heal that waits for its mana: the pass
// stored another order (AI-1259).
func (w *World) dropWaitingHeal(ci int) {
	if s := w.orderStateAt(ci); s.book == castWaiting && w.bookCasts[s.bookAt].Repeats && w.walksToCast(w.entities[ci]) {
		w.bookCasts = append(w.bookCasts[:s.bookAt], w.bookCasts[s.bookAt+1:]...)
	}
}

// healAsksOn reports that a refused order c is the group pass's Heal and its
// reason still holds: the Group's order is one whose arm heals, and the
// patient lives below full health.
func (w *World) healAsksOn(ci int, c bookCast) bool {
	g, ti := w.savedGroupFor(c.Caster), indexOfEntity(w.entities, c.Target)
	if !c.Repeats || g == nil || ti < 0 {
		return false
	}
	switch g.AI[0x20] {
	case orderGuard, orderSwarm, orderStandGround, orderSwarm2:
		t := &w.entities[ti]
		return !t.OffMap && t.restorativeTargetable() && t.HP < t.MaxHP
	}
	return false
}

// autoCast is one unbidden attempt. It chooses a target and then reaches
// castSpell — THE SAME ROUTINE A KindCast COMMAND REACHES — so an
// autocast can do nothing a player could not have ordered by hand, and the
// two cannot come to disagree about the refusals, the cost, the roll, the
// mark or the award. The armed row and the idle heal go first; the human
// player's mage then tries the Player's automatic-casting level, which is Off
// in a first-game state that stores none (DIV-3006).
func (w *World) autoCast(ci int) {
	if !w.autoCastOrdered(ci, nil) {
		w.autoCastSupport(ci)
	}
}

// autoCastBars reports a unit that makes no unbidden cast at all.
func (w *World) autoCastBars(ci int) bool {
	_, using := w.structureUseIndex(w.entities[ci].ID)
	return using || !isMage(w.entities[ci])
}

// autoCastOrdered tries the armed row and the first game's idle heal.
func (w *World) autoCastOrdered(ci int, obs *castObs) bool {
	if w.autoCastBars(ci) {
		return false
	}
	order := w.autoCastOrder(ci)
	if w.entities[ci].ActorState == actorStateSupport {
		// Under L's order the caster runs the support routine alone.
		order = nil
	}
	for _, rule := range order {
		if w.autoCastRule(ci, rule, obs) {
			return true
		}
	}
	return false
}

// autoCastSupport tries the support choice of a mage no computer plays.
func (w *World) autoCastSupport(ci int) {
	if _, computer := w.computerSupport(w.entities[ci]); !computer && !w.autoCastBars(ci) {
		w.idleSupport(ci)
	}
}

// idleSupport runs the support routine of a mage no order and no fight holds.
func (w *World) idleSupport(ci int) {
	if e := w.entities[ci]; e.KnownSpells != 0 && !w.retreatFleeing(ci) && (!underCommand(e) || w.healsOnTheMove(ci)) && w.supportAllowed(ci) {
		w.supportCast(ci)
	}
}

// computerSupportArm ends member i's part of its Group's arm: a computer's mage
// the arm left without a target enters the support routine before the next
// member is asked and before the withdrawal step (AI-1558, R2-ENGINE-1420).
func (w *World) computerSupportArm(i int) {
	e := w.entities[i]
	if _, computer := w.computerSupport(e); !computer || !e.Alive() || e.OffMap || w.autoCastBars(i) || !w.autoCastMoment(i) {
		return
	}
	w.idleSupport(i)
}

// supportWhileAttacking is the attack route's support gate: an attacking mage
// tries support only while its attack range is below 2 (R2-ENGINE-397).
// A mage without an attack target passes.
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

// attackSpell is the selected book spell a mage fights with: one that goes at
// foes and that he can pay for now (R2-ENGINE-2692, DIV-7080). A series is none.
func (w *World) attackSpell(e Entity) (SpellRule, bool) {
	id := uint32(e.AutoSpells.Only())
	if id == 0 {
		return SpellRule{}, false
	}
	rule, ok := w.bookSpell(e, id)
	if !ok {
		return SpellRule{}, false
	}
	return rule, attacksFoes(rule) && flightWithoutSpeedRefusal(rule) == "" && skillMage(e) && bookAffords(e, rule)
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

func (w *World) autoCastTarget(ci int, rule SpellRule, unsafe ...*bool) (EntityID, bool) {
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
	return w.autoBookTarget(ci, rule, power, nil, unsafe...)
}

func (w *World) autoBookTarget(ci int, rule SpellRule, power int32, offers *castOffers, unsafe ...*bool) (EntityID, bool) {
	reach := spellRangeOf(w.rules, rule, power, rangeCast)
	if spellArmOf(rule.arm()).summon {
		found := w.summonsNow(ci, reach)
		if found && offers != nil {
			offers.add(w, ci, ci, rule)
		}
		return w.entities[ci].ID, found
	}
	return w.chooseAutoTarget(ci, rule, reach, power, offers, unsafe...)
}

// summonsNow reports when a mage casts his selected Summon, at himself: he
// holds a unit he is to attack, however far it stands, or sees a hostile
// within reach (R2-ENGINE-458, R2-ENGINE-902, R2-ENGINE-1628).
func (w *World) summonsNow(ci int, reach int64) bool {
	caster := w.entities[ci]
	if caster.HasAttackTarget && caster.AttackTargetKind == AttackTargetUnit {
		return true
	}
	var sight autoChoiceSight
	count := w.choiceCount()
	if !w.walk.castBudget.visit(count) {
		return false
	}
	for n := range count {
		i := w.choiceAt(n)
		t := &w.entities[i]
		if t.Alive() && w.hostileTo(&caster, t) && w.withinCastReach(&caster, t, reach, reachChoice) && w.autoChoiceSees(ci, i, &sight) {
			return true
		}
	}
	return false
}

// computerHealRefuses reports a target outside a computer mage's automatic heal
// under the profile's rule: any owner but the caster's whose relation byte
// lacks the allied bit. The candidate filter tests that bit alone, so a
// relation that also carries the hostile bit keeps its unit (R2-ENGINE-3688).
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

// listedHealPatient is a human participant's mage's Heal patient: itself
// when its health differs from the maximum, above it too (AI-1113), else the
// first hurt non-hostile unit of the block around it, centre first then each
// ring out to the reach (MENU-221, R2-ENGINE-1793). The
// candidate side and sight are the support list's (autoCastCandidates); a
// candidate the spell cannot take is dropped. The first game's block holds no
// flier (AI-1610); the second builds its list from the world (R2-ENGINE-364).
func (w *World) listedHealPatient(ci int, rule SpellRule, reach int64) (EntityID, bool) {
	caster := w.entities[ci]
	if caster.MaxHP > 0 && caster.HP != caster.MaxHP {
		return caster.ID, true
	}
	hurt := func(e Entity) bool { return e.MaxHP > 0 && e.HP/e.MaxHP < 1 }
	if !w.walk.castBudget.visit(len(w.entities)) || !slices.ContainsFunc(w.entities, hurt) {
		return 0, false
	}
	var kept []int
	for _, ti := range w.autoCastCandidates(ci, autoCastTargets, rule.HealHostile) {
		if t := w.entities[ti]; spellTargetable(t, rule) {
			kept = append(kept, ti)
		}
	}
	ti, ok := w.firstHurt(ci, w.areaListOrder(ci, kept, reach, !w.spellRow().playerHealsFliers), false)
	if !ok {
		return 0, false
	}
	return w.entities[ti].ID, true
}

// goesAtFoes reports a row an unbidden cast aims at a hostile.
func goesAtFoes(rule SpellRule) bool {
	return !spellArmOf(rule.arm()).controlSpirit && (rule.Damaging || !rule.Defensive && !rule.Restorative)
}

// CastsUnbidden reports a row the ordinary automatic choice can take: one aimed
// at foes, bones or the hurt, an effect laid on a unit, or Summon, not Light or
// Teleport (R2-ENGINE-2028, R2-ENGINE-2177); a flight has its own Teleport.
func CastsUnbidden(rule SpellRule) bool {
	arm := spellArmOf(rule.arm())
	return autoCastable(rule) && (goesAtFoes(rule) || rule.Restorative || arm.controlSpirit || !rule.Area)
}

// AttacksFoes reports a row that stands alone on automatic casting (DIV-7968).
func AttacksFoes(rule SpellRule) bool { return attacksFoes(rule) }

// attacksFoes reports a row a mage may fight with from its range: not one the
// caster lays on himself.
func attacksFoes(rule SpellRule) bool {
	arm := spellArmOf(rule.arm())
	return goesAtFoes(rule) && autoCastable(rule) && !arm.selfAimed && !arm.summon
}

func (w *World) autoCastTargetWithin(ci int, rule SpellRule, reach int64, power int32, unsafe ...*bool) (EntityID, bool) {
	return w.chooseAutoTarget(ci, rule, reach, power, nil, unsafe...)
}

func (w *World) chooseAutoTarget(ci int, rule SpellRule, reach int64, power int32, offers *castOffers, unsafe ...*bool) (EntityID, bool) {
	caster := w.entities[ci]
	if rule.Restorative && !rule.Damaging && !w.computerControlledUnit(caster) {
		return w.listedHealPatient(ci, rule, reach)
	}
	count := w.choiceCount()
	if !w.walk.castBudget.visit(count) {
		return 0, false
	}
	row := w.spellRow().second(rule)
	scoreArea := row.scoreRadius > 0 && (caster.AutoSpells.Has(rule.ID) || offers != nil) && isMage(caster) && !w.computerControlledUnit(caster)
	keepVictim := scoreArea && caster.HasAttackTarget && caster.AttackTargetKind == AttackTargetUnit
	var sight autoChoiceSight
	var best EntityID
	var bestTier int
	var bestDistance int64
	var bestDeficit int64
	found := false
	for n := range count {
		i := w.choiceAt(n)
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
		} else if goesAtFoes(rule) {
			// The ordered victim is a foe on any side. A player's mage picks no
			// other unit of his own, even where his side is hostile to itself.
			own := t.Owner == caster.Owner && !w.computerControlledUnit(caster)
			if t.ID == caster.ID || !w.orderedAt(caster, t.ID) && (own || !w.hostileTo(&caster, &t)) {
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
		if !(offers == nil && keepVictim && w.build.AppendAreaTarget) && !w.autoChoiceSees(ci, i, &sight) {
			continue
		}
		if offers != nil {
			offers.add(w, ci, i, rule)
			continue
		}
		if w.unsafeUnorderedArea(ci, i, rule) {
			if len(unsafe) != 0 {
				*unsafe[0] = true
			}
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
