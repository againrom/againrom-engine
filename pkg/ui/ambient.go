package ui

import (
	"image"
	"strconv"
	"time"

	"againrom/pkg/audio"
	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
)

// AmbientLoop names retained repeating presentation sounds. The first two are
// map sounds recovered by VIDEO-SFX-017; AmbientTownCrowd is TOWN-420's town
// entry request. Separate selectors give them independent cleanup channels.
type AmbientLoop uint8

const (
	AmbientRiver AmbientLoop = iota
	AmbientWallOfFire
	AmbientTownCrowd
	ambientLoopCount
)

const (
	ambientRiverSlot    = 50
	ambientBirdSlot     = 60
	ambientCrowSlot     = 70
	ambientWallFireSlot = 90
)

// AmbientDevice owns the retained loop streams. Moving a loop changes its
// placement without resetting its audible phase; missing devices are silence.
type AmbientDevice interface {
	StartLoop(AmbientLoop, audio.Sample, audio.Placement)
	MoveLoop(AmbientLoop, audio.Placement)
	StopLoop(AmbientLoop)
	Stop()
	SetSettings(audio.Settings)
}

// The animals of the second game are heard near three groups of objects: a
// tree that moves, one that stands still, and a dead one. Each group has ten
// day calls and ten night calls in the sound table (R2-ENGINE-6670).
const (
	animalSlot      = 600
	animalGroupStep = 20
	animalNightStep = 10
	animalGroups    = 3
	animalTries     = 64
)

type ambientStaticCell struct {
	cell       image.Point
	fireObject int32
	// group is the object's animal group plus one, 0 for none.
	group int
}

type ambientSnapshot struct {
	geometry audio.ViewGeometry
	listener image.Point
	hasView  bool
	river    []image.Point
	wallFire []image.Point
	birds    []image.Point
	crows    []image.Point
	animals  [animalGroups][]image.Point
	night    bool
}

type ambientLoopState struct {
	active    bool
	placement audio.Placement
	voice     audio.Voice
	request   audio.Request
}

// ambientController is presentation state only. Its RNG and wall-clock
// deadline never enter the world, its byte form, or its digest.
type ambientController struct {
	bank        SoundBank
	ones        audio.Player
	device      AmbientDevice
	draws       *random.Stream
	next        *time.Time   // Viewer.ambientDue
	delay       AmbientDelay // see MissionScreen.AmbientDelay
	loop        [ambientLoopCount]ambientLoopState
	origin      image.Point
	originReady bool
}

func newAmbientController(bank SoundBank, ones audio.Player, device AmbientDevice, draws *random.Stream) *ambientController {
	return &ambientController{bank: bank, ones: ones, device: device, draws: draws, next: new(time.Time)}
}

func (c *ambientController) update(now time.Time, s ambientSnapshot) {
	if c == nil {
		return
	}

	// The timer starts at zero with the program, so the first scan of a run is
	// due at once (ANIM-448); a sound then waits one delay, which runs on over
	// a LOAD and into the next mission (ANIM-435, R2-ENGINE-5553). A deadline
	// with no eligible objects remains due, so an object entering the camera
	// can satisfy it on the next presentation frame.
	moved := !c.originReady || c.origin != s.geometry.Origin
	due := past(0).due(*c.next, now)
	if !s.hasView {
		c.stopLoop(AmbientRiver, &c.loop[AmbientRiver])
		c.stopLoop(AmbientWallOfFire, &c.loop[AmbientWallOfFire])
		return
	}
	if !moved && !due {
		// A Wall of Fire that appears in view, or the last one that burns
		// out, starts or stops its loop at once rather than at the next
		// camera move or deadline (DIV-3153).
		if fire := &c.loop[AmbientWallOfFire]; fire.active != (len(s.wallFire) != 0) {
			c.updateLoop(AmbientWallOfFire, ambientWallFireSlot, s.geometry, s.hasView, s.wallFire)
		}
		return
	}
	if moved {
		c.origin, c.originReady = s.geometry.Origin, true
	}
	c.updateLoop(AmbientRiver, ambientRiverSlot, s.geometry, s.hasView, s.river)
	c.updateLoop(AmbientWallOfFire, ambientWallFireSlot, s.geometry, s.hasView, s.wallFire)
	if !due {
		return
	}
	if c.callAnimal(s) {
		*c.next = now.Add(c.nextDelay())
		return
	}
	total := len(s.birds) + len(s.crows)
	if total == 0 {
		return
	}

	slot := ambientCrowSlot
	if ambientBirdWins(c.draws, total, len(s.birds)) {
		// The executable divides a 0..32767 draw by 16383. Slot 62 is therefore
		// possible but rare, and its absent archive entry lawfully yields silence.
		slot = ambientBirdSlot + c.draws.Raw()/0x3fff
	}
	all := make([]image.Point, 0, total)
	all = append(all, s.birds...)
	all = append(all, s.crows...)
	if c.ones != nil && c.bank != nil && s.hasView {
		if sample, ok := c.bank.Sample(slot); ok {
			if request, ok := audio.AmbientRequest("mission-bird", "registry:"+strconv.Itoa(slot), false, all, s.geometry, true); ok {
				if slot == ambientCrowSlot {
					request.Source, request.Recipe = "mission-crow", "mission-crow"
				}
				audio.Dispatch(c.ones, sample, request)
			}
		}
	}
	*c.next = now.Add(c.nextDelay())
}

