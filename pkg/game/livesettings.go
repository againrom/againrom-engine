package game

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// partySetting is a value of the campaign entry. The record names a choice by
// its key, so the value outlives an edit of the mod.
type partySetting struct {
	state  bool
	Member string `json:"member,omitempty"`
	mod.SettingRecord
}

func liveRecord(f rules.LiveField, n int32) mod.SettingRecord {
	v := mod.Value{Kind: mod.KindInt, Int: int64(n)}
	if f.Boolean {
		v = mod.Value{Kind: mod.KindBool, Bool: n != 0}
	} else if len(f.Choices) > 0 {
		v = mod.Value{Kind: mod.KindChoice, Str: f.Choices[n]}
	}
	return mod.SettingValue{Key: f.Key, Value: v}.Record()
}

func compareEntry(a, b partySetting) int {
	if a.state != b.state {
		if a.state {
			return 1
		}
		return -1
	}
	if a.Member != b.Member {
		return cmp.Compare(a.Member, b.Member)
	}
	return cmp.Compare(a.Key, b.Key)
}

var liveKind = modKind[partySetting, partySetting]{
	noun: "live settings", limit: 1 << 20,
	keep:   func(rows []partySetting) []partySetting { return slices.Clone(rows) },
	toMark: func(s partySetting) partySetting { return s },
	fromList: func(id string, rows []partySetting) ([]partySetting, error) {
		for i, s := range rows {
			if s.Key == "" || i > 0 && compareEntry(rows[i-1], s) >= 0 {
				return nil, fmt.Errorf("unordered live settings of %s", id)
			}
		}
		return rows, nil
	},
	town:     func(t *Town) *modStore[partySetting] { return &t.liveEntry },
	snapshot: func(s *Snapshot) modStore[partySetting] { return s.liveEntry },
}

// entryField and recordField return slot -1 for an incompatible record.
// A default has a slot but needs no stored row, so the last result is false.
func entryField(r sim.Rules, id string, v partySetting) (int32, int32, bool) {
	return recordField(r, id, v.SettingRecord, v.state, v.Member != "", false)
}

func recordField(r sim.Rules, id string, v mod.SettingRecord, state, hero, mission bool) (int32, int32, bool) {
	for i, f := range r.LiveFields() {
		if f.Mod != id || f.Key != v.Key || f.Global != 0 || f.State != state || f.Hero != hero || f.Mission != mission {
			continue
		}
		val, err := v.Parse()
		if err != nil || v.Kind != liveRecord(f, f.Default).Kind {
			break
		}
		n := val.Int
		switch val.Kind {
		case mod.KindBool:
			if val.Bool {
				n = 1
			}
		case mod.KindChoice:
			n = int64(slices.Index(f.Choices, val.Str))
		}
		if n < int64(f.Min) || n > int64(f.Max) {
			break
		}
		return int32(i), int32(n), n != int64(f.Default)
	}
	return -1, 0, false
}

func checkEntry(store modStore[partySetting], r sim.Rules, changed bool, loss *modTownLoss) error {
	for _, id := range slices.Sorted(maps.Keys(store)) {
		loss.state(id)
		if loss.mods.off(id) {
			continue
		}
		rows := store[id]
		kept := rows[:0]
		for _, v := range rows {
			field, _, ok := entryField(r, id, v)
			if ok {
				kept = append(kept, v)
				continue
			}
			if !changed {
				return fmt.Errorf("invalid campaign setting %s.%s", id, v.Key)
			}
			if field < 0 {
				loss.add(resetSetting(id, v.Key))
			}
		}
		if len(kept) == 0 {
			delete(store, id)
		} else {
			store[id] = kept
		}
	}
	return nil
}

func seatLiveEntry(c carrierSeat) error {
	t := c.r.town
	if t == nil || len(t.liveEntry) == 0 || c.r.fill.local == localHuman {
		return nil
	}
	if c.mw != nil {
		m := c.mw.mission
		m.liveTown = t
		if c.r.fresh() {
			m.seatJoinedState(c.ms.World, m.entryCount)
		}
		return nil
	}
	if !c.r.fresh() {
		return nil
	}
	return c.ms.World.SeatLiveSettings(t.liveValues(c.ms.World.Rules(), c.ms.Party, c.ms.Start.IDs, false))
}

