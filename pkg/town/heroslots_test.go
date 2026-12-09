package town

import (
	"slices"
	"strings"
	"testing"
)

// An inn row names its starting heroes by hero conditions, read in the
// catalog's hero slots; an inn row with a hero but no slots, a word that
// names no hero and broken slots are refused.
func TestInnRowsNameTheirStartingHeroes(t *testing.T) {
	slots := `, "hero-slots": {"mage": 5, "female": 6}`
	c, err := DecodeCatalog([]byte(innCatalogHead+`, "offer-table": "inn"`+slots+`, "offers": [
  {"kind": 3, "topic": 7, "npc": 40, "when": [{"hero": "mage"}, {"hero": "female"}]},
  {"kind": 3, "topic": 8, "npc": 40, "when": [{"hero": "warrior"}]},
  {"kind": 3, "topic": 9, "npc": 40}]}`), catalogVocab)
	if err != nil {
		t.Fatal(err)
	}
	if *c.HeroSlots != (HeroSlots{Mage: 5, Female: 6}) {
		t.Fatalf("slots %+v", c.HeroSlots)
	}
	if r := c.Offers; !slices.Equal(r[0].When, []OfferCondition{{Hero: HeroMage}, {Hero: HeroFemale}}) || !slices.Equal(r[1].When, []OfferCondition{{Hero: HeroWarrior}}) || r[2].When != nil {
		t.Fatalf("rows %+v", r)
	}
	if c.Offers[0].Equal(OfferRow{Kind: 3, Topic: 7, NPC: 40, When: []OfferCondition{{Hero: HeroMage}}}) {
		t.Fatal("Equal ignores the sex")
	}
	for _, tc := range []struct{ head, rows, want string }{
		{`, "offer-table": "inn"`, `{"topic": 1, "npc": 1, "when": [{"hero": "mage"}]}`, "the catalog names no hero-slots"},
		{`, "offer-table": "inn"` + slots, `{"topic": 1, "npc": 1, "when": [{"hero": "fighter"}]}`, `when names hero "fighter"`},
		{`, "offer-table": "inn", "hero-slots": {"mage": -1, "female": 6}`, `{"topic": 1, "npc": 1}`, "hero-slots"},
		{`, "offer-table": "inn", "hero-slots": {"mage": 6, "female": 6}`, `{"topic": 1, "npc": 1}`, "hero-slots"},
	} {
		if _, err := DecodeCatalog([]byte(innCatalogHead+tc.head+`, "offers": [`+tc.rows+`]}`), catalogVocab); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: %v, want %q", tc.head, tc.rows, err, tc.want)
		}
	}
}
