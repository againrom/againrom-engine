package game

import (
	"image"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type spellSoundPlay struct {
	slot  int
	owner uint32
	cell  image.Point
}

func recordSpellSounds(mw *mapWorld) *[]spellSoundPlay {
	plays := new([]spellSoundPlay)
	mw.semanticSound = func(_ string, slot int, owner uint32, cell, _ image.Point) {
		*plays = append(*plays, spellSoundPlay{slot: slot, owner: owner, cell: cell})
	}
	return plays
}

func TestSpellSoundSelectorsAreTheDecodedPictureFormulas(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		spell  uint16
		cast   int
		effect int
	}{
		{0, 0, 0},
		{1, 510, 511},
		{2, 512, 513},
		{4, 516, 517},
		// Picture 51 is the fixed phase-8 storm arm, not the ordinary
		// construction tail, although both arithmetic paths name slot 551.
		{21, 550, 551},
		// The terminal effect candidate is deliberately retained as formula
		// slot 565; the shipped bank refuses it because SfxCount ends at 564.
		{28, 564, 565},
		{29, 0, 0},
	} {
		if got := castSpellSoundSlot(data.FirstSpellPresentation(), tc.spell); got != tc.cast {
			t.Errorf("cast selector for spell %d = %d, want %d", tc.spell, got, tc.cast)
		}
		if got := effectSpellSoundSlot(data.FirstSpellPresentation(), tc.spell); got != tc.effect {
			t.Errorf("effect selector for spell %d = %d, want %d", tc.spell, got, tc.effect)
		}
	}
}

// castRunUnits is one class whose Attack list has run entries.
func castRunUnits(class int32, run int) *terrain.UnitSet {
	art := secondMageClass
	art.id, art.run = int(class), run
	return &terrain.UnitSet{Classes: map[int32]*terrain.UnitClass{class: secondTeleportArt(art)}}
}

func spellSoundWorld(t *testing.T, caster sim.Entity, rules ...sim.SpellRule) *mapWorld {
	t.Helper()
	w, err := sim.NewSpelledWorld(1, sim.Bounds{Width: 32, Height: 32}, sim.ModeCanonical,
		nil, []sim.Entity{caster}, nil, rules)
	if err != nil {
		t.Fatalf("NewSpelledWorld: %v", err)
	}
	v, err := ui.NewViewer("spell-sound", terrain.Grid{
		Width: 32, Height: 32, Tiles: make([]uint16, 32*32),
	}, &terrain.Tileset{})
	if err != nil {
		t.Fatalf("NewViewer: %v", err)
	}
	mw := newMapWorld(w, nil, castRunUnits(caster.Class, 12), v)
	mw.sounds = map[int32]UnitSound{1: {AttackDelay: 2}}
	mw.projectiles = sbSheets()
	return mw
}

func spellSoundFireBallWorld(t *testing.T, mana int32) *mapWorld {
	t.Helper()
	caster := sim.Entity{ID: 1, X: 8, Y: 8, Class: 1, HP: 100, MaxHP: 100,
		Owner: 7, Mind: 40, Mana: mana, MaxMana: 100, KnownSpells: 1 << 2,
		AttackCharge: 12, AttackRelax: 4, ScanRange: 30}
	rule := sim.SpellRule{ID: 2, ManaCost: 3, School: 1, MaxRange: 20,
		Area: true, Distribution: 3, Radius: 1, DamageMin: 4, DamageMax: 8,
		Damaging: true}
	return spellSoundWorld(t, caster, rule)
}

func spellSoundTeleportWorld(t *testing.T) *mapWorld {
	t.Helper()
	caster := sim.Entity{ID: 1, X: 8, Y: 8, Class: 1, HP: 100, MaxHP: 100,
		Owner: 7, Mind: 40, Mana: 100, MaxMana: 100, KnownSpells: 1 << 26,
		AttackCharge: 12, AttackRelax: 4, ScanRange: 30}
	return spellSoundWorld(t, caster,
		sim.SpellRule{ID: 26, ManaCost: 3, School: 5, MaxRange: 20})
}

