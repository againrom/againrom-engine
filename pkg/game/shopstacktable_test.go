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
	{1, 1, "31231eaf5d53e87a"}, {2, 1, "95b5d0d1028dd500"}, {3, 1, "032245ec2a008af6"}, {4, 1, "69c5c565c8e7c023"},
	{5, 1, "0de3dccc5c81ebeb"}, {6, 1, "49d654073687d00b"}, {7, 1, "d826fca235bb1801"}, {8, 1, "f0397b617c20a6c4"},
	{9, 1, "6b0c05d9d92f1dca"}, {10, 1, "d86bb86cbc995e6a"}, {11, 1, "0f6e121e04c911f8"}, {12, 1, "fc85f358b1d1cddb"},
	{1, 2, "67df62700a446bd0"}, {2, 2, "d683e4bf52ecaba8"}, {3, 2, "9901dacf4b300818"}, {4, 2, "05f23c7ed45d8a51"},
	{5, 2, "30f5d931560e8d41"}, {6, 2, "074f636a857a5642"}, {7, 2, "0a173d8a6f7a4653"}, {8, 2, "ae323dd8fe21011c"},
	{9, 2, "3964c4e495991f72"}, {10, 2, "e8ff3906927e8e32"}, {11, 2, "851b7e10461e2670"}, {12, 2, "39a907aedf975166"},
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
