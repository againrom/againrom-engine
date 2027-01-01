package game

import (
	"image"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A ranged swing's own shot. The shooter's units.reg class names the
// projectiles.reg picture its swing releases and the swing tick the shot
// leaves on (ANIM-STATE-023). The shot is a World projectile record built on
// that tick (SAV-1129, SAV-1130), at a unit or at a structure (SAV-1197): the
// World advances it, SAVE writes it and a LOAD continues it. The world still
// resolves the blow on its own countdown, which is independent of the record
// (SAV-1132).

// unitShots is the map world's memory of ranged swings and of the records
// in flight: the wind-up that opened each entity's current run, and each
// smoke-leaving record's trail.
type unitShots struct {
	run map[sim.EntityID]sim.AttackPhase
	// replaced marks a run a turn or a step took over; late marks a strike
	// loaded while the last picture still ran, which got no run of its own.
	replaced, late map[sim.EntityID]bool
	// trail is each smoke-leaving record's trail, oldest first: the point
	// each driver call started from, at most six (ANIM-140). No record stores
	// it, so a LOAD starts it empty (SAV-1193).
	trail map[uint16][]image.Point
	// premove is each smoke-leaving record's point before this tick's step.
	premove map[uint16]image.Point
	// high marks each record a flying unit launched. No record stores it.
	high map[uint16]bool
}

// begin records the wind-up phase that opened id's run; end forgets it.
func (s *unitShots) begin(id sim.EntityID, phase sim.AttackPhase) {
	if s.run == nil {
		s.run = make(map[sim.EntityID]sim.AttackPhase)
	}
	s.run[id] = phase
	delete(s.replaced, id)
	delete(s.late, id)
}

func (s *unitShots) end(id sim.EntityID) {
	delete(s.run, id)
	delete(s.replaced, id)
	delete(s.late, id)
}

func (s *unitShots) replace(id sim.EntityID) {
	if s.replaced == nil {
		s.replaced = make(map[sim.EntityID]bool)
	}
	s.replaced[id] = true
}

func (s *unitShots) drop(id sim.EntityID) {
	if s.late == nil {
		s.late = make(map[sim.EntityID]bool)
	}
	s.late[id] = true
}

// currentStrike is the wind-up that opened a unit's run, whether a turn or a
// step took the run over, and whether a strike loaded inside it got none.
type currentStrike struct {
	Phase    sim.AttackPhase
	Replaced bool `json:",omitempty"`
	Late     bool `json:",omitempty"`
}

func (s *unitShots) strike(id sim.EntityID) currentStrike {
	return currentStrike{Phase: s.run[id], Replaced: s.replaced[id], Late: s.late[id]}
}

func (s *unitShots) takeStrike(id sim.EntityID, k currentStrike) {
	s.begin(id, k.Phase)
	if k.Replaced {
		s.replace(id)
	}
	if k.Late {
		s.drop(id)
	}
}

// pictureRuns reports that id's last strike or cast picture still runs on this
// tick, so a strike loaded now is dropped (ANIM-RUN-004, R2-ENGINE-5776).
func (mw *mapWorld) pictureRuns(id sim.EntityID) bool {
	if _, held := mw.shots.run[id]; !held || mw.shots.replaced[id] {
		return false
	}
	c := mw.casterClass(id)
	return c != nil && mw.swing[id]+1 < len(c.Anim.AttackTrack)
}

// physical reports whether id's current run is a physical swing: one that
// opened in the charging wind-up and not in the casting one.
func (s *unitShots) physical(id sim.EntityID) bool { return s.run[id] == sim.AttackCharging }

// classShot is the picture class's ranged swing releases, the swing tick it
// leaves on, and whether this build draws that shot itself: from a loaded
// sheet, or as background deformation. A class naming no projectile, or one whose
// sheet did not load, answers drawn false and keeps the orange mark
// (entityDraws).
func (mw *mapWorld) classShot(class int32) (picture, delay int, drawn bool) {
	if mw.units == nil {
		return 0, 0, false
	}
	c := mw.units.Classes[class]
	if c == nil || c.Projectile == 0 {
		return 0, 0, false
	}
	return c.Projectile, c.ShootDelay, shotDrawn(mw.spells().Game, mw.projectiles, c.Projectile)
}

func shotDrawn(game rules.SpellGame, set *terrain.EffectSet, picture int) bool {
	return rules.PictureCapabilityOf(game, int32(picture)).Deformation && set.HasPicture(picture) || set.Sheet(picture) != nil
}

// advanceUnitShots hands the World this tick's swing clock, then keeps trails.
func (mw *mapWorld) advanceUnitShots() {
	mw.keepFlightStarts(mw.world.ReleaseClientShots(mw.shotClock).FlightStarts)
	mw.advanceShotTrails()
}

// shotClock is the tick of id's strike a shot is measured on: the run's own, or
// the strike's when a live run dropped the strike's message (ANIM-313).
func (mw *mapWorld) shotClock(id sim.EntityID) (int, bool) {
	if e, ok := mw.entity(id); ok && e.AttackPhase == sim.AttackCharging && (mw.shots.run[id] == sim.AttackCasting || mw.shots.late[id]) {
		return mw.world.WindUpElapsed(id)
	}
	return mw.swing[id], mw.shots.physical(id)
}

// airborne reports a unit drawn above its ground point, by the category and
// the player-character flag it is drawn with.
func (mw *mapWorld) airborne(id sim.EntityID) bool {
	e, ok := mw.entity(id)
	if !ok || mw.units == nil {
		return false
	}
	drawn := ui.MapEntity{DrawCategory: terrain.UnitCategoryFor(mw.units.Classes[e.Class], uint8(e.Decay)), PlayerCharacter: mw.isGuarded(id)}
	return drawn.Airborne()
}

// shotEnds is the heights a record flies from and to: the drawn heights of its
// shooter and of its target (AI-674, AI-675, MAGIC-713).
func (mw *mapWorld) shotEnds(p sim.SavedProjectile, row sim.SavedProjectileDriver) (from, to int) {
	air := mw.files().flight.airHeight
	if mw.shots.high[p.ID] {
		from = air
	}
	if row.HasTarget && !row.TargetDetached && !row.TargetStructure && mw.airborne(row.Target) {
		to = air
	}
	return from, to
}

// shotHeight is a record's own height now: the z a save gave it (ANIM-561),
// else one moved as its position is (ANIM-PROJ-025).
func (mw *mapWorld) shotHeight(p sim.SavedProjectile, row sim.SavedProjectileDriver) int {
	if p.Z != 0 {
		return int(p.Z)
	}
	from, to := mw.shotEnds(p, row)
	switch rules.EffectDriveOf(mw.spells().Game, p.Picture).Motion {
	case rules.EffectFollow:
		if row.HasTarget && p.ActionPhase > 0 {
			return to
		}
	case rules.EffectTravel:
		if total := int(p.ActionPhase) + int(p.ActionSegments); total > 0 {
			return from + (to-from)*int(p.ActionPhase)/total
		}
	}
	return from
}

// keepFlightStarts starts each smoke-leaving record's trail.
func (mw *mapWorld) keepFlightStarts(starts []sim.FlightStart) {
	for _, p := range starts {
		if p.HasShooter && mw.airborne(p.Shooter) {
			if mw.shots.high == nil {
				mw.shots.high = make(map[uint16]bool)
			}
			mw.shots.high[p.ID] = true
		}
		if mw.spells().TrailSlot(p.Picture) >= 0 {
			mw.shots.appendTrail(p.ID, image.Pt(int(p.X), int(p.Y)))
		}
	}
}

// noteShotPreMoves records, before the world steps, the point each armed
// record of a smoke-leaving picture will start this tick's driver call from.
func (mw *mapWorld) noteShotPreMoves() {
	clear(mw.shots.premove)
	d := mw.world.SavedWorldEffectDrivers()
	if d == nil {
		return
	}
	armed := map[uint16]bool{}
	for _, row := range d.Projectiles {
		armed[row.ID] = !row.Retired
	}
	for _, p := range mw.world.SavedProjectiles().Items {
		if armed[p.ID] && mw.spells().TrailSlot(p.Picture) >= 0 {
			if mw.shots.premove == nil {
				mw.shots.premove = make(map[uint16]image.Point)
			}
			mw.shots.premove[p.ID] = image.Pt(int(p.X), int(p.Y))
		}
	}
}

// appendTrail appends one point to a record's trail, dropping the oldest at
// the trail length (ANIM-140).
func (s *unitShots) appendTrail(id uint16, at image.Point) {
	if s.trail == nil {
		s.trail = make(map[uint16][]image.Point)
	}
	points := s.trail[id]
	if len(points) >= data.CastTrailLength {
		points = slices.Delete(points, 0, 1)
	}
	s.trail[id] = append(points, at)
}

// advanceShotTrails appends the pre-move point of each record that made a
// driver call this tick and forgets the trails of retired records.
func (mw *mapWorld) advanceShotTrails() {
	records := map[uint16]bool{}
	for _, p := range mw.world.SavedProjectiles().Items {
		records[p.ID] = true
	}
	for id, at := range mw.shots.premove {
		if records[id] {
			mw.shots.appendTrail(id, at)
		}
	}
	clear(mw.shots.premove)
	for id := range mw.shots.trail {
		if !records[id] {
			delete(mw.shots.trail, id)
		}
	}
	for id := range mw.shots.high {
		if !records[id] {
			delete(mw.shots.high, id)
		}
	}
	mw.forgetFlights(records)
}
