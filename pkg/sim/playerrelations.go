package sim

import (
	"fmt"
	"slices"

	"againrom/pkg/rules"
	"againrom/pkg/scriptprofile"
)

type (
	scriptPlayer   = rules.Player
	scriptRelation = rules.Relation
	unitsAsk       = rules.UnitsAsk
)

const (
	scriptAlly    = rules.RelationAlly
	scriptNeutral = rules.RelationNeutral
	scriptHostile = rules.RelationHostile
	unitsUntold   = rules.UnitsUntold
	nearNothing   = rules.NearNothing
	nearUnit      = rules.NearUnit
	nearCell      = rules.NearCell
	unitsNearest  = rules.UnitsNearest
)

// mapPlayers are the players the map has, by number, those who left it too. A
// World with no list of players has the persons and the owners of its units.
func (w *World) mapPlayers() []uint32 {
	var has [scriptprofile.MaxPlayers]bool
	note := func(slot uint32) {
		if slot < scriptprofile.MaxPlayers {
			has[slot] = true
		}
	}
	if rows, listed := w.CurrentPlayers(); listed {
		for _, p := range rows {
			note(p.Slot)
		}
	} else {
		for i := range w.entities {
			note(w.entities[i].Owner)
		}
		for slot := range has {
			has[slot] = has[slot] || w.HumanOwner(uint32(slot))
		}
	}
	var out []uint32
	for slot := uint32(1); slot < w.players(); slot++ {
		if has[slot] {
			out = append(out, slot)
		}
	}
	return out
}

func (w *World) hasPlayer(n int64) bool {
	return n > 0 && n < int64(w.players()) && slices.Contains(w.mapPlayers(), uint32(n))
}

// playerOnMap reports a player the map has and who has not left it.
func (w *World) playerOnMap(n int64) bool { return w.hasPlayer(n) && !w.PlayerLeft(uint32(n)) }

// relationOf is how player from treats player to: the hostile bit wins over the
// allied one, and a player is his own ally.
func (w *World) relationOf(from, to uint32) scriptRelation {
	switch {
	case from == to:
		return scriptAlly
	case w.relations.Hostile(from, to):
		return scriptHostile
	case w.relations.Locked(from, to):
		return scriptAlly
	}
	return scriptNeutral
}

func (e *Entity) standsOnMap() bool { return e.Alive() && !e.OffMap }

func (u *ScriptUnits) Players() ([]scriptPlayer, error) {
	var units [scriptprofile.MaxPlayers]int32
	for i := range u.w.entities {
		if e := &u.w.entities[i]; e.Owner < scriptprofile.MaxPlayers && e.standsOnMap() {
			units[e.Owner]++
		}
	}
	slots := u.w.mapPlayers()
	out := make([]scriptPlayer, len(slots))
	for i, slot := range slots {
		out[i] = scriptPlayer{ID: slot, Human: u.w.HumanOwner(slot), Playing: !u.w.PlayerLeft(slot), Units: units[slot]}
		if u.viewer != 0 && slot != u.viewer {
			out[i].Units = unitsUntold
		}
	}
	return out, nil
}

func (u *ScriptUnits) Relation(from, to int64) (scriptRelation, error) {
	for _, n := range [2]int64{from, to} {
		if !u.w.hasPlayer(n) {
			return 0, fmt.Errorf("the map has no player %d", n)
		}
	}
	return u.w.relationOf(uint32(from), uint32(to)), nil
}

// SetRelation writes one direction as the map script's own instant does: the
// bits above the two of the relation stay, and what is under way goes on.
func (a eventAct) SetRelation(from, to int64, relation scriptRelation) (string, error) {
	w := a.w
	switch {
	case from == to || !w.playerOnMap(from) || !w.playerOnMap(to):
		return "owner", nil
	case !w.TakesDiplomacy() || w.networkSession && w.HumanOwner(uint32(from)):
		return "diplomacy", nil
	case w.relationOf(uint32(from), uint32(to)) == relation:
		return "", nil
	}
	a.begin()
	w.relations.changeRelation(uint32(from), uint32(to), int32(relation))
	// What a player sees may follow from his relations.
	open, _ := w.scripted.pictures.(*ScriptUnits)
	for ; open != nil; open = open.outer {
		open.cells, open.places = nil, nil
	}
	return "", nil
}
