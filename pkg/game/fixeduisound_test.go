package game

import (
	"reflect"
	"testing"

	"againrom/pkg/audio"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type fixedUISoundPlayer struct{ slots []int }

func (p *fixedUISoundPlayer) Play(s audio.Sample, _ audio.Placement) {
	p.slots = append(p.slots, int(s.PCM[0]))
}

func (p *fixedUISoundPlayer) RequestSample(s audio.Sample, request audio.Request) audio.Voice {
	p.Play(s, request.Placement)
	return nil
}

type fixedUISoundBank map[int]audio.Sample

func (b fixedUISoundBank) Sample(slot int) (audio.Sample, bool) {
	s, ok := b[slot]
	return s, ok
}

func TestOutcomeChildCreationPlaysCompleteAndFailedSelectorsOnce(t *testing.T) {
	for _, last := range []bool{false, true} {
		f := currentPoolFixtureFront(t)
		c := f.Campaign.Value()
		c.Last = map[int]bool{10: last}
		f.Campaign = resolved(c, nil)
		p := &fixedUISoundPlayer{}
		slot := int(ui.UISoundMissionComplete)
		f.SoundPlayer = p
		f.SoundBank = &SoundBank{cache: map[int]soundCacheEntry{
			slot: {sample: audio.Sample{Rate: audio.DeviceRate, PCM: []int16{int16(slot)}}, ok: true},
		}}
		open, town, err := f.RestoreOriginal(savedOutcome(t, 1, 0, 0))
		if err != nil || town || open == nil || len(p.slots) != 0 {
			t.Fatalf("prepare won mission: last=%v town=%v sounds=%v err=%v", last, town, p.slots, err)
		}
		if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
			t.Fatal(err)
		}
		var want []int
		if !last {
			want = []int{slot}
		}
		if !reflect.DeepEqual(p.slots, want) {
			t.Fatalf("loaded win: last=%v sounds=%v, want %v", last, p.slots, want)
		}
	}
	for _, tc := range []struct {
		name    string
		outcome sim.Outcome
		slot    int
		kind    ui.NoticeKind
	}{
		{"completed", sim.OutcomeWon, int(ui.UISoundMissionComplete), ui.NoticeSuccess},
		{"failed", sim.OutcomeLost, int(ui.UISoundMissionFailed), ui.NoticeFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &fixedUISoundPlayer{}
			bank := fixedUISoundBank{
				tc.slot: {Rate: audio.DeviceRate, PCM: []int16{int16(tc.slot)}},
			}
			v := &ui.Viewer{}
			v.SetAudio(p, bank)
			mw := &mapWorld{view: v, mission: &missionNotices{outcome: tc.outcome}}

			mw.showOutcome()

			if got, want := p.slots, []int{tc.slot}; !reflect.DeepEqual(got, want) {
				t.Fatalf("played slots = %v, want %v", got, want)
			}
			if !mw.mission.outcomeShown || !mw.mission.open || mw.mission.kind != tc.kind {
				t.Fatalf("outcome child state = open:%v shown:%v kind:%v", mw.mission.open, mw.mission.outcomeShown, mw.mission.kind)
			}
		})
	}
}
