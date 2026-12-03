package sav

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// The second game's LOAD compares the version signed, takes the blob by its
// length and the tail by its end (R2-ENGINE-723); the first game's keeps the
// checks of both fields.
func TestOpenTakesTheSecondGamesHeaderFieldsApart(t *testing.T) {
	plain := secondTownFixture().file()
	end := binary.LittleEndian.Uint32(plain[4:])
	want, err := Open(plain)
	if err != nil {
		t.Fatal(err)
	}
	gap := append(append(bytes.Clone(plain[:end]), 1, 2, 3), plain[end:]...)
	binary.LittleEndian.PutUint32(gap[4:], end+3)
	got, err := Open(gap)
	if err != nil || !bytes.Equal(got.Body, want.Body) || !bytes.Equal(got.Label, want.Label) || !bytes.Equal(got.Store, want.Store) {
		t.Fatalf("a blob end past the blob: %v", err)
	}
	if _, err := got.SecondTail(); err != nil {
		t.Fatal(err)
	}
	short := bytes.Clone(plain)
	binary.LittleEndian.PutUint32(short[12:], uint32(len(plain)))
	if _, err := Open(short); err == nil {
		t.Fatal("a blob length past the file opened")
	}
	signed := bytes.Clone(plain)
	binary.LittleEndian.PutUint32(signed[8:], 0x80000000|MinVersion)
	if _, err := Open(signed); err == nil {
		t.Fatal("a negative version opened")
	}
	copy(gap, Magic)
	if _, err := Open(gap); err == nil {
		t.Fatal("the first game's header opened with disagreeing fields")
	}
}
