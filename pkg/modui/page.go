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

// Portrait is the free corner of the character pane on the map.
const Portrait = "portrait"

// The corners of the statistics card below the character pane.
const (
	StatsTopLeft     = "stats-top-left"
	StatsTopRight    = "stats-top-right"
	StatsBottomLeft  = "stats-bottom-left"
	StatsBottomRight = "stats-bottom-right"
)

// corners are the places whose entry is one small button and no page.
var corners = []string{Portrait, StatsTopLeft, StatsTopRight, StatsBottomLeft, StatsBottomRight}

// IsCorner reports whether place is a corner.
func IsCorner(place string) bool { return slices.Contains(corners, place) }

// Opens reports whether a press of an entry at from may open one at to. A
// corner has no page of its own and opens those of the other map places.
func Opens(from, to string) bool {
	if IsCorner(from) {
		return slices.Contains([]string{"panel", "hero", "inventory", "book"}, to)
	}
	return from == to
}

type Snapshot struct {
	Member  string
	Gold    int64
	Mission int32
	// Stage is the stage of the campaign and Next the missions open to the
	// party, both in a town alone.
	Stage int32
	Next  []int32
	// Units answers for every unit a page reads, when it reads it. It is no
	// part of Equal: the page keeps what it read in Row.Read.
	Units       Units
	SampleItems Units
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
// hint in the game font's bytes. Slot is the worn place, Pack the cell of the
// pack from 1.
type Cell struct {
	Name     string
	Info     []string
	Icon     *image.RGBA
	ID, Slot int
	Pack     int
	Count    uint32
	Purse    bool
	Balance  int64
}

func (s Snapshot) Equal(t Snapshot) bool {
	return s.Member == t.Member && s.Gold == t.Gold && s.Mission == t.Mission && s.Stage == t.Stage && slices.Equal(s.Next, t.Next) && s.Hero == t.Hero && s.HasHero == t.HasHero && s.Mage == t.Mage && s.Kills == t.Kills && s.Sets == t.Sets && slices.Equal(s.Live, t.Live) && s.Gear == t.Gear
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
	// Faces make a button small: one for each of its states, Value the state.
	// Setting is the live setting that is the state instead. Off says why a
	// button cannot be pressed now.
	Faces        []Face
	Setting, Off string
	// Cells are the one or two cells an item or a spell row shows side by side.
	Cells []Cell
	// Read, on a page, is what its script read of units; nil for nothing.
	Read *Reads
}

// Face is a small button in one state. Icon lies on the tile, an item's
// brought to the size of its ground.
type Face struct {
	Label, Hint string
	Icon        *image.RGBA
	Item        bool
}

// ButtonSide is the side of a small button and of a picture made for one.
const ButtonSide = 32

type Act = rules.Act

type Press struct {
	State       Act
	Word        func(string) string
	Unavailable string
	Here        func(*Entry) bool
	// Order, on a page of a running mission, takes the press when its function
	// acts: Func is then set, and the answer is empty.
	Order *PressOrder
}

type (
	PressOrder  = rules.PressOrder
	PressAnswer = rules.PressAnswer
)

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
