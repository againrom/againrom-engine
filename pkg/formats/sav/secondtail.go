package sav

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/formats/bytecursor"
)

// SecondTail is the second game's campaign tail after the state store: the
// pair list, the Scenario record and nine client buffers, tiled to the end
// of the file (R2-SESSION-021, R2-SESSION-238).
type SecondTail struct {
	// Pairs are the pair list's elements; PairTail the two DWORDs after them.
	Pairs    [][2]uint32
	PairTail [2]uint32

	// Bank is the Scenario record's 4,096-byte bank as its 1,024 DWORD slots
	// (R2-SESSION-023); Shops the 320 bytes after it: the assortment records
	// of locations 0..3, four category cells each, row-major with a 0x50-byte
	// row and a 0x14-byte cell (R2-SESSION-156, R2-ENGINE-263).
	Bank  [1024]int32
	Shops [4][4]SecondShopCell

	// Locations are the availability records in file order and Current the
	// list ordinal of the current one (R2-SESSION-155).
	Locations []SecondLocation
	Current   uint32

	// Buffers are the nine client buffers, carried as read.
	Buffers [9]SecondBuffer
}

// SecondLocation is one availability record: ID, kind and 16 raw bytes.
type SecondLocation struct {
	ID, Kind uint32
	Raw      [16]byte
}

// SecondShopCell is one category cell of an assortment record: minimum
// price, maximum price, draws, quantity bound and mask (R2-ENGINE-263).
type SecondShopCell struct {
	Min, Max, Draws, Bound int32
	Mask                   uint32
}

// SecondBuffer is one client buffer: two words and its bytes.
type SecondBuffer struct {
	A, B uint16
	Data []byte
}

const (
	secondBankLen   = 4096
	secondGridLen   = 320
	secondCellBytes = 0x14
	secondNodeLen   = 24
	maxSecondTailN  = 1 << 16
	secondBufferHdr = 8
)

// SecondTail answers a second-game file's campaign tail.
func (f *File) SecondTail() (SecondTail, error) {
	if !f.SecondGame() {
		return SecondTail{}, fmt.Errorf("sav: a first-game save has no second-game tail")
	}
	if f.secondTailErr != nil {
		return SecondTail{}, f.secondTailErr
	}
	if f.secondTail == nil {
		return SecondTail{}, fmt.Errorf("sav: the tail does not frame as a state store")
	}
	return *cloneSecondTail(f.secondTail), nil
}

// cloneSecondTail detaches every list of t; nil stays nil.
func cloneSecondTail(t *SecondTail) *SecondTail {
	if t == nil {
		return nil
	}
	out := *t
	out.Pairs = append([][2]uint32(nil), out.Pairs...)
	out.Locations = append([]SecondLocation(nil), out.Locations...)
	for i := range out.Buffers {
		out.Buffers[i].Data = append([]byte(nil), out.Buffers[i].Data...)
	}
	return &out
}

// CurrentLocation is the record Current names, and false when it names none.
func (t SecondTail) CurrentLocation() (SecondLocation, bool) {
	if uint64(t.Current) >= uint64(len(t.Locations)) {
		return SecondLocation{}, false
	}
	return t.Locations[t.Current], true
}

// parseSecondTail refuses a tail that ends inside a record. Bytes after the
// last record are ignored, as in the first game (SAV-PHYSUFFIX-237).
func parseSecondTail(b []byte) (*SecondTail, error) {
	r := bytecursor.Cursor{B: b, Fail: secondTailOverrun}
	out := &SecondTail{}
	n := r.Dword("")
	if r.Err == nil && (n > maxSecondTailN || uint64(n)*8 > uint64(len(b))) {
		return nil, fmt.Errorf("sav: second-game pair count %d exceeds the tail", n)
	}
	for i := uint32(0); i < n && r.Err == nil; i++ {
		out.Pairs = append(out.Pairs, [2]uint32{r.Dword(""), r.Dword("")})
	}
	out.PairTail = [2]uint32{r.Dword(""), r.Dword("")}
	if bank := r.Bytes(secondBankLen, ""); bank != nil {
		for i := range out.Bank {
			out.Bank[i] = int32(binary.LittleEndian.Uint32(bank[4*i:]))
		}
	}
	if grid := r.Bytes(secondGridLen, ""); grid != nil {
		for i := range 16 {
			c := grid[i*secondCellBytes:]
			out.Shops[i/4][i%4] = SecondShopCell{Min: int32(binary.LittleEndian.Uint32(c)), Max: int32(binary.LittleEndian.Uint32(c[4:])),
				Draws: int32(binary.LittleEndian.Uint32(c[8:])), Bound: int32(binary.LittleEndian.Uint32(c[12:])), Mask: binary.LittleEndian.Uint32(c[16:])}
		}
	}
	n = r.Dword("")
	if r.Err == nil && (n > maxSecondTailN || uint64(n)*secondNodeLen > uint64(len(b))) {
		return nil, fmt.Errorf("sav: second-game location count %d exceeds the tail", n)
	}
	for i := uint32(0); i < n && r.Err == nil; i++ {
		l := SecondLocation{ID: r.Dword(""), Kind: r.Dword("")}
		copy(l.Raw[:], r.Bytes(16, ""))
		out.Locations = append(out.Locations, l)
	}
	out.Current = r.Dword("")
	var err error
	if out.Buffers, err = readSecondCells(&r); err != nil {
		return nil, err
	}
	if r.Err != nil {
		return nil, r.Err
	}
	return out, nil
}

