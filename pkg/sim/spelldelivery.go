package sim

// A prepared effect keeps its power, rule and destination while its own clock
// runs. It owns no renderer object (MAGIC-DELIVERY-170). Target/source lifetime
// and the cell-centre metric are the bounded native policy in DIV-1271.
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
	Facing             uint8
	FixedFacing        bool
	Payload            *SavedEffect   `json:",omitempty"`
	Released           bool           `json:",omitempty"`
	Current            *AreaSaveState `json:",omitempty"`
	TransportStopped   bool           `json:",omitempty"`
	ChildStopped       bool           `json:",omitempty"`
	// aim names the actor aimed at; it sets the countdown and is not kept.
	aim areaAim
}

// areaAim is the actor an area spell was aimed at; Has is false for a cast at
// a cell.
type areaAim struct {
	Target EntityID
	Has    bool
}

func spellDeliveryTicks(rule SpellRule, x, y, toX, toY int32) uint16 {
	if spellArmOf(rule.arm()).form != formFlight {
		return 10
	}
	if rule.EffectSpeed <= 0 {
		return 0
	}
	// Native actors are cell-centred; the original Position unit is 1/256 cell.
	distance := (cell{x: x, y: y}).chebyshevTo(cell{x: toX, y: toY}) * 256
	return uint16(distance / int64(rule.EffectSpeed))
}

// spellDeliveryRemaining is the countdown a new delivery starts at. A transport
// the game's flight row names waits the truncated Euclidean distance in 1/256
// cell units from the caster's current point to the aimed actor's cell and fine
// position over the row's speed (SAV-1155, R2-ENGINE-1568). An actor wider than
// one cell is aimed at its footprint centre less one sub-unit per axis, and a
// cast at a cell at the cell's centre (MAGIC-245). Other deliveries keep the
// Chebyshev distance (DIV-1271).
func (w *World) spellDeliveryRemaining(d spellDelivery) uint16 {
	if !flightsBySpeed[w.game.flight](d.Rule) || d.Rule.EffectSpeed <= 0 {
		return spellDeliveryTicks(d.Rule, d.FromX, d.FromY, d.X, d.Y)
	}
	fx, fy := d.FromX*256+128, d.FromY*256+128
	if i := indexOfEntity(w.entities, d.Caster); d.HasCaster && i >= 0 {
		fx, fy = w.savedProjectileTargetPoint(w.entities[i])
	}
	tx, ty := d.X*256+128, d.Y*256+128
	if i := indexOfEntity(w.entities, d.aim.Target); d.aim.Has && i >= 0 {
		tx, ty = w.savedProjectileTargetPoint(w.entities[i])
		if side := footprintSide(w.entities[i].TokenSize); side > 1 {
			// A footprint wider than one cell aims at its centre less one
			// sub-unit per axis, in sixteen bits (MAGIC-245).
			half := (side-1)*128 - 1
			tx, ty = int32(uint16(tx+half)), int32(uint16(ty+half))
		}
	}
	dx, dy := int64(tx)-int64(fx), int64(ty)-int64(fy)
	return uint16(min(isqrt64(dx*dx+dy*dy)/int64(d.Rule.EffectSpeed), 0xffff))
}

// flightRule names the transports that wait the Euclidean distance.
type flightRule uint8

const (
	// flightNamedRows: the first game's rows that carry speedFlight.
	flightNamedRows flightRule = iota
	// flightEveryRow: every second-game flight row; Lightning and Prismatic
	// Spray keep their fixed wait (R2-ENGINE-1262, R2-ENGINE-1567).
	flightEveryRow
)

var flightsBySpeed = [...]func(SpellRule) bool{
	flightNamedRows: func(r SpellRule) bool { return rowIDFliesBySpeed(r.ID) },
	flightEveryRow:  func(r SpellRule) bool { return spellArmOf(r.arm()).form == formFlight },
}

