package ui

import (
	"math"
	"slices"
	"time"

	"againrom/pkg/audio"
	"againrom/pkg/random"
)

// MusicScene is one static candidate-list owner. Overlay screens deliberately
// have no scene: App leaves the underlying list running while they are open.
type MusicScene uint8

const (
	MusicSilent MusicScene = iota
	MusicMenu
	MusicChargen
	MusicCampaign
	MusicMission
	MusicTown
	MusicShop
	MusicTavern
	MusicSchool
	MusicCredits

	// musicUnlisted is a screen no scene owns. The description's Unlisted
	// rule makes it silent or leaves the held list alone.
	musicUnlisted MusicScene = 0xff
)

// MusicSource reads and decodes one named track. Implementations may refuse any
// name; refusal is silence.
type MusicSource interface {
	Track(name string) (audio.Track, bool)
}

// MusicDevice owns the one retained playback stream. Start replaces its prior
// stream. Ended becomes true only after a started stream reaches EOF.
type MusicDevice interface {
	Start(audio.Track)
	Stop()
	Ended() bool
	SetSettings(audio.Settings)
}

// MusicPauser is a device that can hold its stream at its position. Pause
// answers false when nothing is held; Resume answers false when no paused
// stream remains, and the controller then starts the entry again.
type MusicPauser interface {
	Pause() bool
	Resume() bool
}

// MusicArea is one music-area record of a map: centre and radius in tiles and
// four themes, each an index into the mission list or -1 for none. A record
// at (0, 0) is the map's default.
type MusicArea struct {
	X, Y, Radius int32
	Themes       [4]int32
}

// silent reports a record that names no theme: every one of the four is
// negative, whatever the number.
func (a MusicArea) silent() bool { return slices.Max(a.Themes[:]) < 0 }

// MusicHero answers the hero's position in 1/256 tile, the mission tick and
// whether the mission has a hero.
type MusicHero func() (x, y int32, tick uint64, ok bool)

type musicRequest struct {
	scene     MusicScene
	mageFirst bool
	// track replaces the scene's static list with this one track when set.
	track string
}

// musicAreaSource is the mission's areas and hero, as the map screen holds them.
type musicAreaSource struct {
	areas []MusicArea
	hero  MusicHero
}

// MusicController owns the current ordinary list and no archive. A source is
// consulted only for the track about to start, and no decoded track is retained
// here after Start returns. Every list, keep rule, order rule and area rule is
// the description's.
type MusicController struct {
	desc   *MusicDescription
	source MusicSource
	device MusicDevice
	draws  *random.Stream

	// last is the request the shown screen made at the last sync.
	last    musicRequest
	lastSet bool
	// request owns the list the player holds.
	request  musicRequest
	set      bool
	order    []string
	position int
	active   bool
	// paused: the device holds the entry at its position. resumeStarts: the
	// entry was stopped without a hold and a resume starts it again.
	paused       bool
	resumeStarts bool
	pick         int
	areas        musicAreaSource
	areaTick     uint64
	// viewTicks is the program's count of mission ticks seen; renew asks the
	// next list request to set its list anew.
	viewTicks   uint64
	renew       bool
	renewals    uint32
	preferences MusicPreferences
	log         []string
	hold        bool
	heldIndex   int
	fade        *musicFade
	now         func() time.Time
}

func NewMusicController(desc *MusicDescription, source MusicSource, device MusicDevice, draws *random.Stream) *MusicController {
	return &MusicController{desc: desc, source: source, device: device, draws: draws, pick: -1, preferences: DefaultMusicPreferences(), now: time.Now}
}

// TownMusicScreen exposes only the town room's static music identity and the
// selected school member's class order. It carries no game model type.
type TownMusicScreen interface {
	TownMusic() (scene MusicScene, mageFirst bool)
}

// TownMusicTrack optionally names the one track a town room plays in place
// of its scene's static list; false keeps the static list.
type TownMusicTrack interface {
	TownMusicTrack() (string, bool)
}

