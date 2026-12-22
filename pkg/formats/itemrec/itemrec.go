// Package itemrec is the effect pairs both games' character file item records
// carry: one (tag, value) pair per effect, and a second pair after a cast
// effect and after tags 0x2c..0x30 (ITEM-152, R2-SESSION-516, R2-SESSION-671).
package itemrec

import (
	"encoding/binary"
	"errors"
)

const (
	// TagPrice is the price attribute; an effect of this tag gives no pair.
	TagPrice = 1
	// TagCast is the cast effect; its second pair is TagCastPower and the
	// effect's +0x42 byte.
	TagCast      = 0x29
	TagCastPower = 0x32
	// TagRangedFirst and TagRangedLast bound the tags whose operand is a base
	// and a spread.
	TagRangedFirst = 0x2c
	TagRangedLast  = 0x30
	// TagMarker opens the effect pairs of a client item's stream (ITEM-152,
	// R2-ENGINE-5315).
	TagMarker = 0x33
	// MaxPairs is the pairs a record's four count bits hold (R2-SESSION-671).
	MaxPairs = 15
)

// Effect is one effect as a record holds it: the tag (effect +0x3c), the
// value byte (+0x40) and the byte of the second pair: +0x42 after a cast,
// +0x41 after tags 0x2c..0x30, else 0.
type Effect struct{ Tag, Value, Extra byte }

// ErrPair is a cast or a tag 0x2c..0x30 with no second pair.
var ErrPair = errors.New("itemrec: an effect lacks its second pair")

// Ranged reports whether a tag carries a base and a spread.
func Ranged(tag byte) bool { return tag >= TagRangedFirst && tag <= TagRangedLast }

func paired(tag byte) bool { return tag == TagCast || Ranged(tag) }

// Pairs is the pairs of effects in order and whether one is a cast.
func Pairs(effects []Effect) (pairs [][2]byte, cast bool) {
	for _, e := range effects {
		if e.Tag == TagPrice {
			continue
		}
		pairs = append(pairs, [2]byte{e.Tag, e.Value})
		switch {
		case e.Tag == TagCast:
			pairs, cast = append(pairs, [2]byte{TagCastPower, e.Extra}), true
		case paired(e.Tag):
			pairs = append(pairs, [2]byte{e.Tag, e.Extra})
		}
	}
	return pairs, cast
}

// Effects reads pairs back; the second pair's first byte is not read.
func Effects(pairs [][2]byte) ([]Effect, error) {
	var out []Effect
	for i := 0; i < len(pairs); i++ {
		e := Effect{Tag: pairs[i][0], Value: pairs[i][1]}
		if paired(e.Tag) {
			if i++; i >= len(pairs) {
				return nil, ErrPair
			}
			e.Extra = pairs[i][1]
		}
		out = append(out, e)
	}
	return out, nil
}

// Fit is the leading effects whose pairs number at most max; an effect is
// never split from its second pair.
func Fit(effects []Effect, max int) []Effect {
	units := 0
	for i, e := range effects {
		switch {
		case e.Tag == TagPrice:
		case paired(e.Tag):
			units += 2
		default:
			units++
		}
		if units > max {
			return effects[:i]
		}
	}
	return effects
}

// Stream is the tag stream of a client item with effects: its attributes, the
// price in their price tag, then the marker and the effect pairs.
func Stream(attributes []byte, price uint32, pairs [][2]byte) []byte {
	out := append([]byte{}, attributes...)
	for at := 0; at < len(out); at += 2 {
		if out[at] == TagPrice {
			if at+5 <= len(out) {
				binary.LittleEndian.PutUint32(out[at+1:], price)
			}
			at += 3
		}
	}
	out = append(out, TagMarker, 0)
	for _, p := range pairs {
		out = append(out, p[0], p[1])
	}
	return out
}
