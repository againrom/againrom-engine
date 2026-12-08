package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/ui"
)

// A second-game copy sends an event section of its own; editing it leaves the original's, also saved.
func TestSecondTriggerCopySendsAnEventSectionOfItsOwn(t *testing.T) {
	const file = "main/text/mission10.txt"
	host, _ := secondEventTextHost(t, eventTextFixture)
	plan := ui.WizardTrigger{Index: -1, Name: "Say", Actions: []ui.WizardNode{{Opcode: 2, Types: [10]uint32{mapload.ScriptInt}, Values: [10]uint32{5}}}}
	if _, err := host.WriteTrigger(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := host.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	sc, _ := secondAuthorScript(t, host)
	sent := func(i int) uint32 { return wizNode(t, sc.Actions, sc.Triggers[i].Acts[0]).Value[0] }
	if sent(0) != 5 || sent(1) == 5 {
		t.Fatalf("the original sends event %d and the copy event %d", sent(0), sent(1))
	}
	own := "event" + string(rune('0'+sent(1)))
	if text, ok := host.inspector.pageText(host.workspace, own); !ok || text != "The gate opens.\nRun!\n" {
		t.Fatalf("the copy's section %s holds %q", own, text)
	}
	if _, err := host.SetWorkspaceField("pages", "page", own); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("pages", "body", "The copy's text."); err != nil {
		t.Fatal(err)
	}
	modDir := filepath.Join(t.TempDir(), "mine")
	writeTestModManifest(t, modDir)
	if _, err := host.SaveAs(filepath.Join(modDir, "maps", "m10.alm")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(modDir, "files", "en", filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := eventSection(string(b), "event5"); got != "The gate opens.\nRun!\n" {
		t.Fatalf("the saved original's section holds %q", got)
	}
	if got, _ := eventSection(string(b), own); !strings.HasPrefix(got, "The copy's text.") {
		t.Fatalf("the saved copy's section holds %q", got)
	}
}

// A copied dialogue's reply shows a page of its own; editing it leaves the original's, also saved.
func TestTriggerCopyDialogueReplyShowsAPageOfItsOwn(t *testing.T) {
	e, s := dialogueHost(t)
	workspacePage(t, e, "event01.txt", "<part=1>\nFirst")
	_ = e.Key("escape")
	s = copyEdits(t, e)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	plan := ui.WizardTrigger{Index: -1, Name: "Talk", Pairs: []ui.WizardPair{{Left: wizardOne, Right: wizardOne}}, Actions: []ui.WizardNode{startsDialogue("mill")}}
	owner := ui.InspectionMessageOwner{Kind: ui.KindTrigger, Index: -1, Trigger: &plan, Action: 0}
	d := twoNodeDialogue()
	d.Nodes[0].Replies[0].Actions = []ui.WizardNode{{Opcode: 2, Types: [10]uint32{mapload.ScriptInt}, Values: [10]uint32{1}}}
	if _, err := s.WriteDialogueFor(owner, "mill", d); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CopyTrigger(0); err != nil {
		t.Fatal(err)
	}
	replyPage := func(name string) uint32 {
		t.Helper()
		got, err := s.ReadDialogue(name)
		if err != nil {
			t.Fatal(err)
		}
		return wizNode(t, wizScript(t, s.model.Bytes()).Actions, got.Nodes[0].Replies[0].Actions[0].ID).Value[0]
	}
	own := replyPage("mill_2")
	if replyPage("mill") != 1 || own == 1 {
		t.Fatalf("the original's reply shows page %d and the copy's page %d", replyPage("mill"), own)
	}
	if got := string(s.workspace.Pages[messageFilename(own)]); got != "<part=1>\nFirst" {
		t.Fatalf("the copy's page holds %q", got)
	}
	if _, err := s.SetMessage(own, "The copy's", -1); err != nil {
		t.Fatal(err)
	}
	modDir := filepath.Join(t.TempDir(), "mine")
	writeTestModManifest(t, modDir)
	if _, err := s.SaveAs(filepath.Join(modDir, "maps", "m.almx")); err != nil {
		t.Fatal(err)
	}
	pages := filepath.Join(modDir, "maps", "m.text", "en")
	original, err := os.ReadFile(filepath.Join(pages, "event01.txt"))
	if err != nil || string(original) != "<part=1>\nFirst" {
		t.Fatalf("the saved original's page holds %q: %v", original, err)
	}
	copied, err := os.ReadFile(filepath.Join(pages, messageFilename(own)))
	if err != nil || !strings.Contains(string(copied), "The copy's") {
		t.Fatalf("the saved copy's page %s holds %q: %v", messageFilename(own), copied, err)
	}
}
