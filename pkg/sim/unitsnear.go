package sim

import "fmt"

// pictureKey tells whether what a run has read of the map still holds: a step,
// a new unit or one a script felled ends it, and so does another viewer.
type pictureKey struct {
	tick   uint64
	units  int
	left   int
	felled int
	viewer uint32
}

func (u *ScriptUnits) pictureKey() pictureKey {
	return pictureKey{u.w.tick, len(u.w.entities), len(u.w.scripted.leaving), u.w.scripted.felled, u.viewer}
}

// unitPlaces are the living units on the map by id, those alone the viewer is
// shown. One run of a function makes them once, so a question costs a walk
// over few numbers and no look at the units. gaps is room for that walk.
type unitPlaces struct {
	pictureKey
	rows []unitPlace
	gaps []uint8
}

// unitPlace is the centre of a unit in fine units, 256 to a cell, and its size.
type unitPlace struct {
	id, owner uint32
	x, y      int64
	side      int32
}

func (u *ScriptUnits) unitPlaces() *unitPlaces {
	key := u.pictureKey()
	if p := u.places; p != nil && p.pictureKey == key {
		return p
	}
	w := u.w
	p := &unitPlaces{pictureKey: key, rows: make([]unitPlace, 0, len(w.entities)), gaps: make([]uint8, len(w.entities))}
	for i := range w.entities {
		e := &w.entities[i]
		if !e.standsOnMap() || !u.shows(e) {
			continue
		}
		x, y := w.actorCentre(*e)
		p.rows = append(p.rows, unitPlace{uint32(e.ID), e.Owner, x, y, footprintSide(e.TokenSize)})
	}
	u.places = p
	return p
}

// shows reports that the viewer is shown unit e: his own always, another on a
// cell he sees now unless it is hidden from him. An event is shown all.
func (u *ScriptUnits) shows(e *Entity) bool {
	if u.viewer == 0 || e.Owner == u.viewer {
		return true
	}
	seen := u.cellPicture().seen
	dark := eachFootprintCell(e.TokenSize, e.X, e.Y, edgeClipTo(u.w.bounds), func(x, y int32) bool {
		i, _ := u.w.cellIndex(x, y)
		return seen[i] == 0
	})
	return !dark && !u.w.InvisibleTo(e.ID, u.viewer)
}

// UnitsNear counts a distance as a weapon does, between the edges: a neighbour
// is at 1. A cell off the map, and a unit that is not on it, has nobody near.
func (u *ScriptUnits) UnitsNear(ask unitsAsk) ([]uint32, error) {
	w := u.w
	if ask.Owned && !w.hasPlayer(ask.Owner) && !w.declaredPlayer(ask.Owner) {
		return nil, fmt.Errorf("the map has no player %d", ask.Owner)
	}
	var x, y int64
	side := int32(1)
	switch ask.From {
	case nearUnit:
		v, ok := u.view(ask.Unit)
		if !ok || v.e.OffMap {
			return nil, nil
		}
		x, y = w.actorCentre(*v.e)
		side = footprintSide(v.e.TokenSize)
	case nearCell:
		if _, on := w.cellIndex(ask.X, ask.Y); !on {
			return nil, nil
		}
		x, y = int64(ask.X)*256+128, int64(ask.Y)*256+128
	}
	p := u.unitPlaces()
	// The gaps are few numbers, so they are counted and not sorted: in one gap
	// the units stay in the order of their ids.
	var at [256]int
	for i := range p.rows {
		r := &p.rows[i]
		p.gaps[i] = 0
		if ask.Owned && int64(r.owner) != ask.Owner || ask.From == nearUnit && r.id == ask.Unit {
			continue
		}
		gap := uint8(1)
		if ask.From != nearNothing {
			gap = edgeDistanceAt(x, y, r.x, r.y, side, r.side)
		}
		if gap <= ask.Reach {
			p.gaps[i] = gap
			at[gap]++
		}
	}
	all := 0
	for gap := range at {
		all, at[gap] = all+at[gap], all
	}
	out := make([]uint32, min(all, unitsNearest))
	for i, gap := range p.gaps[:len(p.rows)] {
		if gap == 0 {
			continue
		}
		if at[gap] < len(out) {
			out[at[gap]] = p.rows[i].id
		}
		at[gap]++
	}
	return out, nil
}
