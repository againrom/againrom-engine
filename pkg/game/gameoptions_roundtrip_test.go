package game

import (
	"path/filepath"
	"testing"

	"againrom/pkg/ui"
)

func TestEveryOptionRowRoundTripsTheOptionsFile(t *testing.T) {
	s := OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	if err := s.SetTipsMode(false); err != nil {
		t.Fatal(err)
	}
	for _, o := range ui.GameOptions() {
		for v := 0; v < o.Choices(); v++ {
			if err := s.setGameOption(o, v); err != nil {
				t.Fatalf("set option %d to %d: %v", o, v, err)
			}
			if got, err := s.gameOptionValue(o); err != nil || got != v {
				t.Fatalf("option %d reads %d, %v after set %d", o, got, err, v)
			}
		}
		if err := s.setGameOption(o, o.Choices()); err == nil {
			t.Errorf("option %d accepted %d", o, o.Choices())
		}
	}
	if on, err := s.TipsMode(); err != nil || on {
		t.Errorf("TipsMode = %v, %v after the rows were written, want false", on, err)
	}
	if err := s.SetTooltipDelay(300); err != nil {
		t.Fatal(err)
	}
	if ms, _ := s.TooltipDelay(); ms != 300 {
		t.Errorf("TooltipDelay = %d, want 300", ms)
	}
}
