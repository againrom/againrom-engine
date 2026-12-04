// Package itemvalue holds the one type of an Item's loaded bytes. It is a leaf:
// every holder and converter carries the value whole.
package itemvalue

// Bytes is the Item +0xe word (R2-SESSION-314) and the +0x47 byte above it (R2-ENGINE-210).
type Bytes uint32

// New joins the +0xe word and the +0x47 byte.
func New(word uint16, last uint8) Bytes { return Bytes(word) | Bytes(last)<<16 }

func (b Bytes) Word() uint16 { return uint16(b) }
func (b Bytes) Last() uint8  { return uint8(b >> 16) }
