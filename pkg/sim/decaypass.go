package sim

// The one corpse decay pass. Every caller walks its bodies through
// runDecayPass; what differs is a row of decayPassRows.

// decayClock says which of a pass's clocks are due this call.
type decayClock struct {
	Dead bool // the dead-list clock takes one health
	Live bool // the live-body clock takes one health
}

// decayPassRow is what one caller of the pass differs in. Every row states
// every field.
type decayPassRow struct {
	Before   []decayWalkRule // rows the pass runs first
	Walk     func(w *World, row *decayPassRow, clk decayClock)
	Takes    func(e *Entity) bool                  // the entity is on this pass's ladder
	Other    func(w *World, i int, clk decayClock) // a body the pass does not take
	Body     func(w *World, i int, clk decayClock) bool
	Fresh    func(e *Entity) bool // the body has not made its teardown yet
	Untarget func(w *World, id EntityID)
	OnGone   decayTeardown
	OnLeft   decayTeardown
}

var decayPassRows = [...]decayPassRow{
	sessionDecayWalk: {
		Before:   nil,
		Walk:     decayEntities,
		Takes:    sessionDecayBody,
		Other:    nil,
		Body:     sessionDecayBodyStep,
		Fresh:    decayNotRegistered,
		Untarget: (*World).clearInvalidTargetReferences,
		OnGone:   decayTeardown{Release: true, Expire: true},
		OnLeft:   decayTeardown{Release: true, Detach: true, Rank: true, Expire: true},
	},
	nativeDecayWalk: {
		Before:   nil,
		Walk:     decayEntities,
		Takes:    nativeDecayBody,
		Other:    nil,
		Body:     nativeDecayBodyStep,
		Fresh:    decayNotRegistered,
		Untarget: (*World).clearInvalidTargetReferences,
		OnGone:   decayTeardown{Release: true, Expire: true},
		OnLeft:   decayTeardown{Release: true, Detach: true, Rank: true, Expire: true},
	},
	sessionActorsWalk: {
		Before:   []decayWalkRule{heldRecordsWalk},
		Walk:     decayEntities,
		Takes:    terminalRegistryActor,
		Other:    decayLiveBody,
		Body:     sessionActorBodyStep,
		Fresh:    nil,
		Untarget: nil,
		OnGone:   decayTeardown{},
		OnLeft:   decayTeardown{},
	},
	nativeActorsWalk: {
		Before:   []decayWalkRule{heldRecordsWalk},
		Walk:     decayEntities,
		Takes:    terminalRegistryActor,
		Other:    nil,
		Body:     nativeActorBodyStep,
		Fresh:    nil,
		Untarget: nil,
		OnGone:   decayTeardown{},
		OnLeft:   decayTeardown{},
	},
	heldRecordsWalk: {
		Before:   nil,
		Walk:     decayHeldRecords,
		Takes:    nil,
		Other:    nil,
		Body:     nil,
		Fresh:    nil,
		Untarget: nil,
		OnGone:   decayTeardown{},
		OnLeft:   decayTeardown{},
	},
}

func sessionDecayBody(e *Entity) bool { return e.Decay == DecayFallen && !e.CorpseRemoved() }
func nativeDecayBody(e *Entity) bool  { return e.Decay != DecayNone }
func decayNotRegistered(e *Entity) bool {
	return !terminalRegistryActor(e)
}

// sessionDecayTeardown calls the dead ladder once at teardown, independently of
// the ordinary dead-list walk.
func sessionDecayTeardown(w *World, e *Entity) {
	if w.fullTick&1 == 0 {
		decaySessionHealth(e)
	}
}

// nativeDecayStep is the second game's corpse ageing, which the world pass and
// the death call both make: one health when the dead clock is due. It saturates at the
// representation's floor rather than wrapping. A hero body takes none at
// decayHeroHP, and the build's raise comes first (BuildRules.HeroBodyRaise).
func nativeDecayStep(w *World, e *Entity, clk decayClock) {
	hero := w.game.decay.heroBody(e.TypeID)
	if hero && w.build.HeroBodyRaise && heroBelowFloor(e.HP) && !e.InLife(LifeConsumed) {
		e.setCurrentHealth(decayHeroHP)
	}
	if clk.Dead && decayAges(e.HP) && e.InLife(LifeDecayWalk) && (!hero || !heroHeld(e.HP)) {
		e.setCurrentHealth(e.HP - 1)
	}
}

