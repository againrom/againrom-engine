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

// cityApplicationValues are the town leaves of one application state.
func cityApplicationValues(raw OriginalStateData) map[string]int32 {
	return map[string]int32{
		"/GameOptions/FlyingHP": raw.FlyingHP, "/GameOptions/ShowHP": raw.ShowHP,
		"/GameOptions/ShowTimeFlow": raw.ShowTimeFlow, "/GameOptions/Speed": raw.Speed,
		"/GameOptions/Wimpy": raw.Wimpy, "/Inventory/IsOpen": raw.InventoryOpen,
		"/SpellBook/IsOpen": raw.BookOpen, "/SpellBook/Pressed": raw.Pressed,
		"/View/X": raw.ViewX, "/View/Y": raw.ViewY,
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
	raw, err := applicationCurrentRaw(app)
	if err != nil {
		return
	}
	values := cityApplicationValues(raw)
	values["/GameOptions/Formation"] = raw.Formation
	var leaves []sav.CityStateRecordData
	for _, path := range append([]string{"/GameOptions/Formation"}, cityApplicationLeaves...) {
		leaves = append(leaves, sav.CityStateRecordData{Path: path, Value: sav.CityStateValueData{Kind: 2, Int32: values[path]}})
	}
	f.Town.leaves = leaves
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
		raw, err := applicationCurrentRaw(app)
		if err != nil {
			return err
		}
		values = cityApplicationValues(raw)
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
