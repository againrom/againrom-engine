package game

import (
	"againrom/pkg/audio"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// gameMenuContext projects live session state into the pause menu without
// giving the client a simulation handle. It is called at menu open, so a
// script diplomacy change made after map construction is visible immediately.
func gameMenuContext(mw *mapWorld, campaign bool, objective string) ui.GameMenuContext {
	ctx := ui.GameMenuContext{Campaign: campaign, CampaignVictory: campaign, Objective: objective, Exit: ui.GameMenuExitToMain}
	if mw == nil || mw.world == nil {
		return ctx
	}
	// A network game, and a lone player's multiplayer map, ends through Change
	// Map, not the campaign Victory page.
	ctx.CampaignVictory = campaign && mw.lockstep == nil && !mw.mission.session()
	ctx.Objectives = mw.missionObjectives()
	ctx.VictoryAvailable = campaign && mw.mission != nil &&
		mw.mission.delayedVictory && !mw.mission.victoryTaken
	// The window lists only the session's human Players, the local one
	// included: the builder compares no Player with the local one and skips
	// only a computer Player (AI-1612, R2-ENGINE-4440, R2-ENGINE-4485).
	relations := mw.world.Relations()
	for _, slot := range mw.world.HumanOwners() {
		r := ui.GameMenuRelation{Slot: slot, Name: mw.cheatDisplayPlayerName(slot), Score: mw.scoreText(slot), Removable: mw.removable(slot)}
		cell := relations.Byte(mw.localSlot, slot)
		for c, bit := range diplomacyBits {
			r.Marks[c] = cell&bit != 0
		}
		r.Entry = mw.lockstep.entry(slot)
		ctx.Relations = append(ctx.Relations, r)
	}
	ctx.Teams = mw.teamLines()
	ctx.Diplomacy = mw.keepDiplomacy
	ctx.Disconnect = func(slot, entry uint32) {
		if mw.lockstep.entry(slot) == entry { // else another has his place now
			mw.disconnect(slot)
		}
	}
	return ctx
}

// diplomacyBits are the relation bits the Diplomacy Settings columns mark in
// the local Player's relation toward a Player: bit 0 hostile, bit 1 ally, bit
// 2 silent (AI-1611, R2-ENGINE-1794, R2-ENGINE-4441) and 0x10 vision
// (R2-ENGINE-2652).
var diplomacyBits = [ui.DiplomacyColumnKinds]byte{ui.DiplomacyEnemy: 1, ui.DiplomacyAlliance: 2, ui.DiplomacyVisible: 0x10, ui.DiplomacySilent: 4}

// silentRelation is the relation bit under which a Player's chat lines are not
// shown (TEXT-206).
const silentRelation = 0x04

// keepDiplomacy queues the local Player's changed relations as the window's
// OK left them; his own row's marks are dropped (AI-1612). The marks are the
// whole relation, every other bit is cleared (SESS-DIPLO-024,
// R2-ENGINE-4441). It reports false for a session that takes no change
// (R2-ENGINE-4488).
func (mw *mapWorld) keepDiplomacy(relations []ui.GameMenuRelation) bool {
	if !mw.world.TakesDiplomacy() {
		return false
	}
	now := mw.world.Relations()
	for _, r := range relations {
		if r.Slot == mw.localSlot {
			continue
		}
		var bits byte
		for c, bit := range diplomacyBits {
			if r.Marks[c] {
				bits |= bit
			}
		}
		if now.Byte(mw.localSlot, r.Slot) != bits {
			mw.pending = append(mw.pending, sim.SetRelation(mw.localSlot, r.Slot, 0xff, bits))
		}
	}
	return true
}

type gameMenuAudioSetter interface {
	SetSettings(audio.Settings)
}

func (f *FrontEnd) gameMenuSound() (enabled bool, volume int, available bool) {
	if f == nil || (f.SoundPlayer == nil && f.speech.player == nil && f.MusicPlayer == nil && f.AmbientPlayer == nil && f.CutsceneAudioPlayer == nil) {
		return false, 0, false
	}
	return f.Sound.Enabled, f.Sound.Volume, true
}

func (f *FrontEnd) setGameMenuSound(enabled bool, volume int) error {
	if f == nil {
		return nil
	}
	if volume < 0 {
		volume = 0
	}
	if volume > audio.MasterUnit {
		volume = audio.MasterUnit
	}
	sound := SoundOptions{Enabled: enabled, Volume: volume}
	if f.Options.Path != "" {
		if err := f.Options.SetSoundOptions(sound); err != nil {
			return err
		}
	}
	f.Sound = sound
	f.applySoundSettings()
	return nil
}
