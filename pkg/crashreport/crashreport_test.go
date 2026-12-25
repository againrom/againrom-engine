package crashreport

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A program that panics in another goroutine leaves one report that names
// what was open and holds the stack, without the folders it was told to name.
func TestPanicInAnotherGoroutineLeavesReport(t *testing.T) {
	const env = "CRASHREPORT_TEST_FOLDER"
	if folder := os.Getenv(env); folder != "" {
		if _, err := Open(folder, "test", "0", Dir{"<game>", folder}); err != nil {
			os.Exit(3)
		}
		Note("map %s", filepath.Join(folder, "10.alm"))
		go func() { panic("broken") }()
		select {}
	}
	folder := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestPanicInAnotherGoroutineLeavesReport$")
	cmd.Env = append(os.Environ(), env+"="+folder)
	if err := cmd.Run(); err == nil {
		t.Fatal("the program did not end with an error")
	}
	path := Untold(folder)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"program: test", "open: map <game>", "panic: broken", "goroutine "} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("report does not hold %q:\n%s", want, raw)
		}
	}
	Seen(path)
	if again := Untold(folder); again != "" {
		t.Errorf("the report was told twice: %s", again)
	}
}
