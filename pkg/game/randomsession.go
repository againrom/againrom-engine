package game

import (
	"fmt"
	"os"
	"time"

	"againrom/pkg/formats/sav"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// clockSessionSeed is the one clock read that chooses a session seed. Every
// stream then derives from the seed, so a session replays from it.
func clockSessionSeed() uint64 { return uint64(time.Now().UnixNano()) }

// SetRandomLaunch applies the launch settings: a fixed session seed when
// fixed, and the original generator when original. It begins the process's
// session; a new game then begins the next one. A game whose edition has no
// evidence for its original generator runs the default mode instead;
// the notice saying so is written once and answered.
func (f *FrontEnd) SetRandomLaunch(seed uint64, fixed, original bool) (notice string) {
	mode := random.Seeded
	if original {
		mode = random.Original
	}
	svc := f.randomService()
	launch := random.Launch{Seed: seed, Fixed: fixed, Mode: mode, Generator: f.Base().Profile.Edition().OriginalGenerator}
	if svc.SetLaunch(launch, clockSessionSeed()) {
		notice = "original random: this game has no evidence for its original generator; the default mode runs"
		fmt.Fprintln(os.Stderr, notice)
	}
	f.buildItemStarGrids()
	return notice
}

// buildItemStarGrids builds the item-star grids in the session's random mode
// after the draws of the hall of fame start-up reads. The launch
// builds them before a profile is chosen; the save seams build them again
// once the profile's hall is known, before any screen draws a star.
func (f *FrontEnd) buildItemStarGrids() {
	ui.SetOriginalItemStarsAfter(f.Random != nil && f.Random.Mode() == random.Original, f.hallLead())
}

// hallLead is the draws start-up takes before the grids from the hall of fame
// it reads: the profile's when one is named, else the install's.
func (f *FrontEnd) hallLead() func(*random.MSVC) {
	store := f.hallStore
	if store.OriginalDir == "" && f.Archives != nil {
		store.OriginalDir = f.Archives.Root
	}
	return store.startupDraws()
}

// randomService answers the runtime's random service, made over seed zero
// for a runtime built without one.
func (rt *RuntimeServices) randomService() *random.Service {
	if rt.Random == nil {
		rt.Random = random.NewService(random.Session{})
	}
	return rt.Random
}

// randomService answers the front end's random service, tracking the live
// mission as the holder of the shared stream.
func (f *FrontEnd) randomService() *random.Service {
	svc := f.RuntimeServices.randomService()
	svc.Track(f.liveRandom)
	return svc
}

// prepareLoadRandom prepares the session a LOAD of saved begins and answers
// it with the call that drops it. A runtime built without a service reads an
// unconfigured one and keeps none, so a LOAD that fails changes nothing.
func (f *FrontEnd) prepareLoadRandom(saved random.Session) (random.Session, func()) {
	if f.Random == nil {
		return random.NewService(random.Session{}).Loaded(saved), func() {}
	}
	loaded := f.Random.Loaded(saved)
	f.Random.Prepare(loaded)
	return loaded, f.Random.Cancel
}

// beginRandomSession begins session: the service restarts its named streams.
// The town composer's generators are the process's and keep running (TOWN-565).
func (f *FrontEnd) beginRandomSession(session random.Session) {
	f.randomService().Begin(session)
}

// randomSessionNow is the session a save records: the service's session, with
// the running mission's state as the shared state while one holds it.
func (f *FrontEnd) randomSessionNow() random.Session {
	return f.randomService().Session()
}

// liveRandom answers the live mission's World while it runs on the
// original's generator: the holder of the shared stream. A network game's World
// holds none: what one machine draws for its own music and pages must not move
// the World's generator on that machine alone.
func (f *FrontEnd) liveRandom() random.Shared {
	if f.live == nil || f.live.world == nil || f.live.lockstep != nil || f.live.world.RandomMode() != random.Original {
		return nil
	}
	return f.live.world
}

// missionRandom prepares a mission World's stream in original mode: the
// mission loader and the AI manager reseed the shared stream (SESS-083) and
// placement draws continue it. Seeded mode answers nil and keeps the
// placement seed and the World seed.
func missionRandom(svc *random.Service) *sim.Draws {
	if svc.Mode() != random.Original {
		return nil
	}
	return sim.NewOriginalDraws(svc.MissionStart())
}

// recordedSession is the random session the leaf in state records.
func recordedSession(state sav.DocumentStateData) (random.Session, bool, error) {
	s, ok, err := sav.ReadNativeSession(state)
	if err != nil || !ok {
		return random.Session{}, false, err
	}
	return sessionOfLeaf(s), true, nil
}

func sessionOfLeaf(s sav.NativeSession) random.Session {
	return random.Session{Seed: s.Seed, Mode: random.Mode(s.Mode), Shared: s.Shared, Reseeds: s.Reseeds}
}

// loadedWorldRandom carries a loaded World's saved stream into the current
// mode. Seeded mode keeps a seeded state as saved. Original mode installs the
// shared state the LOAD's reseeds left (random.Service.Loaded), whatever
// state or mode the World was saved with.
func loadedWorldRandom(w *sim.World, current random.Session) {
	if current.Mode == random.Seeded {
		if w.RandomMode() == random.Original {
			w.SetRandom(random.Seeded, random.UnfoldOriginal(uint32(w.RandomState())))
		}
		return
	}
	w.SetRandom(random.Original, uint64(current.Shared))
}
