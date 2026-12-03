package alm

import (
	"encoding/binary"
	"testing"
)

func TestInnItemTakesTheLastMatchingMapRow(t *testing.T) {
	var m Map
	m.Meta.Count11[0] = 4
	for _, row := range [][3]uint32{{7, 2, 3661}, {8, 2, 3662}, {7, 0x20, 3663}, {9, 2, 0xffff0e60}} {
		for _, v := range row {
			m.Extension[1] = binary.LittleEndian.AppendUint32(m.Extension[1], v)
		}
	}
	words := m.InnItems()
	if words[7] != 0 || words[8] != 3662 || words[9] != 0x0e60 {
		t.Fatalf("last inn words %v", words)
	}
	m.Extension[1] = m.Extension[1][:10]
	if words := m.InnItems(); len(words) != 0 {
		t.Fatalf("truncated list produced %v", words)
	}
}