// SetMusic installs the game's description, the optional source and the
// retained device, then starts the screen already showing. Missing halves
// remain silent.
func (a *App) SetMusic(desc *MusicDescription, source MusicSource, device MusicDevice, draws *random.Stream) {
	if a == nil {
		return
	}
	if a.music != nil {
		a.music.Stop()
	}
	a.music = NewMusicController(desc, source, device, draws)
	if a.flow != nil && a.flow.soundOptions.ReadPlayback != nil {
		a.music.SetPreferences(a.flow.soundOptions.ReadPlayback())
	}
	a.syncMusic()
}

// StopMusic is the explicit application teardown seam.
func (a *App) StopMusic() {
	if a != nil && a.music != nil {
		a.music.Stop()
	}
}

func (a *App) updateMusic() {
	if a == nil || a.music == nil {
		return
	}
	a.syncMusic()
	a.music.observeAreas()
	if a.flow != nil {
		if tune := screenHandlers[a.flow.screen].Tune; tune != nil {
			if index, ok := tune(a.flow); ok {
				a.music.Tune(index)
			}
		}
	}
	a.music.Update()
}

func (a *App) syncMusic() {
	if a == nil || a.music == nil {
		return
	}
	a.music.areas = musicAreaSource{}
	if a.flow != nil {
		if areas := screenHandlers[a.flow.screen].MusicAreas; areas != nil {
			a.music.areas = areas(a.flow)
		}
	}
	if desc := a.music.desc; desc != nil {
		if a.cutscene != nil && desc.RenewAfterMovie {
			a.music.renew = true
		}
		if a.flow != nil && a.flow.viewer != nil && a.flow.viewer.musicRenewals != a.music.renewals {
			a.music.renewals = a.flow.viewer.musicRenewals
			a.music.renew = a.music.renew || desc.RenewOnVisitClose
		}
	}
	// Cancel in a connection box, a refused join and the accept of a new
	// character stop the music. No page of the way to a network game asks for a
	// track, so it is silent until the main menu or the generator does
	// (R2-ENGINE-6440, MENU-475).
	if a.flow != nil && a.flow.loadUI.connect.silences {
		a.flow.loadUI.connect.silences = false
		a.music.requestFrom(musicRequest{scene: MusicSilent}, false)
	}
	next, replace := a.musicRequest()
	// A screen no scene owns makes no request (MENU-475, R2-ENGINE-838).
	if !replace || next.scene == musicUnlisted {
		return
	}
	// A completed load always makes a fresh request; the scene's keep rule
	// then decides between keeping the held list and setting its own.
	fresh := false
	if a.flow != nil && a.flow.loadUI.completed != a.musicLoads {
		a.musicLoads = a.flow.loadUI.completed
		fresh = true
	}
	a.music.requestFrom(next, fresh)
}

// musicRequest is the request the shown screen makes, silence under a
// cutscene, and false to keep the list that plays.
func (a *App) musicRequest() (next musicRequest, replace bool) {
	if a == nil || a.flow == nil || a.cutscene != nil {
		return musicRequest{scene: MusicSilent}, true
	}
	if music := screenHandlers[a.flow.screen].Music; music != nil {
		return music(a)
	}
	return musicRequest{scene: musicUnlisted}, true
}

// playsMusic is a screen that owns one scene.
func playsMusic(scene MusicScene) func(*App) (musicRequest, bool) {
	return func(*App) (musicRequest, bool) { return musicRequest{scene: scene}, true }
}

// keepsMusic is an overlay: it retains the list beneath it, and closing it
// finds the controller already on the restored scene.
func keepsMusic(*App) (musicRequest, bool) { return musicRequest{scene: MusicSilent}, false }

