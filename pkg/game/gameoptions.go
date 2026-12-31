package game

import (
	"fmt"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The install's patch archive holds the Shadows, Dynamic lighting and Object
// animations captions in three consecutive rows (TEXT-099).
const (
	patchArchive     = "patch.res"
	patchTextPath    = "patch/patch.txt"
	patchGraphicsRow = 52
)

// newGameAutoHealing is the autohealing choice a new party starts at,
// Standard.
const newGameAutoHealing = 1

// gameOptionKeys are the profile keys of ui's option table, in GameOption
// order.
var gameOptionKeys = func() (keys [len(ui.GameOptionValues{})]string) {
	for _, o := range ui.GameOptions() {
		keys[o] = o.Key()
	}
	return keys
}()

// gameOptionRow is one Game Options row's game behaviour. ui's
// gameOptionTable holds the same row's page side and profile key; this table
// holds what the game does with the value. A nil function or field is the
// row's explicit absence of that behaviour. Every function the options use
// walks these rows; none decides by the option's identity.
type gameOptionRow struct {
	// initial is the value a new profile starts at, per Game Options column.
	initial func(column string) int
	// graphics is the renderer flag a graphics option is held, stored and
	// drawn as. A graphics row is written with its group (setGameOption)
	// and the live map takes the whole group.
	graphics *graphicsFlag
	// session reads the copy of the value the session holds; remember writes
	// it on a set and at LoadOptions. A row with neither shows its initial
	// value until the profile or the live map names one.
	session  func(f *FrontEnd) int
	remember func(f *FrontEnd, value int)
	// adopt reports whether the page shows a stored value off the map.
	adopt func(column string, value int) bool
	// read is the live map's value, commands waiting for the next tick
	// included.
	read func(mw *mapWorld) int
	// check refuses a value the live map cannot take, before the store.
	check func(mw *mapWorld, value int) error
	// recorded: a live change opens the map's application record first.
	recorded bool
	// apply sets the value on the live map.
	apply func(mw *mapWorld, value int)
	// enter runs at a fresh map door before the application record exists,
	// with the stored value and whether the profile holds one.
	enter func(p *PersistenceContext, value int, present bool)
	// unset gives a fresh map the option of a profile that holds no choice.
	unset func(mw *mapWorld, slot uint32)
	// held is the value the program holds over the profile's at a map entry.
	held func(p *PersistenceContext) (int, bool)
	// open replaces apply at a fresh map door.
	open func(mw *mapWorld, slot uint32, incoming []mapload.PartyMember, value int, present bool) error
	// queue is the Player parameter a waiting command carries; a SAVE keeps
	// such a command as a pending option.
	queue *gameOptionQueue
	// leaf is the option's word in the town's kept view; a change made off
	// the map writes it (SAV-1952).
	leaf string
	// town keeps a change the town's page makes in the local Player's block
	// (R2-ENGINE-5506).
	town func(c *secondCampaign, value int)
	// captions are the row's words on the page.
	captions gameOptionCaptions
}

// gameOptionQueue is a queued option's Player parameter and the option value
// its command value holds, if it holds one.
type gameOptionQueue struct {
	parameter sim.PlayerParameter
	value     func(y int32) (int, bool)
}

// gameOptionCaptions are a row's English words and the install text lines
// that replace them. lines are the dialogs lines of the label and then of
// each choice, negative for none. patch is the patch text row of the label,
// 0 for none.
type gameOptionCaptions struct {
	label   string
	choices []string
	lines   []int
	hint    int
	patch   int
}

// graphicsFlag is a graphics option's renderer flag; hides marks a flag that
// is true when the option is 0.
type graphicsFlag struct {
	field func(g *ui.GraphicsOptions) *bool
	hides bool
}

func (g *graphicsFlag) value(o ui.GraphicsOptions) int { return boolOption(*g.field(&o) != g.hides) }

func (g *graphicsFlag) set(o *ui.GraphicsOptions, value int) { *g.field(o) = (value != 0) != g.hides }

// fixedValue is an initial value the same in every column.
func fixedValue(v int) func(string) int { return func(string) int { return v } }

// adoptAny adopts every stored value the store accepts.
func adoptAny(string, int) bool { return true }

// queuedParameter is a queued option whose command value is the option value.
func queuedParameter(p sim.PlayerParameter) *gameOptionQueue {
	return &gameOptionQueue{p, func(y int32) (int, bool) { return int(y), true }}
}

// gameOptionRows holds every option's game behaviour in GameOption order.
var gameOptionRows = [len(ui.GameOptionValues{})]gameOptionRow{
	ui.GameOptionDayNight: {initial: fixedValue(1), adopt: adoptAny, recorded: true,
		read:     func(mw *mapWorld) int { return boolOption(mw.view.TimeFlow()) },
		apply:    func(mw *mapWorld, v int) { mw.view.SetTimeFlow(v != 0) },
		leaf:     "/GameOptions/ShowTimeFlow",
		captions: gameOptionCaptions{label: "Day/Night changes", lines: []int{54}, hint: 54}},
	ui.GameOptionHealth: {initial: fixedValue(1), adopt: adoptAny, recorded: true,
		read: func(mw *mapWorld) int { return boolOption(mw.view.HealthBarsShown()) },
		apply: func(mw *mapWorld, v int) {
			if mw.view.HealthBarsShown() != (v != 0) {
				mw.view.ToggleShowHealth()
			}
		},
		leaf:     "/GameOptions/ShowHP",
		captions: gameOptionCaptions{label: "Show Health", lines: []int{56}, hint: 56}},
	ui.GameOptionDamage: {initial: fixedValue(1), adopt: adoptAny, recorded: true,
		read: func(mw *mapWorld) int {
			on, _ := mw.view.DamageNumerals()
			return boolOption(on)
		},
		apply: func(mw *mapWorld, v int) {
			if on, _ := mw.view.DamageNumerals(); on != (v != 0) {
				mw.view.ToggleDamageNumerals()
			}
		},
		leaf:     "/GameOptions/FlyingHP",
		captions: gameOptionCaptions{label: "Show flying damage", lines: []int{78}, hint: 78}},
	ui.GameOptionFormation: {initial: fixedValue(1), adopt: adoptAny, recorded: true,
		session:  func(f *FrontEnd) int { return f.labels.formation.setting() },
		town:     (*secondCampaign).takeTownFormation,
		remember: func(f *FrontEnd, v int) { f.labels.formation = holdSetting(v) },
		read:     func(mw *mapWorld) int { return mw.formationSetting() },
		apply:    func(mw *mapWorld, v int) { mw.enqueueFormation(int32(v)) },
		enter: func(p *PersistenceContext, v int, present bool) {
			p.labels.formation = 0
			if present {
				p.labels.formation = holdSetting(v)
			}
		},
		held: func(p *PersistenceContext) (int, bool) {
			return p.labels.formation.setting(), p.labels.formation != 0
		},
		queue: queuedParameter(sim.PlayerParameterFormation),
		leaf:  "/GameOptions/Formation",
		captions: gameOptionCaptions{label: "Formation Mode", choices: []string{"Off", "Auto", "On"},
			lines: []int{58, 60, 61, 62}, hint: 59}},
	// The retreat label is the session's: the live map's Withdraw values
	// stay the save's until an ordinary parameter-3 command runs.
	ui.GameOptionRetreat: {initial: fixedValue(wimpyModeOff), adopt: adoptAny, recorded: true,
		session:  func(f *FrontEnd) int { return f.labels.retreat },
		remember: func(f *FrontEnd, v int) { f.labels.retreat = v },
		apply:    func(mw *mapWorld, v int) { mw.enqueueRetreat(v) },
		// Every mission start sends the setting, Never by default (AI-720,
		// R2-ENGINE-5618): it clears a hired creature's own threshold.
		unset: func(mw *mapWorld, slot uint32) { mw.world.SetRetreatMode(slot, wimpyModeOff) },
		// LOAD can have restored a different session label. The fresh
		// profile's label is resolved before the application record exists:
		// NewGameOpener adopts that record at commit, so a stale Wimpy value
		// here would win again.
		enter: func(p *PersistenceContext, v int, present bool) {
			p.labels.retreat = wimpyModeOff
			if present {
				p.labels.retreat = v
			}
		},
		held: func(p *PersistenceContext) (int, bool) {
			return p.labels.retreat, p.labels.retreatLoaded
		},
		queue: queuedParameter(sim.PlayerParameterRetreat),
		captions: gameOptionCaptions{label: "Retreat Mode", choices: []string{"Never", "Low Health", "Medium Health"},
			lines: []int{63, 65, 66, 67}, hint: 64}},
	// Pathfinding is a display of the session: it is no part of the map's
	// application record.
	ui.GameOptionPathfinding: {initial: fixedValue(0), adopt: adoptAny,
		session:  func(f *FrontEnd) int { return boolOption(f.showPathfinding) },
		remember: func(f *FrontEnd, v int) { f.showPathfinding = v != 0 },
		read:     func(mw *mapWorld) int { return boolOption(mw.view.PathfindingShown()) },
		apply:    func(mw *mapWorld, v int) { mw.view.SetPathfinding(v != 0) },
		captions: gameOptionCaptions{label: "Show pathfinding"}},
	ui.GameOptionSmoothing: {initial: fixedValue(1),
		graphics: &graphicsFlag{field: func(g *ui.GraphicsOptions) *bool { return &g.Smoothing }},
		captions: gameOptionCaptions{label: "Smoothing", lines: []int{52}, hint: 52}},
	ui.GameOptionShadows: {initial: fixedValue(1),
		graphics: &graphicsFlag{field: func(g *ui.GraphicsOptions) *bool { return &g.HideShadows }, hides: true},
		captions: gameOptionCaptions{patch: patchGraphicsRow}},
	ui.GameOptionLighting: {initial: fixedValue(1),
		graphics: &graphicsFlag{field: func(g *ui.GraphicsOptions) *bool { return &g.DisableLighting }, hides: true},
		captions: gameOptionCaptions{patch: patchGraphicsRow + 1}},
	ui.GameOptionAnimation: {initial: fixedValue(1),
		graphics: &graphicsFlag{field: func(g *ui.GraphicsOptions) *bool { return &g.StaticObjects }, hides: true},
		captions: gameOptionCaptions{patch: patchGraphicsRow + 2}},
	ui.GameOptionAutoHealing: {initial: fixedValue(newGameAutoHealing), adopt: adoptAny, recorded: true,
		read:  func(mw *mapWorld) int { return mw.autoHealingSetting() },
		check: func(mw *mapWorld, v int) error { return mw.checkAutoHealing(v) },
		apply: func(mw *mapWorld, v int) {
			mw.pending = append(mw.pending, sim.SetPlayerParameter(mw.localSlot, sim.PlayerParameterAutoHealing, int32(v)))
		},
		open:  openAutoHealing,
		queue: queuedParameter(sim.PlayerParameterAutoHealing),
		captions: gameOptionCaptions{label: "AutoHealing", choices: []string{"No", "Standard", "Often"},
			lines: []int{159, 160, 161, 162}, hint: 164}},
	// Loot dots stay off until the player asks: the original's minimap marks
	// no sack (MISSION-063, DIV-2954).
	ui.GameOptionLootDots: {initial: fixedValue(0),
		graphics: &graphicsFlag{field: func(g *ui.GraphicsOptions) *bool { return &g.HideLootDots }, hides: true},
		captions: gameOptionCaptions{label: "Loot dots on minimap"}},
	ui.GameOptionMessageColours: {initial: fixedValue(0),
		graphics: &graphicsFlag{field: func(g *ui.GraphicsOptions) *bool { return &g.PlayerColourLines }},
		captions: gameOptionCaptions{patch: patchSlotMessageColours + 2}},
	ui.GameOptionNames: {initial: fixedValue(1),
		graphics: &graphicsFlag{field: func(g *ui.GraphicsOptions) *bool { return &g.HideNames }, hides: true},
		captions: gameOptionCaptions{label: "Names over units"}},
	// The automatic-casting level; the edition's column offers the values
	// and names the new-game level.
	ui.GameOptionAutoCast: {initial: ui.GameOptionAutoCast.Default, adopt: ui.GameOptionAutoCast.Offered, recorded: true,
		town: (*secondCampaign).takeTownAutoCast,
		read: func(mw *mapWorld) int { return mw.autoCastSetting(mw.localSlot).LevelNumber() },
		apply: func(mw *mapWorld, v int) {
			// The level the world already reads queues nothing.
			if mw.autoCastSetting(mw.localSlot).LevelNumber() != v {
				mw.setAutoCastLevel(sim.AutoCastLevel(v))
			}
		},
		queue: &gameOptionQueue{sim.PlayerParameterAutoCast, func(y int32) (int, bool) {
			if y < 0 || y > 0xff {
				return 0, false
			}
			return sim.AutoCastSetting(y).LevelNumber(), true
		}},
		// The page supplies the row's name and its levels (DIV-3011, DIV-7396).
	},
}

// ROM1 inherits the party's mana reserve without a profile key.
// ROM2 starts at 95 percent (R2-ENGINE-5227).
func openAutoHealing(mw *mapWorld, slot uint32, incoming []mapload.PartyMember, value int, present bool) error {
	if !present && len(ui.GameOptionAutoHealing.Offers(mw.mission.edition().Options)) != 0 {
		if inherited, carried := carriedAutoHealing(incoming); carried {
			mw.world.ImportAutoHealing(slot, inherited)
			return nil
		}
		value = newGameAutoHealing
	}
	if !mw.world.SetAutoHealing(slot, int32(value)) {
		return fmt.Errorf("fresh party autohealing could not be initialized")
	}
	return nil
}

// Missing or malformed values are unspecified: an old profile must not reset
// the map's existing defaults merely because it predates a new control.
func (s OptionsStore) gameOptions() (ui.GameOptionValues, [len(gameOptionKeys)]bool, error) {
	var values ui.GameOptionValues
	var present [len(gameOptionKeys)]bool
	m, err := s.readAll()
	if err != nil {
		return values, present, err
	}
	for i := range gameOptionKeys {
		values[i], present[i] = gameOptionInt(ui.GameOption(i)).read(m)
	}
	return values, present, nil
}

func (s OptionsStore) gameOptionValue(o ui.GameOption) (int, error) {
	values, present, err := s.gameOptions()
	if !present[o] {
		return gameOptionRows[o].initial(""), err
	}
	return values[o], err
}

func (s OptionsStore) setGameOption(o ui.GameOption, value int) error {
	if int(o) >= len(gameOptionKeys) {
		return fmt.Errorf("invalid game option %d", o)
	}
	return s.setInts(gameOptionInt(o).at(value))
}

// sessionValue is the row's value without the profile or the live map.
func (r *gameOptionRow) sessionValue(f *FrontEnd, column string) int {
	switch {
	case r.graphics != nil:
		return r.graphics.value(f.graphics)
	case r.session != nil:
		return r.session(f)
	}
	return r.initial(column)
}

func (f *FrontEnd) gameOptionValues(onMap bool) ui.GameOptionValues {
	column := f.optionColumn()
	var values ui.GameOptionValues
	for o := range gameOptionRows {
		values[o] = gameOptionRows[o].sessionValue(f, column)
	}
	if !onMap || f.live == nil {
		stored, present, _ := f.Options.gameOptions()
		for o, r := range gameOptionRows {
			if present[o] && r.adopt != nil && len(ui.GameOption(o).Offers(column)) != 0 && r.adopt(column, stored[o]) {
				values[o] = stored[o]
			}
		}
		return values
	}
	for o, r := range gameOptionRows {
		if r.read != nil {
			values[o] = r.read(f.live)
		}
	}
	return values
}

// offMapOption is option o's value off the map.
func (f *FrontEnd) offMapOption(o ui.GameOption) int { return f.gameOptionValues(false)[o] }

// loadGameOptions is LoadOptions' half of the rows: each graphics flag and
// each session copy from the profile, or the row's initial value.
func (f *FrontEnd) loadGameOptions() {
	column := f.optionColumn()
	stored, present, _ := f.Options.gameOptions()
	var graphics ui.GameOptionValues
	for o, r := range gameOptionRows {
		v := r.initial(column)
		if present[o] && ui.GameOption(o).Offered(column, stored[o]) {
			v = stored[o]
		}
		graphics[o] = v
		if r.remember != nil {
			r.remember(f, v)
		}
	}
	f.graphics = graphicsValues(graphics.Constrained())
}

// optionColumn is the edition's Game Options column: the offers and the
// new-game values of the table's stepping rows.
func (f *FrontEnd) optionColumn() string { return f.Base().Profile.Edition().Options }

func boolOption(on bool) int {
	if on {
		return 1
	}
	return 0
}

// setGameOption writes one option: the live map's refusal, the store, the
// application record, the session copy and the live map, in that order. A
// graphics row is written with its group: every graphics row is stored with
// the rows' needs applied, the session holds the group, and the live map
// takes the whole group whether or not the page is on the map. A key turns
// it, so the store's write leaves the frame and refuses nothing.
func (f *FrontEnd) setGameOption(onMap bool, o ui.GameOption, value int) error {
	if !o.Offered(f.optionColumn(), value) {
		return fmt.Errorf("invalid game option %d value %d", o, value)
	}
	var values ui.GameOptionValues
	f.graphicsValues(&values)
	values[o] = value
	return f.storeGameOptions(f.Options.fromKey(), onMap, []ui.GameOption{o}, values.Constrained())
}

// setGameOptions writes the confirmed page; a failed write applies nothing.
func (f *FrontEnd) setGameOptions(onMap bool, order []ui.GameOption, values ui.GameOptionValues) error {
	return f.storeGameOptions(f.Options, onMap, order, values)
}

func (f *FrontEnd) storeGameOptions(store OptionsStore, onMap bool, order []ui.GameOption, values ui.GameOptionValues) error {
	live := f.live
	if !onMap {
		live = nil
	}
	column := f.optionColumn()
	var set []optionValue
	graphics := false
	for _, o := range order {
		value := values[o]
		if !o.Offered(column, value) {
			return fmt.Errorf("invalid game option %d value %d", o, value)
		}
		r := &gameOptionRows[o]
		if live != nil && r.check != nil {
			if err := r.check(live, value); err != nil {
				return err
			}
		}
		if r.graphics != nil {
			graphics = true
		} else {
			set = append(set, gameOptionInt(o).at(value))
		}
	}
	if graphics {
		for m, row := range gameOptionRows {
			if row.graphics != nil && ui.GameOption(m).Offered(column, values[m]) {
				set = append(set, gameOptionInt(ui.GameOption(m)).at(values[m]))
			}
		}
	}
	if store.Path != "" {
		if err := store.setInts(set...); err != nil {
			return err
		}
	}
	for _, o := range order {
		r, value := &gameOptionRows[o], values[o]
		if live != nil && r.recorded {
			f.ensureGameOptionApplication(live)
		}
		if r.graphics != nil {
			if graphics {
				f.graphics = graphicsValues(values)
				if f.live != nil {
					f.live.view.SetGraphicsOptions(f.graphics)
				}
				graphics = false
			}
			continue
		}
		if r.remember != nil {
			r.remember(f, value)
		}
		if live != nil && r.apply != nil {
			r.apply(live, value)
		} else if live == nil && r.leaf != "" && f.Town != nil {
			f.Town.leaves = withLeaf(f.Town.leaves, r.leaf, func(int32) int32 { return int32(value) })
		}
		if !onMap && f.Town != nil && r.town != nil {
			r.town(f.Town.second, value)
		}
	}
	return nil
}

func (mw *mapWorld) applyGameOption(o ui.GameOption, value int) {
	if int(o) < len(gameOptionRows) && gameOptionRows[o].apply != nil {
		gameOptionRows[o].apply(mw, value)
	}
}

// entryOptions are the options a map entry starts from: the profile's, with
// the retreat setting of a loaded town file and
// the formation the program holds, whoever set it (R2-ENGINE-3092).
func (p *PersistenceContext) entryOptions() (values ui.GameOptionValues, present [len(gameOptionKeys)]bool, err error) {
	if values, present, err = p.Options.gameOptions(); err != nil {
		return values, present, fmt.Errorf("read game options: %w", err)
	}
	for o, r := range gameOptionRows {
		if r.held == nil {
			continue
		}
		if v, ok := r.held(p); ok {
			values[o], present[o] = v, true
		}
	}
	return values, present, nil
}

// Only fresh map doors call this. Restore/import must retain both application
// flags and queued commands from their checkpoint, regardless of the profile.
func (p *PersistenceContext) applyFreshGameOptions(mw *mapWorld, incoming []mapload.PartyMember) error {
	values, present, err := p.entryOptions()
	if err != nil {
		return err
	}
	p.enterGameOptions(mw, values, present)
	return p.openGameOptions(mw, mw.localSlot, incoming, values, present, true)
}

// enterFreshGameOptions is a network session's fresh door: the local part
// only, from the profile. The program keeps the formation the player chose
// before the session, whose own comes with its commands.
func (p *PersistenceContext) enterFreshGameOptions(mw *mapWorld) error {
	values, present, err := p.Options.gameOptions()
	if err != nil {
		return fmt.Errorf("read game options: %w", err)
	}
	held := p.labels.formation
	p.enterGameOptions(mw, values, present)
	p.labels.formation = held
	return nil
}

// enterGameOptions is the local part of a fresh map door: the session
// labels and the application record, before any option reaches the world.
func (p *PersistenceContext) enterGameOptions(mw *mapWorld, values ui.GameOptionValues, present [len(gameOptionKeys)]bool) {
	for o, r := range gameOptionRows {
		if r.enter != nil {
			r.enter(p, values[o], present[o])
		}
	}
	p.ensureGameOptionApplication(mw)
}

// openGameOptions sets the options of the player in slot on a fresh world.
// The world's own writes are for any slot; the rest reach the map screen and
// queue commands of the local player, so only the local slot takes them.
func (p *PersistenceContext) openGameOptions(mw *mapWorld, slot uint32, incoming []mapload.PartyMember, values ui.GameOptionValues, present [len(gameOptionKeys)]bool, local bool) error {
	for o, r := range gameOptionRows {
		if r.open != nil {
			if err := r.open(mw, slot, incoming, values[o], present[o]); err != nil {
				return err
			}
		}
	}
	for o, r := range gameOptionRows {
		if local && present[o] && r.open == nil && r.apply != nil {
			r.apply(mw, values[o])
		} else if !present[o] && r.unset != nil {
			r.unset(mw, slot)
		}
	}
	return nil
}

// seatPlayerOptions sets each player's stored options on a network session's
// world, whose local slot is known: the local player's as at a fresh door,
// another's through the world alone and only where he has a party.
func seatPlayerOptions(c carrierSeat) error {
	for _, s := range c.r.fill.seats {
		var party []mapload.PartyMember
		if c.ms != nil {
			party, _ = partyOf(c.ms, s.slot)
		}
		local := s.slot == c.mw.localSlot
		if !local && len(party) == 0 {
			continue
		}
		if err := c.profile.openGameOptions(c.mw, s.slot, party, s.options.Values, s.options.Present, local); err != nil {
			return err
		}
	}
	return nil
}

func (p *PersistenceContext) ensureGameOptionApplication(mw *mapWorld) {
	if mw.applicationState != nil {
		return
	}
	view := localOnlyApplicationView(mw.view.SaveApplication())
	mw.applicationState = &SnapshotApplicationState{LocalOnly: true, Version: applicationStateVersion,
		View: view, Baseline: view, WimpyBaseline: p.labels.retreat,
		Original: OriginalStateData{Wimpy: int32(p.labels.retreat), Formation: int32(mw.formationSetting())}}
}

func (mw *mapWorld) formationSetting() int {
	mode, _ := mw.world.CommandFormationMode(mw.localSlot)
	value := int(sim.FormationSettingOfMode(mode))
	if mw.shownFormation != 0 {
		value = mw.shownFormation.setting()
	}
	if y, queued := mw.queuedParameter(sim.PlayerParameterFormation); queued {
		value = int(y)
		if value < 0 || value > 2 {
			value = 1
		}
	}
	return value
}

// gameOptionWords are the page's captions: each row's English words, then
// the install's dialogs and patch lines the rows name.
func (f *FrontEnd) gameOptionWords() ui.GameOptionWords {
	w := ui.GameOptionWords{Title: "Game Options", Tips: "Tips", OK: "OK", Cancel: "Cancel", Speed: "Game Speed"}
	for o, r := range gameOptionRows {
		w.Labels[o] = r.captions.label
		copy(w.Choices[o][:], r.captions.choices)
	}
	if f.Archives == nil {
		return w
	}
	t := LoadTextTable(f.Archives.Containers, DialogsTextPath, f.textCode())
	t.Overlay(map[int]*string{150: &w.Title, 156: &w.Tips, 0: &w.OK, 1: &w.Cancel, 50: &w.Speed})
	files := filesOf(f.Archives.Game())
	hints := files != nil && files.optionHints
	if hints {
		w.SpeedHint, _ = t.At(51)
		w.TipsHint, _ = t.At(156)
	}
	patched := false
	for o, r := range gameOptionRows {
		c := r.captions
		if hints && c.hint != 0 {
			w.Hints[o], _ = t.At(c.hint)
		}
		for i, line := range c.lines {
			s, ok := t.At(line)
			switch {
			case !ok:
			case i == 0:
				w.Labels[o] = s
			default:
				w.Choices[o][i-1] = s
			}
		}
		patched = patched || c.patch != 0
	}
	if !patched {
		return w
	}
	if patch, err := openInstallContainers(f.Archives, patchArchive); err == nil {
		table := LoadTextTable(patch, patchTextPath, f.textCode())
		for o, r := range gameOptionRows {
			if r.captions.patch == 0 {
				continue
			}
			if s, ok := table.At(r.captions.patch); ok {
				w.Labels[o] = s
				// The first game gives the box the same line as its hint (MENU-280).
				if hints {
					w.Hints[o] = s
				}
			}
		}
	}
	return w
}

func (f *FrontEnd) wireGameOptions(a *ui.App) {
	c := ui.GameOptionControls{Live: f.liveOptions, Kit: f.kitRow, Press: f.pressPage, Pressed: f.pressedPages, Column: f.optionColumn(), Read: f.gameOptionValues, Write: f.setGameOption, WriteDraft: f.setGameOptions, Kept: func() []error { return f.Options.outcomes() }, Words: f.gameOptionWords(),
		Current: func(o ui.GameOption) int { return gameOptionRows[o].sessionValue(f, f.optionColumn()) }}
	if f.Archives != nil {
		set, _ := loadScreen(f.Archives.artSource(), ScreensDescription(f.profile()), "game-options")
		for i := range c.Checks {
			c.Checks[i] = set.Picture(fmt.Sprintf("check/%d", i))
			c.Radios[i] = set.Picture(fmt.Sprintf("radio/%d", i))
		}
	}
	c.Tile = ui.SmallButtonTile(f.CommandPanelArt.Value())
	a.SetGameOptionControls(c)
}

// gameOptionInt is the options-file key of option o with its range.
func gameOptionInt(o ui.GameOption) optionInt {
	return optionInt{gameOptionKeys[o], 0, o.Choices() - 1}
}
