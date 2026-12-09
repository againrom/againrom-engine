package game

import (
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

const noSpeakerFile = `[[node]]
id = 1
en = "Nobody speaks here."
next = 2

[[node]]
id = 2
speaker = 51
en = "The elder speaks."
`

// In a file whose first node has no speaker and whose second node speaks, the
// page of the first node has no portrait pane and the second's has one.
func TestDialogueNodeWithNoSpeakerHasNoPortrait(t *testing.T) {
	file, err := mod.ParseDialogue("two", []byte(noSpeakerFile))
	if err != nil {
		t.Fatal(err)
	}
	mw := &mapWorld{mission: &missionNotices{portrait: true}}
	mw.mission.dialogue = &interactiveDialogue{file: file, node: 1, done: map[[2]int]bool{}}
	first := mw.nodePage()
	mw.mission.dialogue.node = 2
	second := mw.nodePage()
	if first.Portrait || first.Speaks {
		t.Fatalf("the node with no speaker has portrait=%v speaks=%v", first.Portrait, first.Speaks)
	}
	if !second.Portrait || !second.Speaks {
		t.Fatalf("the node with a speaker has portrait=%v speaks=%v", second.Portrait, second.Speaks)
	}
}

// The editor's box for each node of the same file agrees with the game: a body
// that fits the wide box and not the narrow one is accepted on the node with no
// speaker and refused on the node that speaks.
func TestDialoguePreviewFollowsTheNodeSpeaker(t *testing.T) {
	s := fitDialogueHost(t)
	n := 1
	for ; n < 400; n++ {
		body := strings.Repeat("word ", n)
		wide, limit := ui.MessageBoxFit(s.inspector.font, body, ui.MessageBox{})
		narrow, _ := ui.MessageBoxFit(s.inspector.font, body, ui.MessageBox{Portrait: true})
		if wide <= limit && narrow > limit {
			break
		}
	}
	body := bothLanguages(strings.Repeat("word ", n))
	d := ui.DialogueData{Nodes: []ui.DialogueNodeData{
		{ID: 1, Name: "plain", Text: body},
		{ID: 2, Name: "spoken", Text: bothLanguages("Short."), Speaks: true, Speaker: 51},
	}}
	if err := s.dialogueFit(s.dialogueHeld(), "two", d); err != nil {
		t.Fatalf("the long text on the node with no speaker was refused: %v", err)
	}
	d.Nodes[0].Text, d.Nodes[1].Text = bothLanguages("Short."), body
	err := s.dialogueFit(s.dialogueHeld(), "two", d)
	if err == nil || !strings.Contains(err.Error(), "spoken") {
		t.Fatalf("the long text on the node that speaks was not refused naming it: %v", err)
	}
}

// An original-format message file keeps the file-wide rule: one named part
// gives every part the portrait pane.
func TestMessageFileWithOneNamedPartKeepsThePortraitForAllParts(t *testing.T) {
	payload := []byte("<part=1>One\n<npc=21,part=2>Two")
	m := &missionNotices{payload: payload, portrait: EventHasSpeaker(payload)}
	for part := 1; part <= 2; part++ {
		if d := m.dialogueOf(dialogueRead{text: "x", ok: true}, part); !d.Portrait {
			t.Fatalf("part %d has no portrait pane", part)
		}
	}
}
