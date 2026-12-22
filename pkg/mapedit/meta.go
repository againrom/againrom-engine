package mapedit

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"againrom/pkg/formats/alm"
)

// SetAngle sets the type-0 f32 at +0x08 to v.
//
// The caller's float32 reaches the field as its own bit pattern, and nothing on
// the way reads the field's current bytes back through a float. That is not an
// optimisation: a recorded angle is any 32-bit pattern the file happens to
// hold, signalling NaNs included, and a value that made a round trip through a
// float could come back quieted — so the field is written, never compared, and
// never re-encoded from what was already there.
func (e *Editor) SetAngle(v float32) error {
	return e.setWord(alm.MetaAngle, math.Float32bits(v))
}

// SetWord0C sets the type-0 stored scalar at +0x0c to v as a whole 32-bit word.
//
// It, and the four setters below it, assert no meaning for any bit of v. The
// format's own reader exposes these words raw because nothing has decoded them;
// a setter that interpreted them would be claiming more than the reader does.
func (e *Editor) SetWord0C(v uint32) error { return e.setWord(alm.MetaWord0C, v) }

// SetWord10 sets the type-0 stored scalar at +0x10 to v.
func (e *Editor) SetWord10(v uint32) error { return e.setWord(alm.MetaWord10, v) }

// SetWord14 sets the type-0 stored scalar at +0x14 to v.
func (e *Editor) SetWord14(v uint32) error { return e.setWord(alm.MetaWord14, v) }

// SetWord70 sets the type-0 mode word to v, at the format's offset.
func (e *Editor) SetWord70(v uint32) error { return e.setWord(alm.MetaModeAt(e.format), v) }

// SetWord74 sets the type-0 stored scalar after the mode word to v.
func (e *Editor) SetWord74(v uint32) error { return e.setWord(alm.MetaModeAt(e.format)+4, v) }

// SetBitmask sets the type-0 low-bit word at +0x18 to v, on the same terms: the
// whole word, no bit of it interpreted. A caller that derives the word from
// tile words uses alm.TileGroupMask.
func (e *Editor) SetBitmask(v uint32) error { return e.setWord(alm.MetaBitmask, v) }

// SetName sets the type-0 name field (+0x30 in the first game) to s.
//
// The bytes come from pkg/formats/alm, which owns both directions of this
// field's rule — which codec it is, how wide the field is, and that it stays
// terminated. None of that is restated here, so the two directions cannot drift
// apart, and this setter's whole contribution is the offset. A string the
// encoder refuses is a rejection that has written and recorded nothing; an
// accepted one replaces the field's every byte, so a shorter name leaves no
// residue of the one it replaced.
func (e *Editor) SetName(s string) error {
	img, err := alm.EncodeName(s)
	if err != nil {
		return fmt.Errorf("mapedit: %w", err)
	}
	name, _ := alm.MetaTexts(e.format)
	e.writeMeta(name.At, img)
	return nil
}

func (e *Editor) SetEncodedName(value []byte) error {
	name, _ := alm.MetaTexts(e.format)
	img, err := name.Field.Image("")
	if err != nil {
		return err
	}
	if len(value) >= len(img) || bytes.IndexByte(value, 0) >= 0 {
		return fmt.Errorf("mapedit: name needs at most %d bytes without NUL", len(img)-1)
	}
	field := e.TextField(alm.MapNameText)
	back, err := field.Encode(field.Decode(value))
	if err != nil || !bytes.Equal(back, value) {
		return fmt.Errorf("mapedit: name bytes do not round trip through Windows-1251")
	}
	copy(img, value)
	e.writeMeta(name.At, img)
	return nil
}

// SetDescription sets the type-0 description field to s, on SetName's terms
// and through the format's own field; an over-wide text is refused, not cut.
func (e *Editor) SetDescription(s string) error {
	_, desc := alm.MetaTexts(e.format)
	img, err := desc.Field.Image(s)
	if err != nil {
		return fmt.Errorf("mapedit: %w", err)
	}
	e.writeMeta(desc.At, img)
	return nil
}

// setWord is the write path of every type-0 scalar setter: the caller's word as
// its little-endian image over the four bytes at rel.
//
// It returns an error it never produces, and so do its callers. That is the
// contract's shape rather than an oversight — a type-0 scalar has no rejection
// surface, since every 32-bit pattern is a legal value of a field no bit of
// which this package interprets, while the string, grid and unit setters all do
// have one. A caller therefore writes one error path for every mutation instead
// of having to remember which six of them cannot fail.
func (e *Editor) setWord(rel int, v uint32) error {
	var img [4]byte
	binary.LittleEndian.PutUint32(img[:], v)
	e.writeMeta(rel, img[:])
	return nil
}

// writeMeta replaces the len(img) bytes at type-0 payload offset rel with img,
// as the one part of one edit.
//
// The region's width is the image's own length, so a caller cannot name a field
// and hand over the wrong number of bytes for it: a four-byte word writes four
// and a field image writes whatever width the encoder built. Both land inside
// the type-0 payload, whose length acceptance fixed at 632 bytes, so the
// subscript is in bounds by the load invariant.
//
// No setter here can fail for a missing section, and that is a fact about the
// format rather than an omission: type-0 is one of the records alm refuses a
// stream without, so it is located on every buffer this model holds.
func (e *Editor) writeMeta(rel int, img []byte) {
	at := e.locate().required(alm.TypeMeta).abs(rel)
	e.apply(edit{replace(at, e.data[at:at+len(img)], img)})
}
