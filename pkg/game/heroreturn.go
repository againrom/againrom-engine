package game

import (
	"slices"
	"strings"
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
		if e, ok := mw.entity(id); ok && e.Owner == mw.localSlot && !e.Alive() && e.CorpseRemoved() {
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
	if _, waiting := mw.waitingHero(); !waiting || mw.view == nil {
		return
	}
	mw.offerReturn()
}

// offerReturn posts the return offer again whenever none of it is standing:
// the install's character-dead lines in the game that has them, else the
// engine's line (DIV-6347).
func (mw *mapWorld) offerReturn() {
	words := mw.view.Words()
	lines, post := []string{words.Engine.Text("session.return")}, mw.view.PostEngineMessage
	if mw.mission.messagePolicy().deathLines {
		lines, post = words.CharacterDead[:], mw.view.PostMessage
	}
	for _, l := range mw.view.MessageLines() {
		if l.Text != "" && slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, l.Text) }) {
			return
		}
	}
	for _, line := range lines {
		if line != "" {
			post(line, ui.MessageWhite, returnLineLife)
		}
	}
}

// settleHeroFall is the fall of the session's hero: health of zero or below
// is death, and a body above -10 is taken to -10 at once so the return is
// offered without the wait. The fall rule runs once before the body is torn down.
func (mw *mapWorld) settleHeroFall() {
	m := mw.mission
	if m == nil || mw.world == nil {
		return
	}
	ids := slices.Clone(m.guarded)
	if len(m.state.Start.IDs) != 0 && !slices.Contains(ids, m.state.Start.IDs[0]) {
		ids = append(ids, m.state.Start.IDs[0])
	}
	down := false
	for _, id := range ids {
		e, ok := mw.entity(id)
		if !ok || e.Owner != mw.localSlot || e.Alive() {
			continue
		}
		down = true
		if e.CorpseRemoved() {
			continue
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
	if !down {
		m.fellWritten = false
	}
}
