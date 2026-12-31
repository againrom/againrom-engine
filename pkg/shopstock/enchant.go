package shopstock

import "againrom/pkg/intmath"

// Effect is one ordered effect attached to an item. The three fields are the
// persisted Effect value (ITEM-EFFOBJ-072, ITEM-EFFSAVE-077). Order and
// duplicates are significant. The simulation's item effect is this type.
type Effect struct {
	Kind    uint8
	Mode    uint8
	Operand uint32
}

// Params is a data.bin table as the enchant reads it: rows of parameters.
type Params interface {
	Len() int
	EntryParams(i int) []int32
}

// Inclusive draws lo..hi on src, or false when src is nil or the range is
// empty.
func Inclusive(src Source, lo, hi int) (int, bool) {
	if src == nil || hi < lo {
		return 0, false
	}
	return lo + src.Intn(hi-lo+1), true
}

// The effect tag that casts a spell, and the tries a cast or a weighted pick
// takes before it fails; a cast found on the last try fails too.
const (
	castSpell = CastKind
	tries     = 100
)

// Enchant is one game's item-enchant rules. Effects is the effect table:
// row k holds the effect's point cost, minimum, maximum, the UsableBy mask
// and from column 4 twenty-four cumulative weight columns, the fighter's
// slots 1..12 then the others'. Spells is the spell table, whose column 20 is
// a spell's enchant base. CastSpells are the spells a cast draws from for a
// mage's item and for a fighter's; CastPriceTimes is, in the same order, the
// multiple of the price a weighted cast takes as its budget. Row is the
// game's effect-price row, by which EffectsPrice prices the item the budget
// is drawn from. CastInCapacity keeps a cast's power within the item's capacity left.
// CastAtZero makes a cast whose greatest power comes to 0: it takes one draw
// and has power 1. Without it such a cast is refused.
// Repeat joins an effect of a kind the item holds.
type Enchant struct {
	Effects, Spells Params
	CastSpells      [2][]uint16
	CastPriceTimes  [2]int64
	Row             ItemPriceRow
	CastInCapacity  bool
	CastAtZero      bool
	Repeat          Repeat
}

// Base is the item an enchant starts from: its price, its capacity for effect
// points, the category's price ceiling, the slot whose weight column it
// draws from, whether a fighter wears it, and whether its one effect is a
// cast the item is made for. Class is the item's class: a class in the row's
// OrdinaryCastKinds sums a cast's power, times the effect table's cost of the
// cast kind, into the ordinary points and prices no cast apart.
type Base struct {
	Price, Capacity, Ceiling int32
	Slot                     int
	Fighter, Forced          bool
	Class                    ItemClass
}

// Points counts shop capacity. A cast priced apart consumes no points.
func (e Enchant) Points(class ItemClass, effects []Effect) int64 {
	var total int64
	for _, effect := range effects {
		if effect.Kind == castSpell && class&e.Row.OrdinaryCastKinds == 0 {
			continue
		}
		row, _ := e.row(effect.Kind)
		total += row.Points(effect.Operand)
	}
	return total
}

// row is kind's effect row under the shop's rules.
func (e Enchant) row(kind uint8) (EffectRow, bool) { return EffectRowOf(e.Effects, ShopTagRules, kind) }

// EffectDraw is one effect an enchant made: the effect, the points an
// ordinary effect costs and the price a cast adds.
type EffectDraw struct {
	Effect       Effect
	Points, Cast int32
}

