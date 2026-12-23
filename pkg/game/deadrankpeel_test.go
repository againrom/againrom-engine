package game

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// beforeDeadRankForm peels the structure-owner wrapper (version 143, tag SOW1:
// an id and an owner of four bytes each) and the dead-rank wrapper (version
// 138, tag DRK1: four-byte entity indices) off a World form. Every older form
// held neither, so the peel drops the owners and the list order.
func beforeDeadRankForm(t *testing.T, form []byte) []byte {
	t.Helper()
	form = peelRowWrapper(t, form, 143, "SOW1", 8)
	return peelRowWrapper(t, form, 138, "DRK1", 4)
}

// peelRowWrapper peels one outermost wrapper (section of whole rows, uint32
// span, base version, tag) off a World form that has it.
func peelRowWrapper(t *testing.T, form []byte, version byte, tag string, row uint64) []byte {
	t.Helper()
	if len(form) == 0 || form[0] != version {
		return form
	}
	end := len(form)
	if end < 47 || string(form[end-4:]) != tag || form[end-5] >= version {
		t.Fatal("invalid wrapper", tag)
	}
	span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
	if span == 0 || span%row != 0 || span > uint64(end-9-38) {
		t.Fatal("invalid wrapper span", tag, span)
	}
	base := form[end-5]
	form = bytes.Clone(form[:end-9-int(span)])
	form[0] = base
	return form
}
