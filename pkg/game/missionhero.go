package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
)

// missionHero is who a mission's main hero is when the mission's party does not
// carry him: his figure directory and face, and whether he is absent from the
// party. The zero value says present: the party's marked hero is the player's
// character and nothing here overrides him. Every reader of the fact takes this
// record; none keeps its own copy of the pieces.
type missionHero struct {
	// Absent says the party leaves the main hero out and Dir is the chosen hero
	// kind, who speaks and binds the main hero role in his place.
	Absent bool
	// Dir is the chosen kind's figure directory; empty when present.
	Dir data.FigureDir
	// Face is that hero's own face, from his chargen base row; 0 is the default.
	Face int
}

// newMissionHero is the one builder of a mission's hero record. A guest mission
// whose party leaves the hero out is absent, with the chosen kind's figure and
// face from the table's chargen base row (data.FigureFor); where the table has
// no such row the record holds the kind's directory and face 0. Every other
// mission, and every mission of the first game, is present.
func newMissionHero(t *mapload.Table, id missionIdentity) missionHero {
	if !id.guest || id.record.hero == nil || !id.record.leavesHeroOut() {
		return missionHero{}
	}
	dir := data.FigureDir(id.record.hero.FigureDir)
	h := missionHero{Dir: dir}
	if t != nil && t.Humans != nil && dir != "" {
		if row, _, ok := data.ChargenBase(t.Humans, dir.Mage(), dir.Female()); ok {
			h.Dir, h.Face = data.FigureFor(row.TypeID, row.Face, row.Gender)
		}
	}
	h.Absent = h.Dir != ""
	return h
}

// traits is the hero band's primary for a mission whose party leaves the hero
// out: the chosen kind. Nil when the hero is present.
func (h missionHero) traits() *data.HeroTraits {
	if !h.Absent {
		return nil
	}
	return &data.HeroTraits{Female: h.Dir.Female(), Mage: h.Dir.Mage()}
}
