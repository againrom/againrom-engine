package ui

import (
	"bytes"
	"fmt"
	"io"
	"reflect"
	"testing"
	"time"

	"againrom/pkg/video"
)

type eventMovies struct {
	present map[string]bool
	played  []string
}

func (s *eventMovies) Open(name string) (*video.Player, error) {
	if !s.present[name] {
		return nil, video.ErrAbsent
	}
	s.played = append(s.played, name)
	return video.NewPlayer(io.NopCloser(bytes.NewReader(syntheticMovie()))), nil
}

func completeEventMovies(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for a.Screen() == ScreenCutscene && time.Now().Before(deadline) {
		a.step(appInput{}, time.Now())
		if a.Screen() == ScreenCutscene {
			if _, _, err := a.HeadlessPicture(HeadlessRequest{Part: HeadlessPartFrame}); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(time.Millisecond)
	}
	if a.Screen() == ScreenCutscene || a.CutsceneError() != nil {
		t.Fatalf("movie did not finish: %v", a.CutsceneError())
	}
}

func TestCutsceneStartupThenNewGameButton(t *testing.T) {
	a := newTestApp(t, appRows(1), okLoader(t))
	source := &eventMovies{present: map[string]bool{"logos/buka.smk": true, "intro/04.smk": true, "intro/05.smk": true, "newgame/01.smk": true}}
	a.SetCutscenes(source)
	a.SetStartupCutscenes(append([]string{"logos/1c.smk", "logos/buka.smk", "logos/nival.smk"}, NumberedCutscenes("intro")...))
	if !a.PlayStartupCutscenes() {
		t.Fatal("startup did not play")
	}
	completeEventMovies(t, a)
	if a.Screen() != ScreenMenu || !reflect.DeepEqual(source.played, []string{"logos/buka.smk", "intro/04.smk", "intro/05.smk"}) {
		t.Fatalf("startup %v %v", a.Screen(), source.played)
	}
	a.step(appInput{}, time.Now())
	if err := a.HeadlessActivate("new game"); err != nil {
		t.Fatal(err)
	}
	if a.Screen() != ScreenCutscene || a.CutsceneName() != "newgame/01.smk" {
		t.Fatalf("new game did not play: %v %s", a.Screen(), a.CutsceneName())
	}
	a.step(appInput{AnyKey: true}, time.Now())
	if a.Screen() != ScreenPicker {
		t.Fatalf("skip lost the new-game destination: %s", a.Screen())
	}
}

// The second game lists a film before it plays, so one skipped before its
// first frame and one that does not open stay in the list (R2-ENGINE-423).
func TestSecondGameListsASkippedFilm(t *testing.T) {
	a := NewApp("t", secondAppAssets(t), appRows(1), okLoader(t))
	a.Layout(640, 480)
	var kept []string
	a.SetCutsceneLibrary([]CutsceneEntry{{"intro", "Intro"}, {"m20", "Victory"}, {"m30", "Later"}}, nil,
		func(key string) error { kept = append(kept, key); return nil }, CutsceneLibraryWords{})
	r, w := io.Pipe()
	defer w.Close()
	a.SetCutscenes(&testCutsceneSource{stream: r})
	a.PlayCutscene("m20/01.smk")
	a.step(appInput{AnyKey: true}, time.Now())
	if a.Screen() == ScreenCutscene || a.CutsceneFrameNumber() != 0 {
		t.Fatal("the film was not skipped before its first frame")
	}
	a.SetCutscenes(&eventMovies{})
	a.PlayCutscene("m30/01.smk")
	if !reflect.DeepEqual(kept, []string{"m20", "m30"}) || len(a.seenCutscenes()) != 3 {
		t.Fatalf("kept %v, %d rows", kept, len(a.seenCutscenes()))
	}
}

func TestCutsceneCampaignStartAndLaterMissionAreDistinct(t *testing.T) {
	a := newTestApp(t, appRows(1), okLoader(t))
	source := &eventMovies{present: map[string]bool{"start/01.smk": true, "m10/01.smk": true, "m20/01.smk": true}}
	a.SetCutscenes(source)
	v, tick, order, cadence, affect, advance, attack, grab, stance, march, err := okOpener(t)()
	if err != nil {
		t.Fatal(err)
	}
	v.SetMissionCutscene(10)
	a.flow.setScreen(ScreenChargen)
	a.flow.enter(v, tick, order, cadence, affect, advance, attack, grab, stance, march)
	a.startPendingCutscene()
	completeEventMovies(t, a)
	if !reflect.DeepEqual(source.played, []string{"start/01.smk"}) {
		t.Fatalf("first mission: %v", source.played)
	}
	// Accepted Victory enters a fresh successor. The movie must name the
	// mission that just ended, even after that viewer has been replaced.
	next := func() (*Viewer, MapTick, MapOrder, MapCadence, MapAffect, MapAdvance, MapAttack, MapGrab, MapStance, MapMarch, error) {
		v, tick, order, cadence, affect, advance, attack, grab, stance, march, err := okOpener(t)()
		v.SetMissionCutscene(20)
		return v, tick, order, cadence, affect, advance, attack, grab, stance, march, err
	}
	a.flow.advance = func(actions ...NoticeAction) (NoticeDest, string, MapOpener) {
		if actions[0] == NoticeContinue {
			return NoticeStay, "", nil
		}
		return NoticeToMission, "", next
	}
	a.flow.takeNoticeAction(NoticeContinue)
	a.startPendingCutscene()
	if len(source.played) != 1 {
		t.Fatal("Continue played a completion movie")
	}
	a.flow.takeNoticeAction(NoticeVictory)
	a.startPendingCutscene()
	if a.CutsceneName() != "m10/01.smk" {
		t.Fatal("completion selected successor's movie", a.CutsceneName())
	}
	completeEventMovies(t, a)
	if !reflect.DeepEqual(source.played, []string{"start/01.smk", "m10/01.smk"}) || a.Screen() != ScreenMap {
		t.Fatalf("later mission played early: %v", source.played)
	}
	a.startPendingCutscene()
	if len(source.played) != 2 {
		t.Fatal("same completion replayed")
	}
}

// A new game whose first mission waits behind the world map plays its opening
// movie once, before the map, whether it ends, is skipped or is not there.
func TestCutsceneOfANewGamePrecedesItsWorldMap(t *testing.T) {
	for _, how := range []string{"ends", "skipped", "absent"} {
		t.Run(how, func(t *testing.T) {
			a := newTestApp(t, appRows(1), okLoader(t))
			source := &eventMovies{present: map[string]bool{"start/01.smk": how != "absent", "m10/01.smk": true}}
			a.SetCutscenes(source)
			town := &fakeWorldMapTown{}
			a.flow.town = town
			a.flow.setScreen(ScreenChargen)
			if err := a.OpenMission(func() (*Viewer, MapTick, MapOrder, MapCadence, MapAffect, MapAdvance, MapAttack, MapGrab, MapStance, MapMarch, error) {
				return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil
			}); err != nil {
				t.Fatal(err)
			}
			want := []string{"start/01.smk"}
			if how == "absent" {
				want = nil
			} else {
				if a.CutsceneName() != want[0] || town.ticks != 0 {
					t.Fatalf("movie %q after %d map ticks, want the opening movie first", a.CutsceneName(), town.ticks)
				}
				if next, _ := a.musicRequest(); next.scene != MusicSilent {
					t.Fatal("the map's music plays under the movie")
				}
			}
			if how == "skipped" {
				a.step(appInput{Escape: true}, time.Now())
			}
			completeEventMovies(t, a)
			if a.Screen() != ScreenTown || town.backed || town.chooses != 0 {
				t.Fatalf("after the movie: screen %v, left %t, continued %d", a.Screen(), town.backed, town.chooses)
			}
			a.flow.applyTownAction(TownAction{Open: func() (*Viewer, MapTick, MapOrder, MapCadence, MapAffect, MapAdvance, MapAttack, MapGrab, MapStance, MapMarch, error) {
				v, tick, order, cadence, affect, advance, attack, grab, stance, march, err := okOpener(t)()
				v.SetMissionCutscene(10)
				return v, tick, order, cadence, affect, advance, attack, grab, stance, march, err
			}})
			a.startPendingCutscene()
			if a.Screen() != ScreenMap || !reflect.DeepEqual(source.played, want) {
				t.Fatalf("the mission opened on %v after movies %v, want %v", a.Screen(), source.played, want)
			}
		})
	}
}

func TestCutsceneCompletionSurvivesTownAndEndingViewerTeardown(t *testing.T) {
	t.Run("load final victory", func(t *testing.T) {
		a, music, _ := loadMusicApp(t, func(string) (MapOpener, bool, error) {
			return func() (*Viewer, MapTick, MapOrder, MapCadence, MapAffect, MapAdvance, MapAttack, MapGrab, MapStance, MapMarch, error) {
				v, tick, order, cadence, affect, _, attack, grab, stance, march, err := okOpener(t)()
				v.SetFont(chargenTestFont())
				v.SetMissionCutscene(20)
				v.SetNotice("Victory", NoticeSuccess)
				v.AnswerNoticeAtOnce()
				advance := func(...NoticeAction) (NoticeDest, string, MapOpener) { return NoticeToEnding, "", nil }
				return v, tick, order, cadence, affect, advance, attack, grab, stance, march, err
			}, false, nil
		})
		a.SetCredits(func() CreditsView { return CreditsView{Lines: []string{"Credits"}} })
		a.SetCampaignEnding(func() (EndingView, bool) { return EndingView{}, true })
		movies := &eventMovies{present: map[string]bool{"m20/01.smk": true}}
		a.SetCutscenes(movies)
		a.flow.openLoad(ScreenMenu)
		before := len(music.loads)
		if err := a.HeadlessKey("enter"); err != nil || a.Screen() != ScreenCutscene || len(music.loads) != before {
			t.Fatal("loaded ending before the film", err, a.Screen(), music.loads[before:])
		}
		completeEventMovies(t, a)
		if a.Screen() != ScreenCredits || !reflect.DeepEqual(movies.played, []string{"m20/01.smk"}) ||
			!reflect.DeepEqual(music.loads[before:], []string{"inn_ssi.wav"}) {
			t.Fatal("loaded ending after the film", a.Screen(), movies.played, music.loads[before:])
		}
	})
	for _, dest := range []NoticeDest{NoticeToTown, NoticeToEnding, NoticeToMapList} {
		t.Run(fmt.Sprint(dest), func(t *testing.T) {
			a := newTestApp(t, appRows(1), okLoader(t))
			source := &eventMovies{present: map[string]bool{"m20/01.smk": true}}
			a.SetCutscenes(source)
			if err := a.OpenMission(okOpener(t)); err != nil {
				t.Fatal(err)
			}
			a.flow.viewer.SetMissionCutscene(20)
			a.flow.advance = func(...NoticeAction) (NoticeDest, string, MapOpener) { return dest, "", nil }
			a.flow.takeNoticeAction(NoticeVictory)
			a.startPendingCutscene()
			if a.CutsceneName() != "m20/01.smk" {
				t.Fatal("teardown lost completed mission", dest, a.CutsceneName())
			}
			completeEventMovies(t, a)
			a.startPendingCutscene()
			if len(source.played) != 1 {
				t.Fatal("completion replayed")
			}
		})
	}
}