// readSecondCells reads the nine client buffers at r.
func readSecondCells(r *bytecursor.Cursor) (cells [9]SecondBuffer, err error) {
	for i := range cells {
		buf := SecondBuffer{A: r.Word(""), B: r.Word("")}
		size := r.Dword("")
		if r.Err == nil && uint64(size) > uint64(len(r.B)) {
			return cells, fmt.Errorf("sav: second-game buffer %d declares %d bytes", i, size)
		}
		buf.Data = append([]byte(nil), r.Bytes(int(size), "")...)
		cells[i] = buf
	}
	return cells, r.Err
}

// SecondCells reads the nine client buffers of b in their stored form, the
// form of a character file's section C too (R2-SESSION-515). False when b
// does not hold nine.
func SecondCells(b []byte) ([9]SecondBuffer, bool) {
	r := bytecursor.Cursor{B: b, Fail: secondTailOverrun}
	cells, err := readSecondCells(&r)
	if err != nil {
		return [9]SecondBuffer{}, false
	}
	return cells, true
}

// AppendSecondCells appends the nine client buffers in their stored form.
func AppendSecondCells(out []byte, cells [9]SecondBuffer) []byte {
	le := binary.LittleEndian
	for _, b := range cells {
		out = le.AppendUint16(le.AppendUint16(out, b.A), b.B)
		out = le.AppendUint32(out, uint32(len(b.Data)))
		out = append(out, b.Data...)
	}
	return out
}

// secondTailSize is the bytes serializeSecondTail writes for t, bounded
// before any byte is appended.
func secondTailSize(t *SecondTail) (uint64, error) {
	if t == nil {
		return 0, fmt.Errorf("sav: missing second-game tail")
	}
	if len(t.Pairs) > maxSecondTailN || len(t.Locations) > maxSecondTailN {
		return 0, fmt.Errorf("sav: second-game tail lists exceed %d elements", maxSecondTailN)
	}
	n := 4 + 8*uint64(len(t.Pairs)) + 8 + secondBankLen + secondGridLen + 4 + secondNodeLen*uint64(len(t.Locations)) + 4
	for _, b := range t.Buffers {
		n += secondBufferHdr + uint64(len(b.Data))
	}
	return n, nil
}

// serializeSecondTail is parseSecondTail's inverse.
func serializeSecondTail(t *SecondTail) ([]byte, error) {
	n, err := secondTailSize(t)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	out := make([]byte, 0, n)
	out = le.AppendUint32(out, uint32(len(t.Pairs)))
	for _, p := range t.Pairs {
		out = le.AppendUint32(le.AppendUint32(out, p[0]), p[1])
	}
	out = le.AppendUint32(le.AppendUint32(out, t.PairTail[0]), t.PairTail[1])
	for _, v := range t.Bank {
		out = le.AppendUint32(out, uint32(v))
	}
	for i := range 16 {
		c := t.Shops[i/4][i%4]
		for _, v := range []uint32{uint32(c.Min), uint32(c.Max), uint32(c.Draws), uint32(c.Bound), c.Mask} {
			out = le.AppendUint32(out, v)
		}
	}
	out = le.AppendUint32(out, uint32(len(t.Locations)))
	for _, l := range t.Locations {
		out = le.AppendUint32(le.AppendUint32(out, l.ID), l.Kind)
		out = append(out, l.Raw[:]...)
	}
	out = le.AppendUint32(out, t.Current)
	out = AppendSecondCells(out, t.Buffers)
	if uint64(len(out)) != n {
		return nil, fmt.Errorf("sav: second-game tail wrote %d of %d bytes", len(out), n)
	}
	return out, nil
}

func secondTailOverrun(off, _, _ int, _ string) error {
	return fmt.Errorf("sav: second-game tail overruns at %d", off)
}
