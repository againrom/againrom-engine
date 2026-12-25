package sim

import (
	"slices"

	"againrom/pkg/scriptprofile"
)

// KindSessionReady is Player's word that he is ready: the chat's #ready.
const KindSessionReady uint8 = 0x53

// runeNames are the items the two teams defend, by team (R2-ENGINE-5615).
var runeNames = [2]string{"Quest RuneF", "Quest RuneA"}

const (
	// runeReach is the distance in x and in y below which a carrier stands at
	// his team's start cell, and runeLooseLimit the passes a fallen rune lies
	// before it goes home by itself (R2-ENGINE-5863).
	runeReach      = 3
	runeLooseLimit = 0x140
)

// runeState is one team's rune. Laid says it is in play, Held that a unit of
// the enemy player Carrier took it (R2-ENGINE-6260); Loose counts the passes
// since it fell, from 1, and is 0 otherwise.
type runeState struct {
	Laid    bool
	Held    bool
	Carrier uint32
	Loose   uint32
}

// RuneEventKind is what happened to a rune.
type RuneEventKind uint8

const (
	RuneAtStart RuneEventKind = iota
	RuneTaken
	RuneLost
	RuneScored
)

// RuneEvent is one rune's change: the rune of Team was laid at its start,
// taken by Player, lost by him as he fell, or brought home by him.
type RuneEvent struct {
	Kind   RuneEventKind
	Team   int
	Player uint32
}

func (w *World) noteRune(kind RuneEventKind, team int, player uint32) {
	if w.castObservation != nil {
		w.castObservation.runes = append(w.castObservation.runes, RuneEvent{Kind: kind, Team: team, Player: player})
	}
}

// TeamOf is player's side in teamplay: the seated players take the two sides
// by turns in roster order (DIV-7059).
func TeamOf(player uint32, seated func(slot uint32) bool) int {
	before := 0
	for slot := uint32(1); slot < min(player, scriptprofile.MaxPlayers); slot++ {
		if seated(slot) {
			before++
		}
	}
	return before % 2
}

// team is TeamOf over the session's seats; a player who left keeps his.
func (w *World) team(player uint32) int {
	return TeamOf(player, func(slot uint32) bool { return w.humanSlots[slot] == humanSlotSeated })
}

// hasRunes reports a teamplay session on a map with a start cell for each
// team.
func (w *World) hasRunes() bool {
	return w.KeepsScore() && w.build.GameType == GameTeamplay && w.build.StartCells[0] != w.build.StartCells[1]
}

// TeamStart is the cell player's team starts and returns on.
func (w *World) TeamStart(player uint32) (CellPoint, bool) {
	return w.build.StartCells[w.team(player)], w.hasRunes()
}

// markReady takes player's word that he is ready; the last one's lays both
// runes, once in a session (R2-ENGINE-5863).
func (w *World) markReady(player uint32) {
	if !w.AwaitsReady() || !w.presentPlayer(player) {
		return
	}
	w.score.Ready[player] = true
	w.layReadyRunes()
}

func (w *World) layReadyRunes() {
	if !w.AwaitsReady() || slices.ContainsFunc(w.HumanOwners(), func(p uint32) bool {
		return w.presentPlayer(p) && !w.score.Ready[p]
	}) {
		return
	}
	for t, name := range runeNames {
		at := w.build.StartCells[t]
		if w.innMap.Rewards.Named == nil || sackFault(w.bounds, Sack{X: at.X, Y: at.Y}) != nil {
			return
		}
		if _, ok := w.innMap.Rewards.Named(name); !ok {
			return
		}
	}
	for t := range runeNames {
		w.sendRuneHome(t)
		w.noteRune(RuneAtStart, t, 0)
	}
}

// AwaitsReady reports a session whose runes wait for its players' word, and
// Ready whether player gave his.
func (w *World) AwaitsReady() bool { return w.hasRunes() && !w.score.Runes[0].Laid }

func (w *World) Ready(player uint32) bool {
	return player < uint32(len(w.score.Ready)) && w.score.Ready[player]
}

// runeTeam is the team whose rune item is.
func (w *World) runeTeam(code uint16) (int, bool) {
	if !w.hasRunes() || w.innMap.Rewards.Name == nil {
		return 0, false
	}
	t := slices.Index(runeNames[:], w.innMap.Rewards.Name(code))
	return t, t >= 0
}

// sackRune is the team whose rune lies in s.
func (w *World) sackRune(s Sack) (int, bool) {
	for _, item := range s.ItemInstances {
		if t, ok := w.runeTeam(item.Code); ok {
			return t, true
		}
	}
	return 0, false
}

// RunesIn reports which team's runes lie in s, one of Sacks.
func (w *World) RunesIn(s Sack) (runes [2]bool) {
	for _, code := range s.Items {
		if t, ok := w.runeTeam(code); ok {
			runes[t] = true
		}
	}
	return runes
}

// restingRune reports a sack at the cell that holds nothing but the rune of
// player's own team at its start. A collect order passes it by, for each take
// would only lay it there again.
func (w *World) restingRune(player uint32, at CellPoint) bool {
	start, ok := w.TeamStart(player)
	if !ok || at != start {
		return false
	}
	s, ok := w.groundSackAt(at.X, at.Y)
	if !ok || s.Gold != 0 || len(s.ItemInstances) != 1 {
		return false
	}
	t, ok := w.sackRune(s)
	return ok && t == w.team(player)
}

