// Package bytecursor is the one bounded little-endian reader over a byte
// slice. It checks every read against the slice end, keeps the first overrun,
// and builds the overrun error from a value the caller supplies, so each
// format keeps its own error text. It imports nothing of this tree.
package bytecursor

import (
	"encoding/binary"
	"fmt"
)

// Overrun builds the error for a read of n bytes at off that the size-byte
// input cannot satisfy. what names the field being read.
type Overrun func(off, n, size int, what string) error

// Cursor is a position in B. Err holds the first overrun any read met.
type Cursor struct {
	B    []byte
	Off  int
	Err  error
	Fail Overrun
}

// Remaining is the count of bytes after Off.
func (c *Cursor) Remaining() int { return len(c.B) - c.Off }

func (c *Cursor) overrun(n int, what string) error {
	var err error
	if c.Fail != nil {
		err = c.Fail(c.Off, n, len(c.B), what)
	} else {
		err = fmt.Errorf("bytecursor: %s at %d needs %d bytes (size %d)", what, c.Off, n, len(c.B))
	}
	if c.Err == nil {
		c.Err = err
	}
	return err
}

// Take advances over n bytes and returns them as a window into B. A read past
// the end, or of a negative length, returns the overrun error and moves
// nothing.
func (c *Cursor) Take(n int, what string) ([]byte, error) {
	if n < 0 || c.Off < 0 || n > len(c.B)-c.Off {
		return nil, c.overrun(n, what)
	}
	b := c.B[c.Off : c.Off+n]
	c.Off += n
	return b, nil
}

// U8 reads one byte.
func (c *Cursor) U8(what string) (byte, error) {
	b, err := c.Take(1, what)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

// U16 reads one little-endian word.
func (c *Cursor) U16(what string) (uint16, error) {
	b, err := c.Take(2, what)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b), nil
}

// U32 reads one little-endian dword.
func (c *Cursor) U32(what string) (uint32, error) {
	b, err := c.Take(4, what)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

// Bytes, Word and Dword are the reads of a caller that checks Err once at the
// end: after the first overrun they move nothing and answer zero values.
func (c *Cursor) Bytes(n int, what string) []byte {
	if c.Err != nil {
		return nil
	}
	b, _ := c.Take(n, what)
	return b
}

// Word is Bytes for one little-endian word.
func (c *Cursor) Word(what string) uint16 {
	if b := c.Bytes(2, what); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

// Dword is Bytes for one little-endian dword.
func (c *Cursor) Dword(what string) uint32 {
	if b := c.Bytes(4, what); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}
