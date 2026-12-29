package game

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

// shopStackTableRecord is the first game's stock on the scroll fixture at a
// seed and stock multiplier: a digest of the stream position after the fill,
// its next number, every row but the scroll rows, and each scroll row with
// its quantity. A change of the stack table's potion or scroll row moves it.
var shopStackTableRecord = []struct {
	seed   int64
	m      int32
	digest string
}{
	{1, 1, "9738c540f4974930"}, {2, 1, "75433abf90c2edb9"}, {3, 1, "10a113451ab407f9"}, {4, 1, "6f21d02635cd412b"},
	{5, 1, "929b27b759cf5fa9"}, {6, 1, "f5887a4ad3dd347c"}, {7, 1, "c17a9dfb639b72d6"}, {8, 1, "748328771a03d713"},
	{9, 1, "c6d461a49153d278"}, {10, 1, "05374dc46ed9102b"}, {11, 1, "bc6fd2690a654e12"}, {12, 1, "c4754a72c68c2454"},
	{1, 2, "7a929a17cce93324"}, {2, 2, "fff77374330eb29c"}, {3, 2, "bd8c5e49ff374db7"}, {4, 2, "0859b8b05a3772fa"},
	{5, 2, "c3e9bea42adad919"}, {6, 2, "38927edefcb0cb58"}, {7, 2, "c52c5f6af599705c"}, {8, 2, "fed6e86f98794e88"},
	{9, 2, "6e270457454d810d"}, {10, 2, "88039dc80f541d95"}, {11, 2, "5ac3d2186fc73252"}, {12, 2, "5234462125ab44bd"},
}

func TestShopStockFollowsTheStackTable(t *testing.T) {
	table := shopScrollStackTable()
	for _, w := range shopStackTableRecord {
		line, _ := shopScrollStackRecordLine(table, w.seed, w.m)
		if got := fmt.Sprintf("%x", sha256.Sum256([]byte(line)))[:16]; got != w.digest {
			t.Errorf("seed %d x%d: digest %s, want %s: %s", w.seed, w.m, got, w.digest, line)
		}
	}
}
