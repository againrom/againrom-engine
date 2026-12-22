package sim

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// BuildingCaster is one caster a map binds to a building through a type-9
// record of mode mask 4 (R2-ENGINE-1006, R2-ENGINE-1009, ALM-T9CAST-333).
// Owner is the roster slot of the building at the map's start (UNIT-616); Cell
// is the building's location cell word, which is what removal matches
// (R2-ENGINE-1010). X and Y are the record's own cell. Tail is the last word of
// a loaded record's block, which no rule reads.
type BuildingCaster struct {
	X, Y         uint8
	Spell, Power uint8
	Reach        uint8
	Owner        uint32
	Cell         uint16
	Tail         uint16 `json:",omitempty"`
}

// StructureCellWord is a structure's location cell word.
func StructureCellWord(s Structure) uint16 { return cellKey(s.Col, s.Row) }

// DeclareBuildingCasters installs a copy of the caster list.
func (w *World) DeclareBuildingCasters(list []BuildingCaster) {
	w.buildingCasters = append([]BuildingCaster(nil), list...)
}

// buildingCasterRule is what a game's casting buildings differ in. Both games
// run the pass on scriptPassPhase after the group, actor and withdrawal passes,
// at the place of the step their tickClocks row gives.
type buildingCasterRule struct {
	powerMax uint8
	// candidate reports whether the pass offers an on-map unit at all.
	candidate func(*Entity) bool
	// worldListOrder: candidates stand in world list order, not entity order.
	worldListOrder bool
	// drawsEmpty: a caster with no candidate still takes its target draw.
	drawsEmpty bool
	// drawsFacing: a cast takes one more draw, its temporary actor's facing.
	drawsFacing bool
	// releaseNeedsDamage: a hit that takes no health releases no caster.
	releaseNeedsDamage bool
	// announced: a cast of Delivery 2 builds its flying record and plays its
	// cast sound at the record's cell, and any other plays none.
	announced bool
	// saved: a SAVE holds the list, and a LOAD with none builds the map's.
	saved bool
}

var (
	// firstGameBuildingCasters: AI-1579 (draws), AI-1580 (candidates),
	// MAGIC-862 (power), UNIT-616 (release), ANIM-491 (shot), UNIT-615 (LOAD).
	firstGameBuildingCasters = &buildingCasterRule{
		powerMax: 100, candidate: untornActor, worldListOrder: true,
		drawsEmpty: true, drawsFacing: true, releaseNeedsDamage: true, announced: true,
	}
	// secondGameBuildingCasters: R2-ENGINE-1008, R2-ENGINE-1010, R2-ENGINE-1011,
	// DIV-4718.
	secondGameBuildingCasters = &buildingCasterRule{powerMax: 255, candidate: aliveTarget, saved: true}
)

// BuildingCasters returns the world's caster list as a fresh slice.
func (w *World) BuildingCasters() []BuildingCaster {
	return append([]BuildingCaster(nil), w.buildingCasters...)
}

// SavesBuildingCasters reports whether this world's game keeps the caster list
// over a SAVE and a LOAD.
func (w *World) SavesBuildingCasters() bool { return w.game.buildingCasters.saved }

// buildingCasterPass runs the pass and queues its casts.
func (w *World) buildingCasterPass() { w.queueBuildingCasts(w.buildingCasterPicks()) }

// buildingCasterPicks takes every caster once, in list order, and returns the
// casts they make (R2-ENGINE-1007, AI-1579). No timer, cooldown or cost is read.
func (w *World) buildingCasterPicks() []scriptCast {
	var casts []scriptCast
	for _, c := range w.buildingCasters {
		if cast, ok := w.buildingCasterAct(c); ok {
			casts = append(casts, cast)
		}
	}
	return casts
}

// queueBuildingCasts puts the pass's casts on the pending list. A cast at a
// body its spell does not reach is dropped: it would land nothing, and no byte
// form holds one.
func (w *World) queueBuildingCasts(casts []scriptCast) {
	for _, c := range casts {
		if i := indexOfEntity(w.entities, c.Target); i >= 0 && w.spellIDTargetable(w.entities[i], uint32(c.Spell)) {
			w.casts = append(w.casts, c)
		}
	}
}

// untornActor keeps a fallen unit until its teardown (AI-1580).
func untornActor(e *Entity) bool { return e.Decay <= DecayFallen && !e.ReachedTeardown() }

func aliveTarget(e *Entity) bool { return e.Alive() && e.OrdinaryTargetable() }

