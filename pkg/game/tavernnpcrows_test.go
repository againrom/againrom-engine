package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// One NPC record holds two tavern rows in chapter 30: the mod's row of
// order -1 offers 31 before the scenario's row offering 30. The tavern
// seats the record once and offers 31; a talk heard in the visit moves the
// seat to 30, as taking 31 does; with both taken the record leaves.
func TestTavernNPCOffersItsRowsOneAtATime(t *testing.T) {
	dir := t.TempDir()
	writeTownMod(t, dir, "rows", "[[tavern]]\ntown = 1\nchapter = 30\nnpc = 22\norder = -1\nmission = 31\n")
	f, _, err := tavernLayerFront(t, dir, []string{"main/text/inn/npc/npc22m31.txt"}, "rows")
	if err != nil {
		t.Fatal(err)
	}
	tw := f.Town
	tw.Arrive()
	seated := func(heard ...int) []TownOffer {
		var out []TownOffer
		for _, s := range innRoster(firstInnProfile(), tw, nil, heard...) {
			if o := s.offer(); o.NPC == 22 {
				out = append(out, o)
			}
		}
		return out
	}
	first := seated()
	if len(first) != 1 || first[0].Mission != 31 {
		t.Fatalf("seats of npc 22 on entry: %+v, want one offering 31", first)
	}
	if got := seated(31); len(got) != 1 || got[0].Mission != 30 {
		t.Fatalf("seats of npc 22 after hearing 31: %+v, want one offering 30", got)
	}
	if m, ok := tw.Take(TownTavern, first[0].Index); !ok || m != 31 {
		t.Fatalf("taking 31: %d %v", m, ok)
	}
	next := seated()
	if len(next) != 1 || next[0].Mission != 30 {
		t.Fatalf("seats of npc 22 after taking 31: %+v, want one offering 30", next)
	}
	if m, ok := tw.Take(TownTavern, next[0].Index); !ok || m != 30 {
		t.Fatalf("taking 30: %d %v", m, ok)
	}
	if got := seated(); len(got) != 0 {
		t.Fatalf("seats of npc 22 with both rows taken: %+v", got)
	}
}

// The graph's More field of a tavern row adds the NPC record's next row
// in the chapter; Ctrl+S writes it with its order.
func TestCampaignGraphAddsAnNPCsNextTavernRow(t *testing.T) {
	e, s, dir := handoutEditFixture(t, "english", "")
	clickPick(t, e, s, "row tavern 1 30 5")
	if err := graphField(t, e, "more", "31"); err != nil {
		t.Fatal(err)
	}
	if s.handout != "row tavern 1 30 5 0 1" {
		t.Fatalf("the new row's pick is %q", s.handout)
	}
	boxes := 0
	for _, n := range s.CampaignGraph().Nodes {
		if n.Kind == ui.GraphHandout && n.Number == 5 && strings.HasPrefix(n.Pick, "row tavern 1 30 5 ") {
			boxes++
		}
	}
	if boxes != 2 {
		t.Fatalf("npc 5 has %d boxes in chapter 30, want 2", boxes)
	}
	if err := e.Key("saveas"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.TownsFile)))
	if err != nil {
		t.Fatal(err)
	}
	if want := "[[tavern]]\ntown    = 1\nchapter = 30\nnpc     = 5\norder   = 1\nmission = 31\n"; !strings.Contains(string(raw), want) {
		t.Fatalf("towns file:\n%s\nwant the row\n%s", raw, want)
	}
}
