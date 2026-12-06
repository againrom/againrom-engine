package game

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// beforeDeadRankForm peels the dead-rank wrapper (version 138, tag DRK1:
// four-byte entity indices, uint32 span, base version, tag) off a World form.
// Every older form held none, so the peel drops the list order.
func beforeDeadRankForm(t *testing.T, form []byte) []byte {
	t.Helper()
	if len(form) == 0 || form[0] != 138 {
		return form
	}
	end := len(form)
	if end < 47 || string(form[end-4:]) != "DRK1" || form[end-5] >= 138 {
		t.Fatal("invalid dead-rank wrapper")
	}
	span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
	if span == 0 || span%4 != 0 || span > uint64(end-9-38) {
		t.Fatal("invalid dead-rank span", span)
	}
	base := form[end-5]
	form = bytes.Clone(form[:end-9-int(span)])
	form[0] = base
	return form
}