// driveOneFireBall enters through the production tick seam. The sole command
// is authored on tick zero; tickWithCastSink only counts the immutable cast
// observations that the same tick hands to the production sound observers.
func driveOneFireBall(mw *mapWorld, ticks int) (casts int) {
	mw.sched = [][]sim.Command{{
		{Kind: sim.KindCastAt, Entity: 1, X: 12, Y: 8, Spell: 2},
	}}
	for range ticks {
		mw.tickWithCastSink(func(events []sim.CastEvent) { casts += len(events) })
	}
	return casts
}

func TestDelayedFireBallSoundSurvivesColdLoadOnce(t *testing.T) {
	shot := spellSoundFireBallWorld(t, 50)
	launch := recordSpellSounds(shot)
	for range 96 {
		if driveOneFireBall(shot, 1) != 0 {
			break
		}
	}
	if len(*launch) != 1 || (*launch)[0].slot != 512 || len(shot.spellSoundCues) != 1 {
		t.Fatalf("release: %v, queued %v", *launch, shot.spellSoundCues)
	}
	f := currentArchiveFixture(t)
	f.live.spellSoundCues = shot.spellSoundCues
	for _, count := range []int{1, 0} {
		s, label, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		f = openCurrentArchive(t, raw)
		plays := recordSpellSounds(f.live)
		f.live.advanceSpellSoundCues()
		if len(*plays) != count || count != 0 && (*plays)[0] != (spellSoundPlay{513, 7, image.Pt(12, 8)}) {
			t.Fatalf("after LOAD: %v, want %d impacts", *plays, count)
		}
	}
}

func TestOneFireBallCommandProducesOneSoundLifecycle(t *testing.T) {
	mw := spellSoundFireBallWorld(t, 50)
	plays := recordSpellSounds(mw)

	if casts := driveOneFireBall(mw, 96); casts != 1 {
		t.Fatalf("one Fire Ball command applied %d times, want once", casts)
	}
	want := []spellSoundPlay{
		// The run's hook, two ticks after the admission and ten before the
		// release; the release itself is silent.
		{slot: 512, owner: 7, cell: image.Pt(8, 8)},
		{slot: 513, owner: 7, cell: image.Pt(12, 8)},
	}
	if len(*plays) != len(want) {
		t.Fatalf("one Fire Ball produced %d sound(s), want %d: %+v", len(*plays), len(want), *plays)
	}
	for i := range want {
		if (*plays)[i] != want[i] {
			t.Errorf("sound %d = %+v, want %+v", i, (*plays)[i], want[i])
		}
	}
	f := currentArchiveFixture(t)
	recordSpellSounds(f.live)
	f.live.queueSpellSound(513, 7, want[1].cell, 2, "deferred-spell-effect")
	f.live.advanceSpellSoundCues()
	s, label, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	f.live.advanceSpellSoundCues()
	raw, err := f.ExportCurrentSave(s, label)
	if err != nil {
		t.Fatal(err)
	}
	cold := openCurrentArchive(t, raw)
	resumed := recordSpellSounds(cold.live)
	cold.live.push()
	if len(*resumed) != 0 {
		t.Fatal("frame consumed the impact")
	}
	cold.live.advanceSpellSoundCues()
	cold.live.advanceSpellSoundCues()
	if len(*resumed) != 1 || (*resumed)[0] != want[1] {
		t.Fatalf("loaded impact %+v, want %+v once", *resumed, want[1])
	}
}

