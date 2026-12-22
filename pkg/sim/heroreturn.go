package sim

const KindReturnHero uint8 = 0x49

const KindLeaveBuilding uint8 = 0x4a

const returnPenaltyTenths = 9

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

func (w *World) returnHero(i int, at CellPoint) {
	body := w.entities[i]
	if body.Alive() || !body.CorpseDecayed || body.ActorLoad.Source.Class != 0 {
		return
	}
	x, y, ok := nearestFreeCell(at.X, at.Y)(w, i)
	if !ok {
		return
	}
	hero := body
	hero.clearDecay()
	hero.HeldOrder = HeldOrder{}
	hero.CommandGroup = 0
	hero.setCurrentDefence(doubledDefence(hero.Defence))
	sum := uint32(0)
	for slot := int32(1); slot < skillSlots; slot++ {
		if !w.returnKeepsExperience() {
			hero.SkillXP[slot] = returnedExperience(hero.SkillXP[slot])
		}
		sum += uint32(hero.SkillXP[slot])
		w.writeTrainedSkill(i, &hero, slot, w.game.skillAward.heldLevel(w.rules, hero.SkillXP[slot]))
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
	for k := range worn {
		worn[k].ObjectID = 0
	}
	if !w.remove([]EntityID{body.ID}) {
		return
	}
	w.takePooledDead(body.ID)
	w.createActor(hero, pack, worn, x, y, nearestFreeCell(x, y), false, actorCreationProfile{reuse: body.ID, keepsID: true})
}
