package sim

// DIV-1441: only an impassable origin relocates. Ordinary ground deaths keep
// their sack merge policy. Rings are ordered by distance, then Y and X.
func (w *World) terminalLootCell(i int) (int32, int32, bool) {
	e := w.entities[i]
	if w.terminalLootGround(e.X, e.Y) {
		return e.X, e.Y, true
	}
	if _, inside := w.cellIndex(e.X, e.Y); !inside {
		return e.X, e.Y, false
	}
	limit := max(e.X, e.Y, w.bounds.Width-1-e.X, w.bounds.Height-1-e.Y)
	for distance := int32(1); distance <= limit; distance++ {
		left, right, top, bottom := e.X-distance, e.X+distance, e.Y-distance, e.Y+distance
		if top >= 0 {
			if x, ok := w.terminalLootRow(i, left, right, top); ok {
				return x, top, true
			}
		}
		if left >= 0 || right < w.bounds.Width {
			for y := max(int32(0), top+1); y <= min(w.bounds.Height-1, bottom-1); y++ {
				if left >= 0 && w.terminalLootFree(i, left, y) {
					return left, y, true
				}
				if right < w.bounds.Width && w.terminalLootFree(i, right, y) {
					return right, y, true
				}
			}
		}
		if bottom < w.bounds.Height {
			if x, ok := w.terminalLootRow(i, left, right, bottom); ok {
				return x, bottom, true
			}
		}
	}
	return e.X, e.Y, false
}

func (w *World) terminalLootRow(self int, left, right, y int32) (int32, bool) {
	for x := max(int32(0), left); x <= min(w.bounds.Width-1, right); x++ {
		if w.terminalLootFree(self, x, y) {
			return x, true
		}
	}
	return 0, false
}

func (w *World) terminalLootGround(x, y int32) bool {
	return w.terrainOpen(DomainGround, x, y) && !w.groundBlockedSackCell(x, y)
}

func (w *World) terminalLootFree(self int, x, y int32) bool {
	if !w.terminalLootGround(x, y) || w.sackAt(x, y) {
		return false
	}
	for j, e := range w.entities {
		if j == self || e.Domain.layer() != DomainGround.layer() {
			continue
		}
		if m := w.motionFor(e.ID); m != nil && m.Current {
			if w.motionOwnsCell(e.ID, DomainGround.layer(), x, y) {
				return false
			}
		} else if counted(&e) && entityCoversCell(&e, x, y) {
			return false
		}
	}
	return true
}

// discardsCorpseLoot reports a body that leaves nothing of its pack; the gold
// roll is apart (ITEM-DEATH-012, UNIT-675).
func (w *World) discardsCorpseLoot(e Entity) bool {
	return e.SuppressCorpseLoot || e.SuppressRewards || w.ownerPaysNothing(e)
}

// spentTreasureMax is the treasure maximum a first terminal drop leaves on a body
// the strict ladder keeps at Fallen. No unit row carries a negative one, so it
// tells that drop's repeat visits from a first visit, which draws as ever.
const spentTreasureMax = -1

// spentCorpse reports a body whose drop is done: loot suppressed and the gold
// columns cleared. The saved values hold no death item, so LOAD clears the
// one the Units row gave such a body.
func (e *Entity) spentCorpse() bool {
	return e.Decay != DecayNone && e.SuppressCorpseLoot && e.GoldChance == 0 && e.TreasureMin == 0 &&
		(e.TreasureMax == 0 || e.TreasureMax == spentTreasureMax)
}

// Older second-game saves marked a completed drop at -10 in the roll columns.
func (e *Entity) legacySpentCorpse() bool {
	return e.Decay == DecayFallen && e.HP == decayBonesHP && e.Dwell == 0 && e.SuppressCorpseLoot &&
		e.GoldChance == 0 && e.TreasureMin == 0 && e.TreasureMax == spentTreasureMax && e.DeathItem == (DeathItemRoll{})
}

// The old drop at -10 could leave the body in its group until the next stage.
// The load completes the teardown the decay ladder makes at the same point: the
// footprint release, the group and dead list, and the attachments' expiry.
func (w *World) finishLegacyTeardown(i int) {
	out := w.settleDecay(decayCall{
		Index: i, Settled: true, Fresh: true,
		OnLeft: decayTeardown{Release: true, Detach: true, Rank: true, RankNew: true, Expire: true},
	})
	if out.Expire {
		x := unitLeave{way: corpseExpiry, id: w.entities[i].ID}
		x.apply(w, leaveActor)
	}
}

// deathPurse is what entity i's own purse adds to the rolled gold (DIV-4946);
// a player's own hero keeps his in a session (R2-ENGINE-5075).
func (w *World) deathPurse(i int) uint32 {
	if w.playersOwnHero(w.entities[i]) {
		return 0
	}
	return w.entities[i].Purse
}

// takeDeathPurse empties dying entity i's purse and returns what its sack
// gets of it: nothing where the body leaves nothing.
func (w *World) takeDeathPurse(i int) int64 {
	purse := w.deathPurse(i)
	w.entities[i].Purse -= purse
	if w.discardsCorpseLoot(w.entities[i]) {
		return 0
	}
	return GoldFromWord(purse)
}

func (w *World) hasTerminalLoot(i int) bool {
	e := w.entities[i]
	if w.rollsAtDeath(e) && (e.GoldChance > 0 && (e.TreasureMin != 0 || e.TreasureMax != 0) || w.rollsDeathItem(e)) {
		return true
	}
	if w.discardsCorpseLoot(e) {
		return false
	}
	if w.deathPurse(i) != 0 || len(w.carried[i]) != 0 {
		return true
	}
	for slot, item := range Worn(&w.equipment[i], w.positions[w.entities[i].ID]...) {
		if item.Empty() || slot == slotWeapon && item.innateWeapon() || slot >= 2 && e.ActorLoad.Source.Class != 0 && e.ActorLoad.Source.Class != 2 {
			continue
		}
		return true
	}
	return false
}