// Apply enchants b on src and answers the effects and the capacity word the
// item keeps, or false when the first effect fails; EffectsPrice prices them.
// The word loses the effects' points only where the chain runs to its end
// (SHOP-EFFCAP-069, R2-ENGINE-711). A forced item takes one cast. Another takes a
// weighted first effect; a cast ends it there. Otherwise a second and a third
// pick are each attempted on a draw of 0..100 below 50 and below 25; a failed
// pick, or a cast, which is dropped, ends the chain. An effect whose UsableBy
// mask shares no bit with a held effect's is dropped.
func (e Enchant) Apply(b Base, src Source) ([]Effect, int32, bool) {
	if e.Effects == nil || src == nil {
		return nil, 0, false
	}
	var effects []Effect
	remaining := b.Capacity

	reprice := func() {
		remaining = b.Capacity - int32(e.Points(b.Class, effects))
	}
	price := func() int32 {
		if len(effects) == 0 {
			return b.Price
		}
		return int32(EffectsPrice(int64(b.Price), effects, b.Class, e.Effects, e.Spells, e.Row))
	}
	add := func(g EffectDraw) {
		if !e.Compatible(g.Effect.Kind, effects) {
			reprice()
			return
		}
		if i := Held(effects, func(x Effect) uint8 { return x.Kind }, g.Effect.Kind, e.Repeat); i >= 0 {
			effects[i].Operand = g.Effect.Operand
			reprice()
			return
		}
		effects = append(effects, g.Effect)
		reprice()
	}
	construct := func(forced bool) (EffectDraw, bool) {
		current := int64(price())
		budget := int64(2)*int64(b.Ceiling) - current
		if forced {
			budget = min(budget, current*100)
			for attempt := 1; attempt <= tries; attempt++ {
				if g, ok := e.Cast(false, budget, remaining, src); ok {
					return g, attempt < tries
				}
			}
			return EffectDraw{}, false
		}
		kind, ok := e.pick(b.Fighter, b.Slot, budget, remaining, src)
		if !ok {
			return EffectDraw{}, false
		}
		if kind == castSpell {
			times := e.CastPriceTimes[0]
			if b.Fighter {
				times = e.CastPriceTimes[1]
			}
			return e.Cast(b.Fighter, current*times, remaining, src)
		}
		return e.Ordinary(kind, budget, remaining, src)
	}

	first, ok := construct(b.Forced)
	if !ok {
		return nil, 0, false
	}
	add(first)
	if first.Effect.Kind == castSpell {
		return effects, b.Capacity, true
	}
	for _, threshold := range []int{50, 25} {
		if gate, _ := Inclusive(src, 0, 100); gate >= threshold {
			continue
		}
		g, ok := construct(false)
		if !ok || g.Effect.Kind == castSpell {
			return effects, b.Capacity, true
		}
		add(g)
	}
	return effects, remaining, true
}

// usableBy is an effect row's UsableBy mask; a row without one restricts
// nothing.
func (e Enchant) usableBy(kind uint8) int32 {
	if e.Effects == nil || int(kind) >= e.Effects.Len() {
		return 3
	}
	p := e.Effects.EntryParams(int(kind))
	if len(p) <= 3 {
		return 3
	}
	return p[3]
}

func (e Enchant) InnRow(kind uint8) (EffectRow, bool) {
	return EffectRowOf(e.Effects, InnTagRules, kind)
}

func (e Enchant) Compatible(kind uint8, effects []Effect) bool {
	mask := e.usableBy(kind)
	if mask != 3 {
		for _, held := range effects {
			if e.usableBy(held.Kind)&mask == 0 {
				return false
			}
		}
	}
	return true
}

func (e Enchant) weights(fighter bool, slot int) func(func(int, int32) bool) {
	return func(yield func(int, int32) bool) {
		if e.Effects == nil || slot < 1 || slot > 12 {
			return
		}
		column := slot - 1
		if !fighter {
			column += 12
		}
		for kind := 1; kind < e.Effects.Len(); kind++ {
			if p := e.Effects.EntryParams(kind); len(p) > 4+column && !yield(kind, p[4+column]) {
				return
			}
		}
	}
}

func (e Enchant) named(kind int) bool {
	names, _ := e.Effects.(interface{ EntryName(int) string })
	return names == nil || names.EntryName(kind) != ""
}

func (e Enchant) Offers(fighter bool, slot int) [256]bool {
	var offered [256]bool
	var previous int32
	for kind, end := range e.weights(fighter, slot) {
		if kind < len(offered) && end > previous && e.named(kind) {
			offered[kind] = true
		}
		previous = end
	}
	return offered
}

