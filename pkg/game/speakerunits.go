package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/namefold"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

// A MOD'S RECORD BOUND TO A UNIT SHOWS THAT UNIT. The record names one unit of
// one map of its mod by the unit's script number; on that map the dialogue
// draws the unit itself and never runs the record through the speaker search,
// so two units the search cannot tell apart are each their own speaker. A
// row of the map's own speakers record is such a record of that map. No
// record of the install is bound, and the search over the install's records
// is unchanged.

// speakerMap is the map a speaker resolution stands on, as a mod names it:
// the mod's id and the map's path in the mod. The zero value names no map of a
// mod, so no bound record is on it.
type speakerMap struct{ mod, path string }

// holds reports whether u is a unit of this map. A unit the open map's own
// speakers record names is always one: the record rides in the map.
func (m speakerMap) holds(u data.NPCUnit) bool {
	if u.Mod == "" {
		return u.Bound()
	}
	return m.mod != "" && u.Mod == m.mod && namefold.ModTree(u.Map) == namefold.ModTree(m.path)
}

// missionSpeakerMap is the map of the mods' mission number n: the mod and map
// path of the mission row that gives that number a map of its own.
func missionSpeakerMap(t *mapload.Table, n int) speakerMap {
	if t == nil {
		return speakerMap{}
	}
	for _, m := range t.Mods.Missions.Missions {
		if m.Number == n && m.Map != "" {
			return speakerMap{mod: m.Mod, path: m.Map}
		}
	}
	return speakerMap{}
}

// speakerPlacement is one placement a bound record can name, as its map
// states it: a person's figure with no worn item, or a creature's class and
// tier.
type speakerPlacement struct {
	person bool
	fig    figureID
	class  int32
	tier   int
	// alive is whether the world holds the person id alive.
	alive bool
	id    sim.EntityID
}

// speakerUnits are the units of one map a bound record can name, by script
// number, and the world's answer to which entity each is, dead or alive.
type speakerUnits struct {
	here   speakerMap
	placed map[int32]speakerPlacement
	held   func(script uint16) (sim.EntityID, bool)
	// living is whether a held unit is alive. The cast's gate is wider: a body
	// that has only fallen answers a record's search (DLG-PARTY-087).
	living func(sim.EntityID) bool
}

// newSpeakerUnits is the placements of m, as the mission opens it, that hold
// a script number no other placement holds. A person stands in his figure as
// the speaker search would draw him; a creature in its Units row's class at
// its placement's tier.
func newSpeakerUnits(here speakerMap, m *alm.Map, t *mapload.Table, held func(uint16) (sim.EntityID, bool), living func(sim.EntityID) bool) *speakerUnits {
	out := &speakerUnits{here: here, placed: map[int32]speakerPlacement{}, held: held, living: living}
	if m == nil || t == nil {
		return out
	}
	persons := map[int]speakerActor{}
	for _, a := range entitySpeakers(m, t) {
		persons[int(a.id)] = a
	}
	count := map[uint16]int{}
	for _, u := range m.Units {
		count[u.UnitID]++
	}
	for i, u := range m.Units {
		if u.UnitID == 0 || count[u.UnitID] != 1 {
			continue
		}
		if a, ok := persons[i]; ok {
			out.placed[int32(u.UnitID)] = speakerPlacement{person: true, fig: a.figure()}
			continue
		}
		if class, tier, ok := placedCreature(u, t); ok {
			out.placed[int32(u.UnitID)] = speakerPlacement{class: class, tier: tier}
		}
	}
	return out
}

// namedUnitValues adds to named each script unit a condition names: a value
// whose type is mapload.ScriptUnit and which is not 0.
func namedUnitValues(named map[uint32]bool, types, values []uint32) {
	for i, v := range values {
		if v != 0 && types[i] == mapload.ScriptUnit {
			named[v] = true
		}
	}
}

// triggerNamedUnits are the script units named by the conditions of the
// triggers of s that pass.
func triggerNamedUnits(s alm.Script, pass func(alm.ScriptTrigger) bool) map[uint32]bool {
	conditions := make(map[uint32]alm.ScriptNode, len(s.Conditions))
	for _, c := range s.Conditions {
		conditions[c.ID] = c
	}
	named := map[uint32]bool{}
	for _, t := range s.Triggers {
		if !pass(t) {
			continue
		}
		for _, id := range slices.Concat(t.Left, t.Right) {
			if id != 0 {
				c := conditions[id]
				namedUnitValues(named, c.Type[:], c.Value[:])
			}
		}
	}
	return named
}

