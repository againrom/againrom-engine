package sim

import (
	"fmt"

	"againrom/pkg/rules"
	"againrom/pkg/scriptprofile"
)

type scriptUnitOrder = rules.UnitOrder

const (
	unitOrderOp = scriptprofile.UnitOrderOp
	// Zero lets the game choose the guard or escort range.
	orderSpan = 0
)

var orderNumbers = map[string]int32{
	"none":        int32(orderNone),
	"guard":       int32(orderGuard),
	"stand":       int32(orderStandGround),
	"roam":        int32(orderRoam),
	"move":        int32(orderMove),
	"attack_move": int32(orderSwarm2),
	"patrol":      subCommandPatrol,
	"attack":      subCommandAttack,
	"defend":      subCommandDefend,
	"follow":      subCommandFollow,
}

type pendingUnitOrder struct {
	unit, target EntityID
	number, x, y int32
	onUnit, cell bool
}

func (a eventAct) orderParticipant(to eventTarget) int {
	i := a.w.standingOnMap(EntityID(to.ID))
	if i < 0 || to.Party || !a.touches(&a.w.entities[i]) {
		return -1
	}
	return i
}

// OrderUnit keeps the order until the units finish acting. A cell order
// remembers both the named unit and the cell it occupies now.
func (a eventAct) OrderUnit(unit eventTarget, o scriptUnitOrder) (string, error) {
	takesUnit, takesCell, ok := rules.OrderTarget(o.Word)
	number, numbered := orderNumbers[o.Word]
	switch {
	case !ok || !numbered:
		return "", fmt.Errorf("unknown order %q", o.Word)
	case !o.Aimed && (takesUnit || takesCell):
		return "", fmt.Errorf("order %q needs a target", o.Word)
	case o.Aimed && !takesUnit && !takesCell:
		return "", fmt.Errorf("order %q takes no target", o.Word)
	case o.Aimed && !o.At.OnUnit && !takesCell:
		return "", fmt.Errorf("order %q needs a unit", o.Word)
	}
	w, i := a.w, a.orderParticipant(unit)
	if i < 0 {
		return "unit", nil
	}
	e := &w.entities[i]
	if w.HumanOwner(e.Owner) {
		return "owner", nil
	}
	if w.MissionNames(nil, func(g uint32) bool { return g == effectiveGroup(e) || g == e.Group }, nil) {
		return "mission", nil
	}
	p := pendingUnitOrder{unit: e.ID, number: number, cell: takesCell}
	if o.Aimed && o.At.OnUnit {
		j := a.orderParticipant(o.At.Unit)
		if j < 0 || j == i {
			return "target", nil
		}
		p.target, p.onUnit = w.entities[j].ID, true
		p.x, p.y = w.entities[j].X, w.entities[j].Y
	} else if takesCell {
		if !a.showsCell(o.At.X, o.At.Y) {
			return "cell", nil
		}
		p.x, p.y = o.At.X, o.At.Y
	}
	a.begin()
	w.scripted.orders = append(w.scripted.orders, p)
	return "", nil
}

func (w *World) takeScriptOrders() {
	issued := false
	for k := 0; k < len(w.scripted.orders); k++ {
		p := w.scripted.orders[k]
		i := w.standingOnMap(p.unit)
		if i < 0 || w.HumanOwner(w.entities[i].Owner) {
			continue
		}
		if p.onUnit && w.standingOnMap(p.target) < 0 {
			continue
		}
		in := ScriptInstant{Op: unitOrderOp, Unit: p.unit, HasUnit: true}
		in.Args[0], in.Args[1] = p.number, orderSpan
		if p.cell {
			in.Args[1], in.Args[2] = p.x, p.y
		} else if p.onUnit {
			in.Unit2, in.HasUnit2 = p.target, true
		}
		if !issued {
			w.keepRoom()
		}
		w.cmdGroupOrder(in)
		issued = true
	}
	if issued {
		// Orders can replace an idle command, a cast or a listed step after closeStep.
		w.releaseHeldOrders()
		w.releaseLoadedCasts()
		w.syncCurrentActionCarriers()
		w.syncFootprints()
	}
}
