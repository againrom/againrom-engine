package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestFrameLogRecordsEditorActionAndSlowFrame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.log")
	g, closeLog := editorGameFor(idleGame{}, FrameLogOptions{Path: path, Slow: time.Millisecond})
	l, ok := g.(*frameLog)
	if !ok {
		t.Fatal("the editor loop was not wrapped")
	}
	l.action("key save", time.Now(), 3*time.Millisecond)
	l.frameMS = 30
	l.lastDraw = time.Now()
	l.Draw(nil)
	closeLog()
	b, _ := os.ReadFile(path)
	got := string(b)
	for _, want := range []string{"frame=1 action key save 3.00ms", "frame=1 SLOW update=30.00ms", "actions=[key save]"} {
		if !strings.Contains(got, want) {
			t.Errorf("log lacks %q:\n%s", want, got)
		}
	}
	if activeFrameLog != nil {
		t.Error("the log stayed active after close")
	}
}

type idleGame struct{}

func (idleGame) Update() error              { return nil }
func (idleGame) Draw(*ebiten.Image)         {}
func (idleGame) Layout(w, h int) (int, int) { return w, h }
