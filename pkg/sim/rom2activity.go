package sim

type rom2GroupKey struct{ owner, group uint32 }
type rom2Activity struct{ active map[rom2GroupKey]bool }

// The second game's activity recount cadence: the tick counter is 0 mod 16 at
// the entry of a step (chosen phase 0, a divergence the claim leaves open).
const (
	activityRecountCycle = 16
	activityRecountPhase = 0
)

// rom2ActivityMask reads the cached second-game activity mask, recounting on
// first use (new World, decoded SAV, clone). It returns nil in the first game.
func (w *World) rom2ActivityMask() *rom2Activity {
	if !w.game.activityMask {
		return nil
	}
	if w.activityCache == nil {
		w.recountROM2Activity()
	}
	return w.activityCache
}

// recountROM2Activity computes the mask and replaces the World's cache pointer;
// it never mutates a mask an earlier copy may still hold.
func (w *World) recountROM2Activity() *rom2Activity {
	if !w.game.activityMask {
		return nil
	}
	var covered [32][32]bool
	// Every actor of a human player covers, living or dead, on the map or
	// not: the recount and the producer test no life, state or place, and the
	// main character is passed wherever it is (R2-ENGINE-2997, R2-ENGINE-4425).
	for _, e := range w.entities {
		if !w.humanOwned(e) {
			continue
		}
		x, y := int(e.X)>>3, int(e.Y)>>3
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				cx, cy := x+dx, y+dy
				if cx >= 0 && cx < 32 && cy >= 0 && cy < 32 {
					covered[cx][cy] = true
				}
			}
		}
	}
	a := &rom2Activity{active: make(map[rom2GroupKey]bool)}
	for _, row := range w.rom2.Groups {
		if row.Forced || w.HumanOwner(row.Owner) {
			a.active[rom2GroupKey{row.Owner, row.Group}] = true
		}
	}
	for _, e := range w.entities {
		if !e.Alive() || e.OffMap {
			continue
		}
		x, y := int(e.X)>>3, int(e.Y)>>3
		if w.humanOwned(e) || e.HP < e.MaxHP || x >= 0 && x < 32 && y >= 0 && y < 32 && covered[x][y] {
			a.active[rom2GroupKey{e.Owner, effectiveGroup(&e)}] = true
		}
	}
	w.activityCache = a
	return a
}

func (a *rom2Activity) groupActive(owner, group uint32) bool {
	return a == nil || a.active[rom2GroupKey{owner, group}]
}
func (a *rom2Activity) actorActive(e *Entity) bool {
	return e.CommandGroup != 0 || a.groupActive(e.Owner, effectiveGroup(e))
}

func (w *World) refreshROM2SavedGroupActivity(a *rom2Activity) {
	for gi := range w.savedGroups.Groups {
		g := &w.savedGroups.Groups[gi]
		if g.Authored {
			continue
		}
		represented, active := false, false
		for _, m := range g.Members {
			if !m.Bound {
				continue
			}
			i := indexOfEntity(w.entities, m.Entity)
			if i < 0 {
				continue
			}
			represented = true
			e := w.entities[i]
			active = active || a.groupActive(e.Owner, effectiveGroup(&e))
		}
		if represented {
			gate := uint8(0)
			if active {
				gate = 1
			}
			setGroupWords(w, g, nil, rowGate, groupValues{active: gate})
		}
	}
}

// humanOwned reports a unit of any human player: the owners whose units wake a
// computer group's coarse block (R2-ENGINE-2998, R2-ENGINE-4425).
func (w *World) humanOwned(e Entity) bool {
	return w.HumanOwner(e.Owner)
}
