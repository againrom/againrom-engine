package town

import (
	"image"
	"slices"
	"time"
)

// SoundCycle starts its endpoint sounds at once on entry and whenever the
// column comes to rest, stops them after a drawn hold and requests a close.
// After a close it opens once and waits a drawn delay, both counted from the
// close. A turning column stops every sound of the cycle (TOWN-552, TOWN-678).
type SoundCycle struct {
	still
	spec            *ActorSpec
	last            time.Time
	delay, hold     time.Duration
	opened, running bool
	// due drops the wait; turning is a column between its endpoints.
	due, turning bool
}

func (c *SoundCycle) reset(s *Scene) {
	c.last, c.delay, c.hold = time.Time{}, 0, 0
	c.opened, c.running, c.due, c.turning = false, false, false, false
}

// rearm makes the next paint at an endpoint start its sounds.
func (c *SoundCycle) rearm(now time.Time) {
	c.last, c.opened, c.running, c.due, c.turning = now, true, false, true, false
}

func (c *SoundCycle) enter(s *Scene, now time.Time) {
	c.rearm(now)
	c.delay, c.hold = s.pickWait(*c.spec.Delay), s.pickWait(*c.spec.HoldPick)
}

func (c *SoundCycle) resume(s *Scene, now time.Time) {
	c.last, c.running = now, false
}

func (c *SoundCycle) phase(s *Scene, phase, name string, now time.Time) {
	if phase != "advance" || !s.ready || !s.active {
		return
	}
	column := s.byName[c.spec.Column].(*Target)
	if column.Ready && column.Frame != column.Goal && !slices.Contains(column.spec.Endpoints, column.Frame) {
		if !c.turning {
			c.turning = true
			c.silence(s)
		}
		return
	}
	if c.turning {
		c.rearm(now)
	}
	endpoint := -1
	for i, frame := range column.spec.Endpoints {
		if column.Ready && column.Frame == frame {
			endpoint = i
			break
		}
	}
	if endpoint < 0 {
		return
	}
	elapsed := now.Sub(c.last)
	if c.running {
		if elapsed <= c.hold {
			return
		}
		for _, state := range c.spec.States {
			for _, slot := range state.EndSounds {
				s.stop(slot)
			}
		}
		s.sound(c.spec.LastSound, "")
		c.last, c.running = now, false
		c.hold = s.pickWait(*c.spec.HoldPick)
		return
	}
	if !c.opened {
		if elapsed > time.Duration(c.spec.DelayMS)*time.Millisecond {
			s.sound(c.spec.FirstSound, "")
			c.opened = true
		}
		return
	}
	if c.due || elapsed > c.delay {
		for _, slot := range c.spec.States[endpoint].StartSounds {
			s.sound(slot, "")
		}
		c.last, c.running, c.opened, c.due = now, true, false, false
		c.delay = s.pickWait(*c.spec.Delay)
	}
}

// silence stops every sound the cycle requests.
func (c *SoundCycle) silence(s *Scene) {
	s.stop(c.spec.FirstSound)
	s.stop(c.spec.LastSound)
	for _, state := range c.spec.States {
		for _, slot := range state.StartSounds {
			s.stop(slot)
		}
	}
}

func (c *SoundCycle) draw(s *Scene, dst *image.RGBA, layer LayerSpec) {}
