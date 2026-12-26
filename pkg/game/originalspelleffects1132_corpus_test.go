package game

import (
	"os"
	"reflect"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/savedclass"
)

func TestSpellEffectCorpusAudit1132(t *testing.T) {
	sessionCorpusAudit(t)
	corpus := os.Getenv("AGAINROM_SAVE_CORPUS")
	if corpus == "" {
		t.Fatal("AGAINROM_SAVE_CORPUS must name gameversions/saves")
	}
	assets := os.Getenv("AGAINROM_ASSETS")
	if assets == "" {
		t.Fatal("AGAINROM_ASSETS must name the explicit lawful install to resume through")
	}
	f, err := NewFrontEnd(assets)
	if err != nil {
		t.Fatalf("NewFrontEnd(%q): %v", assets, err)
	}
	f.SetDeterministicFrames(true)

	total, worlds, cities, unreadable, nonEmpty, mismatches := 0, 0, 0, 0, 0, 0
	nativeFiles, nativeRoots := 0, 0
	walkErr := walkFirstGameSaves(corpus, func(path, rel string) error {
		total++
		t.Run(rel, func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			source, err := sav.Open(raw)
			if err != nil {
				unreadable++
				t.Logf("unreadable, skipped: %v", err)
				return
			}
			if source.World == nil {
				cities++
				t.Log("between-mission save: no SpellEffect list, nothing to compare")
				return
			}
			worlds++
			want, present, err := source.SpellEffects()
			if err != nil || !present {
				t.Fatalf("SpellEffects: present=%v err=%v", present, err)
			}
			if len(want) > 0 {
				nonEmpty++
			}
			document, err := sav.DecodeDocumentData(raw)
			if err != nil {
				t.Fatalf("DecodeDocumentData: %v", err)
			}
			native, err := spellEffectRootsBoundNative(&document)
			if err != nil {
				t.Fatalf("spellEffectRootsBoundNative: %v", err)
			}
			var carried []sav.SpellEffect
			for i, e := range want {
				if !native[i] {
					carried = append(carried, e)
				}
			}
			if len(native) > 0 {
				nativeFiles++
				nativeRoots += len(native)
			}

			loaded, err := sharedOriginalFront(t, raw)
			if err != nil {
				t.Fatalf("RestoreOriginal: %v", err)
			}
			ms := loaded.CurrentMission()
			report := ms.OriginalSaveReport()
			if !report.SpellEffectsApplied {
				t.Fatal("spell effects were not applied")
			}
			if report.SpellEffects != len(want) {
				mismatches++
				t.Errorf("report.SpellEffects = %d, want %d", report.SpellEffects, len(want))
			}

			// The live comparison value is the world's own carried state before
			// any tick: RestoreOriginal advances none. This walk never calls
			// spellEffectConverter/applyOriginalSpellEffects, so a bug shared
			// with the production conversion would not silently pass both this
			// and the byte-level check below. A root the file's current actions
			// bind as a native area or delivery leaves the carried graph.
			live := ms.World.SavedSpellEffects()
			if msg, ok := sameSpellEffectGraphForAudit(carried, live); !ok {
				mismatches++
				t.Errorf("file vs live graph: %s", msg)
			}
			if len(native) > 0 {
				// exportOriginalSpellEffects patches one value per source
				// record and has no SAVE caller. The player's SAVE writes
				// native roots back from their driver; its list must be the
				// file's own.
				s, _, err := loaded.Snapshot(true)
				if err != nil {
					t.Fatalf("Snapshot: %v", err)
				}
				saved, _, err := loaded.playerMissionSave(s, "spell effect audit")
				if err != nil {
					t.Fatalf("SAVE: %v", err)
				}
				written, err := sav.Open(saved)
				if err != nil {
					t.Fatalf("sav.Open (SAVE): %v", err)
				}
				got, present, err := written.SpellEffects()
				if err != nil || !present {
					t.Fatalf("SAVE's SpellEffects: present=%v err=%v", present, err)
				}
				// The base constructor stores 1 in an area effect's +0x41
				// (SAV-1940), and SAVE writes it and the direction 0..7 at +0x4a
				// for a native area; an older Againrom writer stored 0 and the
				// direction in the top three bits.
				for i := range want {
					if native[i] && want[i].Class == savedclass.AreaEffectName {
						want[i].SE41 = 1
						if want[i].AE48[2] > 7 {
							want[i].AE48[2] >>= 5
						}
					}
				}
				if !reflect.DeepEqual(spellEffectsWithoutOffsets(got), spellEffectsWithoutOffsets(want)) {
					mismatches++
					t.Errorf("SAVE wrote %d SpellEffect root(s) unlike the file's %d", len(got), len(want))
				}
				t.Logf("top-level records=%d, %d bound as native effects", len(want), len(native))
				return
			}

			// Native export: write the live state back into a fresh decode of
			// this file's own bytes, then compare the complete body, on
			// TestCellRecordCorpusAudit1131's own Marshal/re-Open precedent.
			// exportOriginalSpellEffects only ever patches scalar bytes inside
			// the SpellEffect list's own span (TestSetSpellEffectsLeavesUnrelatedBytesAlone),
			// so a whole-body comparison against the untouched source is exactly
			// as strong as isolating that span would be.
			target, err := sav.Open(raw)
			if err != nil {
				t.Fatalf("sav.Open (export target): %v", err)
			}
			if err := exportOriginalSpellEffects(target, ms.World); err != nil {
				t.Fatalf("exportOriginalSpellEffects: %v", err)
			}
			written, err := sav.Open(target.Marshal())
			if err != nil {
				t.Fatalf("sav.Open (re-decode written): %v", err)
			}
			if len(written.Body) != len(source.Body) {
				mismatches++
				t.Errorf("native export changed the body length: %d -> %d", len(source.Body), len(written.Body))
			} else {
				diff := 0
				for i := range source.Body {
					if source.Body[i] != written.Body[i] {
						diff++
					}
				}
				if diff > 0 {
					mismatches++
					t.Errorf("native export of the SpellEffect list does not reproduce the source file: %d byte(s) differ", diff)
				}
			}
			t.Logf("top-level records=%d", len(want))
		})
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	t.Logf("audited %d file(s): %d world-half, %d between-mission, %d unreadable, %d non-empty SpellEffect list(s), %d root(s) of %d file(s) bound as native effects, %d mismatching",
		total, worlds, cities, unreadable, nonEmpty, nativeRoots, nativeFiles, mismatches)
}
