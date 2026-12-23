package sim

// HumanMovement retains a source-backed signed Human+8c speed, after the
// original load-before-modifier fold. It is not the low byte in Mover+a and
// not a terrain-adjusted step rate (TERR-MOVE-056). Native Speed remains the
// unencumbered fallback. Any load, equipment derive or speed-effect producer
// retires this context. A formation order's group term, which already carries
// the members' penalties, replaces it while set (moverSpeed).
type HumanMovement struct {
	Present                     bool
	RawSpeed                    int16
	NativeSpeed, Load, Capacity int32
}

func (e Entity) retainedHumanMovement() bool {
	_, valid := e.RetainedHumanSpeed()
	return valid && e.GroupSpeed == 0
}

// RetainedHumanSpeed is this actor's signed Human statistic while its source
// context remains current. A temporary group override changes movement, not
// this own-stat value. Native actors have no separate retained statistic.
func (e Entity) RetainedHumanSpeed() (int16, bool) {
	h := e.HumanMovement
	return h.RawSpeed, h.Present && h.NativeSpeed == e.Speed && h.Load == e.Load && h.Capacity == e.Capacity
}

// SetHumanMovement is a projection door for a validated source Human. Source
// load is retained until an actual item/weight mutation recomputes it.
func (w *World) SetHumanMovement(id EntityID, raw int16, load int32) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || load < 0 {
		return false
	}
	e := &w.entities[i]
	e.Load = load
	e.HumanMovement = HumanMovement{true, raw, e.Speed, load, e.Capacity}
	return true
}

// floorSlowed reads a speed under a slowing effect: at least minEffectSpeed,
// while the stored sum stays whole (DIV-036).
func (e Entity) floorSlowed(v int32) int32 {
	if e.speedSlowed && v < minEffectSpeed {
		return minEffectSpeed
	}
	return v
}

// OwnSpeed is Speed as it is read: the floor applies under a slowing effect.
func (e Entity) OwnSpeed() int32 { return e.floorSlowed(e.Speed) }

// markSpeedSlowed derives the slowed mark of entity i from its records.
func (w *World) markSpeedSlowed(i int) {
	e := &w.entities[i]
	e.speedSlowed = false
	for _, r := range w.attached {
		if r.Target == e.ID && r.Kind == EffectSpeed && r.Mode&EffectContinuous == 0 && r.Magnitude < 0 &&
			e.ActorLoad.Source.Class == 0 {
			e.speedSlowed = true
			return
		}
	}
}

// settleSpeed re-reads entity i's speed after record r went on, pulsed or came
// off. A continuous record has no reversal, so its floor is stored.
func (w *World) settleSpeed(i int, r ActiveEffect) {
	e := &w.entities[i]
	if r.Kind != EffectSpeed || e.ActorLoad.Source.Class != 0 {
		return
	}
	w.markSpeedSlowed(i)
	if lift := minEffectSpeed - e.Speed; lift > 0 && r.Mode&EffectContinuous != 0 {
		e.Speed += lift
		if e.nativeHumanoid() {
			e.SpeedModifier += lift
		}
	}
	if e.nativeHumanoid() {
		e.deriveNativeHumanSpeed()
	}
}

func (w *World) markAllSpeedSlowed() {
	for i := range w.entities {
		w.markSpeedSlowed(i)
	}
}

// SpeedWord is the actor's speed word as the original stores it: a native
// Human's derived word, a retained Human word, else Speed. A native Human's
// retained word counts only where its derive kept a non-positive sum; a word
// retained from an imported record leaves the derive in charge.
func (e Entity) SpeedWord() int32 {
	if e.nativeHumanoid() {
		if raw, ok := e.RetainedHumanSpeed(); ok && raw <= 0 {
			return e.floorSlowed(int32(raw))
		}
		word, _ := humanSpeedWord(e.Speed, e.SpeedModifier, e.Load, e.Capacity)
		return e.floorSlowed(word)
	}
	if raw, ok := e.RetainedHumanSpeed(); ok {
		return e.floorSlowed(int32(raw))
	}
	return e.OwnSpeed()
}

// SpeedModifierWord is the modifier speed word a SAVE writes for a native
// Human: each byte the native basis knows, else SpeedModifier's byte.
func (e Entity) SpeedModifierWord() uint16 {
	b := [2]byte{byte(e.SpeedModifier), byte(e.SpeedModifier >> 8)}
	for n := range b {
		if e.NativeBasis.ModifierByteKnown(4 + n) {
			b[n] = e.NativeBasis.Modifier[4+n]
		}
	}
	return uint16(b[0]) | uint16(b[1])<<8
}
