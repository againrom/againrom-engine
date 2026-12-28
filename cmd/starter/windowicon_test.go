package main

import (
	"bytes"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/internal/appicon"
	"againrom/pkg/launch"
)

// The starter's window gets the starter icon before the window runs, and no
// window opens. By then the settings file that -ini names, by a relative path
// too, is the one every program the starter starts reads, from any folder.
func TestRunWindowHandsTheStarterItsOwnIcon(t *testing.T) {
	skipWindowSystemOffMainThread(t)
	saved := desktop
	t.Cleanup(func() { desktop = saved })
	var calls []string
	var icons []image.Image
	desktop.setIcon = func(images []image.Image) { calls = append(calls, "icon"); icons = images }
	dir, read := t.TempDir(), ""
	desktop.run = func(ebiten.Game) error {
		calls = append(calls, "run")
		read = launch.StarterFile(t.TempDir())
		return nil
	}
	t.Chdir(dir)
	t.Setenv(launch.StarterINIEnv, "")
	t.Setenv(launch.ProfileEnv, filepath.Join(dir, "profile"))
	named := filepath.Join("kept", "own.ini")
	if err := os.Mkdir("kept", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(named, []byte("[starter]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(named)
	if err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	if code := run([]string{"-ini", named}, io.Discard, &said); code != 0 {
		t.Fatalf("exit %d: %s", code, said.String())
	}
	if read != want {
		t.Errorf("the programs it starts read %q, want %q", read, want)
	}
	if len(calls) != 2 || calls[0] != "icon" || calls[1] != "run" {
		t.Fatalf("the window system was asked %v", calls)
	}
	images := appicon.Images(appicon.Starter)
	if len(icons) != len(images) {
		t.Fatalf("%d images, want %d", len(icons), len(images))
	}
	for i := range images {
		if !bytes.Equal(icons[i].(*image.NRGBA).Pix, images[i].(*image.NRGBA).Pix) {
			t.Errorf("image %d is not the starter icon", i)
		}
	}
}
