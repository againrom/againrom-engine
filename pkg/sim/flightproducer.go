package sim

import "slices"

// FlightInputs is the one record producer's immutable input.
type FlightInputs struct {
	Pictures  map[int32]FlightPicture
	Classes   map[int32]FlightClass
	ClassRule FlightClassRule
	Profile   FlightProfile
}

// FlightProfile is how the games' producers differ; zero is the first game's.
// ShotsNeedArt: a shot needs a picture the client draws.
type FlightProfile struct {
	Release      FlightRelease
	ShotsNeedArt bool
}

// FlightRelease is a game's release clock: the step's, a shot on the actor's
// FlightRun, or the client's, after its observation and on its swing clock.
type FlightRelease uint8

const (
	ReleaseInStep FlightRelease = iota
	ReleaseAtClient
)

type FlightPicture struct {
	Present                bool
	Phases                 uint16
	Homes                  bool
	LifeTicks, LifeDivisor int32
	SecondRecord           bool
	CellLife               int32
	Drawn                  bool
}

type FlightClass struct {
	Projectile, ShootDelay, TileSize int32
	CenterX, CenterY                 int32
	SelectionWidth, SelectionHeight  int32
	ShootOffset                      []int32
}

// FlightClassRule answers an actor's flight class from his current values.
type FlightClassRule func(Entity) int32

// FlightRun is the physical release clock of the current attack run.
type FlightRun struct {
	Active      bool
	Kind, Phase AttackPhase
	Elapsed     uint32
}

// FlightStart is a release driver call's starting point for a cosmetic trail,
// and the unit it leaves, when a unit made it.
type FlightStart struct {
	ID         uint16
	Picture    int32
	X, Y       int32
	Shooter    EntityID
	HasShooter bool
}

// Released is what a release outside the step observed.
type Released struct {
	FlightStarts    []FlightStart
	ProjectileMarks []ProjectileMark
}

// ShotClock answers a unit's swing count and whether his run is physical.
type ShotClock func(EntityID) (swing int, physical bool)

func (w *World) SetFlightInputs(in FlightInputs) {
	copy := FlightInputs{Pictures: make(map[int32]FlightPicture, len(in.Pictures)), Classes: make(map[int32]FlightClass, len(in.Classes)), ClassRule: in.ClassRule, Profile: in.Profile}
	for id, p := range in.Pictures {
		copy.Pictures[id] = p
	}
	for id, c := range in.Classes {
		c.ShootOffset = slices.Clone(c.ShootOffset)
		copy.Classes[id] = c
	}
	w.flightInputs = &copy
	w.SetBurstPhases(copy.Pictures[fireBallBurstPicture()].Phases)
}

func (w *World) HasFlightInputs() bool { return w.flightInputs != nil }

func (w *World) releasesInStep() bool {
	return w.flightInputs != nil && w.flightInputs.Profile.Release == ReleaseInStep
}

// SetClientClass stores the class a hero's visible equipment selects
// (HERO-APPEAR-042), as the front end derives it after an equipment change or a
// LOAD. An absent actor and one whose class is fixed refuse it.
func (w *World) SetClientClass(id EntityID, class int32) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ClientClassFixed {
		return false
	}
	w.entities[i].Class = class
	return true
}

// EquipmentClassRule answers the class an actor's worn items select once a
// step's equipment command has applied; false keeps his stored class. script
// is that a trigger's undress action changed them, which no order names.
type EquipmentClassRule func(w *World, id EntityID, script bool) (int32, bool)

// SetEquipmentClassRule binds the rule the following steps call after each
// Equip, Unequip and DropWorn command and undress action; nil unbinds it.
func (w *World) SetEquipmentClassRule(rule EquipmentClassRule) { w.equipmentClass = rule }

// reclassAfterEquipment stores the class the bound rule answers for entity i
// after an equipment command, so the rest of the step, its flight producer
// included, reads the class the new equipment selects (ANIM-107). A fixed
// class keeps its value, as SetClientClass refuses it.
func (w *World) reclassAfterEquipment(i int, script bool) {
	if w.equipmentClass == nil || i < 0 || i >= len(w.entities) || w.entities[i].ClientClassFixed {
		return
	}
	if class, ok := w.equipmentClass(w, w.entities[i].ID, script); ok {
		w.entities[i].Class = class
	}
}

