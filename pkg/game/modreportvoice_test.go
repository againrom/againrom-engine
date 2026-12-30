package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// voicedReportFile is the report dialogue of reportTalkFile with a voice on
// each page.
const voicedReportFile = "[[node]]\nid = 1\nspeaker = 7\nvoice = \"sfx/voice/debrief1.wav\"\nen = \"The raiders are gone.\"\nru = \"Разбойников больше нет.\"\nnext = 2\n\n" +
	"[[node]]\nid = 2\nvoice = \"sfx/voice/debrief2.wav\"\nen = \"Take this purse.\"\nru = \"Возьмите кошель.\"\n"

// voicedRow is reportRow with the voiced report dialogue.
func voicedRow(n int) mod.Mission {
	m := reportRow(n, "debrief")
	m.DialogueFiles = map[string][]byte{"debrief": []byte(voicedReportFile)}
	return m
}

// voiceSounds is a sound archive holding the two voices: the first plays PCM
// 1000, the second 2000.
func voiceSounds(t *testing.T) *SoundBank {
	t.Helper()
	src := townTextFS(t, []synth.File{{Path: "text/none.txt", Data: []byte("x")}})
	for i, name := range []string{"sfx/voice/debrief1.wav", "sfx/voice/debrief2.wav"} {
		b := speechWAV(int16(1000 * (i + 1)))
		src.Overlay(name, func() ([]byte, error) { return b, nil })
	}
	return &SoundBank{src: src}
}

// heardVoices are the first PCM values of the lines the recorder played.
func heardVoices(r *tavernInteriorRecorder) []int16 {
	var out []int16
	for _, s := range r.samples {
		if len(s.PCM) > 0 {
			out = append(out, s.PCM[0])
		}
	}
	return out
}

// listenReport plays the open report page by page: the first page starts its
// voice, the next page stops it and starts its own, the end stops that.
func listenReport(t *testing.T, s *townScreen, speech *tavernInteriorRecorder, open func() bool) {
	t.Helper()
	s.TownDialogueActive(true)
	if got := heardVoices(speech); !slices.Equal(got, []int16{1000}) {
		t.Fatalf("the first page played %v", got)
	}
	s.AdvanceTownDialogue()
	s.TownDialogueActive(true)
	if got := heardVoices(speech); !slices.Equal(got, []int16{1000, 2000}) || speech.voices[0].stops != 1 {
		t.Fatalf("the next page played %v, the first voice stopped %d times", got, speech.voices[0].stops)
	}
	for n := 0; n < 8 && open(); n++ {
		s.AdvanceTownDialogue()
	}
	s.TownDialogueActive(true)
	if open() || speech.voices[1].stops != 1 || len(speech.samples) != 2 {
		t.Fatalf("the end of the report left the talk open %v, the last voice stopped %d times, %d lines", open(), speech.voices[1].stops, len(speech.samples))
	}
}

// The first game: the report's first page speaks its voice out of the mod's
// sound, the next page stops it and speaks its own, the end stops that.
func TestModReportPagesSpeakTheirVoicesInTheFirstGameTavern(t *testing.T) {
	f, _ := roomExitFront(t, 30)
	f.Table = &mapload.Table{Mods: mapload.ModContext{Missions: mod.MissionData{Missions: []mod.Mission{voicedRow(30)}}}}
	f.SoundBank = voiceSounds(t)
	speech := &tavernInteriorRecorder{}
	f.SoundPlayer, f.speech.player = &tavernInteriorRecorder{}, speech
	f.FinishMissionWithRoster(30, nil, nil, nil, nil)
	s := f.TownScreen().(*townScreen)
	s.Choose(0)
	if s.room != roomTalk {
		t.Fatalf("the tavern visit opened room %v", s.room)
	}
	listenReport(t, s, speech, func() bool { return s.room == roomTalk })
}

// The second game: the same report speaks its voices in the inn.
func TestModReportPagesSpeakTheirVoicesInTheSecondGameInn(t *testing.T) {
	f, app, screen := secondReportFront(t, "debrief")
	f.Table.Mods.Missions = mod.MissionData{Missions: []mod.Mission{voicedRow(10)}}
	f.SoundBank = voiceSounds(t)
	speech := &tavernInteriorRecorder{}
	f.SoundPlayer, f.speech.player = &tavernInteriorRecorder{}, speech
	f.FinishMissionWithRoster(10, nil, nil, nil, nil)
	app.SetTown(screen)
	screen.Choose(0)
	if _, open := screen.dialogueBody(); !open {
		t.Fatal("the inn visit opened no report")
	}
	listenReport(t, screen, speech, func() bool { _, open := screen.dialogueBody(); return open })
}

