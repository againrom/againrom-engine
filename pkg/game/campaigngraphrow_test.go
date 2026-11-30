package game

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"againrom/pkg/mod"
)

// The graph of a first-game campaign (no catalog, no inn rows) is the mission
// chain; the graph of the same campaign with the second game's town catalog
// and inn rows is laid from the catalog. Both come from one layout over the
// campaign's row.
func TestCampaignGraphRowSuppliesEachGamesNodes(t *testing.T) {
	first := graphCampaign(t)
	if row := graphRowOf(first); !row.chain || len(row.catalog) != 0 || row.innRows || row.destination || row.standalone {
		t.Fatalf("first-game row = %+v", row)
	}
	page := campaignGraphOf(first, first, mod.MissionData{}, nil)
	wantGraph(t, page, []string{
		"start at 1,0",
		"mission 10 at 1,1",
		"mission 20 at 1,2",
		"town 30 at 1,3 holds shop row 3, school row 3, inn 5, inn 6, mission 30, mission 31, mission 32",
		"shop row 3 at 2,3",
		"mission 31 at 2,4",
		"school row 3 at 3,3",
		"mission 32 at 3,4",
		"inn 5 at 1,3",
		"mission 30 at 1,4",
		"town 40 at 1,5 holds inn 7, mission 40",
		"inn 6 at 4,3 empty",
		"inn 7 at 1,5",
		"mission 40 at 1,6",
		"start > mission 10",
		"mission 10 > mission 20",
		"mission 20 > town 30",
		"shop row 3 > mission 31",
		"school row 3 > mission 32",
		"inn 5 > mission 30",
		"mission 30 > town 40",
		"inn 7 > mission 40",
	})
	for _, n := range page.Nodes {
		if n.Destination {
			t.Fatalf("first-game node %+v is a destination", n)
		}
	}

	second := graphCampaign(t)
	second.Towns = secondBook()
	row := graphRowOf(second)
	if row.chain || len(row.catalog) == 0 || !row.innRows || !row.destination || !row.standalone {
		t.Fatalf("second-game row = %+v", row)
	}
	page = campaignGraphOf(second, second, mod.MissionData{}, nil)
	lines := graphLines(page)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	towns := 0
	for _, n := range page.Nodes {
		if n.Destination {
			towns++
		}
	}
	if got, want := hex.EncodeToString(sum[:]), "6ac0bb52e4c210aeac312730e22638ba422f8f1a67a70e1972a6fb9d039a054b"; got != want || len(lines) != 232 || towns != 5 {
		t.Fatalf("second-game graph: %d lines, %d destinations, sha256 %s", len(lines), towns, got)
	}
}
