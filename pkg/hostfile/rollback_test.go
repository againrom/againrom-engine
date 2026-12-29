package hostfile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRollbackLeavesOutsideWrites(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		present, remove, direct bool
		outside, restore        string
	}{
		{"replaced", true, false, false, "other", "restore %s from %s: %w"},
		{"without words", true, false, false, "other", ""},
		{"new", false, false, false, "other", ""},
		{"removed", true, true, false, "other", ""},
		{"direct", false, false, true, "other", ""},
		{"gone", true, false, false, "gone", ""},
		{"held", true, false, false, "held", ""},
		{"unchanged", true, false, false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.outside == "held" && runtime.GOOS != "windows" {
				t.Skip("the lock allows ordinary readers")
			}
			dir := t.TempDir()
			path := filepath.Join(dir, "first")
			first := File{Path: path, Data: []byte("ours!"), Seen: SeenAbsent, Perm: 0600}
			if tc.present {
				first.Overwrite, first.Seen, first.Prior = Backup, SeenPresent, []byte("older")
				first.Remove = tc.remove
				if err := os.WriteFile(path, first.Prior, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.direct {
				first.Staging = Direct
			}
			refused := errors.New("second refused")
			files := []File{first, {Path: filepath.Join(dir, "second")}}
			earlier := filepath.Join(dir, "earlier")
			if tc.name == "without words" {
				files = append([]File{{Path: earlier}}, files...)
			}
			release := func() {}
			_, err := Commit(Set{
				Files: files,
				Temp:  ".stage-*", Words: Words{Restore: tc.restore},
				Check: func(step Step, i int) error {
					if step != StepPublish || i != len(files)-1 {
						return nil
					}
					switch tc.outside {
					case "other":
						if err := os.WriteFile(path, []byte(tc.outside), 0600); err != nil {
							t.Fatal(err)
						}
					case "held":
						held, err := openHeld(path)
						if err != nil {
							t.Fatal(err)
						}
						release = func() { _ = held.Close() }
					case "gone":
						if err := os.Remove(path); err != nil {
							t.Fatal(err)
						}
					}
					return refused
				},
			})
			release()
			if _, err := os.Lstat(earlier); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("earlier write not undone: %v", err)
			}
			if !errors.Is(err, refused) {
				t.Fatalf("second publication: %v", err)
			}
			got, readErr := os.ReadFile(path)
			staged, globErr := filepath.Glob(filepath.Join(dir, ".stage-*"))
			if globErr != nil {
				t.Fatal(globErr)
			}
			if tc.outside == "" {
				if err != refused || readErr != nil || string(got) != "older" || len(staged) != 0 {
					t.Fatalf("ordinary rollback: %v, first %q (%v), staged %v", err, got, readErr, staged)
				}
				return
			}
			if tc.outside == "gone" {
				if !errors.Is(readErr, os.ErrNotExist) {
					t.Fatalf("missing file recreated: %q, %v", got, readErr)
				}
			} else if tc.outside == "held" {
				if readErr != nil || string(got) != string(first.Data) {
					t.Fatalf("held file replaced: %q, %v", got, readErr)
				}
			} else if readErr != nil || string(got) != tc.outside {
				t.Fatalf("outside write lost: %q, %v", got, readErr)
			}
			var report *RestoreReport
			if !errors.As(err, &report) || !strings.Contains(report.Error(), path) {
				t.Fatalf("missing rollback report for %s: %v", path, err)
			}
			if !tc.present {
				if len(staged) != 0 {
					t.Fatalf("unexpected staged files: %v", staged)
				}
				return
			}
			if len(staged) != 1 || !strings.Contains(report.Error(), staged[0]) {
				t.Fatalf("backup %v, report %v", staged, report)
			}
			if b, err := os.ReadFile(staged[0]); err != nil || string(b) != "older" {
				t.Fatalf("backup %q, %v", b, err)
			}
		})
	}
}
