package game

import (
	"strings"
	"testing"

	"againrom/pkg/audio"
	"againrom/pkg/random"
)

// TestReleaseSecondGameSelectionOfIglezRequestsHisRecording drives the second
// game's Kaarg inn talk that joins Iglez, opens mission 30, and clicks Iglez on
// the map: the selection reply asks the installed sound bank for one recording
// under characters/igles/select/ and plays that recording's decoded PCM.
func TestReleaseSecondGameSelectionOfIglezRequestsHisRecording(t *testing.T) {
	f, app, _ := secondIglezJoins(t)
	script := &scriptedDraw{}
	previous := newViewerVoiceDraw
	newViewerVoiceDraw = func(*random.Stream) voiceDraw { return script.draw }
	t.Cleanup(func() { newViewerVoiceDraw = previous })
	voices := &acknowledgmentRecorder{}
	observed := &commandVoiceObserver{Player: voices}
	f.speech.player = observed
	secondLaterChoose(t, app, "EXIT", "GATES")
	secondLaterEnter(t, f, app, 30)
	if f.liveMission != 30 {
		t.Fatalf("opened mission %d, want 30", f.liveMission)
	}
	var iglez uint32
	for _, id := range f.live.mission.ids {
		if e, ok := f.live.world.Entity(id); ok && f.live.voiceBank(e) == "characters/igles" {
			iglez = uint32(id)
		}
	}
	if iglez == 0 {
		t.Fatal("mission 30 carries no unit voiced as Iglez")
	}
	want := "characters/igles/select/1.wav"
	installed, ok := f.SoundBank.namedSample(want)
	if !ok || len(installed.PCM) == 0 {
		t.Fatalf("%s absent or undecodable from the install", want)
	}
	script.set(0)
	mark, asked := len(voices.samples), len(observed.requests)
	if err := app.HeadlessSelectEntity(iglez); err != nil {
		t.Fatal(err)
	}
	expectReply(t, "selecting Iglez", voices, mark, map[string]audio.Sample{want: installed}, want)
	requests := observed.requests[asked:]
	if len(requests) != 1 || requests[0].Source != "unit-selection" || !strings.HasPrefix(requests[0].Selector, "voice:characters/igles/select/") {
		t.Fatalf("selecting Iglez requested %+v, want one unit-selection voice under characters/igles/select/", requests)
	}
}