// townMusic is the town's scene and track, which the open room answers.
func townMusic(a *App) (musicRequest, bool) {
	next := musicRequest{scene: MusicTown}
	if town, ok := a.flow.town.(TownMusicScreen); ok {
		next.scene, next.mageFirst = town.TownMusic()
	}
	if town, ok := a.flow.town.(TownMusicTrack); ok {
		if track, ok := town.TownMusicTrack(); ok {
			next.track = track
		}
	}
	return next, true
}

// townTune is the tune a talk in the open room asks for.
func townTune(f *flow) (int, bool) {
	if town, ok := f.town.(interface{ TakeMusicTune() (int, bool) }); ok {
		return town.TakeMusicTune()
	}
	return 0, false
}

// SetScene makes the request a screen showing scene makes. Repeating the
// same request, including the same school class order, is an exact no-op.
func (m *MusicController) SetScene(scene MusicScene, mageFirst bool) {
	if m == nil {
		return
	}
	m.requestFrom(musicRequest{scene: scene, mageFirst: mageFirst}, false)
}

// requestFrom applies the shown screen's request. An unchanged request does
// nothing unless fresh. Silence pauses the player and keeps its list and
// position (MENU-474, R2-ENGINE-337); a scene that keeps its key
// resumes the held entry when it is the one track asked for, in both games
// (VIDEO-MUSIC-066, R2-ENGINE-335); other requests set a list.
func (m *MusicController) requestFrom(next musicRequest, fresh bool) {
	tracks := m.requestTracks(next)
	// The menu keeps the list that already holds its key, after a movie too
	// (R2-ENGINE-335, R2-ENGINE-338).
	if m.renew && next.scene == MusicMenu {
		m.renew = false
	}
	renew := m.renew && len(tracks) != 0
	if !fresh && !renew && m.lastSet && m.last == next {
		return
	}
	m.last, m.lastSet = next, true
	if renew {
		m.renew = false
		m.replaceRequest(next)
		return
	}
	if len(tracks) == 0 {
		m.pause()
		return
	}
	sameList := slices.Equal(tracks, m.requestTracks(m.request))
	sameKey := sameList
	if len(tracks) == 1 {
		sameKey = m.position >= 0 && m.position < len(m.order) && tracks[0] == m.order[m.position]
	}
	if m.set && m.desc.sceneSpec(next.scene).Keep && sameKey {
		if fresh {
			m.record("skip:" + m.sceneKey(next))
		}
		if sameList {
			m.request = next
		}
		m.resume()
		return
	}
	m.replaceRequest(next)
}

// RequestScene replaces the ordinary candidate list whether or not the scene
// changed, as a fresh request does: the current stream stops, the list is set
// and its starting entry starts. A one-file list restarts its file.
func (m *MusicController) RequestScene(scene MusicScene, mageFirst bool) {
	if m == nil {
		return
	}
	next := musicRequest{scene: scene, mageFirst: mageFirst}
	m.last, m.lastSet = next, true
	m.replaceRequest(next)
}

func (m *MusicController) replaceRequest(next musicRequest) {
	m.dropFade()
	if m.set && m.device != nil {
		m.stopSelection()
		m.stopOrderBuild()
		m.record("stop")
	}
	m.record("request:" + m.sceneKey(next))
	m.request, m.set, m.active, m.paused, m.resumeStarts, m.pick = next, true, false, false, false, -1
	tracks := m.requestTracks(next)
	switch {
	case m.desc != nil && m.desc.List == MusicListOrdered:
		m.order, m.position = tracks, 0
		if m.draws != nil && len(tracks) != 0 {
			m.position = m.draws.Raw() % len(tracks)
		}
	case m.draws != nil && m.draws.Shared():
		m.order, m.position = m.originalOrder(tracks)
	default:
		m.order = m.shuffle(tracks)
		m.position = 0
		// With Random Order off the start entry is drawn as the original does (MAGIC-286).
		if !m.preferences.RandomOrder && m.draws != nil && len(tracks) != 0 {
			m.position = m.draws.Raw() % len(tracks)
		}
	}
	if next.scene == MusicMission {
		m.enterAreas()
	}
	if m.preferences.Enabled {
		m.startCurrent()
	}
}