// TestTeleportAnimationSoundReadsTheLiveCaster: the cast message
// sounds nothing (ANIM-314) and the AttackDelay hook is called AttackDelay ticks later at the
// caster's live point (MAGIC-TELEPORT-371). Here AttackDelay 2 falls before
// the charge-12 relocation, so it sounds at the start cell; with AttackDelay
// equal to the charge the hook reads the destination
// (TestTeleportIsPresentedAtAdmissionAndMovesOnTheCountdown).
func TestTeleportAnimationSoundReadsTheLiveCaster(t *testing.T) {
	mw := spellSoundTeleportWorld(t)
	plays := recordSpellSounds(mw)
	mw.sched = [][]sim.Command{{
		{Kind: sim.KindCastAt, Entity: 1, X: 12, Y: 9, Spell: 26},
	}}
	casts := 0
	for tick := 0; tick < 96 && len(*plays) < 1; tick++ {
		mw.tickWithCastSink(func(events []sim.CastEvent) { casts += len(events) })
	}
	if casts != 1 {
		t.Fatalf("one Teleport command applied %d times, want once", casts)
	}
	if e, ok := mw.entity(1); !ok || e.X != 8 || e.Y != 8 {
		t.Fatalf("Teleport caster = %+v, present=%v; want still at (8,8) at AttackDelay", e, ok)
	}
	want := []spellSoundPlay{
		// The AttackDelay hook at the caster's live point, before the move.
		{slot: 560, owner: 7, cell: image.Pt(8, 8)},
	}
	if len(*plays) != len(want) || (*plays)[0] != want[0] {
		t.Fatalf("Teleport sound lifecycle = %+v, want %+v", *plays, want)
	}
}

func TestBookAnimationSoundDropsWhenTheCasterDiesBeforeAttackDelay(t *testing.T) {
	mw := spellSoundFireBallWorld(t, 50)
	mw.sounds[1] = UnitSound{AttackDelay: 5}
	plays := recordSpellSounds(mw)
	mw.sched = [][]sim.Command{{
		{Kind: sim.KindCastAt, Entity: 1, X: 12, Y: 8, Spell: 2},
	}}

	tickToCastBegin(mw)
	for range 3 {
		mw.tick()
	}
	if !mw.casting(1) || len(*plays) != 0 {
		t.Fatalf("precondition: casting=%v plays=%+v, want a silent live run", mw.casting(1), *plays)
	}
	// The caster dies in the wind-up, before the run reaches its AttackDelay.
	mw.pending = append(mw.pending, sim.Command{Kind: sim.KindTerminalKill, Entity: 1})
	for range 32 {
		mw.tick()
	}
	if e, ok := mw.entity(1); !ok || e.Alive() {
		t.Fatalf("kill precondition: caster = %+v, present=%v", e, ok)
	}
	if mw.casting(1) || len(*plays) != 0 {
		t.Fatalf("after the death casting=%v sounds=%+v, want none", mw.casting(1), *plays)
	}
}

// A cast admitted inside a live run is dropped: the first run plays on and
// sounds once (ANIM-313, R2-ENGINE-704).
func TestACastInsideALiveRunIsDropped(t *testing.T) {
	mw := spellSoundFireBallWorld(t, 50)
	plays := recordSpellSounds(mw)
	mw.startCastRuns([]sim.CastStart{{Caster: 1, Spell: 1}})
	mw.tick()
	mw.startCastRuns([]sim.CastStart{{Caster: 1, Spell: 2}})
	if mw.swing[1] != 0 {
		t.Fatalf("the second cast moved the swing clock to %d, want 0", mw.swing[1])
	}
	for range 16 {
		mw.tick()
	}
	if want := (spellSoundPlay{slot: 510, owner: 7, cell: image.Pt(8, 8)}); len(*plays) != 1 || (*plays)[0] != want {
		t.Fatalf("sounds = %+v, want %+v once", *plays, want)
	}

	// A turn ends the run, so a cast admitted on the turn's tick has its own.
	mw = spellSoundWorld(t, sim.Entity{ID: 1, X: 8, Y: 8, Class: 1, HP: 100, MaxHP: 100, Owner: 7, Mana: 50, MaxMana: 100,
		KnownSpells: 1 << 2, AttackCharge: 12, AttackRelax: 4, ScanRange: 30, RotationSpeed: 1},
		sim.SpellRule{ID: 2, ManaCost: 3, School: 1, MaxRange: 20, Area: true, Distribution: 3, Radius: 1})
	mw.sched = [][]sim.Command{{sim.CastAt(1, 2, sim.CellPoint{X: 8, Y: 12})}}
	tickToCastBegin(mw)
	mw.tick()
	if e, _ := mw.entity(1); !e.Turning() {
		t.Fatal("fixture: the caster does not turn")
	}
	mw.castRun[1], mw.swing[1] = castRun{span: 12, spell: 1}, 0
	mw.startCastRuns([]sim.CastStart{{Caster: 1, Spell: 2}})
	if mw.castRun[1].spell != 2 || mw.swing[1] != -1 {
		t.Fatalf("a cast on the turn's tick: run %+v at %d, want its own from the start", mw.castRun[1], mw.swing[1])
	}

	// Inside a blow's run the blow plays on and keeps its missile.
	mw = spellSoundFireBallWorld(t, 50)
	plays = recordSpellSounds(mw)
	mw.shots.begin(1, sim.AttackCharging)
	mw.swing[1] = 3
	mw.startCastRuns([]sim.CastStart{{Caster: 1, Spell: 2}})
	for frame := 4; frame < 12; frame++ {
		mw.tick()
		if at, blow := mw.shotClock(1); at != frame || !blow || len(*plays) != 0 {
			t.Fatalf("frame %d of the blow: clock %d, a blow %v, sounds %+v", frame, at, blow, *plays)
		}
	}
}

