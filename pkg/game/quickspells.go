package game

import (
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/formats/sav"
	"againrom/pkg/ui"
)

// AI-SPELLIDENT-286: controller cell/index -> real spell ID. Commands in
// Againrom already carry real IDs, so translation happens only at this boundary.
var originalBookIDs = data.FirstSpellPresentation().BookRows

// Unknown book IDs use the ordinary unbound cell. Current SAV session policy
// retains those custom bindings; ordinary edits to a bound cell take priority.
func quickSpellsToOriginalIndices(slots ui.ShortcutSlots, campaign campaignService) (sav.CityShortcuts, error) {
	indices := sav.CityShortcuts{-1, -1, -1, -1}
	if err := validateQuickSpells(slots); err != nil {
		return indices, originalCityUnsupportedf("%v", err)
	}
	layout := campaign.shortcutLayout()
	if !layout.HasCells() {
		return indices, nil
	}
	for i := range indices {
		indices[i] = originalCell(slots[layout.CellSlot(i)].Spell)
	}
	return indices, nil
}

func originalCell(spell uint32) int32 { return int32(bookSlotOf(spell, originalBookIDs)) }

// bookSlotOf is the book slot of spell in rows, -1 when it has none.
func bookSlotOf(spell uint32, rows []uint16) int {
	if spell == 0 {
		return -1
	}
	return slices.IndexFunc(rows, func(id uint16) bool { return uint32(id) == spell })
}

func shortcutOriginalCell(bound ui.Shortcut) (int32, error) {
	if err := validateShortcut(0, bound); err != nil {
		return -1, err
	}
	return originalCell(bound.Spell), nil
}

func quickSpellsFromOriginalIndices(indices []int32, layout ui.ShortcutLayout) (ui.ShortcutSlots, error) {
	var slots ui.ShortcutSlots
	if len(indices) != len(sav.CityShortcuts{}) {
		return slots, fmt.Errorf("original quick spells: got %d slots, want four", len(indices))
	}
	for i, index := range indices {
		if index == -1 {
			continue
		}
		if index < 0 || index >= int32(len(originalBookIDs)) {
			return ui.ShortcutSlots{}, fmt.Errorf("original quick spells: slot %d index %d outside -1 or 0..23", i, index)
		}
		if layout.HasCells() {
			slots[layout.CellSlot(i)].Spell = uint32(originalBookIDs[index])
		}
	}
	if err := validateQuickSpells(slots); err != nil {
		return ui.ShortcutSlots{}, fmt.Errorf("original quick spells: %w", err)
	}
	return slots, nil
}

// Missing legacy records default empty. Present but malformed records refuse
// the whole load, before either the town or mission adoption boundary. The
// bounded policy is ours; malformed original runtime behaviour is Unknown.
func originalQuickSpells(file *sav.File) (ui.ShortcutSlots, error) {
	return fileQuickSpells(file, firstCampaignRules{}, 0)
}

// loadedShortcutLayout is the row a file's cells load into in campaign's play;
// a row without cells under the older slot numbering (0) loads the older row.
func loadedShortcutLayout(campaign campaignService, numbering uint8) ui.ShortcutLayout {
	layout := campaign.shortcutLayout()
	if !layout.HasCells() && numbering == 0 {
		return ui.OlderSecondShortcutLayout
	}
	return layout
}

// fileQuickSpells reads the file's shortcut cells into the loaded row. A row
// without cells admits an empty array as no binding (DIV-4154).
func fileQuickSpells(file *sav.File, campaign campaignService, numbering uint8) (ui.ShortcutSlots, error) {
	value, present, err := file.StateLeaves().ReadLeaf("/SpellBook/Shortcuts")
	var leaf quickSpellLeaf
	if err == nil && present {
		leaf = quickSpellLeaf{present: true, ints: value.Ints, shapeOK: !value.Dir && value.Type == reg.TypeIntArray}
	}
	return readQuickSpells(leaf, err, nil, !campaign.shortcutLayout().HasCells(), loadedShortcutLayout(campaign, numbering))
}

