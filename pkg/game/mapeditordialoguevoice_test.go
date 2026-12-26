package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The dialogue window offers None and the open mod's WAV files by name as a
// line's voice; the chosen name is written into the dialogue file and read
// back, and None takes it out again.
func TestDialogueWindowWritesALineVoiceByNameAndReadsItBack(t *testing.T) {
	e, s, name := replyFileWindow(t)
	dir := t.TempDir()
	files := []string{"files/common/sfx/voice/hello.wav", "files/en/sfx/voice/bye.wav", "files/common/graphics/interface/a.bmp"}
	for _, rel := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, speechWAV(1000), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.inspector.mod = &editorMod{dir: dir, id: "probe", files: files}
	if got := s.DialogueVoices(); !slices.Equal(got, []string{"sfx/voice/bye.wav", "sfx/voice/hello.wav"}) {
		t.Fatalf("the voices offered are %q", got)
	}
	voice := func() string {
		t.Helper()
		d, err := s.ReadDialogue(name)
		if err != nil {
			t.Fatal(err)
		}
		return d.Nodes[0].Voice
	}
	wizPress(t, e, "a0.item", 0)
	dlgChoose(t, e, "d.voice", "sfx/voice/hello.wav")
	dlgPress(t, e, "removereply")
	dlgChoose(t, e, "d.after", "End dialogue")
	dlgApply(t, e)
	if got := voice(); got != "sfx/voice/hello.wav" || !strings.Contains(string(s.dialogueHeld()[name]), "voice = \"sfx/voice/hello.wav\"") {
		t.Fatalf("the line's voice reads back %q:\n%s", got, s.dialogueHeld()[name])
	}
	dlgCancel(t, e)
	wizPress(t, e, "a0.item", 0)
	if f := e.DialogueField("d.voice"); f < 0 {
		t.Fatal("the reopened window shows no voice field")
	}
	dlgChoose(t, e, "d.voice", "None")
	dlgApply(t, e)
	if got := voice(); got != "" || strings.Contains(string(s.dialogueHeld()[name]), "voice") {
		t.Fatalf("None left the voice %q:\n%s", got, s.dialogueHeld()[name])
	}
}
