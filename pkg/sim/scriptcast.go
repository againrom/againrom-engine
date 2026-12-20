package sim

// THE SCRIPT'S OWN CASTS.
//
// Instants 21 and 24 do not order a unit to cast. They build a TEMPORARY
// CASTER — an object with no runtime id, appended to a list that is not the
// actor list, which casts once and is then removed (`TRIG-CAST-033`,
// `TRIG-CASTACTOR-044`). Instant 21 aims it at a cell and instant 24 at a unit;
// the same constructor also serves the cell-entry unit-target helper
// (UNIT-M10CAST-056). cellentry.go and instant 24 carry the authored power
// without instant 21's zero-power substitution.
//
// IT IS NOT AN ENTITY IN THIS BUILD, AND THAT IS THE DECODE'S OWN SHAPE. The
// object has no health, no order, no group, no owner and no runtime id, and
// it never occupies a cell. Making it an Entity would put it in the entity
// record, the occupancy plane and the route scratch, and hand every existing
// arm of the step a record it would have to learn to skip.
//
// IT IS HASHED WHILE IT IS LIVE. `TRIG-CAST-033` states that the transient
// actor is not one of the original save format's serialized top-level lists,
// while the effects it leaves behind are — so an original save cannot restore
// an in-flight cast, but a consumer must hash one. This build's byte form is its
// own and carries both (castbinary.go).

// scriptCast is one pending cast the mission script authored.
//
// EVERY FIELD IS THE WIDTH THE CONSTRUCTOR STORES IT AT. Storing any of them
// wider here would let this build cast a spell the original cannot name.
//
// Target and AtUnit are instant 24's own aim. The reference is resolved by
// the binder before it reaches this package, exactly as every other unit
// reference on a compiled record is, so this holds an entity id and not the id
// the map wrote. AtUnit is what separates the two decoded states: set is
// state 0xd, cast at the target; clear is state 0xe, cast at the destination
// bytes.
type scriptCast struct {
	FromX, FromY uint8
	ToX, ToY     uint8
	Spell        uint8
	Power        uint16
	Target       EntityID
	AtUnit       bool
}

// scriptCastDefaultPower is the power instant 21's arm substitutes for an
// authored zero: the immediate 0x63 at L12471, ninety-nine. The arm reads `p5` and calls
// the helper with the authored value when it is non-zero and with this immediate
// when it is zero.
//
// EVERY SHIPPED INSTANT-21 NODE AUTHORS ZERO — all 70 across both preserved
// roots (`TRIG-CASTACTOR-044`) — so the shipped campaign's cell casts run
// entirely on this branch. Instant 24 has no default: its shipped nodes author
// 0, 1, 99 and 100, and it stores that word as is.
const scriptCastDefaultPower = 99

// scriptCastPower applies instant 21's substitution; instant 24 stores its
// authored power as is, zero included.
func scriptCastPower(p int32) uint16 {
	if uint16(p) == 0 {
		return scriptCastDefaultPower
	}
	return uint16(p)
}

// ScriptCast is one pending cast as a consumer sees it.
type ScriptCast struct {
	FromX, FromY int32
	ToX, ToY     int32
	Spell        uint16
	Power        uint16
	Target       EntityID
	AtUnit       bool
}

// ScriptCasts returns the world's pending script casts, in the order they were
// authored, as a fresh slice.
func (w *World) ScriptCasts() []ScriptCast {
	out := make([]ScriptCast, len(w.casts))
	for i, c := range w.casts {
		out[i] = ScriptCast{
			FromX: int32(c.FromX), FromY: int32(c.FromY),
			ToX: int32(c.ToX), ToY: int32(c.ToY),
			Spell: uint16(c.Spell), Power: c.Power,
			Target: c.Target, AtUnit: c.AtUnit,
		}
	}
	return out
}

// castAtCell is instant 21's whole arm: the six plain parameters are (fromX,
// fromY, toX, toY, spell, power), the order `TRIG-CAST-033` derives from the
// code and the shipped maps' own parameter names — "From X", "From Y", "To
// X", "To Y", "Spell", "Power/skill" — independently corroborate.
func (w *World) castAtCell(in ScriptInstant) {
	w.casts = append(w.casts, scriptCast{
		FromX: uint8(in.Args[0]), FromY: uint8(in.Args[1]),
		ToX: uint8(in.Args[2]), ToY: uint8(in.Args[3]),
		Spell: uint8(in.Args[4]),
		Power: scriptCastPower(in.Args[5]),
	})
}

// castAtUnit is instant 24's whole arm. Its packed parameters are (fromX,
// fromY, spell, power): the target is a REFERENCE and references are carried
// beside Args rather than inside the packing, so the spell and the power sit
// at 2 and 3 here where they sit at 4 and 5 above. The power is stored as
// authored, zero included.
//
// A NODE WHOSE REFERENCE DID NOT RESOLVE CREATES NO CAST, which is the treatment
// every other arm of this build gives an unresolved reference: entity id zero is
// a real entity, so the flag and not the value is what says whether one was
// named.
func (w *World) castAtUnit(in ScriptInstant) {
	if !in.HasUnit {
		return
	}
	spell := uint8(in.Args[2])
	if i := indexOfEntity(w.entities, in.Unit); i >= 0 &&
		!w.spellIDTargetable(w.entities[i], uint32(spell)) {
		return
	}
	w.casts = append(w.casts, scriptCast{
		FromX: uint8(in.Args[0]), FromY: uint8(in.Args[1]),
		Spell:  spell,
		Power:  uint16(in.Args[3]),
		Target: in.Unit, AtUnit: true,
	})
}

