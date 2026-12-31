package sim

import (
	"errors"
	"slices"

	"againrom/pkg/rules"
)

const (
	// spawnLimit is how many units all scripts of one step may put on the map.
	spawnLimit = 16
	// spawnCrowd is the number of living units on the map that ends it.
	spawnCrowd = 2048
)

// scriptSpawn is how a script's unit is built: in a Group that guards, over the
// arrays the running passes hold.
var scriptSpawn = actorCreationProfile{guards: true, held: true, transient: true}

// afterSpawn lets a test spoil what a spawn has replaced.
var afterSpawn func(was, now *World)

// SpawnUnit puts one unit on exactly the cell asked for. A refusal is its plain
// word and changes nothing; an error is a name the tables do not hold.
func (a eventAct) SpawnUnit(name rules.UnitName, x, y int32, owner rules.UnitOwnerChoice) (uint32, string, error) {
	w := a.w
	c, err := w.namedCreature(name)
	if err != nil {
		return 0, "", err
	}
	slot, ok := w.spawnOwner(owner)
	switch {
	case !ok:
		return 0, "owner", nil
	case w.scripted.spawned >= spawnLimit || w.crowded():
		return 0, "limit", nil
	}
	if passable, free := w.cellTakes(w.cellHolds(0), c.Actor.Domain, c.Actor.TokenSize, x, y); !passable || !free {
		return 0, "cell", nil
	}
	a.begin()
	id, err := w.spawnUnit(c, slot, x, y)
	switch {
	case errors.Is(err, ErrNoFreeCell):
		return 0, "cell", nil
	case err != nil:
		return 0, "limit", nil
	}
	return uint32(id), "", nil
}

func (w *World) namedCreature(name rules.UnitName) (SpellCreature, error) {
	if w.scripted.words == nil {
		return SpellCreature{}, errors.New("no units can be made here")
	}
	return w.scripted.words.Creature(name)
}

func (w *World) spawnUnit(c SpellCreature, owner uint32, x, y int32) (EntityID, error) {
	var was World
	if afterSpawn != nil {
		was = *w
		if g := w.savedGroups; g != nil {
			held := *g
			was.savedGroups = &held
		}
	}
	actor := c.Actor
	actor.Owner, actor.summonKey = owner, 0
	at := func(*World, int) (int32, int32, bool) { return x, y, true }
	id, err := w.createActor(actor, c.Pack, c.Worn, x, y, at, false, scriptSpawn)
	if err != nil {
		return 0, err
	}
	w.scripted.spawned++
	w.dressAdded(id, c.Positions)
	w.castObservation.recordCreatedActor(id, c.Name)
	w.recountROM2Activity()
	if w.walk.joined != nil {
		w.walk.joined()
	}
	if afterSpawn != nil {
		afterSpawn(&was, w)
	}
	return id, nil
}

// spawnOwner is the player a script's unit belongs to. With none named it is
// the lowest computer player the lowest person's player is hostile to.
func (w *World) spawnOwner(asked rules.UnitOwnerChoice) (uint32, bool) {
	if asked.Named {
		if asked.Player <= 0 || asked.Player >= int64(w.players()) {
			return 0, false
		}
		return uint32(asked.Player), w.playerOnMap(uint32(asked.Player))
	}
	people := w.HumanOwners()
	for slot := uint32(1); len(people) != 0 && slot < w.players(); slot++ {
		if !w.HumanOwner(slot) && w.playerOnMap(slot) && w.relations.Hostile(people[0], slot) {
			return slot, true
		}
	}
	return 0, false
}

// playerOnMap reports a player the map has and who has not left it. A World
// with no list of players has the persons and the owners of its units.
func (w *World) playerOnMap(slot uint32) bool {
	if w.PlayerLeft(slot) {
		return false
	}
	if rows, listed := w.CurrentPlayers(); listed {
		return slices.ContainsFunc(rows, func(p SavedGroupPlayer) bool { return p.Slot == slot })
	}
	return w.HumanOwner(slot) || slices.ContainsFunc(w.entities, func(e Entity) bool { return e.Owner == slot })
}

func (w *World) crowded() bool {
	living := 0
	for i := range w.entities {
		if e := &w.entities[i]; e.Alive() && !e.OffMap {
			living++
		}
	}
	return living >= spawnCrowd
}

// cellHold is one square of cells a unit keeps from the others of its layer.
type cellHold struct {
	layer int
	side  uint8
	at    cell
}