// sendRuneHome lays team's rune at the team's start cell, off its carrier or
// off every sack that holds one (R2-ENGINE-6145).
func (w *World) sendRuneHome(team int) {
	for _, s := range slices.Clone(w.sacks) {
		rest := slices.DeleteFunc(cloneItems(s.ItemInstances), func(item ItemInstance) bool {
			t, ok := w.runeTeam(item.Code)
			return ok && t == team
		})
		if len(rest) == len(s.ItemInstances) {
			continue
		}
		if !w.discardSackAt(w.savedGroundIndex(s.X, s.Y)) {
			return
		}
		if s.Gold != 0 || len(rest) != 0 {
			w.pourSack(s.X, s.Y, s.Gold, rest)
			w.sacks[w.savedGroundIndex(s.X, s.Y)].kept = s.kept
		}
	}
	w.score.Runes[team] = runeState{Laid: true}
	start := w.build.StartCells[team]
	w.pourRune(team, start)
	w.keepSack(start.X, start.Y)
}

// pourRune adds team's rune to the sack at the cell.
func (w *World) pourRune(team int, at CellPoint) {
	if item, ok := w.innMap.Rewards.Named(runeNames[team]); ok {
		w.pourSack(at.X, at.Y, 0, []ItemInstance{item})
	}
}

// takeRune is the pickup of team's rune by entity i: his own goes home, the
// enemy's is his player's from now and ends his timed effects (R2-ENGINE-6260).
func (w *World) takeRune(i, team int) {
	e := w.entities[i]
	if w.team(e.Owner) == team {
		w.sendRuneHome(team)
		w.noteRune(RuneAtStart, team, e.Owner)
		return
	}
	w.score.Runes[team] = runeState{Laid: true, Held: true, Carrier: e.Owner}
	w.noteRune(RuneTaken, team, e.Owner)
	w.expireBodyAttachments(e.ID)
}

// CarriesRune reports whether player carries the rune of team.
func (w *World) CarriesRune(player uint32, team int) bool {
	r := w.score.Runes[team]
	return r.Held && r.Carrier == player
}

func (w *World) carriesRune(player uint32) bool {
	return w.CarriesRune(player, 0) || w.CarriesRune(player, 1)
}

// runeStopsCast reports a Teleport, a Stone Curse or an Invisibility cast by
// the player who carries a rune: it is paid for and does nothing
// (R2-ENGINE-5799).
func (w *World) runeStopsCast(ci int, rule SpellRule) bool {
	arm := spellArmOf(rule.arm())
	return (arm.teleport || arm.stoneCurse || arm.invisibility) && ci >= 0 && ci < len(w.entities) &&
		w.hasRunes() && w.carriesRune(w.entities[ci].Owner)
}

// dropRune puts the rune the player of fallen entity i carries where its bag
// falls, whichever of his units took it (R2-ENGINE-6260).
func (w *World) dropRune(i int) {
	for t := range w.score.Runes {
		if !w.CarriesRune(w.entities[i].Owner, t) {
			continue
		}
		w.noteRune(RuneLost, t, w.entities[i].Owner)
		x, y, ok := w.terminalLootCell(i)
		if !ok {
			w.sendRuneHome(t)
			w.noteRune(RuneAtStart, t, 0)
			continue
		}
		w.score.Runes[t] = runeState{Laid: true, Loose: 1}
		w.pourRune(t, CellPoint{X: x, Y: y})
		w.markHeroSack(i, x, y)
	}
}

// runePass is the runes' step of the world pass, each 16 ticks: the hero of a
// carrier at his own team's start cell brings the rune home for the setting's
// points to each player of his team and to the team, and a rune whose carrier
// has no unit left, or that lay too long, goes home (R2-ENGINE-5863).
func (w *World) runePass() {
	if !w.hasRunes() {
		return
	}
	for t := range w.score.Runes {
		r := w.score.Runes[t]
		if r.Loose > runeLooseLimit {
			w.sendRuneHome(t)
			w.noteRune(RuneAtStart, t, 0)
		} else if r.Loose != 0 {
			w.score.Runes[t].Loose++
		}
		if !r.Held {
			continue
		}
		if !slices.ContainsFunc(w.entities, func(e Entity) bool { return e.Owner == r.Carrier && !terminalRegistryActor(&e) }) {
			w.sendRuneHome(t)
			w.noteRune(RuneAtStart, t, 0)
			continue
		}
		side := 1 - t
		heroes, start := w.BoundarySurvivors(r.Carrier), w.build.StartCells[side]
		if len(heroes) == 0 {
			continue
		}
		e := w.entities[indexOfEntity(w.entities, heroes[0])]
		if max(e.X-start.X, start.X-e.X, e.Y-start.Y, start.Y-e.Y) >= runeReach {
			continue
		}
		w.sendRuneHome(t)
		w.noteRune(RuneScored, t, r.Carrier)
		w.score.Teams[side] += w.build.FlagScore
		for _, player := range w.HumanOwners() {
			if w.team(player) == side {
				w.addPoints(player, w.build.FlagScore)
			}
		}
	}
}