func (w *World) flightClass(id EntityID) FlightClass {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return FlightClass{}
	}
	e := w.entities[i]
	class := e.Class
	if rule := w.flightInputs.ClassRule; rule != nil {
		class = rule(e)
	}
	return w.flightInputs.Classes[class]
}

// shotOffset is 8*(the facing's ShootOffset pair-Center) (MAGIC-261,
// SAV-1188, DIV-2656); false without a complete pair.
func (c FlightClass) shotOffset(facing uint8) (int32, int32, bool) {
	i := (int(facing>>4) - 8) & 14
	if len(c.ShootOffset) < i+2 {
		return 0, 0, false
	}
	return 8 * (c.ShootOffset[i] - c.CenterX), 8 * (c.ShootOffset[i+1] - c.CenterY), true
}

func (c FlightClass) selectionOffset() (int32, int32) {
	return c.SelectionWidth/2 - c.CenterX, c.SelectionHeight/2 - c.CenterY
}

// castOffset is the shot offset, or the selection fallback without one and
// for a two-record picture, plus 128*(TileSize-1) (DIV-2663).
func (c FlightClass) castOffset(facing uint8, second bool) (int32, int32) {
	x, y, ok := c.shotOffset(facing)
	if !ok || second {
		x, y = c.selectionOffset()
	}
	a := (max(c.TileSize, 1) - 1) * 128
	return x + a, y + a
}

// shotTick is the run's swing count a class's shot leaves on: the swing loads
// on count zero, the original's start tick, and the shot is built ShootDelay
// ticks after it (SAV-1153, SAV-1157).
func (c FlightClass) shotTick() int64 { return max(int64(c.ShootDelay), 0) }

// segments is the life of a cast object, by its picture alone: the sender
// writes one word, whatever the caster (MAGIC-CASTSPAWN-033, R2-ENGINE-445).
// dx and dy are fine units, and a distance below the divisor gives no step
// (MAGIC-692).
func (p FlightPicture) segments(dx, dy int32) int32 {
	if p.LifeDivisor > 0 {
		return int32(isqrt64(int64(dx)*int64(dx)+int64(dy)*int64(dy))) / p.LifeDivisor
	}
	return p.LifeTicks
}

// flightAim is the point a flight's length is counted to: the centre of the
// target's footprint, or of the cell without a target unit (MAGIC-692).
func (w *World) flightAim(target EntityID, atUnit bool, cx, cy int32) (int32, int32) {
	if i := indexOfEntity(w.entities, target); atUnit && i >= 0 {
		x, y := w.savedProjectileTargetPoint(w.entities[i])
		half := (footprintSide(w.entities[i].TokenSize) - 1) * 128
		return x + half, y + half
	}
	return cx*256 + 128, cy*256 + 128
}

func (w *World) flightPreMove(obs *castObs, start FlightStart) func(int32, int32) {
	start.ID = w.savedProjectiles.FreeIndex
	return func(x, y int32) {
		start.X, start.Y = x, y
		obs.flightStarts = append(obs.flightStarts, start)
	}
}

// flightMarks keeps first-call marks no step reports.
func (w *World) flightMarks(obs *castObs) func(ProjectileMark) {
	if w.castObservation != nil {
		return nil
	}
	return func(m ProjectileMark) { obs.projectileMarks = append(obs.projectileMarks, m) }
}

// releaseFlight releases one cast's records. The sender gives the start, the
// life and, in HasTarget, that a homing picture may follow Target.
func (w *World) releaseFlight(rec CastRecord, toX, toY int32, obs *castObs) (ids []uint16) {
	p := w.flightInputs.Pictures[rec.Picture]
	rec.Phases, rec.HasTarget = p.Phases, rec.HasTarget && p.Homes
	rec.AimX, rec.AimY = toX*256+128, toY*256+128
	for second := false; ; second = true {
		rec.PreMove = w.flightPreMove(obs, FlightStart{Picture: rec.Picture, Shooter: rec.Caster, HasShooter: !rec.Client})
		if id, ok := w.ReleaseCast(rec); ok {
			ids = append(ids, id)
		}
		if second || rec.Client || !p.SecondRecord {
			return ids
		}
		dx, dy := w.flightClass(rec.Caster).selectionOffset()
		rec.X, rec.Y = rec.AimX+dx, rec.AimY+dy
	}
}

