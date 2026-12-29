package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testSecondGenerator(t *testing.T) *GeneratorDescription {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "game", "generators", "rom2.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := DecodeGenerator(b)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Outside the campaign the second game's New Character asks Name and Clan; Enter in Name moves to
// Clan, Enter in Clan continues, and the result stores Name|Clan. A typed
// vertical bar is refused in either field, and the first game has no clan field.
func TestChargenClanFieldTypesAndJoinsTheName(t *testing.T) {
	layout := testSecondGenerator(t)
	setup := ChargenSetup{
		Name: "Ann",
		PreCreate: &ChargenPreCreate{Prompt: "Name:", ClanPrompt: "Clan:",
			Art:             &ChargenPresentation{Layout: layout},
			OutsideCampaign: true},
		ClanSeparator: "|",
		EncodeName:    func(r rune) (byte, bool) { return byte(r), r >= 0x20 && r < 0x7f },
		Choices: []ChargenChoice{
			{Name: "Sex", Options: []string{"Male", "Female"}, Parent: -1},
			{Name: "Class", Options: []string{"Fighter", "Mage"}, Parent: -1},
			{Name: "Skill", OptionsFor: [][]string{{"Blade", "Axe"}, {"Fire", "Water"}}, Parent: 1},
		},
		Stats:  []ChargenStat{{Name: "Body", Floor: 0, Ceiling: 50, Start: 25}},
		Cost:   triangular(50),
		Budget: 1000,
	}
	c := NewChargen(setup)
	if !c.hasClan() || c.ClanText() != "" {
		t.Fatalf("clan field %v text %q, want an empty clan field", c.hasClan(), c.ClanText())
	}
	a := newTestApp(t, appRows(1), okLoader(t))
	if err := a.OpenChargen(c, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	step := func(in appInput) {
		t.Helper()
		a.step(in, now)
		now = now.Add(20 * time.Millisecond)
	}
	typeText := func(s string) {
		for _, r := range s {
			step(appInput{Typed: string(r)})
		}
	}
	if got := preControlAt(c, preControlRect(c, chargenClan).Min); got != chargenClan {
		t.Fatalf("clan rect hit %v, want chargenClan", got)
	}
	typeText("|")
	if c.NameText() != "Ann" {
		t.Fatalf("name %q accepted a vertical bar", c.NameText())
	}
	step(appInput{Enter: true})
	if c.Stage() != PreCreateStage || c.ClanText() != "" {
		t.Fatalf("Enter in Name left stage %v, clan %q; want the clan field", c.Stage(), c.ClanText())
	}
	typeText("Clan|")
	if c.ClanText() != "Clan" {
		t.Fatalf("clan %q, want Clan with the vertical bar refused", c.ClanText())
	}
	step(appInput{Enter: true})
	if c.Stage() != DetailedStage {
		t.Fatalf("Enter in Clan left stage %v, want detailed", c.Stage())
	}
	res, ok := c.Result()
	if !ok || res.Name != "Ann|Clan" {
		t.Fatalf("result %+v, %v; want Ann|Clan", res, ok)
	}
	// A return from the sheet keeps the clan line (R2-ENGINE-6552).
	if !c.Back() || c.ClanText() != "Clan" {
		t.Fatalf("after Back the clan is %q, want Clan", c.ClanText())
	}
	if NewChargen(ChargenSetup{PreCreate: &ChargenPreCreate{Art: &ChargenPresentation{Layout: testGenerator()}, OutsideCampaign: true}}).hasClan() {
		t.Fatal("the first game's layout has a clan field")
	}
}