// pause keeps the stream's position, or reselects the held entry.
// A device without Pause restarts the ordinary entry on resume.
func (m *MusicController) pause() {
	if m.hold {
		m.fade = nil
		m.resetVolume()
		if m.selectIndex(m.heldIndex, m.active) {
			return
		}
	}
	if !m.active {
		return
	}
	held := false
	if p, ok := m.device.(MusicPauser); ok {
		held = p.Pause()
	} else if m.device != nil {
		m.device.Stop()
	}
	m.record("pause")
	m.active, m.paused, m.resumeStarts = false, held, !held
}

// resume continues a paused entry, or starts the held entry again when the
// device kept no paused stream.
func (m *MusicController) resume() {
	if m.active || !m.preferences.Enabled {
		return
	}
	if m.paused {
		m.paused = false
		if p, ok := m.device.(MusicPauser); ok && p.Resume() {
			m.active = true
			m.record("resume:" + m.Playing())
			return
		}
	}
	if !m.resumeStarts {
		return
	}
	m.resumeStarts = false
	m.startCurrent()
	m.record("resume:" + m.Playing())
}

// Update advances fades and the current list on the presentation clock.
func (m *MusicController) Update() {
	if m == nil {
		return
	}
	m.UpdateAt(m.now())
}

func (m *MusicController) UpdateAt(now time.Time) {
	if m != nil {
		m.stepFade(now)
	}
	if m == nil || !m.active || m.device == nil || !m.device.Ended() {
		return
	}
	if m.fade != nil && !m.desc.Fade.Hold {
		m.endFade()
		return
	}
	m.active = false
	if len(m.order) != 0 {
		if m.pick >= 0 && m.pick < len(m.order) {
			m.position = m.pick
		} else if !m.hold {
			m.position = (m.position + 1) % len(m.order)
		}
		m.startCurrent()
	}
}

// enterAreas is the mission list's own area select: with a hero the area
// holding it picks a theme, and a pick replaces the drawn start entry.
func (m *MusicController) enterAreas() {
	if m.desc == nil || m.desc.Areas == nil || m.areas.hero == nil {
		return
	}
	x, y, tick, ok := m.areas.hero()
	m.areaTick = tick
	if !ok {
		return
	}
	m.selectArea(x, y)
	if m.pick >= 0 && m.pick < len(m.order) {
		m.position = m.pick
	}
}

// observeAreas runs the area select once when the mission tick has passed a
// multiple of the description's period since the last observation.
func (m *MusicController) observeAreas() {
	if m == nil || m.desc == nil || m.desc.Areas == nil || m.areas.hero == nil || !m.set || m.request.scene != MusicMission {
		return
	}
	x, y, tick, ok := m.areas.hero()
	period := uint64(m.desc.Areas.Period)
	crossed := tick > m.areaTick && tick/period != m.areaTick/period
	if m.desc.Areas.ProgramClock && tick > m.areaTick {
		before := m.viewTicks
		m.viewTicks += tick - m.areaTick
		crossed = m.viewTicks/period != before/period
	}
	m.areaTick = tick
	if crossed && ok {
		m.selectArea(x, y)
	}
}

// selectArea walks the records in order. The default record is taken while
// no closer record has been; another record with no theme is skipped; any
// other is taken when the position lies inside its radius and nearer than
// the last taken. Each taken record draws its pick from its themes.
func (m *MusicController) selectArea(x, y int32) {
	best := 1e20
	for _, area := range m.areas.areas {
		if area.X == 0 && area.Y == 0 {
			if best > 1e15 {
				best = 1e10
				m.drawTheme(area)
			}
			continue
		}
		if area.silent() {
			continue
		}
		dx, dy := float64(x)-float64(area.X)*256, float64(y)-float64(area.Y)*256
		d := math.Sqrt(dx*dx + dy*dy)
		if d < float64(area.Radius)*256 && d < best {
			best = d
			m.drawTheme(area)
		}
	}
}

