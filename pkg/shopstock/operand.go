package shopstock

import "againrom/pkg/formats/itemrec"

// The item effect operand is one u32 whose fields sit at fixed bit offsets:
// the low byte is a range's base, the next byte its spread, the low 16 bits a
// spell or a plain value, and the high 16 bits a cast power, a duration or a
// charge count. These functions are the only place that layout is spelled.

// CastKind is the effect kind that casts a spell: low is the spell, high the
// signed power.
const CastKind = itemrec.TagCast

// Ranged reports whether an effect kind carries a base and a spread.
func Ranged(kind uint8) bool { return itemrec.Ranged(kind) }

// PackOperand is the operand with low and high halves.
func PackOperand(low, high uint16) uint32 { return uint32(low) | uint32(high)<<16 }

// PackRange is the operand of a ranged effect: base, spread and the high half.
func PackRange(base, spread uint8, high uint16) uint32 {
	return uint32(base) | uint32(spread)<<8 | uint32(high)<<16
}

// PackCast is the operand of a cast effect: the spell and a signed power.
func PackCast(spell uint16, power int32) uint32 {
	return PackOperand(spell, uint16(int16(power)))
}

// OperandLow is the low 16 bits: a spell or a plain value.
func OperandLow(op uint32) uint16 { return uint16(op) }

// castOnStruck marks a cast's spell half: the spell's effect goes on the unit
// struck, without the spell's area (DIV-7054). It is a bit of the half's second
// byte, which the original never reads (ITEM-CASTLINK-076).
const castOnStruck uint16 = 1 << 8

// castChanceShift is where the per cent chance of a cast starts in the same
// unread byte, seven bits up to its top (DIV-7156).
const castChanceShift = 9

// CastSpell is the spell a cast's low half names and whether the half holds
// the castOnStruck mark. No other code reads the mark.
func CastSpell(low uint16) (spell uint16, onStruck bool) {
	return low & 0xff, low&castOnStruck != 0
}

// CastChance is the per cent chance, 1 to 99, a cast's low half holds; 0 for
// a cast that never fails.
func CastChance(low uint16) int {
	if n := int(low >> castChanceShift); n < 100 {
		return n
	}
	return 0
}

// WithCastChance is a cast's low half with the chance percent; 100 and more is
// a cast that never fails.
func WithCastChance(low uint16, percent int) uint16 {
	if percent < 1 || percent > 99 {
		percent = 0
	}
	return low&(1<<castChanceShift-1) | uint16(percent)<<castChanceShift
}

// CastMarked reports a cast's low half that states what the original has no
// form for: a struck cast or a chance.
func CastMarked(low uint16) bool { return low&castOnStruck != 0 || CastChance(low) != 0 }

// CastOnStruck is spell's low half with the castOnStruck mark.
func CastOnStruck(spell uint16) uint16 { return spell | castOnStruck }

// OperandHigh is the high 16 bits unsigned: a duration or charge count.
func OperandHigh(op uint32) uint16 { return uint16(op >> 16) }

// OperandBase is a ranged effect's base byte.
func OperandBase(op uint32) uint8 { return uint8(op) }

// OperandSpread is a ranged effect's spread byte.
func OperandSpread(op uint32) uint8 { return uint8(op >> 8) }

// OperandPower is the high 16 bits as a signed cast power.
func OperandPower(op uint32) int32 { return int32(int16(op >> 16)) }

// RecordExtra is the byte a character file record keeps beside the low byte:
// a cast's power byte, a ranged effect's spread, else 0.
func RecordExtra(kind uint8, op uint32) byte {
	switch {
	case kind == CastKind:
		return byte(OperandHigh(op))
	case Ranged(kind):
		return OperandSpread(op)
	}
	return 0
}

// RecordOperand is the operand a record's value byte and extra byte give.
func RecordOperand(kind uint8, value, extra byte) uint32 {
	op := uint32(value)
	switch {
	case kind == CastKind:
		op |= PackOperand(0, uint16(extra))
	case Ranged(kind):
		op |= uint32(extra) << 8
	}
	return op
}