func sessionDecayBodyStep(w *World, i int, clk decayClock) bool {
	return w.decayDwellBody(i, sessionDecayTeardown)
}

// The death call ages the body it has stored (R2-ENGINE-4708).
func nativeDecayBodyStep(w *World, i int, clk decayClock) bool {
	return w.decayDwellBody(i, func(w *World, e *Entity) {
		nativeDecayStep(w, e, decayClock{Dead: w.SavedClock().deadDecayDue()})
	})
}

// nativeActorBodyStep ages one body of the dead list.
func nativeActorBodyStep(w *World, i int, clk decayClock) bool {
	nativeDecayStep(w, &w.entities[i], clk)
	return true
}

// sessionActorBodyStep takes one health from a dead-list body on the dead clock.
func sessionActorBodyStep(w *World, i int, clk decayClock) bool {
	if clk.Dead {
		if e := &w.entities[i]; !w.sessionHeroHeld(e, false) {
			decaySessionHealth(e)
		}
	}
	return true
}

// takeSummonedDeath stores the cap pass's death on a keyed summon at its
// dwell's end when the blow left it at -10 or below (R2-ENGINE-3038).
func (e *Entity) takeSummonedDeath() {
	if e.summonKey != 0 && decayAges(e.HP) {
		e.summonKey = 0
		e.setCurrentHealth(summonedDeathHP)
	}
}

// decayDwellBody ages the body's dwell and makes the teardown once the body is
// ready. It reports false when the body waits for a later tick.
func (w *World) decayDwellBody(i int, atTeardown func(*World, *Entity)) bool {
	e := &w.entities[i]
	// A living body with a dying mark keeps the rest of its countdown (UNIT-699).
	if e.Alive() {
		return false
	}
	if e.Dwell > 0 {
		// The pass that takes the dwell to zero only leaves; the teardown
		// is the next one's, and a mover that is not on the ground loses his
		// health there (MOVE-133, UNIT-650, R2-ENGINE-3014).
		if e.Dwell--; e.Dwell == 0 {
			e.clearAttack()
		}
		return false
	}
	if e.Decay == DecayFallen && e.Dwell == 0 {
		if e.Domain != DomainGround && !e.CorpseRemoved() {
			e.setCurrentHealth(noCorpseHP)
		}
		e.takeSummonedDeath()
	}
	if e.readyForTeardown() {
		if !w.dropTerminalLoot(i) {
			return false
		}
		e = &w.entities[i]
		w.writeMainCorpseHealth(i)
		atTeardown(w, e)
		w.markCorpseDecayed(i)
	}
	return true
}

// mainCorpseHP is the health the player's main character's body is written at
// when its teardown comes, whatever the blow left (AI-1001, R2-ENGINE-2214);
// the ladder then reads it as stage 4 at once. The party's other permanent
// members keep the health their blow left.
const mainCorpseHP = -50

// mainBody reports whether e is its player's main character. He leads the
// party, so he is the first main hero; in a session every player has his own,
// and no other unit of his is one.
func (w *World) mainBody(e Entity) bool {
	if hero, ok := w.innHero(e.Owner); w.visits && ok {
		return hero.ID == e.ID
	}
	return len(w.mainHeroes) > 0 && w.mainHeroes[0] == e.ID
}

// corpseHealth is the health e's body holds once its teardown has stored.
func (w *World) corpseHealth(e Entity) int32 {
	if w.mainBody(e) {
		return mainCorpseHP
	}
	return e.HP
}

// writeMainCorpseHealth is the teardown store of a main character's body.
func (w *World) writeMainCorpseHealth(i int) {
	if e := &w.entities[i]; e.HP != w.corpseHealth(*e) {
		e.setCurrentHealth(mainCorpseHP)
	}
}

