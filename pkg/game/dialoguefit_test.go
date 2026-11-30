package game

import (
	"fmt"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// bothLanguages is a text under the keys of both shipped languages, so the
// test does not depend on which one the editor reads.
func bothLanguages(s string) map[string]string {
	return map[string]string{"en": s, "ru": s}
}

// fitLines is a body that fills exactly n lines of the plain box.
func fitLines(t *testing.T, s *mapInspectionEdits, n int) string {
	t.Helper()
	for words := 1; words < 1000; words++ {
		body := strings.Repeat("word ", words)
		if used, _ := ui.MessageBoxFit(s.inspector.font, body, ui.MessageBox{}); used == n {
			return body
		}
	}
	t.Fatalf("no body of %d lines", n)
	return ""
}

func fitDialogueHost(t *testing.T) *mapInspectionEdits {
	t.Helper()
	_, s := dialogueHost(t)
	s.inspector.font = viewsCardFont()
	return s
}

// A text longer than the box, applied through a dialogue file, is refused with
// the node and the limit in words, and no file is written.
func TestDialogueFileTextLongerThanTheBoxIsRefused(t *testing.T) {
	s := fitDialogueHost(t)
	d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "start", Text: bothLanguages(fitBody)}}}
	used, limit := ui.MessageBoxFit(s.inspector.font, fitBody, ui.MessageBox{})
	if limit <= 0 || used <= limit {
		t.Fatalf("fixture measures %d of %d lines", used, limit)
	}
	_, err := s.WriteDialogue("mill", d)
	if err == nil || !strings.Contains(err.Error(), "start") {
		t.Fatalf("a text over the box was not refused naming the node: %v", err)
	}
	if names := s.DialogueNames(); len(names) != 0 {
		t.Fatalf("the refused dialogue was written: %v", names)
	}
	d.Nodes[0].Text = bothLanguages("Short.")
	if _, err := s.WriteDialogue("mill", d); err != nil {
		t.Fatalf("a text that fits was refused: %v", err)
	}
}

// Reply rows grow the box; a body that fills the plain limit is refused when
// the replies push the box out of the screen.
func TestDialogueReplyRowsCountInTheBoxLimit(t *testing.T) {
	s := fitDialogueHost(t)
	long := strings.Repeat("reply ", 120)
	box := ui.MessageBox{Replies: []string{long, long, long, long}}
	_, plain := ui.MessageBoxFit(s.inspector.font, "", ui.MessageBox{})
	body := fitLines(t, s, plain)
	if used, limit := ui.MessageBoxFit(s.inspector.font, body, box); used != plain || limit >= plain {
		t.Fatalf("with replies the body measures %d of %d, plain limit %d", used, limit, plain)
	}
	reply := func(text string) ui.DialogueReplyData { return ui.DialogueReplyData{Text: bothLanguages(text)} }
	d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "start", Text: bothLanguages(body),
		Replies: []ui.DialogueReplyData{reply(long), reply(long), reply(long), reply(long)}}}}
	if _, err := s.WriteDialogue("mill", d); err == nil {
		t.Fatal("a body the reply rows push out of the box was written")
	}
	d.Nodes[0].Replies = []ui.DialogueReplyData{reply("Yes"), reply("No")}
	if _, err := s.WriteDialogue("mill", d); err != nil {
		t.Fatalf("a body that fits with short replies was refused: %v", err)
	}
}

// Adding a speaker to one part narrows the box of every part: a stored part
// that fit the wide box and not the narrow one is refused, naming it.
func TestAddingASpeakerRemeasuresTheStoredParts(t *testing.T) {
	e, _ := openGoalMap(t, emptyScriptMap(t, 40))
	host := formHost(e)
	host.inspector.font = viewsCardFont()
	host.inspector.table = &mapload.Table{NPCCatalog: &data.NPCCatalog{Entries: []data.NPCEntry{{ID: 51, Name: "Elder"}}}}
	host.speakers = nil
	n := 1
	for ; n < 400; n++ {
		body := strings.Repeat("word ", n)
		wide, limit := ui.MessageBoxFit(host.inspector.font, body, ui.MessageBox{})
		narrow, _ := ui.MessageBoxFit(host.inspector.font, body, ui.MessageBox{Portrait: true})
		if wide <= limit && narrow > limit {
			break
		}
	}
	body := strings.Repeat("word ", n)
	raw := "<part=1>\r\n" + body + "\r\n<part=2>\r\nTwo"
	workspacePage(t, e, "event01.txt", raw)
	parts := host.MessageParts(1)
	parts[1].Speaker = 51
	_, err := host.SetMessageParts(1, parts)
	used, limit := host.MessageFit(parts, 0)
	want := fmt.Sprintf(host.inspector.word("editor.message.toolong"), parts[0].Number, used, limit)
	if err == nil || err.Error() != want {
		t.Fatalf("the stored part that no longer fits was accepted: %v", err)
	}
	if got := string(host.workspace.Pages["event01.txt"]); got != raw {
		t.Fatalf("the file changed to %q", got)
	}
}
