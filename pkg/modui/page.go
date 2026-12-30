package modui

import (
	"image"
	"slices"

	"againrom/pkg/rules"
)

type RisingText = rules.RisingText

var townPlaces = map[string]string{
	"square": "town", "shop": "shop", "tavern": "tavern", "inn": "tavern", "school": "school", "world": "world",
}

func TownPlace(room string) string { return townPlaces[room] }

func IsTownPlace(place string) bool {
	for _, name := range townPlaces {
		if name == place {
			return true
		}
	}
	return false
}

type Rating struct {
	ID, Name            string
	Value, Limit, Price int32
}

type Snapshot struct {
	Member  string
	Gold    int64
	MaxMana int32
	Stats   [4]Rating
	Skills  [5]Rating
	// HasHero, not a nonzero number, says Hero is there.
	Hero          rules.Unit
	HasHero, Mage bool
	Kills         uint32
	// Live is by field index of the rules.
	Live []int32
	// Sets are the hero's hand sets, which redraw a page that shows them.
	Sets [2]rules.HandSet
	// Gear is replaced, never changed, when what the hero carries changes.
	Gear *Gear
}

// Gear is what the bound hero wears, carries and knows, as the player sees it.
type Gear struct {
	Figure      *image.RGBA
	Items, Book []Cell
}

// Cell is an item or a spell of a book. Name is UTF-8 for scripts; Info is the
// hint in the game font's bytes.
type Cell struct {
	Name     string
	Info     []string
	Icon     *image.RGBA
	ID, Slot int
	Count    uint32
	Purse    bool
	Balance  int64
}

func (s Snapshot) Equal(t Snapshot) bool {
	return s.Member == t.Member && s.Gold == t.Gold && s.MaxMana == t.MaxMana && s.Stats == t.Stats && s.Skills == t.Skills && s.Hero == t.Hero && s.HasHero == t.HasHero && s.Mage == t.Mage && s.Kills == t.Kills && s.Sets == t.Sets && slices.Equal(s.Live, t.Live) && s.Gear == t.Gear
}

type View struct {
	Snapshot
	Local map[string]int
	Texts map[string]string
}

type Row struct {
	OnPress               any
	Line                  string
	Rect                  image.Rectangle
	Pack, Book            bool
	Messages              []string
	Kind, ID, Label, Hint string
	Labels, Values        []string
	Style                 string
	Children              []Row
	Value, Min, Max       int
	Picture               *image.RGBA
	// Cells are the one or two cells an item or a spell row shows side by side.
	Cells []Cell
}

// Each successful call takes effect before the next call.
type Act interface {
	Spend(int) (int64, bool)
	Modify(unit Target, field Field, amount int64) (int64, bool)
	GiveItem(unit Target, name string) (bool, error)
	GiveExperience(to Target, amount int64, slot int32) ([]rules.Gain, error)
}

type Target struct {
	rules.Recipient
	Member string
}

type Field struct {
	Kind string
	Slot int
	Mage bool
}

type Press struct {
	State       Act
	Word        func(string) string
	Unavailable string
	Here        func(*Entry) bool
}

type Entry struct {
	Town, Hint, Source, Style       string
	At                              *image.Point
	Mod, Name, Place, Caption, Hero string
	Key, Live                       bool
	Fill                            func(View) (Row, error)
	// Press returns the calls in Children and the messages in Messages, with
	// an error those made before it.
	Press func(View, Row, int, Press) (Row, error)
}