// pick draws an effect kind by the cumulative weights of the slot's column:
// slot−1, plus 12 for an item no fighter wears. A budget or capacity below 1
// takes no draw (R2-ENGINE-711).
func (e Enchant) pick(fighter bool, slot int, budget int64, capacity int32, src Source) (uint8, bool) {
	if budget < 1 || capacity < 1 || e.Effects == nil || slot < 1 || slot > 12 {
		return 0, false
	}
	var final int32
	for _, end := range e.weights(fighter, slot) {
		final = end
	}
	if final < 0 {
		return 0, false
	}
	for attempt := 1; attempt <= tries; attempt++ {
		if final == 0 {
			const rawDrawRange = 1 << 15
			src.Intn(rawDrawRange)
			continue
		}
		draw, _ := Inclusive(src, 1, int(final))
		if attempt == tries {
			return 0, false
		}
		previous := int32(0)
		for kind, endpoint := range e.weights(fighter, slot) {
			if int32(draw) > previous && int32(draw) <= endpoint {
				if !e.named(kind) {
					break
				}
				return uint8(kind), true
			}
			previous = endpoint
		}
	}
	return 0, false
}

// Ordinary is an effect of kind within budget and capacity: a value of
// 1..min(capacity/cost, budget's payload, maximum), raised to the minimum; a
// ranged row draws a base and a spread instead.
func (e Enchant) Ordinary(kind uint8, budget int64, capacity int32, src Source) (EffectDraw, bool) {
	row, ok := e.row(kind)
	if !ok || row.Cost <= 0 || budget <= 0 || capacity <= 0 {
		return EffectDraw{}, false
	}
	cost, minimum, maximum := row.Cost, row.Minimum, row.Maximum
	capacityMax := capacity / cost
	x := float64(budget)/float64(50*int64(capacity)) - 1
	if x <= 0 {
		return EffectDraw{}, false
	}
	budgetMax := int32((70 / float64(cost)) * (intmath.Log(x) / intmath.Log(1.5)))
	payloadMax := min(capacityMax, budgetMax, maximum)
	if payloadMax < minimum || payloadMax < 1 {
		return EffectDraw{}, false
	}
	draw, _ := Inclusive(src, 1, int(payloadMax))
	payload := max(int32(draw), minimum)
	operand, points := uint32(payload), payload*cost
	if row.Form == FormRange {
		base, _ := Inclusive(src, 1, int(min(payloadMax, 255)))
		spread, ok := Inclusive(src, 1, int(min(payloadMax, 255)/2))
		if !ok {
			return EffectDraw{}, false
		}
		operand = PackRange(uint8(base), uint8(spread), 0)
		points = int32(row.Points(operand))
	}
	return EffectDraw{Effect: Effect{Kind: kind, Operand: operand}, Points: points}, true
}

// Cast is a castspell effect within budget: a spell drawn from the mage's or
// the fighter's list, at a power of 1..trunc(30*(1.2^log2(budget/(10*base))
// − 1)), at most 100 and, under CastInCapacity, at most capacity. A greatest
// power of 0 is as CastAtZero says. Its price is
// trunc(10*base*2^(ln(1+power/30)/ln 1.2)).
func (e Enchant) Cast(fighter bool, budget int64, capacity int32, src Source) (EffectDraw, bool) {
	ids := e.CastSpells[0]
	if fighter {
		ids = e.CastSpells[1]
	}
	if len(ids) == 0 {
		return EffectDraw{}, false
	}
	at, _ := Inclusive(src, 0, len(ids)-1)
	id := ids[at]
	if e.Spells == nil || int(id) >= e.Spells.Len() {
		return EffectDraw{}, false
	}
	p := e.Spells.EntryParams(int(id))
	if len(p) <= 20 || p[20] <= 0 {
		return EffectDraw{}, false
	}
	scalar := p[20]
	ratio := float64(budget) / float64(10*int64(scalar))
	if ratio <= 1 {
		return EffectDraw{}, false
	}
	powerMax := min(int32(30*(intmath.Pow(1.2, intmath.Log2(ratio))-1)), 100)
	if e.CastInCapacity {
		powerMax = min(powerMax, capacity)
	}
	if powerMax < 0 || powerMax == 0 && !e.CastAtZero {
		return EffectDraw{}, false
	}
	var power int
	if powerMax == 0 {
		// The draw is taken over two choices, for a source may take none
		// over one.
		Inclusive(src, 0, 1)
		power = 1
	} else {
		power, _ = Inclusive(src, 1, int(powerMax))
	}
	cast := int32(SpellPrice(scalar, int32(power)))
	return EffectDraw{Effect: Effect{Kind: castSpell,
		Operand: PackCast(uint16(id), int32(power))}, Cast: cast}, true
}
