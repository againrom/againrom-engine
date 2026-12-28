package game

import (
	"slices"
	"testing"

	"againrom/pkg/audio"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestGameMenuContextReadsLiveOrderedRelations(t *testing.T) {
	if got := secondGameFiles.relationWord(1, 0); got != 0 {
		t.Errorf("local declaration posted %#x", got)
	}
	if got := secondGameFiles.relationWord(0, 19); got != 8|64|32 {
		t.Errorf("received relations %#x", got)
	}
	for i, want := range []int{70, 148, 142} {
		if got := secondGameFiles.relationLines[i].gained; got != want {
			t.Errorf("notice %d row %d, want %d", i, got, want)
		}
	}
	rel := sim.Relations{}
	rel.Set(sim.SelfSlot, 7, 1)
	rel.Set(sim.SelfSlot, 3, 2)
	w, err := sim.NewRelatedWorld(1, scenarioBounds, sim.ModeCanonical, sim.Terrain{}, []sim.Entity{
		scenarioFighter(1, sim.SelfSlot, 1, 1),
		scenarioFighter(2, 7, 2, 1),
		scenarioFighter(3, 3, 3, 1),
		scenarioFighter(4, 5, 4, 1),
	}, nil, rel)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range []uint32{sim.SelfSlot, 3, 5, 7} {
		w.SeatHuman(slot)
	}
	before := w.Hash()
	mw := &mapWorld{world: w, localSlot: sim.SelfSlot}
	ctx := gameMenuContext(mw, false, "Reach the gate")
	if after := w.Hash(); after != before {
		t.Fatalf("reading the menu context moved hashed state: %#x -> %#x", before, after)
	}
	// AI-1611, AI-1612: every human Player has a row, the local one too.
	k := slices.IndexFunc(ctx.Relations, func(r ui.GameMenuRelation) bool { return r.Slot == sim.SelfSlot })
	if k < 0 {
		t.Fatalf("rows %+v name no local Player", ctx.Relations)
	}
	rows := slices.Delete(slices.Clone(ctx.Relations), k, k+1)
	want := []ui.GameMenuRelation{{Slot: 3, Name: "3", Marks: [ui.DiplomacyColumnKinds]bool{ui.DiplomacyAlliance: true}},
		{Slot: 5, Name: "5"}, {Slot: 7, Name: "7", Marks: [ui.DiplomacyColumnKinds]bool{ui.DiplomacyEnemy: true}}}
	if ctx.Campaign || ctx.Objective != "Reach the gate" || !slices.Equal(rows, want) || ctx.Diplomacy == nil {
		t.Fatalf("context = %+v", ctx)
	}
	// OK's relations: 3 enemy, 5 silent, 7 cleared; the own row's mark is lost.
	kept := slices.Clone(ctx.Relations)
	for i := range kept {
		kept[i].Marks = [ui.DiplomacyColumnKinds]bool{ui.DiplomacyEnemy: kept[i].Slot == 3 || kept[i].Slot == sim.SelfSlot, ui.DiplomacySilent: kept[i].Slot == 5}
	}
	ctx.Diplomacy(kept)
	sim.Step(w, mw.pending)
	r := w.Relations()
	if r.Byte(sim.SelfSlot, 3) != 1 || r.Byte(sim.SelfSlot, 5) != 4 || r.Byte(sim.SelfSlot, 7) != 0 || r.Byte(3, sim.SelfSlot) != 0 {
		t.Fatalf("relations after OK: 3 %#x, 5 %#x, 7 %#x", r.Byte(sim.SelfSlot, 3), r.Byte(sim.SelfSlot, 5), r.Byte(sim.SelfSlot, 7))
	}
	kept[k].Marks = ctx.Relations[k].Marks
	if again := gameMenuContext(mw, false, ""); !slices.Equal(again.Relations, kept) {
		t.Fatalf("relations read again %+v, want %+v", again.Relations, kept)
	}
	// R2-ENGINE-4440, R2-ENGINE-4441: in the second game Silent is bit 0x04
	// in M[SelfSlot][slot] (mask 0x17).
	s2, err := sim.NewROM2Script(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Bit 8, sight of Player 5's ground, has no column: OK clears it.
	var sighted sim.Relations
	sighted.Set(sim.SelfSlot, 5, 8)
	w2, err := sim.NewRelatedWorld(1, scenarioBounds, sim.ModeCanonical, sim.Terrain{}, []sim.Entity{
		scenarioFighter(1, sim.SelfSlot, 1, 1),
		scenarioFighter(2, 5, 4, 1),
		scenarioFighter(3, 7, 5, 1),
	}, s2, sighted)
	if err != nil {
		t.Fatal(err)
	}
	w2.SeatHuman(sim.SelfSlot)
	w2.SeatHuman(5)
	mw2 := &mapWorld{world: w2, localSlot: sim.SelfSlot}
	ctx2 := gameMenuContext(mw2, false, "")
	// R2-ENGINE-4440: no compare with the local Player, so its row is listed;
	// the map Player owning unit 3 is no human Player and is not a row.
	if len(ctx2.Relations) != 2 || ctx2.Relations[0].Slot != sim.SelfSlot || ctx2.Relations[1].Slot != 5 {
		t.Fatalf("second game rows %+v, want the local Player and slot 5", ctx2.Relations)
	}
	ctx2.Relations[1].Marks[ui.DiplomacySilent] = true
	ctx2.Relations[1].Marks[ui.DiplomacyVisible] = true
	ctx2.Diplomacy(ctx2.Relations)
	sim.Step(w2, mw2.pending)
	if got := w2.Relations().Byte(sim.SelfSlot, 5); got != 0x14 {
		t.Fatalf("second game relation after Silent+Visible = %#x, want 0x14", got)
	}
	if again2 := gameMenuContext(mw2, false, ""); !again2.Relations[1].Marks[ui.DiplomacySilent] || !again2.Relations[1].Marks[ui.DiplomacyVisible] {
		t.Fatalf("second game relations read back %+v", again2.Relations)
	}
	// R2-ENGINE-4488: the Russian server takes the change in cooperative and
	// arena sessions alone; the window's OK and a peer's command both ask.
	for mode, taken := range map[sim.GameType]bool{sim.GameCooperative: true, sim.GameDeathmatch: false, sim.GameTeamplay: false, sim.GameArena: true} {
		w2.SetBuildRules(sim.BuildRules{SessionMap: true, GameType: mode, SessionFixedDiplomacy: true})
		before := w2.Relations().Byte(sim.SelfSlot, 5)
		mw2.pending = nil
		change := gameMenuContext(mw2, false, "")
		change.Relations[1].Marks[ui.DiplomacyEnemy] = !change.Relations[1].Marks[ui.DiplomacyEnemy]
		if change.Diplomacy(change.Relations) != taken || (len(mw2.pending) != 0) != taken {
			t.Fatalf("game type %d: the window's change taken %v, want %v", mode, !taken, taken)
		}
		sim.Step(w2, []sim.Command{sim.SetRelation(sim.SelfSlot, 5, 1, ^before&1)})
		if got := w2.Relations().Byte(sim.SelfSlot, 5) != before; got != taken {
			t.Fatalf("game type %d: relation changed %v, want %v", mode, got, taken)
		}
	}
}

type menuSettingsPlayer struct {
	settings []audio.Settings
}

func (*menuSettingsPlayer) Play(audio.Sample, audio.Placement) {}
func (*menuSettingsPlayer) RequestSample(audio.Sample, audio.Request) audio.Voice {
	return nil
}
func (*menuSettingsPlayer) RequestLoop(ui.AmbientLoop, audio.Sample, audio.Request) audio.Voice {
	return nil
}
func (*menuSettingsPlayer) Start(audio.Track)                                       {}
func (*menuSettingsPlayer) Stop()                                                   {}
func (*menuSettingsPlayer) Ended() bool                                             { return false }
func (*menuSettingsPlayer) StartLoop(ui.AmbientLoop, audio.Sample, audio.Placement) {}
func (*menuSettingsPlayer) MoveLoop(ui.AmbientLoop, audio.Placement)                {}
func (*menuSettingsPlayer) StopLoop(ui.AmbientLoop)                                 {}
func (p *menuSettingsPlayer) SetSettings(s audio.Settings) {
	p.settings = append(p.settings, s)
}

func TestSoundOptionsChangeSessionStateAndAllOpenedDevices(t *testing.T) {
	sound, music, ambient := &menuSettingsPlayer{}, &menuSettingsPlayer{}, &menuSettingsPlayer{}
	f := &FrontEnd{RuntimeServices: RuntimeServices{Sound: SoundOptions{Enabled: true, Volume: 75}, SoundChannels: audio.FullChannelVolumes(), SoundPlayer: sound, MusicPlayer: music, AmbientPlayer: ambient}}
	enabled, volume, available := f.gameMenuSound()
	if !enabled || volume != 75 || !available {
		t.Fatalf("gameMenuSound = (%v,%d,%v)", enabled, volume, available)
	}
	f.setGameMenuSound(false, 125)
	if f.Sound != (SoundOptions{Enabled: false, Volume: audio.MasterUnit}) {
		t.Fatalf("front-end sound = %+v", f.Sound)
	}
	want := audio.Settings{Master: audio.MasterUnit, Muted: true}
	if len(sound.settings) != 1 || sound.settings[0] != want {
		t.Fatalf("sound device settings = %v, want [%+v]", sound.settings, want)
	}
	if len(music.settings) != 1 || music.settings[0] != want {
		t.Fatalf("music device settings = %v, want [%+v]", music.settings, want)
	}
	if len(ambient.settings) != 1 || ambient.settings[0] != want {
		t.Fatalf("ambient device settings = %v, want [%+v]", ambient.settings, want)
	}
}
