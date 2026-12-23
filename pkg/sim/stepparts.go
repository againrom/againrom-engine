package sim

// StepPart is a part of a step the console's turn statistics name (SESS-236,
// R2-ENGINE-5910).
type StepPart uint8

const (
	// PartOther is all that no other part covers.
	PartOther StepPart = iota
	// PartScript is the script pass.
	PartScript
	// PartActivating is the recount of the active Groups.
	PartActivating
	// PartAI is the pass of every Player's Groups.
	PartAI
	// PartOrders is the order pass of the actors.
	PartOrders
)

// partOfPass is the part pass p belongs to; the turn's own passes do nothing
// outside the turn's tick.
func partOfPass(p stepPass, turn bool) StepPart {
	switch {
	case p == passOrders:
		return PartOrders
	case !turn:
		return PartOther
	case p == passScript:
		return PartScript
	case p == passRecount:
		return PartActivating
	case p == passGroups, p == passPatrols, p == passWithdrawals:
		return PartAI
	}
	return PartOther
}

func (o *castObs) endPart(p StepPart) {
	if o != nil && o.part != nil {
		o.part(p)
	}
}

// ActorCounts are the actors the turn statistics count: all of them, the
// computer's active ones, and the ones a script holds active.
type ActorCounts struct{ All, Active, Scripted int }

// CountActors counts w's actors for the turn statistics.
func CountActors(w *World) ActorCounts {
	var n ActorCounts
	for i := range w.entities {
		e := &w.entities[i]
		if terminalRegistryActor(e) {
			continue
		}
		n.All++
		if w.HumanOwner(e.Owner) {
			continue
		}
		if w.scriptHolds(e) {
			n.Scripted++
		}
		if w.executorActive(i, false) {
			n.Active++
		}
	}
	return n
}

// scriptHolds reports an actor whose Group a script keeps active.
func (w *World) scriptHolds(e *Entity) bool {
	if w.game.activity == activityByMask {
		for _, g := range w.rom2.Groups {
			if g.Owner == e.Owner && g.Group == effectiveGroup(e) {
				return g.Forced
			}
		}
		return false
	}
	g := w.savedGroupFor(e.ID)
	return g != nil && (g.AI[0x48]|g.AI[0x49]|g.AI[0x4a]|g.AI[0x4b]) != 0
}
