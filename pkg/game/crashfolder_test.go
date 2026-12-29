package game

import (
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/crashreport"
	"againrom/pkg/launch"
)

// A saves folder inside an install takes no crash report: the report folder
// lies under the user configuration directory and the install stays whole.
func TestCrashFolderWritesOutsideAnInstall(t *testing.T) {
	install, config := profileInstall(t), filepath.Join(t.TempDir(), "config")
	t.Setenv(launch.ProfileEnv, "")
	private := filepath.Join(config, launch.PrivateProfile)
	profile, folder, err := ProfileLaunch{Saves: filepath.Join(install, launch.SavesFolder)}.CrashFolder(filepath.Join(install, "againrom.exe"), config)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(private)
	if err != nil {
		t.Fatal(err)
	}
	want = filepath.Join(want, crashreport.Folder)
	if folder != want || profile.Directory != private {
		t.Fatalf("crash folder %q in profile %q, want %q in %q", folder, profile.Directory, want, private)
	}
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		t.Fatalf("crash folder %q: %v", folder, err)
	}
	entries, err := os.ReadDir(install)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		switch entry.Name() {
		case MainArchive, GraphicsArchive, ScenarioArchive, WorldArchive, MoviesArchive:
		default:
			t.Fatalf("created inside the install: %s", entry.Name())
		}
	}
}