// A saved run and a wind-up without one both come back at their place, and a
// hook already passed does not sound again.
func TestALoadedCastRunKeepsItsPlace(t *testing.T) {
	for _, saved := range []bool{true, false} {
		for delay, want := range map[int32]int{2: 0, 8: 1} {
			mw := spellSoundFireBallWorld(t, 50)
			mw.sounds[1] = UnitSound{AttackDelay: delay}
			mw.sched = [][]sim.Command{{sim.CastAt(1, 2, sim.CellPoint{X: 12, Y: 8})}}
			tickToCastBegin(mw)
			for range 5 {
				mw.tick()
			}
			cold := newMapWorld(mw.world, nil, mw.units, mw.view)
			cold.sounds, cold.projectiles = mw.sounds, mw.projectiles
			if saved {
				cold.restoreCastRuns(mw.captureCastRuns())
			}
			cold.seedRestoredRuns()
			if cold.castRun[1] != mw.castRun[1] || cold.swing[1] != 4 {
				t.Errorf("saved %v: run %+v at %d, want %+v at 4", saved, cold.castRun[1], cold.swing[1], mw.castRun[1])
			}
			plays := recordSpellSounds(cold)
			for range 6 {
				cold.tick()
			}
			if len(*plays) != want || cold.swing[1] != 10 {
				t.Errorf("saved %v, delay %d: %d sounds at frame %d, want %d at 10", saved, delay, len(*plays), cold.swing[1], want)
			}
		}
	}
}

// A step replaces the caster's run at once (ANIM-135).
func TestAStepEndsACastRun(t *testing.T) {
	mw := spellSoundFireBallWorld(t, 50)
	plays := recordSpellSounds(mw)
	mw.startCastRuns([]sim.CastStart{{Caster: 1, Spell: 2}})
	mw.sched = [][]sim.Command{{sim.MoveTo(1, sim.CellPoint{X: 12, Y: 8})}}
	for tick := 0; tick < 8 && mw.casting(1); tick++ {
		mw.tick()
	}
	if e, _ := mw.entity(1); mw.casting(1) || e.X == 8 || len(*plays) != 0 {
		t.Fatalf("casting=%v at x %d with sounds %+v, want a silent walk", mw.casting(1), e.X, *plays)
	}
}

