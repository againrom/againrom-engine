package game

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// Save writes a changed map that no row of the open mod names: a map of the
// mod's folder to its path there, however the path is spelled, a map outside
// the mod to its own file, and a map with no file of its own to a free place
// in the mod. A second save, also past an undo of the first, writes the same
// file.
func TestSaveWritesTheOpenMapNoMissionNames(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.alm")
	for _, c := range []struct {
		name string
		open func(t *testing.T, f *testPlayFixture, dir string, raw []byte) string
		want string // the path in the mod, or the outside file
		note bool   // the save's note names the path
	}{
		{"outside the mod", func(t *testing.T, _ *testPlayFixture, _ string, raw []byte) string {
			writeTestPlayInput(t, outside, raw)
			return outside
		}, outside, true},
		{"another case", func(t *testing.T, _ *testPlayFixture, dir string, _ []byte) string {
			if runtime.GOOS != "windows" {
				t.Skip("file names keep their case here")
			}
			return filepath.Join(dir, "MAPS", "Spare.ALM")
		}, "maps/spare.alm", false},
		{"by a link", func(t *testing.T, _ *testPlayFixture, dir string, _ []byte) string {
			link, maps := filepath.Join(t.TempDir(), "link"), filepath.Join(dir, "maps")
			if runtime.GOOS != "windows" {
				if err := os.Symlink(maps, link); err != nil {
					t.Fatal(err)
				}
			} else if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, maps).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			return filepath.Join(link, "spare.alm")
		}, "maps/spare.alm", false},
		{"its row removed", nil, "maps/map1.alm", false},
		{"a map of the install", func(_ *testing.T, f *testPlayFixture, _ string, raw []byte) string {
			f.x.archives.Containers.Overlay("scenario/10.alm", func() ([]byte, error) { return raw, nil })
			return "scenario/10.alm"
		}, "maps/m10.alm", true},
		{"a new map", func(t *testing.T, f *testPlayFixture, dir string, raw []byte) string {
			// With every mission's map written, a new map is none of theirs.
			writeTestPlayInput(t, filepath.Join(dir, "maps", "gone.alm"), raw)
			if err := f.x.SetMod(dir); err != nil {
				t.Fatal(err)
			}
			return "new/32x32"
		}, "maps/map.alm", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, e, spare, dir := makeMapEditor(t, "ru")
			if c.open == nil {
				if err := modMapsOpen(t, e, 1); err != nil {
					t.Fatal(err)
				}
			}
			s := e.Document().Edits.(*mapInspectionEdits)
			if c.open != nil {
				source := c.open(t, f, dir, spare.model.Bytes())
				d, err := f.x.Open(source)
				if err != nil {
					t.Fatal(err)
				}
				if s = d.Edits.(*mapInspectionEdits); s.source != source {
					t.Fatalf("opened %s for %s", s.source, source)
				}
			}
			before := tree(t, dir)
			if c.open == nil {
				if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
					d := w.Project
					d.Missions, d.Selected = d.Missions[d.Selected:d.Selected+1], 0
					d.removeMissionRow(0)
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			} else if _, err := s.SetWorkspaceField("package", "title", "Another title"); err != nil {
				t.Fatal(err)
			}
			file := c.want
			if !filepath.IsAbs(file) {
				file = filepath.Join(dir, filepath.FromSlash(c.want))
			}
			save := func(altitude uint16) {
				t.Helper()
				if err := s.model.SetCell(mapedit.GridRaw, mapedit.GridAltitude, 1, 1, altitude); err != nil {
					t.Fatal(err)
				}
				source, err := s.SaveIntoMod()
				if err != nil {
					t.Fatal(err)
				}
				want, err := s.mapBytes(mapSave)
				if err != nil {
					t.Fatal(err)
				}
				if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, want) {
					t.Fatalf("saved as %s; %s does not hold the changed map: %v", source, c.want, err)
				}
				if !sameSaveName(source, file) || s.Dirty() {
					t.Fatalf("saved as %s, unsaved %t", source, s.Dirty())
				}
			}
			save(7)
			if named := strings.Contains(s.SaveNote(), c.want); named != c.note {
				t.Fatalf("the note %q", s.SaveNote())
			}
			if _, err := s.Undo(); err != nil {
				t.Fatal(err)
			}
			save(9)
			added := []string{}
			for name := range tree(t, dir) {
				if _, was := before[name]; !was && isMapExt(filepath.Ext(name), func(a, b string) bool { return a == b }) {
					added = append(added, name)
				}
			}
			var want []string
			if _, was := before[c.want]; !was && !filepath.IsAbs(c.want) {
				want = []string{c.want}
			}
			if !slices.Equal(added, want) {
				t.Fatalf("the saves added %q to the mod, want %q", added, want)
			}
		})
	}
}

var _ ui.InspectionModSave = (*mapInspectionEdits)(nil)
