package game

import (
	"fmt"
	"image"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// spellSoundCue is one future one-shot, counted only by paced world ticks.
// Keeping this out of draw and push is the idempotence rule: any number of
// render frames, including paused ones, can observe a cue without consuming or
// repeating it.
type spellSoundCue struct {
	Source string
	Slot   int
	Owner  uint32
	Cell   image.Point
	Ticks  int
}

func validateSpellSounds(a *currentActionData) error {
	if len(a.SpellSounds) > 65536 {
		return fmt.Errorf("too many pending spell sounds")
	}
	for _, c := range a.SpellSounds {
		if c.Slot <= 0 || c.Slot > 1<<18 || c.Ticks <= 0 || c.Ticks > 1<<20 ||
			c.Cell.X < -65535 || c.Cell.X > 65535 || c.Cell.Y < -65535 || c.Cell.Y > 65535 ||
			c.Source != "deferred-spell-effect" && c.Source != "storm-phase" && c.Source != "spell-effect" {
			return fmt.Errorf("invalid pending spell sound")
		}
	}
	return nil
}

// castSpellSoundSlot is the slot a cast of spell voices in set's game: the
// even caster picture over the sound base, 0 outside the voiced rows.
func castSpellSoundSlot(set *data.SpellPresentation, spell uint16) int {
	return set.CastSound(int(spell))
}

// effectSpellSoundSlot is the slot a cell object of spell voices in set's
// game: the odd effect picture over the sound base, 0 outside the voiced
// rows. A row whose object waits (ANIM-149; R2-ENGINE-446) voices
// the same slot after the delay CellSound names.
func effectSpellSoundSlot(set *data.SpellPresentation, spell uint16) int {
	slot, _ := set.CellSound(int(spell))
	return slot
}

func (mw *mapWorld) playSpellSound(slot int, owner uint32, cell image.Point, source ...string) {
	if mw.semanticSound == nil || slot <= 0 {
		return
	}
	family := "spell-effect"
	if len(source) != 0 {
		family = source[0]
	}
	mw.semanticSound(family, slot, owner, cell, cell.Mul(256).Add(image.Pt(128, 128)))
}

// actorSoundFine places an actor's sound on its drawn cell, the cell the
// viewer's hurt and death sounds use, so every sound of one actor comes from
// one place during a step.
func (mw *mapWorld) actorSoundFine(e sim.Entity) image.Point {
	cell := drawnCell(e)
	fine := cell.Mul(256).Add(image.Pt(128, 128))
	if x, y, ok := mw.world.ActorFinePosition(e.ID); ok {
		fine = cell.Mul(256).Add(image.Pt(int(x), int(y)))
	}
	return fine
}

func (mw *mapWorld) playActorSound(source string, slot int, e sim.Entity) {
	if slot <= 0 {
		return
	}
	if mw.semanticSound != nil {
		mw.semanticSound(source, slot, e.Owner, drawnCell(e), mw.actorSoundFine(e))
	}
}

// queueSpellSound waits for exactly ticks subsequent calls to
// advanceSpellSoundCues. A non-positive delay is the current logical event and
// plays immediately. The callback is tested before retaining a cue, so a world
// constructed with audio disabled cannot accumulate old sounds for a device
// attached later.
func (mw *mapWorld) queueSpellSound(slot int, owner uint32, cell image.Point, ticks int, source ...string) {
	if mw.semanticSound == nil || slot <= 0 {
		return
	}
	if ticks <= 0 {
		mw.playSpellSound(slot, owner, cell, source...)
		return
	}
	family := "spell-effect"
	if len(source) != 0 {
		family = source[0]
	}
	mw.spellSoundCues = append(mw.spellSoundCues, spellSoundCue{
		Source: family, Slot: slot, Owner: owner, Cell: cell, Ticks: ticks,
	})
}

func (mw *mapWorld) advanceSpellSoundCues() {
	live := mw.spellSoundCues[:0]
	for _, cue := range mw.spellSoundCues {
		cue.Ticks--
		if cue.Ticks <= 0 {
			mw.playSpellSound(cue.Slot, cue.Owner, cue.Cell, cue.Source)
			continue
		}
		live = append(live, cue)
	}
	mw.spellSoundCues = live
}

// observeScriptCasts voices only temporary-caster records that the simulation
// actually resolved. They have no client unit and therefore no cast-animation
// hook; their carried source cell is the spatial origin of the direct message.
func (mw *mapWorld) observeScriptCasts(events []sim.ScriptCastEvent) {
	for i, ev := range events {
		from := image.Pt(int(ev.FromX), int(ev.FromY))
		to := image.Pt(int(ev.ToX), int(ev.ToY))
		identity := presentationIdentity{rule: seedScript, from: from, to: to, index: i}
		// UNIT-M10CAST-056 / MAGIC-DELIVER-035: direct-client Lightning carries
		// flight parameter 5, not the normal caster's 13 calls; the source-cell
		// Prismatic Spray links each resolved victim (MAGIC-281).
		if !ev.Produced {
			mw.releaseObservedScriptCasts(events[i : i+1])
			ev = events[i]
		}
		if ev.Produced {
			mw.keepScriptCastLook(ev, identity)
		}
		if !ev.Silent {
			mw.playSpellSound(castSpellSoundSlot(mw.spells(), ev.Spell), 0, from, "scripted-cast")
		}
		mw.scheduleBlastSound(ev.Spell, 0, from, to, false)
	}
}

// scheduleBlastSound voices the one transient object emitted by a blast row.
// This build deliberately holds a travelling Fire Ball burst until its drawn
// projectile reaches the target; its effect sound is held by that same number
// so picture and sound cannot arrive on different world ticks.
func (mw *mapWorld) scheduleBlastSound(spell uint16, owner uint32, from, to image.Point, weaponReplacement bool) {
	rule, ok := mw.world.Spell(uint32(spell))
	if !ok || rule.AreaMode() != sim.AreaModeBlast {
		return
	}
	delay := 0
	if !weaponReplacement {
		set := mw.spells()
		picture := int32(data.CastPicture(int(spell)))
		if set.Travels(picture) {
			delay = set.Flight(picture, castDistance(from, to))
		}
	}
	source := "spell-effect"
	if delay > 0 {
		source = "deferred-spell-effect"
	}
	mw.queueSpellSound(effectSpellSoundSlot(mw.spells(), spell), owner, to, delay, source)
}
