package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"againrom/pkg/render/terrain"
)

// goroutineName is the caller's goroutine as the runtime names it.
func goroutineName() string {
	stack := make([]byte, 64)
	return string(bytes.Fields(stack[:runtime.Stack(stack, false)])[1])
}

// With a slow disk a settings key or a volume step returns at once and touches
// no file. The changes made while a write runs end in one more write, which the
// way out waits for, and a file another program changed is kept and told of.
func TestSettingsKeysLeaveTheFileToTheWriter(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	f.SetDeterministicFrames(false)
	path := filepath.Join(t.TempDir(), "options.txt")
	if err := os.WriteFile(path, []byte("TipsMode=0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.Options = OptionsStore{Path: path}
	f.LoadOptions()
	app := f.App("settings keys")
	f.ConfigureSaveSeams(app, SaveStore{Dir: t.TempDir()}, OriginalStore{}, nil)
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	app.FlushBackground()

	const foreign = "Foreign=1\n"
	var reads atomic.Int32
	var changedMeanwhile atomic.Bool
	frame, pressing := goroutineName(), false
	entered, gate := make(chan struct{}, 8), make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	read := optionsReadFile
	optionsReadFile = func(name string) ([]byte, error) {
		if goroutineName() == frame {
			if pressing {
				t.Error("a settings key read the options file on the frame")
			}
			return read(name)
		}
		reads.Add(1)
		entered <- struct{}{}
		<-gate
		b, err := read(name)
		if changedMeanwhile.Load() {
			err = os.WriteFile(name, []byte(foreign), 0o600)
		}
		return b, err
	}
	t.Cleanup(func() {
		release()
		app.FlushBackground()
		optionsReadFile = read
	})
	each := func(do func(string) error, names []string) {
		t.Helper()
		pressing = true
		defer func() { pressing = false }()
		for _, name := range names {
			if err := do(name); err != nil {
				t.Fatal(err)
			}
			if t.Failed() {
				t.FailNow()
			}
		}
	}
	press := func(names ...string) { t.Helper(); each(app.HeadlessKey, names) }
	choose := func(names ...string) { t.Helper(); each(app.HeadlessGameMenuAction, names) }
	// A device makes the sound page's volume choosable.
	f.SoundPlayer, f.Sound = &menuSettingsPlayer{}, SoundOptions{Enabled: true, Volume: 100}

	press("numpad-plus")
	<-entered
	press("numpad-plus", "ctrl-w", "numpad-plus", "escape")
	choose("sound-options", "volume-down", "page-return", "return")
	want := terrain.DefaultCadenceRung + 3
	if app.MapCadencePreference() != want || f.labels.retreat != wimpyModeLow || f.Sound.Volume != 75 {
		t.Fatal("a key waited for its write", app.MapCadencePreference(), f.labels.retreat, f.Sound)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "TipsMode=0\n" {
		t.Fatalf("the file changed under the standing writer: %q, %v", b, err)
	}
	release()
	if got, err := (OptionsStore{Path: path}).GameSpeed(); err != nil || got != want {
		t.Fatal("a reader missed the waiting change", got, err)
	}
	app.FlushBackground()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"TipsMode=0\n", fmt.Sprintf("GameSpeed=%d\n", want), fmt.Sprintf("WimpyMode=%d\n", wimpyModeLow), "MasterVolume=75\n"} {
		if !strings.Contains(string(b), line) {
			t.Errorf("the file %q lacks %q", b, line)
		}
	}
	if n := reads.Load(); n != 2 {
		t.Errorf("five changes made %d writes, want the running one and one more", n)
	}

	changedMeanwhile.Store(true)
	press("numpad-minus")
	app.FlushBackground()
	if b, err := os.ReadFile(path); err != nil || string(b) != foreign {
		t.Fatalf("the other program's file was written over: %q, %v", b, err)
	}
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if told := app.HeadlessMessage(); !strings.Contains(told, f.Words.Engine.Text("options.changed")) {
		t.Fatalf("the refusal was not told: %q", told)
	}
}
