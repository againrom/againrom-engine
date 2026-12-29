package game

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/base"
)

// Each kind's files, error text and kept copies, pinned as literals.
func TestOwnedSlotWriterBytesPerKind(t *testing.T) {
	raw := quickFixtureRaw(t)
	second := secondTownSave(t)
	for _, k := range []ownedSlotKind{testQuickKind, timedSlots.forGame(base.GameROM2)} {
		store := SaveStore{Dir: t.TempDir()}
		own, foreign := raw, second
		if k.game == base.GameROM2 {
			own, foreign = second, raw
		}
		if err := k.write(store, nil, 0, 1, foreign, nil, ownedSlot{}); err != nil {
			t.Fatal(err)
		}
		picked := k.scan(store.Dir)[0]
		if picked.sequence != 1 {
			t.Fatal("foreign pair did not match its record")
		}
		if err := k.write(store, nil, 0, 2, own, nil, picked); err != nil {
			t.Fatal(err)
		}
		copyName := string(k.slotBase(0)) + " 2" + picked.ext
		if got, err := store.Read(copyName); err != nil || !bytes.Equal(got, foreign) {
			t.Fatalf("lost foreign save %s: %v", copyName, err)
		}
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(raw))
	for _, kind := range []struct {
		name, base, ext, tag string
		write                func(SaveStore, int, uint64) error
	}{
		{"quick", "rom1-quick-save", ".quick-owner", "againrom-quick-sav", func(s SaveStore, slot int, seq uint64) error {
			return writeQuickSave(s, nil, slot, seq, raw, nil)
		}},
		{"timed", "rom1-timed-autosave", ".timed-owner", "againrom-timed-sav", func(s SaveStore, slot int, seq uint64) error {
			return writeTimedSave(s, nil, slot, seq, raw, nil)
		}},
	} {
		t.Run(kind.name, func(t *testing.T) {
			store := SaveStore{Dir: t.TempDir()}
			if err := kind.write(store, 1, 7); err != nil {
				t.Fatal(err)
			}
			if err := kind.write(store, 1, 9); err != nil {
				t.Fatal("rotation over an owned pair:", err)
			}
			entries, err := os.ReadDir(store.Dir)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, e := range entries {
				names = append(names, e.Name())
			}
			wantNames := []string{kind.base + "-2" + kind.ext, kind.base + "-2.sav"}
			slices.Sort(wantNames)
			if !slices.Equal(names, wantNames) {
				t.Fatalf("files %q, want %q", names, wantNames)
			}
			if got, err := os.ReadFile(filepath.Join(store.Dir, kind.base+"-2.sav")); err != nil || !bytes.Equal(got, raw) {
				t.Fatal("SAV bytes differ from the input", err)
			}
			wantOwner := `{"Kind":"` + kind.tag + `","Slot":1,"Sequence":9,"SHA256":"` + sum + `"}`
			if got, err := os.ReadFile(filepath.Join(store.Dir, kind.base+"-2"+kind.ext)); err != nil || string(got) != wantOwner {
				t.Fatalf("owner %q, want %q (%v)", got, wantOwner, err)
			}

			if err := kind.write(store, 1, 9); err == nil || err.Error() != kind.name+" slot changed after rotation selection" {
				t.Fatalf("stale sequence: %v", err)
			}
			if err := os.WriteFile(filepath.Join(store.Dir, kind.base+"-3.sav"), []byte("foreign"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := kind.write(store, 2, 10); err != nil {
				t.Fatalf("unowned slot: %v", err)
			}
			if err := os.WriteFile(filepath.Join(store.Dir, kind.base+"-3"+kind.ext), []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := kind.write(store, 2, 11); err != nil {
				t.Fatalf("foreign owner: %v", err)
			}
			for name, want := range map[string]string{"-3 2.sav": "foreign", "-3 3.sav": string(raw), "-3 3" + kind.ext: "{}"} {
				if got, err := os.ReadFile(filepath.Join(store.Dir, kind.base+name)); err != nil || string(got) != want {
					t.Fatalf("copy %s: %v", name, err)
				}
			}
		})
	}
}

type (
	quickSaveOwner = ownedSlotRecord
	timedSaveOwner = ownedSlotRecord
)

var (
	testQuickKind = quickSlots.forGame(base.GameROM1)
	testTimedKind = timedSlots.forGame(base.GameROM1)
)

func quickSaveBase(slot int) validatedSaveName { return testQuickKind.slotBase(slot) }
func timedSaveBase(slot int) validatedSaveName { return testTimedKind.slotBase(slot) }

func secondQuickSaveBase(slot int) validatedSaveName {
	return quickSlots.forGame(base.GameROM2).slotBase(slot)
}

func secondTimedSaveBase(slot int) validatedSaveName {
	return timedSlots.forGame(base.GameROM2).slotBase(slot)
}

func validateQuickSavePair(slot int, raw, owner []byte) (uint64, error) {
	return testQuickKind.validatePair(slot, raw, owner)
}

func validateTimedSavePair(slot int, raw, owner []byte) (uint64, error) {
	return testTimedKind.validatePair(slot, raw, owner)
}

func writeQuickSave(store SaveStore, fences []string, slot int, sequence uint64, raw []byte, files namedSaveFileOps) error {
	return testQuickKind.write(store, fences, slot, sequence, raw, files, testQuickKind.scan(store.Dir)[slot])
}

func writeTimedSave(store SaveStore, fences []string, slot int, sequence uint64, raw []byte, files namedSaveFileOps) error {
	return testTimedKind.write(store, fences, slot, sequence, raw, files, testTimedKind.scan(store.Dir)[slot])
}
