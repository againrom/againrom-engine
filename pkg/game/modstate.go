package game

import (
	"fmt"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

func liveMember(p mapload.PartyMember, state bool) string {
	if !state {
		return p.ID
	}
	if !p.MainHero() {
		return ""
	}
	return registryKey(p)
}

func (*memberUnits) Seconds() uint64 { return 0 }

func (u *memberUnits) liveTarget(id uint32, field int32) (mapload.PartyMember, bool) {
	fields := mapload.TableRules(u.in.Table).LiveFields()
	if field >= 0 && int(field) < len(fields) {
		f := fields[field]
		if !f.Hero {
			return mapload.PartyMember{}, id == 0
		}
		if m, _ := u.member(id); m != nil && m.MainHero() && liveMember(*m, f.State) != "" {
			return *m, true
		}
	}
	return mapload.PartyMember{}, false
}

func (u *memberUnits) Live(id uint32, field int32) (int32, bool) {
	m, ok := u.liveTarget(id, field)
	if !ok {
		return 0, false
	}
	r := mapload.TableRules(u.in.Table)
	f := r.LiveFields()[field]
	if f.Mission && u.won != nil && int(field) < len(u.won.Rules().LiveFields()) {
		return u.won.LiveValue(0, field), true
	}
	return campaignValue(r, u.entry, u.globals, m, f), true
}

func (a townAct) Live(id uint32, field int32) (int32, bool) {
	return a.screen.memberUnits().Live(id, field)
}

func (a townAct) WriteLive(id uint32, field, value int32) bool {
	u := a.screen.memberUnits()
	m, ok := u.liveTarget(id, field)
	if !ok {
		return false
	}
	f := mapload.TableRules(u.in.Table).LiveFields()[field]
	return a.screen.sess.Town.setCampaignValue(m, f, value)
}

func (m *missionNotices) seatJoinedState(w *sim.World, first int) {
	if m.liveTown == nil || m.session() || first >= len(m.party) || first >= len(m.ids) {
		return
	}
	joined := m.liveTown.liveValues(w.Rules(), m.party[first:], m.ids[first:], true)
	if len(joined) == 0 {
		return
	}
	fields := w.Rules().LiveFields()
	held := map[sim.EntityID]bool{}
	for _, row := range w.LiveSettings() {
		if f := fields[row.Field]; f.State && f.Hero {
			held[row.Actor] = true
		}
	}
	for _, v := range joined {
		if !held[v.Actor] && !m.departed[v.Actor] {
			w.SetStateValue(v.Actor, v.Field, v.Value)
		}
	}
}

func (m *modMark) markEntries(store modStore[partySetting]) {
	m.Live = liveKind.mark(store)
	for id, rows := range m.Live {
		i := slices.IndexFunc(rows, func(v partySetting) bool { return v.state })
		if i >= 0 {
			if m.State == nil {
				m.State = make(map[string][]partySetting)
			}
			m.State[id], rows = rows[i:], rows[:i]
		}
		if len(rows) == 0 {
			delete(m.Live, id)
		} else {
			m.Live[id] = rows
		}
	}
}

func (m modMark) entries() (modStore[partySetting], error) {
	store, err := liveKind.unmark(m.Live)
	if err != nil {
		return nil, err
	}
	memory, err := liveKind.unmark(m.State)
	if err != nil {
		return nil, err
	}
	for _, rows := range memory {
		for i := range rows {
			rows[i].state = true
		}
	}
	if store == nil {
		return memory, nil
	}
	for id, rows := range memory {
		store[id] = append(store[id], rows...)
	}
	return store, nil
}

type currentState struct {
	Mod     string
	Actor   *sim.EntityID `json:",omitempty"`
	Mission bool          `json:",omitempty"`
	mod.SettingRecord
}

func (a *currentActionData) captureLive(w *sim.World) error {
	fields := w.Rules().LiveFields()
	for _, row := range w.LiveSettings() {
		if row.Field < 0 || int(row.Field) >= len(fields) {
			return fmt.Errorf("unknown live field")
		}
		f := fields[row.Field]
		if !f.State {
			a.LiveSettings = append(a.LiveSettings, row)
			continue
		}
		if row.Value < f.Min || row.Value > f.Max || row.Value == f.Default || !f.Hero && row.Actor != 0 {
			return fmt.Errorf("invalid mission state %s.%s", f.Mod, f.Key)
		}
		v := currentState{Mod: f.Mod, Mission: f.Mission, SettingRecord: liveRecord(f, row.Value)}
		if f.Hero {
			v.Actor = &row.Actor
		}
		a.State = append(a.State, v)
	}
	return nil
}

func (a *currentActionData) restoreLive(ms *Mission, actorIDs map[sim.EntityID]sim.EntityID) error {
	if len(a.LiveSettings) == 0 && len(a.State) == 0 {
		return nil
	}
	r := ms.World.Rules()
	fields := r.LiveFields()
	var rows []sim.LiveSetting
	add := func(row sim.LiveSetting) {
		if fields[row.Field].Hero {
			// The values of a hero whose body is gone go with him.
			actor, ok := actorIDs[row.Actor]
			if _, stands := ms.World.Entity(actor); !ok || !stands {
				return
			}
			row.Actor = actor
		}
		rows = append(rows, row)
	}
	for _, row := range a.LiveSettings {
		if row.Field < 0 || int(row.Field) >= len(fields) || fields[row.Field].State {
			return fmt.Errorf("unknown live setting")
		}
		add(row)
	}
	for _, v := range a.State {
		field, n, ok := recordField(r, v.Mod, v.SettingRecord, true, v.Actor != nil, v.Mission)
		if !ok {
			return fmt.Errorf("invalid mission state %s.%s", v.Mod, v.Key)
		}
		row := sim.LiveSetting{Field: field, Value: n}
		if v.Actor != nil {
			row.Actor = *v.Actor
		}
		add(row)
	}
	return ms.World.SeatLiveSettings(rows)
}
