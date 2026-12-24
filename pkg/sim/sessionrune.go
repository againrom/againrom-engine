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

// runeState is one team's rune. Laid says it is in play, Held that the enemy
// unit Carrier took it; Loose counts the passes since its carrier fell, from
// 1, and is 0 otherwise.
type runeState struct {
	Laid    bool
	Held    bool
	Carrier EntityID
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
	if !w.hasRunes() || !w.HumanOwner(player) || w.score.Runes[0].Laid {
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
	w.score.Ready[player] = true
	if slices.ContainsFunc(w.HumanOwners(), func(p uint32) bool { return !w.score.Ready[p] }) {
		return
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

// sendRuneHome lays team's rune at the team's start cell, off the ground or
// its carrier where it was.
func (w *World) sendRuneHome(team int) {
	for at := range w.sacks {
		s := w.sacks[at]
		rest := slices.DeleteFunc(cloneItems(s.ItemInstances), func(item ItemInstance) bool {
			t, ok := w.runeTeam(item.Code)
			return ok && t == team
		})
		if len(rest) == len(s.ItemInstances) {
			continue
		}
		if !w.discardSackAt(at) {
			return
		}
		if s.Gold != 0 || len(rest) != 0 {
			w.pourSack(s.X, s.Y, s.Gold, rest)
			w.sacks[w.savedGroundIndex(s.X, s.Y)].heroes = s.heroes
		}
		break
	}
	w.score.Runes[team] = runeState{Laid: true}
	w.pourRune(team, w.build.StartCells[team])
}

// pourRune adds team's rune to the sack at the cell.
func (w *World) pourRune(team int, at CellPoint) {
	if item, ok := w.innMap.Rewards.Named(runeNames[team]); ok {
		w.pourSack(at.X, at.Y, 0, []ItemInstance{item})
	}
}

// takeRune is the pickup of team's rune by entity i: his own goes home, the
// enemy's makes him its carrier and ends his timed effects (R2-ENGINE-5615).
func (w *World) takeRune(i, team int) {
	e := w.entities[i]
	if w.team(e.Owner) == team {
		w.sendRuneHome(team)
		w.noteRune(RuneAtStart, team, e.Owner)
		return
	}
	w.score.Runes[team] = runeState{Laid: true, Held: true, Carrier: e.ID}
	w.noteRune(RuneTaken, team, e.Owner)
	w.expireBodyAttachments(e.ID)
}

// carriesRune reports whether a unit of player carries a rune.
func (w *World) carriesRune(player uint32) bool {
	return slices.ContainsFunc(w.score.Runes[:], func(r runeState) bool {
		i := indexOfEntity(w.entities, r.Carrier)
		return r.Held && i >= 0 && w.entities[i].Owner == player
	})
}

// runeStopsCast reports a Teleport, a Stone Curse or an Invisibility cast by
// the player who carries a rune: it is paid for and does nothing
// (R2-ENGINE-5799).
func (w *World) runeStopsCast(ci int, rule SpellRule) bool {
	arm := spellArmOf(rule.arm())
	return (arm.teleport || arm.stoneCurse || arm.invisibility) && ci >= 0 && ci < len(w.entities) &&
		w.hasRunes() && w.carriesRune(w.entities[ci].Owner)
}

// dropRune puts the rune fallen entity i carried where his bag falls.
func (w *World) dropRune(i int) {
	for t, r := range w.score.Runes {
		if !r.Held || r.Carrier != w.entities[i].ID {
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
	}
}

// runePass is the runes' step of the world pass, each 16 ticks: a carrier at
// his own team's start cell brings the rune home for the setting's points to
// each player of his team and to the team, and a rune whose carrier is gone,
// or that lay too long, goes home (R2-ENGINE-5863).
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
		i := indexOfEntity(w.entities, r.Carrier)
		if i < 0 {
			w.sendRuneHome(t)
			w.noteRune(RuneAtStart, t, 0)
			continue
		}
		e, side := w.entities[i], 1-t
		if !e.Alive() {
			// A falling carrier keeps the rune until his teardown.
			if terminalRegistryActor(&e) {
				w.dropRune(i)
			}
			continue
		}
		start := w.build.StartCells[side]
		if max(e.X-start.X, start.X-e.X, e.Y-start.Y, start.Y-e.Y) >= runeReach {
			continue
		}
		w.sendRuneHome(t)
		w.noteRune(RuneScored, t, e.Owner)
		w.score.Teams[side] += w.build.FlagScore
		for _, player := range w.HumanOwners() {
			if w.team(player) == side {
				w.addPoints(player, w.build.FlagScore)
			}
		}
	}
}
