package sim

// A STORED ORDER. The setter of an order writes the order and the pending kind
// 0, and a unit with nothing in progress stands. The next group pass writes the
// kind, 1 to 16 steps after the setter, and the unit acts from that step on
// (AI-356, AI-458, AI-1261, SESS-283, R2-ENGINE-541, R2-ENGINE-555). A walk's
// setter writes its kind itself. This file is the one builder of that wait:
// storesOrder names the orders that take it, storeOrder begins it,
// readStoredOrders ends it, and admission holds the unit's executors meanwhile.

// storesOrder reports a command whose setter leaves the order to the group
// pass. A collect order's next search is a pass already.
func storesOrder(c Command) bool {
	switch c.Kind {
	case KindPickUp:
		return c.Spell != pickupCollectsOn
	case KindAttack, KindAttackStructure, KindCast, KindCastAt, KindUseScroll, KindUseScrollAt, KindUseStructure:
		return true
	}
	return false
}

// storeOrder marks the order c has just written on unit i as not yet read. A
// loaded walk the setter ended at a cell centre leaves progress 3 with no walk
// under it, which would hold the order for ever: it ends as it does at the
// centre (SAV-CROSSNEXT-585).
func (w *World) storeOrder(i int, c Command) {
	if !storesOrder(c) {
		return
	}
	e := &w.entities[i]
	e.PendingOrder.Stored, e.PendingOrder.RowAdmitted = true, false
	if o := w.savedOrder(e.ID); o != nil && o.Raw[9] == 3 && !e.Retreat.Known && e.Transit == 0 && !w.motionActive(e.ID) {
		o.Raw[9] = 0
	}
}

// readStoredOrders is the group pass over the stored orders: every unit whose
// Group is awake may act on its own from here.
func (w *World) readStoredOrders() {
	for i := range w.entities {
		e := &w.entities[i]
		if !e.PendingOrder.Stored || w.groupSleeps(i) {
			continue
		}
		e.PendingOrder.Stored = false
		if p := e.PendingOrder; p.Kind == PendingPickup && (e.X != p.X || e.Y != p.Y) &&
			(!e.HasTarget || e.TargetX != p.X || e.TargetY != p.Y) {
			// The pick-up of a loaded record holds its cell and no walk yet.
			w.routes[i] = nil
			e.TargetX, e.TargetY, e.HasTarget = p.X, p.Y, true
		}
	}
}

// repeatsAttack reports an attack order at the victim unit i already goes for.
// It is no new order: the strike and the way to the victim stand (DIV-7333).
func (w *World) repeatsAttack(i int, victim EntityID, kind AttackTargetKind) bool {
	e := &w.entities[i]
	id, held, ok := e.RequestedAttackTarget()
	return ok && id == victim && held == kind && e.PendingOrder == (PendingOrder{})
}
