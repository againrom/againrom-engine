package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func TestModSpeakersPageRefusesRemovingASpeakerADialogueNames(t *testing.T) {
	const src = "[[speaker]]\nid = 20007\nname = \"Karl\"\nmap = \"maps/m.alm\"\nunit = 3\noff = true\n"
	const talk = "[[node]]\nid = 1\nen = \"Hi\"\nspeaker = 20007\n"
	cases := map[string]func(t *testing.T, x *MapInspector, s *mapInspectionEdits, folder string) string{
		"town dialogue": func(t *testing.T, x *MapInspector, s *mapInspectionEdits, folder string) string {
			const rel = "dialogs/pub.toml"
			s.workspace.Project.Files[rel] = []byte(talk)
			return rel
		},
		"drafted file": func(t *testing.T, x *MapInspector, s *mapInspectionEdits, folder string) string {
			s.workspace.Project.Files["maps/m.dialogs/talk.toml"] = []byte(talk)
			return "maps/m.dialogs/talk.toml"
		},
		"open map's dialogue": func(t *testing.T, x *MapInspector, s *mapInspectionEdits, folder string) string {
			s.workspace.Dialogues = map[string][]byte{"talk": []byte(talk)}
			return "talk"
		},
		"file on disk": func(t *testing.T, x *MapInspector, s *mapInspectionEdits, folder string) string {
			full := filepath.Join(folder, "maps", "m.dialogs", "talk.toml")
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(talk), 0o644); err != nil {
				t.Fatal(err)
			}
			x.mod.files = append(x.mod.files, "maps/m.dialogs/talk.toml")
			return "maps/m.dialogs/talk.toml"
		},
		"text inside another map": func(t *testing.T, x *MapInspector, s *mapInspectionEdits, folder string) string {
			b := withInside(t, insideMap(t, true), map[string][]byte{"event01.txt": []byte("<part=1,npc=20007>Hello")})
			s.workspace.Project.Files["maps/other.almx"] = b
			return "maps/other.almx"
		},
	}
	for name, put := range cases {
		t.Run(name, func(t *testing.T) {
			x, s, folder := charactersPage(t, "en")
			seedProject(t, x, s, map[string]string{mod.SpeakersFile: src})
			where := put(t, x, s, folder)
			pageRefused(t, s, ui.ModSpeakersScope, "speaker.0.remove", "", where)
		})
	}
}

func TestModSpeakersPagePicksPicturesAndKeepsOrphanFiles(t *testing.T) {
	_, s, folder := charactersPage(t, "en")
	size := speakerPictureSize()
	if f := pageField(t, s, ui.ModSpeakersScope, speakersAddKey); len(f.Pick) != 1 || f.Pick[0] != "png" {
		t.Fatalf("the add field picks %v", f.Pick)
	}
	id, err := s.freeSpeakerNumber()
	if err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(folder, filepath.FromSlash(speakerPictureFile(id)))
	if err := os.MkdirAll(filepath.Dir(orphan), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orphan, []byte("orphan"), 0o644); err != nil {
		t.Fatal(err)
	}
	face := facePNGSized(t, size.X, size.Y)
	pageRefused(t, s, ui.ModSpeakersScope, speakersAddKey, face, speakerPictureFile(id))
	if b, err := os.ReadFile(orphan); err != nil || string(b) != "orphan" {
		t.Fatalf("the orphan file is %q, %v", b, err)
	}
	if got := heldSpeakers(t, s); len(got) != 0 {
		t.Fatalf("the refused add left %+v", got)
	}
	pageStep(t, s, ui.ModSpeakersScope, modAssetReplaceKey, "confirmed")
	got := heldSpeakers(t, s)
	if len(got) != 1 || got[0].ID != id || string(s.workspace.Project.Files[speakerPictureFile(id)]) == "orphan" {
		t.Fatalf("the confirmed add: %+v", got)
	}
	if f := pageField(t, s, ui.ModSpeakersScope, "speaker.0.picture"); len(f.Pick) != 1 || f.Pick[0] != "png" {
		t.Fatalf("the picture field picks %v", f.Pick)
	}
	pic := speakerPictureFile(id)
	s.workspace.Project.Files[mod.StructuresFile] = []byte("[[structure]]\nkey = \"tower\"\npicture = \"" + pic + "\"\n")
	if err := speakersRows.set(kindFiles{s: s, w: s.workspace}, "speaker.0.remove", ""); err != nil {
		t.Fatal(err)
	}
	if s.workspace.Project.Files[pic] == nil {
		t.Fatal("structure lost the shared picture")
	}
}
