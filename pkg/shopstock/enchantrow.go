package shopstock

import "againrom/pkg/formats/itemrec"

// OperandForm is where an effect's operand holds the value an enchant reads
// and raises.
type OperandForm uint8

const (
	// FormPlain is the whole operand.
	FormPlain OperandForm = iota
	// FormRange is a base byte and a spread byte; a raise adds to the base.
	FormRange
	// FormCast is the high half, a cast's power.
	FormCast
)

// Value is the value of operand op: a range's base plus spread, a cast's
// power word unsigned, else the operand.
func (f OperandForm) Value(op uint32) int64 {
	switch f {
	case FormRange:
		return int64(OperandBase(op)) + int64(OperandSpread(op))
	case FormCast:
		return int64(OperandHigh(op))
	}
	return int64(op)
}

// Raise is op with a added to its value's field; a range's base wraps
// within its byte.
func (f OperandForm) Raise(op, a uint32) uint32 {
	switch f {
	case FormRange:
		return op&^0xff | (op+a)&0xff
	case FormCast:
		return op + a<<16
	}
	return op + a
}

// TagRule is one use's enchant rule for the tags First..Last: the operand
// form, Cap, the most one raise adds (0: no raise), and Ceiling, when above
// 0, the value a raise stays under in place of the table's maximum.
type TagRule struct {
	First, Last  uint8
	Form         OperandForm
	Cap, Ceiling int64
}

// TagRules is one use's rules; the first holding a tag decides it, and a tag
// none holds is plain and takes no raise.
type TagRules []TagRule

// ShopTagRules are both games' shop enchant rules: a cast and the ranged
// tags of the item record. The shop raises nothing.
var ShopTagRules = TagRules{
	{First: CastKind, Last: CastKind, Form: FormCast},
	{First: itemrec.TagRangedFirst, Last: itemrec.TagRangedLast, Form: FormRange},
}

// InnTagRules are the second game's Inn enchant rules, the caps per tag of
// R2-ENGINE-3890; the raise reads tags 0x2c..0x31 as ranged.
var InnTagRules = TagRules{
	{First: 2, Last: 5, Cap: 1}, {First: 0x10, Last: 0x13, Cap: 1},
	{First: 8, Last: 8, Cap: 20}, {First: 0xb, Last: 0xb, Cap: 20},
	{First: 6, Last: 7, Cap: 8}, {First: 9, Last: 0xa, Cap: 8}, {First: 0xc, Last: 0xd, Cap: 8},
	{First: 0xf, Last: 0xf, Cap: 8}, {First: 0x2b, Last: 0x2b, Cap: 8},
	{First: 0x14, Last: 0x25, Cap: 5},
	{First: CastKind, Last: CastKind, Form: FormCast, Cap: 8, Ceiling: 100},
	{First: itemrec.TagRangedFirst, Last: 0x31, Form: FormRange, Cap: 8},
}

// Row is the effect row of kind under these rules, with the effect table's
// cost, minimum and maximum. Every EffectRow is built here.
func (r TagRules) Row(kind uint8, cost, minimum, maximum int32) EffectRow {
	row := EffectRow{Kind: kind, Cost: cost, Minimum: minimum, Maximum: maximum}
	for _, rule := range r {
		if kind >= rule.First && kind <= rule.Last {
			row.TagRule = rule
			break
		}
	}
	return row
}

// EffectRow is one effect tag's enchant row for one use: the effect table's
// point cost, the weight a value pays, its minimum and maximum, and the use's
// rule for the tag.
type EffectRow struct {
	Kind                   uint8
	Cost, Minimum, Maximum int32
	TagRule
}

// EffectRowOf is kind's row of table under rules, with the columns the row
// has; false when the table lacks the row or its first three columns.
func EffectRowOf(table Params, rules TagRules, kind uint8) (EffectRow, bool) {
	if table == nil || int(kind) >= table.Len() {
		return rules.Row(kind, 0, 0, 0), false
	}
	p := table.EntryParams(int(kind))
	var c [3]int32
	copy(c[:], p)
	return rules.Row(kind, c[0], c[1], c[2]), len(p) >= 3
}

// Points is the points an effect of operand op costs: its value times the
// cost.
func (r EffectRow) Points(op uint32) int64 { return r.Form.Value(op) * int64(r.Cost) }

// Limit is the most a raise adds to an effect of operand op: the least of
// the cap and the room under the ceiling, else the maximum; 0 without a cap.
func (r EffectRow) Limit(op uint32) int64 {
	if r.Cap == 0 {
		return 0
	}
	return min(r.Room(op), r.Cap)
}

func (r EffectRow) Room(op uint32) int64 {
	ceiling := int64(r.Maximum)
	if r.Ceiling > 0 {
		ceiling = r.Ceiling
	}
	return ceiling - r.Form.Value(op)
}

// StepLimit is the limit of one Inn enchant step on an effect of operand op
// (R2-ENGINE-4234): the second game's Russian build keeps Limit, negative
// above the maximum, except in the cap-1 case, which gives 1 below the
// maximum and 0 at or above it; the English build gives the whole cap below
// the maximum and 0 at or above it, so a raise passes the maximum by up to
// cap - 1 (overshoot). 0 skips the piece.
func (r EffectRow) StepLimit(op uint32, overshoot bool) int64 {
	limit := r.Limit(op)
	if overshoot || r.Cap == 1 {
		if limit > 0 {
			return r.Cap
		}
		return 0
	}
	return limit
}

// Raise is op raised by a.
func (r EffectRow) Raise(op, a uint32) uint32 { return r.Form.Raise(op, a) }
