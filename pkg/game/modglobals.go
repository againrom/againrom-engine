package game

import (
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// modGlobalStore is the campaign's values of the mod globals, keyed by the
// mod that declares them, each list ascending by id (DIV-5108). It lives on
// the Town for one campaign run: a won mission's World gives its mod's values
// back, and a mission's entry seats them; a global with no value here is at
// its initial. The store is replaced whole and never edited in place, so a
// copied Town keeps its own.
type modGlobalStore = modStore[sim.ScriptGlobal]

// modGlobals is the town's store; nil for no town.
func (t *Town) modGlobals() modGlobalStore { return globalKind.storeOf(t) }

// globalReader reads the campaign's value of a mod global outside a
// mission: the store's value, else the declared initial; a global its mod
// does not declare reads 0, as in a mission.
type globalReader struct {
	store    modGlobalStore
	declared mod.GlobalData
}

// value is global id of mod modID.
func (g globalReader) value(modID string, id int32) int32 {
	i := slices.IndexFunc(g.declared.Globals, func(d mod.Global) bool { return d.Mod == modID && d.ID == id })
	if i < 0 {
		return 0
	}
	return globalOf(g.store, modID, g.declared.Globals[i])
}

// globalOf is the store's value of global d of mod modID, else d's initial.
func globalOf(s modGlobalStore, modID string, d mod.Global) int32 {
	if i := slices.IndexFunc(s[modID], func(h sim.ScriptGlobal) bool { return h.ID == d.ID }); i >= 0 {
		return s[modID][i].Value
	}
	return d.Initial
}

// holds reports whether global condition c holds, by the trigger's one
// comparison.
func (g globalReader) holds(c town.OfferGlobal) bool {
	return sim.ScriptCompare(c.Cmp, g.value(c.Mod, c.ID), c.Value)
}

// changeGlobal makes change c to a global of mod modID that book b declares,
// outside a mission, as a trigger's action makes it on a map; an undeclared
// global is not written.
func (t *Town) changeGlobal(b *townBook, modID string, c mod.DialogueGlobal) {
	if b == nil || !b.globals.Declares(modID, c.ID) {
		return
	}
	v := c.Value
	if c.Add {
		v += b.globalsOver(t.globals).value(modID, c.ID)
	}
	list := slices.Clone(t.globals[modID])
	i, held := slices.BinarySearchFunc(list, c.ID, func(g sim.ScriptGlobal, id int32) int { return int(g.ID - id) })
	if held {
		list[i].Value = v
	} else {
		list = slices.Insert(list, i, sim.ScriptGlobal{ID: c.ID, Value: v})
	}
	t.globals = globalKind.with(t.globals, modID, list)
}

// admittedGlobals is the store a LOAD keeps under the active mods: an active mod
// keeps the ids it declares now and drops the others, and a mod that is not
// active keeps its values untouched, so the next SAVE writes them back.
func admittedGlobals(s modGlobalStore, ctx mapload.ModContext) modGlobalStore {
	var out modGlobalStore
	for _, id := range slices.Sorted(maps.Keys(s)) {
		values := s[id]
		if slices.ContainsFunc(ctx.Set.Mods, func(m mod.SetEntry) bool { return m.ID == id }) {
			values = slices.DeleteFunc(slices.Clone(values), func(g sim.ScriptGlobal) bool { return !ctx.Globals.Declares(id, g.ID) })
		}
		if len(values) == 0 {
			continue
		}
		if out == nil {
			out = modGlobalStore{}
		}
		out[id] = values
	}
	return out
}

// modMarkGlobal is one global's value in the mod mark.
type modMarkGlobal struct {
	ID    int32 `json:"id"`
	Value int32 `json:"value"`
}

// globalKind is the mod globals as a modStore kind (DIV-5108): a mod's list
// is kept as it is, unless it is empty; a World that holds none leaves the
// store as it is.
var globalKind = modKind[sim.ScriptGlobal, modMarkGlobal]{
	noun:  "globals",
	limit: scriptprofile.LastGlobal,
	keep: func(list []sim.ScriptGlobal) []sim.ScriptGlobal {
		return slices.Clone(list)
	},
	toMark: func(g sim.ScriptGlobal) modMarkGlobal { return modMarkGlobal{ID: g.ID, Value: g.Value} },
	// fromList refuses an id outside the global range or out of ascending order.
	fromList: func(id string, marked []modMarkGlobal) ([]sim.ScriptGlobal, error) {
		values := make([]sim.ScriptGlobal, len(marked))
		prior := int32(scriptprofile.FirstGlobal - 1)
		for i, g := range marked {
			if g.ID <= prior || g.ID > scriptprofile.LastGlobal {
				return nil, fmt.Errorf("the mod mark's global %d of mod %q is outside %d..%d or out of order",
					g.ID, id, scriptprofile.FirstGlobal, scriptprofile.LastGlobal)
			}
			prior = g.ID
			values[i] = sim.ScriptGlobal{ID: g.ID, Value: g.Value}
		}
		return values, nil
	},
	town:     townGlobals,
	snapshot: func(s *Snapshot) modGlobalStore { return s.globals },
	held:     (*sim.World).ScriptGlobals,
}
