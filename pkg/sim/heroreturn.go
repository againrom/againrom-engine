package sim

import "slices"

const KindReturnHero uint8 = 0x49

const KindLeaveBuilding uint8 = 0x4a

const returnPenaltyTenths = 9

// versusReturnSkill is the level the Russian server's deathmatch and teamplay
// give each skill of a returning hero, with that level's experience
// (R2-ENGINE-1909).
const versusReturnSkill = 70

func returnedExperience(xp int32) int32 {
	return int32(uint32(xp)*returnPenaltyTenths) / 10
}

// returnKeepsExperience reports whether a return costs no experience: in an
// arena of the Russian server (R2-ENGINE-1909).
func (w *World) returnKeepsExperience() bool {
	return w.build.SessionRounds && w.build.SessionMap && w.build.GameType == GameArena
}

func (e *Entity) fillPools() {
	e.setCurrentHealth(e.MaxHP)
	e.setCurrentMana(e.MaxMana)
}

func (w *World) FillReturnedPools(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || !w.entities[i].Alive() {
		return false
	}
	w.entities[i].fillPools()
	return true
}

// returnCell is where a returning hero stands: the map start's own placement
// from at (R2-ENGINE-1865), and with every cell of it taken the nearest free
// one.
func (w *World) returnCell(i int, at CellPoint) (int32, int32, bool) {
	draw := func(top int32) int32 { return w.uniform(top + 1) }
	admit := func(x, y int32) bool { return w.placeFree(i, x, y) }
	if x, y, ok := (partySeat{draw, w.seatClamp, w.seatLow}).cell(at.X, at.Y, partyRadius(w.entities, i), true, admit); ok {
		return x, y, true
	}
	return nearestFreeCell(at.X, at.Y)(w, i)
}

// returnHero brings a fallen hero back near at. He is built on a copy, so a
// return that fails leaves his body, and he can ask again.
func (w *World) returnHero(i int, at CellPoint) {
	body := w.entities[i]
	if body.Alive() || !body.CorpseDecayed || body.ActorLoad.Source.Class != 0 {
		return
	}
	n := w.sourceMutationCopy(i)
	// The removal of a body writes these in place too.
	n.originalDead = slices.Clone(w.originalDead)
	n.removedNativeBases = slices.Clone(w.removedNativeBases)
	n.savedCellRecords = slices.Clone(w.savedCellRecords)
	n.savedProjectiles = cloneSavedProjectiles(w.savedProjectiles)
	n.savedWorldEffects = cloneSavedWorldEffects(w.savedWorldEffects)
	if n.rebuildHero(i, at) {
		*w = n
	}
}

// rebuildHero puts the hero in his body's place and reports whether he stands;
// w is the caller's copy.
func (w *World) rebuildHero(i int, at CellPoint) bool {
	body := w.entities[i]
	x, y, ok := w.returnCell(i, at)
	if !ok {
		return false
	}
	hero := body
	hero.clearDecay()
	hero.HeldOrder = HeldOrder{}
	hero.CommandGroup = 0
	hero.setCurrentDefence(doubledDefence(hero.Defence))
	hero.takeDerived()
	sum := uint32(0)
	versus := w.build.SessionRounds && w.build.SessionMap && w.build.GameType.versus()
	for slot := w.game.returnFirstSkill; slot < skillSlots; slot++ {
		level := int32(versusReturnSkill)
		if versus && slot > 0 {
			hero.SkillXP[slot] = w.rules.SkillXP(level)
		} else {
			if !versus && !w.returnKeepsExperience() {
				hero.SkillXP[slot] = returnedExperience(hero.SkillXP[slot])
			}
			level = w.game.skillAward.heldLevel(w.rules, hero.SkillXP[slot])
		}
		sum += uint32(hero.SkillXP[slot])
		w.writeTrainedSkill(i, &hero, slot, level)
	}
	if hero.NativeBasis.ScalarIsKnown(ScalarU130) {
		hero.NativeBasis.Scalars[ScalarU130] = sum
	}
	RefreshBook(w.rules, &hero, w.spells)
	hero.fillPools()
	pack, worn := cloneStacks(w.carried[i]), cloneEquipment(w.equipment[i])
	// The removal disposes of the body's item objects; what a friend's pickup
	// sent to the body returns with him as new items.
	for k := range pack {
		pack[k].ObjectID = 0
	}
	for k := range Worn(&worn) {
		worn[k].ObjectID = 0
	}
	// His settings and mission doll come back with him, as his positions do.
	positions, settings, dolls := PlainPositions(w.positions[body.ID]), w.liveSettings, w.missionDolls
	if !w.remove([]EntityID{body.ID}) {
		return false
	}
	w.takePooledDead(body.ID)
	_, err := w.createActor(hero, pack, worn, x, y, nearestFreeCell(x, y), false, actorCreationProfile{reuse: body.ID, keepsID: true})
	if err != nil {
		return false
	}
	w.liveSettings, w.missionDolls = settings, dolls
	return w.SetPositions(body.ID, positions)
}
