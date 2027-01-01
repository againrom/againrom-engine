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
// Every field is as wide as the constructor stores it. Target and AtUnit are
// instant 24 only: set is state 0xd, cast at the target; clear is state 0xe,
// cast at the destination bytes. Target holds an entity id the binder placed, not the map id.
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
	// Script: a mod's script cast it. Source is the unit it flies from, when
	// HasSource.
	Script, HasSource bool
	Source            EntityID
	// due marks a cast that stood when the running step began (passStarted).
	// No mark outlives its step, so none is hashed or saved.
	due bool
}

// scriptCastDefaultPower is the power instant 21's arm substitutes for an
// authored zero. Every shipped instant-21 node, 70 in all, authors zero
// (TRIG-CASTACTOR-044). Instant 24 has no default and stores its word as is.
const scriptCastDefaultPower = 99

// scriptCastPower applies instant 21's substitution, which tests the whole
// argument before its low word is stored (TRIG-CASTACTOR-044, R2-ENGINE-1741).
func scriptCastPower(p int32) uint16 {
	if p == 0 {
		return scriptCastDefaultPower
	}
	return uint16(p)
}

// skill is the power the cast lands with. The constructor writes the authored
// word into the caster's skill slot, which the cast reads signed, so a word of
// 32768 or more is a negative skill and gives 0 (MAGIC-POWER-004,
// TRIG-CASTACTOR-044, R2-ENGINE-1741, R2-ENGINE-1742).
func (c scriptCast) skill() int32 { return max(int32(int16(c.Power)), 0) }