func TestARefusedCastAndAudioDisabledWorldStaySilent(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		mw := spellSoundFireBallWorld(t, 0)
		plays := recordSpellSounds(mw)
		if casts := driveOneFireBall(mw, 24); casts != 0 {
			t.Fatalf("mana-refused Fire Ball applied %d times, want zero", casts)
		}
		if len(*plays) != 0 {
			t.Fatalf("mana-refused Fire Ball played %+v", *plays)
		}
	})

	t.Run("waiting for the cost", func(t *testing.T) {
		mw, _ := teleportSoundWorld(t, true, false, true, false, secondMageClass)
		tickToCastBegin(mw)
		started, moved := -1, -1
		for tick := range 30 {
			// The mana goes while the caster turns, and he drinks after the turn.
			if tick == 1 {
				if err := mw.world.ImportOriginalActorPools([]sim.OriginalActorPools{{ID: 1, HP: 100, MaxHP: 100, MaxMana: 100}}); err != nil {
					t.Fatal(err)
				}
			} else if tick == 10 {
				mw.pending = append(mw.pending, sim.UsePotion(1, 0))
			}
			mw.tick()
			if started < 0 && mw.casting(1) {
				started = tick
			}
			if e, _ := mw.entity(1); moved < 0 && e.X != 8 {
				moved = tick
			}
		}
		// The mana is there from tick 10 on: the commands act before the units
		// (R2-ENGINE-4980), so the same tick pays, starts the run and counts.
		if started != 10 || moved != started+tpCharge-1 {
			t.Fatalf("run started on tick %d and the caster moved on %d", started, moved)
		}
	})

	t.Run("audio disabled", func(t *testing.T) {
		mw := spellSoundFireBallWorld(t, 50)
		if casts := driveOneFireBall(mw, 24); casts != 1 {
			t.Fatalf("audio-disabled cast count = %d, want one simulation cast", casts)
		}
		if len(mw.spellSoundCues) != 0 {
			t.Fatalf("audio-disabled world retained %d stale cue(s), want none", len(mw.spellSoundCues))
		}
	})
}

func TestResolvedTemporaryCasterUsesItsCarriedCellsAndNoAnimationHook(t *testing.T) {
	mw := spellSoundFireBallWorld(t, 50)
	plays := recordSpellSounds(mw)
	mw.observeScriptCasts([]sim.ScriptCastEvent{{
		Spell: 2, FromX: 4, FromY: 6, ToX: 8, ToY: 6,
	}})
	if len(*plays) != 1 || (*plays)[0] != (spellSoundPlay{slot: 512, cell: image.Pt(4, 6)}) {
		t.Fatalf("temporary-caster direct sound = %+v", *plays)
	}
	for range 2 {
		mw.advanceSpellSoundCues()
	}
	want := []spellSoundPlay{
		{slot: 512, cell: image.Pt(4, 6)},
		{slot: 513, cell: image.Pt(8, 6)},
	}
	if len(*plays) != len(want) || (*plays)[0] != want[0] || (*plays)[1] != want[1] {
		t.Fatalf("temporary-caster lifecycle = %+v, want %+v", *plays, want)
	}
	for range 8 {
		mw.advanceSpellSoundCues()
	}
	if len(*plays) != 2 {
		t.Fatalf("temporary caster gained an animation-hook repeat: %+v", *plays)
	}
}

// A first-game map building's Fire Ball flies from the centre of its record's
// cell and asks for its cast sound once there; its Poison Cloud builds no record
// and asks for no cast sound (ANIM-491).
func TestBuildingCastShotStartsAtTheRecordCell(t *testing.T) {
	mw := spWorld(t)
	w, err := sim.NewSpelledWorld(1, mw.world.Bounds(), sim.ModeCanonical, nil, nil, nil, []sim.SpellRule{{ID: spFireBall, Delivery: 2, EffectSpeed: 128}, {ID: 8, Delivery: 1}})
	if err != nil {
		t.Fatal(err)
	}
	mw.world = w
	plays := recordSpellSounds(mw)
	ball := sim.ScriptCastEvent{Building: true, Target: 2, Spell: spFireBall, FromX: 2, FromY: 2, ToX: 9, ToY: 6}
	mw.bindFlightInputs()
	starts := mw.world.ReleaseScriptCasts([]sim.ScriptCastEvent{ball}).FlightStarts
	if len(starts) != 1 || starts[0].Picture != 12 || starts[0].X != 2*256+128 || starts[0].Y != 2*256+128 {
		t.Fatalf("the shot started as %+v, want picture 12 at (640,640)", starts)
	}
	before := len(flightRecords(mw))
	cloud := ball
	cloud.Spell, cloud.Silent = 8, true
	mw.observeScriptCasts([]sim.ScriptCastEvent{cloud})
	if len(flightRecords(mw)) != before || len(*plays) != 0 {
		t.Fatalf("a cloud built %d records and played %+v", len(flightRecords(mw))-before, *plays)
	}
	mw.observeScriptCasts([]sim.ScriptCastEvent{ball})
	if len(flightRecords(mw)) != before+1 || len(*plays) != 1 || (*plays)[0] != (spellSoundPlay{slot: 512, cell: image.Pt(2, 2)}) {
		t.Fatalf("a Fire Ball built %d records and played %+v", len(flightRecords(mw))-before, *plays)
	}
}

