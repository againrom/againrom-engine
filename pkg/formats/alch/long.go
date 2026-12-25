package alch

import (
	"encoding/binary"
	"errors"

	"againrom/pkg/formats/itemrec"
)

const (
	// Slots is the long form's twelve slot dwords at file +0x140 (HERO-247).
	Slots = 12
	// slotsAt and entriesAt are the slot dwords and the first item entry,
	// counted from the end of the header.
	slotsAt   = 0x140 - HeaderSize
	entriesAt = 0x170 - HeaderSize
	// playerSize is the payload's Player bytes, money first, before the
	// archive (PARTY-CARRY-005).
	playerSize = 16
	// CreationAt is file +0xa4, where the writer repeats the 28 creation
	// bytes of file +0x54..+0x6f, counted from +0x90.
	CreationAt = 0xa4 - 0x90
)

var ErrLong = errors.New("alch: the long form is out of bounds")

// Item is one item entry (ITEM-281): the picture word, the flags, the
// attribute count and the attribute stream.
type Item struct {
	Word   uint16
	Flags  byte
	Count  byte
	Stream []byte
}

// Long is the long form after the header (HERO-247): money at +0x8c, the
// rows +0x90..+0x13f kept whole, the slot dwords, one entry per nonzero
// slot, the payload (16 Player bytes, then the archive) and any bytes after.
type Long struct {
	Money   uint32
	Rows    [slotsAt - 4]byte
	Slots   [Slots]uint32
	Items   [Slots]Item
	Payload []byte
	Tail    []byte
}

// Archive is the payload's compressed object graph, empty without one.
func (l Long) Archive() []byte {
	return l.Payload[min(playerSize, len(l.Payload)):]
}

// Purse is the money the hero joins with: the Player bytes' (HERO-246), the
// header's where the payload holds none.
func (l Long) Purse() uint32 {
	if len(l.Payload) < playerSize {
		return l.Money
	}
	return binary.LittleEndian.Uint32(l.Payload)
}

// Counts are Player +0x48, +0x4c and +0x54 the hero joins with, from the
// payload as Purse; the rows +0x90, +0x94 and +0x98 repeat them.
func (l Long) Counts() (c [3]uint32) {
	from := l.Rows[:]
	if len(l.Payload) >= playerSize {
		from = l.Payload[4:]
	}
	for i := range c {
		c[i] = binary.LittleEndian.Uint32(from[4*i:])
	}
	return c
}

// SetCounts stores c in the rows and in the Player bytes of the payload.
func (l *Long) SetCounts(c [3]uint32) {
	for i, v := range c {
		binary.LittleEndian.PutUint32(l.Rows[4*i:], v)
		if len(l.Payload) >= playerSize {
			binary.LittleEndian.PutUint32(l.Payload[4+4*i:], v)
		}
	}
}

// SetPayload stores money and archive in the payload and keeps its other
// Player bytes. The payload is counted in words, so an odd archive gains a
// zero byte, which the codec reads as an empty literal (SAV-CODEC-022).
func (l *Long) SetPayload(money uint32, archive []byte) {
	player := make([]byte, playerSize, playerSize+len(archive)+1)
	copy(player, l.Payload)
	binary.LittleEndian.PutUint32(player, money)
	l.Payload = append(player, archive...)
	if len(l.Payload)%2 != 0 {
		l.Payload = append(l.Payload, 0)
	}
}

// ReadLong decodes b, the bytes after a long form's header.
func ReadLong(b []byte) (Long, error) {
	var l Long
	if len(b) < entriesAt {
		return l, ErrLong
	}
	l.Money = binary.LittleEndian.Uint32(b)
	copy(l.Rows[:], b[4:])
	at := entriesAt
	for i := range l.Slots {
		l.Slots[i] = binary.LittleEndian.Uint32(b[slotsAt+4*i:])
		if l.Slots[i] == 0 {
			continue
		}
		if len(b)-at < 5 || len(b)-at-5 < int(b[at+4]) {
			return l, ErrLong
		}
		n := int(b[at+4])
		l.Items[i] = Item{Word: binary.LittleEndian.Uint16(b[at:]), Flags: b[at+2], Count: b[at+3],
			Stream: append([]byte{}, b[at+5:at+5+n]...)}
		at += 5 + n
	}
	if len(b)-at < 4 {
		return l, ErrLong
	}
	words := uint64(binary.LittleEndian.Uint32(b[at:]))
	at += 4
	if 2*words > uint64(len(b)-at) {
		return l, ErrLong
	}
	l.Payload = append([]byte{}, b[at:at+int(2*words)]...)
	l.Tail = append([]byte{}, b[at+int(2*words):]...)
	return l, nil
}

// WriteLong is the bytes after the header of l; an entry follows each
// nonzero slot dword.
func WriteLong(l Long) ([]byte, error) {
	if len(l.Payload)%2 != 0 {
		return nil, ErrLong
	}
	b := binary.LittleEndian.AppendUint32(nil, l.Money)
	b = append(b, l.Rows[:]...)
	for _, s := range l.Slots {
		b = binary.LittleEndian.AppendUint32(b, s)
	}
	for i, s := range l.Slots {
		if s == 0 {
			continue
		}
		it := l.Items[i]
		if len(it.Stream) > 0xff {
			return nil, ErrLong
		}
		b = binary.LittleEndian.AppendUint16(b, it.Word)
		b = append(append(b, it.Flags, it.Count, byte(len(it.Stream))), it.Stream...)
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(len(l.Payload)/2))
	return append(append(b, l.Payload...), l.Tail...), nil
}

// NewItem is the entry of an item: tag 1 with the price, its base pairs, then,
// when it has effects, the marker pair and the effect pairs, flags 0x20 and,
// for a cast, 0x10 (ITEM-PRICETAG-144, ITEM-152, ITEM-155).
func NewItem(word uint16, price uint32, base [][2]byte, effects []itemrec.Effect) Item {
	pairs, cast := itemrec.Pairs(effects)
	// The effects stay where the stream's length byte cannot hold both.
	if 5+2*(len(base)+1+len(pairs)) > 0xff {
		base = nil
	}
	it := Item{Word: word, Count: 1 + byte(len(base)), Stream: binary.LittleEndian.AppendUint32([]byte{itemrec.TagPrice}, price)}
	for _, p := range base {
		it.Stream = append(it.Stream, p[0], p[1])
	}
	if len(pairs) == 0 {
		return it
	}
	it.Flags, it.Count = 0x20, it.Count+1+byte(len(pairs))
	if cast {
		it.Flags |= 0x10
	}
	it.Stream = itemrec.Stream(it.Stream, price, pairs)
	return it
}

// Parse reads the stream: tag 1 a dword price, every other tag one byte. The
// pairs after the marker are the effects; those before it are the base pairs
// of the item's word, which are not effects.
func (it Item) Parse() (price uint32, hasPrice bool, effects []itemrec.Effect, err error) {
	var pairs [][2]byte
	marked := false
	for s := it.Stream; len(s) > 0; {
		switch {
		case s[0] == itemrec.TagPrice && len(s) >= 5:
			price, hasPrice, s = binary.LittleEndian.Uint32(s[1:]), true, s[5:]
		case len(s) < 2 || s[0] == itemrec.TagPrice:
			return 0, false, nil, ErrLong
		default:
			if s[0] == itemrec.TagMarker {
				marked = true
			} else if marked {
				pairs = append(pairs, [2]byte{s[0], s[1]})
			}
			s = s[2:]
		}
	}
	effects, err = itemrec.Effects(pairs)
	return price, hasPrice, effects, err
}
