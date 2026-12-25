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
	// ScoreLimit is the points that end an arena round, 0 for no limit, and
	// FlagScore the points of a rune brought home, 0 for none.
	ScoreLimit, FlagScore int32 `json:",omitempty"`
	// RepopDelay is the percent of its time a killed group returns after, 0
	// where the config gives none.
	RepopDelay int32 `json:",omitempty"`
}

// The bounds of RepopDelay (R2-ENGINE-3115).
const minRepopDelay, maxRepopDelay = 20, 500

// bind gives the rules of a map's own world to its build.
func (r startRules) bind(b *sim.BuildRules) {
	b.GameType, b.ArenaRoundTicks = r.GameType, r.ArenaTicks
	b.ScoreLimit, b.FlagScore = r.ScoreLimit, r.FlagScore
}

// check refuses rules no session config gives.
func (r startRules) check() error {
	if r.GameType > sim.GameArena {
		return fmt.Errorf("no game type %d", r.GameType)
	}
	if r.ScoreLimit < 0 || r.FlagScore < 0 {
		return fmt.Errorf("a score limit of %d and %d points for a rune", r.ScoreLimit, r.FlagScore)
	}
	if r.RepopDelay != 0 && (r.RepopDelay < minRepopDelay || r.RepopDelay > maxRepopDelay) {
		return fmt.Errorf("killed groups return at %d percent of their time", r.RepopDelay)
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
// R2-SESSION-506), ArenaTimeLimit in minutes (R2-ENGINE-4583), FragLimit, none
// below 1 (R2-ENGINE-5760), FlagScore, a stated one at least 1
// (R2-ENGINE-5863), RepopDelay, a stated one held to its bounds
// (R2-ENGINE-3115), and section Maps, a map's file name and its time in hours
// (R2-ENGINE-5616, R2-SESSION-507). Missing or unknown values keep
// cooperative play, no limit, no points and the whole time of a return.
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
	if points, err := strconv.ParseInt(value("FragLimit"), 10, 32); err == nil {
		r.each.ScoreLimit = max(int32(points), 0)
	}
	if points, err := strconv.ParseInt(value("FlagScore"), 10, 32); err == nil {
		r.each.FlagScore = max(int32(points), 1)
	}
	if percent, err := strconv.ParseInt(value("RepopDelay"), 10, 32); err == nil {
		r.each.RepopDelay = min(max(int32(percent), minRepopDelay), maxRepopDelay)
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

// passMapTime reads the map's time after a turn of ticks, where both peers hold
// the same tick, and announces a mark any of them reached. Past the limit the
// session goes back to Select map to play with no packet: each peer comes to
// this turn by itself, and one sent ahead would end the slower peer's map early.
func (mw *mapWorld) passMapTime(ticks int) {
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
	for back := range uint64(ticks) {
		seconds, ok := countdownMark(s.mapTicks - tick + back)
		if !ok || mw.view == nil {
			continue
		}
		row, n := mw.view.Words().MapChangeIn[0], seconds/60
		if seconds < 60 {
			row, n = mw.view.Words().MapChangeIn[1], seconds
		}
		// The line plays the notice sound once (R2-ENGINE-5763).
		mw.postSessionNotice(strings.Replace(row, "%d", strconv.Itoa(n), 1))
		mw.view.PlayUISound(ui.UISoundQuestNotice)
	}
}

// observeRound opens the result window of an arena round that ended: its title
// names the reason, its rows the players by score (R2-ENGINE-5761).
func (mw *mapWorld) observeRound(end sim.RoundEnd) {
	if end.Reason == 0 || mw.view == nil {
		return
	}
	mw.view.RequestRoundResult(mw.roundResult(mw.view.Words().RoundOver[end.Reason-1], end.Scores))
}

func (mw *mapWorld) roundResult(title string, scores []sim.PlayerScore) ui.RoundResult {
	result := ui.RoundResult{Title: title}
	for _, s := range scores {
		result.Rows = append(result.Rows, ui.RoundResultRow{Name: mw.cheatDisplayPlayerName(s.Player),
			Points: strconv.Itoa(int(s.Points)), Own: s.Player == mw.localSlot})
	}
	return result
}

// sideInks are the colours of teamplay's red and blue side.
var sideInks = [2]ui.MessageInk{ui.MessageRed, ui.MessageBlue}

// refreshScoreCard sets the score panel: the sides by sum, then the players by
// score or, while their word is awaited, by it. The arena's has the local
// player alone, his place before the count; its list has them all
// (R2-ENGINE-6144).
func (mw *mapWorld) refreshScoreCard() {
	if mw.view == nil || !mw.world.KeepsScore() {
		return
	}
	words, rules := mw.view.Words(), mw.world.BuildRules()
	scores, waits := mw.world.PlayerScores(), mw.world.AwaitsReady()
	card := ui.ScoreCard{Title: words.SessionScore[ui.ScoreRowTitle]}
	switch {
	case waits:
		card.Title = words.SessionScore[ui.ScoreRowNotReady]
	case rules.ScoreLimit > 0:
		card.Title = strings.Replace(words.SessionScore[ui.ScoreRowLimit], "%d", strconv.Itoa(int(rules.ScoreLimit)), 1)
	}
	if waits {
		word := func(s sim.PlayerScore) int { return map[bool]int{true: 0, false: 1}[mw.world.Ready(s.Player)] }
		slices.SortStableFunc(scores, func(a, b sim.PlayerScore) int { return word(a) - word(b) })
	}
	for _, s := range scores {
		row := ui.ScoreRow{Text: mw.cheatDisplayPlayerName(s.Player), Value: strconv.Itoa(int(s.Points)), Ink: ui.PlayerInk(s.Player)}
		if waits {
			row.Value = words.SessionScore[ui.ScoreRowPlayerNotReady]
			if mw.world.Ready(s.Player) {
				row.Value = words.SessionScore[ui.ScoreRowPlayerReady]
			}
		}
		card.Rows = append(card.Rows, row)
	}
	switch rules.GameType {
	case sim.GameTeamplay:
		if waits {
			break
		}
		for team, ink := range sideInks {
			card.Teams = append(card.Teams, ui.ScoreRow{Text: words.SessionScore[ui.ScoreRowRed+ui.SessionScoreRow(team)],
				Value: strconv.Itoa(int(mw.world.TeamScore(team))), Ink: ink})
		}
		if mw.world.TeamScore(0) < mw.world.TeamScore(1) {
			slices.Reverse(card.Teams)
		}
	case sim.GameArena:
		card.List = mw.roundResult(words.RoundList, scores)
		card.List.Playing = true
		own := slices.IndexFunc(scores, func(s sim.PlayerScore) bool { return s.Player == mw.localSlot })
		if own < 0 {
			card.Rows = nil
			break
		}
		row := card.Rows[own]
		row.Text = fmt.Sprintf("%d/%d %s", own+1, len(scores), row.Text)
		card.Rows = []ui.ScoreRow{row}
	}
	mw.view.SetScoreCard(card)
}

// scoreText is player's points for the player list; empty in a session that
// keeps no score.
func (mw *mapWorld) scoreText(player uint32) string {
	scores := mw.world.PlayerScores()
	at := slices.IndexFunc(scores, func(s sim.PlayerScore) bool { return s.Player == player })
	if at < 0 {
		return ""
	}
	return strconv.Itoa(int(scores[at].Points))
}

// teamLines are teamplay's two teams for the player list: each one's sum and
// its players; none in another session.
func (mw *mapWorld) teamLines() []string {
	if !mw.world.KeepsScore() || mw.world.BuildRules().GameType != sim.GameTeamplay || mw.view == nil {
		return nil
	}
	var names [2][]string
	for _, s := range mw.world.PlayerScores() {
		names[s.Team] = append(names[s.Team], mw.cheatDisplayPlayerName(s.Player))
	}
	lines := make([]string, len(names))
	for team := range names {
		lines[team] = mw.sessionWord("session.score.team", team+1, mw.world.TeamScore(team))
		if len(names[team]) != 0 {
			lines[team] += " - " + strings.Join(names[team], ", ")
		}
	}
	return lines
}

// sessionWord is an engine line of the session with its values, in the bytes
// the install's font draws.
func (mw *mapWorld) sessionWord(id string, values ...any) string {
	return fmt.Sprintf(EncodeInstallText(mw.view.Words().Engine.Text(id), mw.view.TextSelector()), values...)
}

// observeRunes posts the notice of each change of a rune in the colour of its
// side (R2-ENGINE-6145).
func (mw *mapWorld) observeRunes(events []sim.RuneEvent) {
	if mw.view == nil {
		return
	}
	for _, e := range events {
		line := mw.view.Words().RuneNotices[2*int(e.Kind)+e.Team]
		mw.view.PostMessage(strings.Replace(line, "%s", mw.cheatDisplayPlayerName(e.Player), 1), sideInks[e.Team], sessionNoticeLife)
	}
}

// postSessionNotice posts one of the server's lines; an install without the
// row shows none.
func (mw *mapWorld) postSessionNotice(line string) {
	if line != "" {
		mw.view.PostMessage(line, ui.MessageWhite, sessionNoticeLife)
	}
}