// messageUnits are the script numbers of the units the conditions name in the
// triggers that send message event: whom the message is about.
func (ms *Mission) messageUnits(event int32) map[uint32]bool {
	if ms == nil || ms.Map == nil {
		return nil
	}
	s, err := ms.Map.Script()
	if err != nil {
		return nil
	}
	sends := map[uint32]bool{}
	for _, a := range s.Actions {
		if !scriptprofile.SendsMessage(a.Opcode) {
			continue
		}
		at := int32(a.Value[0])
		if s.Extended && scriptprofile.InteractiveDialogue(a.Opcode, int32(a.Value[1])) {
			at = mapload.InteractiveEvent(slices.Index(ms.Dialogues, a.Label))
		}
		sends[a.ID] = at == event
	}
	return triggerNamedUnits(s, func(t alm.ScriptTrigger) bool {
		return slices.ContainsFunc(t.Acts, func(id uint32) bool { return id != 0 && sends[id] })
	})
}

// messageNames reports whether the trigger of the open message names unit id.
func (mw *mapWorld) messageNames(id sim.EntityID) bool {
	if mw.mission == nil || len(mw.mission.named) == 0 {
		return false
	}
	e, ok := mw.world.Entity(id)
	return ok && e.MapUnitID != 0 && mw.mission.named[uint32(e.MapUnitID)]
}

// authoredMap is the mission's map with every placement its mod states, so a
// unit gone from the world is the same placement before a save and after the
// LOAD that withdrew it.
func (ms *Mission) authoredMap() *alm.Map {
	if ms.Map == nil || ms.authoredUnits == nil {
		return ms.Map
	}
	m := *ms.Map
	m.Units = ms.authoredUnits
	return &m
}

// placedCreature is the class and tier of a placement resolved down the Units
// rows, the class the world builder gives the creature.
func placedCreature(u alm.Unit, t *mapload.Table) (int32, int, bool) {
	if t.Units == nil {
		return 0, 0, false
	}
	r := mapload.Resolve(u, t)
	if r.Arm != mapload.ArmUnits || !r.Found() || r.Index >= t.Units.Len() {
		return 0, 0, false
	}
	d, err := data.NewUnitDef(t.Units.EntryName(r.Index), t.Units.EntryParams(r.Index))
	if err != nil {
		return 0, 0, false
	}
	tier, _ := placementTier(u, t)
	return d.TypeID, tier, true
}

// unit is what a record bound to u shows: the placement, and the worn set
// the world holds for the unit now. While the unit is alive a person stands
// in his live figure and wears what he wears; dead, or gone from the map, he
// stands in his placement's figure with nothing worn. The doll a trigger gave
// him stands for that figure while the world holds him, dead or alive. False
// when u is no unit of this map.
func (c speakerCast) unit(u data.NPCUnit) (speakerPlacement, data.Equipment, bool) {
	var eq data.Equipment
	if c.units == nil || !c.units.here.holds(u) {
		return speakerPlacement{}, eq, false
	}
	p, ok := c.units.placed[u.Script]
	if !ok {
		return p, eq, false
	}
	if !p.person || c.units.held == nil || u.Script < 1 || u.Script > 0xffff {
		return p, eq, true
	}
	if id, held := c.units.held(uint16(u.Script)); held {
		if c.units.living == nil || c.units.living(id) {
			if a, ok := c.actor(id); ok {
				p.fig = a.figure()
			}
			if c.worn != nil {
				eq = c.worn(id)
			}
			p.alive, p.id = true, id
		}
		p.fig = c.drawnAs(id, p.fig)
	}
	return p, eq, true
}

// entityLiving is whether the world holds id alive.
func (mw *mapWorld) entityLiving(id sim.EntityID) bool { return mw.world.EntityAlive(id) }

// unitEntity is the entity placed as the unit of script number script: the
// live one, or a dead one the world still holds.
func (mw *mapWorld) unitEntity(script uint16) (sim.EntityID, bool) {
	dead, held := sim.EntityID(0), false
	for _, e := range mw.world.EntityView() {
		if e.MapUnitID != script {
			continue
		}
		if e.Alive() {
			return e.ID, true
		}
		dead, held = e.ID, true
	}
	return dead, held
}
