package sim

import "math"

const consumedCorpseStage uint8 = 5

type corpseRaiseKind struct {
	stage      DecayStage
	name       string
	body       uint8
	fullHealth bool
}

type corpseRaiseProfile struct {
	kinds []corpseRaiseKind
	// prefer: one Ghost template, and a book cast must name a bones body.
	prefer, excludeUndead bool
	// healthFloor is the least health the raise gives; the first game has none.
	healthFloor int32
	creation    actorCreationProfile
	// search is the row of the radius-zero placement on the corpse's cell.
	search placeSearch
}

// firstCorpseRaise places through the first game's positioning row, the one
// instant 17 runs, at radius zero (MAGIC-539).
var firstCorpseRaise = corpseRaiseProfile{
	kinds: []corpseRaiseKind{{stage: DecayBones}}, prefer: true, healthFloor: math.MinInt32, search: placeSearch{},
	creation: actorCreationProfile{inherited: true, transient: true},
}

var secondCorpseRaise = corpseRaiseProfile{
	kinds:         []corpseRaiseKind{{2, "F_Zombie.1", 1, true}, {3, "F_Skeleton.1", 2, false}, {4, "Ghost", 0, false}},
	excludeUndead: true, search: secondGameSearch,
	creation: actorCreationProfile{transient: true, suppressRewards: true, pooled: true},
}

func RaisedCreatureNames() []string {
	var names []string
	for _, k := range secondCorpseRaise.kinds {
		names = append(names, k.name)
	}
	return names
}

func (w *World) corpseRaiseProfile() corpseRaiseProfile {
	for _, r := range w.spells {
		if r.runsArm(spiritArm) && w.spellRow().second(r).raise != nil {
			return *w.spellRow().second(r).raise
		}
	}
	return firstCorpseRaise
}

func (p corpseRaiseProfile) kind(e Entity) (corpseRaiseKind, bool) {
	if e.Alive() || p.excludeUndead && e.TypeID >= 82 && e.TypeID <= 98 {
		return corpseRaiseKind{}, false
	}
	for _, k := range p.kinds {
		if e.Decay == k.stage {
			return k, true
		}
	}
	return corpseRaiseKind{}, false
}

func (w *World) raiseTemplate(e Entity) (SpellCreature, bool) {
	p := w.corpseRaiseProfile()
	if p.prefer {
		return SpellCreature{Actor: NewActor(ActorDefinition(w.ghost), ActorPlacement{})}, w.ghost.Raisable()
	}
	k, ok := p.kind(e)
	if !ok {
		return SpellCreature{}, false
	}
	return w.spellCreature(k.name)
}

type controlSpiritRaise struct {
	Caster EntityID
	X, Y   int32
}

func bonesCorpse(e Entity) bool { return !e.Alive() && e.Decay == DecayBones }

// controlSpiritCorpseAt applies kind priority, then dead-list order at the
// cell; the target itself is not read (MAGIC-539, R2-ENGINE-780); -1 when
// none.
func (w *World) controlSpiritCorpseAt(x, y int32) int {
	p := w.corpseRaiseProfile()
	corpses := w.corpseList()
	for _, k := range p.kinds {
		for _, i := range corpses {
			e := w.entities[i]
			if _, ok := p.kind(e); ok && e.Decay == k.stage && e.X == x && e.Y == y {
				return i
			}
		}
	}
	return -1
}

// queueControlSpirit admits a weapon or item release; its caller keeps entity
// indices, so drainControlSpirit consumes the corpse later. Only the target's
// cell is read.
func (w *World) queueControlSpirit(ai, ti int) bool {
	if ai < 0 || ai >= len(w.entities) || ti < 0 || ti >= len(w.entities) {
		return false
	}
	if _, ok := w.NextEntityID(); !ok {
		return false
	}
	x, y := w.entities[ti].X, w.entities[ti].Y
	corpse := w.controlSpiritCorpseAt(x, y)
	if corpse < 0 {
		return false
	}
	if _, ok := w.raiseTemplate(w.entities[corpse]); !ok {
		return false
	}
	corpses := 0
	for _, e := range w.entities {
		if _, ok := w.corpseRaiseProfile().kind(e); ok && e.X == x && e.Y == y {
			corpses++
		}
	}
	claimed := 0
	for _, r := range w.burst.raises {
		if r.X == x && r.Y == y {
			claimed++
		}
	}
	if claimed >= corpses {
		return false
	}
	w.burst.raises = append(w.burst.raises, controlSpiritRaise{Caster: w.entities[ai].ID, X: x, Y: y})
	return true
}

func (w *World) drainControlSpirit() {
	queue := w.burst.raises
	w.burst.raises = nil
	for _, r := range queue {
		ci := indexOfEntity(w.entities, r.Caster)
		if ci < 0 {
			continue
		}
		ti := w.controlSpiritCorpseAt(r.X, r.Y)
		if ti < 0 {
			continue
		}
		if _, raised := w.raiseControlSpirit(ci, ti); raised != 0 {
			w.markSpellEffect(indexOfEntity(w.entities, r.Caster), w.controlSpiritSpell())
			w.markSpellEffect(indexOfEntity(w.entities, raised), w.controlSpiritSpell())
		}
	}
}

// raiseControlSpirit applies the corpse profile and the shared actor builder.
// The caller's indices are stale afterwards. A refused placement leaves the
// corpse consumed and raises nothing (MAGIC-251, R2-ENGINE-782).
func (w *World) raiseControlSpirit(ci, ti int) (consumed bool, raised EntityID) {
	p := w.corpseRaiseProfile()
	ti = w.controlSpiritCorpseAt(w.entities[ti].X, w.entities[ti].Y)
	if ti < 0 {
		return false, 0
	}
	next, available := w.NextEntityID()
	if !available {
		return false, 0
	}
	ghost, ok := w.raisedGhost(ci, ti, next, false)
	if !ok {
		return false, 0
	}
	initialised, _ := w.raisedGhost(ci, ti, next, true)
	corpse, caster := w.entities[ti], w.entities[ci]
	w.entities[ti].setCurrentHealth(controlSpiritCorpseHP)
	w.entities[ti].Decay = DecayStage(consumedCorpseStage)
	if !w.remove([]EntityID{corpse.ID}) {
		w.entities[ti] = corpse
		return false, 0
	}
	search := freeCellSearch(corpse.X, corpse.Y, placeExact, p.search)
	creation := w.poolCreation(p.creation)
	if creation.reuse != 0 && creation.reuse == corpse.ID {
		// The pool returned the consumed corpse itself (R2-ENGINE-781); a reuse of 0
		// is no pooled unit, the id is minted.
		ghost = initialised
	}
	c, _ := w.raiseTemplate(corpse)
	id, err := w.createActor(ghost, c.Pack, c.Worn, caster.X, caster.Y, search, true, creation)
	if err != nil {
		return true, 0
	}
	w.burst.raised = id
	if c.Name != "" {
		w.castObservation.recordCreatedActor(id, c.Name)
	}
	return true, id
}
