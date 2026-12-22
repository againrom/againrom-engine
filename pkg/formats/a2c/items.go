package a2c

import (
	"encoding/binary"

	"againrom/pkg/formats/itemrec"
)

const (
	// WornRecords is D's record count: unit +0x74, +0x78 and slots 3..12
	// (R2-SESSION-516).
	WornRecords = 12
	// ListHeaderSize is D's and F's header; its u16 at 7 is the records'
	// length (R2-SESSION-022, R2-SESSION-672).
	ListHeaderSize = 9
	// maxUnits is the units the low four flag bits count (R2-SESSION-671).
	maxUnits = itemrec.MaxPairs
)

// Item is one record of D or F (R2-SESSION-516, R2-SESSION-671). Word is
// item +0x40, 0 an empty slot. Kind is item +0x44: types 3 and 4 take the
// count form; a read gives 0. Price is item +0x1c, stored in the effect form
// and not read back by the original's reader.
type Item struct {
	Word    uint16
	Kind    uint8
	Count   uint16
	Price   uint32
	Effects []itemrec.Effect
}

// EncodeItems is a D or F body: the header with its first seven bytes zero
// and the records' length, then each record in the serializer's form.
func EncodeItems(items []Item) ([]byte, error) {
	out := make([]byte, ListHeaderSize)
	for _, it := range items {
		pairs, cast := itemrec.Pairs(itemrec.Fit(it.Effects, maxUnits))
		switch {
		case it.Word == 0:
			out = append(out, 0, 0, 0x81)
		case len(pairs) == 0 || it.Kind == 3 || it.Kind == 4 || it.Count == 0:
			out = binary.LittleEndian.AppendUint16(out, it.Word)
			if it.Count < 0x40 {
				out = append(out, 0x80|byte(it.Count))
			} else {
				out = binary.LittleEndian.AppendUint16(append(out, 0), it.Count)
			}
		default:
			flags := 0x20 | byte(len(pairs))
			if cast {
				flags |= 0x10
			}
			out = binary.LittleEndian.AppendUint16(out, it.Word)
			out = binary.LittleEndian.AppendUint32(append(out, flags), it.Price)
			for _, p := range pairs {
				out = append(out, p[0], p[1])
			}
		}
	}
	n := len(out) - ListHeaderSize
	if n > 0xffff {
		return nil, ErrBody
	}
	binary.LittleEndian.PutUint16(out[7:], uint16(n))
	return out, nil
}

// DecodeItems reads the records of a D or F body within its stated length,
// as the reader does: flags 0x80 give the count in the low six bits, else
// 0x20 a count of 1, a skipped price and n units, else a u16 count.
func DecodeItems(body []byte) ([]Item, error) {
	if len(body) < ListHeaderSize {
		return nil, ErrBody
	}
	n := int(binary.LittleEndian.Uint16(body[7:]))
	if n > len(body)-ListHeaderSize {
		return nil, ErrBody
	}
	p := body[ListHeaderSize : ListHeaderSize+n]
	var out []Item
	for len(p) > 0 {
		if len(p) < 3 {
			return nil, ErrBody
		}
		it := Item{Word: binary.LittleEndian.Uint16(p)}
		flags := p[2]
		p = p[3:]
		switch {
		case flags&0x80 != 0:
			it.Count = uint16(flags & 0x3f)
		case flags&0x20 != 0:
			units := int(flags & 0xf)
			if len(p) < 4+2*units {
				return nil, ErrBody
			}
			it.Count, it.Price = 1, binary.LittleEndian.Uint32(p)
			pairs := make([][2]byte, units)
			for i := range pairs {
				pairs[i] = [2]byte{p[4+2*i], p[5+2*i]}
			}
			effects, err := itemrec.Effects(pairs)
			if err != nil {
				return nil, err
			}
			it.Effects, p = effects, p[4+2*units:]
		default:
			if len(p) < 2 {
				return nil, ErrBody
			}
			it.Count, p = binary.LittleEndian.Uint16(p), p[2:]
		}
		out = append(out, it)
	}
	return out, nil
}
