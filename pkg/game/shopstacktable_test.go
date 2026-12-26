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
	{1, 1, "300975edbb27c02b"}, {2, 1, "9faff8d5b31ae81b"}, {3, 1, "352c982b9cf30e9d"}, {4, 1, "9d1468f19d5eef44"},
	{5, 1, "c99a2dfc7b3fa0d8"}, {6, 1, "16fb657934f11655"}, {7, 1, "12cb672f8f3bfc6a"}, {8, 1, "838b0c22f067856d"},
	{9, 1, "caf101acfcfc55da"}, {10, 1, "da2c12acf8b1e934"}, {11, 1, "0d0aa672c0399c91"}, {12, 1, "0192fc1789594602"},
	{1, 2, "7fe1037317307b8e"}, {2, 2, "db249a8cd3a33359"}, {3, 2, "c19754c70073788f"}, {4, 2, "aa79f71ecc90f809"},
	{5, 2, "11c0ed747ea09cbb"}, {6, 2, "1e137de254804cb6"}, {7, 2, "e35731be46cf6c25"}, {8, 2, "7a2188c72cd882f4"},
	{9, 2, "90c5327016f4394d"}, {10, 2, "7f008670067a4108"}, {11, 2, "7952b76059daaec2"}, {12, 2, "6b35bf533eeda959"},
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
