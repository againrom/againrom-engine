package game

import (
	"bytes"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func dialogueModCases(t *testing.T, check func(*testing.T, *mapInspectionEdits)) {
	t.Helper()
	run := func(t *testing.T, s *mapInspectionEdits) {
		s.inspector.menu = "en"
		s.inspector.archives.Base.Profile.Language = "english"
		if _, err := s.ExtendScript(); err != nil {
			t.Fatal(err)
		}
		if err := s.prepareWorkspace(); err != nil {
			t.Fatal(err)
		}
		check(t, s)
	}
	t.Run("first", func(t *testing.T) {
		_, e, _ := millMod(t, "")
		run(t, formHost(e))
	})
	t.Run("second", func(t *testing.T) {
		_, _, s := secondProject(t)
		// A register is admitted only over the item tables.
		tables := s.inspector.contextBase().table
		tables.Shapes, tables.Materials = emptyScale{}, emptyScale{}
		tables.Armors, tables.Shields = dbCollection{}, dbCollection{}
		run(t, s)
	})
}

func writeDialogueReply(t *testing.T, s *mapInspectionEdits, action ui.WizardNode) {
	t.Helper()
	d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{
		ID: 3, Text: bothLanguages("Ready?"),
		Replies: []ui.DialogueReplyData{
			{Text: bothLanguages("No")},
			{Text: bothLanguages("Yes"), Actions: []ui.WizardNode{action}},
		},
	}}}
	if _, err := s.WriteDialogue("start", d); err != nil {
		t.Fatal(err)
	}
}

func TestDialogueReplyNamesAndProtectsItsTarget(t *testing.T) {
	dialogueModCases(t, func(t *testing.T, s *mapInspectionEdits) {
		reward := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Text: bothLanguages("Here.")}}}
		if _, err := s.WriteDialogue("reward", reward); err != nil {
			t.Fatal(err)
		}
		action := extendedCases["dialogue"].act
		action.Label = "reward"
		writeDialogueReply(t, s, action)
		const place = "dialogue start, node 3, reply 2"
		before := bytes.Clone(s.dialogueHeld()["reward"])
		check := func() {
			t.Helper()
			users := s.DialogueUsers("reward")
			if len(users) != 1 || users[0].Index != -1 || users[0].Trigger != place || len(users[0].Actions) != 1 {
				t.Fatalf("reward starters %+v", users)
			}
			if _, err := s.RemoveDialogue("reward"); err == nil || !strings.Contains(err.Error(), place) || !bytes.Equal(before, s.dialogueHeld()["reward"]) {
				t.Fatalf("reward after removal %q, refusal %v", s.dialogueHeld()["reward"], err)
			}
		}
		check()
		self := action
		self.Label = "self"
		writeSelf := func() {
			t.Helper()
			d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Text: bothLanguages("Again?")}}}
			if _, err := s.WriteDialogue("self", d); err != nil {
				t.Fatal(err)
			}
			d.Nodes[0].Replies = []ui.DialogueReplyData{{Text: bothLanguages("Yes"), Actions: []ui.WizardNode{self}}}
			if _, err := s.WriteDialogue("self", d); err != nil {
				t.Fatal(err)
			}
		}
		starts := func() (n int) {
			t.Helper()
			_, sc, err := wizardScript(s.model)
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range sc.Actions {
				if a.Label == "self" {
					n++
				}
			}
			return n
		}
		writeSelf()
		if _, err := s.RemoveDialogue("self"); err != nil || s.dialogueHeld()["self"] != nil || starts() != 0 {
			t.Fatalf("self-started removal: %v, %d actions left", err, starts())
		}
		writeSelf()
		s.workspace.Dialogues["broken"] = []byte("[[")
		check()
		if _, err := s.RemoveDialogue("self"); err != nil || s.dialogueHeld()["self"] != nil || starts() != 1 || !strings.Contains(s.SaveNote(), "broken.toml") {
			t.Fatalf("removal beside an unread file: %v, %d actions, note %q", err, starts(), s.SaveNote())
		}
		if _, err := s.RemoveDialogue("broken"); err != nil || s.dialogueHeld()["broken"] != nil {
			t.Fatalf("removal of the unread file: %v", err)
		}
		action.Label = "start"
		if _, err := s.WriteTrigger(ui.WizardTrigger{Index: -1, Name: "Begin", Pairs: []ui.WizardPair{{Left: wizardOne, Right: wizardOne}}, Actions: []ui.WizardNode{action}}); err != nil {
			t.Fatal(err)
		}
		if users := s.DialogueUsers("start"); len(users) != 1 || users[0].Trigger != "Begin" {
			t.Fatalf("start triggers %+v", users)
		}
		check()
	})
}

