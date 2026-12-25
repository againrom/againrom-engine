package ui

import (
	"slices"
	"testing"

	"againrom/pkg/random"
)

func TestMusic1189SequentialPlayStopAndRandomOrder(t *testing.T) {
	source, device := &recordingMusicSource{}, &recordingMusicDevice{}
	m := NewMusicController(firstMusic, source, device, random.NewStream(1189))
	m.SetPreferences(MusicPreferences{Enabled: true})
	m.SetScene(MusicMission, false)
	tracks := firstMusic.sceneTracks(MusicMission, false)
	start := random.NewStream(1189).Raw() % len(tracks)
	if !slices.Equal(m.Candidates(), tracks) || m.Playing() != tracks[start] {
		t.Fatal("sequential bank/start", m.Candidates(), m.Playing())
	}
	if !m.Play(3) || m.Playing() != "B03.wav" {
		t.Fatal("selected track not playing")
	}
	before := len(source.loads)
	if !m.Play(3) || len(source.loads) != before {
		t.Fatal("same track restarted")
	}
	m.SetPreferences(MusicPreferences{Enabled: true, RandomOrder: true})
	if len(source.loads) != before || m.Playing() != "B03.wav" {
		t.Fatal("order change restarted track")
	}
	m.SetPreferences(MusicPreferences{})
	m.SetScene(MusicMission, false)
	device.ended = true
	m.Update()
	m.SetScene(MusicTown, false)
	if m.Playing() != "" || len(source.loads) != before {
		t.Fatal("stopped music resumed through scene/update")
	}
	m.SetPreferences(MusicPreferences{Enabled: true})
	if len(source.loads) != before {
		t.Fatal("enabling raced selected Play")
	}
	if !m.Play(0) || m.Playing() != "town.wav" {
		t.Fatal("Play cannot resume in new context")
	}
	m.SetScene(MusicMission, false)
	if !slices.Equal(m.Candidates(), tracks) {
		t.Fatalf("mission list order = %v, want %v", m.Candidates(), tracks)
	}
	started := m.Playing()
	at := slices.Index(tracks, started)
	if at < 0 {
		t.Fatalf("mission list started %q, not a candidate", started)
	}
	device.ended = true
	m.Update()
	if want := tracks[(at+1)%len(tracks)]; m.Playing() != want {
		t.Fatalf("sequential EOF played %q, want %q after %q", m.Playing(), want, started)
	}
	if m.Play(-1) || m.Play(12) {
		t.Fatal("invalid list index played")
	}
}

func TestMusic1189MissingManualSelectionDoesNotPlayAnotherTrack(t *testing.T) {
	source := &recordingMusicSource{missing: map[string]bool{"B03.wav": true}}
	m := NewMusicController(firstMusic, source, &recordingMusicDevice{}, random.NewStream(1189))
	m.SetPreferences(MusicPreferences{Enabled: true})
	m.SetScene(MusicMission, false)
	if m.Play(3) || m.Playing() != "" || source.loads[len(source.loads)-1] != "B03.wav" {
		t.Fatal("missing selected track silently substituted another")
	}
}