// ScriptCast is one pending cast as a consumer sees it.
type ScriptCast struct {
	FromX, FromY int32
	ToX, ToY     int32
	Spell        uint16
	Power        uint16
	Target       EntityID
	AtUnit       bool
	Announced    bool     `json:",omitempty"`
	Script       bool     `json:",omitempty"`
	HasSource    bool     `json:",omitempty"`
	Source       EntityID `json:",omitempty"`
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
			Script: c.Script, HasSource: c.HasSource, Source: c.Source,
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

// castAtUnit is instant 24: its parameters are (fromX, fromY, spell, power),
// the target a reference beside Args, and the power is stored as authored, zero included. An
// unresolved reference creates no cast; entity id zero is a real entity, so the
// flag HasUnit says whether one was named.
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

// landScriptCasts resolves the pending casts, in the order they were authored.
// With dueOnly it takes the ones marked due, and those made since wait.
//
// It runs before the actors. Each record is resolved once and removed,
// whether or not anything landed: the original retries a cast that returns
// zero, and what returns zero is not decoded (DIV-541).
//
// A successfully resolved record is observed separately from CastEvent. The
// temporary caster has no entity id, so ScriptCastEvent carries its two cells
// instead of manufacturing one.
func (w *World) landScriptCasts(dueOnly bool, obs *castObs) {
	if len(w.casts) == 0 {
		return
	}
	casts, waiting := w.casts, []scriptCast(nil)
	w.casts = []scriptCast{}
	// Each cast of one pass is built before the first is delivered, so an
	// earlier one that derives the target does not reach the length of a later
	// one (MAGIC-300, MAGIC-482, UNIT-389).
	earth := make([]int32, len(casts))
	for k, c := range casts {
		if i := indexOfEntity(w.entities, c.Target); c.AtUnit && i >= 0 {
			earth[k] = w.entities[i].Protection[3]
		}
	}
	for k, c := range casts {
		if dueOnly && !c.due {
			waiting = append(waiting, c)
			continue
		}
		w.resolveScriptCast(c, earth[k], obs)
	}
	made := w.casts
	w.casts = []scriptCast{}
	w.queueCasts(waiting)
	w.queueCasts(made)
}

// queueCasts puts casts on the pending list. One at a body its spell does not
// reach is dropped: it would land nothing, and no byte form holds one.
func (w *World) queueCasts(casts []scriptCast) {
	for _, c := range casts {
		if c.AtUnit {
			i := indexOfEntity(w.entities, c.Target)
			if i < 0 || !w.spellIDTargetable(w.entities[i], uint32(c.Spell)) {
				continue
			}
		}
		w.casts = append(w.casts, c)
	}
}

// resolveScriptCast lands one cast.
//
// The spell row decides the shape and the instant only the destination: a
// point row needs a target unit, any other stands on a cell (MAGIC-SHAPE-008).
// A spell id that names no row lands nothing.
func (w *World) resolveScriptCast(c scriptCast, earth int32, obs *castObs) {
	if w.relocatesOnCellEvent(c) {
		w.relocateOnCellEvent(c, obs)
		return
	}
	defer w.quietly(c.Script)()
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
	rule.earth, rule.earthRead = earth, c.AtUnit
	vi, x, y, ok := w.scriptCastDestination(c, rule)
	if !ok {
		return
	}
	if ci := w.scriptCaster(c); ci >= 0 {
		c.FromX, c.FromY = uint8(w.entities[ci].X), uint8(w.entities[ci].Y)
	}
	victims, landed := w.landScriptSpell(c, rule, vi, x, y, obs)
	if !landed {
		return
	}
	// The mark says a unit was touched by a spell, and it is set only where
	// something was applied — on the target alone, because the caster this
	// mark's other half would name does not exist.
	if !rule.Area && rule.Delivery != 2 {
		w.markSpellEffect(vi, rule.ID)
	}
	// The temporary caster sends its cast to the client for Delivery 2 alone;
	// another spell shows and sounds only by what it leaves (MAGIC-287,
	// R2-ENGINE-5701).
	ev := ScriptCastEvent{Spell: rule.ID, FromX: int32(c.FromX), FromY: int32(c.FromY), ToX: x, ToY: y, Victims: victims, Silent: rule.Delivery != 2}
	if c.AtUnit && rule.Delivery == 2 && spellArmOf(rule.arm()).form == formFlight {
		ev.AtUnit, ev.Target = true, c.Target
	}
	if c.Announced {
		ev.Building, ev.Target = true, c.Target
	}
	// A bolt the client is sent follows the unit it was cast at
	// (MAGIC-BOLTLIST-071).
	if c.AtUnit && rule.Delivery == 2 && spellArmOf(rule.arm()).form == formBolt {
		ev.Victims = []CastVictim{{ID: c.Target, X: x, Y: y}}
	}
	obs.recordScriptCast(ev)
}

// scriptCastDestination is the entity and cell a script cast lands on, and
// false when it lands nothing. A cell cast lands an area row on the record's
// own cell and a point row nowhere: a point effect requires a target unit, and
// the original prints an error and builds nothing. A unit cast lands on the
// target's current cell, an area row on the cell a mage's cast aims at: the
// temporary caster runs the same cast (TRIG-CAST-033, MAGIC-450,
// R2-ENGINE-1742). A target the world no longer holds, or one past the -10
// ordinary-target boundary, takes nothing. None of the eight refusals of a
// commanded cast is asked, since no commanded unit casts. The landing is
// landCast's at the cast's own power; an area lifetime is `(AreaDuration << 4)
// + (power << 4)/10` (MAGIC-SHAPE-008), the second term only for a power.
func (w *World) scriptCastDestination(c scriptCast, rule SpellRule) (int, int32, int32, bool) {
	if flightWithoutSpeedRefusal(rule) != "" {
		return -1, 0, 0, false
	}
	if !c.AtUnit {
		return -1, int32(c.ToX), int32(c.ToY), rule.Area
	}
	i := indexOfEntity(w.entities, c.Target)
	if i < 0 || !w.spellActsOn(w.entities[i], rule) {
		return -1, 0, 0, false
	}
	if rule.Area {
		x, y := w.unitAimCell(&w.entities[i])
		return i, x, y, true
	}
	return i, w.entities[i].X, w.entities[i].Y, true
}