func TestDocumentEntryNamesTheReplyThatGivesIt(t *testing.T) {
	dialogueModCases(t, func(t *testing.T, s *mapInspectionEdits) {
		const scope = ui.ModDocumentsScope
		for _, key := range []string{ui.DocumentNewKey, "register.0.addtext"} {
			if _, err := s.SetWorkspaceField(scope, key, ""); err != nil {
				t.Fatal(err)
			}
		}
		action := extendedCases["documents"].act
		action.Values[1] = 1
		writeDialogueReply(t, s, action)
		line := func() string {
			return pageField(t, s, scope, "register.0.entry.0.users").TextValue
		}
		if got := line(); s.ownMap() == "" || !strings.Contains(got, s.ownMap()) || !strings.Contains(got, "dialogue start.toml, node 3, reply 2") {
			t.Fatalf("entry 1.1 given by %q", got)
		}
		held := s.workspace.Dialogues
		data := held["start"]
		held["start"] = nil
		if got := line(); got != s.inspector.word("editor.documents.users.none") {
			t.Fatalf("entry 1.1 after removing the file %q", got)
		}
		held["start"] = []byte("[[")
		if got := line(); !strings.Contains(got, "start.toml") || strings.Contains(got, s.inspector.word("editor.documents.users.none")) {
			t.Fatalf("entry 1.1 with unread dialogue %q", got)
		}
		held["start"] = data
	})
}

func TestDialogueWordEditKeepsCommentsAndAddedReply(t *testing.T) {
	dialogueModCases(t, func(t *testing.T, s *mapInspectionEdits) {
		const source = "# keep the name short\r\n[[node]]\r\nid = 1\r\nen = \"Old\"\r\n"
		s.workspace.Dialogues = map[string][]byte{"talk": []byte(source)}
		d, err := s.ReadDialogue("talk")
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range []string{"Old", "New"} {
			d.Nodes[0].Text["en"] = word
			if _, err := s.WriteDialogue("talk", d); err != nil {
				t.Fatal(err)
			}
			if got := string(s.dialogueHeld()["talk"]); got != strings.Replace(source, "Old", word, 1) {
				t.Fatalf("source after writing %q: %q", word, got)
			}
		}
		d.Nodes[0].Replies = []ui.DialogueReplyData{{Text: bothLanguages("Thanks")}}
		if _, err := s.WriteDialogue("talk", d); err != nil {
			t.Fatal(err)
		}
		got, err := s.ReadDialogue("talk")
		if err != nil || len(got.Nodes) != 1 || got.Nodes[0].Text["en"] != "New" || len(got.Nodes[0].Replies) != 1 || got.Nodes[0].Replies[0].Text["en"] != "Thanks" {
			t.Fatalf("nodes after adding a reply %+v, %v", got.Nodes, err)
		}
		talks, ok := s.DialogueFolder(mod.ModDialogs)
		if !ok {
			t.Fatal("the mod has no talk folder")
		}
		if s.workspace.Project.Files == nil {
			s.workspace.Project.Files = map[string][]byte{}
		}
		s.workspace.Project.Files[mod.ModDialogs+"/talk.toml"] = []byte(source)
		said, err := talks.ReadDialogue("talk")
		if err != nil {
			t.Fatal(err)
		}
		said.Nodes[0].Text["en"] = "New"
		if _, err := talks.WriteDialogue("talk", said); err != nil {
			t.Fatal(err)
		}
		files, err := s.talkFiles(s.workspace)
		if got := string(files["talk"]); err != nil || got != strings.Replace(source, "Old", "New", 1) {
			t.Fatalf("tavern talk after writing: %q, %v", got, err)
		}
	})
}

func TestDialogueFitChecksChangedRussianBesideEnglish(t *testing.T) {
	dialogueModCases(t, func(t *testing.T, s *mapInspectionEdits) {
		s.inspector.font = viewsCardFont()
		d := ui.DialogueData{Nodes: []ui.DialogueNodeData{{ID: 1, Name: "offer", Text: map[string]string{"en": "Hi", "ru": fitBody}}}}
		if _, err := s.WriteDialogue("talk", d); err == nil || !strings.Contains(err.Error(), "offer") || s.dialogueHeld()["talk"] != nil {
			t.Fatalf("oversize ru text, refusal %v, file %q", err, s.dialogueHeld()["talk"])
		}
		s.workspace.Dialogues = map[string][]byte{"talk": []byte("[[node]]\nid = 1\nname = \"offer\"\nen = \"Hi\"\nru = \"" + fitBody + "\"\n")}
		d.Nodes[0].Text["en"] = "Hello"
		if _, err := s.WriteDialogue("talk", d); err != nil {
			t.Fatalf("unchanged ru text blocked the en edit: %v", err)
		}
		got, err := s.ReadDialogue("talk")
		if err != nil || len(got.Nodes) != 1 || got.Nodes[0].Text["ru"] != fitBody || got.Nodes[0].Text["en"] != "Hello" {
			t.Fatalf("stored translations %+v, %v", got.Nodes, err)
		}
	})
}
