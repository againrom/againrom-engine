package ui

import (
	"image"
	"time"

	"againrom/pkg/random"
)

// sparkleRun is the current run: its frame, 0 while hidden, the time of the last
// step, the pause behind it and its place.
type sparkleRun struct {
	placed       bool
	frame        int
	stamp, pause time.Duration
	at           image.Point
}

func (c *Chargen) advancePresentation(now time.Time, active bool) {
	clamp := time.Duration(0)
	if l := c.layout(); l != nil && l.PreCreate.Sparkle != nil {
		clamp = ms(l.PreCreate.Sparkle.ClampMS)
	}
	if active && !c.sparkAt.IsZero() && now.After(c.sparkAt) {
		c.sparkElapsed += min(now.Sub(c.sparkAt), clamp)
	}
	if active {
		c.sparkAt = now
	} else {
		c.sparkAt = time.Time{}
	}
	c.advanceLoops(now, active)
}

// sparkleDraw is one draw from the setup's presentation stream, or 0 without
// one.
func (c *Chargen) sparkleDraw() int {
	if c.setup.Draws == nil {
		return 0
	}
	return c.setup.Draws.Raw()
}

// sparkleShare is a draw divided down to 0..n, as the original divides it.
func (c *Chargen) sparkleShare(n int) int {
	return c.sparkleDraw() / max(1, random.RandMax/max(1, n))
}

// placeSparkle begins a run: its rectangle, its place, then the pause behind it.
func (c *Chargen) placeSparkle(s *GeneratorSparkle) {
	run := &c.spark
	// The original's highest draws read past its list.
	id, _ := generatorControlNamed(s.Within[min(c.sparkleShare(len(s.Within)), len(s.Within)-1)])
	r := preControlRect(c, id)
	run.at = r.Min
	if !r.Empty() {
		run.at.X += c.sparkleShare(r.Dx())
		run.at.Y += c.sparkleShare(r.Dy())
	}
	run.pause = ms(s.GapMS)
	if s.GapDrawDivisor > 0 {
		run.pause += ms(c.sparkleDraw() / s.GapDrawDivisor)
	}
	// The clock is not set here, so the next paint steps at once.
	run.placed, run.frame, run.stamp = true, 1, c.sparkElapsed-ms(s.StepMS)-1
}

// paintSparkle draws frame 1 for one paint, then steps at most one frame a
// paint (MENU-365).
func (c *Chargen) paintSparkle(dst *image.RGBA) {
	l, p := c.layout(), c.art()
	if l == nil || p == nil || l.PreCreate.Sparkle == nil || len(p.Sparkles) < 2 {
		return
	}
	s, frames, run := l.PreCreate.Sparkle, p.Sparkles, &c.spark
	switch waited := c.sparkElapsed - run.stamp; {
	case !run.placed || run.frame == 0 && waited > run.pause:
		c.placeSparkle(s)
	case run.frame != 0 && waited > ms(s.StepMS):
		run.frame, run.stamp = (run.frame+1)%len(frames), c.sparkElapsed
	}
	if run.frame == 0 || run.frame >= len(frames) || frames[run.frame] == nil {
		return
	}
	pic := frames[run.frame]
	at := c.spark.at
	if !s.Corner {
		at = at.Sub(pic.Bounds().Size().Div(2))
	}
	drawPicture(dst, pic, at, dst.Bounds(), pictureOver)
}
