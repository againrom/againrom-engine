package game

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// dialogueTriggerMap saves a map whose trigger starts a dialogue, as the
// editor writes it, into path, and returns the saved bytes.
func dialogueTriggerMap(t *testing.T, path string) []byte {
	t.Helper()
	_, e := workspaceFixture(t)
	if err := os.WriteFile(path, millMap(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Layout(1280, 800)
	closeMapPanel(t, e)
	e.Fit()
	s := formHost(e)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	wizNewTrigger(t, e, "Choose")
	wizPress(t, e, "", 0)
	wizPress(t, e, "c0.p1", 0)
	dragCell(e, image.Pt(12, 12), image.Pt(20, 20))
	wizPress(t, e, "+action", 0)
	trigChoose(t, e, wizField(t, e, "a0.item"), "Start dialog")
	wizPress(t, e, "a0.item", 0)
	fillMill(t, e)
	dlgApply(t, e)
	dlgCancel(t, e)
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A mod mission replaced by a map file, played from the editor with a chosen
// party, carries the map's dialogue files into the test mod as it does
// without a party.
func TestTestPlayWithAPartyCarriesTheMapDialogueFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "file")
	writeFileAll(t, filepath.Join(dir, mod.ManifestName), []byte("id = \"file\"\ntitle = \"File\"\nversion = \"1.0\"\n"))
	path := filepath.Join(dir, "10.almx")
	dialogueTriggerMap(t, path)

	f, e := graphFixture(t)
	if err := f.x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	e.Layout(1280, 800)
	s := e.Document().Edits.(*mapInspectionEdits)
	if _, err := s.testPlayWith([]mod.GuestMember{{Hero: true}}, 0); err != nil {
		t.Fatal(err)
	}
	held := false
	for name := range tree(t, filepath.Join(f.profile, TestPlayModID, TestPlayModID)) {
		held = held || strings.HasSuffix(name, ".dialogs/dialogue.toml")
	}
	if !held {
		t.Fatalf("the party test mod carries no dialogue file: %v", tree(t, filepath.Join(f.profile, TestPlayModID, TestPlayModID)))
	}
}

// A dialogue or text an extended map names and the game cannot find opens one
// window of the main hero saying DIALOG NOT FOUND and the name; play goes on.
func TestMissingDialogueAndTextOpenANotFoundWindow(t *testing.T) {
	b := dialogueTriggerMap(t, filepath.Join(t.TempDir(), "10.almx"))
	for _, c := range []struct {
		name  string
		event int
		want  string
	}{
		{"dialogue", int(mapload.InteractiveEvent(0)), notFoundLine + " dialogue"},
		{"text", 99, notFoundLine + " 99"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := extendedScriptFront(t, b)
			if err := f.App("not found").OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			mw := f.live
			if !mw.openDialogue(c.event) {
				t.Fatal("nothing opened for a missing file")
			}
			body, _, open := f.LiveNotice()
			if !open || !strings.Contains(body, c.want) {
				t.Fatalf("window %q open=%v, want %q", body, open, c.want)
			}
			if mw.mission.dialogue == nil || mw.mission.dialogue.file.Nodes[0].Speaker != int(mw.mission.files().heroSpeaker) {
				t.Fatal("the window is not the main hero's")
			}
			mw.advanceNotice()
			if _, _, open := f.LiveNotice(); open {
				t.Fatal("the window did not close")
			}
			missionSteps(mw, 1)
		})
	}
}
