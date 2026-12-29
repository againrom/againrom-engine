// Package itemvalue holds the one type of an Item's loaded bytes. It is a leaf:
// every holder and converter carries the value whole.
package itemvalue

// MaxMeasure is the most one unit of an item weighs, and the most magic its
// row holds. The weights of a pack are summed in 32 bits, as the original and
// SAV sum them: 2147 units of the heaviest thing stay a whole number, and a
// pack past that stands at the end of the 32 bits. An item's record keeps both
// in signed words; a save past them is SAVX (DIV-7560).
const MaxMeasure = 1_000_000

// Bytes is the Item +0xe word (R2-SESSION-314), the +0x47 byte above it
// (R2-ENGINE-210) and, above both, the piece's own capacity word +0x48
// (R2-ENGINE-5645) with a bit that says it is held and, past the word, the
// rest of a capacity it is too narrow for. A piece holds the capacity only
// where it differs from a new item's.
type Bytes uint64

const (
	capacityShift       = 24
	capacityHeld  Bytes = 1 << 40
	capacityLift        = 41
	capacityBits        = capacityHeld | 0xffff<<capacityShift | 0x7fff<<capacityLift
	capacityEnd         = 1 << 30
	// codeless is the Codeless mark; codelessHalf is its place in the loaded half.
	codeless     Bytes  = 1 << 56
	codelessHalf uint32 = 1 << 24
	// unmarked stands in a SAV row alone: BesideZeros writes it.
	unmarked Bytes = 1 << 57
)

// New joins the +0xe word and the +0x47 byte.
func New(word uint16, last uint8) Bytes { return Bytes(word) | Bytes(last)<<16 }

func (b Bytes) Word() uint16 { return uint16(b) }
func (b Bytes) Last() uint8  { return uint8(b >> 16) }

// Codeless reports a piece whose record states neither class nor material; a
// SAVE writes those zeros back.
func (b Bytes) Codeless() bool { return b&codeless != 0 }

// WithCodeless is b marked as Codeless.
func (b Bytes) WithCodeless() Bytes { return b | codeless }

// Coded is b without the mark: cells are compared so.
func (b Bytes) Coded() Bytes { return b &^ codeless }

// MarkedAs is b with the mark o has.
func (b Bytes) MarkedAs(o Bytes) Bytes { return b.Coded() | o&codeless }

// BesideZeros is b as a SAV row keeps it beside an item record of zeros. Such
// a record gives the mark by itself, so the row names a piece without one.
func (b Bytes) BesideZeros() Bytes {
	if b.Codeless() {
		return b.Coded()
	}
	return b | unmarked
}

// FromRow is the value of a SAV row; zeros says that its item record states no
// class, material or capacity.
func (b Bytes) FromRow(zeros bool) Bytes {
	if zeros && b&unmarked == 0 {
		b = b.WithCodeless()
	}
	return b &^ unmarked
}

// Capacity is the piece's own capacity, false where it is a new item's.
func (b Bytes) Capacity() (int32, bool) {
	lift := int32(uint32(b>>capacityLift)<<17) >> 17
	return int32(int16(b>>capacityShift)) + lift<<16, b&capacityHeld != 0
}

// WithCapacity is b holding v as the piece's own capacity.
func (b Bytes) WithCapacity(v int32) Bytes {
	v = max(-capacityEnd, min(v, capacityEnd-1<<15-1))
	lift := (v - int32(int16(v))) >> 16
	return b&^capacityBits | capacityHeld | Bytes(uint16(v))<<capacityShift | Bytes(lift&0x7fff)<<capacityLift
}

// Settled is b without a capacity equal to fresh, a new item's.
func (b Bytes) Settled(fresh int32) Bytes {
	if own, held := b.Capacity(); held && own == fresh {
		return b &^ capacityBits
	}
	return b
}

// Halves is the loaded bytes and the held capacity apart, as the World's byte
// form writes them; Join puts them together.
func (b Bytes) Halves() (loaded, capacity uint32) {
	loaded = uint32(b &^ (capacityBits | codeless))
	if b.Codeless() {
		loaded |= codelessHalf
	}
	return loaded, uint32(b >> capacityShift)
}

// Join is the value of the two halves, false for a half no value has.
func Join(loaded, capacity uint32) (Bytes, bool) {
	b := Bytes(loaded&^codelessHalf) | Bytes(capacity)<<capacityShift
	if loaded&codelessHalf != 0 {
		b |= codeless
	}
	l, c := b.Halves()
	return b, l == loaded && c == capacity && (capacity == 0 || b&capacityHeld != 0)
}
