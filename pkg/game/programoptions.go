package game

import (
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// sessionLabels are the settings the program itself holds beside the world:
// what the next key press or LOAD starts from.
type sessionLabels struct {
	// retreat is the program's retreat setting: what Ctrl+W cycles from and a
	// second-game mission LOAD puts in force. Another LOAD never applies it.
	retreat int
	// retreatLoaded: a town LOAD gave the retreat setting, which the next map
	// entry sends in place of the profile's (R2-ENGINE-1402, SAV-1485).
	retreatLoaded bool
	formation     heldSetting
}

// heldSetting is a three-way setting plus one; 0 holds none.
type heldSetting uint8

// holdSetting holds v, or Auto for a value that is no setting.
func holdSetting(v int) heldSetting {
	if v < 0 || v > 2 {
		v = 1
	}
	return heldSetting(v + 1)
}

// setting is the held value; a program that has just started and has no
// stored choice holds Auto (R2-ENGINE-3092, MENU-484).
func (h heldSetting) setting() int {
	if h == 0 {
		return 1
	}
	return int(h) - 1
}

// programOptions are the running program's formation, retreat and automatic
// casting at a LOAD.
type programOptions struct {
	formation, retreat int
	autoCast           sim.AutoCastSetting
}

// programOptions reads the options before the LOAD replaces the live map.
func (f *FrontEnd) programOptions() programOptions {
	out := programOptions{formation: f.labels.formation.setting(), retreat: f.labels.retreat}
	if f.live != nil && f.live.world != nil {
		out.autoCast = f.live.autoCastSetting(f.live.localSlot)
		return out
	}
	level := f.offMapOption(ui.GameOptionAutoCast)
	out.autoCast = sim.DefaultAutoCast.WithLevel(sim.AutoCastLevel(level))
	return out
}

// takeProgramOptions gives a loaded mission the program's options, as the
// mission LOAD sends them before it reads the file's (R2-ENGINE-613,
// R2-ENGINE-614, R2-ENGINE-5286, R2-ENGINE-5280): the party marches and
// retreats by the program's settings while Game Options shows the saved ones,
// until the player sets one there or by the key. An option still queued in
// the file keeps its command (DIV-1290).
func (mw *mapWorld) takeProgramOptions(p programOptions) {
	shown := mw.formationSetting()
	if mw.applicationState != nil {
		shown = int(mw.applicationState.Original.Formation)
	}
	if _, queued := mw.queuedParameter(sim.PlayerParameterFormation); !queued &&
		mw.world.ImportPlayerFormation(mw.localSlot, sim.FormationModeOfSetting(int32(p.formation))) {
		mw.shownFormation = holdSetting(shown)
	}
	if _, queued := mw.queuedParameter(sim.PlayerParameterRetreat); !queued {
		mw.world.SetRetreatMode(mw.localSlot, int32(p.retreat))
	}
	if mw.world.AutoCast(mw.localSlot) != p.autoCast {
		mw.world.SetAutoCast(mw.localSlot, p.autoCast)
	}
}

// townLabel is one label a town file carries: a LOAD puts the leaf into the
// program and a SAVE writes it from there (R2-ENGINE-1402, R2-ENGINE-3092,
// SAV-1485).
type townLabel struct {
	path string
	hold func(l *sessionLabels, v int)
	held func(l *sessionLabels) int
}

var townLabels = [...]townLabel{
	{"/GameOptions/Formation", func(l *sessionLabels, v int) { l.formation = holdSetting(v) },
		func(l *sessionLabels) int { return l.formation.setting() }},
	{"/GameOptions/Wimpy", func(l *sessionLabels, v int) { l.retreat, l.retreatLoaded = normalizedWimpy(int32(v)), true },
		func(l *sessionLabels) int { return l.retreat }},
}

// takeTown puts a loaded town file's labels into the program; a file without
// a key leaves the program's own.
func (l *sessionLabels) takeTown(city *SnapshotOriginalCity) {
	leaves, err := townApplicationOptions(city)
	if err != nil {
		return
	}
	for _, o := range townLabels {
		if v, present, err := sav.ReadStateLeaf(17, nil, leaves, o.path); err == nil && present && v.Kind == 2 {
			o.hold(l, int(v.Int32))
		}
	}
}

// savedTownOptions are the option leaves a SAVE writes for the town of city.
func (f *FrontEnd) savedTownOptions(city *SnapshotOriginalCity) ([]sav.CityStateRecordData, error) {
	leaves, err := f.Town.viewLeaves(city)
	if err != nil {
		return nil, err
	}
	out := f.labels.townOptions(leaves)
	// A loaded file without a key keeps the program's value (SAV-1485), and a
	// new town has no key yet.
	state := func(path string, v int32) {
		if !slices.ContainsFunc(out, func(r sav.CityStateRecordData) bool { return r.Path == path }) {
			out = append(slices.Clip(out), sav.CityStateRecordData{Path: path, Value: sav.CityStateValueData{Kind: 2, Int32: v}})
		}
	}
	for o, row := range gameOptionRows {
		if row.leaf != "" {
			state(row.leaf, int32(f.offMapOption(ui.GameOption(o))))
		}
	}
	state("/SpellBook/Pressed", -1)
	if at := f.files().newTownView; at != 0 {
		state("/View/X", at)
		state("/View/Y", at)
	}
	return out, nil
}

// townOptions are the option leaves a town SAVE writes: leaves, which the town
// keeps of its last mission or has from its file (SAV-1952), with the
// program's labels. A leaf that means what the program holds stays as it is.
func (l sessionLabels) townOptions(leaves []sav.CityStateRecordData) []sav.CityStateRecordData {
	for _, o := range townLabels {
		held := int32(o.held(&l))
		if !slices.ContainsFunc(leaves, func(r sav.CityStateRecordData) bool { return r.Path == o.path }) {
			leaves = append(slices.Clip(leaves), sav.CityStateRecordData{Path: o.path, Value: sav.CityStateValueData{Kind: 2, Int32: held}})
			continue
		}
		leaves = withLeaf(leaves, o.path, func(v int32) int32 {
			kept := l
			if o.hold(&kept, int(v)); int32(o.held(&kept)) == held {
				return v
			}
			return held
		})
	}
	return leaves
}
