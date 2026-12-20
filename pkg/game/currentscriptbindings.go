package game

import (
	"fmt"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Party roles arrive after ordinary actor admission and identity relocation.
// Use their exact current IDs to complete the authored role references; a
// reference already resolved by ordinary LOAD keeps its own endpoint.
func restoreCurrentScriptBindings(ms *Mission, table *mapload.Table) error {
	if ms.Map == nil || ms.World.Script() == nil || len(ms.Party) == 0 {
		return nil
	}
	if len(ms.Party) != len(ms.Start.IDs) {
		return fmt.Errorf("current script party has incomplete entity bindings")
	}
	refs := campaignScriptPartyRefs(ms.Map, table, ms.Party, func(i int) sim.EntityID { return ms.Start.IDs[i] }, loadedPlacedHeroes(ms, table))
	roles, err := currentScriptRolesProgram(ms.World, ms.Map, refs, tableFiles(table).scriptCompiler.Compile)
	if err != nil {
		return err
	}
	if err := restoreCurrentScriptRoles(ms.World, roles); err != nil {
		return err
	}
	return restoreMission40CompanionObjective(ms)
}

// loadedPlacedHeroes is the named placements the restore arm's scan reaches
// after the party (TRIG-HEROBIND-077): each one bound to the single loaded
// actor carrying its unit id. A placement no loaded actor carries, or two
// carry, is not scanned.
func loadedPlacedHeroes(ms *Mission, table *mapload.Table) []heroScanActor {
	placed := mapload.PlacedHeroes(ms.Map, table, ms.Party, ms.Number)
	if len(placed) == 0 || ms.World == nil {
		return nil
	}
	ids := map[uint16]sim.EntityID{}
	shared := map[uint16]bool{}
	for _, e := range ms.World.EntityView() {
		if e.MapUnitID == 0 {
			continue
		}
		if _, seen := ids[e.MapUnitID]; seen {
			shared[e.MapUnitID] = true
		}
		ids[e.MapUnitID] = e.ID
	}
	var out []heroScanActor
	for _, p := range placed {
		if id, ok := ids[p.UnitID]; ok && !shared[p.UnitID] {
			out = append(out, heroScanActor{ID: id, Traits: p.Traits})
		}
	}
	return out
}

// currentScriptRolesProgram compiles refs in the shape of the world's program.
// A program saved before unbuilt role nodes were omitted built every node, so
// when the roster's shape does not match it the roles are compiled that way.
func currentScriptRolesProgram(w *sim.World, m *alm.Map, refs mapload.ScriptRefs,
	compile func(*alm.Map, mapload.ScriptRefs) (*sim.Script, mapload.ScriptReport, error)) (*sim.Script, error) {
	roles, _, err := compile(m, refs)
	if err != nil || !refs.Roster || roles == nil {
		return roles, err
	}
	current := w.Script()
	if current == nil || len(current.Checks()) == len(roles.Checks()) && len(current.Instants()) == len(roles.Instants()) {
		return roles, nil
	}
	refs.Roster = false
	roles, _, err = compile(m, refs)
	return roles, err
}

func restoreMission40CompanionObjective(ms *Mission) error {
	if ms == nil || ms.Number != 40 || ms.World == nil || ms.World.Script() == nil || !ms.World.RestoresCompanionObjective() {
		return nil
	}
	for i, member := range ms.Party {
		if !member.Membership().Matches(mapload.CompanionMember, 22) && member.ID != "npc:22" {
			continue
		}
		if i >= len(ms.Start.IDs) {
			return fmt.Errorf("mission 40 companion lacks a runtime identity")
		}
		unit := ms.Start.IDs[i]
		current := ms.World.Script()
		for _, check := range current.Checks() {
			if check.Op != sim.ScriptCheckVIP {
				continue
			}
			if check.HasUnit && check.Unit == unit {
				return nil
			}
			return fmt.Errorf("mission 40 companion objective names a different unit")
		}
		next, err := current.WithVIP(unit)
		if err != nil {
			return err
		}
		return ms.World.RestoreScriptProgram(next)
	}
	return nil
}

func restoreCurrentScriptRoles(w *sim.World, roles *sim.Script) error {
	current := w.Script()
	if current == nil || roles == nil || current.Dialect() != roles.Dialect() || current.Extended() != roles.Extended() ||
		current.Variables() != roles.Variables() || !sim.EqualTriggers(current.Triggers(), roles.Triggers()) {
		return nil
	}
	checks, instants := current.Checks(), current.Instants()
	roleChecks, roleInstants := roles.Checks(), roles.Instants()
	if len(checks) != len(roleChecks) || len(instants) != len(roleInstants) {
		return nil
	}
	changed := false
	fill := func(id *sim.EntityID, present *bool, role sim.EntityID, hasRole bool) {
		if !*present && hasRole {
			*id, *present, changed = role, true, true
		}
	}
	for i, role := range roleChecks {
		c := &checks[i]
		shape := role
		shape.Unit, shape.HasUnit, shape.Unit2, shape.HasUnit2 = c.Unit, c.HasUnit, c.Unit2, c.HasUnit2
		shape.Structure, shape.HasStructure = c.Structure, c.HasStructure
		if shape != *c {
			return nil
		}
		fill(&c.Unit, &c.HasUnit, role.Unit, role.HasUnit)
		fill(&c.Unit2, &c.HasUnit2, role.Unit2, role.HasUnit2)
	}
	for i, role := range roleInstants {
		in := &instants[i]
		shape := role
		shape.Unit, shape.HasUnit, shape.Unit2, shape.HasUnit2 = in.Unit, in.HasUnit, in.Unit2, in.HasUnit2
		shape.Structure, shape.HasStructure = in.Structure, in.HasStructure
		// A form older than the source slot loads slot 0; it keeps it.
		shape.Slot = in.Slot
		if shape != *in {
			return nil
		}
		fill(&in.Unit, &in.HasUnit, role.Unit, role.HasUnit)
		fill(&in.Unit2, &in.HasUnit2, role.Unit2, role.HasUnit2)
	}
	if !changed {
		return nil
	}
	next, err := current.Recompile(checks, instants, current.Triggers())
	if err != nil {
		return err
	}
	if !w.RestoreScriptBindings(current, next) {
		return fmt.Errorf("current script role completion changed non-binding state")
	}
	return nil
}
