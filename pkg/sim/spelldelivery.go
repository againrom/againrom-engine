package sim

// A prepared effect keeps its power, rule and destination while its own clock
// runs, or, released, until the next effect pass. It owns no renderer object
// (MAGIC-DELIVERY-170). Target/source lifetime
// and the cell-centre metric are a bounded native policy.
type spellDelivery struct {
	ConstructSacrifice bool `json:",omitempty"`
	BirthTick          uint64
	FanHead            bool
	Caster, Target     EntityID
	HasCaster          bool
	FromX, FromY, X, Y int32
	Rule               SpellRule
	Power              int32
	Remaining          uint16
	AtCell             bool
	// Facing and FixedFacing are read by nothing: they keep the form of saves
	// whose deliveries carried the caster's facing.
	Facing           uint8
	FixedFacing      bool
	Payload          *SavedEffect   `json:",omitempty"`
	Released         bool           `json:",omitempty"`
	Current          *AreaSaveState `json:",omitempty"`
	TransportStopped bool           `json:",omitempty"`
	ChildStopped     bool           `json:",omitempty"`
	// TargetKind says whose ID Target is, a unit's or a building's.
	TargetKind AttackTargetKind `json:",omitempty"`
	// AimFine is where in cell (X, Y) an area lands.
	AimFine AimFine `json:",omitempty"`
	// Script: a mod's script cast it.
	Script bool `json:",omitempty"`
	// aim names the actor aimed at; it sets the countdown and AimFine and is
	// not kept.
	aim areaAim
	// fresh marks a delivery an order of this step made: the order acts with
	// the actors, behind the shared list, so its first count is the next step's.
	fresh bool
}

// areaAim is the actor an area spell was aimed at; Has is false for a cast at
// a cell. fine is the place in the cell a landing spell already has.
type areaAim struct {
	Target EntityID
	Has    bool
	fine   AimFine
}

// fixedDeliveryTicks is the wait of Lightning and Prismatic Spray, whatever
// the distance (ANIM-115, R2-ENGINE-1262).
const fixedDeliveryTicks = 10

// spellDeliveryRemaining is the countdown a new delivery starts at. A flight
// waits the truncated Euclidean distance in 1/256 cell units from the caster's
// current point to the aimed actor's cell and fine position over the row's
// speed (MAGIC-SHAPE-008, SAV-1155, R2-ENGINE-1568). An actor wider than one
// cell is aimed at its footprint centre less one sub-unit per axis, and a cast
// at a cell at the cell's centre (MAGIC-245).
func (w *World) spellDeliveryRemaining(d spellDelivery) uint16 {
	if spellArmOf(d.Rule.arm()).form != formFlight {
		return fixedDeliveryTicks
	}
	fx, fy := d.FromX*256+128, d.FromY*256+128
	if i := indexOfEntity(w.entities, d.Caster); d.HasCaster && i >= 0 {
		fx, fy = w.savedProjectileTargetPoint(w.entities[i])
	}
	return w.spellFlightTicks(d.Rule, fx, fy, d.X, d.Y, d.aim)
}

// spellFlightTicks is the flight of rule from a point to aim's actor, else to
// the cell (x, y).
func (w *World) spellFlightTicks(rule SpellRule, fx, fy, x, y int32, aim areaAim) uint16 {
	if rule.EffectSpeed <= 0 {
		return 0
	}
	tx, ty := x*256+128, y*256+128
	if i := indexOfEntity(w.entities, aim.Target); aim.Has && i >= 0 {
		tx, ty = w.unitAimPoint(&w.entities[i])
	}
	dx, dy := int64(tx)-int64(fx), int64(ty)-int64(fy)
	return uint16(min(isqrt64(dx*dx+dy*dy)/int64(rule.EffectSpeed), 0xffff))
}

// Speed 0 flight does not fire: the original divides by it (R2-ENGINE-1567/1568).
func flightWithoutSpeedRefusal(rule SpellRule) string {
	if rule.Delivery == 2 && rule.EffectSpeed == 0 {
		return "flying spell has zero effect speed"
	}
	return ""
}

