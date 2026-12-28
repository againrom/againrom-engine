// Package shopitem is the one shop item of both games: a shelf entry or a
// deal place. Each game's rules over it stay with that game.
package shopitem

import (
	"againrom/pkg/data"
	"againrom/pkg/itemvalue"
	"againrom/pkg/sim"
)

// Table is the second game's item table; zero in the first game.
type Table uint8

// Owner is the units of a place from one member's pack slot.
type Owner struct {
	PartyID   string
	Member    int
	PackIndex int
	Count     int32
}

// Item is one unit of an item as the bag holds it, its unit price and how
// many units it holds. The first game adds its city identity, the second
// its table identity; no document writes either.
type Item struct {
	CityID sim.SavedObjectID `json:"-"`
	Owners []Owner           `json:"-"`

	ObjectID        sim.SavedObjectID
	Code            data.ItemCode
	Kind            uint8
	Effects         []sim.ItemEffect
	Price           int32
	Count           int32
	Weight          int32
	WeightPresent   bool
	SourceEquipment sim.SourceEquipment
	LoadedWord      itemvalue.Bytes `json:"-"`
	InnMarked       bool            `json:"-"`
	// HandMark tells a recorded weapon or shield from its twins.
	HandMark uint32 `json:"-"`

	Table    Table `json:"-"`
	Row      int   `json:"-"`
	Class    int   `json:"-"`
	Material int   `json:"-"`
	// Spell is a book's spell; an enchanted item's spell is an Effect.
	Spell int `json:"-"`
}

// PairCapacity is the capacity a mod states in the equipment table c for a
// row's shape and material, or false when it states none.
func PairCapacity(c any, row, shape, material int) (int32, bool) {
	if own := data.PairOf(c, row, shape, material).ManaCap; own != nil {
		return *own, true
	}
	return 0, false
}

func (i Item) Instance() sim.ItemInstance {
	return sim.ItemInstance{ObjectID: i.ObjectID, Code: i.Code.Word(), Own: i.Code.Own(), Kind: i.Kind,
		Effects: append([]sim.ItemEffect(nil), i.Effects...), Price: i.Price, Weight: i.Weight, WeightPresent: i.WeightPresent, SourceEquipment: i.SourceEquipment, LoadedWord: i.LoadedWord}.WithInnMarked(i.InnMarked).WithHandMark(i.HandMark)
}

func (i Item) Clone() Item {
	i.Effects = append([]sim.ItemEffect(nil), i.Effects...)
	i.Owners = append([]Owner(nil), i.Owners...)
	return i
}
