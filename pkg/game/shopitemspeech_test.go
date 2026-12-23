package game

import (
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/sim"
)

// shopItemSpeech names one recording: the first described effect's, then the
// spell's, then one drawn class/row part. Effects 12 to 26 and 32 name none
// (ITEM-SOUND-183).
func TestShopItemSpeechNamesOneRecording(t *testing.T) {
	draw := func(v int) func(int) int { return func(int) int { return v } }
	effect := func(kind uint8, operand uint32) sim.ItemEffect { return sim.ItemEffect{Kind: kind, Operand: operand} }
	for _, tc := range []struct {
		effects []sim.ItemEffect
		draw    int
		want    string
	}{
		{nil, 0, "s01i02p1"},
		{nil, 2, "s01i02p3"},
		{[]sim.ItemEffect{effect(3, 1)}, 0, "effects/03"},
		{[]sim.ItemEffect{effect(12, 1), effect(32, 1), effect(33, 0)}, 0, "effects/33"},
		{[]sim.ItemEffect{effect(12, 1), effect(26, 1)}, 1, "s01i02p2"},
		{[]sim.ItemEffect{effect(42, 7), effect(37, 1)}, 0, "effects/37"},
		{[]sim.ItemEffect{effect(42, 7)}, 0, "books/07"},
		{[]sim.ItemEffect{effect(41, 7)}, 0, "s01i02p1"},
	} {
		item := ShopItem{Code: 0x0102, Count: 1, Effects: tc.effects}
		if got, want := shopItemSpeech(item, firstShopSpeech, draw(tc.draw)), "speech/shop/"+tc.want+".wav"; got != want {
			t.Errorf("effects %v, draw %d named %q, want %q", tc.effects, tc.draw, got, want)
		}
	}
}

// A merchant stack with three recorded parts, moved onto the table through
// App, speaks one part and nothing after it completes. Loss control: the same
// screen given the three parts as one queued request, the request each
// selection made before, plays all three.
func TestShopMerchantSpeaksOneLinePerSelection(t *testing.T) {
	f, app, s, r := shopCommentFixture(t)
	f.SpeechBank = responseBank(t, []synth.File{
		{Path: "shop/s01i02p1.wav", Data: speechWAV(1001)},
		{Path: "shop/s01i02p2.wav", Data: speechWAV(1002)},
		{Path: "shop/s01i02p3.wav", Data: speechWAV(1003)},
	})
	f.ShopRandom = func(int) int { return 1 }
	point := shopPointer(t, app)
	drain := func() {
		t.Helper()
		for n := 0; n < 8; n++ {
			for _, v := range r.voices {
				v.playing = false
			}
			if err := app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
	}

	point("shelf", 0, "press", "release")
	drain()
	if len(r.samples) != 1 || r.samples[0].PCM[0] != 1002 {
		t.Fatalf("one selection played %d recording(s); want one, the drawn second part", len(r.samples))
	}

	before := len(r.samples)
	s.startTownResponse([]string{"speech/shop/s01i02p1.wav", "speech/shop/s01i02p2.wav", "speech/shop/s01i02p3.wav"})
	drain()
	if got := len(r.samples) - before; got != 3 {
		t.Fatalf("loss control: the three-part request played %d recording(s), want 3", got)
	}
}
