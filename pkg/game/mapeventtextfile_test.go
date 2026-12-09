package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// An own mission's check reads its event text file.
func TestSecondMapCheckReadsTheEventTextFileOfAnOwnMission(t *testing.T) {
	x := secondTestInspector(t)
	host, _ := secondEventTextHostOn(t, x, eventTextFixture)
	if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindTrigger}); err != nil {
		t.Fatal(err)
	}
	sc, _ := secondAuthorScript(t, host)
	if _, err := host.SetFields(ui.KindTrigger, 0, []ui.InspectionFieldValue{{Key: "action0", Value: int64(sc.Actions[0].ID)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := host.AddRecord(ui.InspectionNewRecord{Kind: ui.KindCondition}); err != nil {
		t.Fatal(err)
	}
	sc, _ = secondAuthorScript(t, host)
	id := int64(sc.Conditions[0].ID)
	if _, err := host.SetFields(ui.KindTrigger, 0, []ui.InspectionFieldValue{{Key: "left0", Value: id}, {Key: "right0", Value: id}}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	graphics, main := filepath.Join(dir, GraphicsArchive), filepath.Join(dir, MainArchive)
	files := []synth.File{{Path: "text/mission10.txt", Data: []byte(eventTextFixture)}, {Path: "text/quest.txt", Data: []byte("#other\r\nx\r\n")}}
	for path, b := range map[string][]byte{graphics: synth.Archive(nil), main: synth.Archive(files)} {
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fsys, err := vfs.Open([]string{graphics, main}, nil)
	if err != nil {
		t.Fatal(err)
	}
	x.archives.Containers = fsys
	modDir := filepath.Join(dir, "mine")
	writeTestModManifest(t, modDir)
	source := filepath.Join(modDir, "maps", "m10.alm")
	if err := os.WriteFile(source, host.model.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	x.mod = &editorMod{dir: modDir, id: "mine", missions: mod.MissionData{Missions: []mod.Mission{
		{Mod: "mine", Key: "k", Kind: mod.MissionCampaign, Number: 10, Map: "maps/m10.alm"}}}}
	text := filepath.Join(modDir, "files", "en", "main", "text", "mission10.txt")
	if err := os.MkdirAll(filepath.Dir(text), 0o755); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]int{"#event5\r\nHi\r\n": 0, "#event7\r\nHi\r\n": 1} {
		if err := os.WriteFile(text, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if rows := ofRule(findings(t, x, host.model, source), "mod-message-text"); len(rows) != want {
			t.Fatalf("file %q: %d mod-message-text rows, want %d: %+v", body, len(rows), want, rows)
		}
	}
}
