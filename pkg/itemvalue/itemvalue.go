// Package itemvalue holds the one type of an Item's loaded bytes. It is a leaf:
// every holder and converter carries the value whole.
package itemvalue

// Bytes is the Item +0xe word (R2-SESSION-314), the +0x47 byte above it
// (R2-ENGINE-210) and, above both, the piece's own capacity word +0x48
// (R2-ENGINE-5645) with a bit that says it is held. A piece holds the word
// only where it differs from a new item's.
type Bytes uint64

const (
	capacityShift       = 24
	capacityHeld  Bytes = 1 << 40
	capacityBits        = capacityHeld | 0xffff<<capacityShift
)

// New joins the +0xe word and the +0x47 byte.
func New(word uint16, last uint8) Bytes { return Bytes(word) | Bytes(last)<<16 }

func (b Bytes) Word() uint16 { return uint16(b) }
func (b Bytes) Last() uint8  { return uint8(b >> 16) }

// Capacity is the piece's own capacity word, false where it is a new item's.
func (b Bytes) Capacity() (uint16, bool) { return uint16(b >> capacityShift), b&capacityHeld != 0 }

// WithCapacity is b holding word as the piece's own capacity.
func (b Bytes) WithCapacity(word uint16) Bytes {
	return b&^capacityBits | capacityHeld | Bytes(word)<<capacityShift
}

// Settled is b without a capacity equal to fresh, a new item's.
func (b Bytes) Settled(fresh uint16) Bytes {
	if word, held := b.Capacity(); held && word == fresh {
		return b &^ capacityBits
	}
	return b
}

// Halves is the loaded bytes and the held capacity apart, as the World's byte
// form writes them; Join puts them together.
func (b Bytes) Halves() (loaded, capacity uint32) {
	return uint32(b &^ capacityBits), uint32(b >> capacityShift)
}

// Join is the value of the two halves, false for a half no value has.
func Join(loaded, capacity uint32) (Bytes, bool) {
	b := Bytes(loaded) | Bytes(capacity)<<capacityShift
	l, c := b.Halves()
	return b, l == loaded && c == capacity && (capacity == 0 || b&capacityHeld != 0)
}
