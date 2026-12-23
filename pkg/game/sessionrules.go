package game

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"againrom/pkg/ini"
	"againrom/pkg/namefold"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

const (
	// sessionTickRate is the ticks of one second of a session's time limits,
	// and sessionMinuteTicks those of one minute.
	sessionTickRate    = 16
	sessionMinuteTicks = 60 * sessionTickRate
	// sessionNoticeLife is how long a countdown or round line stands
	// (R2-ENGINE-5617).
	sessionNoticeLife = 5 * time.Second
)

// startRules are the session config's rules one map is played by. The host's
// travel in its SessionStart, so both peers play by the same ones.
type startRules struct {
	GameType sim.GameType
	// MapTicks is the map's time and ArenaTicks an arena round's; 0 is no
	// limit.
	MapTicks, ArenaTicks uint64 `json:",omitempty"`
}

// check refuses rules no session config gives.
func (r startRules) check() error {
	if r.GameType > sim.GameArena {
		return fmt.Errorf("no game type %d", r.GameType)
	}
	for _, ticks := range [...]uint64{r.MapTicks, r.ArenaTicks} {
		if ticks%sessionMinuteTicks != 0 {
			return fmt.Errorf("a time limit of %d ticks is no whole number of minutes", ticks)
		}
	}
	return nil
}

// timedMap is one entry of the config's map rotation.
type timedMap struct {
	source string
	ticks  uint64
}

// sessionRules are the session config the founder's session runs by: the
// rules of every map, the rotation, and the entry now played, -1 for a map
// the rotation does not name.
type sessionRules struct {
	each startRules
	maps []timedMap
	at   int
}

// sessionRules reads the session config: key GameType (R2-ENGINE-4270,
// R2-SESSION-506), ArenaTimeLimit in minutes (R2-ENGINE-4583) and section
// Maps, a map's file name and its time in hours (R2-ENGINE-5616,
// R2-SESSION-507). Missing or unknown values keep cooperative play and no
// limit.
func (a *Archives) sessionRules(config string) sessionRules {
	r := sessionRules{each: startRules{GameType: sim.GameCooperative}, at: -1}
	if config == "" || a == nil || a.Loose == nil {
		return r
	}
	b, err := a.Loose.ReadFile(config)
	if err != nil {
		return r
	}
	settings, _ := ini.Parse(b)
	value := func(key string) string {
		v, _ := settings.Get("Settings", key)
		v, _, _ = strings.Cut(v, ";")
		return strings.TrimSpace(v)
	}
	switch namefold.Archive(value("GameType")) {
	case "deathmatch":
		r.each.GameType = sim.GameDeathmatch
	case "teamplay":
		r.each.GameType = sim.GameTeamplay
	case "arena":
		r.each.GameType = sim.GameArena
	}
	if minutes, err := strconv.Atoi(value("ArenaTimeLimit")); err == nil {
		r.each.ArenaTicks = limitTicks(float64(minutes))
	}
	for _, e := range settings.Entries("Maps") {
		name, _, _ := strings.Cut(e.Key, ";")
		hours, _, _ := strings.Cut(e.Value, ";")
		m := timedMap{source: strings.TrimSpace(name)}
		if v, err := strconv.ParseFloat(strings.TrimSpace(hours), 64); err == nil {
			m.ticks = limitTicks(v * 60)
		}
		if m.source != "" {
			r.maps = append(r.maps, m)
		}
	}
	return r
}

// limitTicks is a time limit of whole minutes in ticks. Less than one minute
// never ends a map (R2-ENGINE-4581) or a round (R2-ENGINE-4583), and a limit
// past the original's 32-bit count is none.
func limitTicks(minutes float64) uint64 {
	if !(minutes >= 1 && minutes <= math.MaxInt32/sessionMinuteTicks) {
		return 0
	}
	return uint64(minutes) * sessionMinuteTicks
}

// play sets the rotation on source and answers the rules it is played by. An
// entry already on source stays: a rotation may name a map twice.
func (r *sessionRules) play(source string) startRules {
	here := func(m timedMap) bool { return namefold.HostEqual(m.source, source) }
	if r.at < 0 || r.at >= len(r.maps) || !here(r.maps[r.at]) {
		r.at = slices.IndexFunc(r.maps, here)
	}
	rules := r.each
	if r.at >= 0 {
		rules.MapTicks = r.maps[r.at].ticks
	}
	return rules
}

// next moves the rotation to the entry after the one played, the first after
// the last (R2-ENGINE-5616), and answers its map; empty when the map played
// is not of the rotation.
func (r *sessionRules) next() string {
	if r.at < 0 || len(r.maps) == 0 {
		return ""
	}
	r.at = (r.at + 1) % len(r.maps)
	return r.maps[r.at].source
}

// countdownMark is the seconds left to announce with left ticks of a map's
// time to go: at each whole minute below eleven minutes and each quarter of
// the last one (R2-ENGINE-4582).
func countdownMark(left uint64) (seconds int, ok bool) {
	if left%sessionTickRate != 0 || left <= sessionTickRate || left >= 11*sessionMinuteTicks {
		return 0, false
	}
	seconds = int(left / sessionTickRate)
	return seconds, seconds%60 == 0 || seconds < 60 && seconds%15 == 0
}

// passMapTime reads the map's time at a turn boundary, where both peers hold
// the same tick. Past the limit the session goes back to Select map to play
// with no packet: each peer comes to this turn by itself, and one sent ahead
// would end the slower peer's map early.
func (mw *mapWorld) passMapTime() {
	s := mw.lockstep
	if s.mapTicks == 0 || s.end != SessionPlaying {
		return
	}
	tick := mw.world.Tick()
	if tick > s.mapTicks {
		s.end, s.timeOver = SessionChangeMap, true
		return
	}
	if mode := mw.world.BuildRules().GameType; !s.countdown || mode != sim.GameCooperative && mode != sim.GameArena {
		return
	}
	if seconds, ok := countdownMark(s.mapTicks - tick); ok && mw.view != nil {
		row, n := mw.view.Words().MapChangeIn[0], seconds/60
		if seconds < 60 {
			row, n = mw.view.Words().MapChangeIn[1], seconds
		}
		// The line plays the notice sound once (R2-ENGINE-5763).
		mw.postSessionNotice(strings.Replace(row, "%d", strconv.Itoa(n), 1))
		mw.view.PlayUISound(ui.UISoundQuestNotice)
	}
}

// observeRound posts the line of an arena round that ended by time.
func (mw *mapWorld) observeRound(over bool) {
	if over && mw.view != nil {
		mw.postSessionNotice(mw.view.Words().RoundTimeOver)
	}
}

// postSessionNotice posts one of the server's lines; an install without the
// row shows none.
func (mw *mapWorld) postSessionNotice(line string) {
	if line != "" {
		mw.view.PostMessage(line, ui.MessageWhite, sessionNoticeLife)
	}
}
