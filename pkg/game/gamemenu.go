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
	// A network game ends through Change Map, not the campaign Victory page.
	ctx.CampaignVictory = campaign && mw.lockstep == nil
	ctx.Objectives = mw.missionObjectives()
	ctx.VictoryAvailable = campaign && mw.mission != nil &&
		mw.mission.delayedVictory && !mw.mission.victoryTaken
	colBits, _, silentInMatrix := mw.diplomacyLayout()
	// The second game lists only the session's human Players, the local one
	// included: its builder compares no Player with the local one and skips
	// only a Player whose +0x34 bit 0 is set, which the join message sets and
	// this engine never does (R2-ENGINE-4440, R2-ENGINE-4485).
	var slots []uint32
	if silentInMatrix {
		slots = mw.world.HumanOwners()
	} else {
		owners := make(map[uint32]struct{})
		for _, entity := range mw.world.Entities() {
			if entity.Owner != 0 && entity.Owner != mw.localSlot {
				owners[entity.Owner] = struct{}{}
			}
		}
		slots = make([]uint32, 0, len(owners))
		for slot := range owners {
			slots = append(slots, slot)
		}
		sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	}
	relations := mw.world.Relations()
	for _, slot := range slots {
		r := ui.GameMenuRelation{Slot: slot, Name: mw.cheatDisplayPlayerName(slot)}
		cell := relations.Byte(mw.localSlot, slot)
		for c, bit := range colBits {
			r.Marks[c] = bit != 0 && cell&bit != 0
		}
		if !silentInMatrix {
			r.Marks[ui.DiplomacySilent] = mw.silent[slot]
		}
		ctx.Relations = append(ctx.Relations, r)
	}
	ctx.Diplomacy = mw.keepDiplomacy
	return ctx
}

// diplomacyBits are the relation bits the Diplomacy Settings columns mark in
// the local Player's relation toward a Player: bit 0 hostile (R2-ENGINE-1794,
// AI-DIPLO-004), bit 1 ally (R2-ENGINE-1794), 0x10 vision (R2-ENGINE-2652),
// and in the second game bit 2 (0x04) silent (R2-ENGINE-4440, R2-ENGINE-4441).
// The first game's Diplomacy window marks no bit for silent; the map keeps the
// mark (DIV-6299).
// silentRelation is the relation bit under which a Player's chat lines are not
// shown (TEXT-206).
const silentRelation = 0x04

var (
	diplomacyBits       = [ui.DiplomacyColumnKinds]byte{ui.DiplomacyEnemy: 1, ui.DiplomacyAlliance: 2, ui.DiplomacyVisible: 0x10}
	secondDiplomacyBits = [ui.DiplomacyColumnKinds]byte{ui.DiplomacyEnemy: 1, ui.DiplomacyAlliance: 2, ui.DiplomacyVisible: 0x10, ui.DiplomacySilent: 4}
)

const (
	diplomacyMask       = 1 | 2 | 0x10
	secondDiplomacyMask = 1 | 2 | 4 | 0x10
)

func (mw *mapWorld) diplomacyLayout() ([ui.DiplomacyColumnKinds]byte, byte, bool) {
	if mw != nil && mw.world != nil && mw.world.SilentDiplomacyColumn() {
		return secondDiplomacyBits, secondDiplomacyMask, true
	}
	return diplomacyBits, diplomacyMask, false
}

// keepDiplomacy queues the local Player's changed relations as the window's
// OK left them and keeps each silent mark. It reports false for a session
// that takes no change (R2-ENGINE-4488).
func (mw *mapWorld) keepDiplomacy(relations []ui.GameMenuRelation) bool {
	if !mw.world.TakesDiplomacy() {
		return false
	}
	now := mw.world.Relations()
	colBits, mask, silentInMatrix := mw.diplomacyLayout()
	for _, r := range relations {
		var bits byte
		for c, bit := range colBits {
			if r.Marks[c] {
				bits |= bit
			}
		}
		if now.Byte(mw.localSlot, r.Slot)&mask != bits {
			mw.pending = append(mw.pending, sim.SetRelation(mw.localSlot, r.Slot, mask, bits))
		}
		if silentInMatrix {
			continue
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
