package game

import (
	"testing"

	"againrom/pkg/town"
)

// An Inn row added as data, with a board, takes the board's page through the
// one page path; a row without a board does not.
func TestInnRowAsDataBuildsTheBoardPage(t *testing.T) {
	const mode town.InnMode = "testboard"
	hostInnProfiles[mode] = &innProfile{board: &innBoard{awardCaption: map[int]int{1: 2}, awardColumns: 4}}
	defer delete(hostInnProfiles, mode)
	s := &townScreen{visit: &missionShopVisit{inn: mode}}
	if !s.questPage() {
		t.Fatal("a row with a board does not show the board page")
	}
	if got := hostInnProfile(mode).board.awardColumns; got != 4 {
		t.Fatalf("award columns = %d, want 4", got)
	}
	other := 9
	if b := s.questListButton(town.ButtonSpec{Caption: &other}); *b.Caption != 9 {
		t.Fatalf("a caption the row does not name changed to %d", *b.Caption)
	}
	s.visit.inn = town.InnBank
	if s.questPage() {
		t.Fatal("a row without a board shows the board page")
	}
}