func (w *World) queueSpellDelivery(d spellDelivery) {
	d.BirthTick, d.Script = w.tick, w.scripted.quiet
	if !d.Released {
		d.Remaining = w.spellDeliveryRemaining(d)
	}
	if d.AtCell {
		d.AimFine = w.aimFine(d.aim, d.X, d.Y)
		if d.HasCaster {
			if p := w.blessedCloud(d.Caster, d.Rule, d.Power); p != nil {
				d.Payload = p
				area := w.deliveryArea(d)
				d.Current = &area
			}
		}
	}
	d.aim = areaAim{}
	if row, ok := w.findSpell(uint32(d.Rule.ID)); ok && d.Rule.bookInstance {
		// The book's own reach is spent at the cast and the record of a flight
		// does not hold it, so the flight carries the row's, as a LOAD gives.
		d.Rule.MaxRange = row.MaxRange
	}
	d.Rule.bookInstance, d.Rule.itemCast = false, false
	d.Rule.Delivery = 1 // the child is already delivered when consumed
	if d.Payload == nil {
		d.Payload = w.flightPayload(d.Rule, d.Power, w.deliveryUnit(d))
	}
	w.prepareEffectAppend()
	w.deliveries = append(w.deliveries, d)
	w.noteEffectAppend(WorldEffectRef{Kind: EffectNativeDelivery, Index: uint32(len(w.deliveries) - 1)})
}

// flightPayload is what a spell in flight carries from its launch against unit,
// none for damage past the payload's width.
func (w *World) flightPayload(rule SpellRule, power int32, unit int) *SavedEffect {
	if spellDamageExceedsPayload(w.spellRow(), w.rules, rule, power) {
		return nil
	}
	p := w.writeSavedPayload(deliveryPayloadSource(rule, power, unit))
	return &p
}

// deliveryUnit is the index of the unit d falls on, below zero for none.
func (w *World) deliveryUnit(d spellDelivery) int {
	if d.TargetKind != AttackTargetUnit {
		return -1
	}
	return indexOfEntity(w.entities, d.Target)
}

func (w *World) queuePointDelivery(ci, ti int, rule SpellRule, power int32) bool {
	if ti < 0 || ti >= len(w.entities) || !w.reachesUnit(&w.entities[ti]) || !w.spellReleasesAt(w.entities[ti], rule) {
		return false
	}
	w.queueSpellDelivery(w.pointDelivery(ci, ti, rule, power))
	return true
}

func (w *World) pointDelivery(ci, ti int, rule SpellRule, power int32) spellDelivery {
	target := w.entities[ti]
	d := spellDelivery{Target: target.ID, X: target.X, Y: target.Y, Rule: rule, Power: power}
	if ci >= 0 && ci < len(w.entities) {
		caster := w.entities[ci]
		d.Caster, d.HasCaster, d.FromX, d.FromY = caster.ID, true, caster.X, caster.Y
	}
	return d
}

// layPoint is the one release of a point spell, whatever its source. A flight
// takes a carrier, and an arm that builds no effect acts at once. Every other
// effect is built here and waits in the world's list for the next effect pass,
// which gives it to the target before any unit acts (MAGIC-938, MAGIC-939,
// R2-ENGINE-6250, R2-ENGINE-6251). Every installed row has Delivery 1 or 2; a
// row without the column keeps the timing SpellRule states for it.
func (w *World) layPoint(ci, ti int, rule SpellRule, power int32) bool {
	if rule.Delivery != 1 || !pointEffectNeedsOwner(rule) {
		return w.ordinaryEffect(ci, ti, rule, power)
	}
	if ti < 0 || ti >= len(w.entities) || !w.spellActsOn(w.entities[ti], rule) || w.runeStopsCast(ci, rule) {
		return false
	}
	d := w.pointDelivery(ci, ti, rule, power)
	d.Released = true
	if !rule.Damaging {
		kind, _, duration, mode := w.pointEffect(ti, rule, power)
		if kind == EffectNone && !secondBlankCurse(w.spellRow(), rule) {
			return false
		}
		payload := w.writeSavedPayload(deliveryPayloadSource(rule, power, ti))
		// A row no original payload holds is built, and draws, where it lands.
		if SavedAreaPayloadSupported(w, &payload) && effectIsTimed(mode) {
			drawn, lasts := w.drawnEffectDuration(ti, rule, power, duration)
			if !lasts {
				return false
			}
			payload.E40 = payload.E40&0xffff | uint32(drawn)<<16
		}
		d.Payload = &payload
	}
	w.queueSpellDelivery(d)
	return true
}

