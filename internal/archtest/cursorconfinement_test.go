package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCursorConfinementUsesTheAppPointerRoute(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "pkg", "ui", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	nativeFiles, err := filepath.Glob(filepath.Join(root, "pkg", "ui", "cursorclip", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, nativeFiles...)
	clips, applies := 0, 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		data, err := readSource(path)
		if err != nil {
			t.Fatal(err)
		}
		source := strings.ReplaceAll(string(data), "\r\n", "\n")
		clips += strings.Count(source, `"ClipCursor"`)
		applies += strings.Count(source, ".pointerClip.apply()")
		if filepath.Base(path) == "app.go" {
			if !strings.Contains(source, "func (a *App) applyPointerMode(draw bool) {\n\tif !draw {\n\t\ta.keepPointer()\n\t\ta.pointerClip.apply()") ||
				!strings.Contains(source, "defer a.pointerClip.release()") {
				t.Error("App must own cursor confinement and release it at exit")
			}
		}
	}
	if clips != 1 || applies != 1 {
		t.Fatalf("cursor confinement has %d native bindings and %d App routes, want one each", clips, applies)
	}
}

func TestCursorConfinementNativeImportsStayInLeaf(t *testing.T) {
	for _, imp := range []string{"github.com/ebitengine/purego", "github.com/ebitengine/purego/objc", "golang.org/x/sys/windows"} {
		if vs := Check(map[string][]string{"pkg/ui/cursorclip": {imp}}); len(vs) != 0 {
			t.Errorf("native leaf cannot import %s: %v", imp, vs)
		}
		if vs := Check(map[string][]string{"pkg/ui": {imp}}); len(vs) != 1 {
			t.Errorf("UI must keep %s in the native leaf: %v", imp, vs)
		}
	}
	if vs := Check(map[string][]string{"pkg/ui/cursorclip": {"againrom/pkg/sim"}}); len(vs) != 1 {
		t.Errorf("cursor confinement must not reach simulation: %v", vs)
	}
}

// A wait for the system's main queue never ends from the game's thread: on
// macOS the main thread waits for that thread in the window loop and serves no
// system queue meanwhile. ebiten.RunOnMainThread is the one way there.
func TestNoSourceWaitsForTheSystemMainQueue(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := sourceList(root, shippedGo, "cmd", "internal", "pkg")
	if err != nil {
		t.Fatal(err)
	}
	native := false
	for _, f := range files {
		native = native || f.Rel == "pkg/ui/cursorclip/native_darwin.go"
		for _, call := range []string{"dispatch_sync", "dispatch_barrier_sync", "dispatch_async_and_wait", "_dispatch_main_q", "performSelectorOnMainThread"} {
			if strings.Contains(string(f.Src), call) {
				t.Errorf("%s uses %s: call ebiten.RunOnMainThread", f.Rel, call)
			}
		}
	}
	if !native {
		t.Error("the macOS pointer limit was not read")
	}
}
