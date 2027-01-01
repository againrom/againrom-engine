package launch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"againrom/pkg/crashreport"
)

// mainRecipe is the process the starter built before its launches went
// through this package, recorded line for line: exec.Command of the program
// and its arguments, the program's own folder as the working directory, and
// the console hidden.
func mainRecipe(exe string, args []string) *exec.Cmd {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	HideConsole(cmd)
	return cmd
}

// processOf is what a launch hands the operating system.
type processOf struct {
	Path string
	Args []string
	Dir  string
	Attr string
}

func process(cmd *exec.Cmd) processOf {
	return processOf{Path: cmd.Path, Args: cmd.Args, Dir: cmd.Dir, Attr: attrText(cmd)}
}

// attrText is the process attributes as text; none is the empty string.
func attrText(cmd *exec.Cmd) string {
	if cmd.SysProcAttr == nil {
		return ""
	}
	return fmt.Sprintf("%+v", *cmd.SysProcAttr)
}

func TestTheStarterLaunchesBuildTheRecordedProcess(t *testing.T) {
	dir := t.TempDir()
	game := filepath.Join(dir, "againrom.exe")
	for _, c := range []struct {
		exe  string
		args []string
	}{
		{game, []string{"-assets", `C:\Games\en`, "-base", "rom1-en", "-mods", "alpha", "-mods-dir", filepath.Join(dir, "mods")}},
		{game, []string{"-assets", `C:\Games\en`, "-check"}},
		{game, []string{"-version"}},
		{game, []string{"-editor", "-assets", `C:\Games\ru`}},
		{game, []string{"-editor", "-assets", `C:\Games\ru`, "-list"}},
	} {
		want := process(mainRecipe(c.exe, c.args))
		got := process(For(c.exe, c.args).Command(context.Background()))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s %v:\n got %+v\nwant %+v", c.exe, c.args, got, want)
		}
	}
	// Loss control: a launch from another folder, or with one argument
	// changed, is a different process, so the comparison can fail.
	want := process(mainRecipe(game, []string{"-check"}))
	moved := For(game, []string{"-check"})
	moved.Dir = filepath.Join(dir, "elsewhere")
	if reflect.DeepEqual(process(moved.Command(context.Background())), want) {
		t.Fatal("a launch in another folder matched the recorded process")
	}
	if reflect.DeepEqual(process(For(game, []string{"-check=false"}).Command(context.Background())), want) {
		t.Fatal("a launch with another argument matched the recorded process")
	}
}

// TestAFailedProgramLeavesItsLastErrorLine: a watched program that ends with an
// error gives the head of its crash or its last line, one that ends well gives
// nothing, and no error file stays behind. A program nobody watches does not
// inherit the word that its starter is watched.
func TestAFailedProgramLeavesItsLastErrorLine(t *testing.T) {
	if out := os.Getenv("AGAINROM_LAUNCH_WATCHED"); out != "" {
		if err := os.WriteFile(out, []byte("watched="+os.Getenv(crashreport.WatchedEnv)), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if said := os.Getenv("AGAINROM_LAUNCH_SAYS"); said != "" {
		fmt.Fprint(os.Stderr, said)
		if said != "fine\n" {
			os.Exit(3)
		}
		return
	}
	dir := t.TempDir()
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, dir)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	for _, c := range []struct{ said, want string }{
		{"assets\nno picture\n\n", "no picture"},
		{"assets\npanic: boom\n\ngoroutine 1\n", "panic: boom"},
		{"fine\n", ""},
	} {
		t.Setenv("AGAINROM_LAUNCH_SAYS", c.said)
		p := For(self, []string{"-test.run=^TestAFailedProgramLeavesItsLastErrorLine$"})
		if err := p.StartWatched(func(line string) { got <- line }); err != nil {
			t.Fatal(err)
		}
		line := ""
		for n := 0; n < 1000; n++ {
			if left, _ := filepath.Glob(filepath.Join(dir, errorFileName)); len(left) == 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if c.want != "" {
			line = <-got
		}
		if left, _ := filepath.Glob(filepath.Join(dir, errorFileName)); line != c.want || len(left) != 0 || len(got) != 0 {
			t.Errorf("%q: line %q, want %q; files left %v", c.said, line, c.want, left)
		}
	}
	t.Setenv("AGAINROM_LAUNCH_SAYS", "")
	t.Setenv(crashreport.WatchedEnv, "1")
	seen := filepath.Join(dir, "seen")
	t.Setenv("AGAINROM_LAUNCH_WATCHED", seen)
	if err := For(self, []string{"-test.run=^TestAFailedProgramLeavesItsLastErrorLine$"}).Start(); err != nil {
		t.Fatal(err)
	}
	var said []byte
	for n := 0; n < 1000 && len(said) == 0; n++ {
		time.Sleep(10 * time.Millisecond)
		said, _ = os.ReadFile(seen)
	}
	if string(said) != "watched=" {
		t.Errorf("a program nobody watches read %q", said)
	}
}

func TestAnUnwatchedProgramIsToldNobodyReads(t *testing.T) {
	if out := os.Getenv("AGAINROM_LAUNCH_UNREAD"); out != "" {
		if err := os.WriteFile(out, []byte("unread="+os.Getenv("AGAINROM_UNREAD")), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(t.TempDir(), "seen")
	t.Setenv("AGAINROM_UNREAD", "")
	t.Setenv("AGAINROM_LAUNCH_UNREAD", seen)
	if err := For(self, []string{"-test.run=^TestAnUnwatchedProgramIsToldNobodyReads$"}).Start(); err != nil {
		t.Fatal(err)
	}
	var said []byte
	for n := 0; n < 1000 && len(said) == 0; n++ {
		time.Sleep(10 * time.Millisecond)
		said, _ = os.ReadFile(seen)
	}
	if string(said) != "unread=1" {
		t.Errorf("a program nobody reads read %q", said)
	}
}

func TestForCopiesTheArguments(t *testing.T) {
	args := []string{"-a", "b"}
	p := For("x/game", args)
	args[0] = "-z"
	if p.Args[0] != "-a" {
		t.Fatalf("the launch shares its caller's argument slice: %v", p.Args)
	}
}

func TestBesideNamesTheProgramInTheSameFolder(t *testing.T) {
	dir := t.TempDir()
	if got := Beside(filepath.Join(dir, "starter.exe"), "againrom", "windows"); got != filepath.Join(dir, "againrom.exe") {
		t.Fatalf("windows: %s", got)
	}
	if got := Beside(filepath.Join(dir, "starter"), "againrom", "darwin"); got != filepath.Join(dir, "againrom") {
		t.Fatalf("darwin: %s", got)
	}
}