// callAnimal plays one call of the second game's animals and reports whether
// an object with animals is near. The group is drawn by its share of the
// objects; a slot the archive leaves empty is drawn again.
func (c *ambientController) callAnimal(s ambientSnapshot) bool {
	var all []image.Point
	for _, cells := range s.animals {
		all = append(all, cells...)
	}
	if len(all) == 0 || c.draws == nil {
		return false
	}
	slot, at := animalSlot, c.draws.Raw()*len(all)>>15
	for _, cells := range s.animals {
		if at < len(cells) {
			break
		}
		at -= len(cells)
		slot += animalGroupStep
	}
	if s.night {
		slot += animalNightStep
	}
	if c.ones == nil || c.bank == nil {
		return true
	}
	for range animalTries {
		n := slot + c.draws.Raw()*11>>15
		sample, ok := c.bank.Sample(n)
		if !ok {
			continue
		}
		if request, ok := audio.AnimalRequest("mission-animal", "registry:"+strconv.Itoa(n), all, s.geometry); ok {
			audio.Dispatch(c.ones, sample, request)
		}
		break
	}
	return true
}

func (c *ambientController) updateLoop(kind AmbientLoop, slot int, geometry audio.ViewGeometry, hasView bool, cells []image.Point) {
	state := &c.loop[kind]
	if !hasView || len(cells) == 0 || c.device == nil || c.bank == nil {
		c.stopLoop(kind, state)
		return
	}
	family := "mission-river"
	if kind == AmbientWallOfFire {
		family = "mission-fire"
	}
	request, ok := audio.AmbientRequest(family, "registry:"+strconv.Itoa(slot), true, cells, geometry, false)
	if !ok {
		c.stopLoop(kind, state)
		return
	}
	if state.active && (state.voice == nil || state.voice.Playing()) {
		if state.request.Attenuation != request.Attenuation || state.request.Pan != request.Pan {
			if typed, ok := c.device.(interface {
				MoveLoopRequest(AmbientLoop, audio.Request)
			}); ok {
				typed.MoveLoopRequest(kind, request)
			} else {
				c.device.MoveLoop(kind, request.Placement)
			}
			state.placement, state.request = request.Placement, request
		}
		return
	}
	sample, ok := c.bank.Sample(slot)
	if !ok {
		return
	}
	state.voice = RequestAmbient(c.device, kind, sample, request)
	state.active, state.placement, state.request = state.voice != nil, request.Placement, request
}

func (c *ambientController) stopLoop(kind AmbientLoop, state *ambientLoopState) {
	if !state.active {
		return
	}
	if c.device != nil {
		c.device.StopLoop(kind)
	}
	*state = ambientLoopState{}
}

func (c *ambientController) stop() {
	if c == nil {
		return
	}
	if c.device != nil {
		c.device.Stop()
	}
	c.loop = [ambientLoopCount]ambientLoopState{}
	c.originReady = false
}

func (c *ambientController) nextDelay() time.Duration {
	base, div := c.delay.Base, c.delay.Div
	if div == 0 {
		base, div = 10000, 2
	}
	return time.Duration(base+c.draws.Raw()/div) * time.Millisecond
}

// ambientBirdWins mirrors the executable's count-ratio draw. FireObject is a
// two-way class flag here, never a weight or an object-class subscript.
func ambientBirdWins(draws *random.Stream, total, birds int) bool {
	if draws == nil || total <= 0 {
		return false
	}
	divisor := 0x7fff / total
	if divisor < 1 {
		divisor = 1
	}
	return draws.Raw()/divisor < birds
}

func ambientStaticCells(g terrain.Grid, set *terrain.StaticSet) []ambientStaticCell {
	if set == nil || g.Width <= 0 || g.Height <= 0 || len(g.Overlay) != g.Width*g.Height {
		return nil
	}
	var out []ambientStaticCell
	for i, code := range g.Overlay {
		if code == 0 || set.Classes[code] == nil {
			continue
		}
		class := set.Classes[code]
		group := animalGroup(class)
		if len(g.Tiles) == g.Width*g.Height && terrain.IsImpassable(g.Tiles[i]) && class.Dead != nil {
			class = class.Dead
		}
		fire := class.FireObject
		if fire < 0 && fire != -2 && group == 0 {
			continue
		}
		out = append(out, ambientStaticCell{cell: image.Pt(i%g.Width, i/g.Width), fireObject: fire, group: group})
	}
	return out
}

// animalGroup is ambientStaticCell.group of an object as the map places it.
func animalGroup(class *terrain.StaticClass) int {
	switch {
	case class.Dead != nil && class.Phases > 1:
		return 1
	case class.Dead != nil:
		return 2
	case class.FireObject == -2:
		return 3
	}
	return 0
}

