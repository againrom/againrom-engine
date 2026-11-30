package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestShopStockOnArrivalHasOneDrawPath states that a town arrival's stock takes
// its randomness from shopDraw: a fresh stock seed is asked for in one place,
// and every arrival refill and first-game arrival names the occasion's draw.
func TestShopStockOnArrivalHasOneDrawPath(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "pkg", "game")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if strings.Contains(line, "FreshSeed(random.ShopStock)") {
				fresh++
				if name != "shoparrival.go" {
					t.Errorf("%s:%d asks for a fresh stock seed outside the arrival draw", name, i+1)
				}
			}
			if strings.Contains(line, "shopArrival{") && !strings.Contains(line, "draw:") {
				t.Errorf("%s:%d: an arrival refill names no occasion draw", name, i+1)
			}
			if strings.Contains(line, ".arriveInTownAs(") && !strings.Contains(line, "arrived") {
				t.Errorf("%s:%d: a town arrival names no occasion", name, i+1)
			}
		}
	}
	if fresh != 1 {
		t.Fatalf("fresh stock seed requests=%d, want one", fresh)
	}
}
