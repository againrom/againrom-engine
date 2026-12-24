package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/ui"
)

func tavernAvailabilityCampaign() Campaign {
	return Campaign{
		Main: []int{30, 40}, Side: []int{31}, Offered: []int{30, 31, 40},
		MercenaryCount: []int{0, 0, 2},
		Chapters: map[int]Chapter{
			30: {Mission: 30, InnNPC: []int{22, 90}, Inn: []int{31, 0}, Mercenaries: []int{3}},
			40: {Mission: 40, InnNPC: []int{90}, Inn: []int{0}, Mercenaries: []int{3}},
			31: {Mission: 31},
		},
	}
}

func tavernAvailabilityFrontEnd(t *testing.T, retained bool) *FrontEnd {
	t.Helper()
	c := tavernAvailabilityCampaign()
	p := campaignProjectionAt(c, 30)
	p.InnNPC, p.InnMission = []uint16{90}, []uint16{0}
	p.Mercenaries, p.PermanentMercenaries = []uint16{3}, []uint16{3}
	p.MercenaryWorking[2], p.MercenaryPristine[2] = 2, 2
	if retained {
		p.Children = []sav.CampaignRecord{{Mission: 31, Announced: true}}
	}
	progress, err := campaignProgressFromSAV(c, p)
	if err != nil {
		t.Fatal(err)
	}
	f := shellFrontEnd()
	f.Campaign, f.Town = resolved(c, nil), newTownFromCampaignProgress(c, progress)
	f.Archives = &Archives{Containers: townTextFS(t, []synth.File{
		{Path: "text/inn/npc/npc22m31.txt", Data: []byte("<part=1,npc=22>\r\nQuest request.")},
		{Path: "text/inn/npc/npc90m30.txt", Data: []byte("<part=1,npc=90>\r\nTown greeting.")},
	})}
	f.Font = resolved(missionFont(), nil)
	f.TownTavernArt = resolved(&ui.TownTavernArt{
		LeftStats:   image.NewRGBA(image.Rect(0, 0, 160, 238)),
		LeftPicture: image.NewRGBA(image.Rect(0, 0, 160, 242)),
	}, nil)
	f.NPCFaces = map[int32]data.NPCFace{22: {
		Kind:   data.NPCNoPicture,
		Tokens: data.NPCTokens(data.NPCTokenNotHuman) | data.NPCTokens(data.NPCTokenHuman),
	}}
	s := f.townUI
	s.clearTavernDetail()
	s.composeShopFaces()
	s.resolver.npcFaces = f.NPCFaces
	s.resolver.playerFigure = image.NewRGBA(image.Rect(0, 0, 160, 240))
	s.tavernSelection = tavernCandidateKey{}
	s.room = roomTavern
	return f
}

func TestTavernTalkPreservesLiveSentinelAndMercenaryControls(t *testing.T) {
	for _, control := range []string{"live_without_record", "zero_sentinel", "mercenary"} {
		t.Run(control, func(t *testing.T) {
			f := tavernAvailabilityFrontEnd(t, false)
			s := f.townUI
			cell, wantPath, wantText := 1, "main/text/inn/npc/npc90m30.txt", "Town greeting."
			switch control {
			case "live_without_record":
				f.Town.progress.innNPC, f.Town.progress.innMission = []int{22, 90}, []int{31, 0}
				// A mission without a live record is won or aged out: its giver
				// leaves, and the greeting beside him stays.
				if roster := f.Town.TavernRoster(); f.Town.progress.record(31) != nil ||
					slices.ContainsFunc(roster, func(o TownOffer) bool { return o.NPC == 22 }) {
					t.Fatalf("roster %+v holds an offer without a live record", roster)
				}
				return
			case "mercenary":
				cell, wantPath, wantText = 0, "main/text/inn/mercenary/npc03.txt", "Mercenary dialogue unavailable: npc03"
				f.Town.gold = 0
			}
			s.TownSurfaceClick(ui.TownSurfaceControl{Kind: ui.TownSurfaceControlCell, Index: cell}, false)
			if !s.TownSurface().Buttons[tavernButtonTalk].Enabled {
				t.Fatal("Talk is disabled for a preserved control")
			}
			s.TownSurfaceClick(ui.TownSurfaceControl{Kind: ui.TownSurfaceControlButton, Index: tavernButtonTalk}, false)
			if path, ok := s.townTextPath(); s.room != roomTalk || !ok || path != wantPath || len(s.innQueue) != 0 {
				t.Fatalf("control room/path/queue = %v/%q/%d, want talk/%q/0", s.room, path, len(s.innQueue), wantPath)
			}
			text := s.dialogue.text
			if control == "mercenary" {
				text = s.talkDiagnostic
			}
			if !strings.Contains(text, wantText) {
				t.Fatalf("control text = %q, want %q", text, wantText)
			}
			if control == "zero_sentinel" {
				s.AdvanceTownDialogue()
				if !s.openOfferDialogue(TownTavern, TownOffer{Index: -2, NPC: 90}, 90) || s.room != roomTalk ||
					!strings.Contains(s.dialogue.text, wantText) || len(s.innQueue) != 0 {
					t.Fatal("a negative index suppressed the zero-mission greeting")
				}
			}
		})
	}
}
