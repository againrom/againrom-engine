// Package launch is the one way an Againrom program starts another: the
// starter starts the game and the map editor, and the map editor starts the
// game for a test play. A launch is data: the program, its arguments and the
// directory it runs in.
package launch

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/crashreport"
)

// Program is one launch: the program file, its arguments without the program
// name, and the working directory.
type Program struct {
	Path string
	Args []string
	Dir  string
}

// For is the launch of the program at path with args, run in the program's
// own folder.
func For(path string, args []string) Program {
	return Program{Path: path, Args: append([]string(nil), args...), Dir: filepath.Dir(path)}
}

// MapToolFlag is the game program's first argument that runs the map tool over
// the rest (pkg/maptool); almtool passes it.
const MapToolFlag = "--maptool"

const UnreadEnv = "AGAINROM_UNREAD"

// Beside is the program name in the folder of the program self: name with
// ".exe" on Windows.
func Beside(self, name, goos string) string {
	if goos == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(self), name)
}

// Command builds the process of p under ctx; a console program gets no console
// window.
func (p Program) Command(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, p.Path, p.Args...)
	cmd.Dir = p.Dir
	HideConsole(cmd)
	return cmd
}

// Start launches p and returns without waiting for it to end.
func (p Program) Start() error { return p.StartWatched(nil) }

// StartWatched is Start; failed, when given, gets the last error line of a
// program that ends with an error while this one still runs, and on a second
// line the crash report it left, when it left one. A program nobody watches is
// not told it is watched, though this one may be, so it says itself why it
// ends.
func (p Program) StartWatched(failed func(line string)) error {
	cmd := p.Command(context.Background())
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, crashreport.WatchedEnv+"=") || strings.HasPrefix(v, UnreadEnv+"=")
	})
	var said *os.File
	if failed != nil {
		said = errorFile()
	}
	if said != nil {
		cmd.Stderr = said
		cmd.Env = append(cmd.Env, crashreport.WatchedEnv+"=1")
	} else {
		cmd.Env = append(cmd.Env, UnreadEnv+"=1")
	}
	if err := cmd.Start(); err != nil {
		dropErrorFile(said)
		return err
	}
	go func() {
		err := cmd.Wait()
		line := lastErrorLine(said)
		report := reportFile(said)
		dropErrorFile(said)
		if err == nil || failed == nil {
			return
		}
		if line == "" {
			line = err.Error()
		}
		if report != "" && crashreport.Tell(report, p.reportDirs(report)...) {
			line += "\n" + report
		}
		failed(line)
	}()
	return nil
}

// reportDirs are the folders the crash report of p must name and not spell out.
func (p Program) reportDirs(report string) []crashreport.Dir {
	dirs := []crashreport.Dir{{Name: "<profile>", Path: filepath.Dir(filepath.Dir(report))}, {Name: "<program>", Path: filepath.Dir(p.Path)}}
	for i, arg := range p.Args {
		if arg == "-assets" && i+1 < len(p.Args) {
			dirs = append(dirs, crashreport.Dir{Name: "<game>", Path: p.Args[i+1]})
		}
	}
	return dirs
}

// Run starts p, waits at most limit for it and returns its combined output.
func (p Program) Run(limit time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := p.Command(ctx)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}
