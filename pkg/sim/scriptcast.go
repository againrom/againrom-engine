package sim

// Instants 21 and 24, a cell trap and a map's casting building build a
// temporary caster with no runtime id, which casts once and is removed
// (TRIG-CAST-033, TRIG-CASTACTOR-044, UNIT-M10CAST-056, AI-1579). It is no
// Entity here: it has no health, order, group or owner and holds no cell.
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
	// Announced: a building's cast in a game that announces them, settled when
	// it is picked, so the building may be gone when it lands (ANIM-491).
	Announced bool
}

// scriptCastDefaultPower is the power instant 21's arm substitutes for an
// authored zero. Every shipped instant-21 node, 70 in all, authors zero
// (TRIG-CASTACTOR-044). Instant 24 has no default and stores its word as is.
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
	Announced    bool `json:",omitempty"`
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
			Target: c.Target, AtUnit: c.AtUnit, Announced: c.Announced,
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
// It runs at the head of the tick. Each record is resolved once and removed,
// whether or not anything landed: the original retries a cast that returns
// zero, and what returns zero is not decoded (DIV-541).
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
// The spell row decides the shape and the instant only the destination: a
// point row needs a target unit, any other stands on a cell (MAGIC-SHAPE-008).
// A spell id that names no row lands nothing.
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
	ev := ScriptCastEvent{Spell: rule.ID, FromX: int32(c.FromX), FromY: int32(c.FromY), ToX: x, ToY: y, Victims: victims}
	if c.Announced {
		ev.Building, ev.Target, ev.Silent = true, c.Target, rule.Delivery != 2
	}
	obs.recordScriptCast(ev)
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
	if i < 0 || !spellTargetable(w.entities[i], rule) {
		return -1, 0, 0, false
	}
	return i, w.entities[i].X, w.entities[i].Y, true
}
