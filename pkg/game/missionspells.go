package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// currentMissionSpells are the lying areas and the flying spells the mission
// itself cast. The records hold each as the original does, and a LOAD plays
// such a record as the original's own effect; the caster, the power and the
// phase of ours have no field there.
type currentMissionSpells struct {
	Areas      []currentMissionArea     `json:",omitempty"`
	Deliveries []currentMissionDelivery `json:",omitempty"`
	Form       sim.EffectForm
}

// currentMissionArea is an area by the Token Identity of its record. The
// Caster in it is the key of the unit's record.
type currentMissionArea struct {
	Key    uint32
	Policy sim.CurrentAreaPolicy
}

// currentMissionDelivery is a flying spell, as currentMissionArea.
type currentMissionDelivery struct {
	Key    uint32
	Policy sim.CurrentDeliveryPolicy
}

// missionSpells are the rows of w's own effects, which held names in doc; nil
// where there is none, or where out lacks the record of one.
func missionSpells(w *sim.World, doc, out *sav.DocumentData, held *currentActionData, keys map[sim.EntityID]uint32) *currentMissionSpells {
	if len(held.NativeAreas)+len(held.NativeDeliveries) == 0 {
		return nil
	}
	roots := map[uint32]bool{}
	if out.World != nil {
		for _, at := range out.World.Effects {
			key, _ := savedStructureValue(&out.Objects[at-1], "Identity")
			roots[key] = key != 0
		}
	}
	recordOf := func(object archiveIndex) (key uint32, ok bool) {
		if object != 0 && int(object) <= len(doc.Objects) {
			key, _ = savedStructureValue(&doc.Objects[object-1], "Identity")
		}
		return key, roots[key]
	}
	unit := func(id sim.EntityID, held bool) (sim.EntityID, bool) {
		if !held || keys[id] == 0 {
			return 0, false
		}
		return sim.EntityID(keys[id]), true
	}
	s := &currentMissionSpells{Form: w.EffectForm()}
	for _, a := range held.NativeAreas {
		key, ok := recordOf(a.Object)
		if !ok {
			return nil
		}
		p := a.Policy
		p.Caster, p.HasCaster = unit(p.Caster, p.HasCaster)
		s.Areas = append(s.Areas, currentMissionArea{Key: key, Policy: p})
	}
	for _, d := range held.NativeDeliveries {
		key, ok := recordOf(d.Object)
		if !ok {
			return nil
		}
		p := d.Policy
		p.Caster, p.HasCaster = unit(p.Caster, p.HasCaster)
		if p.MissingTarget != nil {
			gone := sim.DetachedProjectileTarget
			p.MissingTarget = &gone
		}
		s.Deliveries = append(s.Deliveries, currentMissionDelivery{Key: key, Policy: p})
	}
	return s
}

// restore makes the effects s names the World's own again and gives the family
// of the effects that stay the records', nil when none does. The state is not
// changed.
func (s *currentMissionSpells) restore(w *sim.World, state *SnapshotSAVDocument, units missionUnits) (*SnapshotSAVDocument, error) {
	view, err := cloneLoadedEffects(state.LoadedEffects)
	if err != nil {
		return nil, err
	}
	if view == nil {
		return nil, fmt.Errorf("the records hold no effect")
	}
	records := map[uint32]archiveIndex{}
	for _, at := range view.Document.World.Effects {
		key, _ := savedStructureValue(&view.Document.Objects[at-1], "Identity")
		records[key] = at
	}
	object := func(key uint32) (archiveIndex, error) {
		at := records[key]
		if at == 0 || key == 0 {
			return 0, fmt.Errorf("no effect has the key %#x", key)
		}
		return at, nil
	}
	// A caster may be a body. One that is gone leaves his effect without a
	// caster.
	caster := func(id sim.EntityID, held bool) (sim.EntityID, bool) {
		if !held {
			return 0, false
		}
		return units.unit(uint32(id))
	}
	var areas []currentNativeArea
	for _, row := range s.Areas {
		at, err := object(row.Key)
		if err != nil {
			leftOutMissionRow(err)
			continue
		}
		row.Policy.Caster, row.Policy.HasCaster = caster(row.Policy.Caster, row.Policy.HasCaster)
		areas = append(areas, currentNativeArea{Object: at, Policy: row.Policy})
	}
	var deliveries []currentNativeDelivery
	for _, row := range s.Deliveries {
		at, err := object(row.Key)
		if err != nil {
			leftOutMissionRow(err)
			continue
		}
		row.Policy.Caster, row.Policy.HasCaster = caster(row.Policy.Caster, row.Policy.HasCaster)
		deliveries = append(deliveries, currentNativeDelivery{Object: at, Policy: row.Policy})
	}
	draft := &Mission{World: w, savedDocument: view}
	if areas, err = restoreCurrentAreas(draft, areas, deliveries); err != nil {
		return nil, err
	}
	if err := restoreCurrentSpellDeliveries(draft, deliveries); err != nil {
		return nil, err
	}
	var own []archiveIndex
	for _, row := range areas {
		own = append(own, row.Object)
	}
	for _, row := range deliveries {
		own = append(own, row.Object)
	}
	meta := view.WorldEffects
	// The effects of a loaded save that still run have no row. Without a graph
	// they are areas of the table, as the World held them.
	form := s.Form
	form.Drivers = form.Drivers || len(meta.Areas)+len(meta.ProjectileIDs) != 0
	w.RestoreEffectForm(form)
	if !form.Graph {
		meta.SpellNodes = nil
	}
	if len(meta.SpellNodes)+len(meta.Areas)+len(meta.ProjectileIDs) == 0 {
		return nil, nil
	}
	view.Document.World.Effects = slices.DeleteFunc(view.Document.World.Effects, func(at archiveIndex) bool { return slices.Contains(own, at) })
	return loadedEffectFamily(view)
}
