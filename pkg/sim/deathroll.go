package sim

import (
	"encoding/binary"
)

// DeathItemRoll is a Units row's death item columns 41..44 (R2-ASSET-224):
// the chance, the price bounds and the kind mask of the draw. Use is not a
// column: an Inn reward draw sets it to the visitor's class bit (1 fighter,
// 2 mage) and the draw keeps only the equipment whose row use word holds that
// bit; zero keeps every item (R2-ENGINE-3970). Sack asks for one item of a
// random sack instead of a list (R2-ENGINE-5809). Neither is encoded.
type DeathItemRoll struct {
	Chance, Min, Max int32
	Mask             uint32
	Use              uint8
	Sack             bool
}

// DeathItemDraw answers the list a death's item draw generates for roll,
// drawing on rnd, one rand() core value per call, in list order. An entry
// the bag cannot hold has code 0 and keeps its place. The game layer
// supplies it as install-derived input (SetDeathItemDraw); the second
// game's is its shop draw (R2-ENGINE-941).
type DeathItemDraw func(roll DeathItemRoll, rnd func() int) []ItemInstance

// SetDeathItemDraw binds the death item draw. Like the rules it is
// install-derived input, carried across a decode and never encoded.
func (w *World) SetDeathItemDraw(d DeathItemDraw) { w.deathItems = d }

// DeathItemDraw is the bound death item draw, nil when none is bound.
func (w *World) DeathItemDraw() DeathItemDraw { return w.deathItems }

// rollsAtDeath is the death roll's gate (HERO-KILL-027, R2-ENGINE-940): no
// reward mark under the profile, and a type id above 0x40, or 0x40 and above
// under the second game's profile.
func (w *World) rollsAtDeath(e Entity) bool {
	floor := int32(0x41)
	if w.game.deathRollAt64 {
		floor = 0x40
	}
	return !w.paysNoReward(e) && e.TypeID >= floor
}

// rollsDeathItem reports whether e's death can draw an item.
func (w *World) rollsDeathItem(e Entity) bool {
	return w.game.deathItemRoll && e.DeathItem.Chance > 0
}

// deathRoll is the Units-row death roll (HERO-KILL-027, R2-ENGINE-940). The
// gold draw is rand(100) against the chance, then the minimum plus a draw
// over the span. The second game's profile then draws rand(100) against the
// item chance; a pass runs the draw and takes entry rand(n-1) of its list
// as one unit. rng.uniform is U[0,n], the original's inclusive rand(n), and
// the uint32 keeps the purse and sack arithmetic's wrapping width.
func (w *World) deathRoll(i int) (gold uint32, item ItemInstance, rolled bool) {
	e := w.entities[i]
	if !w.rollsAtDeath(e) {
		return 0, ItemInstance{}, false
	}
	if e.GoldChance > w.uniform(100) {
		gold = uint32(e.TreasureMin + w.uniform(e.TreasureMax))
	}
	if !w.game.deathItemRoll || e.DeathItem.Chance <= w.uniform(100) || w.deathItems == nil {
		return gold, ItemInstance{}, false
	}
	list := w.deathItems(e.DeathItem, func() int { return int(w.rng.raw()) })
	if len(list) == 0 {
		return gold, ItemInstance{}, false
	}
	item = list[w.uniform(int32(len(list)-1))]
	return gold, item.Clone(), !item.Empty()
}

// Form134 wraps only Worlds with an actor holding a death item roll. Older
// forms and the first game's Worlds hold none and keep their bytes.
const deathItemFormVersion byte = 134

// deathItemRows holds the four columns of each actor's roll.
var deathItemRows = entityFact{version: deathItemFormVersion, what: "death item", size: entityIndexLen + 16,
	held: func(w *World, i int) bool { return w.entities[i].DeathItem != DeathItemRoll{} },
	put: func(e *Entity, b []byte) []byte {
		r := e.DeathItem
		b, _ = binary.Append(b, binary.LittleEndian, [4]uint32{uint32(r.Chance), uint32(r.Min), uint32(r.Max), r.Mask})
		return b
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		var v [4]uint32
		_, err := binary.Decode(row, binary.LittleEndian, &v)
		e.DeathItem = DeathItemRoll{Chance: int32(v[0]), Min: int32(v[1]), Max: int32(v[2]), Mask: v[3]}
		return err == nil
	},
}.section()
