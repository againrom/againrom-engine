package sim

import "againrom/pkg/rules"

func (u *ScriptUnits) Seconds() uint64 { return u.w.tick / rules.ScriptSecond }

func (u *ScriptUnits) Live(id uint32, field int32) (int32, bool) {
	fields := u.w.rules.LiveFields()
	if field < 0 || int(field) >= len(fields) {
		return 0, false
	}
	f := fields[field]
	if f.Hero {
		if _, ok := u.hero(id); !ok {
			return 0, false
		}
	}
	rows, globals := u.w.liveSettings, u.w.globals
	if u.picture {
		rows, globals = u.live, u.globals
	}
	if f.Global != 0 {
		return u.w.globalField(globals, f, field), true
	}
	return liveValue(rows, f, EntityID(id), field), true
}

type eventStore struct{ *ScriptUnits }

func (s eventStore) WriteLive(id uint32, field, value int32) bool {
	return s.w.scripted.inStep && s.w.writeLive(EntityID(id), field, value, false)
}

func (w *World) stateHero(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	return i >= 0 && w.permanentHero(&w.entities[i])
}

func (w *World) SetStateValue(actor EntityID, field, value int32) bool {
	return w.writeLive(actor, field, value, true)
}

func (w *World) writeLive(actor EntityID, field, value int32, stateOnly bool) bool {
	fields := w.rules.LiveFields()
	if field < 0 || int(field) >= len(fields) {
		return false
	}
	f := fields[field]
	if stateOnly && !f.State || value < f.Min || value > f.Max || f.Hero && !w.stateHero(actor) || !f.Hero && actor != 0 {
		return false
	}
	if f.Global != 0 {
		if !w.holdsGlobal(f) {
			return false
		}
		w.setGlobal(f.Global, value)
		return true
	}
	w.setLive(actor, field, value)
	return true
}
