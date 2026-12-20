package game

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/reg"
	"againrom/pkg/vfs"
)

// registryReadSource answers one malformed payload at every install registry
// address, so each loader meets the same refusal.
type registryReadSource map[string][]byte

func (s registryReadSource) ReadFile(name string) ([]byte, error) {
	if b, ok := s[name]; ok {
		return b, nil
	}
	return nil, fs.ErrNotExist
}

// registryReadArchive lays one synthetic container down under archive with the
// entries files names, for the loaders that take a container filesystem.
func registryReadArchive(t *testing.T, archive string, files []synth.File) *vfs.FS {
	t.Helper()
	path := filepath.Join(t.TempDir(), archive)
	if err := os.WriteFile(path, synth.Archive(files), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	fsys, err := vfs.Open([]string{path}, nil)
	if err != nil {
		t.Fatalf("vfs.Open(%s): %v", path, err)
	}
	return fsys
}

// Every install registry loader refuses a malformed registry the same way: the
// registry's address and the one shared parse error, for both the loaders that
// take a source and the loaders that take a container filesystem.
func TestRegistryReadRefusesOneWay(t *testing.T) {
	bad := []byte("not a registry")
	_, parseErr := reg.Parse(bad)
	if parseErr == nil {
		t.Fatal("the malformed fixture parsed")
	}
	want := func(path string) string { return path + ": " + parseErr.Error() }
	check := func(t *testing.T, name string, got error) {
		t.Helper()
		if got == nil || got.Error() != want(name) {
			t.Fatalf("%s: error %v, want %q", name, got, want(name))
		}
	}
	src := registryReadSource{
		StructureRegistry:  bad,
		UnitRegistry:       bad,
		ObjectRegistry:     bad,
		ProjectileRegistry: bad,
		globalMapRegistry:  bad,
	}
	_, err := LoadStructures(src)
	check(t, StructureRegistry, err)
	_, err = loadUnitClasses(src)
	check(t, UnitRegistry, err)
	_, err = LoadObjectCatalog(src)
	check(t, ObjectRegistry, err)
	_, err = loadProjectileRecordsOrAbsent(src)
	check(t, ProjectileRegistry, err)
	if c := readWorldMapCatalog(src); c.problem != want(globalMapRegistry) {
		t.Fatalf("world map catalog problem %q, want %q", c.problem, want(globalMapRegistry))
	}
	scenario := registryReadArchive(t, ScenarioArchive, []synth.File{{Path: "npc.reg", Data: bad}})
	_, err = LoadNPCCatalog(scenario)
	check(t, NPCRegistry, err)
	sfx := registryReadArchive(t, SfxArchive, []synth.File{{Path: "sfx.reg", Data: bad}})
	_, err = soundBankOver(sfx)
	check(t, SfxRegistry, err)
}
