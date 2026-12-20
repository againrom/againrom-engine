package shopstock

import "math"

// FixedEffect selects how effect kind 1 changes an equipment price.
type FixedEffect uint8

const (
	// FixedOrdinary sizes kind 1 as any ordinary effect (SHOP-163).
	FixedOrdinary FixedEffect = iota
	// FixedReplace ends the walk with the first kind 1 operand as the
	// price, uncapped (R2-ENGINE-2336, R2-ENGINE-2337).
	FixedReplace
)

// ItemClass identifies an equipment class for cast pricing.
type ItemClass uint8

const (
	ItemWeapon ItemClass = 1 << iota
	ItemShield
	ItemArmor
)

// ItemPriceRow states one game's effect-price rules.
type ItemPriceRow struct {
	Fixed             FixedEffect
	OrdinaryCastKinds ItemClass
	SkipNegativePower bool
	Cap               int64
	SpellCol          int
	CostCol           int
	// RowScrolls prices a map scroll by its own row alone, without its
	// effects (R2-ENGINE-2335).
	RowScrolls bool
	// WrapCast keeps the low 32 bits of a cast's price (R2-ENGINE-2336).
	WrapCast bool
	// WrapSurcharge truncates the surcharge to 32 bits and adds it in 32 bits
	// before the signed cap, so a wrapped total stays negative (R2-ENGINE-4299).
	WrapSurcharge bool
}

// ItemPriceRows are the games' effect-price rows by their edition's name.
var ItemPriceRows = map[string]ItemPriceRow{"rom1": FirstItemPrice, "rom2": SecondItemPrice}

// FirstItemPrice is the first game's effect-price row.
var FirstItemPrice = ItemPriceRow{
	Fixed:             FixedOrdinary,
	OrdinaryCastKinds: ItemArmor | ItemShield,
	SkipNegativePower: true,
	Cap:               9_999_999,
	SpellCol:          20,
	CostCol:           0,
}

// SecondItemPrice is the second game's effect-price row.
var SecondItemPrice = ItemPriceRow{
	Fixed:             FixedReplace,
	OrdinaryCastKinds: ItemArmor | ItemShield,
	SkipNegativePower: false,
	Cap:               19_999_999,
	SpellCol:          20,
	CostCol:           0,
	RowScrolls:        true,
	WrapCast:          true,
	WrapSurcharge:     true,
}

const fixedPriceKind = 1

// PointsMarkup is trunc((1.5^(S/70)+1)*S*50), negative for S < 0, capped
// above at cap (SHOP-163, R2-ENGINE-2337).
func PointsMarkup(points, cap int64) int64 {
	n := float64(points)
	v := (math.Pow(1.5, n/70) + 1) * n * 50
	if cap > 0 && v >= float64(cap) {
		return cap
	}
	return int64(v)
}

// PointsSumPrice is PointsMarkup of the sum of points, capped at cap.
func PointsSumPrice(points []int32, cap int64) int64 {
	var sum int64
	for _, p := range points {
		sum += int64(p)
	}
	return PointsMarkup(sum, cap)
}

// SpellRankFactor is 2^(ln(1+L/30)/ln 1.2), the price growth of a spell cast
// at power L.
func SpellRankFactor(level int32) float64 {
	return math.Pow(2, math.Log(1+float64(level)/30)/math.Log(1.2))
}

// SpellTruncate is trunc(v), false for a NaN or a value outside a 64-bit
// integer.
func SpellTruncate(v float64) (int64, bool) {
	if math.IsNaN(v) || v >= 1<<63 || v < -1<<63 {
		return 0, false
	}
	return int64(v), true
}

// SpellPrice is trunc(10*c20*SpellRankFactor(L)), 0 outside a 64-bit integer.
func SpellPrice(c20, level int32) int64 {
	v, _ := SpellTruncate(10 * float64(c20) * SpellRankFactor(level))
	return v
}

// ScaledValue is trunc(price x shape x material), 0 for a product that is not
// a finite number: the value the shop window compares, in both games.
func ScaledValue(price int32, shape, material float64) int32 {
	return truncate32(float64(price) * shape * material)
}

// ScaledPrice is trunc(price x shape x material + 0.5), the price of one unit.
func ScaledPrice(price int32, shape, material float64) int32 {
	return truncate32(float64(price)*shape*material + 0.5)
}

func truncate32(f float64) int32 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return int32(math.Trunc(f))
}

// ScrollValue is trunc(c20*SpellRankFactor(power)/50), the stored value one
// scroll spell adds: SpellPrice's rank factor at a fiftieth of the base, in
// place of ten times it. False outside a 64-bit integer.
func ScrollValue(c20, power int32) (int64, bool) {
	return SpellTruncate(float64(c20) * SpellRankFactor(power) / 50)
}

func effectScalar(mode uint8, operand uint32) int32 {
	if mode == 0 || mode == 8 {
		return int32(operand)
	}
	return int32(int16(operand))
}

// EffectsPrice prices base and effects under row.
func EffectsPrice(base int64, effects []Effect, class ItemClass, magic, spells Params, row ItemPriceRow) int64 {
	castInPoints := class&row.OrdinaryCastKinds != 0
	var points int32
	var cast int64
	for _, e := range effects {
		if e.Kind == fixedPriceKind && row.Fixed == FixedReplace {
			return int64(int32(e.Operand))
		}
		if e.Kind == castSpell && !castInPoints {
			if spells == nil {
				continue
			}
			spell := int(int16(e.Operand))
			if spell < 0 || spell >= spells.Len() {
				continue
			}
			params := spells.EntryParams(spell)
			if len(params) <= row.SpellCol || params[row.SpellCol] <= 0 {
				continue
			}
			power := OperandPower(e.Operand)
			if power < 0 && row.SkipNegativePower {
				continue
			}
			price := SpellPrice(params[row.SpellCol], power)
			if row.WrapCast {
				price = int64(int32(price))
			}
			cast += price
			continue
		}
		if magic == nil || int(e.Kind) >= magic.Len() {
			continue
		}
		params := magic.EntryParams(int(e.Kind))
		if len(params) <= row.CostCol {
			continue
		}
		magnitude := effectScalar(e.Mode, e.Operand)
		switch ShopTagRules.Row(e.Kind, 0, 0, 0).Form {
		case FormCast:
			magnitude = OperandPower(e.Operand)
		case FormRange:
			magnitude = int32(FormRange.Value(e.Operand))
		}
		points += magnitude * params[row.CostCol]
	}
	if row.WrapSurcharge {
		total := int32(base) + int32(cast)
		if points != 0 {
			n := float64(points)
			v := (math.Pow(1.5, n/70) + 1) * n * 50
			if t, ok := SpellTruncate(v); ok {
				total += int32(t)
			} else if v > 0 && row.Cap > 0 {
				return row.Cap
			} else {
				return -1 << 31
			}
		}
		if row.Cap > 0 && total >= int32(row.Cap) {
			return row.Cap
		}
		return int64(total)
	}
	price := base + cast
	if points != 0 {
		limit := row.Cap
		if limit > 0 && price < 0 {
			limit -= price
		}
		price += PointsMarkup(int64(points), limit)
	}
	return clampPrice(price, row.Cap)
}

func clampPrice(price, cap int64) int64 {
	if cap > 0 && price >= cap {
		return cap
	}
	if price < -1<<31 {
		return -1 << 31
	}
	return price
}
