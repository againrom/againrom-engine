package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
)

// Mission 10's automatic link leads past the town of chapter 20 to 30, so the
// party's first town is chapter 40's: a side mission 1 to 9 is offered there,
// each by the visitor it was listed with.
func TestSideOfChapterZeroGoesToTheTownTheLinksReach(t *testing.T) {
	c := Campaign{Main: []int{10, 20, 30, 40}, Offered: []int{5, 7, 20, 40}, Auto: map[int]int{10: 30}, Chapters: map[int]Chapter{
		10: {Mission: 10, Shop: []int{20}, Inn: []int{7}, InnNPC: []int{44}},
		20: {Mission: 20, Shop: []int{6}},
		30: {Mission: 30, Shop: []int{40}},
		40: {Mission: 40, Inn: []int{5}, InnNPC: []int{41, 43}},
	}}.settleChapterZeroSides()
	ch := c.Chapters[40]
	if !slices.Equal(ch.Inn, []int{5, 7}) || !slices.Equal(ch.InnNPC, []int{41, 44, 43}) || !slices.Equal(ch.Shop, []int{6}) {
		t.Fatalf("chapter 40 offers inn %v by %v and shop %v; want [5 7] by [41 44 43] and [6]", ch.Inn, ch.InnNPC, ch.Shop)
	}
	if left := c.Chapters[20].Shop; len(left) != 0 {
		t.Fatalf("chapter 20, which the party never enters, keeps %v", left)
	}
}

func TestSideOfChapterZeroListedLaterIsNamed(t *testing.T) {
	c := Campaign{Main: []int{10, 20, 30}, TownBoundary: 20, Chapters: map[int]Chapter{
		10: {Mission: 10, Shop: []int{3}},
		30: {Mission: 30, Shop: []int{5, 35}},
	}}.settleChapterZeroSides()
	lines := c.movedSideWarnings(mod.Source{Mod: "m", File: "scenario.reg"}).Lines()
	if len(lines) != 1 || !strings.Contains(lines[0], "mission 5 is listed by chapter 30") || !strings.Contains(lines[0], "(chapter 20)") {
		t.Fatalf("warnings: %q", lines)
	}
}
