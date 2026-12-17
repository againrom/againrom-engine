package game

import (
	"encoding/json"
	"fmt"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// modRegisterStore is the campaign's state of the mods' document registers,
// keyed by the mod that declares them, each list ascending by register id.
// It lives on the Town for one campaign run, as the store of mod globals
// does: a won mission's World gives its mod's registers back, and a fresh
// mission's entry seats them, so a folder carried in a bag keeps its
// entries. A register keeps its ID, Held, Read and Opened; its folder code
// and declared entries come from the mod that plays. The store is replaced
// whole and never edited in place, so a copied Town keeps its own.
type modRegisterStore = modStore[sim.DocumentRegister]

// modRegisters is the town's store; nil for no town.
func (t *Town) modRegisters() modRegisterStore { return registerKind.storeOf(t) }

// registersHoldState reports a register that holds an entry, was read or
// was opened.
func registersHoldState(list []sim.DocumentRegister) bool {
	return slices.ContainsFunc(list, func(r sim.DocumentRegister) bool {
		return len(r.Held) != 0 || len(r.Read) != 0 || r.Opened != 0
	})
}

// modMarkRegister is one register's state in the mod mark.
type modMarkRegister struct {
	ID     int32   `json:"id"`
	Held   []int32 `json:"held,omitempty"`
	Read   []int32 `json:"read,omitempty"`
	Opened int32   `json:"opened,omitempty"`
}

// registerKind is the mod document registers as a modStore kind: a mod's
// list is kept only with its state, and a list that holds no state leaves the
// store as it is.
var registerKind = modKind[sim.DocumentRegister, modMarkRegister]{
	noun:  "registers",
	limit: sim.MaxDocumentRegisters,
	keep: func(list []sim.DocumentRegister) []sim.DocumentRegister {
		var kept []sim.DocumentRegister
		for _, r := range list {
			kept = append(kept, sim.DocumentRegister{ID: r.ID, Held: slices.Clone(r.Held), Read: slices.Clone(r.Read), Opened: r.Opened})
		}
		if !registersHoldState(kept) {
			return nil
		}
		return kept
	},
	toMark: func(r sim.DocumentRegister) modMarkRegister {
		return modMarkRegister{ID: r.ID, Held: slices.Clone(r.Held), Read: slices.Clone(r.Read), Opened: r.Opened}
	},
	// fromList refuses a register id outside the range or out of ascending
	// order, a negative count, and an entry outside the range or listed twice.
	fromList: func(id string, marked []modMarkRegister) ([]sim.DocumentRegister, error) {
		list := make([]sim.DocumentRegister, len(marked))
		prior := int32(0)
		for i, r := range marked {
			if r.ID <= prior || r.ID > sim.MaxDocumentRegisters || r.Opened < 0 {
				return nil, fmt.Errorf("the mod mark's register %d of mod %q is outside 1..%d, out of order or has a negative count", r.ID, id, sim.MaxDocumentRegisters)
			}
			prior = r.ID
			for _, entries := range [][]int32{r.Held, r.Read} {
				for k, e := range entries {
					if e < 1 || e > sim.MaxDocumentEntries || slices.Contains(entries[:k], e) {
						return nil, fmt.Errorf("the mod mark's register %d of mod %q lists entry %d outside 1..%d or twice", r.ID, id, e, sim.MaxDocumentEntries)
					}
				}
			}
			list[i] = sim.DocumentRegister{ID: r.ID, Held: slices.Clone(r.Held), Read: slices.Clone(r.Read), Opened: r.Opened}
		}
		return list, nil
	},
	town:     townRegisters,
	snapshot: func(s *Snapshot) modRegisterStore { return s.registers },
	held:     (*sim.World).DocumentRegisters,
}

// liveRegistersHoldState reports a mission document whose current script
// program holds a register with state.
func liveRegistersHoldState(doc sav.DocumentData) bool {
	raw, ok, err := sav.NativeActions(doc.State)
	if err != nil || !ok {
		return false
	}
	var leaf struct {
		Program *struct{ Registers []sim.DocumentRegister }
	}
	if json.Unmarshal(raw, &leaf) != nil || leaf.Program == nil {
		return false
	}
	return registersHoldState(leaf.Program.Registers)
}
