package game

import (
	"encoding/binary"
	"reflect"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func TestCurrentConsumedCorpseZeroIDSAVAndMissingBinding(t *testing.T) {
	for _, tc := range []struct {
		bound bool
		maxHP int32
		owner uint32
	}{{false, 29, sim.SelfSlot}, {true, 29, sim.SelfSlot}, {false, 1, sim.SelfSlot}, {true, 1, 2}} {
		f, snapshot, base := partialCurrentGraph(t)
		spells := make(dbCollection, 26)
		for i := 1; i < len(spells); i++ {
			spells[i] = dbEntry{name: "synthetic spell", params: make([]int32, 19)}
		}
		p := spells[25].params
		p[1], p[4], p[6], p[8] = 2, 1, 4, 1
		f.Table.Spells = spells
		body := sim.Entity{ID: 0, X: 15, Y: 15, HP: -12, MaxHP: tc.maxHP, Decay: sim.DecayBones, Owner: sim.SelfSlot, TypeID: 1, TokenSize: 1, DyingTime: 200}
		body.Defence = 72
		body.NativeBasis = sim.NativeActorBasis{BasePresent: true, BaseKnown: 1 << 22, ModifierPresent: true, ModifierKnown: 1 << 40, BodyPresent: true, BodyKnown: true, Body: 17}
		body.NativeBasis.Base[22], body.NativeBasis.Modifier[40] = 23, 29
		mage := sim.Entity{ID: 41, X: 14, Y: 15, HP: 40, MaxHP: 40, Owner: tc.owner, TypeID: 1, TokenSize: 1, ScanRange: 10, Mana: 100, MaxMana: 100, Mind: 40, KnownSpells: 1 << 25}
		ghost := sim.GhostTemplate{Class: 1, TypeID: 1, Domain: sim.DomainGhost, Speed: 1, TokenSize: 1, DyingTime: 12}
		w, err := sim.NewSummoningWorld(9, base.Bounds(), sim.ModeCanonical, sim.Terrain{}, []sim.Entity{body, mage}, consumedCorpseScript(t, 0),
			sim.Relations{}, nil, nil, mapload.SpellRules(f.Table), ghost)
		if err != nil {
			t.Fatal(err)
		}
		snapshot.SavedDocument = nil
		snapshot.CurrentPartyIDs, snapshot.CurrentRoster = nil, nil
		snapshot.Residue.VisualIdentities, snapshot.Residue.VisualNext = nil, 0
		snapshot.ghost = &ghost
		if tc.bound {
			snapshot.SavedDocument, err = f.materializeCurrentWorld(snapshot, w)
			if err != nil {
				t.Fatal(err)
			}
		}
		basis := body.NativeBasis.WithBody(0)
		basis.Base[22], basis.Modifier[40] = 96, 100
		if err := w.RestoreNativeActorBases([]sim.NativeActorBasisRecord{{ID: 0, Basis: basis}}); err != nil {
			t.Fatal(err)
		}
		sim.Step(w, []sim.Command{sim.Cast(41, 0, 25)})
		for range 256 {
			if len(w.CurrentTerminalActors()) != 0 {
				break
			}
			sim.Step(w, nil)
		}
		want := sim.CurrentTerminalActor{ID: 0, Cell: 0x0f0f, HP: -10001, Stage: 5, MaxHP: tc.maxHP, MaxHPPresent: true}
		if got := w.CurrentTerminalActors(); !reflect.DeepEqual(got, []sim.CurrentTerminalActor{want}) {
			t.Fatal("actual cast did not consume ID0", got)
		}
		wantBases := []sim.NativeActorBasisRecord{{ID: 0, Basis: basis}}
		if got := w.RemovedNativeActorBases(); !reflect.DeepEqual(got, wantBases) {
			t.Fatal("actual consumed corpse lost current native basis", got)
		}
		if tc.maxHP == 1 {
			for range 5 {
				sim.Step(w, nil)
			}
		}
		snapshot.World, err = w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.ExportCurrentSave(snapshot, "consumed ID0")
		if err != nil {
			t.Fatal(err)
		}
		// The World keeps the body of a departed actor, and a SAVE writes his
		// record from it.
		consumedCorpseTuple(t, raw, want, true)
		cold := coldCurrentScript(t, f, raw)
		if got := cold.live.world.RemovedNativeActorBases(); !reflect.DeepEqual(got, wantBases) {
			t.Fatal("cold SAV lost consumed current native basis", got)
		}
		if got := cold.live.world.CurrentTerminalActors(); !reflect.DeepEqual(got, []sim.CurrentTerminalActor{want}) {
			t.Fatal("raw SAV lost consumed zero-ID tuple", got)
		}
		if tc.maxHP == 1 {
			g, ok := w.Entity(42)
			loaded, present := cold.live.world.Entity(42)
			if !ok || !present || !g.Dying() || !loaded.Dying() || loaded.Dwell != g.Dwell ||
				loaded.HP != 0 || loaded.MaxHP != 0 || loaded.Defence != 36 || loaded.Defence != g.Defence {
				t.Fatalf("falling Ghost after LOAD: present %t, HP %d/%d, stage %d, dwell %d want %d",
					present, loaded.HP, loaded.MaxHP, loaded.Decay, loaded.Dwell, g.Dwell)
			}
			for range g.Dwell - 1 {
				sim.Step(cold.live.world, nil)
			}
			if last, ok := cold.live.world.Entity(42); !ok || last.Dwell != 1 {
				t.Fatal("loaded Ghost left before the last tick")
			}
			// The teardown is the pass after the count runs out (MOVE-133).
			sim.Step(cold.live.world, nil)
			if last, ok := cold.live.world.Entity(42); !ok || last.Dwell != 0 {
				t.Fatal("loaded Ghost left on the pass its count ran out")
			}
			sim.Step(cold.live.world, nil)
			if _, present := cold.live.world.Entity(42); present {
				t.Fatal("loaded Ghost outlived its count")
			}
		}
		for range 256 {
			cold.live.tick()
		}
		if cold.live.world.ScriptRegister(0) != -10001 || cold.live.world.ScriptRegister(1) != 0 || cold.live.world.Script().Checks()[0].Unit != 0 || !cold.live.world.Script().Checks()[0].HasUnit {
			t.Fatal("zero-ID script binding was lost")
		}
		next := bindingOrderSave(t, cold, "zero consumed resave")
		consumedCorpseTuple(t, next, want, true)
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		a, err := readCurrentActions(&doc)
		if err != nil {
			t.Fatal(err)
		}
		if !pureCurrentTerminalActorValue(a.Values[0], 0) {
			t.Fatal("zero terminal acquired live policy")
		}
		if tc.maxHP == 1 {
			record := generatedActorRecord(t, &doc, 42)
			// The Ghost stands on guard in a Group of its own from its raise.
			for field, want := range map[string]uint32{"U50": 0xb, "U54": 0} {
				raw, err := savedActorRaw(record, field, 4)
				if err != nil || binary.LittleEndian.Uint32(raw) != want {
					t.Errorf("falling Ghost %s = %x, want %x: %v", field, raw, want, err)
				}
			}
		}
	}
}