// cellHolds are the squares the route plane counts: where each unit stands,
// what it steps into and what it is about to step into. A viewer, 0 for none,
// is told of no unit hidden from him.
func (w *World) cellHolds(viewer uint32) []cellHold {
	hidden := func(id EntityID) bool { return viewer != 0 && w.InvisibleTo(id, viewer) }
	out := make([]cellHold, 0, len(w.entities)+16)
	for i := range w.entities {
		if hidden(w.entities[i].ID) {
			continue
		}
		b, c := w.planeBodyOf(i), w.claimOf(i)
		for _, at := range b.at[:b.n] {
			out = append(out, cellHold{b.layer, b.side, at})
		}
		for k, at := range c.at {
			if c.held&(1<<k) != 0 {
				out = append(out, cellHold{c.layer, c.side, at})
			}
		}
	}
	for _, c := range w.cellRecords {
		for layer, slot := range [2]SavedActorSlot{c.Ground, c.Air} {
			if w.currentMotionSlot(slot) && !(slot.Bound && hidden(slot.Entity)) {
				out = append(out, cellHold{layer: layer, at: unpackCell(c.Cell)})
			}
		}
	}
	return out
}

// cellTakes answers for a unit of the given way of moving and size anchored at
// (x, y): whether the ground of every cell takes it, and whether no unit of its
// layer holds one of them. A cell off the map answers false to both.
func (w *World) cellTakes(holds []cellHold, domain Domain, side uint8, x, y int32) (passable, free bool) {
	if !eachFootprintCell(side, x, y, edgeKeepAll, func(cx, cy int32) bool {
		_, on := w.cellIndex(cx, cy)
		return on
	}) {
		return false, false
	}
	layer := domain.layer()
	taken := slices.ContainsFunc(holds, func(h cellHold) bool {
		return h.layer == layer && footprintsOverlap(x, y, side, h.at.x, h.at.y, h.side)
	})
	return w.terrainOpenSize(domain, side, x, y), !taken
}

// cellPicture is what one run of a function has read of the cells; a step or a
// new unit ends it.
type cellPicture struct {
	tick   uint64
	units  int
	viewer uint32
	holds  []cellHold
	seen   []byte
}

func (u *ScriptUnits) cellPicture() *cellPicture {
	w := u.w
	if p := u.cells; p != nil && p.tick == w.tick && p.units == len(w.entities) && p.viewer == u.viewer {
		return p
	}
	u.cells = &cellPicture{tick: w.tick, units: len(w.entities), viewer: u.viewer, holds: w.cellHolds(u.viewer)}
	if u.viewer != 0 {
		u.cells.seen = w.Sight(u.viewer)
		if words := w.scripted.words; words != nil {
			for i, lit := range w.StructureSight(u.viewer, words.StructureSight) {
				u.cells.seen[i] |= lit
			}
		}
	}
	return u.cells
}

// SetViewer hides from the scripts u answers the cells player viewer does not
// see now and the units he is not shown; 0, as in an event, hides none.
func (u *ScriptUnits) SetViewer(viewer uint32) { u.viewer = viewer }

func (u *ScriptUnits) Cell(ask rules.CellAsk) (rules.CellState, error) {
	domain, side := DomainGround, uint8(1)
	switch {
	case ask.Standing:
		v, ok := u.view(ask.Unit)
		if !ok {
			return rules.CellState{}, errors.New("the unit is gone")
		}
		domain, side = v.e.Domain, v.e.TokenSize
	case ask.Name.Name != "":
		c, err := u.w.namedCreature(ask.Name)
		if err != nil {
			return rules.CellState{}, err
		}
		domain, side = c.Actor.Domain, c.Actor.TokenSize
	}
	p := u.cellPicture()
	if p.seen != nil {
		hidden := false
		eachFootprintCell(side, ask.X, ask.Y, edgeClipTo(u.w.bounds), func(x, y int32) bool {
			i, _ := u.w.cellIndex(x, y)
			hidden = p.seen[i] == 0
			return !hidden
		})
		if hidden {
			return rules.CellState{Hidden: true}, nil
		}
	}
	passable, free := u.w.cellTakes(p.holds, domain, side, ask.X, ask.Y)
	return rules.CellState{Passable: passable, Free: free}, nil
}

// keepRoom gives the arrays the passes hold references into room for the units
// scripts may still make, so that a new unit moves none of them. The margin
// covers the units the game itself adds meanwhile. It runs only where no pass
// holds a reference.
func (w *World) keepRoom() {
	if !w.scripted.listens {
		return
	}
	w.entities = withRoom(w.entities)
	w.carried = withRoom(w.carried)
	w.equipment = withRoom(w.equipment)
	w.routes = withRoom(w.routes)
	if g := w.savedGroups; g != nil {
		g.Orders = withRoom(g.Orders)
	}
}

func withRoom[T any](s []T) []T {
	if len(s) == 0 || cap(s)-len(s) >= 2*spawnLimit {
		return s
	}
	return append(make([]T, 0, len(s)+4*spawnLimit), s...)
}

// cloneRoom is a copy of s with the same room behind it.
func cloneRoom[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	return append(make([]T, 0, cap(s)), s...)
}
