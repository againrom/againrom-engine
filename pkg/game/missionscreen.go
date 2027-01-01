package game

import (
	"bytes"
	"reflect"
	"slices"

	"againrom/pkg/sim"
)

// missionScreen is what the driver shows of a mission and no record of a save
// holds: the ages of the bodies, the strikes and casts under way, the clocks of
// the pictures, the sounds that wait and the cells in sight. Its rows are those of the residue
// table whose carriers have byUnits. A unit in it is the key of its record in
// the file, and the unit itself once a LOAD has it. A file without it does not
// say which bodies are past their fall: each falls once more.
type missionScreen struct {
	Sight       *missionSight           `json:",omitempty"`
	SpellSounds []spellSoundCue         `json:",omitempty"`
	Heals       []SnapshotHealBurst     `json:",omitempty"`
	TargetMarks []SnapshotTargetMark    `json:",omitempty"`
	Runs        []SnapshotCastRun       `json:",omitempty"`
	Animation   []currentAnimationClock `json:",omitempty"`
	DeathAges   []currentDeathAge       `json:",omitempty"`
	// explored are the explored cells of the file, which settleMission hands
	// on; takeScreen puts Sight inside them.
	explored []byte
}

// missionSight is the plane of the cells in sight, row by row: Runs are the
// lengths of its runs, the first out of sight. It is that of the last refresh
// with what moved since, so it cannot be counted from the units; the explored
// cells are in the records of the file.
type missionSight struct {
	Cols, Rows int
	Runs       []int32
}

func sightOf(f *currentMissionFog) *missionSight {
	if f == nil {
		return nil
	}
	s := &missionSight{Cols: f.Cols, Rows: f.Rows}
	for i, start := 0, 0; i < len(f.Visible); i++ {
		if i+1 == len(f.Visible) || f.Visible[i+1] != f.Visible[i] {
			if len(s.Runs) == 0 && f.Visible[i] != 0 {
				s.Runs = append(s.Runs, 0)
			}
			s.Runs, start = append(s.Runs, int32(i+1-start)), i+1
		}
	}
	return s
}

// fog is the plane of s without the explored cells, and without its cells where
// the runs do not fill the extent of a map.
func (s *missionSight) fog() *currentMissionFog {
	if s == nil {
		return nil
	}
	f := &currentMissionFog{Cols: s.Cols, Rows: s.Rows}
	if s.Cols <= 0 || s.Cols > 256 || s.Rows <= 0 || s.Rows > 256 {
		return f
	}
	n, plane := s.Cols*s.Rows, make([]byte, 0, s.Cols*s.Rows)
	for i, run := range s.Runs {
		if run < 0 || int(run) > n-len(plane) {
			return f
		}
		plane = append(plane, bytes.Repeat([]byte{byte(i & 1)}, int(run))...)
	}
	if len(plane) == n {
		f.Visible = plane
	}
	return f
}

// within gives f the explored cells of the file. No other cell is in sight. The
// driver's own are more: its opening has lit where the units stand now.
func (f *currentMissionFog) within(explored []byte) {
	if f == nil || len(f.Visible) != len(explored) {
		return
	}
	f.Explored = slices.Clone(explored)
	for i, seen := range f.Explored {
		f.Visible[i] &= seen
	}
}

// unitRename gives a unit another name, and false where it has none.
type unitRename func(sim.EntityID) (sim.EntityID, bool)

// rowsBy are the rows with their units under the names unit gives. The row of a
// unit without one is left out alone.
func rowsBy[T any](rows []T, unit unitRename, entity func(*T) *sim.EntityID) (out []T) {
	for _, r := range rows {
		at := entity(&r)
		if id, ok := unit(*at); ok {
			*at = id
			out = append(out, r)
		}
	}
	return out
}

// residueWithoutUnits is the byUnits of a carrier whose rows name no unit.
func residueWithoutUnits(*currentActionData, unitRename) {}

func screenOf(a *currentActionData) *missionScreen {
	return &missionScreen{Sight: sightOf(a.Fog), SpellSounds: a.SpellSounds, Heals: a.Heals, TargetMarks: a.TargetMarks,
		Runs: a.Runs, Animation: a.Animation, DeathAges: a.DeathAges}
}

func (s *missionScreen) residue() *currentActionData {
	return &currentActionData{Fog: s.Sight.fog(), SpellSounds: s.SpellSounds, Heals: s.Heals, TargetMarks: s.TargetMarks,
		Runs: s.Runs, Animation: s.Animation, DeathAges: s.DeathAges}
}

// missionScreenOf is what held, the engine document's state of the mission,
// shows, by the keys of the units, and nil for nothing.
func missionScreenOf(held *currentActionData, keys map[sim.EntityID]uint32) *missionScreen {
	s := screenOf(held).by(func(id sim.EntityID) (sim.EntityID, bool) { return sim.EntityID(keys[id]), keys[id] != 0 })
	if reflect.ValueOf(*s).IsZero() {
		return nil
	}
	return s
}

// by is s with its units under the names unit gives.
func (s *missionScreen) by(unit unitRename) *missionScreen {
	if s == nil {
		return nil
	}
	a := s.residue()
	for _, c := range residueCarriers {
		if c.byUnits != nil {
			c.byUnits(a, unit)
		}
	}
	return screenOf(a)
}

// takeScreen gives the driver what the file showed, each carrier by its own
// bounds and its own restore. One that does not fit is left out alone.
func (mw *mapWorld) takeScreen(s *missionScreen) {
	if s == nil {
		return
	}
	a := s.residue()
	a.Fog.within(s.explored)
	for _, c := range residueCarriers {
		if c.byUnits == nil {
			continue
		}
		ids := map[sim.EntityID]sim.EntityID{}
		for _, id := range c.actors.rows(a) {
			ids[id] = id
		}
		err := c.validate(a)
		if err == nil {
			err = c.restore.saved(residueLoad{mw: mw, a: a, ids: ids})
		}
		if err != nil {
			leftOutMissionRow(err)
		}
	}
	if len(a.DeathAges) != 0 {
		mw.view.SetEntities(mw.entityDraws())
	}
}
