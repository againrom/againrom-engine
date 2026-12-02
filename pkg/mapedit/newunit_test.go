package mapedit_test

import (
	"encoding/hex"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
)

// firstUnitRecord is a new first-game unit record.
func firstUnitRecord(e *mapedit.Editor, x, y uint32, class int16, secondary uint16, owner uint32) ([]byte, error) {
	return e.NewUnit(mapedit.UnitGiven{X: x, Y: y, Owner: owner, Keys: [2]uint32{uint32(uint16(class)), uint32(secondary)}})
}

// The records are the bytes the earlier constructors wrote.
func TestNewUnitWritesTheBytesOfBothFormats(t *testing.T) {
	const first = "80050000800600001b0003000000000000000000020000000000000000000000ffffffffffffffff000000000000000000000000000000000000000000000000010000000000"
	const second = "80050000800600004d0000000000000000000000d2040000020000000000000000000000ffffffff0400800500000000"
	e, err := mapedit.NewMap(alm.DefaultNewMap())
	if err != nil {
		t.Fatal(err)
	}
	r, err := firstUnitRecord(e, 5<<8|128, 6<<8|128, 27, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(r); got != first {
		t.Errorf("first-game record\n got %s\nwant %s", got, first)
	}
	s, _ := secondOpen(t, secondPlacedMap())
	r2, err := s.NewUnit(mapedit.UnitGiven{X: 5<<8 | 128, Y: 6<<8 | 128, Owner: 2, Keys: [2]uint32{1234, 77}})
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(r2); got != second {
		t.Errorf("second-game record\n got %s\nwant %s", got, second)
	}
	if _, err := s.NewUnit(mapedit.UnitGiven{Template: 99, X: 1, Y: 1, Owner: 2}); err == nil {
		t.Error("a template the map does not hold was accepted")
	}
}
