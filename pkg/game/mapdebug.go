package game

import (
	"image"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// mapDebugSource reads the running world for the debug mode of the map. It
// holds no world, so it answers about the one mw holds when asked.
type mapDebugSource struct {
	mw      *mapWorld
	orders  []sim.UnitOrder
	scripts map[uint32]uint32
	// areas are the triggers' areas of program, areasAt where they come from.
	areas   []ui.MapTriggerArea
	areasAt []triggerAreaAt
	program *sim.Script
}

// triggerAreaAt is one area as the map gives it and its condition in the
// program the world runs; found is false where its trigger is not the map's.
type triggerAreaAt struct {
	area  mapload.ScriptArea
	check mapload.AreaCondition
	found bool
}

// Stamp changes with the world's tick and with the orders it has not taken.
func (s *mapDebugSource) Stamp() uint64 {
	const prime = 1099511628211
	h := s.mw.world.Tick() + 1
	mix := func(v uint64) { h = (h ^ v) * prime }
	add := func(cmds []sim.Command) {
		for i := range cmds {
			c := &cmds[i]
			mix(uint64(c.Kind)<<32 | uint64(c.Entity))
			mix(uint64(uint32(c.X))<<32 | uint64(uint32(c.Y)))
			mix(uint64(c.Spell))
		}
	}
	add(s.mw.pending)
	for _, ignored := range s.mw.pendingIgnored {
		if ignored {
			mix(1)
		}
	}
	if l := s.mw.lockstep; l != nil {
		mix(l.nextTurn)
		mix(l.sent)
		add(l.unsent.Commands)
	}
	return h
}

func (s *mapDebugSource) Network() bool { return s.mw.lockstep != nil }

func (s *mapDebugSource) Allowed() bool { return s.mw.lockstep == nil || s.mw.netMapDebug }

func (s *mapDebugSource) Undetected() []ui.MapEntity {
	if s.Network() {
		return nil
	}
	return s.mw.undetected
}

func (s *mapDebugSource) Order(id uint32) (o ui.MapUnitOrder, cell image.Point, ok bool) {
	s.orders = s.mw.world.UnitOrders(sim.EntityID(id), s.orders[:0])
	e, held := s.mw.world.Entity(sim.EntityID(id))
	if len(s.orders) == 0 || !held {
		return ui.MapUnitOrder{}, image.Point{}, false
	}
	return mapOrderOf(s.orders[0]), image.Pt(int(e.X), int(e.Y)), true
}

func (s *mapDebugSource) Unit(id uint32) (ui.MapUnitDebug, bool) {
	r, ok := s.mw.world.UnitReadout(sim.EntityID(id))
	if !ok {
		return ui.MapUnitDebug{}, false
	}
	u := ui.MapUnitDebug{Phase: string(r.Phase), Left: int(r.Left), Wait: string(r.Wait), WaitCount: int(r.WaitCount),
		Programme: string(r.Programme), Script: uint32(r.MapUnitID), Group: r.Group, Placed: r.Placed,
		Cell: image.Pt(int(r.X), int(r.Y)), Second: image.Pt(int(r.HeldX), int(r.HeldY)), Held: r.Held,
		From: image.Pt(int(r.FromX), int(r.FromY)), Stepping: r.Stepping, Heading: r.Heading,
		Sight: int(r.Sight), Reach: int(r.Reach)}
	for _, o := range r.Orders {
		u.Orders = append(u.Orders, mapOrderOf(o))
	}
	for _, c := range s.mw.ordersNotCarried() {
		if c.Entity != sim.EntityID(id) {
			continue
		}
		if o, ordered := s.mw.world.CommandOrder(c); ordered {
			sent := mapOrderOf(o)
			sent.Sent = true
			u.Orders = append(u.Orders, sent)
		}
	}
	return u, true
}

func mapOrderOf(o sim.UnitOrder) ui.MapUnitOrder {
	out := ui.MapUnitOrder{Order: string(o.Order), Cell: image.Pt(int(o.X), int(o.Y)), HasCell: o.Goal != sim.GoalNone, Spell: uint32(o.Spell)}
	switch o.Goal {
	case sim.GoalUnit:
		out.Goal = ui.InspectionSubject{Kind: ui.InspectionUnit, ID: o.ID}
	case sim.GoalStructure:
		out.Goal = ui.InspectionSubject{Kind: ui.InspectionStructure, ID: o.ID}
	}
	return out
}

// StructureScript is the number a script names building id by.
func (s *mapDebugSource) StructureScript(id uint32) (uint32, bool) {
	if s.scripts == nil {
		s.scripts = map[uint32]uint32{}
		if m := s.mw.mission; m != nil && m.state != nil {
			for _, at := range mapload.ScriptStructures(m.state.Map) {
				s.scripts[uint32(at)] = mapload.StructureKey(m.state.Map.Objects[at])
			}
		}
	}
	word, ok := s.scripts[id]
	return word, ok
}

// Areas are the boxes and squares of the triggers' conditions as they stand
// now. The map gives them once a mission; a square round a unit follows it,
// and has no cells while the unit is dead or away.
func (s *mapDebugSource) Areas() []ui.MapTriggerArea {
	w, m := s.mw.world, s.mw.mission
	if s.Network() || m == nil || m.state == nil || w.Script() == nil {
		return nil
	}
	if w.Script() != s.program {
		s.readAreas(w.Script(), m)
	}
	bounds := image.Rect(0, 0, m.state.Map.Width, m.state.Map.Height)
	for k := range s.areas {
		a, at := &s.areas[k], &s.areasAt[k]
		if at.found {
			r := w.TriggerReadout(at.check.Trigger)
			a.Once, a.Fired, a.Skipped = r.Once, r.Fired, r.Skipped
		}
		if !at.area.RoundUnit() {
			continue
		}
		a.Cells = image.Rectangle{}
		if e, ok := w.Entity(at.check.Unit); at.check.HasUnit && ok && e.Alive() && !e.OffMap {
			a.Cells = at.area.Round(image.Pt(int(e.X), int(e.Y)), bounds).Rect
		}
	}
	return s.areas
}

func (s *mapDebugSource) readAreas(program *sim.Script, m *missionNotices) {
	s.program, s.areas, s.areasAt = program, nil, nil
	sc, err := m.state.Map.Script()
	if err != nil {
		return
	}
	triggers, checks := program.Triggers(), program.Checks()
	for _, a := range mapload.ScriptConditionAreas(m.state.Map, sc, tableDialect(m.table).Profile().Ops) {
		at := triggerAreaAt{area: a}
		at.check, at.found = mapload.ConditionOf(a, sc, triggers, checks)
		s.areasAt = append(s.areasAt, at)
		s.areas = append(s.areas, ui.MapTriggerArea{Trigger: a.Trigger, Name: s.mw.view.EngineBytes(ui.TriggerTitle(a.Trigger, sc.Triggers[a.Trigger].Name)),
			Cells: a.Rect, Told: at.found})
	}
}

// AreaHolds reports whether the condition of area k held on the last check of
// the triggers; told is false where the program has no such check.
func (s *mapDebugSource) AreaHolds(k int) (holds, told bool) {
	if k < 0 || k >= len(s.areasAt) || !s.areasAt[k].check.Checked {
		return false, false
	}
	return s.mw.world.ConditionHolds(s.areasAt[k].check.Pair), true
}

func (s *mapDebugSource) Sack(cell image.Point) (items int, gold int64, ok bool) {
	return s.mw.world.SackContents(int32(cell.X), int32(cell.Y))
}
