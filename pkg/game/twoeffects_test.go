package game

import (
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// A save that holds two effects of one spell on one actor loads both: each
// runs and ends by its own counter, a second SAVE and LOAD keeps the two, and
// a new cast refreshes the first of them.
func TestTwoSavedEffectsOfOneSpellBothRunAndSave(t *testing.T) {
	for _, shortFirst := range []bool{false, true} {
		source := currentEffectFront(t, 20)
		_, doc, _ := saveCurrentEffect(t, source)
		long := source.live.world.ActiveEffects()[0]
		short := sim.ActiveEffect{Target: long.Target, Spell: long.Spell, Kind: long.Kind, Mode: long.Mode, Magnitude: 7, Remaining: 30}
		record, err := newEffectAttachment(rules.SpellGameFirst, short)
		if err != nil {
			t.Fatal(err)
		}
		held := archiveIndex(slices.IndexFunc(doc.Objects, func(r sav.DocumentRecordData) bool {
			spell, err := savedStructureValue(&r, "E0C")
			return r.Class == "Effect" && err == nil && spell == uint32(long.Spell)
		}) + 1)
		doc.Objects = append(doc.Objects, record)
		pair := []archiveIndex{held, archiveIndex(len(doc.Objects))}
		want := []uint16{long.Remaining, short.Remaining}
		if shortFirst {
			slices.Reverse(pair)
			slices.Reverse(want)
		}
		for i := range doc.Objects {
			if refs, ok := savedObjectRefs(&doc.Objects[i], "Effects"); ok && slices.Contains(refs, held) {
				savedObjectSetRefs(&doc.Objects[i], "Effects", pair, true)
			}
		}
		if doc, _, err = sav.RetireDocumentData(doc, nil); err != nil {
			t.Fatal(err)
		}
		first, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		left := func(w *sim.World) (out []uint16) {
			for _, e := range w.ActiveEffects() {
				out = append(out, e.Remaining)
			}
			return out
		}
		f := openCurrentEffectSave(t, source, first)
		if got := left(f.live.world); !slices.Equal(got, want) {
			t.Fatalf("LOAD runs the counters %v, want %v", got, want)
		}
		raw, _, _ := saveCurrentEffect(t, f)
		cold := openCurrentEffectSave(t, f, raw)
		assertCurrentWorldEqual(t, f.live.world, cold.live.world, "LOAD of the pair")
		for range short.Remaining {
			if n := len(cold.live.world.ActiveEffects()); n != 2 {
				t.Fatalf("%d effects run before the shorter one ends, want 2", n)
			}
			sim.Step(f.live.world, nil)
			sim.Step(cold.live.world, nil)
			assertCurrentWorldEqual(t, f.live.world, cold.live.world, "the pair in play")
		}
		if got := left(cold.live.world); !slices.Equal(got, []uint16{long.Remaining - short.Remaining}) {
			t.Fatalf("after the shorter effect the counters are %v", got)
		}
		raw, _, _ = saveCurrentEffect(t, cold)
		assertCurrentWorldEqual(t, cold.live.world, openCurrentEffectSave(t, cold, raw).live.world, "LOAD of the one left")

		again := openCurrentEffectSave(t, source, first).live.world
		sim.Step(again, []sim.Command{sim.Cast(1, long.Target, sim.SpellID(long.Spell))})
		refreshed := false
		for tick := 0; tick < 25 && !refreshed; tick++ {
			prior := left(again)
			sim.Step(again, nil)
			got := left(again)
			if len(got) != 2 || got[1] != prior[1]-1 {
				t.Fatalf("a new cast turned the counters %v into %v, want the first refreshed", prior, got)
			}
			refreshed = got[0] > prior[0]
		}
		if !refreshed {
			t.Fatal("the new cast refreshed nothing")
		}
	}
}