// runDecayPass advances the bodies of one row by one call and removes the ones
// that have reached the bottom of the ladder. The rows it names run first, then
// its own walk.
func (w *World) runDecayPass(kind decayWalkRule, clk decayClock) {
	row := &decayPassRows[kind]
	for _, before := range row.Before {
		w.runDecayPass(before, clk)
	}
	row.Walk(w, row, clk)
}

// decayEntities walks the entities in ascending id.
func decayEntities(w *World, row *decayPassRow, clk decayClock) {
	var gone, expiring []EntityID
	for i := range w.entities {
		if !row.Takes(&w.entities[i]) {
			if row.Other != nil {
				row.Other(w, i, clk)
			}
			continue
		}
		out := w.decayEntity(row, i, clk)
		if out.Gone {
			gone = append(gone, w.entities[i].ID)
		}
		if out.Expire {
			expiring = append(expiring, w.entities[i].ID)
		}
	}
	for _, id := range expiring {
		x := unitLeave{way: corpseExpiry, id: id}
		x.apply(w, leaveActor)
	}
	if len(gone) != 0 {
		w.remove(gone, &unitLeave{way: recordDecayed})
	}
}

// decayEntity advances body i, which the row takes, by one call and settles its
// rung. The caller removes a body that is gone.
func (w *World) decayEntity(row *decayPassRow, i int, clk decayClock) decayOutcome {
	e := &w.entities[i]
	beforeHP, beforeStage := e.HP, e.Decay
	wasTargetable := e.OrdinaryTargetable()
	fresh := row.Fresh != nil && row.Fresh(e)
	untorn := untornActor(e)
	body := row.Body(w, i, clk)
	if row.Untarget != nil && untorn && !untornActor(&w.entities[i]) {
		row.Untarget(w, w.entities[i].ID)
	}
	if !body {
		return decayOutcome{}
	}
	e = &w.entities[i]
	out := w.settleDecay(decayCall{
		Index: i, HP: e.HP, Stage: e.Decay,
		Fresh:  fresh,
		OnGone: row.OnGone,
		OnLeft: row.OnLeft,
	})
	if row.Untarget != nil && wasTargetable && !e.OrdinaryTargetable() {
		row.Untarget(w, e.ID)
	}
	w.syncOriginalDeadState(*e, beforeHP, beforeStage)
	return out
}

func (r *originalDeadRecord) finishHeldBody() {
	r.terminal.Stage, r.terminal.HP, r.terminal.RuntimeID = consumedCorpseStage, controlSpiritCorpseHP, 0
	r.Source.State = r.terminal
	r.Raise, r.deadRank = DeadRaise{}, 0
}

// decayHeldRecords applies the dead-list ladder to records without an authored
// entity and publishes each mutation as the source state. It never replays
// teardown, drops, rewards or live-actor actions.
func decayHeldRecords(w *World, row *decayPassRow, clk decayClock) {
	for i := range w.originalDead {
		r := &w.originalDead[i]
		s := &r.terminal
		if !r.heldBody() {
			continue
		}
		beforeHP, beforeStage := s.HP, s.Stage
		if clk.Dead {
			s.HP--
		}
		if out := w.settleDecay(decayCall{
			Index: -1, HP: int32(s.HP), Stage: DecayStage(s.Stage),
			OnGone: row.OnGone, OnLeft: row.OnLeft,
		}); out.Gone {
			r.finishHeldBody()
			continue
		} else {
			s.Stage = uint8(out.Stage)
		}
		if beforeHP != s.HP || beforeStage != s.Stage {
			r.Source.State.HP, r.Source.State.Stage, r.Source.State.RuntimeID = s.HP, s.Stage, s.RuntimeID
		}
	}
}

// sessionHeroHeld reports a session map's hero body, at the hero floor or, with anyHealth, at any health. The
// body waits for its return and never leaves the ladder, whatever the blow left.
func (w *World) sessionHeroHeld(e *Entity, anyHealth bool) bool {
	return w.visits && decayLadder{heroFloor: true}.heroBody(e.TypeID) && (anyHealth || heroHeld(e.HP))
}