// layArea is the one release of an area spell. A staged area builds its object
// at once and runs its first stage in the next effect pass; any other waits as
// a whole, so a blow falls there and a cloud is painted there and counts from
// the pass behind (MAGIC-939, R2-ENGINE-6251).
func (w *World) layArea(aim areaAim, rule SpellRule, power uint16, caster EntityID, hasCaster bool, fromX, fromY, x, y int32, obs *castObs) bool {
	if rule.Delivery != 1 || areaModeFor(rule) == areaModeRing {
		return w.landAreaAimed(aim, rule, power, caster, hasCaster, fromX, fromY, x, y, obs)
	}
	if w.areaLandingRefusal(rule, power, x, y) != "" {
		return false
	}
	w.queueSpellDelivery(spellDelivery{Caster: caster, HasCaster: hasCaster, FromX: fromX, FromY: fromY, X: x, Y: y,
		Rule: rule, Power: areaPowerWord(power), AtCell: true, Released: true, aim: aim})
	return true
}

// preparePrismatic queues one delivery per selected victim, in output order.
func (w *World) preparePrismatic(ci, ti int, rule SpellRule, power int32, itemCast bool) []CastVictim {
	if ti < 0 || ti >= len(w.entities) || !w.spellActsOn(w.entities[ti], rule) {
		return nil
	}
	var victims []CastVictim
	for _, i := range w.prismaticVictims(ci, ti, rule, power) {
		if !w.queuePointDelivery(ci, i, rule, power) {
			continue
		}
		victims = append(victims, CastVictim{ID: w.entities[i].ID, X: w.entities[i].X, Y: w.entities[i].Y})
		if ci >= 0 && !itemCast {
			w.awardBookCast(ci, rule.ID)
		}
	}
	return victims
}

func (w *World) stepSpellDeliveries(obs *castObs) { w.stepWorldSpellEffects(obs) }

func (w *World) applySpellDelivery(d spellDelivery, obs *castObs) {
	defer w.quietly(d.Script)()
	if d.AtCell {
		current := d.Current
		if d.ConstructSacrifice && current != nil {
			v := *current
			src := deliveryPayloadSource(d.Rule, d.Power, -1)
			if ci := indexOfEntity(w.entities, d.Caster); d.HasCaster && ci >= 0 {
				base, spread := sacrificeDamage(w.entities[ci], uint16(d.Power))
				src.damage, src.base, src.spread = base != 0 || spread != 0, int64(base), int64(spread)
			}
			v.Payload = w.writeSavedPayload(src)
			current = &v
			// The ordinary graph carries only the unconstructed Effect/E0C
			// placeholder for a deferred sacrifice. Let the impact-time rule
			// build the area in that case; an edited direct-damage payload stays
			// explicit and is therefore retained through the landing.
			if d.Current.Payload.IsPlain() && d.Current.Payload.E0C == uint8(d.Rule.ID) {
				current = nil
			}
		}
		w.landAreaAimed(areaAim{fine: d.AimFine}, d.Rule, uint16(d.Power), d.Caster, d.HasCaster, d.FromX, d.FromY, d.X, d.Y, obs, current)
		return
	}
	if d.TargetKind == AttackTargetStructure {
		if si := indexOfStructure(w.structures, StructureID(d.Target)); si >= 0 {
			rule, power := d.Rule, d.Power
			if d.Payload != nil && d.Payload.IsDirectDamage() {
				w.applySavedDirectDamage(&rule, d.Payload, d.Power)
				power = 0
			}
			w.applyStructureSpell(&w.structures[si], rule, power)
			w.endFallenStructureAttacks(si)
		}
		return
	}
	ti := indexOfEntity(w.entities, d.Target)
	if ti < 0 {
		return
	}
	ci := -1
	if d.HasCaster {
		ci = indexOfEntity(w.entities, d.Caster)
	}
	if !w.spellActsOn(w.entities[ti], d.Rule) {
		w.damageTornBody(ci, ti, d)
		return
	}
	if d.Payload != nil && SavedAreaPayloadSupported(w, d.Payload) {
		w.applyFrozenPoint(ci, ti, d.Rule, d.Payload, d.Power)
		return
	}
	ids := w.listIDs(d.Rule, ci, ti)
	if w.ordinaryEffect(ci, ti, d.Rule, d.Power) {
		_, ti = w.listIndices(d.Rule, ids, ci, ti)
		// A raise took the target; the mark goes to the unit it raised.
		if raised := w.burst.raised; ti < 0 && raised != nil && spellArmOf(d.Rule.arm()).controlSpirit {
			ti = indexOfEntity(w.entities, *raised)
		}
		if ti >= 0 {
			w.markSpellEffect(ti, d.Rule.ID)
		}
	}
}

