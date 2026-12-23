package game

import (
	"strings"
	"testing"

	"againrom/pkg/mod"
)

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
