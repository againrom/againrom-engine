package game

import "againrom/pkg/sim"

type projectileCounter struct {
	retained uint16
	world    *sim.World
}

func (c *projectileCounter) value() uint16 {
	if c == nil {
		return 0
	}
	if c.world != nil {
		return c.world.SavedProjectiles().FreeIndex
	}
	return c.retained
}

func (c *projectileCounter) track(w *sim.World, f *gameFiles) {
	if c != nil && w != nil && f.projectileCounter {
		c.world = w
	}
}

func (c *projectileCounter) detach() {
	if c != nil {
		c.retained = c.value()
		c.world = nil
	}
}

// openingProjectiles is the count the fresh map r asks for starts its shots at:
// the one the program keeps, and 0 on a network game's map, whose machines have
// each run maps of their own before.
func (r missionRequest) openingProjectiles(kept *projectileCounter) uint16 {
	if r.fill.random != nil {
		return 0
	}
	return kept.value()
}

func seedProjectileCounter(w *sim.World, f *gameFiles, counter uint16) {
	if w == nil || !f.projectileCounter {
		return
	}
	store := w.SavedProjectiles()
	store.FreeIndex = counter
	w.SetSavedProjectiles(store)
}

func (s *CampaignSession) detachProjectileCounter() {
	if s.live != nil {
		s.live.projectileCounter.detach()
	}
}
