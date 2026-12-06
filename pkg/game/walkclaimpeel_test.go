package game

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// beforeWalkClaimForm peels the walk-claim wrapper (version 125, tag WCL1:
// nine-byte rows, uint32 span, base version, tag) off a World form. Every
// older form held none, so the peel drops the claims.
func beforeWalkClaimForm(t *testing.T, form []byte) []byte {
	t.Helper()
	if len(form) == 0 || form[0] != 125 {
		return form
	}
	end := len(form)
	if end < 47 || string(form[end-4:]) != "WCL1" || form[end-5] >= 125 {
		t.Fatal("invalid walk-claim wrapper")
	}
	span := uint64(binary.LittleEndian.Uint32(form[end-9:]))
	if span == 0 || span%9 != 0 || span > uint64(end-9-38) {
		t.Fatal("invalid walk-claim span", span)
	}
	base := form[end-5]
	form = bytes.Clone(form[:end-9-int(span)])
	form[0] = base
	return form
}
