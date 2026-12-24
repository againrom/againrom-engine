package ui

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

const FrameLogEnv = "AGAINROM_FRAMELOG"

// FrameLogCPUEnv, when set with FrameLogEnv, also writes a CPU profile of the
// session beside the frame log.
const FrameLogCPUEnv = "AGAINROM_FRAMELOG_CPU"

// FrameLogOptions is what the frame log records beyond its one line a second.
// The zero value is that line alone.
type FrameLogOptions struct {
	Path string
	// Slow, when positive, adds a line for every frame whose Update, Draw or
	// time since the previous frame reaches it, with the actions of that frame.
	Slow time.Duration
	// CPU writes a CPU profile of the session to Path with ".cpu.pprof" added.
	CPU bool
}

// activeFrameLog is the log of a running map editor, nil otherwise. The
// editor's dispatch points test it once and do nothing else while it is nil.
var activeFrameLog *frameLog

type frameLog struct {
	app    *App
	editor ebiten.Game
	out    *os.File
	last   time.Time
	cpu    *os.File

	updates, draws []float64
	gaps           []float64
	lastDraw       time.Time
	windowStart    time.Time
	fallbackStart  int
	gcStart        runtime.MemStats

	slow     time.Duration
	started  time.Time
	frame    int
	frameMS  float64
	actions  []string
	depth    int
	prevDown [3]bool
	mcpName  string
	mcpAt    time.Time
}

