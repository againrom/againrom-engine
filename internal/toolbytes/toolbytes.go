// Package toolbytes is what the developer tools share about raw bytes: where
// two files first differ and how a registry string prints.
package toolbytes

import (
	"fmt"
	"strings"
)

// FirstDiff answers the first offset at which two slices differ, or -1. A length
// difference at the end of an otherwise equal prefix reports at the shorter
// length, which is where a reader would notice it.
func FirstDiff(a, b []byte) int {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return n
	}
	return -1
}

// Escape renders s's bytes: a byte in 0x20-0x7E prints as itself and every
// other byte prints as \xNN, two lower-case hex digits. A registry string holds
// the registry's own bytes in an encoding this project maps nowhere, so the
// result is pure ASCII and maps to no code page.
func Escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c <= 0x7e {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, `\x%02x`, c)
		}
	}
	return b.String()
}