// A report without voices speaks nothing and keeps the talk as before.
func TestModReportWithoutVoicesSpeaksNothing(t *testing.T) {
	f, _ := roomExitFront(t, 30)
	f.Table = &mapload.Table{Mods: mapload.ModContext{Missions: mod.MissionData{Missions: []mod.Mission{reportRow(30, "debrief")}}}}
	f.SoundBank = voiceSounds(t)
	speech := &tavernInteriorRecorder{}
	f.SoundPlayer, f.speech.player = &tavernInteriorRecorder{}, speech
	f.FinishMissionWithRoster(30, nil, nil, nil, nil)
	s := f.TownScreen().(*townScreen)
	s.Choose(0)
	s.TownDialogueActive(true)
	if !reportOpened(s) || s.dialogue.voices != nil || len(speech.samples) != 0 {
		t.Fatalf("a report without voices played %d lines (voices %q)", len(speech.samples), s.dialogue.voices)
	}
}

// giverBook is the screen's town book whose talk rows for mission n are rows,
// each handing n out.
func giverBook(s *townScreen, table town.OfferTable, n int, rows ...town.OfferRow) *townBook {
	book := s.townBook()
	cat := *book.catalog
	cat.Offers = slices.DeleteFunc(slices.Clone(book.baseOffers(s.sess.Town.camp)), func(r town.OfferRow) bool { return r.Topic == n })
	for _, r := range rows {
		r.Kind, r.Topic = town.OfferMission, n
		cat.Offers = append(cat.Offers, r)
	}
	if cat.OfferTable == "" {
		cat.OfferTable = table
	}
	return &townBook{catalog: &cat, descriptions: book.descriptions}
}

// The first game: of two talk rows handing the report's mission out, the
// one the tavern admits at the current stage gives the talk cell's figure
// beside the report and the face of a page that names no speaker; the row
// of a stage the campaign is not at gives neither, and without an admitted
// row neither shows.
func TestModReportShowsItsGiverInTheFirstGameTavern(t *testing.T) {
	const giver, other = 5, 6
	for _, given := range []bool{true, false} {
		f, s := roomExitFront(t, 30)
		f.Table = &mapload.Table{Mods: mapload.ModContext{Missions: mod.MissionData{Missions: []mod.Mission{reportRow(30, "debrief")}}}}
		f.Carried = []mapload.PartyMember{{ID: "g", Name: "Giver", CompanionNPC: giver}, {ID: "o", Name: "Other", CompanionNPC: other}}
		f.NPCFaces = map[int32]data.NPCFace{giver: {}, other: {}}
		rows := []town.OfferRow{{NPC: other, Stages: []int{9999}}}
		if given {
			rows = append(rows, town.OfferRow{NPC: giver})
		}
		f.Town.camp.Towns = giverBook(s, town.TavernTable, 30, rows...)
		f.FinishMissionWithRoster(30, nil, nil, nil, nil)
		s = f.TownScreen().(*townScreen)
		s.Choose(0)
		v := s.TownSurface()
		drawn := s.tavernDetailType == -giver && v.Candidate.HasSubject
		s.AdvanceTownDialogue()
		if drawn != given || given && (s.dialogue.giver != giver || s.dialogue.speaker != giver || !s.dialogue.portrait) ||
			!given && (s.dialogue.giver != 0 || s.dialogue.speaker == giver || s.dialogue.speaker == other) {
			t.Fatalf("giver row %v: figure drawn %v, giver %d, second page speaker %d portrait %v", given, drawn, s.dialogue.giver, s.dialogue.speaker, s.dialogue.portrait)
		}
	}
}

