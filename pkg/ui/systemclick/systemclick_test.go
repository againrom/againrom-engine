package systemclick

import (
	"testing"
	"time"
)

// Read gives a usable setting on every platform: a positive time and
// rectangle, the system's where it states one and Fallback's otherwise.
func TestReadGivesAUsableSetting(t *testing.T) {
	s := Read()
	if s.Time <= 0 || s.Width <= 0 || s.Height <= 0 {
		t.Fatalf("Read() = %+v", s)
	}
	t.Logf("double-click setting: %v, %d by %d pixels", s.Time, s.Width, s.Height)
	if delay, interval := KeyRepeat(); delay < 250*time.Millisecond || delay > time.Second || interval < 33*time.Millisecond || interval > 400*time.Millisecond {
		t.Fatalf("KeyRepeat() = %v, %v", delay, interval)
	}
}
