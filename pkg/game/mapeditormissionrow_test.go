package game

import (
	"bytes"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

const missionRowTowns = "[[tavern]]\ntown = 1\nchapter = 30\nnpc = 5\nmission = 10\n[[tavern]]\ntown = 1\nchapter = 30\nnpc = 8\nmission = 20\n"

// missionRowEditor is the mod at dir open on the map of mission n.
func missionRowEditor(t *testing.T, entry, dir string, n int) *mapInspectionEdits {
	t.Helper()
	f, e := graphFixtureIn(t, entry, nil, []string{"Ford", "Ambush", "Vault"})
	f.x.table = speakerTable(t)
	for _, p := range append([]string{"main/text/inn/npc/npc05m10.txt", "main/text/inn/npc/npc08m20.txt"}, handoutTalks...) {
		f.x.archives.Containers.Overlay(p, func() ([]byte, error) { return []byte("<part=1>\r\nwords"), nil })
	}
	if err := f.x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	if f.x.mod.refusal != "" || f.x.mod.contextIssue != "" {
		t.Fatalf("open: %s %s", f.x.mod.refusal, f.x.mod.contextIssue)
	}
	i := slices.IndexFunc(f.x.mod.missions.Missions, func(m mod.Mission) bool { return m.Number == n })
	if i < 0 {
		t.Fatalf("the mod holds no mission %d", n)
	}
	if err := e.Open(filepath.Join(dir, filepath.FromSlash(f.x.mod.missions.Missions[i].Map))); err != nil {
		t.Fatal(err)
	}
	return e.Document().Edits.(*mapInspectionEdits)
}

// Each writer of a mission's fields, on a mission of a row and on one its map
// file alone declares, in both languages: the value is the same after Save in
// a mod opened anew, the texts it did not write stay, and Undo takes the row
// it made away.
func TestAMissionWithoutARowKeepsWhatTheEditorWrites(t *testing.T) {
	body := func(page string) func(s *mapInspectionEdits, n int, value string) error {
		return func(s *mapInspectionEdits, _ int, value string) error {
			if _, err := s.SetWorkspaceField("pages", "page", page); err != nil {
				return err
			}
			_, err := s.SetWorkspaceField("pages", "body", value)
			return err
		}
	}
	field := func(key string) func(s *mapInspectionEdits, n int, value string) error {
		return func(s *mapInspectionEdits, _ int, value string) error {
			_, err := s.SetWorkspaceField("package", key+"."+s.inspector.editorTextLanguage(), value)
			return err
		}
	}
	page := func(name string) func(s *mapInspectionEdits, m mod.Mission) string {
		return func(s *mapInspectionEdits, _ mod.Mission) string {
			text, _ := s.inspector.pageText(s.workspace, name)
			return text
		}
	}
	for _, c := range []struct {
		name, value string
		write       func(s *mapInspectionEdits, n int, value string) error
		read        func(s *mapInspectionEdits, m mod.Mission) string
	}{
		{"title on Pages", "New name", body(titlePage), page(titlePage)},
		{"briefing on Pages", "New briefing", body(briefingPage), page(briefingPage)},
		{"title on Maps", "New name", field(missionTitleKey), page(titlePage)},
		{"briefing on Maps", "New briefing", field(missionBriefKey), page(briefingPage)},
		{"payment on Towns", "250", func(s *mapInspectionEdits, n int, value string) error {
			offers := s.workspace.Project.Towns
			i := slices.IndexFunc(offers, func(o mod.OfferRecord) bool { return o.Row.Topic == n })
			_, err := s.SetWorkspaceField(ui.ModTownsScope, townsOfferName(offers[i].Key())+"payment", value)
			return err
		}, func(_ *mapInspectionEdits, m mod.Mission) string {
			if m.Payment == nil {
				return ""
			}
			return strconv.Itoa(*m.Payment)
		}},
		{"passage of write_mission", mod.PassageBrief, func(s *mapInspectionEdits, _ int, value string) error {
			_, err := s.WriteModMission(s.workspace.Project.chosen().RowID(), []ui.ModField{{Key: "passage", Value: value}})
			return err
		}, func(_ *mapInspectionEdits, m mod.Mission) string { return m.Passage }},
	} {
		for _, entry := range []string{"english", "russian"} {
			for _, n := range []int{10, 20} {
				t.Run(c.name+"/"+entry+"/"+strconv.Itoa(n), func(t *testing.T) {
					dir := writeEditorMod(t, t.TempDir(), graphEditableRows)
					writeFileAll(t, filepath.Join(dir, filepath.FromSlash(mod.TownsFile)), []byte(missionRowTowns))
					for rel, at := range map[string]string{"maps/first.alm": "maps/first.text", "20.alm": "20.text"} {
						writeFileAll(t, filepath.Join(dir, filepath.FromSlash(rel)), synth.ALM(synth.ALMOptions{Width: 24, Height: 24, Name: rel}))
						for _, lang := range textLanguages() {
							writeFileAll(t, filepath.Join(dir, filepath.FromSlash(at), lang, titlePage), []byte("name "+lang))
							writeFileAll(t, filepath.Join(dir, filepath.FromSlash(at), lang, briefingPage), []byte("briefing "+lang))
						}
					}
					s := missionRowEditor(t, entry, dir, n)
					chosen := func() mod.Mission { return *s.workspace.Project.chosen() }
					if chosen().Number != n || chosen().ByFileName() != (n == 20) {
						t.Fatalf("the open mission: %+v", chosen())
					}
					before := workspaceBytes(s.workspace)
					if err := c.write(s, n, c.value); err != nil {
						t.Fatal(err)
					}
					after := workspaceBytes(s.workspace)
					if _, err := s.Undo(); err != nil || !bytes.Equal(workspaceBytes(s.workspace), before) || chosen().ByFileName() != (n == 20) {
						t.Fatalf("undo: %v, row %+v", err, chosen())
					}
					if _, err := s.Redo(); err != nil || !bytes.Equal(workspaceBytes(s.workspace), after) {
						t.Fatalf("redo: %v", err)
					}
					if _, err := s.SaveIntoMod(); err != nil {
						t.Fatal(err)
					}
					own := s.inspector.editorTextLanguage()
					want := map[string]string{titlePage: "name ", briefingPage: "briefing "}
					for _, lang := range textLanguages() {
						s := missionRowEditor(t, map[string]string{"en": "english", "ru": "russian"}[lang], dir, n)
						m := *s.workspace.Project.chosen()
						if got := c.read(s, m); (lang == own || c.value == "250" || c.value == mod.PassageBrief) && got != c.value {
							t.Errorf("%s opened anew: %q, want %q; row %+v", lang, got, c.value, m)
						}
						for name, text := range want {
							got, _ := s.inspector.pageText(s.workspace, name)
							if got != text+lang && (lang != own || got != c.value) {
								t.Errorf("%s opened anew: %s is %q", lang, name, got)
							}
						}
						for _, key := range heldKeys(t, s) {
							if key != m.TitleKey && key != m.BriefKey {
								t.Errorf("the strings files hold %q, which the mission does not name", key)
							}
						}
					}
				})
			}
		}
	}
}
