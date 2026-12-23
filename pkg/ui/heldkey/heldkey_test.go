package heldkey

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestHeldEndsAtRelease pins the hold a modifier variant had before
// Ebitengine kept it pressed through its release tick.
func TestHeldEndsAtRelease(t *testing.T) {
	cases := []struct {
		pressed, justPressed, justReleased, want bool
	}{
		{false, false, false, false},
		{true, false, false, true},
		{true, true, false, true},
		{true, false, true, false},
		{true, true, true, true},
	}
	for _, c := range cases {
		if got := held(c.pressed, c.justPressed, c.justReleased); got != c.want {
			t.Errorf("held(%v, %v, %v) = %v, want %v", c.pressed, c.justPressed, c.justReleased, got, c.want)
		}
	}
	// The last pressed key repeats after the delay, at the interval, until it
	// is released; another key's press takes the repeat over.
	r := Repeat{Read: func() (time.Duration, time.Duration) { return 100 * time.Millisecond, 20 * time.Millisecond }}
	down := map[ebiten.Key]bool{}
	count := map[ebiten.Key]int{}
	for ms := 0; ms <= 400; ms += 10 {
		var pressed []ebiten.Key
		switch ms {
		case 0:
			pressed, down[ebiten.KeyA] = []ebiten.Key{ebiten.KeyA}, true
		case 200:
			pressed, down[ebiten.KeyB] = []ebiten.Key{ebiten.KeyB}, true
		case 340:
			down[ebiten.KeyB] = false
		}
		if k, ok := r.advance(pressed, func(k ebiten.Key) bool { return down[k] }, time.UnixMilli(int64(ms))); ok {
			count[k]++
		}
	}
	if count[ebiten.KeyA] != 5 || count[ebiten.KeyB] != 2 {
		t.Errorf("repeats A %d, B %d; want 5, 2", count[ebiten.KeyA], count[ebiten.KeyB])
	}
}

func TestModifierKeys(t *testing.T) {
	for _, k := range []ebiten.Key{ebiten.KeyAlt, ebiten.KeyControl, ebiten.KeyMeta, ebiten.KeyShift} {
		left, right, ok := variants(k)
		if !ok || !isModifier(left) || !isModifier(right) || isModifier(k) {
			t.Errorf("key %v: variants %v %v %v", k, left, right, ok)
		}
	}
	for _, k := range []ebiten.Key{ebiten.KeyA, ebiten.KeyEnter, ebiten.KeyCapsLock, ebiten.KeySpace} {
		if isModifier(k) || isCombined(k) {
			t.Errorf("key %v classed as a modifier", k)
		}
	}
}
