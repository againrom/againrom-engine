package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	basepkg "againrom/pkg/base"
	"againrom/pkg/installinfo"
)

// Every folder a newcomer may give that is not a known install is answered
// with what is wrong and what to do; one with the five archives stays usable.
func TestFolderThatIsNotAKnownInstallIsAnswered(t *testing.T) {
	mainOf := func(id string) []byte { return synth.Archive([]synth.File{{Path: "id", Data: []byte(id)}}) }
	demo, second := mainOf("english 0 demo"), mainOf("english 0 second")
	old := basepkg.Profiles
	t.Cleanup(func() { basepkg.Profiles = old })
	build := func(b []byte) []basepkg.Build {
		sum := sha256.Sum256(b)
		return []basepkg.Build{{Size: int64(len(b)), SHA256: hex.EncodeToString(sum[:])}}
	}
	basepkg.Profiles = append(append([]basepkg.Profile(nil), old...),
		basepkg.Profile{ID: "made-demo", Files: []string{"video4.res"}, Builds: build(demo)},
		basepkg.Profile{ID: "made-second", Game: basepkg.GameROM2, Builds: build(second)})

	all := func(main []byte) map[string][]byte {
		files := map[string][]byte{}
		for _, name := range basepkg.RequiredArchives() {
			files[name] = []byte("made")
		}
		files[basepkg.MainArchive] = main
		return files
	}
	mixed := all(second)
	mixed["world.res"] = synth.Archive(nil)
	for _, c := range []struct {
		name  string
		files map[string][]byte // nil: the folder does not exist
		valid bool
		ids   []captionID
		names []string // words each answer must hold
		langs []string
	}{
		{"no folder", nil, false, []captionID{cFolderGone, cFolderGoneDo}, nil, []string{"en", "ru"}},
		{"wrong folder", map[string][]byte{"notes.txt": nil}, false,
			[]captionID{cNotGame, cNotGameDo, cNotGameCopy}, basepkg.RequiredArchives(), []string{"en", "ru"}},
		{"half copied", map[string][]byte{"main.res": mainOf("russian 1"), "graphics.res": nil}, false,
			[]captionID{cNotGame, cNotGameDo, cNotGameCopy}, []string{"scenario.res", "world.res", "movies.res"}, []string{"ru"}},
		{"demo without its video", all(demo), false,
			[]captionID{cIncomplete, cIncompleteDo}, []string{"video4.res"}, []string{"en"}},
		{"another language", all(mainOf("french 5")), true, []captionID{cUntested}, nil, []string{"en"}},
		{"repacked", all(mainOf("russian 1")), true, []captionID{cUntested}, nil, []string{"ru"}},
		{"damaged main archive", all([]byte("cut")), true, []captionID{cDamaged, cDamagedDo}, nil, []string{"en"}},
		{"archives of two games", mixed, false,
			[]captionID{cOtherGame, cOtherGameDo}, []string{"main.res", "world.res"}, []string{"en"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "game")
			if c.files != nil {
				if err := os.MkdirAll(root, 0o755); err != nil {
					t.Fatal(err)
				}
				for name, data := range c.files {
					if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = "+root+"\n")
			d := r.fakes.deps()
			d.inspect = installinfo.Inspect
			a := newApp(r.ini, r.self, "windows", "0.1.0", d)
			info := a.infos[root]
			if info.Valid() != c.valid {
				t.Fatalf("valid = %v: %+v", info.Valid(), info)
			}
			// The argument of the first line differs per case; its fixed head
			// names the answer.
			i := 0
			for _, lang := range c.langs {
				for _, id := range c.ids {
					head, _, _ := strings.Cut(caption(lang, id), "%s")
					if i >= len(a.output) || !strings.HasPrefix(a.output[i], head) {
						t.Fatalf("line %d of %q is not %s in %s", i, a.output, id, lang)
					}
					i++
				}
			}
			if i != len(a.output) {
				t.Fatalf("answer %q has %d lines, want %d", a.output, len(a.output), i)
			}
			for _, name := range c.names {
				if !strings.Contains(strings.Join(a.output, "\n"), name) {
					t.Errorf("answer %q does not name %s", a.output, name)
				}
			}
			for _, line := range a.output {
				if c.name != "no folder" && textWidth(line) > winW-20 {
					t.Errorf("line %q is %d px wide", line, textWidth(line))
				}
			}
		})
	}
}