func TestStagedAndStormEffectsVoiceEachAcceptedCellOnce(t *testing.T) {
	mw := aoWorld(t)
	plays := recordSpellSounds(mw)

	mw.observeAreaPaints([]sim.AreaPaint{
		{Spell: 4, Owner: 3, Cells: []sim.CellPoint{{X: 3, Y: 4}, {X: 5, Y: 4}}},
		{Spell: 21, Owner: 9, Cells: []sim.CellPoint{{X: 8, Y: 7}}},
	})
	if want := []spellSoundPlay{
		{slot: 517, owner: 3, cell: image.Pt(3, 4)},
		{slot: 517, owner: 3, cell: image.Pt(5, 4)},
	}; len(*plays) != len(want) || (*plays)[0] != want[0] || (*plays)[1] != want[1] {
		t.Fatalf("construction sounds = %+v, want %+v", *plays, want)
	}

	// Re-reading the same presentation state is not a world tick and cannot
	// consume or duplicate the delayed storm cue.
	_ = mw.boltDraws(mw.world.Entities())
	_ = mw.boltDraws(mw.world.Entities())
	if len(*plays) != 2 {
		t.Fatalf("two redraws changed sound count to %d, want 2", len(*plays))
	}
	if len(mw.spellSoundCues) != 0 {
		t.Fatal("record phase sound retained an independent delay cue")
	}
	for range 7 {
		mw.observeProjectilePhases(sim.StepReported(mw.world, nil).ProjectilePhases)
	}
	if len(*plays) != 2 {
		t.Fatalf("storm sounded before phase 8: %+v", *plays)
	}
	mw.observeProjectilePhases(sim.StepReported(mw.world, nil).ProjectilePhases)
	if got := (*plays)[len(*plays)-1]; got != (spellSoundPlay{slot: 551, owner: 9, cell: image.Pt(8, 7)}) {
		t.Fatalf("storm phase-8 sound = %+v", got)
	}
	for range 12 {
		mw.observeProjectilePhases(sim.StepReported(mw.world, nil).ProjectilePhases)
	}
	if len(*plays) != 3 {
		t.Fatalf("completed storm cue repeated: %+v", *plays)
	}
}

func TestWeaponCastAnimationUsesAttackDelayOnceAtSpellRange(t *testing.T) {
	caster := swingSoundUnit(1, 2, 4)
	caster.Owner, caster.WeaponSpell = 5, 2
	caster.HasAttackTarget, caster.AttackTarget = true, 2
	caster.AttackPhase = sim.AttackCasting
	target := swingSoundUnit(2, 8, 4) // outside the physical weapon's reach
	mw := swingWorld(t, swingAnimDesc(), caster, target)

	var plays []spellSoundPlay
	mw.recordSounds(map[int32]UnitSound{1: {Slots: []int32{77}, AttackDelay: 0}},
		func(slot int, owner uint32, cell image.Point) {
			plays = append(plays, spellSoundPlay{slot: slot, owner: owner, cell: cell})
		})
	mw.startCastRuns([]sim.CastStart{{Caster: 1, Spell: 2}})
	mw.advanceSwings()
	mw.advanceSwings()
	if want := []spellSoundPlay{{slot: 512, owner: 5, cell: image.Pt(2, 4)}}; len(plays) != 1 || plays[0] != want[0] {
		t.Fatalf("weapon cast animation sounds = %+v, want %+v", plays, want)
	}
}