func quickSpellsFromState(state sav.DocumentStateData, layout ui.ShortcutLayout) (ui.ShortcutSlots, error) {
	value, present, err := state.ReadLeaf("/SpellBook/Shortcuts")
	var leaf quickSpellLeaf
	if err == nil && present {
		leaf = quickSpellLeaf{present: true, shapeOK: value.Kind == 6 && len(value.Bytes) == 16}
		for i := 0; leaf.shapeOK && i < 4; i++ {
			leaf.ints = append(leaf.ints, int32(binary.LittleEndian.Uint32(value.Bytes[4*i:])))
		}
	}
	return readQuickSpells(leaf, err, fmt.Errorf("original city quick spells: missing source record"), false, layout)
}

// quickSpellLeaf is the shortcut leaf as a store kept it, in the spell
// indices of the original: whether the record is there and whether it has the
// stored shape of a spell index array.
type quickSpellLeaf struct {
	present, shapeOK bool
	ints             []int32
}

// readQuickSpells is the one reader of the shortcut leaf. A missing record
// gives empty slots, or the error missing when that is set; an empty array
// is no binding when emptyIsNone.
func readQuickSpells(leaf quickSpellLeaf, err, missing error, emptyIsNone bool, layout ui.ShortcutLayout) (ui.ShortcutSlots, error) {
	if err != nil {
		return ui.ShortcutSlots{}, err
	}
	if !leaf.present {
		return ui.ShortcutSlots{}, missing
	}
	if !leaf.shapeOK {
		return ui.ShortcutSlots{}, fmt.Errorf("original quick spells: invalid source shape")
	}
	if len(leaf.ints) == 0 && emptyIsNone {
		return ui.ShortcutSlots{}, nil
	}
	return quickSpellsFromOriginalIndices(leaf.ints, layout)
}

func writeQuickSpellLeaf(doc *sav.DocumentData, shortcuts sav.CityShortcuts) {
	_, _ = patchStateLeaf(doc.State.RootKind, doc.State.DirectoryRecords, doc.State.ValueRecords, "/SpellBook/Shortcuts", func(v *sav.CityStateValueData) error {
		cells := shortcuts[:]
		v.Bytes = make([]byte, 4*len(cells))
		for j, index := range cells {
			binary.LittleEndian.PutUint32(v.Bytes[j*4:], uint32(index))
		}
		return nil
	})
}

func originalCityQuickSpells(document *sav.CityProvenance, layout ui.ShortcutLayout) (ui.ShortcutSlots, error) {
	data := document.Data().State
	return quickSpellsFromState(sav.DocumentStateData{RootKind: data.RootKind, DirectoryRecords: data.DirectoryRecords, ValueRecords: data.ValueRecords}, layout)
}

// Native snapshots carry real uint16 spell IDs, not original signed indices.
// Unknown-to-this-install IDs remain bound but unavailable, preserving custom
// catalogs. The producer moves duplicates, so malformed native duplicates fail.
func validateQuickSpells(slots ui.ShortcutSlots) error {
	for i, id := range slots {
		if err := validateShortcut(i, id); err != nil {
			return err
		}
		if id == (ui.Shortcut{}) {
			continue
		}
		for j := 0; j < i; j++ {
			if slots[j] == id {
				return fmt.Errorf("quick spell %s duplicates %s", ui.ShortcutKeyName(i), ui.ShortcutKeyName(j))
			}
		}
	}
	return nil
}

func validateShortcut(slot int, id ui.Shortcut) error {
	if id.Spell > 65535 || len(id.Item) > 65536 || id.Spell != 0 && id.Item != "" {
		return fmt.Errorf("shortcut %s has invalid content %v", ui.ShortcutKeyName(slot), id)
	}
	return nil
}