// newFrameLog opens the log at the options' path for the game: the App, or
// the map editor when editor is not nil.
func newFrameLog(a *App, editor ebiten.Game, o FrameLogOptions) *frameLog {
	f, err := os.OpenFile(o.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	now := time.Now()
	l := &frameLog{app: a, editor: editor, out: f, windowStart: now, started: now, slow: o.Slow}
	runtime.ReadMemStats(&l.gcStart)
	fmt.Fprintf(f, "# frame log start screen=%s slow=%s\n", l.screen(), o.Slow)
	if o.CPU {
		if p, err := os.OpenFile(o.Path+".cpu.pprof", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644); err == nil {
			if pprof.StartCPUProfile(p) == nil {
				l.cpu = p
			} else {
				p.Close()
			}
		}
	}
	if editor != nil {
		activeFrameLog = l
	}
	return l
}

func (l *frameLog) screen() string {
	if l.app == nil {
		return "editor"
	}
	return fmt.Sprint(l.app.Screen())
}

// inner is the game the log times.
func (l *frameLog) inner() ebiten.Game {
	if l.app != nil {
		return l.app
	}
	return l.editor
}

// close ends the profile and the log.
func (l *frameLog) close() {
	if activeFrameLog == l {
		activeFrameLog = nil
	}
	if l.cpu != nil {
		pprof.StopCPUProfile()
		l.cpu.Close()
	}
	l.out.Close()
}

func (l *frameLog) Layout(w, h int) (int, int) { return l.inner().Layout(w, h) }

func (l *frameLog) Update() error {
	t := time.Now()
	err := l.inner().Update()
	d := float64(time.Since(t)) / 1e6
	l.updates = append(l.updates, d)
	l.frameMS += d
	return err
}

func (l *frameLog) Draw(screen *ebiten.Image) {
	t := time.Now()
	gap := 0.0
	if !l.lastDraw.IsZero() {
		gap = float64(t.Sub(l.lastDraw)) / 1e6
		l.gaps = append(l.gaps, gap)
	}
	l.lastDraw = t
	l.inner().Draw(screen)
	draw := float64(time.Since(t)) / 1e6
	l.draws = append(l.draws, draw)
	l.frame++
	if limit := float64(l.slow) / 1e6; l.slow > 0 && (l.frameMS >= limit || draw >= limit || gap >= limit) {
		fmt.Fprintf(l.out, "%s frame=%d SLOW update=%.2fms draw=%.2fms frame_gap=%.2fms actions=[%s]\n",
			l.stamp(t), l.frame, l.frameMS, draw, gap, strings.Join(l.actions, "; "))
	}
	l.frameMS, l.actions = 0, l.actions[:0]
	if t.Sub(l.windowStart) >= time.Second {
		l.flush(t)
	}
}

func (l *frameLog) stamp(t time.Time) string {
	return fmt.Sprintf("+%.3fs", t.Sub(l.started).Seconds())
}

// action writes one dispatched editor action and notes it for its frame.
func (l *frameLog) action(name string, at time.Time, took time.Duration) {
	l.actions = append(l.actions, name)
	fmt.Fprintf(l.out, "%s frame=%d action %s %.2fms\n", l.stamp(at), l.frame+1, name, float64(took)/1e6)
}

// begin starts timing an action and returns its end. An action that runs
// inside another is part of the outer action's line.
func (l *frameLog) begin(name string) func() {
	l.depth++
	at := time.Now()
	return func() {
		l.depth--
		if l.depth == 0 {
			l.action(name, at, time.Since(at))
		}
	}
}

// pointer times a pointer event that presses or releases a button; a move
// alone is not an action.
func (l *frameLog) pointer(in Input) func() {
	down := [3]bool{in.PrimaryDown, in.SecondaryDown, in.MiddleDown}
	changed := down != l.prevDown
	l.prevDown = down
	if !changed {
		return func() {}
	}
	return l.begin(fmt.Sprintf("pointer buttons=%v at=%d,%d", down, in.CursorX, in.CursorY))
}

func (l *frameLog) mcpStart(name string) { l.mcpName, l.mcpAt = name, time.Now() }

func (l *frameLog) mcpEnd() {
	if l.mcpName != "" {
		l.action(l.mcpName, l.mcpAt, time.Since(l.mcpAt))
		l.mcpName = ""
	}
}

func frameLogStats(v []float64) (mean, p95, max float64, over16, over33 int) {
	if len(v) == 0 {
		return
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	var sum float64
	for _, x := range s {
		sum += x
		if x > 16.7 {
			over16++
		}
		if x > 33.3 {
			over33++
		}
	}
	return sum / float64(len(s)), s[(len(s)*95)/100%len(s)], s[len(s)-1], over16, over33
}

func (l *frameLog) flush(now time.Time) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fallbacks := 0
	if l.app != nil {
		_, _, fallbacks = l.app.TextSettle()
	}
	um, up, ux, _, _ := frameLogStats(l.updates)
	dm, dp, dx, _, _ := frameLogStats(l.draws)
	gm, gp, gx, g16, g33 := frameLogStats(l.gaps)
	fmt.Fprintf(l.out, "screen=%s updates=%d update_mean=%.2f p95=%.2f max=%.2f | draws=%d draw_mean=%.2f p95=%.2f max=%.2f | frame_gap_mean=%.2f p95=%.2f max=%.2f over16.7=%d over33=%d | readback_frames=%d gc=%d gc_pause_ms=%.2f\n",
		l.screen(), len(l.updates), um, up, ux, len(l.draws), dm, dp, dx, gm, gp, gx, g16, g33,
		fallbacks-l.fallbackStart, ms.NumGC-l.gcStart.NumGC, float64(ms.PauseTotalNs-l.gcStart.PauseTotalNs)/1e6)
	l.updates, l.draws, l.gaps = l.updates[:0], l.draws[:0], l.gaps[:0]
	l.windowStart, l.fallbackStart, l.gcStart = now, fallbacks, ms
}

func gameFor(a *App, path string) (ebiten.Game, func()) {
	if path != "" {
		if l := newFrameLog(a, nil, FrameLogOptions{Path: path}); l != nil {
			return l, l.close
		}
	}
	return a, func() {}
}

// editorGameFor wraps the map editor's frame loop in the frame log the options
// name, or returns the loop itself when no log is asked for or it cannot open.
func editorGameFor(g ebiten.Game, o FrameLogOptions) (ebiten.Game, func()) {
	if o.Path != "" {
		if l := newFrameLog(nil, g, o); l != nil {
			return l, l.close
		}
	}
	return g, func() {}
}

func runGame(a *App) error {
	g, closeLog := gameFor(a, os.Getenv(FrameLogEnv))
	defer closeLog()
	return runWindow(g)
}

// runWindow runs a window's loop: the sound device opens with it.
func runWindow(g ebiten.Game) error {
	startSoundDevice()
	return ebiten.RunGame(g)
}
