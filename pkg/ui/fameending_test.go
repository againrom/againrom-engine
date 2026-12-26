package ui

import (
	"againrom/pkg/render/text"
	"testing"
)

// The hall entry retries an unrecorded result once, and the page says so
// until it is recorded.
func TestEndingHallEntryRetriesResultWithoutDrawWrites(t *testing.T) {
	for _, selector := range []int{0, text.SelectorConverting} {
		a := endingTestApp(t)
		a.flow.menuFont.Selector = selector
		calls := 0
		a.SetCampaignEnding(func() (EndingView, bool) {
			calls++
			return EndingView{HasScore: true, Score: -23, Recorded: calls > 1}, true
		})
		a.flow.showCampaignEnding()
		if err := a.HeadlessActivate(a.flow.endingWords().Back); err != nil {
			t.Fatal(err)
		}
		pending := func() bool {
			for _, label := range a.endingPaint().texts {
				if label.text == a.flow.endingWords().PendingHall {
					return true
				}
			}
			return false
		}
		before := calls
		if a.flow.endingPage != 2 || !a.flow.ending.Recorded || pending() || calls != before {
			t.Fatal("hall entry did not refresh the result", calls, a.flow.endingPage)
		}
	}
}

func TestPendingResultRetriesAfterRollAndFromMenu(t *testing.T) {
	a := endingTestApp(t)
	attempts, resets, reads := 0, 0, 0
	a.SetCredits(func() CreditsView { return CreditsView{Lines: []string{"Author"}} })
	a.SetCampaignEnding(func() (EndingView, bool) {
		attempts++
		return EndingView{HasScore: true, Recorded: attempts == 3}, true
	})
	a.SetCampaignEndingExit(func() {
		if a.flow.ending.Recorded {
			resets++
		}
	})
	a.SetHallOfFame(func() EndingView {
		reads++
		return EndingView{HallAvailable: true}
	})
	if !a.flow.showCampaignEnding() || a.Screen() != ScreenCredits {
		t.Fatal("credits did not open")
	}
	a.closeCredits()
	if a.Screen() != ScreenEnding || attempts != 2 || a.flow.ending.Recorded {
		t.Fatalf("the hall after the roll should still have a pending score after two attempts, got %d", attempts)
	}
	a.flow.endingBack()
	a.flow.showHallOfFame()
	if attempts != 3 || !a.flow.ending.Recorded || reads != 0 || resets != 0 {
		t.Fatalf("retry from the menu: attempts %d, reads %d, resets %d", attempts, reads, resets)
	}
	a.flow.endingBack()
	a.flow.showHallOfFame()
	a.flow.endingBack()
	if attempts != 3 || reads != 1 || resets != 1 || a.Screen() != ScreenMenu {
		t.Fatalf("ordinary hall after recording: attempts %d, reads %d, resets %d", attempts, reads, resets)
	}
}

func TestEndingHallShowsPendingResultNote(t *testing.T) {
	a := endingTestApp(t)
	a.SetCampaignEnding(func() (EndingView, bool) { return EndingView{HasScore: true, Score: 3}, true })
	a.flow.showCampaignEnding()
	if err := a.HeadlessActivate(a.flow.endingWords().Back); err != nil {
		t.Fatal(err)
	}
	for _, label := range a.endingPaint().texts {
		if label.text == a.flow.endingWords().PendingHall {
			return
		}
	}
	t.Fatal("an unrecorded result left no note on the hall page")
}
