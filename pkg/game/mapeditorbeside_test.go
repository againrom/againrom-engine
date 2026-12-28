package game

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/hostfile"
)

// A save of a loose map loses no version another program wrote beside it: a
// page changed on both sides is kept in a folder beside the new one, a page
// changed only there stays and is named once, a labels file the map has no labels for stays, and
// one it writes over is copied. A file that is held closed is written over
// only once it is free.
func TestSaveOfALooseMapKeepsWhatAnotherProgramWrote(t *testing.T) {
	const theirLabels = `{"variables":[{"register":40,"label":"Theirs"}]}`
	for _, arm := range []string{"both", "outside only", "outside one by one", "one by one", "held", "labels came", "labels both", "changed under the write"} {
		t.Run(arm, func(t *testing.T) {
			_, e := workspaceFixture(t)
			workspacePage(t, e, "event01.txt", "Mine 1")
			dir := t.TempDir()
			file := filepath.Join(dir, "a.alm")
			s := formHost(e)
			if _, err := s.SaveAs(file); err != nil {
				t.Fatal(err)
			}
			page, labels := filepath.Join(dir, "a.text", "en", "event01.txt"), filepath.Join(dir, "a.variables")
			save := func() {
				t.Helper()
				if _, err := s.SaveInPlace(); err != nil {
					t.Fatal(err)
				}
			}
			aside := func(pattern string, want int) []string {
				t.Helper()
				got, _ := filepath.Glob(filepath.Join(dir, pattern))
				if len(got) != want {
					t.Fatalf("%s: %q, want %d", pattern, got, want)
				}
				return got
			}
			holds := func(path, want string) {
				t.Helper()
				if b, err := os.ReadFile(path); err != nil || string(b) != want {
					t.Fatalf("%s holds %q (%v), want %q", path, b, err, want)
				}
			}
			switch arm {
			case "both", "one by one":
				if arm == "one by one" {
					writeFileAll(t, filepath.Join(dir, "a.text", "readme.txt"), []byte("notes"))
				}
				writeFileAll(t, page, []byte("Theirs"))
				workspacePage(t, e, "event01.txt", "Mine 2")
				save()
				kept := aside("a.text.disk-*", 1)[0]
				holds(filepath.Join(kept, "en", "event01.txt"), "Theirs")
				holds(page, "Mine 2")
				if s.Dirty() || !strings.Contains(s.SaveNote(), kept) {
					t.Fatalf("dirty %v, note %q", s.Dirty(), s.SaveNote())
				}
				workspacePage(t, e, "event01.txt", "Mine 3")
				save()
				holds(page, "Mine 3")
				aside("a.text.disk-*", 1)
			case "outside only", "outside one by one":
				if arm == "outside one by one" {
					writeFileAll(t, filepath.Join(dir, "a.text", "readme.txt"), []byte("notes"))
				}
				outside := []string{"en/event01.txt", "en/event09.txt", "ru/event01.txt"}
				for _, rel := range outside {
					writeFileAll(t, filepath.Join(dir, "a.text", filepath.FromSlash(rel)), []byte("Theirs"))
				}
				if _, err := s.SetWorkspaceField("metadata", "name", "Renamed"); err != nil {
					t.Fatal(err)
				}
				for _, told := range []bool{true, false} {
					save()
					for _, rel := range outside {
						holds(filepath.Join(dir, "a.text", filepath.FromSlash(rel)), "Theirs")
						if strings.Contains(s.SaveNote(), rel) != told {
							t.Fatalf("told %v: note %q lacks or repeats %s", told, s.SaveNote(), rel)
						}
					}
				}
				aside("a.text.disk-*", 0)
				workspacePage(t, e, "event01.txt", "Mine 2")
				save()
				holds(filepath.Join(aside("a.text.disk-*", 1)[0], "en", "event01.txt"), "Theirs")
				if err := e.Open(file); err != nil {
					t.Fatal(err)
				}
				s = formHost(e)
				if save(); s.SaveNote() != "" {
					t.Fatalf("texts that lay there at the open are told: %q", s.SaveNote())
				}
			case "held":
				writeFileAll(t, page, []byte("Theirs"))
				workspacePage(t, e, "event01.txt", "Mine 2")
				free := closeToReaders(t, page)
				save()
				if !s.Dirty() || s.SaveNote() == "" {
					t.Fatalf("a page not written: dirty %v, note %q", s.Dirty(), s.SaveNote())
				}
				free()
				holds(page, "Theirs")
				save()
				holds(page, "Mine 2")
				holds(filepath.Join(aside("a.text.disk-*", 1)[0], "en", "event01.txt"), "Theirs")
			case "labels came":
				writeFileAll(t, labels, []byte(theirLabels))
				for _, told := range []bool{true, false} {
					save()
					holds(labels, theirLabels)
					if strings.Contains(s.SaveNote(), labels) != told {
						t.Fatalf("told %v: note %q", told, s.SaveNote())
					}
				}
			case "labels both":
				writeFileAll(t, labels, []byte(`{"variables":[{"register":40,"label":"Mine"}]}`))
				if err := e.Open(file); err != nil {
					t.Fatal(err)
				}
				s = formHost(e)
				writeFileAll(t, labels, []byte(theirLabels))
				save()
				holds(aside("a.variables.disk-*", 1)[0], theirLabels)
				if b, _ := os.ReadFile(labels); !strings.Contains(string(b), "Mine") {
					t.Fatalf("the save wrote the labels %q", b)
				}
				save()
				aside("a.variables.disk-*", 1)
			case "changed under the write":
				_, err := hostfile.Commit(hostfile.Set{Files: []hostfile.File{{Path: page, Data: []byte("new"),
					Overwrite: hostfile.Replace, Was: hostfile.StateOf([]byte("Mine 1"))}}, Temp: ".t-",
					Check: func(step hostfile.Step, _ int) error {
						if step == hostfile.StepPublish {
							writeFileAll(t, page, []byte("Theirs"))
						}
						return nil
					}})
				if !errors.Is(err, hostfile.ErrChanged) {
					t.Fatalf("a changed file: %v", err)
				}
				holds(page, "Theirs")
				if left := tree(t, filepath.Join(dir, "a.text")); len(left) != 1 {
					t.Fatalf("the refusal left %v", left)
				}
			}
		})
	}
}
