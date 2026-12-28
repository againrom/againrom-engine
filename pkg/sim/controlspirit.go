package sim

import (
	"math"
	"slices"

	"againrom/pkg/rules"
)

const consumedCorpseStage uint8 = 5

// freshBodyHP is the first health of a torn-down body: the top of the ladder's
// first rung.
const freshBodyHP = decayBonesHP - 1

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
	fallAtZero  bool
	creation    actorCreationProfile
	// search is the row of the radius-zero placement on the corpse's cell.
	search placeSearch
}

// firstCorpseRaise places through the first game's positioning row, the one
// instant 17 runs, at radius zero (MAGIC-539).
var firstCorpseRaise = corpseRaiseProfile{
	kinds: []corpseRaiseKind{{stage: DecayBones}}, prefer: true, healthFloor: math.MinInt32, fallAtZero: true, search: placeSearch{},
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
	if e.Alive() || e.InLife(LifeConsumed) || p.excludeUndead && e.TypeID >= 82 && e.TypeID <= 98 {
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

func bonesCorpse(e Entity) bool { return !e.Alive() && e.Decay == DecayBones }

// A pick of a body outside the actor walk holds its cell through wind-up.
func (w *World) heldCorpseCell(id EntityID, spell int64) (CellPoint, bool) {
	if w.spellIDTakesBody(spell) {
		for _, r := range w.originalDead {
			if r.ID == id && r.heldBody() {
				return CellPoint{X: int32(r.terminal.Cell & 255), Y: int32(r.terminal.Cell >> 8)}, true
			}
		}
	}
	return CellPoint{}, false
}

// controlSpiritCorpseAt applies kind priority, then dead-list order at the
// cell; the target itself is not read (MAGIC-539, R2-ENGINE-780); -1 when
// none.
func (w *World) controlSpiritCorpseAt(x, y int32) int {
	p := w.corpseRaiseProfile()
	corpses := w.corpseList()
	for _, k := range p.kinds {
		for _, i := range corpses {
			e := w.corpseAt(i)
			if _, ok := p.kind(e); ok && e.Decay == k.stage && e.X == x && e.Y == y {
				return i
			}
		}
	}
	return -1
}

// raiseControlSpirit applies the corpse profile and the shared actor builder.
// The caller's indices are stale afterwards. A refused placement leaves the
// corpse consumed and raises nothing (MAGIC-251, R2-ENGINE-782).
func (w *World) raiseControlSpirit(ci, ti int) (consumed bool, raised EntityID) {
	e := w.corpseAt(ti)
	ti = w.controlSpiritCorpseAt(e.X, e.Y)
	if ti < 0 {
		return false, 0
	}
	return w.raiseCorpse(ci, ti, false)
}

// raiseCorpse is raiseControlSpirit on the corpse at index ti. With minted the
// raised unit takes a new id and never a dead one's, so that the corpse goes on
// answering as dead under its own (DIV-7024). A session hero's consumed body
// stays, unseen and never raised again, for his return (R2-ENGINE-5771).
func (w *World) raiseCorpse(ci, ti int, minted bool) (consumed bool, raised EntityID) {
	w.burst.raised = nil
	p := w.corpseRaiseProfile()
	next, available := w.NextEntityID()
	if !available {
		return false, 0
	}
	ghost, ok := w.raisedGhost(ci, ti, next, false)
	if !ok {
		return false, 0
	}
	initialised, _ := w.raisedGhost(ci, ti, next, true)
	corpse, caster := w.corpseAt(ti), w.entities[ci]
	if ti >= len(w.entities) {
		w.originalDead[ti-len(w.entities)].finishHeldBody()
	} else {
		w.entities[ti].setCurrentHealth(controlSpiritCorpseHP)
		w.entities[ti].Decay = DecayStage(consumedCorpseStage)
		if w.sessionHeroHeld(&corpse, true) && w.mainBody(corpse) {
			w.entities[ti].Decay, w.entities[ti].CorpseDecayed = decayLast, true
		} else if !w.remove([]EntityID{corpse.ID}) {
			w.entities[ti] = corpse
			return false, 0
		}
	}
	search := freeCellSearch(corpse.X, corpse.Y, placeExact, p.search)
	creation := p.creation
	if !minted {
		creation = w.poolCreation(creation)
	}
	if creation.keepsID && creation.reuse == corpse.ID {
		// The corpse was itself a unit of the reuse list, which the init rewrote
		// before the copies (R2-ENGINE-781).
		ghost = initialised
	}
	c, _ := w.raiseTemplate(corpse)
	id, err := w.createActor(ghost, c.Pack, c.Worn, caster.X, caster.Y, search, true, creation)
	if err != nil {
		return true, 0
	}
	w.dressAdded(id, c.Positions)
	w.burst.raised = &id
	if c.Name != "" {
		w.castObservation.recordCreatedActor(id, c.Name)
	}
	return true, id
}

// weaponKill is one killing blow of a weapon whose spell is cast on the body.
type weaponKill struct {
	caster, victim EntityID
	rule           SpellRule
}

// fellWeaponKills ends the fall of each body a killing blow just left for its
// weapon's spell, and returns those it can raise. The teardown drops the loot
// and pays the death. Each fall is reported: the body is gone before the step
// ends.
func (w *World) fellWeaponKills(obs *castObs) []weaponKill {
	kills := w.burst.kills
	w.burst.kills = nil
	return slices.DeleteFunc(kills, func(k weaponKill) bool {
		i := indexOfEntity(w.entities, k.victim)
		if i < 0 || indexOfEntity(w.entities, k.caster) < 0 || !w.endKilledFall(i) {
			return true
		}
		obs.recordFallen(k.victim)
		return false
	})
}

// endKilledFall tears body i down on its first rung, whatever health the blow
// left it, when the raise takes a body there. Another body is left as it is: a
// flyer or a summoned creature leaves none to raise, and a player's own hero
// stays for his defeat or his return.
func (w *World) endKilledFall(i int) bool {
	e := w.entities[i]
	if e.Alive() || e.Domain != DomainGround || e.summonKey != 0 || w.mainBody(e) {
		return false
	}
	e.HP = freshBodyHP
	e.Decay = w.game.decay.stage(e.HP)
	if _, ok := w.corpseRaiseProfile().kind(e); !ok {
		return false
	}
	if _, ok := w.raiseTemplate(e); !ok {
		return false
	}
	if _, ok := w.NextEntityID(); !ok {
		return false
	}
	walk := w.walk
	w.walk.unit, w.walk.waits = e.ID, false
	w.clearFelled(i)
	w.walk = walk
	w.entities[i].setCurrentHealth(freshBodyHP)
	w.entities[i].Dwell = 0
	if w.entities[i].readyForTeardown() {
		w.stepFallenBody(i)
		if w.rules.Listens(rules.Experience) || w.rules.Listens(rules.Kill) {
			i = indexOfEntity(w.entities, e.ID)
			if i < 0 {
				return false
			}
		}
	} else {
		w.entities[i].Decay = e.Decay
	}
	return w.entities[i].Decay == e.Decay
}

// raiseWeaponKills casts each weapon's spell on the body its blow left, after
// the kill has paid.
func (w *World) raiseWeaponKills(kills []weaponKill, obs *castObs) {
	for _, k := range kills {
		ai, ti := indexOfEntity(w.entities, k.caster), indexOfEntity(w.entities, k.victim)
		if ai >= 0 && ti >= 0 {
			w.landWeaponSpell(ai, ti, k.rule, obs)
		}
	}
	if len(kills) != 0 {
		w.recountROM2Activity()
	}
}