func (v *Viewer) ambientSnapshot() ambientSnapshot {
	geometry, ok := v.soundGeometry()
	listener := geometry.Origin.Add(geometry.Span.Div(2))
	s := ambientSnapshot{geometry: geometry, listener: listener, hasView: ok}
	if !ok {
		return s
	}
	col0, row0 := max(geometry.Origin.X-geometry.Span.X, 8), max(geometry.Origin.Y-geometry.Span.Y, 8)
	col1, row1 := min(geometry.Origin.X+2*geometry.Span.X, v.grid.Width-8), min(geometry.Origin.Y+2*geometry.Span.Y, v.grid.Height-8)
	visible := func(cell image.Point) bool {
		return cell.X >= col0 && cell.X <= col1 && cell.Y >= row0 && cell.Y <= row1
	}
	if len(v.grid.Tiles) == v.grid.Width*v.grid.Height {
		for row := row0; row <= row1; row++ {
			for col := col0; col <= col1; col++ {
				if terrain.ResolveWith(v.grid.Tiles[row*v.grid.Width+col], v.grid.ModWater).Water {
					s.river = append(s.river, image.Pt(col, row))
				}
			}
		}
	}
	for _, cell := range v.ambientWallFire {
		if visible(cell) {
			s.wallFire = append(s.wallFire, cell)
		}
	}
	hour := (terrain.ClockMinute(v.lightClock) + terrain.ClockOriginMinute) / 60 % 24
	s.night = hour < 4 || hour >= 20
	for _, source := range v.ambientStatics {
		if !visible(source.cell) {
			continue
		}
		if v.missionScreen.AnimalGroups {
			if source.group != 0 {
				s.animals[source.group-1] = append(s.animals[source.group-1], source.cell)
			}
			continue
		}
		if source.fireObject >= 0 {
			s.birds = append(s.birds, source.cell)
		} else if source.fireObject == -2 {
			s.crows = append(s.crows, source.cell)
		}
	}
	return s
}

// SetAmbientAudio installs mission ambience. The ordinary sound player owns
// deadline one-shots; the retained device owns river and Wall of Fire loops.
func (v *Viewer) SetAmbientAudio(ones audio.Player, bank SoundBank, device AmbientDevice, draws *random.Stream) {
	if v == nil {
		return
	}
	v.StopAmbient()
	v.ambient = newAmbientController(bank, ones, device, draws)
	v.ambient.delay = v.missionScreen.AmbientDelay
	v.ambient.next = &v.ambientDue
}

// keepAmbientDue gives the map a session enters the deadline of the program's
// run in place of its own.
func (v *Viewer) keepAmbientDue(due *time.Time) {
	if v.ambient != nil {
		v.ambient.next = due
	}
}

// SetAmbientWallFire replaces the live Wall of Fire source cells. The copy and
// de-duplication keep overlapping canonical effect records one audible source.
func (v *Viewer) SetAmbientWallFire(cells []image.Point) {
	if v == nil || len(cells) == 0 {
		if v != nil {
			v.ambientWallFire = nil
		}
		return
	}
	seen := make(map[image.Point]struct{}, len(cells))
	out := make([]image.Point, 0, len(cells))
	for _, cell := range cells {
		if _, exists := seen[cell]; exists {
			continue
		}
		seen[cell] = struct{}{}
		out = append(out, cell)
	}
	v.ambientWallFire = out
}

func (v *Viewer) stepAmbient(now time.Time) {
	if v != nil && v.ambient != nil {
		v.ambient.update(now, v.ambientSnapshot())
	}
}

// StopAmbient is the map teardown seam. A retained Viewer cannot restart a
// departed map's loops because its controller is dropped here.
func (v *Viewer) StopAmbient() {
	if v == nil {
		return
	}
	if v.ambient != nil {
		v.ambient.stop()
	}
	v.ambient = nil
}

// SetAmbientDevice gives App ownership of process teardown without teaching
// App how a map chooses sources.
func (a *App) SetAmbientDevice(device AmbientDevice) {
	if a == nil {
		return
	}
	if a.ambientDevice != nil {
		a.ambientDevice.Stop()
	}
	a.ambientDevice = device
}

// StopAudio closes process-owned streams and retained delivery buffers.
func (a *App) StopAudio() {
	if a == nil {
		return
	}
	a.StopCutscene()
	a.StopMusic()
	if a.flow != nil {
		if town, ok := a.flow.town.(TownDialogueLifecycle); ok {
			town.TownDialogueActive(false)
		}
	}
	if a.ambientDevice != nil {
		a.ambientDevice.Stop()
	}
	if a.flow != nil && a.flow.viewer != nil {
		a.flow.viewer.DestroyAudio()
	}
	if owner := DeliveryOwner(a.soundPlayer); owner != nil {
		owner.Service.Close()
	}
}

func validAmbientLoop(kind AmbientLoop) bool { return kind < ambientLoopCount }