// The inn at town 2, stage 30 keeps a giver even when the talk closes the row.
func TestModReportShowsItsGiverInTheSecondGameInn(t *testing.T) {
	const giver = 4321
	for _, tc := range []struct {
		name string
		rows []town.OfferRow
		talk bool
		want int
	}{
		{name: "other win", rows: []town.OfferRow{
			{NPC: giver + 3, Town: 2, Stages: []int{30}, When: []town.OfferCondition{{Won: 20}}},
			{NPC: giver, Town: 2, From: 30},
		}, want: giver},
		{name: "talk closes row", rows: []town.OfferRow{
			{NPC: 517, Speaker: giver, Town: 2, Zero: []int{769}},
		}, talk: true, want: giver},
		{name: "closed bank gates", rows: []town.OfferRow{
			{NPC: giver, Town: 2, Nonzero: []int{769}, One: []int{769}, Any: []int{769}},
		}, want: giver},
		{name: "outside this inn", rows: []town.OfferRow{
			{NPC: giver + 1, Town: 1, Stages: []int{30}},
			{NPC: giver + 2, Town: 2, Stages: []int{40}},
			{NPC: giver + 3, Town: 2, When: []town.OfferCondition{{Chapter: 40}}},
			{NPC: giver + 4, Town: 2, Place: town.PlaceShop},
		}},
		{name: "no row"},
	} {
		f, app, screen := secondReportFront(t, "debrief")
		book := giverBook(screen, town.InnTable, 10, tc.rows...)
		f.Campaign = resolved(Campaign{Towns: book}, f.Campaign.Err())
		if tc.talk {
			c := f.Town.second
			for _, o := range innOffers(book.offerRows(), c.offerState()) {
				if o.kind == town.OfferMission && o.topic == 10 {
					c.talkTo(o)
				}
			}
			if c.bank[769] != 1 {
				t.Fatal("the talk did not close the mission offer")
			}
		}
		f.FinishMissionWithRoster(10, nil, nil, nil, nil)
		app.SetTown(screen)
		screen.Choose(0)
		screen.AdvanceTownDialogue()
		body, open := screen.dialogueBody()
		if !open || !strings.Contains(body, "Take this purse.") || screen.dialogue.giver != tc.want ||
			screen.dialogue.portrait != (tc.want != 0) || tc.want != 0 && screen.dialogue.speaker != tc.want {
			t.Fatalf("%s: page %q open %v, giver %d want %d, speaker %d portrait %v", tc.name, body, open, screen.dialogue.giver, tc.want, screen.dialogue.speaker, screen.dialogue.portrait)
		}
	}
}

// The checker refuses a page whose voice names a sound the mod does not
// carry, and one the sound loader refuses, naming the dialogue file, the
// page's line and its node; a voice the mod carries passes. Both games.
func TestModCheckRefusesAVoiceTheModDoesNotCarry(t *testing.T) {
	for _, game := range []base.Game{base.GameROM1, base.GameROM2} {
		archives := &Archives{Base: base.Match{Profile: base.Profile{Game: game}}, Containers: townTextFS(t, []synth.File{{Path: "text/none.txt", Data: []byte("x")}})}
		sounds := townTextFS(t, []synth.File{{Path: "text/none.txt", Data: []byte("x")}})
		files := []mod.InstallFile{
			{Mod: "probe", File: "files/common/sfx/voice/debrief1.wav", Lang: mod.CommonFiles, Address: "sfx/voice/debrief1.wav", Kind: mod.FileSound, Bytes: speechWAV(1000)},
			{Mod: "probe", File: "files/common/sfx/voice/debrief2.wav", Lang: mod.CommonFiles, Address: "sfx/voice/debrief2.wav", Kind: mod.FileSound, Bytes: []byte("not a sound")},
			{Mod: "other", File: "files/common/sfx/voice/debrief3.wav", Lang: mod.CommonFiles, Address: "sfx/voice/debrief3.wav", Kind: mod.FileSound, Bytes: speechWAV(3000)},
		}
		layer := newModFileLayer(archives, mod.Precedence{}, sounds)
		if err := layer.serveInstallFiles(archives, files); err != nil {
			t.Fatalf("%v: the voice folder's new sounds were refused: %v", game, err)
		}
		voice := func(name string) mod.Mission {
			m := reportRow(30, "debrief")
			m.DialogueFiles = map[string][]byte{"debrief": []byte("[[node]]\nid = 1\nen = \"a\"\nnext = 2\n\n[[node]]\nid = 2\nvoice = \"" + name + "\"\nen = \"b\"\n")}
			return m
		}
		if err := layer.checkDialogueVoices(voice("sfx/voice/debrief1.wav")); err != nil {
			t.Fatalf("%v: a carried voice was refused: %v", game, err)
		}
		for _, name := range []string{"sfx/voice/missing.wav", "sfx/voice/debrief3.wav", "sfx/voice/debrief2.wav"} {
			err := layer.checkDialogueVoices(voice(name))
			if err == nil || !strings.Contains(err.Error(), "maps/debrief.dialogs/debrief.toml") || !strings.Contains(err.Error(), ".toml:6:") ||
				!strings.Contains(err.Error(), "node 2") || !strings.Contains(err.Error(), name) {
				t.Errorf("%v: voice %s: %v", game, name, err)
			}
		}
	}
}