func (w *World) produceCast(ev *CastEvent, obs *castObs) {
	ev.Produced = true
	if ev.Rider {
		return
	}
	picture := int32(ev.Spell)*2 + 8
	p := w.flightInputs.Pictures[picture]
	x, y, ok := w.ProjectilePoint(ev.Caster)
	ci := indexOfEntity(w.entities, ev.Caster)
	moved := ci < 0 || w.entities[ci].X != ev.FromX || w.entities[ci].Y != ev.FromY
	// A Teleport's start record stands at the cell of the cast, as the picture
	// comes before the move (MAGIC-TELEPORT-358, R2-ENGINE-5710).
	if !ok || p.SecondRecord && moved {
		x, y = ev.FromX*256+128, ev.FromY*256+128
	}
	tx, ty := w.flightAim(ev.Target, !ev.AtCell, ev.ToX, ev.ToY)
	dx, dy := w.flightClass(ev.Caster).castOffset(ev.Facing, p.SecondRecord)
	target, _ := w.Entity(ev.Target)
	ev.Records = append(ev.Records, w.releaseFlight(CastRecord{Caster: ev.Caster, Picture: picture, X: x + dx, Y: y + dy,
		Target: ev.Target, HasTarget: !ev.AtCell && (ev.Target != 0 || ProjectileTargetKey(target) != 0),
		Dir: (int32(ev.Facing) + 8) >> 4 & 15, AtUnit: !ev.AtCell, Segments: p.segments(tx-x, ty-y), Owner: ev.Owner, Mark: w.flightMarks(obs)},
		ev.ToX, ev.ToY, obs)...)
}

func (w *World) produceScriptCast(ev *ScriptCastEvent, obs *castObs) {
	ev.Produced = true
	picture := int32(ev.Spell)*2 + 8
	p := w.flightInputs.Pictures[picture]
	x, y, atUnit, segments := ev.FromX*256+128, ev.FromY*256+128, ev.Building || ev.AtUnit, int32(0)
	switch spellArmOf(w.spellArm(ev.Spell)).form {
	case formBolt:
		segments = 5
	case formFan:
		segments = p.segments(0, 0)
	default:
		// No client ID: delivery 2 alone (MAGIC-287).
		if rule, ok := w.findSpell(uint32(ev.Spell)); ev.Silent || !ok || rule.Delivery != 2 {
			return
		}
		tx, ty := w.flightAim(ev.Target, atUnit, ev.ToX, ev.ToY)
		segments = p.segments(tx-x, ty-y)
	}
	target, _ := w.Entity(ev.Target)
	ev.Records = append(ev.Records, w.releaseFlight(CastRecord{Picture: picture, X: x, Y: y, Client: true, Segments: segments,
		Target: ev.Target, HasTarget: atUnit && ProjectileTargetKey(target) != 0}, ev.ToX, ev.ToY, obs)...)
}

func (w *World) produceAreaBursts(paint *AreaPaint) {
	paint.Produced = true
	picture := int32(paint.Spell)*2 + 9
	p := w.flightInputs.Pictures[picture]
	if !p.Present {
		return
	}
	for _, c := range paint.Cells {
		w.ReleaseAreaBurst(AreaBurst{CellX: c.X, CellY: c.Y, Picture: picture, Segments: p.CellLife, Phases: p.Phases, Owner: paint.Owner})
	}
}

func (w *World) produceEvents(obs *castObs) {
	for i := range obs.scriptCasts {
		if !obs.scriptCasts[i].Produced {
			w.produceScriptCast(&obs.scriptCasts[i], obs)
		}
	}
	for i := range obs.casts {
		if !obs.casts[i].Produced {
			w.produceCast(&obs.casts[i], obs)
		}
	}
	for i := range obs.paints {
		if !obs.paints[i].Produced {
			w.produceAreaBursts(&obs.paints[i])
		}
	}
}

// ReleaseCasts builds the records of observed casts no step built.
func (w *World) ReleaseCasts(events []CastEvent) Released {
	return w.releaseObserved(castObs{casts: events})
}

// ReleaseScriptCasts is ReleaseCasts for cell-source casts.
func (w *World) ReleaseScriptCasts(events []ScriptCastEvent) Released {
	return w.releaseObserved(castObs{scriptCasts: events})
}

// ReleaseAreaPaints is ReleaseCasts for staged cells.
func (w *World) ReleaseAreaPaints(paints []AreaPaint) {
	w.releaseObserved(castObs{paints: paints})
}

func (w *World) releaseObserved(obs castObs) Released {
	if w.flightInputs == nil {
		return Released{}
	}
	w.produceEvents(&obs)
	return Released{FlightStarts: obs.flightStarts, ProjectileMarks: obs.projectileMarks}
}

