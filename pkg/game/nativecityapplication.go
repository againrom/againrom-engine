package game

import (
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// cityApplicationLeaves are the town state-store leaves both original
// application readers consume on LOAD (SAV-914). The spell shortcuts have
// their own producer; nativeCityPlayerFormation writes Formation together
// with its Player byte.
var cityApplicationLeaves = []string{
	"/GameOptions/FlyingHP", "/GameOptions/ShowHP", "/GameOptions/ShowTimeFlow",
	"/GameOptions/Speed", "/GameOptions/Wimpy", "/Inventory/IsOpen",
	"/SpellBook/IsOpen", "/SpellBook/Pressed", "/View/X", "/View/Y",
}

// applicationLeaves are the option, panel and view leaves of the state r, for
// a town file and a mission file alike.
func applicationLeaves(r OriginalStateData) map[string]int32 {
	return map[string]int32{
		"/GameOptions/Wimpy": r.Wimpy, "/GameOptions/ShowHP": r.ShowHP, "/GameOptions/FlyingHP": r.FlyingHP,
		"/GameOptions/Formation": r.Formation, "/GameOptions/Speed": r.Speed, "/GameOptions/ShowTimeFlow": r.ShowTimeFlow,
		"/Inventory/IsOpen": r.InventoryOpen, "/SpellBook/IsOpen": r.BookOpen, "/SpellBook/Pressed": r.Pressed,
		"/View/X": r.ViewX, "/View/Y": r.ViewY,
	}
}

// keepMissionView gives the town the option, panel and view leaves of the
// mission w ends: no mission-end or town routine resets the original's map
// view, so a town SAVE reads the last mission's (SAV-1952). A state SAV has
// no form for leaves the town's leaves alone: it holds up no mission's end.
func (f *FrontEnd) keepMissionView(w *sim.World) {
	if f.Town == nil || f.live == nil || w == nil || f.live.world != w {
		return
	}
	app, err := f.captureApplicationState(f.live)
	if err != nil || app == nil {
		return
	}
	values, err := currentApplicationLeaves(app)
	if err != nil {
		return
	}
	var leaves []sav.CityStateRecordData
	for _, path := range append([]string{"/GameOptions/Formation"}, cityApplicationLeaves...) {
		leaves = append(leaves, sav.CityStateRecordData{Path: path, Value: sav.CityStateValueData{Kind: 2, Int32: values[path]}})
	}
	f.Town.leaves = leaves
}

// currentApplicationLeaves are the leaves of the current application state.
func currentApplicationLeaves(app *SnapshotApplicationState) (map[string]int32, error) {
	raw, err := applicationCurrentRaw(app)
	if err != nil {
		return nil, err
	}
	return applicationLeaves(raw), nil
}

// viewLeaves are the leaves the town keeps of its last mission, or city's
// when it met none.
func (t *Town) viewLeaves(city *SnapshotOriginalCity) ([]sav.CityStateRecordData, error) {
	if t != nil && t.leaves != nil {
		return t.leaves, nil
	}
	return townApplicationOptions(city)
}

// closeSpellBook is what entering the shop or the inn does to the kept view
// (SAV-1952).
func (t *Town) closeSpellBook() {
	if t != nil {
		t.leaves = withLeaf(t.leaves, "/SpellBook/IsOpen", func(int32) int32 { return 0 })
	}
}

// withLeaf is leaves with one value changed, in a list of its own.
func withLeaf(leaves []sav.CityStateRecordData, path string, change func(int32) int32) []sav.CityStateRecordData {
	at := slices.IndexFunc(leaves, func(r sav.CityStateRecordData) bool { return r.Path == path })
	if at < 0 {
		return leaves
	}
	out := slices.Clone(leaves)
	out[at].Value.Int32 = change(out[at].Value.Int32)
	return out
}

// writeTownGroups writes the numbered groups of the loaded town file with the
// members that keep the id it gave them. A mission's end replaces the town's
// leaves, and with them these groups.
func writeTownGroups(data *sav.CityData, loaded []sav.CityStateRecordData, kept map[string]uint32) {
	present := map[uint32]bool{}
	for _, id := range kept {
		present[id] = true
	}
	source := sav.DocumentStateData{RootKind: 17, ValueRecords: loaded}
	state := sav.DocumentStateData{RootKind: data.State.RootKind, DirectoryRecords: data.State.DirectoryRecords, ValueRecords: data.State.ValueRecords}
	for n := range sav.ObjectGroups {
		if ids, held, err := originalObjectIDs(source, sav.ObjectGroupPath(n), false); err == nil && held {
			sav.SetObjectGroup(&state, n, slices.DeleteFunc(ids, func(id uint32) bool { return !present[id] }))
		}
	}
	data.State.ValueRecords = state.ValueRecords
}

// projectCityApplication fills a town document's option, panel and view
// leaves by the SAV source order instead of leaving NewCityStateData's typed
// zeros (DIV-878): current application state when the session has one, else
// the leaves the town keeps, of the last mission or of the loaded file. A
// town that met neither keeps the constructor value. Speed 0 is the slowest
// rate (SESS-CLOCK-005), so a zero written over a loaded 8 slows the game.
func projectCityApplication(data *sav.CityData, app *SnapshotApplicationState, loaded []sav.CityStateRecordData) error {
	state := &data.State
	values := map[string]int32{}
	switch {
	case app != nil && !app.LocalOnly:
		var err error
		if values, err = currentApplicationLeaves(app); err != nil {
			return err
		}
	case len(loaded) > 0:
		for _, path := range cityApplicationLeaves {
			value, present, err := sav.ReadStateLeaf(17, nil, loaded, path)
			if err != nil {
				return err
			}
			if present && value.Kind == 2 {
				values[path] = value.Int32
			}
		}
	default:
		return nil
	}
	for _, path := range cityApplicationLeaves {
		v, ok := values[path]
		if !ok {
			continue
		}
		if _, err := patchStateLeaf(state.RootKind, state.DirectoryRecords, state.ValueRecords, path, func(r *sav.CityStateValueData) error {
			if r.Kind == 2 {
				r.Int32 = v
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
