package sim

import (
	"slices"

	"againrom/pkg/rules"
)

const (
	ruleMissionStarted = rules.MissionStarted
	ruleMissionWon     = rules.MissionWon
	ruleMissionSecond  = rules.MissionSecond
)

// tellStart tells the scripts that a mission begins, at the head of its first
// step. A player who entered the running map hears it at the first step after
// his seat. No save holds a mark: only a mission not yet begun is at tick 0.
func (w *World) tellStart() {
	entered := w.scripted.entered
	w.scripted.entered = nil
	if w.tick != 0 && len(entered) == 0 {
		return
	}
	slots := w.HumanOwners()
	if w.tick != 0 {
		slots = slices.DeleteFunc(slots, func(slot uint32) bool { return !slices.Contains(entered, slot) })
	}
	w.tellParties(ruleMissionStarted, slots)
}

// tellParties tells the scripts kind once for each player of slots who has a
// living hero on the map. The main hero stands for the party: his player pays,
// and his are the settings of one hero.
func (w *World) tellParties(kind rules.EventKind, slots []uint32) {
	if !w.rules.Listens(kind) {
		return
	}
	for _, slot := range slots {
		lead := w.leadHero(slot)
		if lead < 0 {
			continue
		}
		e := rules.Event{Tick: w.tick, Party: w.partyOf(lead), NoEnemy: true}
		e.Hero = e.Party[0]
		w.tellParty(kind, e)
	}
}

// tellSecond tells the scripts that one more second of the mission has passed,
// once for the whole map, before the units move. It asks the tick the step
// began at, so no save holds a mark: a World saved on a second has not told it.
// The party is the heroes of every person by player number. With one person
// his purse pays; with several nobody's does.
func (w *World) tellSecond() {
	if w.scripted.began == 0 || w.scripted.began%rules.ScriptSecond != 0 || !w.rules.Listens(ruleMissionSecond) {
		return
	}
	people := w.HumanOwners()
	e := rules.Event{Tick: w.scripted.began, Party: []rules.Unit{}, NoHero: true, NoEnemy: true}
	for _, slot := range people {
		if lead := w.leadHero(slot); lead >= 0 {
			e.Party = append(e.Party, w.partyOf(lead)...)
		}
	}
	if len(e.Party) != 0 {
		e.Hero, e.NoHero = e.Party[0], len(people) != 1
	}
	w.tellParty(ruleMissionSecond, e)
}

// tellParty tells the scripts a fact that has a party and no deed.
func (w *World) tellParty(kind rules.EventKind, e rules.Event) {
	e.Give = func(to rules.Recipient, n int64, slot int32) []rules.Gain {
		return w.giveExperience(e, -1, -1, to, n, slot)
	}
	w.askRule(kind, w.rules.Decision(kind), e, nil)
}

// leadHero is the first living hero on the map of owner's party, or -1.
func (w *World) leadHero(owner uint32) int {
	for _, id := range w.mainHeroes {
		i := indexOfEntity(w.entities, id)
		if i >= 0 && w.entities[i].Owner == owner && !w.entities[i].OffMap && w.liveMainHero(&w.entities[i]) {
			return i
		}
	}
	return -1
}
