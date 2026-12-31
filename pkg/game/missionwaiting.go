package game

import (
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// missionWaiting is what waits beside the World of a mission for time to go on.
// No record of a save holds any of it. A unit in it is the key of its record in
// the file, and the unit itself once a LOAD has it.
type missionWaiting struct {
	// Orders are the commands given and not yet carried out, as in a pause.
	// The mark of a thing in them is the one without its number. Key 0 is a
	// unit or a target that is gone, for a kind the World resolves itself.
	Orders []sim.Command `json:",omitempty"`
	// Weapons are the pairs the units held before their last weapon swap.
	Weapons []weaponMemoryRow `json:",omitempty"`
	// Notices are the mission's events behind the window that stands open.
	Notices []int32 `json:",omitempty"`
}

// noUnit is the number of a unit that is gone.
const noUnit = ^sim.EntityID(0)

// missionWaitingOf is what held, the engine document's state of the mission,
// has waiting, nil for nothing. Every row names its units by keys.
func missionWaitingOf(w *sim.World, held *currentActionData, keys map[sim.EntityID]uint32) *missionWaiting {
	key := func(id sim.EntityID) (sim.EntityID, bool) { return sim.EntityID(keys[id]), keys[id] != 0 }
	out := missionWaiting{Notices: slices.Clone(held.PendingMessages)}
	if held.Pending != nil {
		for _, p := range held.Pending.Commands {
			// An ignored one named what an earlier LOAD did not find.
			if !p.Ignored {
				out.Orders = append(out.Orders, w.LooseCommand(p.Command))
			}
		}
		out.Orders = ordersBy(out.Orders, key, 0)
	}
	weapons, err := decodeWeaponMemory(held)
	if err != nil {
		leftOutMissionRow(err)
	}
	for _, r := range weapons {
		if to, ok := key(r.Unit); ok {
			r.Unit = to
			out.Weapons = append(out.Weapons, r)
		}
	}
	if len(out.Orders)+len(out.Weapons)+len(out.Notices) == 0 {
		return nil
	}
	return &out
}

// ordersBy are the orders with each unit under the name to gives it, and gone
// for one without. An order of one unit whose unit or target is gone is left
// out, as a LOAD of the engine document ignores it. A building has one number
// in the World saved and in the one loaded.
func ordersBy(orders []sim.Command, to func(sim.EntityID) (sim.EntityID, bool), gone sim.EntityID) (out []sim.Command) {
	for _, c := range orders {
		cl := sim.CommandClassOf(c.Kind)
		if !cl.Pending {
			leftOutMissionRow(fmt.Errorf("no order of kind %d waits", c.Kind))
			continue
		}
		fits := true
		name := func(id sim.EntityID) sim.EntityID {
			next, ok := to(id)
			if !ok {
				fits, next = fits && sim.ListsUnits(c.Kind), gone
			}
			return next
		}
		if cl.NamesActor(c) {
			c.Entity = name(c.Entity)
		}
		if target, structure := cl.TargetBinding(); target && !structure {
			c.X = int32(uint32(name(sim.EntityID(uint32(c.X)))))
		}
		if !fits {
			leftOutMissionRow(fmt.Errorf("an order of kind %d names a unit without a record", c.Kind))
			continue
		}
		out = append(out, c)
	}
	return out
}

// by is m with the units of a LOAD in the place of their keys.
func (m *missionWaiting) by(units missionUnits) *missionWaiting {
	if m == nil {
		return nil
	}
	unit := func(key sim.EntityID) (sim.EntityID, bool) { return units.unit(uint32(key)) }
	out := missionWaiting{Orders: ordersBy(m.Orders, unit, noUnit), Notices: slices.Clone(m.Notices)}
	for _, r := range m.Weapons {
		if id, ok := unit(r.Unit); ok {
			r.Unit = id
			out.Weapons = append(out.Weapons, r)
		}
	}
	return &out
}

// takeWaiting gives the driver what waited in the file. A group order's tag
// tells one order's units from another's inside the queue, so the next tag
// follows the last one there.
func (mw *mapWorld) takeWaiting(m *missionWaiting) {
	if m == nil {
		return
	}
	mw.pending = append(mw.pending, m.Orders...)
	for _, c := range m.Orders {
		if sim.ListsUnits(c.Kind) {
			mw.groupTag = max(mw.groupTag, c.Group)
		}
		if c.Kind != sim.KindModPress && !sim.CommandClassOf(c.Kind).PlayerScoped && c.Entity != noUnit {
			mw.commanded[c.Entity] = true
		}
	}
	mw.restoreWeaponMemory(m.Weapons, func(id sim.EntityID) (sim.EntityID, bool) { return id, true })
	if mw.mission != nil {
		mw.mission.takeMessages(m.Notices)
	}
}

// exceedsMissionRows reports that a's mission holds a number or a state its
// file's records cannot and that currentMissionRows does not state. The money,
// the orders that wait and the attack of a Unit have rows.
func (a *currentActionData) exceedsMissionRows(doc *sav.DocumentData) bool {
	rest := *a
	rest.Pending = nil
	rest.Bindings = slices.DeleteFunc(slices.Clone(a.Bindings), func(b currentActionBinding) bool {
		return b.Structure || b.Object == 0 || int(b.Object) > len(doc.Objects) || doc.Objects[b.Object-1].Class == "Unit"
	})
	if a.Policy != nil {
		policy := *a.Policy
		policy.WideBalances, policy.WideSackGold = nil, nil
		rest.Policy = &policy
	}
	if a.Session != nil {
		session := *a.Session
		session.WideGold = nil
		rest.Session = &session
	}
	return rest.exceeds(doc, sav.SecondGame.DamageFifteens()) || a.Session != nil && a.Session.Second.bagHoldsOwnItems(*doc)
}
