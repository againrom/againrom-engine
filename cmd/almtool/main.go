// Command almtool inspects .alm maps of both games (developer tool). The game
// program beside it carries the tool (pkg/maptool, which documents its verbs),
// so a release package holds that code once.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"

	"againrom/internal/buildinfo"
	"againrom/pkg/launch"
)

func main() {
	// A release tool has no version of its own: the revision names the build.
	if len(os.Args) == 2 && os.Args[1] == "-version" {
		fmt.Println("almtool " + buildinfo.Revision())
		return
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "almtool:", err)
		os.Exit(1)
	}
	game := launch.Beside(self, "againrom", runtime.GOOS)
	cmd := exec.Command(game, append([]string{launch.MapToolFlag}, os.Args[1:]...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	var ended *exec.ExitError
	switch {
	case errors.As(err, &ended):
		os.Exit(ended.ExitCode())
	case err != nil:
		fmt.Fprintf(os.Stderr, "almtool: it needs the game program beside it: %v\n", err)
		os.Exit(1)
	}
}