// Speed 0 flight does not fire: the original divides by it (R2-ENGINE-1567/1568).
func flightWithoutSpeedRefusal(rule SpellRule) string {
	if rule.Delivery == 2 && rule.EffectSpeed == 0 {
		return "flying spell has zero effect speed"
	}
	return ""
}

func (w *World) queueSpellDelivery(d spellDelivery) {
	d.BirthTick = w.tick
	d.Remaining = w.spellDeliveryRemaining(d)
	d.aim = areaAim{}
	// Resolve the transient book flag into the immutable payload before SAVE.
	if d.Rule.bookInstance {
		d.Rule.Defensive = d.Rule.bookDefensive == 1
	}
	d.Rule.bookInstance, d.Rule.bookDefensive, d.Rule.itemCast = false, 0, false
	d.Rule.Delivery = 1 // the child is already delivered when consumed
	if !d.Rule.Damaging || !w.spellRow().wholeDamageColumns(d.Rule) {
		payload := w.preparedSpellPayload(d.Rule, d.Power, indexOfEntity(w.entities, d.Target))
		d.Payload = &payload
	}
	w.prepareEffectAppend()
	w.deliveries = append(w.deliveries, d)
	w.noteEffectAppend(WorldEffectRef{Kind: EffectNativeDelivery, Index: uint32(len(w.deliveries) - 1)})
}

func (w *World) queuePointDelivery(ci, ti int, rule SpellRule, power int32) bool {
	if ti < 0 || ti >= len(w.entities) || !spellTargetable(w.entities[ti], rule) {
		return false
	}
	target := w.entities[ti]
	d := spellDelivery{Target: target.ID, X: target.X, Y: target.Y, Rule: rule, Power: power}
	if ci >= 0 && ci < len(w.entities) {
		caster := w.entities[ci]
		d.Caster, d.HasCaster, d.FromX, d.FromY = caster.ID, true, caster.X, caster.Y
	}
	w.queueSpellDelivery(d)
	return true
}

// preparePrismatic queues one delivery per selected victim, in output order.
func (w *World) preparePrismatic(ci, ti int, rule SpellRule, power int32, itemCast bool) []CellPoint {
	if ti < 0 || ti >= len(w.entities) || prismaticBodyPrimary(w.entities[ti], rule) {
		return nil
	}
	var victims []CellPoint
	for _, i := range w.prismaticVictims(ci, ti, rule, power) {
		if !w.queuePointDelivery(ci, i, rule, power) {
			continue
		}
		victims = append(victims, CellPoint{X: w.entities[i].X, Y: w.entities[i].Y})
		if ci >= 0 && !itemCast {
			w.awardBookCast(ci, rule.ID)
		}
	}
	return victims
}

func (w *World) stepSpellDeliveries(obs *castObs) { w.stepWorldSpellEffects(obs) }

func (w *World) applySpellDelivery(d spellDelivery, obs *castObs) {
	if d.AtCell {
		current := d.Current
		if d.ConstructSacrifice && current != nil {
			v := *current
			v.Payload = w.preparedSpellPayload(d.Rule, d.Power, -1)
			if ci := indexOfEntity(w.entities, d.Caster); d.HasCaster && ci >= 0 {
				base, spread := sacrificeDamage(w.entities[ci], uint16(d.Power))
				if base != 0 || spread != 0 {
					v.Payload = savedSpellEffect(uint8(d.Rule.ID), savedSpellParts{direct: true, base: uint8(base), spread: uint8(spread), school: d.Rule.School})
				}
			}
			current = &v
			// The ordinary graph carries only the unconstructed Effect/E0C
			// placeholder for a deferred sacrifice. Let the impact-time rule
			// build the area in that case; an edited direct-damage payload stays
			// explicit and is therefore retained through the landing.
			if d.Current.Payload.IsPlain() && d.Current.Payload.E0C == uint8(d.Rule.ID) {
				current = nil
			}
		}
		w.landAreaFacing(d.Rule, uint16(d.Power), d.Caster, d.HasCaster, d.FromX, d.FromY, d.X, d.Y, d.Facing, d.FixedFacing, obs, current)
		return
	}
	ti := indexOfEntity(w.entities, d.Target)
	if ti < 0 || !spellTargetable(w.entities[ti], d.Rule) {
		return
	}
	ci := -1
	if d.HasCaster {
		ci = indexOfEntity(w.entities, d.Caster)
	}
	if d.Payload != nil && SavedAreaPayloadSupported(d.Payload) {
		w.applyFrozenPoint(ci, ti, d.Rule, d.Payload)
		return
	}
	ids := w.summonIDs(d.Rule, ci, ti)
	if w.ordinaryEffect(ci, ti, d.Rule, d.Power) {
		_, ti = w.summonIndices(ids, ci, ti)
		w.markSpellEffect(ti, d.Rule.ID)
	}
}

