package sim

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/rules"
)

const (
	// castLimit is how many spells all scripts of one step may cast.
	castLimit = 16
	// castCrowd is the number of spells of scripts that wait, fly or stand as
	// an area at once, which ends it.
	castCrowd = 256
)

type (
	scriptSpellCast = rules.SpellCast
	spellPlace      = rules.SpellPlace
)

// CastSpell puts a spell behind the pending casts of the map's own script,
// which land as those do: in this step when it stands before they are taken,
// else in the next. A refusal is its plain word and changes nothing; an error
// is a spell no script casts here.
func (a eventAct) CastSpell(c scriptSpellCast) (refused string, err error) {
	w := a.w
	rule, err := w.scriptSpell(c.Spell)
	if err != nil {
		return "", err
	}
	n := scriptCast{Spell: uint8(rule.ID), Power: scriptCastPower(c.Power), Script: true}
	if c.From.OnUnit {
		i := a.standing(c.From.Unit)
		if i < 0 {
			return "unit", nil
		}
		e := &w.entities[i]
		n.Source, n.HasSource, n.FromX, n.FromY = e.ID, true, uint8(e.X), uint8(e.Y)
	} else if !a.showsCell(c.From.X, c.From.Y) {
		return "cell", nil
	} else {
		n.FromX, n.FromY = uint8(c.From.X), uint8(c.From.Y)
	}
	if c.At.OnUnit {
		i := indexOfEntity(w.entities, EntityID(c.At.Unit.ID))
		if i < 0 || c.At.Unit.Party || !a.touches(&w.entities[i]) || !w.spellActsOn(w.entities[i], rule) {
			return "target", nil
		}
		n.Target, n.AtUnit = w.entities[i].ID, true
	} else if !a.showsCell(c.At.X, c.At.Y) {
		return "cell", nil
	} else if !rule.Area {
		return "target", nil
	} else {
		n.ToX, n.ToY = uint8(c.At.X), uint8(c.At.Y)
	}
	if w.scripted.cast >= castLimit || w.scriptSpells() >= castCrowd {
		return "limit", nil
	}
	a.begin()
	w.scripted.cast++
	w.casts = append(w.casts, n)
	return "", nil
}

// scriptSpell is the row of the spell called name, when a script may cast it
// and this game or a mod of it has it.
func (w *World) scriptSpell(name string) (SpellRule, error) {
	if _, err := rules.ScriptSpell(name); err != nil {
		return SpellRule{}, err
	}
	id, ok := rules.SpellNumber(w.SpellGame(), name)
	if !ok {
		id, ok = rules.BroughtSpellNumber(w.SpellGame(), name)
	}
	if rule, found := w.findSpell(uint32(id)); ok && found && spellApplicable(rule) {
		return rule, nil
	}
	return SpellRule{}, fmt.Errorf("this game has no spell %q", name)
}

// showsCell reports a cell of the map, for a press one the player sees now.
func (a eventAct) showsCell(x, y int32) bool {
	i, ok := a.w.cellIndex(x, y)
	if !ok || a.player == 0 {
		return ok
	}
	u, ok := a.Units().(*ScriptUnits)
	return ok && u.cellPicture().seen[i] != 0
}

// scriptSpells counts the spells of scripts that wait, fly or stand as an area.
func (w *World) scriptSpells() (n int) {
	for i := range w.casts {
		if w.casts[i].Script {
			n++
		}
	}
	for i := range w.deliveries {
		if w.deliveries[i].Script {
			n++
		}
	}
	for i := range w.effects {
		if w.effects[i].Script {
			n++
		}
	}
	return n
}

// quietly marks what runs as the work of a script's spell when script is set,
// until the function it returns is called. The scripts are asked about its harm
// and told of nothing but a death, and what it lays carries the mark on.
func (w *World) quietly(script bool) (end func()) {
	was := w.scripted.quiet
	w.scripted.quiet = was || script
	return func() { w.scripted.quiet = was }
}

// scriptCaster is the index of the unit cast c flies from, or -1 for a cast of
// nobody and for a unit that has left the map.
func (w *World) scriptCaster(c scriptCast) int {
	if !c.HasSource || w.removedNow(c.Source) {
		return -1
	}
	i := indexOfEntity(w.entities, c.Source)
	if i >= 0 && w.entities[i].OffMap {
		return -1
	}
	return i
}

// landScriptSpell releases cast c on entity vi, below 0 for none, or the cell
// (x, y). One with a source goes the way of a weapon's spell: no book, no mana
// and no turn of his. A heal that would give nothing is not cast: it would leave
// its mark and the credit.
func (w *World) landScriptSpell(c scriptCast, rule SpellRule, vi int, x, y int32, obs *castObs) ([]CastVictim, bool) {
	src := castSource{ci: w.scriptCaster(c), fromX: int32(c.FromX), fromY: int32(c.FromY), aim: areaAim{Target: c.Target, Has: c.AtUnit}}
	if src.ci >= 0 {
		if vi >= 0 {
			if castUnitHealRefusal(w.entities[vi], rule) != "" || w.healsNoEnemy(src.ci, vi, rule) {
				return nil, false
			}
			landed := w.weaponSpellApply(src.ci, vi, rule, c.skill(), obs)
			return obs.takeFan(), landed
		}
		rule.itemCast = true
		src.caster, src.hasCaster = c.Source, true
	}
	return w.landCast(src, rule, c.skill(), vi, x, y, obs)
}

// scriptMarkFormVersion is the World form that adds the marks of scripts to
// pending casts, areas and attached effects. A flight carries its own.
const scriptMarkFormVersion byte = 184

const (
	markedCast byte = iota + 1
	markedArea
	markedEffect
)

// scriptMarkRows carries the marks by list and index, and the source of a cast.
// A World with none keeps the bytes it had.
var scriptMarkRows = formSection{
	version: scriptMarkFormVersion, what: "script spell", size: 10,
	write: func(w *World, b []byte) []byte {
		le := binary.LittleEndian
		row := func(list byte, at int, source EntityID, sourced bool) {
			b = append(b, list, 0)
			if sourced {
				b[len(b)-1] = 1
			}
			b = le.AppendUint32(le.AppendUint32(b, uint32(at)), uint32(source))
		}
		for i, c := range w.casts {
			if c.Script {
				row(markedCast, i, c.Source, c.HasSource)
			}
		}
		for i, e := range w.effects {
			if e.Script {
				row(markedArea, i, 0, false)
			}
		}
		for i, e := range w.attached {
			if e.Script {
				row(markedEffect, i, 0, false)
			}
		}
		return b
	},
	read: func(next *World, rows []byte) bool {
		le := binary.LittleEndian
		last := uint64(0)
		for ; len(rows) != 0; rows = rows[10:] {
			list, sourced, at, source := rows[0], rows[1], le.Uint32(rows[2:]), EntityID(le.Uint32(rows[6:]))
			place := uint64(list)<<32 | uint64(at)
			if place <= last || sourced > 1 || sourced == 0 && source != 0 {
				return false
			}
			last = place
			switch {
			case list == markedCast && uint64(at) < uint64(len(next.casts)):
				c := &next.casts[at]
				c.Script, c.Source, c.HasSource = true, source, sourced == 1
			case list == markedArea && sourced == 0 && uint64(at) < uint64(len(next.effects)):
				next.effects[at].Script = true
			case list == markedEffect && sourced == 0 && uint64(at) < uint64(len(next.attached)):
				next.attached[at].Script = true
			default:
				return false
			}
		}
		return true
	},
}
