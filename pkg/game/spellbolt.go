package game

import (
	"image"
	"math"

	"againrom/pkg/data"
	"againrom/pkg/render/terrain"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// spellBolt is one path figure's or shower's input: the two cells it runs
// between, the picture, the driver calls made and the figure seed. The flying
// object itself is a World record (flight.go); a path record is read into
// one spellBolt per link for the path producer.
type spellBolt struct {
	from, to image.Point
	picture  int
	owner    uint32
	// age is the record's actionphase, which reseeds the figure each call,
	// and phase the record's own phase (MAGIC-281).
	age, phase int

	// seed is the figure's own generator seed and tag the record tag the
	// second path picture adds its per-point phase from.
	seed uint32
	tag  int

	// launch is the object's start relative to the from cell's centre, in
	// ShotScale units (castOffset, MAGIC-261); end is its end in the to cell.
	launch, end image.Point

	// rise and toRise are the heights of the two ends above the ground.
	rise, toRise int
}

// healBurst is the client lifetime of one Heal or Drain shower. Its anchor is
// the target's application cell, deliberately fixed for the short effect: it
// survives target movement/removal without retaining a simulation object.
type healBurst struct {
	at      image.Point
	picture int
	owner   uint32
	seed    uint32
	tile    int
	drain   bool
	age     int
	// spawned, when above zero, limits the cohorts released: an overwritten
	// mark finishes the sparks it has shown and adds none.
	spawned int
}

const (
	healBurstLife    = 32
	healSpawnTicks   = 25 // countdown 32 through 8, inclusive
	healParticleLife = 8  // visible phases 0 through 7
)

type showerParticle struct {
	dx, depth int
}

// showerCohorts replays the retained deterministic particle policy from age
// zero. The target-mark claims do not establish its native recurrence.
func showerCohorts(b healBurst, through int) [][]showerParticle {
	tile := b.tile
	if tile < 1 {
		tile = 1
	}
	rng := boltRNG{state: b.seed}
	out := make([][]showerParticle, through+1)
	for tick := 0; tick <= through; tick++ {
		n := rng.next()%3 + 3
		cohort := make([]showerParticle, n)
		for i := range cohort {
			a := float64(rng.next()%360) * math.Pi / 180
			cohort[i] = showerParticle{
				dx:    int(math.Trunc(math.Cos(a) * float64(16*tile))),
				depth: int(math.Trunc(math.Sin(a) * float64(8*tile))),
			}
		}
		out[tick] = cohort
	}
	return out
}

// observeCasts gives released records their appearance. The caster's run and
// its sound came from the cast's admission (startCastRuns), so the release adds
// neither.
//
// A book cast and a staff's cast-diverted release each leave one cast record
// (SAV-1129, ANIM-147). A siege or weapon-spell rider leaves none and sounds
// no cast: it builds its area effect and transport only (ANIM-115, ANIM-313,
// R2-ENGINE-5774). Only Fire_Ball's blast and
// the staged stages build a burst record (ANIM-148).
func (mw *mapWorld) observeCasts(events []sim.CastEvent) (marks []sim.ProjectileMark) {
	for i, ev := range events {
		from := image.Point{X: int(ev.FromX), Y: int(ev.FromY)}
		to := image.Point{X: int(ev.ToX), Y: int(ev.ToY)}
		if !ev.Produced {
			marks = append(marks, mw.releaseObservedCasts(events[i:i+1])...)
			ev = events[i]
		}
		if ev.Produced {
			mw.keepCastLook(ev)
		}
		mw.scheduleBlastSound(ev.Spell, ev.Owner, from, to, ev.Weapon && !ev.Rider)
		target, targetPresent := mw.entity(ev.Target)
		if arm := mw.world.SpellArm(ev.Spell); sim.SpellArmHeals(arm) || sim.SpellArmDrains(arm) {
			if !ev.AtCell && targetPresent {
				marks = append(marks, sim.ProjectileMark{Target: target.ID,
					Picture: int32(data.CastPicture(int(ev.Spell))), Binding: target.SourceBinding})
			}
		}
	}
	return marks
}

func (mw *mapWorld) effectTileSize(id sim.EntityID) int {
	e, ok := mw.entity(id)
	if !ok || mw.units == nil {
		return 1
	}
	return markTileSize(mw.units.Classes[e.Class])
}

// chainTagCount is how many record tags the second path picture cycles through.
// The engine tags each generated set with its victim's loop index modulo seven,
// and that sheet holds seven blocks of five phases.
//
// recordPaths tags by the place in the cast's victim list, 0 for the only
// victim (MAGIC-275, R2-ENGINE-1516). The caster's victim array holds the chosen
// ids in order (MAGIC-SPRAY-136).
const chainTagCount = 7

// castSeed is the live seed rule: a replay draws the same bolt, and two casts
// in one tick differ. A weapon-borne release's caster is the attacker.
func castSeed(caster, target sim.EntityID, spell int) uint32 {
	return uint32(caster)*2654435761 + uint32(target)*2246822519 + uint32(spell) + 1
}

// fireBallBurstPicture is the stationary explosion behind spell 2. Its
// decoded 22-tick life over an 11-frame half clock would otherwise wrap its
// last visible tick from frame 10 back to frame 0 (ANIM-103).
const fireBallBurstPicture = 13

// seedRestoredRuns gives every entity restored mid-wind-up, and carrying no
// saved animation clock of its own, the run clock a
// fresh run would have reached: the phase memory advanceSwings compares
// against, and the swing count the action clock implies. Without it the first
// walk reads the restored run as one that has just begun and re-releases a
// shot already in flight. A run whose clock is unknown keeps the count one,
// past a release at tick zero. A cast without a saved run takes its place from
// the wind-up the World holds.
func (mw *mapWorld) seedRestoredRuns() {
	for _, e := range mw.world.EntityView() {
		if start, elapsed, ok := mw.world.CastWindUp(e.ID); ok && !mw.casting(e.ID) {
			mw.beginCastRun(start, elapsed)
		}
		if _, held := mw.phase[e.ID]; held || !windUp(e.AttackPhase) || !e.Alive() {
			continue
		}
		mw.phase[e.ID] = e.AttackPhase
		// Every first-game World stamps its action clock from the session
		// sub-tick the command drain reads (SESS-TICK-006), so the elapsed
		// count is the swing count a fresh run reached.
		n, ok := mw.world.WindUpElapsed(e.ID)
		if !ok {
			n = 1
		}
		if !mw.casting(e.ID) {
			mw.swing[e.ID] = n
		}
		mw.shots.begin(e.ID, e.AttackPhase)
	}
}

// castDistance is the caster-to-target distance in the engine's own position
// units, where one cell spans 256.
//
// IT IS AN INTEGER SQUARE ROOT and not a float. The engine converts a distance
// term with ftol, whose rounding is not published, so any form here is ours; an
// integer one is chosen so the one arithmetic a player can see reproduces on
// every machine. It truncates, so a diagonal crossing is at most one tick
// shorter than a real-valued term would give.
func castDistance(from, to image.Point) int {
	dx, dy := to.X-from.X, to.Y-from.Y
	return data.PictureCellUnits * isqrt(dx*dx+dy*dy)
}

// isqrt is the integer square root: the largest n with n*n <= v, and 0 for any
// v at or below 0. Newton's iteration from a power-of-two seed, so it terminates
// in a fixed number of steps at every input and divides by nothing that can be
// zero.
func isqrt(v int) int {
	if v <= 0 {
		return 0
	}
	x := v
	y := (x + 1) / 2
	for y < x {
		x = y
		y = (x + v/x) / 2
	}
	return x
}

// castRun is one caster's run of its class's Attack list: the list's length
// and the spell its AttackDelay hook sounds, 0 for none. The swing clock says
// which frame is drawn, -1 before the first.
type castRun struct {
	span  int
	spell uint16
}

// startCastRuns starts the run of each cast the step admitted: the caster
// class's Attack list, one frame per tick, with one sound at the class's
// AttackDelay (MAGIC-CASTANIM-029, R2-ENGINE-704). A cast admitted inside a
// live run starts none, as its message is dropped (ANIM-313, R2-ENGINE-704);
// a blow's run then plays to its end and still lets its missile go.
func (mw *mapWorld) startCastRuns(starts []sim.CastStart) {
	for _, s := range starts {
		// This tick's turn has ended the run before the message comes (ANIM-135).
		if e, ok := mw.entity(s.Caster); ok && e.Turning() {
			delete(mw.castRun, s.Caster)
		}
		// The last tick of a run is over when the next step's message comes.
		if r, live := mw.castRun[s.Caster]; live && mw.swing[s.Caster]+1 < r.span {
			continue
		}
		if c := mw.casterClass(s.Caster); c != nil && mw.shots.physical(s.Caster) &&
			mw.swing[s.Caster]+1 < len(c.Anim.AttackTrack) {
			mw.beginCastRun(sim.CastStart{Caster: s.Caster}, mw.swing[s.Caster])
			continue
		}
		mw.shots.begin(s.Caster, sim.AttackCasting)
		// advanceSwings counts this tick after the step, so a new run stands
		// one below its first frame.
		mw.beginCastRun(s, -1)
	}
}

// beginCastRun puts the caster into its class's run at frame swing. A class
// with no Attack list has no run and so no sound.
func (mw *mapWorld) beginCastRun(start sim.CastStart, swing int) {
	c := mw.casterClass(start.Caster)
	if c == nil || swing >= len(c.Anim.AttackTrack) {
		return
	}
	mw.castRun[start.Caster] = castRun{span: len(c.Anim.AttackTrack), spell: start.Spell}
	mw.swing[start.Caster] = swing
}

// casting reports that id is inside a cast run this tier is playing.
func (mw *mapWorld) casting(id sim.EntityID) bool {
	_, live := mw.castRun[id]
	return live
}

// endReplacedCastRun drops e's run when a turn or a step replaces it
// (ANIM-135). A strike loaded inside it gets no run (ANIM-313). A run that
// starts on this tick follows the caster's last turn step and stands.
func (mw *mapWorld) endReplacedCastRun(e *sim.Entity) {
	if e.Alive() && mw.swing[e.ID] < 0 {
		return
	}
	step, jump := mw.cellStep(e.ID, drawnCell(*e))
	moving := !jump && !mw.relocated[e.ID] && (step != image.Point{} || mw.world.ActorMotionActive(e.ID))
	if !e.Alive() || e.Turning() || moving {
		delete(mw.castRun, e.ID)
		mw.shots.replace(e.ID)
	}
}

// soundCastRun plays the run's sound on the frame its class names, at the
// caster's place then: a Teleport that has moved him sounds where he appears
// (ANIM-TELEPORT-172, R2-ENGINE-5711).
func (mw *mapWorld) soundCastRun(e *sim.Entity) {
	mw.playActorSound("cast-animation", castSpellSoundSlot(mw.spells(), mw.castRun[e.ID].spell), *e)
}

// advanceCastRuns drops the cast runs that have played out and those of actors
// the World no longer holds.
func (mw *mapWorld) advanceCastRuns() {
	for id, r := range mw.castRun {
		if _, held := mw.entity(id); !held || mw.swing[id] >= r.span {
			delete(mw.castRun, id)
		}
	}
}

func (mw *mapWorld) advanceHealBursts() {
	live := mw.healBursts[:0]
	for _, b := range mw.healBursts {
		b.age++
		if b.age < healBurstLife {
			live = append(live, b)
		}
	}
	mw.healBursts = live
}

// showerMarkRecords is the shared Heal/Drain geometry builder. The engine
// retains 25 cohorts and eight particle phases as a bounded presentation policy.
func showerMarkRecords(b healBurst) []terrain.EffectMark {
	tile := max(b.tile, 1)
	lastSpawn := min(b.age, healSpawnTicks-1)
	if b.spawned > 0 {
		lastSpawn = min(lastSpawn, b.spawned-1)
	}
	if b.age < 0 || b.age >= healBurstLife {
		return nil
	}
	first := max(lastSpawn-healParticleLife+1, 0)
	cohorts := showerCohorts(b, lastSpawn)
	step := int(math.Trunc(1 + float64(32*tile)/7))
	var out []terrain.EffectMark
	for tick := first; tick <= lastSpawn; tick++ {
		particleAge := b.age - tick
		if particleAge < 0 || particleAge >= healParticleLife {
			continue
		}
		dy := -step * particleAge
		if b.drain {
			dy = -32*tile + step*particleAge
		}
		for _, particle := range cohorts[tick] {
			out = append(out, terrain.EffectMark{DX: particle.dx, DY: dy, Depth: particle.depth, Record: b.picture, Phase: particleAge})
		}
	}
	return out
}

func (mw *mapWorld) healSpriteDraws() []ui.HealSprite {
	var out []ui.HealSprite
	for _, b := range mw.healBursts {
		sheet := mw.projectiles.Sheet(b.picture)
		if sheet == nil || sheet.Phases <= 0 {
			continue
		}
		base := image.Pt(b.at.X*ui.ShotScale, b.at.Y*ui.ShotScale)
		for _, m := range showerMarkRecords(b) {
			frame, _, ok := terrain.SelectEffectFrame(sheet, 0, m.Phase)
			if !ok {
				continue
			}
			pos := base.Add(image.Pt(m.DX, m.DY-m.Depth).Mul(boltUnitsPerPixel))
			out = append(out, ui.HealSprite{Cell: b.at, Pos: pos, Sheet: sheet, Frame: frame, Owner: b.owner})
		}
	}
	return out
}

// boltDraws is what the viewer is handed this frame: every World record in
// flight with its trail, then burning scenery and the standing clouds.
//
// A REFUSED SELECTION DROPS THE OBJECT AND NOT THE FRAME. A picture with no
// sheet, a sheet with no frames and an index past the sheet each produce no
// entry at all, which is the engine's own answer to the same three.
func (mw *mapWorld) boltDraws(ents []sim.Entity) []ui.SpellBolt {
	out := mw.savedProjectileScene(true)
	out = append(out, mw.burningSceneryDraws()...)
	out = append(out, mw.sackFlags()...)
	return append(out, mw.areaEffectDraws(mw.world.CellEffects(), ents)...)
}

// firewallPicture and steamPicture are the projectile pictures over and under a
// burning tree, played once at two ticks a frame (R2-ENGINE-5904).
const (
	firewallPicture = 15
	steamPicture    = 8
)

func (mw *mapWorld) burningSceneryDraws() []ui.SpellBolt {
	if mw.view == nil {
		return nil
	}
	var out []ui.SpellBolt
	add := func(tree ui.BurningTree, picture int, pass ui.SpellPass) {
		sheet, frame := mw.projectiles.Sheet(picture), tree.Age/2
		if sheet != nil && sheet.Frame(frame) != nil {
			out = append(out, ui.SpellBolt{Cell: tree.Cell, To: tree.Cell,
				Pos:   image.Pt(tree.Cell.X*ui.ShotScale, tree.Cell.Y*ui.ShotScale),
				Sheet: sheet, Frame: frame, Pass: pass})
		}
	}
	for _, tree := range mw.view.BurningScenery() {
		if tree.Steams {
			add(tree, steamPicture, ui.SpellUnderlay)
		}
		if tree.Flames {
			add(tree, firewallPicture, ui.SpellOverlayA)
		}
	}
	return out
}

// areaEffectDraws is the RETAINED per-cell overlay: the cells a standing
// cloud currently holds, each drawn from the four baked overlay sheets.
//
// ONLY A CLOUD IS DRAWN HERE, and that is the whole shape of the three tick
// modes (`MAGIC-AREADRAW-049`). A cloud creates no object at all: it registers
// its cells in the map layer and the map draw re-reads that mask every frame,
// which is what this loop is. A STAGED effect registers no map layer — it sends
// one message per accepted cell and each builds a transient object, which
// arrives here as an AreaPaint and becomes a burst record. A BLAST retains
// no record at all; its single centre object comes through the cast event.
// Drawing a staged record's cells here as well drew each stage for the three
// ticks until the next replaced it, so nothing ever overlapped and the effect
// did not spread.
//
// FOUR SPELLS HAVE OVERLAY ART AND SIX REACH THE CLOUD MODE
// (`MAGIC-OVERLAYART-051`, data.OverlayPicture). Light and Darkness have no
// sprite; they change sight and light (MAGIC-LIGHTDARK-044).
//
// THE PHASE IS NOT THE RECORD'S AGE. What a cloud puts on the client carries no
// object, no counter and no phase per cell (`MAGIC-OVERLAY-050`), so a cell
// cannot remember when it started burning and its frame is a function of the
// free-running tick and of the cell's place on screen — terrain.OverlayFrame. Passing the
// record's own age through the projectile clock is what made a burning cell
// cycle its birth and fade frames for as long as it burned.
func (mw *mapWorld) areaEffectDraws(effects []sim.CellEffect, ents []sim.Entity) []ui.SpellBolt {
	var out []ui.SpellBolt
	counter := int(mw.world.Tick())
	// Cells is the current owned coverage. An independent area clock can keep
	// running with no Cells; neither its anchor nor its damage scan supplies a
	// fallback footprint. MAGIC-OVERLAY-050's one bit per spell per cell still
	// projects one retained sprite if multiple input records name the same cell.
	// The free-running cell frame law discards no record-local phase here.
	type overlayCell struct {
		mask, drawable uint8
		draws          [4]ui.SpellBolt
	}
	// Keep first-seen cell order without iterating a map. Within each cell,
	// MAGIC-OVERLAYART-051 runs Fire then Earth in A, and Freezing else Poison
	// in B. These are mask arms, not the canonical records' insertion order.
	var cells []overlayCell
	indices := make(map[image.Point]int)
	for _, e := range effects {
		if e.Mode != sim.AreaModeCloud {
			continue
		}
		// The picture is the row's own cell identifier in the World's game;
		// the slot and pass follow the row's arm.
		picture, ok := mw.spells().OverlayPicture(int(e.Spell))
		if !ok {
			continue
		}
		slot, second, drawn := sim.AreaArmOverlay(mw.world.SpellArm(e.Spell))
		if !drawn {
			continue
		}
		pass := ui.SpellOverlayA
		if second {
			pass = ui.SpellOverlayB
		}
		sheet := mw.projectiles.Sheet(picture)
		owner := uint32(0)
		if e.HasCaster {
			if caster, ok := entityIn(ents, e.Caster); ok {
				owner = caster.Owner
			}
		}
		for _, c := range e.ShownCells() {
			at := image.Pt(int(c[0]), int(c[1]))
			i, seen := indices[at]
			if !seen {
				i = len(cells)
				indices[at] = i
				cells = append(cells, overlayCell{})
			}
			cell := &cells[i]
			bit := uint8(1 << slot)
			cell.mask |= bit
			if cell.drawable&bit != 0 || sheet == nil {
				continue
			}
			place := at
			if mw.view != nil {
				place = mw.view.CellViewPlace(at)
			}
			frame, ok := terrain.OverlayFrame(int(e.Spell), sheet.Phases, counter, place.X, place.Y)
			if !ok || len(sheet.Frames) == 0 {
				continue
			}
			cell.drawable |= bit
			cell.draws[slot] = ui.SpellBolt{
				Cell:  at,
				To:    at,
				Pos:   image.Pt(at.X*ui.ShotScale, at.Y*ui.ShotScale),
				Sheet: sheet, Frame: frame, Owner: owner, Pass: pass,
				Standing: int(e.Spell), Counter: counter,
			}
		}
	}
	for _, cell := range cells {
		for slot, draw := range cell.draws {
			if cell.drawable&(1<<slot) == 0 || slot == 3 && cell.mask&(1<<2) != 0 {
				continue
			}
			out = append(out, draw)
		}
	}
	return out
}

// observeAreaPaints voices staged cells and hands the World the ones its step
// built no records for.
func (mw *mapWorld) observeAreaPaints(paints []sim.AreaPaint) {
	for i, p := range paints {
		// Picture 51 has no construction sound (ANIM-314, R2-ENGINE-5713); in
		// the first game its driver phase sounds. Other staged cells retain
		// theirs, including ROM2's delayed cell.
		slot, delay := mw.spells().CellSound(int(p.Spell))
		if data.BurstPicture(int(p.Spell)) == 51 {
			slot = 0
		}
		source := "spell-effect"
		if delay > 0 {
			source = "storm-phase"
		}
		for _, c := range p.Cells {
			at := image.Pt(int(c.X), int(c.Y))
			mw.queueSpellSound(slot, p.Owner, at, delay, source)
		}
		mw.releaseObservedPaints(paints[i : i+1])
	}
}

func (mw *mapWorld) observeProjectilePhases(events []sim.ProjectilePhase) {
	for _, ev := range events {
		row := uint16((ev.Picture - 9) / 2)
		mw.queueSpellSound(effectSpellSoundSlot(mw.spells(), row), ev.Owner,
			image.Pt(int(ev.CellX), int(ev.CellY)), 0, "storm-phase")
	}
}

// entityIn is one entity of a snapshot by id, on indexOfEntity's own linear
// shape one package down: the snapshots this reads are a mission's entity list
// and want no index.
func entityIn(ents []sim.Entity, id sim.EntityID) (sim.Entity, bool) {
	for _, e := range ents {
		if e.ID == id {
			return e, true
		}
	}
	return sim.Entity{}, false
}

// savedProjectileFacing is the sheet facing a record's `dir` draws at: the
// draw subtracts 8 and keeps four bits (ANIM-PROJ-026).
func savedProjectileFacing(dir int32) int {
	return int(dir-8) & 0xf
}

// EffectFacing is the sheet facing of a flight running (dx, dy): the one
// projectile direction helper (ANIM-138) in the sheet's wheel.
func EffectFacing(dx, dy int) int {
	return savedProjectileFacing(sim.ProjectileDirection(int32(dx), int32(dy)))
}

// savedProjectileDraws is the records' draws without their trails.
func (mw *mapWorld) savedProjectileDraws() []ui.SpellBolt { return mw.savedProjectileScene(false) }

// armedRecords is the World's records with a live driver row, in store order,
// and each one's driver row.
func (mw *mapWorld) armedRecords() ([]sim.SavedProjectile, map[uint16]sim.SavedProjectileDriver) {
	d := mw.world.SavedWorldEffectDrivers()
	if d == nil {
		return nil, nil
	}
	rows := map[uint16]sim.SavedProjectileDriver{}
	for _, row := range d.Projectiles {
		if !row.Retired {
			rows[row.ID] = row
		}
	}
	var out []sim.SavedProjectile
	for _, p := range mw.world.SavedProjectiles().Items {
		if _, armed := rows[p.ID]; armed {
			out = append(out, p)
		}
	}
	return out, rows
}

// savedProjectileScene is the one draw producer of objects in flight: each
// armed record from its own position, direction and phase, a path record as
// its figures, each followed by its smoke trail when trails is set.
func (mw *mapWorld) savedProjectileScene(trails bool) []ui.SpellBolt {
	records, rows := mw.armedRecords()
	set := mw.spells()
	overFog := mw.files().flight.overFog
	var out []ui.SpellBolt
	for _, p := range records {
		effect := set.Effect(p.Picture)
		if effect.Hidden {
			continue
		}
		if set.DrawsPath(p.Picture) {
			for _, b := range mw.rowPaths(p, rows[p.ID]) {
				draws := mw.pathDraws(b)
				for i := range draws {
					draws[i].InFlight, draws[i].BaseOnly = overFog, effect.BaseOnly
				}
				out = append(out, draws...)
			}
			continue
		}
		cell := image.Pt(floorDiv(int(p.X), ui.ShotScale), floorDiv(int(p.Y), ui.ShotScale))
		shot := ui.SpellBolt{Cell: cell, To: cell, Pos: image.Pt(int(p.X), int(p.Y)), AbsolutePosition: true,
			Lift: ui.SpellLiftPoint, Owner: rows[p.ID].Owner, Raise: mw.shotHeight(p, rows[p.ID]), InFlight: overFog, BaseOnly: effect.BaseOnly}
		if rules.PictureCapabilityOf(set.Game, p.Picture).Deformation {
			if !mw.projectiles.HasPicture(int(p.Picture)) {
				continue
			}
			shot.Effect, shot.Phase = ui.SpellBackgroundDeformation, int(p.Phase)
			out = append(out, shot)
			continue
		}
		sheet := mw.projectiles.Sheet(int(p.Picture))
		drawn, raise := set.DrawnFrame(p.Picture, int(p.Phase))
		frame, mirror, ok := terrain.SelectEffectFrame(sheet, savedProjectileFacing(p.Dir), drawn)
		if !ok {
			continue
		}
		height := shot.Raise
		shot.Sheet, shot.Frame, shot.Mirror = sheet, frame, mirror
		shot.Raise += raise
		out = append(out, shot)
		if trails {
			for _, b := range mw.savedProjectileTrail(p) {
				b.InFlight, b.Raise = overFog, height
				out = append(out, b)
			}
		}
	}
	return out
}

// savedProjectileTrail is the smoke behind a record of a smoke-leaving
// picture: one stamp per trail point, oldest first (ANIM-140), point i drawing
// frame i, so the newest of six draws frame 5, and only for a row whose
// Palette is not 0 (ANIM-142).
func (mw *mapWorld) savedProjectileTrail(p sim.SavedProjectile) []ui.SpellBolt {
	slot := mw.spells().TrailSlot(p.Picture)
	if slot < 0 || !mw.projectiles.Smokes(int(p.Picture)) {
		return nil
	}
	sheet := mw.projectiles.SmokeSheet(slot)
	if sheet == nil {
		return nil
	}
	var out []ui.SpellBolt
	shotCell := image.Pt(floorDiv(int(p.X), ui.ShotScale), floorDiv(int(p.Y), ui.ShotScale))
	shotPos := image.Pt(int(p.X), int(p.Y))
	trail := mw.shots.trail[p.ID]
	for k, at := range trail {
		frame, _, ok := terrain.SelectEffectFrame(sheet, 0, k)
		if !ok {
			continue
		}
		cell := image.Pt(at.X/ui.ShotScale, at.Y/ui.ShotScale)
		out = append(out, ui.SpellBolt{Cell: cell, To: cell, Pos: at, AbsolutePosition: true,
			Lift: ui.SpellLiftShot, ShotCell: shotCell, ShotPos: shotPos, Sheet: sheet, Frame: frame})
	}
	return out
}
