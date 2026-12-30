package sim

import (
	"maps"
	"slices"
)

// ProjectileOwner is the slot of the caster of a carried projectile, by which
// the map draws it.
type ProjectileOwner struct {
	ID    uint16
	Owner uint32
}

// ProjectileOwners are the owners of w's projectiles but for slot 0, which a
// LOAD gives each of them.
func (w *World) ProjectileOwners() (out []ProjectileOwner) {
	if w.savedWorldEffects == nil {
		return nil
	}
	for _, d := range w.savedWorldEffects.Projectiles {
		if d.Owner != 0 {
			out = append(out, ProjectileOwner{ID: d.ID, Owner: d.Owner})
		}
	}
	return out
}

// SetProjectileOwners gives the projectiles that rows name their owners.
func (w *World) SetProjectileOwners(rows []ProjectileOwner) {
	if w.savedWorldEffects == nil || len(rows) == 0 {
		return
	}
	next := cloneSavedWorldEffects(w.savedWorldEffects)
	for _, row := range rows {
		for i := range next.Projectiles {
			if next.Projectiles[i].ID == row.ID {
				next.Projectiles[i].Owner = row.Owner
			}
		}
	}
	w.savedWorldEffects = next
}

// IdleMarks are the marks of a World that decide nothing at its tick, so its
// byte form leaves them out: the owners of the projectiles, the Bless marks
// that pause no support level any more, and the units whose stood-down walk
// has another state word or another order of the Group now.
type IdleMarks struct {
	Owners    []ProjectileOwner
	Blessed   map[EntityID]uint64
	StoodDown []EntityID
}

// IdleMarks are the marks of w its byte form leaves out.
func (w *World) IdleMarks() IdleMarks {
	m := IdleMarks{Owners: w.ProjectileOwners()}
	for i := range w.entities {
		if e := &w.entities[i]; e.blessPrepared != 0 && !w.blessPaused(i) {
			if m.Blessed == nil {
				m.Blessed = map[EntityID]uint64{}
			}
			m.Blessed[e.ID] = e.blessPrepared
		}
		if o := w.savedOrder(w.entities[i].ID); o != nil && o.stoodDown && !w.savedGroups.atStandDown(o) {
			m.StoodDown = append(m.StoodDown, o.Entity)
		}
	}
	return m
}

// SetIdleMarks puts back what IdleMarks gave.
func (w *World) SetIdleMarks(m IdleMarks) {
	w.SetProjectileOwners(m.Owners)
	if len(m.Blessed) != 0 {
		w.entities = slices.Clone(w.entities)
		for _, id := range slices.Sorted(maps.Keys(m.Blessed)) {
			if i := indexOfEntity(w.entities, id); i >= 0 {
				w.entities[i].blessPrepared = m.Blessed[id]
			}
		}
	}
	if len(m.StoodDown) != 0 {
		w.savedGroups = cloneSavedGroups(w.savedGroups)
		for _, id := range m.StoodDown {
			if o := w.savedOrder(id); o != nil {
				o.stoodDown = true
			}
		}
	}
}