// drawTheme draws one of the record's four themes, drawing again while it
// names none.
func (m *MusicController) drawTheme(area MusicArea) {
	if m.draws == nil || area.silent() {
		return
	}
	for {
		theme := area.Themes[(m.draws.Raw()*4)>>15]
		if theme >= 0 {
			m.pick = int(theme)
			return
		}
	}
}

const maxMusicLog = 64

func (m *MusicController) record(event string) {
	if len(m.log) == maxMusicLog {
		m.log = append(m.log[:0], m.log[1:]...)
	}
	m.log = append(m.log, event)
}

// requestTracks is a request's list: its own track, else its scene's.
func (m *MusicController) requestTracks(r musicRequest) []string {
	if r.track != "" {
		return []string{r.track}
	}
	return m.desc.sceneTracks(r.scene, r.mageFirst)
}

func (m *MusicController) sceneKey(r musicRequest) string {
	tracks := m.requestTracks(r)
	if len(tracks) == 0 {
		return "silent"
	}
	if len(tracks) == 1 {
		return tracks[0]
	}
	return tracks[0] + ".." + tracks[len(tracks)-1]
}

// RequestLog is the bounded witness log: stop, request:<list>, skip:<list>,
// pause and resume:<track>.
func (m *MusicController) RequestLog() []string {
	if m == nil {
		return nil
	}
	return append([]string(nil), m.log...)
}

// AreaPick is the mission list index the next track end opens, or -1.
func (m *MusicController) AreaPick() int {
	if m == nil {
		return -1
	}
	return m.pick
}

// Stop tears down the current stream and clears the list.
func (m *MusicController) Stop() {
	if m == nil {
		return
	}
	if m.device != nil {
		m.device.Stop()
		m.stopOrderBuild()
		m.record("stop")
	}
	m.order, m.active, m.set, m.paused, m.resumeStarts, m.lastSet, m.pick = nil, false, false, false, false, false, -1
	m.hold, m.fade = false, nil
	m.resetVolume()
}

// shuffle is the order builder (MAGIC-286).
func (m *MusicController) shuffle(tracks []string) []string {
	out := append([]string(nil), tracks...)
	if !m.preferences.RandomOrder || m.draws == nil {
		return out
	}
	for range out {
		x, y := m.draws.Raw()%len(out), m.draws.Raw()%len(out)
		out[x], out[y] = out[y], out[x]
	}
	return out
}

func (m *MusicController) reorder(tracks []string, keep string) ([]string, int) {
	out := m.shuffle(tracks)
	if i := slices.Index(out, keep); i >= 0 {
		return out, i
	}
	return out, 0
}

// stopOrderBuild is the stop's build.
func (m *MusicController) stopOrderBuild() {
	if !m.set || m.device == nil || m.draws == nil || !m.draws.Shared() ||
		(m.desc != nil && m.desc.List == MusicListOrdered) || len(m.order) == 0 {
		return
	}
	current := ""
	if m.position >= 0 && m.position < len(m.order) {
		current = m.order[m.position]
	}
	m.order, m.position = m.reorder(m.Candidates(), current)
}

// originalOrder is the original's list replace (MAGIC-286): one start draw
// rand()%n, then the order build.
func (m *MusicController) originalOrder(tracks []string) ([]string, int) {
	if len(tracks) == 0 {
		return nil, 0
	}
	return m.reorder(tracks, tracks[m.draws.Raw()%len(tracks)])
}

func (m *MusicController) startCurrent() {
	if m.device == nil || m.source == nil || len(m.order) == 0 {
		return
	}
	for tried := 0; tried < len(m.order); tried++ {
		name := m.order[m.position]
		if m.selectName(name, true) {
			return
		}
		m.position = (m.position + 1) % len(m.order)
	}
}

func (m *MusicController) residentTracks() int {
	if m != nil && m.active {
		return 1
	}
	return 0
}