// ReleaseClientShots builds each shot the client's swing clock puts on its
// class's release tick, for a World that releases at the client.
func (w *World) ReleaseClientShots(clock ShotClock) Released {
	if w.flightInputs == nil || w.flightInputs.Profile.Release != ReleaseAtClient || clock == nil {
		return Released{}
	}
	var obs castObs
	for i := range w.entities {
		e := w.entities[i]
		if w.stoneHeld(i) || !e.Alive() || !e.HasAttackTarget || e.Reach <= 1 {
			continue
		}
		swing, physical := clock(e.ID)
		if !physical {
			continue
		}
		c := w.flightClass(e.ID)
		if c.Projectile <= 0 || w.flightInputs.Profile.ShotsNeedArt && !w.flightInputs.Pictures[c.Projectile].Drawn {
			continue
		}
		if int64(swing) != c.shotTick() || !w.shotInReach(e) {
			continue
		}
		w.releaseShot(e, c, &obs)
	}
	return Released{FlightStarts: obs.flightStarts}
}

func (w *World) shotInReach(e Entity) bool {
	switch e.AttackTargetKind {
	case AttackTargetStructure:
		if at := indexOfStructure(w.structures, StructureID(e.AttackTarget)); at >= 0 {
			return InStructureReach(e, w.structures[at])
		}
	case AttackTargetUnit:
		if at := indexOfEntity(w.entities, e.AttackTarget); at >= 0 {
			return w.blowInReach(e, w.entities[at])
		}
	}
	return false
}

// releaseShot builds the record of a shot that leaves on this tick.
func (w *World) releaseShot(e Entity, c FlightClass, obs *castObs) {
	dx, dy, _ := c.shotOffset(e.Facing)
	w.ReleaseUnitShot(UnitShot{Shooter: e.ID, Picture: c.Projectile, Phases: w.flightInputs.Pictures[c.Projectile].Phases, OffsetX: dx, OffsetY: dy, PreMove: w.flightPreMove(obs, FlightStart{Picture: c.Projectile, Shooter: e.ID, HasShooter: true})})
}

func (w *World) produceUnitShots(obs *castObs) {
	for i := range w.entities {
		e := &w.entities[i]
		c := w.flightClass(e.ID)
		if c.Projectile <= 0 || e.Reach <= 1 {
			e.FlightRun = FlightRun{}
			continue
		}
		if w.stoneHeld(i) {
			continue
		}
		r := e.FlightRun
		if !e.Alive() || e.Turning() || !e.HasAttackTarget {
			e.FlightRun = FlightRun{}
			continue
		}
		windup := e.AttackPhase == AttackCharging || e.AttackPhase == AttackCasting
		if windup && e.AttackPhase != r.Phase {
			r = FlightRun{Active: true, Kind: e.AttackPhase, Elapsed: 0}
		} else if r.Active {
			if r.Elapsed < ^uint32(0) {
				r.Elapsed++
			}
		} else if windup {
			r = w.windingRun(*e)
		}
		if r.Active {
			r.Phase = e.AttackPhase
		} else {
			r = FlightRun{}
		}
		e.FlightRun = r
		if !r.Active || r.Kind != AttackCharging || e.Reach <= 1 {
			continue
		}
		if int64(r.Elapsed) != c.shotTick() || !w.shotInReach(*e) {
			continue
		}
		w.releaseShot(*e, c, obs)
	}
}

// windingRun is the run of a wind-up already under way.
func (w *World) windingRun(e Entity) FlightRun {
	n, ok := w.WindUpElapsed(e.ID)
	if !ok {
		n = 1
	}
	return FlightRun{Active: true, Kind: e.AttackPhase, Phase: e.AttackPhase, Elapsed: uint32(n)}
}

func (w *World) prepareFlightRuns() {
	if !w.releasesInStep() {
		return
	}
	for i := range w.entities {
		e := &w.entities[i]
		c := w.flightClass(e.ID)
		if c.Projectile <= 0 || e.Reach <= 1 {
			e.FlightRun = FlightRun{}
			continue
		}
		if e.FlightRun.Active || e.AttackPhase != AttackCharging && e.AttackPhase != AttackCasting {
			continue
		}
		e.FlightRun = w.windingRun(*e)
	}
}

func (w *World) produceFlights(obs *castObs) {
	if !w.releasesInStep() {
		return
	}
	w.produceEvents(obs)
	w.produceUnitShots(obs)
}