// damageTornBody is the waiting damage of a point effect on a body its teardown
// has passed: with an owner its health falls and the caster is paid (MAGIC-922).
func (w *World) damageTornBody(ci, ti int, d spellDelivery) {
	rule, power, body := d.Rule, d.Power, &w.entities[ti]
	if d.Payload != nil && SavedAreaPayloadSupported(w, d.Payload) {
		if read, ok := readSavedPayload(w, d.Payload); !ok || !read.direct {
			return
		}
		w.applySavedDirectDamage(&rule, d.Payload, d.Power)
		power = 0
	}
	if body.Owner == 0 || !w.reachesUnit(body) || untornActor(body) || !rule.Damaging || spellArmOf(rule.arm()).drain {
		return
	}
	base, spread := w.payloadPair(ci, rule, power)
	amount, _ := w.spellDamageAmount(ci, ti, base, spread, rule.School)
	body.loseHealth(amount)
	if amount > 0 {
		w.awardSpellDamage(ci, ti, rule, amount)
	}
}

// PendingSpellDeliveries is gameplay state, including off-screen casts.
func (w *World) PendingSpellDeliveries() int { return len(w.deliveries) }

func (w *World) bookAlreadyPaid(caster EntityID, spell uint16) bool {
	i, ok := w.bookCastIndex(caster)
	return ok && w.bookCasts[i].Paid && w.bookCasts[i].flight().Spell == spell
}

// admitPrismaticFan selects Prismatic Spray's primary and secondary victims and
// queues its deliveries at cast admission, before wind-up runs, for both book
// and scroll casts (MAGIC-487, R2-ENGINE-2236).
func (w *World) admitPrismaticFan(ci, ti int, rule SpellRule, power int32, itemCast bool) {
	first := len(w.deliveries)
	w.applyPrismaticItem(ci, ti, rule, power, itemCast)
	if len(w.deliveries) > first {
		w.deliveries[first].FanHead = true
	}
}

func (w *World) admitBookPayment(ci int, rule SpellRule) {
	if rule.Delivery == 0 {
		return
	}
	i, ok := w.bookCastIndex(w.entities[ci].ID)
	if !ok || w.bookCasts[i].Paid || w.paymentWaits(ci, w.bookCasts[i], rule) {
		return
	}
	debitBook(&w.entities[ci], rule)
	w.bookCasts[i].Paid = true
	w.startSpellAction(ci)
	f := w.bookCasts[i].flight()
	w.noteCastAt(w.entities[ci].ID, f.Target, f.AtCell)
	w.castStartHiding(w.entities[ci].ID, f.Target, f.AtCell)
	if laidAtInstall(rule) && !f.AtCell {
		ti := indexOfEntity(w.entities, f.Target)
		if ti >= 0 {
			level := int32(0)
			if rule.School < skillSlots {
				level = w.entities[ci].Skill[rule.School]
			}
			w.admitPrismaticFan(ci, ti, rule, spellPowerUnder(w.rules, rule, level, w.entities[ci].Mind), false)
		}
	}
}

// paymentWaits reports a cast whose admission pays nothing on this tick: its
// caster's turn still holds the wind-up, or its mana is short of the cost and
// the admission asks again on the next one. It pays on the tick after which
// the turn no longer holds, the tick a Teleport is presented (MAGIC-340,
// MOVE-107, MAGIC-TELEPORT-370, R2-ENGINE-544, R2-ENGINE-926).
func (w *World) paymentWaits(ci int, c bookCast, rule SpellRule) bool {
	return w.castHeldNextTick(ci, c) || !bookAffords(w.entities[ci], rule)
}

// Admission fan visuals are returned in the same Step that prepared them.
// BirthTick is also retained in a mid-flight save; LOAD does not replay it.
func (w *World) observeAdmissionFans(obs *castObs) {
	if obs == nil {
		return
	}
	for i, d := range w.deliveries {
		if !d.FanHead || d.BirthTick != w.tick {
			continue
		}
		ci, ti := indexOfEntity(w.entities, d.Caster), w.deliveryUnit(d)
		if ci < 0 || ti < 0 {
			continue
		}
		var victims []CastVictim
		for j := i; j < len(w.deliveries); j++ {
			p := w.deliveries[j]
			if j > i && p.FanHead || p.BirthTick != d.BirthTick || p.Caster != d.Caster || !spellArmOf(p.Rule.arm()).prismatic {
				break
			}
			victims = append(victims, CastVictim{ID: p.Target, X: p.X, Y: p.Y})
		}
		obs.recordFrom(w, ci, ti, d.Rule, false, d.FromX, d.FromY)
		obs.recordVictims(victims)
	}
}
