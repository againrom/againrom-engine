package ui

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const russianFailure = "сбой записи"

// installBytesOnly reports the first byte of s that is neither printable ASCII
// nor a letter of the Cyrillic code page the Russian install draws with.
func installBytesOnly(s string) (int, bool) {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c > 0x7e && c < 0xC0 {
			return i, false
		}
	}
	return 0, true
}

// TestEveryMessageWriterHandsTheLineInstallBytes: each writer of the town
// message and of the map message line that carries engine text hands the line
// install bytes under the Russian words table and a Cyrillic encoder.
func TestEveryMessageWriterHandsTheLineInstallBytes(t *testing.T) {
	boom := errors.New(russianFailure)
	want := func(a *App, s string) string { return a.flow.menuText(s) }

	townWriters := map[string]func(a *App){
		"timed autosave failed": func(a *App) {
			a.flow.gameOptions.Autosave.Poll = func(*Viewer, bool, bool) error { return boom }
			a.pollTimedAutosave(false, false)
		},
		"autosave notice": func(a *App) {
			a.flow.gameOptions.Autosave.Notices = func() []string { return []string{"cannot autosave: " + russianFailure} }
			a.pollTimedAutosave(false, false)
		},
		"town action message": func(a *App) { a.flow.applyTownAction(TownAction{Msg: russianFailure}) },
		"town opener error": func(a *App) {
			a.flow.applyTownAction(TownAction{Open: func() (*Viewer, MapTick, MapOrder, MapCadence, MapAffect, MapAdvance, MapAttack, MapGrab, MapStance, MapMarch, error) {
				return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, boom
			}})
		},
		"advance notice to map list": func(a *App) { a.flow.goNoticeDest(NoticeToMapList, russianFailure, nil) },
	}
	for name, run := range townWriters {
		a := quickTownApp(t, "russian")
		a.flow.encodeMenuKey = testCyrillicEncode
		a.flow.msg = ""
		run(a)
		if a.flow.msg == "" {
			t.Errorf("%s: no message", name)
			continue
		}
		if i, ok := installBytesOnly(a.flow.msg); !ok {
			t.Errorf("%s: byte %d of %q is outside the install code page", name, i, a.flow.msg)
		}
		if strings.Contains(a.flow.msg, "?") {
			t.Errorf("%s: %q holds a replacement glyph, so it was converted twice", name, a.flow.msg)
		}
		if !strings.HasSuffix(a.flow.msg, want(a, russianFailure)) {
			t.Errorf("%s: %q does not end with the converted failure", name, a.flow.msg)
		}
	}

	// The map message line: engine text crosses PostEngineMessage once, an
	// install string through PostMessage is left as it is.
	a := quickTownApp(t, "russian")
	a.flow.encodeMenuKey = testCyrillicEncode
	v := messageViewerSized(t, 400, 200, solidFont15())
	v.engineText = a.flow.menuText
	install := "\xcf\xf0\xe8\xe2\xe5\xf2"
	v.PostEngineMessage("cannot autosave mission start: "+russianFailure, MessageWhite, time.Second)
	v.PostMessage(install, MessageWhite, time.Second)
	lines := v.MessageLines()
	if len(lines) == 0 {
		t.Fatal("no map lines")
	}
	for _, l := range lines {
		if i, ok := installBytesOnly(l.Text); !ok {
			t.Errorf("map line %q: byte %d outside the install code page", l.Text, i)
		}
	}
	if last := lines[len(lines)-1].Text; last != install {
		t.Errorf("install string became %q", last)
	}
}
