package sim

type rom2GroupKey struct{ owner, group uint32 }
type rom2Activity struct{ active map[rom2GroupKey]bool }

// rom2ActivityMask is the kept mask, nil in the first game. Before a World's
// first Step it is counted and not kept, so that a reader changes nothing.
func (w *World) rom2ActivityMask() *rom2Activity {
	if !w.game.activityMask {
		return nil
	}
	if w.activityCache == nil {
		return w.countROM2Activity()
	}
	return w.activityCache
}

// recountROM2Activity renews the mask and the group bytes SAVE writes.
func (w *World) recountROM2Activity() {
	if !w.game.activityMask {
		return
	}
	w.activityCache = w.countROM2Activity()
	w.refreshROM2SavedGroupActivity(w.activityCache)
}

// countROM2Activity builds a new mask; a World copy may hold the old one.
func (w *World) countROM2Activity() *rom2Activity {
	var covered [32][32]bool
	// Every actor of a human player covers, living or dead, on the map or not
	// (R2-ENGINE-2997, R2-ENGINE-4425).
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