// stepScriptCasts resolves every pending cast, in the order they were
// authored, and empties the list.
//
// IT RUNS AT THE HEAD OF THE TICK. The script pass runs on phase 6, after
// the tick's commands, so a cast authored on tick T is walked here at the
// head of T+1 at the earliest — which is the decoded machine's own
// minimum: the actor is appended to a list and a later tick's walker reaches
// it. How many ticks a real cast waits is the spell's own cast time, and no
// claim in this story's pin names the column that comes from (spec SC-3).
//
// EACH RECORD IS RESOLVED ONCE AND REMOVED, whether or not anything landed
// (spec SC-4). The decoded machine retries a cast that returns zero on a later
// actor tick; what makes it return zero is not decoded here, so this build does
// not hold a record it cannot decide.
//
// A successfully resolved record is observed separately from CastEvent. The
// temporary caster has no entity id, so ScriptCastEvent carries its two cells
// instead of manufacturing one.
func (w *World) stepScriptCasts(obs *castObs) {
	if len(w.casts) == 0 {
		return
	}
	casts := w.casts
	w.casts = w.casts[:0]
	for _, c := range casts {
		w.resolveScriptCast(c, obs)
	}
	// The list is emptied whatever the arms above did. Clearing the tail keeps
	// no entity id alive in the slice's spare capacity.
	for i := range casts {
		casts[i] = scriptCast{}
	}
}

// resolveScriptCast lands one cast.
//
// THE FORK IS ON THE SPELL ROW AND NOT ON THE INSTANT. `MAGIC-SHAPE-008`
// puts the shape on the row's own `Distribution system` column: value 1
// builds a PointEffect and REQUIRES A TARGET UNIT, printing "Spell, oops -
// can't cast point effect of x,y" when there is none; anything else builds
// an AreaEffect standing on a cell. So one routine serves both instants and
// they differ only in where the destination comes from — and "instant 21
// cannot cast a point spell" falls out rather than being written.
//
// A SPELL ID THAT NAMES NO ROW LANDS NOTHING. The constructor builds its spell
// object from the id, and a row the world's table does not hold has no columns
// to build one from.
func (w *World) resolveScriptCast(c scriptCast, obs *castObs) {
	if w.relocatesOnCellEvent(c) {
		w.relocateOnCellEvent(c, obs)
		return
	}
	// The script's caster is no actor, so its row meets no busy rule.
	r := castRequest{issuer: castScript, caster: -1, spell: uint32(c.Spell),
		aim: castAim{target: c.Target, x: int32(c.ToX), y: int32(c.ToY), atCell: !c.AtUnit}}
	if w.castOwned(r) {
		return
	}
	rule, ok := w.findSpell(uint32(c.Spell))
	if !ok {
		return
	}
	vi, x, y, ok := w.scriptCastDestination(c, rule)
	if !ok {
		return
	}
	victims, landed := w.landCast(castSource{ci: -1, fromX: int32(c.FromX), fromY: int32(c.FromY)}, rule, int32(c.Power), vi, x, y, obs)
	if !landed {
		return
	}
	// The mark says a unit was touched by a spell, and it is set only where
	// something was applied — on the target alone, because the caster this
	// mark's other half would name does not exist.
	if !rule.Area && rule.Delivery != 2 {
		w.markSpellEffect(vi, rule.ID)
	}
	obs.recordScriptCast(c, rule.ID, x, y, victims)
}

// scriptCastDestination is the entity and cell a script cast lands on, and
// false when it lands nothing. A cell cast lands an area row on the record's
// own cell and a point row nowhere: a point effect requires a target unit, and
// the original prints an error and builds nothing. A unit cast lands on the
// target's current cell; a target the world no longer holds, or one past the
// -10 ordinary-target boundary, takes nothing. None of the eight refusals of a
// commanded cast is asked: the script has no caster to be alive, a mage, in
// range, off its cadence floor or able to pay. The landing is landCast's at
// the cast's own power (the authored one, or the 99 instant 21 substitutes for
// a zero); an area lifetime is `(AreaDuration << 4) + (power << 4)/10`
// (MAGIC-SHAPE-008), the second term only for a non-zero power.
func (w *World) scriptCastDestination(c scriptCast, rule SpellRule) (int, int32, int32, bool) {
	if flightWithoutSpeedRefusal(rule) != "" {
		return -1, 0, 0, false
	}
	if !c.AtUnit {
		return -1, int32(c.ToX), int32(c.ToY), rule.Area
	}
	i := indexOfEntity(w.entities, c.Target)
	if i < 0 || !spellTargetable(w.entities[i], rule) || !rule.Area && prismaticBodyPrimary(w.entities[i], rule) {
		return -1, 0, 0, false
	}
	return i, w.entities[i].X, w.entities[i].Y, true
}
