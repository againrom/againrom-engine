package modui

import (
	"image"
	"slices"

	"againrom/pkg/rules"
)

type Snapshot struct {
	// HasHero, not a nonzero number, says Hero is there.
	Hero          rules.Unit
	HasHero, Mage bool
	Kills         uint32
	// Live is by field index of the rules.
	Live []int32
}

func (s Snapshot) Equal(t Snapshot) bool {
	return s.Hero == t.Hero && s.HasHero == t.HasHero && s.Mage == t.Mage && s.Kills == t.Kills && slices.Equal(s.Live, t.Live)
}

type View struct {
	Snapshot
	Local map[string]int
}

type Row struct {
	Kind, ID, Label, Hint string
	Labels                []string
	Children              []Row
	Value, Min, Max       int
	Picture               *image.RGBA
}

type Entry struct {
	Mod, Name, Place, Caption, Hero string
	Key, Live                       bool
	Fill                            func(View) (Row, error)
	// Press answers with a row of kind close, open, set or reset, or none.
	Press func(View, string, int) (Row, error)
}