// PendingSpellDeliveries is gameplay state, including off-screen casts.
func (w *World) PendingSpellDeliveries() int { return len(w.deliveries) }

func (w *World) bookAlreadyPaid(caster EntityID, spell uint32) bool {
	i, ok := w.bookCastIndex(caster)
	return ok && w.bookCasts[i].Spell == uint16(spell) && w.bookCasts[i].Paid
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
	if !ok || w.bookCasts[i].Paid || w.paymentAwaitsFacing(ci, w.bookCasts[i], rule) {
		return
	}
	debitBook(&w.entities[ci], rule)
	w.bookCasts[i].Paid = true
	w.startSpellAction(ci, castBookPaid)
	f := w.bookCasts[i].flight()
	w.castStartHiding(w.entities[ci].ID, f.Target, f.AtCell)
	if spellArmOf(rule.arm()).prismatic && rule.Delivery == 2 && !f.AtCell {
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

// castPayTimeRule is when a book cast at another unit or a cell pays.
type castPayTimeRule uint8

const (
	// payAtOrder: the order pays, before its caster turns.
	payAtOrder castPayTimeRule = iota
	// payAtAdmission: the admission pays on the tick after which its
	// caster's turn no longer holds the wind-up, the tick a Teleport is
	// presented; short of the cost it refuses there (MAGIC-340, MOVE-107,
	// MAGIC-TELEPORT-370).
	payAtAdmission
	// payAtWindUp: the wind-up start facing the aim pays; short of the cost
	// it is asked again next tick (R2-ENGINE-543, R2-ENGINE-544,
	// R2-ENGINE-926).
	payAtWindUp
)

// paymentAwaitsFacing reports a cast whose payment waits for its caster's
// turn toward an aim that is not itself, or, at the wind-up start, for the
// cost.
func (w *World) paymentAwaitsFacing(ci int, c bookCast, rule SpellRule) bool {
	e := &w.entities[ci]
	switch w.game.castPayTime {
	case payAtAdmission:
		return w.castHeldNextTick(ci, c) || !bookAffords(*e, rule)
	case payAtWindUp:
		f := c.flight()
		return e.Turning() && (f.AtCell || f.Target != c.Caster) || !bookAffords(*e, rule)
	}
	return false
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
		ci, ti := indexOfEntity(w.entities, d.Caster), indexOfEntity(w.entities, d.Target)
		if ci < 0 || ti < 0 {
			continue
		}
		var victims []CellPoint
		for j := i; j < len(w.deliveries); j++ {
			p := w.deliveries[j]
			if j > i && p.FanHead || p.BirthTick != d.BirthTick || p.Caster != d.Caster || !spellArmOf(p.Rule.arm()).prismatic {
				break
			}
			victims = append(victims, CellPoint{X: p.X, Y: p.Y})
		}
		obs.recordFrom(w, ci, ti, d.Rule, false, d.FromX, d.FromY)
		obs.recordVictims(victims)
	}
}
