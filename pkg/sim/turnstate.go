package sim

import "againrom/pkg/rules"

// TurnState separates the mover flag and counter from the client message run.
// Client fields never choose a simulation step or an action gate.
type TurnState struct {
	Present, Active, DrawComplete             bool
	Counter, Drawn, DrawTarget, DrawRemaining uint8
}

// deriveNativeHumanSpeed is a native Human's derive at a speed producer
// (SAV-1116, MOVE-RATE-053, MOVE-106). A negative word clears the modifier
// and keeps the word, retained as an original Human's is, as is a zero word;
// the turn rate takes its low byte. A retained word still current is the
// load quotient unchanged, which runs no derive.
func (e *Entity) deriveNativeHumanSpeed() {
	if !e.Humanoid || e.ActorLoad.Source.Class != 0 {
		return
	}
	raw, retained := e.RetainedHumanSpeed()
	word := int32(raw)
	if !retained {
		var kept int32
		word, kept = humanSpeedWord(e.Speed, e.SpeedModifier, e.Load, e.Capacity)
		// A slowing effect keeps the modifier whatever the sum, so its end
		// restores it; only items alone clear a negative one.
		slowedOut := e.speedSlowed && word < minEffectSpeed
		if kept != e.SpeedModifier && !slowedOut {
			e.Speed, e.SpeedModifier = e.Speed-e.SpeedModifier, 0
			e.clearSpeedModifierBasis()
		}
		if word <= 0 && e.Speed > 0 && !slowedOut {
			e.HumanMovement = HumanMovement{true, int16(word), e.Speed, e.Load, e.Capacity}
		}
	}
	e.setHumanTurnRate(e.floorSlowed(word))
}

// setHumanTurnRate is the one store of a Human's mover turn rate from its speed
// word: the low byte, and a turn in flight ends when that byte is zero.
func (e *Entity) setHumanTurnRate(word int32) {
	e.RotationSpeed = rules.HumanTurnRate(word)
	if e.RotationSpeed == 0 && e.Turning() {
		e.Facing = e.DesiredFacing
		e.TurnState.Active = false
		e.clearTurn()
	}
}

// clearSpeedModifierBasis zeroes the modifier speed word wherever the native
// basis knows it, as the derive's clear zeroes the stored modifier (SAV-1116).
func (e *Entity) clearSpeedModifierBasis() {
	for n := 4; n < 6; n++ {
		if e.NativeBasis.ModifierByteKnown(n) {
			e.NativeBasis.Modifier[n] = 0
		}
	}
}

func (e Entity) DrawingTurn() bool {
	if e.TurnState.Present {
		return e.TurnState.DrawRemaining > 0 || e.TurnState.DrawComplete
	}
	return e.Turning()
}

func (e *Entity) replaceDrawnTurn() {
	e.TurnState.DrawRemaining, e.TurnState.DrawComplete = 0, false
	if !e.TurnState.Active && !e.Turning() {
		e.TurnState = TurnState{}
	}
}

// MOVE-105
func turnStep(current, desired, rate uint8, active bool) (uint8, uint8) {
	arc := facingArc(current, desired)
	if arc == 0 && active {
		return desired, 0
	}
	if rate == 0 || !active && arc <= 32 {
		return desired, 1
	}
	step := uint8(min(arc, int32(rate)))
	if uint8(desired-current) <= 128 {
		current += step
	} else {
		current -= step
	}
	return current, uint8((arc + int32(rate) - 1) / int32(rate))
}

// ANIM-136
func (e *Entity) advanceDrawnTurn() {
	s := &e.TurnState
	s.DrawComplete = false
	if s.DrawRemaining == 0 {
		return
	}
	d := int(s.DrawTarget)*16 - int(s.Drawn)
	if d <= -128 {
		d += 256
	} else if d > 128 {
		d -= 256
	}
	s.Drawn = uint8(int(s.Drawn) + d/int(s.DrawRemaining))
	s.DrawRemaining--
	s.DrawComplete = s.DrawRemaining == 0
}
