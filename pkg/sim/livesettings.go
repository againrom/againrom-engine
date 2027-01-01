package sim

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/rules"
)

const (
	KindModSetting  uint8 = 0x56
	KindHeroSetting uint8 = 0x57
	liveFormVersion byte  = 178
)

type LiveSetting struct {
	Actor        EntityID
	Field, Value int32
}

func compareSetting(a, b LiveSetting) int {
	if a.Actor != b.Actor {
		return cmp.Compare(a.Actor, b.Actor)
	}
	return cmp.Compare(a.Field, b.Field)
}

func (w *World) SetLiveHost(slot uint32) { w.liveHost = slot }

func (w *World) LiveHero(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	return i >= 0 && w.liveMainHero(&w.entities[i])
}

func (w *World) MaySetLive(c Command) bool {
	fields := w.rules.LiveFields()
	if c.X < 0 || int(c.X) >= len(fields) || !w.HumanOwner(c.Player) || w.PlayerLeft(c.Player) {
		return false
	}
	f := fields[c.X]
	if f.State || f.RuleOnly || c.Y < f.Min || c.Y > f.Max {
		return false
	}
	if f.Hero {
		i := indexOfEntity(w.entities, c.Entity)
		return c.Kind == KindHeroSetting && i >= 0 && w.entities[i].Owner == c.Player && w.liveMainHero(&w.entities[i])
	}
	host := w.liveHost
	if host == 0 {
		host = SelfSlot
	}
	return c.Kind == KindModSetting && c.Entity == 0 && c.Player == host
}

func (w *World) LiveSettings() []LiveSetting { return slices.Clone(w.liveSettings) }

func (w *World) LiveValue(actor EntityID, field int32) int32 {
	f := w.rules.LiveFields()[field]
	if f.Global != 0 {
		return w.globalField(w.globals, f, field)
	}
	return liveValue(w.liveSettings, f, actor, field)
}

func liveValue(rows []LiveSetting, f rules.LiveField, actor EntityID, field int32) int32 {
	if !f.Hero {
		actor = 0
	}
	i, ok := slices.BinarySearchFunc(rows, LiveSetting{Actor: actor, Field: field}, compareSetting)
	if ok {
		return rows[i].Value
	}
	return f.Default
}

func (w *World) setLive(actor EntityID, field, v int32) {
	f := w.rules.LiveFields()[field]
	if !f.Hero {
		actor = 0
	}
	row := LiveSetting{actor, field, v}
	i, found := slices.BinarySearchFunc(w.liveSettings, row, compareSetting)
	if v == f.Default {
		if found {
			w.liveSettings = slices.Delete(slices.Clone(w.liveSettings), i, i+1)
		}
	} else if found {
		w.liveSettings = slices.Clone(w.liveSettings)
		w.liveSettings[i] = row
	} else {
		w.liveSettings = slices.Insert(slices.Clone(w.liveSettings), i, row)
	}
}

func (w *World) askRule(kind rules.EventKind, d rules.Decision, e rules.Event, accept func(int64, rules.Change) bool) int64 {
	var change rules.Change
	units := &ScriptUnits{w: w}
	act := eventAct{w: w, event: &e}
	if e.Press != nil {
		units.player, units.viewer, act.player = e.Press.Player, e.Press.Player, e.Press.Player
	}
	e.Units, e.Mission = units, w.scriptMission()
	if w.scripted.inStep {
		e.Store, e.Act, e.Chance = eventStore{units}, act, w.chance
		if e.Press != nil {
			e.Store = pressStore{eventStore{units}, act.player}
		}
		if e.Give == nil {
			e.Give = act.give
		}
	}
	w.scripted.acted = false
	if len(w.rules.LiveFields()) > 0 {
		e.Read = func(field int32) int32 { return w.LiveValue(EntityID(e.Hero.ID), field) }
		e.Change = &change
	}
	var texts []rules.UnitText
	var passedTexts int
	if w.damageObservation != nil {
		e.Texts, e.Passed = &texts, &passedTexts
	}
	calls := &w.ruleCalls
	if kind == ruleWeapon && e.WeaponPhase == "attack" {
		// weaponTurn limits attacks to one call per fighter.
		calls = &rules.Calls{}
	}
	if e.Press != nil {
		// applyCommands limits the presses of each player.
		calls = &rules.Calls{}
	}
	felled := w.scripted.felled
	n := calls.Ask(kind, d, e)
	if n != 0 && w.scripted.felled != felled {
		// A unit the function itself has felled does nothing it answers for him.
		if i := indexOfEntity(w.entities, EntityID(e.Hero.ID)); i >= 0 && !w.entities[i].Alive() {
			n = 0
		}
	}
	if passed := change.Next; passed != nil {
		// A mod that gave no answer has its change whatever comes of the answer.
		w.applyRuleChange(EntityID(e.Hero.ID), *passed)
		change.Next = nil
	}
	if accept == nil {
		w.applyRuleChange(EntityID(e.Hero.ID), change)
	} else if !accept(n, change) {
		texts, n = texts[:passedTexts], 0
	}
	if o := w.damageObservation; o != nil {
		for _, line := range texts {
			if len(o.texts) >= 128 {
				break
			}
			o.texts = append(o.texts, TextEvent{Target: EntityID(line.Target), Text: line.Text})
		}
	}
	return n
}

func (w *World) applyRuleChange(hero EntityID, change rules.Change) {
	if change.Next != nil {
		w.applyRuleChange(hero, *change.Next)
	}
	fields := w.rules.LiveFields()
	if change.Set && change.Field >= 0 && int(change.Field) < len(fields) && !fields[change.Field].State {
		w.setLive(hero, change.Field, change.Value)
	}
}

func (w *World) SeatLiveSettings(rows []LiveSetting) error {
	rows = slices.Clone(rows)
	slices.SortFunc(rows, compareSetting)
	if !w.validLive(rows, true) {
		return fmt.Errorf("invalid live settings")
	}
	w.liveSettings = rows
	return nil
}

func (w *World) validLive(rows []LiveSetting, requireSchema bool) bool {
	fields := w.rules.LiveFields()
	for i, r := range rows {
		if r.Field < 0 || i > 0 && compareSetting(rows[i-1], r) >= 0 {
			return false
		}
		if len(fields) == 0 && !requireSchema {
			continue
		}
		if int(r.Field) >= len(fields) {
			return false
		}
		f := fields[r.Field]
		if f.Global != 0 || r.Value < f.Min || r.Value > f.Max || r.Value == f.Default {
			return false
		}
		if f.Hero {
			if indexOfEntity(w.entities, r.Actor) < 0 {
				return false
			}
		} else if r.Actor != 0 {
			return false
		}
	}
	return true
}

var liveRows = formSection{version: liveFormVersion, what: "live settings", size: 12,
	write: func(w *World, b []byte) []byte {
		le := binary.LittleEndian
		for _, v := range w.liveSettings {
			b = le.AppendUint32(b, uint32(v.Actor))
			b = le.AppendUint32(b, uint32(v.Field))
			b = le.AppendUint32(b, uint32(v.Value))
		}
		return b
	},
	read: func(w *World, b []byte) bool {
		if len(b)/12 > 1<<20 {
			return false
		}
		le := binary.LittleEndian
		rows := make([]LiveSetting, 0, len(b)/12)
		for ; len(b) > 0; b = b[12:] {
			rows = append(rows, LiveSetting{EntityID(le.Uint32(b)), int32(le.Uint32(b[4:])), int32(le.Uint32(b[8:]))})
		}
		if !w.validLive(rows, false) {
			return false
		}
		w.liveSettings = rows
		return true
	},
}