// buildingCasterAct picks one unit for one caster and returns its cast. The
// candidates are the units within Reach cells of the record's cell; an attack
// spell keeps units hostile to the owner and a defensive spell the others
// (AI-1578, DIV-4718). One draw chooses among them. A spell index with no
// table row casts and draws nothing.
func (w *World) buildingCasterAct(c BuildingCaster) (scriptCast, bool) {
	rule, ok := w.findSpell(uint32(c.Spell))
	if !ok {
		return scriptCast{}, false
	}
	game := w.game.buildingCasters
	var picks []int
	centre := cell{int32(c.X), int32(c.Y)}
	for i := range w.entities {
		e := &w.entities[i]
		if e.OffMap || !game.candidate(e) || centre.chebyshevTo(cellOf(e)) > int64(c.Reach) ||
			w.relations.Hostile(c.Owner, e.Owner) == rule.Defensive || w.invisible(i) {
			continue
		}
		picks = append(picks, i)
	}
	if len(picks) == 0 {
		if game.drawsEmpty {
			w.rng.aiRange(0)
		}
		return scriptCast{}, false
	}
	if game.worldListOrder {
		sortByWorldList(w, picks)
	}
	target := w.entities[picks[w.rng.aiRange(int32(len(picks)))]].ID
	if game.drawsFacing {
		w.rng.aiRange(129) // the facing is 64 plus this; nothing here reads it
	}
	// The same temporary caster instant 24 builds: no actor casts, so no mana
	// is paid and the cast request's script row is the one it meets.
	return scriptCast{FromX: c.X, FromY: c.Y, Spell: c.Spell, Power: uint16(min(c.Power, game.powerMax)),
		Target: target, AtUnit: true, Announced: game.announced}, true
}

// removeBuildingCastersOn removes every caster whose location cell word is the
// structure's, on a hit whose computed value is not below the structure's
// health (R2-ENGINE-1010, UNIT-616). It runs before the subtraction. The list
// is rebuilt rather than filtered in place, so a World copy sharing it is
// untouched.
func (w *World) removeBuildingCastersOn(s *Structure, value int32) {
	if len(w.buildingCasters) == 0 || s.MaxHealth == 0 || uint16(value) < s.Field42 ||
		value <= 0 && w.game.buildingCasters.releaseNeedsDamage {
		return
	}
	word := StructureCellWord(*s)
	kept := make([]BuildingCaster, 0, len(w.buildingCasters))
	for _, c := range w.buildingCasters {
		if c.Cell != word {
			kept = append(kept, c)
		}
	}
	w.buildingCasters = kept
}

const (
	buildingCasterFormVersion byte = 135
	buildingCasterRecordLen        = 9
)

func (w *World) appendBuildingCasters(b []byte) []byte {
	if len(w.buildingCasters) == 0 {
		return b
	}
	ws := beginWrapper(b)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(w.buildingCasters)))
	for _, c := range w.buildingCasters {
		b = append(b, c.X, c.Y, c.Spell, c.Power, c.Reach)
		b = binary.LittleEndian.AppendUint16(b, uint16(c.Owner))
		b = binary.LittleEndian.AppendUint16(b, c.Cell)
	}
	if slices.ContainsFunc(w.buildingCasters, func(c BuildingCaster) bool { return c.Tail != 0 }) {
		for _, c := range w.buildingCasters {
			b = binary.LittleEndian.AppendUint16(b, c.Tail)
		}
	}
	return endWrapper(b, ws, buildingCasterFormVersion)
}

func (w *World) unmarshalBuildingCasters(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed building caster section") }
	env, ok := readWrapper(data, buildingCasterFormVersion)
	payload := env.section()
	if !ok || len(payload) < 4 {
		return fail()
	}
	count := uint64(binary.LittleEndian.Uint32(payload))
	tails := uint64(len(payload)) == 4+(buildingCasterRecordLen+2)*count
	if count == 0 || !tails && uint64(len(payload)) != 4+buildingCasterRecordLen*count {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.buildingCasters = make([]BuildingCaster, count)
	for i := range next.buildingCasters {
		r := payload[4+buildingCasterRecordLen*i:]
		next.buildingCasters[i] = BuildingCaster{X: r[0], Y: r[1], Spell: r[2], Power: r[3], Reach: r[4],
			Owner: uint32(binary.LittleEndian.Uint16(r[5:])), Cell: binary.LittleEndian.Uint16(r[7:])}
		if tails {
			next.buildingCasters[i].Tail = binary.LittleEndian.Uint16(payload[4+buildingCasterRecordLen*count+2*uint64(i):])
		}
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}
