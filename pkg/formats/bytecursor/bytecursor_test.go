package bytecursor

import (
	"errors"
	"fmt"
	"testing"
)

func TestReadsAreLittleEndianAndBounded(t *testing.T) {
	c := Cursor{B: []byte{1, 2, 3, 4, 5, 6, 7}}
	if v, err := c.U8("a"); err != nil || v != 1 {
		t.Fatalf("u8 = %d, %v", v, err)
	}
	if v, err := c.U16("b"); err != nil || v != 0x0302 {
		t.Fatalf("u16 = %#x, %v", v, err)
	}
	if v, err := c.U32("c"); err != nil || v != 0x07060504 {
		t.Fatalf("u32 = %#x, %v", v, err)
	}
	if c.Remaining() != 0 || c.Err != nil {
		t.Fatalf("remaining %d, err %v", c.Remaining(), c.Err)
	}
}

func TestAnOverrunMovesNothingAndUsesTheCallersText(t *testing.T) {
	c := Cursor{B: []byte{1, 2}, Fail: func(off, n, size int, what string) error {
		return fmt.Errorf("%s: %d at %d of %d", what, n, off, size)
	}}
	if _, err := c.U32("dword"); err == nil || err.Error() != "dword: 4 at 0 of 2" {
		t.Fatalf("err = %v", err)
	}
	if c.Off != 0 {
		t.Fatalf("offset moved to %d", c.Off)
	}
	if _, err := c.Take(-1, "negative"); err == nil {
		t.Fatal("a negative length was accepted")
	}
	if v, err := c.U16("word"); err != nil || v != 0x0201 {
		t.Fatalf("a failed read must not stop a later one: %#x, %v", v, err)
	}
	if c.Err == nil || c.Err.Error() != "dword: 4 at 0 of 2" {
		t.Fatalf("first overrun not kept: %v", c.Err)
	}
}

func TestStickyReadsStopAtTheFirstOverrun(t *testing.T) {
	c := Cursor{B: []byte{1, 0, 0, 0, 9}}
	if c.Dword("a") != 1 || c.Err != nil {
		t.Fatalf("dword: %v", c.Err)
	}
	if c.Word("b") != 0 || c.Err == nil {
		t.Fatal("a word past the end was read")
	}
	first := c.Err
	if c.Bytes(1, "c") != nil || !errors.Is(c.Err, first) || c.Off != 4 {
		t.Fatalf("a read after the overrun moved or replaced the error: off %d, %v", c.Off, c.Err)
	}
}
