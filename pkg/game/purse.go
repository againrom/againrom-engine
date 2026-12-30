package game

import (
	"math"

	"againrom/pkg/data"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The purse the inventory shows is a preview: the simulation's purse less the
// gold requests still queued for it. The simulation debits only when a queued
// request is applied, so a paused game shows the balance a request has already
// reserved without spending it twice, and a saved game keeps the unspent purse.

// queuedGold sums live drop requests against the primary purse.
func (mw *mapWorld) queuedGold() int64 {
	var total int64
	mw.eachQueued(func(commands []sim.Command, ignored []bool) {
		for i, c := range commands {
			if c.Kind != sim.KindPlayerDropGold || c.Player != mw.localSlot {
				continue
			}
			if i < len(ignored) && ignored[i] {
				continue
			}
			total += int64(c.Group)
		}
	})
	return total
}

// previewPurse is the primary purse the inventory displays.
func (mw *mapWorld) previewPurse() int64 {
	purse, queued := mw.world.Balance(mw.localSlot), mw.queuedGold()
	if queued != 0 && queued >= purse {
		return 0
	}
	return purse - queued
}

// dropGoldFromPurse drains the viewer's one-shot purse request into the
// pending queue, before the frame's advance.
func (mw *mapWorld) dropGoldFromPurse() {
	req, ok := mw.view.TakeGoldDrop()
	if !ok {
		return
	}
	mw.enqueueGoldDrop(req)
}

// enqueueGoldDrop turns a purse request into a player-addressed command. The
// amount is clamped to the previewed balance, so queued requests together
// never reserve more than the purse; the simulation checks affordability again
// when it applies the command. A request made at the subject's own cell reads
// that cell now, and so does a drag that goes to a unit.
func (mw *mapWorld) enqueueGoldDrop(req ui.GoldDrop) {
	if !mw.invSubjectSet || !mw.invParty.primary {
		return
	}
	amount := uint32(max(0, min(int64(req.Amount), mw.previewPurse(), math.MaxInt32)))
	if amount == 0 {
		return
	}
	var at sim.CellPoint
	if req.AtSubject {
		e, ok := mw.entity(sim.EntityID(mw.invSubject.ID))
		if !ok {
			return
		}
		at = sim.CellPoint{X: e.X, Y: e.Y}
	} else {
		var ok bool
		if at, ok = mw.goldDropCell(req); !ok {
			return
		}
	}
	mw.pending = append(mw.pending, sim.DropGold(mw.localSlot, amount, at))
}

// goldDropCell is the cell both games send for gold dragged onto the map: the
// cell of a hero under the pointer that stands within two cells of the
// selected unit on both axes, else the selected unit's own (MENU-321,
// R2-ENGINE-5670).
func (mw *mapWorld) goldDropCell(req ui.GoldDrop) (sim.CellPoint, bool) {
	p, ok := mw.entity(sim.EntityID(req.Primary))
	if !ok {
		return sim.CellPoint{}, false
	}
	if o, ok := mw.entity(sim.EntityID(req.Over)); ok && data.FigureIsHero(o.TypeID) &&
		max(p.X-o.X, o.X-p.X, p.Y-o.Y, o.Y-p.Y) <= 2 {
		return sim.CellPoint{X: o.X, Y: o.Y}, true
	}
	return sim.CellPoint{X: p.X, Y: p.Y}, true
}
