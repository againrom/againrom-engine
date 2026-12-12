package game

import (
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

const returnLineLife = 30 * time.Second

// sessionHeroFallHealth is the negative health a fallen session hero is taken
// to at once (DIV-6228).
const sessionHeroFallHealth = 10

func (mw *mapWorld) waitingHero() (sim.EntityID, bool) {
	if mw == nil || mw.mission == nil || mw.mission.fall != fallReturns || mw.world == nil {
		return 0, false
	}
	for _, id := range mw.mission.guarded {
		if e, ok := mw.entity(id); ok && e.Owner == sim.SelfSlot && !e.Alive() && e.CorpseRemoved() {
			return id, true
		}
	}
	return 0, false
}

func (mw *mapWorld) returnHero() bool {
	id, ok := mw.waitingHero()
	if !ok {
		return false
	}
	m := mw.mission
	at := m.state.Start.Drop
	if m.hasReturnCell {
		at = m.returnCell
	}
	mw.pending = append(mw.pending, sim.ReturnHero(id, sim.CellPoint{X: at.X, Y: at.Y}))
	m.returning = append(m.returning, id)
	return true
}

func (mw *mapWorld) noteReturnCell(id sim.EntityID) {
	if m := mw.mission; m != nil && m.fall == fallReturns {
		if e, ok := mw.entity(id); ok {
			m.returnCell, m.hasReturnCell = mapload.Cell{X: e.X, Y: e.Y}, true
		}
	}
}

func (mw *mapWorld) settleHeroReturn() {
	m := mw.mission
	if m == nil || m.fall != fallReturns {
		return
	}
	for _, id := range m.returning {
		if e, ok := mw.entity(id); ok && e.Alive() {
			mw.recomputeDerived(id)
			mw.world.FillReturnedPools(id)
		}
	}
	m.returning = nil
	mw.settleHeroFall()
	if _, waiting := mw.waitingHero(); !waiting {
		m.returnOffered = false
		return
	}
	if m.returnOffered || mw.view == nil {
		return
	}
	m.returnOffered = true
	if line := mw.view.Words().Engine.Text("session.return"); line != "" {
		mw.view.PostEngineMessage(line, ui.MessageWhite, returnLineLife)
	}
}

// settleHeroFall is the fall of the session's hero. The original treats health
// of zero or below as death, while the world keeps a unit at exactly zero
// downed, and a body above -10 loses one health per 64 ticks. A fallen session
// hero above -10 is taken to -10 at once so the return is offered without the
// wait; the fall rule runs once before his body is torn down.
func (mw *mapWorld) settleHeroFall() {
	m := mw.mission
	if m == nil || mw.world == nil || len(m.state.Start.IDs) == 0 {
		return
	}
	id := m.state.Start.IDs[0]
	e, ok := mw.entity(id)
	if !ok || e.Owner != sim.SelfSlot {
		return
	}
	if e.Alive() {
		m.fellWritten = false
		return
	}
	if e.CorpseRemoved() {
		return
	}
	if !m.fellWritten {
		m.fellWritten = true
		if m.buildings.fell != nil {
			m.buildings.fell(mw)
		}
	}
	if !e.InLife(sim.LifeBones) {
		mw.pending = append(mw.pending, sim.Damage(id, e.HP+sessionHeroFallHealth))
	}
}