func (t *Town) liveValues(r sim.Rules, party []mapload.PartyMember, ids []sim.EntityID, joining bool) []sim.LiveSetting {
	var values []sim.LiveSetting
	for id, rows := range t.liveEntry {
		for _, v := range rows {
			if joining && (!v.state || v.Member == "") {
				continue
			}
			field, n, ok := entryField(r, id, v)
			if !ok {
				continue
			}
			var actor sim.EntityID
			if v.Member != "" {
				found := false
				for j, m := range party {
					if j < len(ids) && liveMember(m, v.state) == v.Member {
						actor, found = ids[j], true
						break
					}
				}
				if !found {
					continue
				}
			}
			values = append(values, sim.LiveSetting{Actor: actor, Field: field, Value: n})
		}
	}
	return values
}

func carryLiveEntry(c carrierTown) error {
	if c.w == nil || c.t == nil {
		return nil
	}
	fields := c.w.Rules().LiveFields()
	if len(fields) == 0 {
		return nil
	}
	values := c.w.LiveSettings()
	type memberKeys struct{ id, registry string }
	members := map[sim.EntityID]memberKeys{}
	for id, p := range c.roster {
		if p.MainHero() {
			keys := memberKeys{id: p.ID}
			if c.w.IsMainHero(id) || fellForGood(c.w, id) {
				keys.registry = registryKey(p)
			}
			members[id] = keys
		}
	}
	for _, row := range values {
		if f := fields[row.Field]; f.State && f.Hero {
			if p, ok := c.roster[row.Actor]; ok {
				members[row.Actor] = memberKeys{p.ID, liveMember(p, true)}
			}
		}
	}
	for i, p := range c.party {
		if i < len(c.ids) {
			members[c.ids[i]] = memberKeys{p.ID, liveMember(p, true)}
		}
	}
	present := map[string]bool{"": true}
	active := map[string]bool{"": true}
	for _, keys := range members {
		present[keys.id], active[keys.registry] = true, true
	}
	store := modStore[partySetting]{}
	for id, rows := range c.t.liveEntry {
		// The World holds no value of a mod that is off.
		off := !slices.ContainsFunc(fields, func(f rules.LiveField) bool { return f.Mod == id && f.Global == 0 })
		for _, v := range rows {
			if off || v.state && !active[v.Member] || !v.state && !present[v.Member] {
				store[id] = append(store[id], v)
			}
		}
	}
	for _, row := range values {
		f := fields[row.Field]
		if f.Mission {
			continue
		}
		v := partySetting{state: f.State, SettingRecord: liveRecord(f, row.Value)}
		if f.Hero {
			keys := members[row.Actor]
			v.Member = keys.id
			if f.State {
				v.Member = keys.registry
				if fellForGood(c.w, row.Actor) {
					continue
				}
			}
			if v.Member == "" {
				continue
			}
		}
		store[f.Mod] = append(store[f.Mod], v)
	}
	for _, rows := range store {
		slices.SortFunc(rows, compareEntry)
	}
	c.t.liveEntry = store
	return nil
}

func liveOption(s rules.LiveField, v int32) ui.LiveOption {
	return ui.LiveOption{Mod: s.Mod, Key: s.Key, Label: s.Label, Choices: s.ChoiceLabels,
		Boolean: s.Boolean, Min: int(s.Min), Max: int(s.Max), Default: int(s.Default), Value: int(v)}
}

func (f *FrontEnd) liveOptions(hero bool, actor uint32) []ui.LiveOption {
	mw := f.live
	return mw.liveOptions(hero, actor, func() bool { return f.live == mw })
}

func (mw *mapWorld) liveOptions(hero bool, actor uint32, active func() bool) []ui.LiveOption {
	if mw == nil || mw.world == nil || len(mw.world.Rules().LiveFields()) == 0 {
		return nil
	}
	w := mw.world
	id := sim.EntityID(actor)
	if hero && !w.LiveHero(id) {
		return nil
	}
	var out []ui.LiveOption
	for i, s := range w.Rules().LiveFields() {
		if s.State || s.Hero != hero {
			continue
		}
		field := int32(i)
		order := func(v int32) sim.Command {
			if hero {
				return sim.SetHeroSetting(mw.localSlot, id, field, v)
			}
			return sim.SetModSetting(mw.localSlot, field, v)
		}
		v := w.LiveValue(id, field)
		cmd := order(v)
		row := liveOption(s, v)
		if w.MaySetLive(cmd) {
			row.Set = func(n int) {
				c := order(int32(n))
				if active() && w.MaySetLive(c) {
					mw.pending = append(mw.pending, c)
				}
			}
		}
		preview := func(commands []sim.Command, _ []bool) {
			for _, c := range commands {
				if c.Kind == cmd.Kind && c.Entity == cmd.Entity && c.Player == cmd.Player && c.X == field && w.MaySetLive(c) {
					row.Value, row.Pending = int(c.Y), true
				}
			}
		}
		mw.eachQueued(preview)
		out = append(out, row)
	}
	return out
}
