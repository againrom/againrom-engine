package game

import (
	"sort"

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
	ctx.Objectives = mw.missionObjectives()
	ctx.VictoryAvailable = campaign && mw.mission != nil &&
		mw.mission.delayedVictory && !mw.mission.victoryTaken
	owners := make(map[uint32]struct{})
	for _, entity := range mw.world.Entities() {
		if entity.Owner != 0 && entity.Owner != sim.SelfSlot {
			owners[entity.Owner] = struct{}{}
		}
	}
	slots := make([]uint32, 0, len(owners))
	for slot := range owners {
		slots = append(slots, slot)
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	relations := mw.world.Relations()
	for _, slot := range slots {
		r := ui.GameMenuRelation{Slot: slot, Name: mw.cheatDisplayPlayerName(slot)}
		cell := relations.Byte(sim.SelfSlot, slot)
		for c, bit := range diplomacyBits {
			r.Marks[c] = bit != 0 && cell&bit != 0
		}
		r.Marks[ui.DiplomacySilent] = mw.silent[slot]
		ctx.Relations = append(ctx.Relations, r)
	}
	ctx.Diplomacy = mw.keepDiplomacy
	return ctx
}

// diplomacyBits are the relation bits the Diplomacy Settings columns mark in
// the local Player's relation toward a Player: bit 0 hostile (R2-ENGINE-1794,
// AI-DIPLO-004), bit 1 ally (R2-ENGINE-1794), 0x10 vision (R2-ENGINE-2652).
// Silent marks no bit any claim names; the map keeps it (DIV-6299).
var diplomacyBits = [ui.DiplomacyColumnKinds]byte{ui.DiplomacyEnemy: 1, ui.DiplomacyAlliance: 2, ui.DiplomacyVisible: 0x10}

const diplomacyMask = 1 | 2 | 0x10

// keepDiplomacy queues the local Player's changed relations as the window's
// OK left them and keeps each silent mark.
func (mw *mapWorld) keepDiplomacy(relations []ui.GameMenuRelation) {
	now := mw.world.Relations()
	for _, r := range relations {
		var bits byte
		for c, bit := range diplomacyBits {
			if r.Marks[c] {
				bits |= bit
			}
		}
		if now.Byte(sim.SelfSlot, r.Slot)&diplomacyMask != bits {
			mw.pending = append(mw.pending, sim.SetRelation(sim.SelfSlot, r.Slot, diplomacyMask, bits))
		}
		if r.Marks[ui.DiplomacySilent] {
			if mw.silent == nil {
				mw.silent = make(map[uint32]bool)
			}
			mw.silent[r.Slot] = true
		} else {
			delete(mw.silent, r.Slot)
		}
	}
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
