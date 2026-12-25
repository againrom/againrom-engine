package game

import (
	"slices"
	"strings"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

const (
	returnLineLife = 30 * time.Second
	// offerLineLife is how long one line of the return offer stands, the
	// hero's return or not (R2-ENGINE-5484).
	offerLineLife = 10 * time.Second
)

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

// returnHero is Space over a fallen hero: the request the next outcome pass
// takes (settleHeroFall).
func (mw *mapWorld) returnHero() bool {
	if _, ok := mw.waitingHero(); !ok {
		return false
	}
	mw.mission.returnAsked = true
	return true
}

// sendReturn queues the waiting hero's return from the cell of his last Shop
// or Inn entry, else from his team's start cell in teamplay (DIV-7059) or a
// new draw of the map's drop cells (R2-ENGINE-1865).
func (mw *mapWorld) sendReturn() {
	id, ok := mw.waitingHero()
	if !ok {
		return
	}
	m := mw.mission
	at, visited := m.returnCells[mw.localSlot]
	if start, ok := mw.world.TeamStart(mw.localSlot); !visited && ok {
		at = mapload.Cell{X: start.X, Y: start.Y}
	} else if !visited {
		at, _ = mapload.DrawDrop(m.state.Start.Drops, sim.NewDraws(mw.world.Tick()))
	}
	mw.pending = append(mw.pending, sim.ReturnHero(id, sim.CellPoint{X: at.X, Y: at.Y}))
	m.returning = append(m.returning, id)
}

// noteReturnCell keeps where unit id of the player owner went into a building,
// of every player: the host tells it to one who comes back to the map.
func (mw *mapWorld) noteReturnCell(owner uint32, id sim.EntityID) {
	m := mw.mission
	if m == nil || m.fall != fallReturns || !slices.Contains(m.ids, id) {
		return
	}
	if e, ok := mw.entity(id); ok {
		if m.returnCells == nil {
			m.returnCells = map[uint32]mapload.Cell{}
		}
		m.returnCells[owner] = mapload.Cell{X: e.X, Y: e.Y}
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
	mw.settleHeroFall(false)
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
	lines := []string{mw.view.EngineBytes(words.Engine.Text("session.return"))}
	if mw.mission.messagePolicy().deathLines {
		lines = words.CharacterDead[:]
	}
	for _, l := range mw.view.MessageLines() {
		if l.Text != "" && slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, l.Text) }) {
			return
		}
	}
	for _, line := range lines {
		if line != "" {
			mw.view.PostMessage(line, ui.MessageWhite, offerLineLife)
		}
	}
}

// settleHeroFall is the fall of the session's hero: health of zero or below
// is death, and a body above -10 is taken to -10 at once so the return is
// offered without the wait. The fall rule runs once after the body is torn
// down, which leaving, his player's removal, does at once. The first outcome
// pass, one in sixteen ticks, that finds him down marks the death and a later
// one takes Space's request (R2-ENGINE-3734).
func (mw *mapWorld) settleHeroFall(leaving bool) {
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
		if !ok || e.Alive() || e.Owner != mw.localSlot && !mw.world.PlayerDisconnected(e.Owner) {
			continue
		}
		if !leaving && !e.CorpseRemoved() && !e.InLife(sim.LifeBones) {
			mw.pending = append(mw.pending, sim.Finish(id, e.HP+sessionHeroFallHealth))
		}
		if e.Owner != mw.localSlot {
			continue
		}
		down = true
		if leaving || e.CorpseRemoved() {
			if !m.fellWritten {
				m.fellWritten = true
				if m.buildings.fell != nil {
					m.buildings.fell(mw)
				}
			}
		}
	}
	switch pass := mw.world.OutcomePass(); {
	case !down:
		m.fellWritten, m.fallMarked, m.returnAsked = false, false, false
	case pass && !m.fallMarked:
		m.fallMarked = true
	case pass && m.returnAsked:
		m.returnAsked = false
		mw.sendReturn()
	}
}
