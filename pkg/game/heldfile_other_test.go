//go:build !windows

package game

import (
	"os"
	"testing"
)

// closeToReaders makes path unreadable, as a held file is on Windows. The
// answer makes it readable again.
func closeToReaders(t *testing.T, path string) func() {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	free := func() { _ = os.Chmod(path, 0o600) }
	t.Cleanup(free)
	return free
}
