package main

import (
	"math"
	"strconv"
	"strings"

	"againrom/pkg/launch"
	"againrom/pkg/mod"
)

// optionView is how the starter keeps and shows one row of the launch
// settings table: the settings field holding its value, the control that
// edits it and its captions.
type optionView struct {
	key   string
	value func(*settings) any // *bool for a Switch, else *string
	edit  fieldID             // the field of a Number, Text or Arguments row
	act   actionKind          // the link of a Switch, Override or Choice row
	label captionID
	tip   captionID // what the row does
	empty captionID // what an empty field stands for
	// from is what a step of an empty Number goes from, step how far it goes;
	// zero is one.
	from, step int64
	// bounds marks a Number whose label takes Min and Max and whose refusal
	// takes them after the value.
	bounds bool
	// refusal is a value the game would refuse (a Number's takes the value);
	// clash is the value set while the row it excludes is on.
	refusal, clash captionID
	values         []captionID // each option's caption; empty shows the value
}

// optionViews has one view for every row of launch.Settings.
var optionViews = []optionView{
	{key: launch.Sound.Key, value: func(s *settings) any { return &s.Sound }, act: aSound, label: cSound, tip: cTipSound,
		values: []captionID{cValueDefault, cOn, cOff}},
	{key: launch.Volume.Key, value: func(s *settings) any { return &s.Volume }, edit: fVolume, label: cVolume, tip: cTipVolume,
		empty: cAsInGame, from: launch.MaxVolume, step: 10, refusal: cBadVolume},
	{key: launch.Movies.Key, value: func(s *settings) any { return &s.Movies }, act: aMovies, label: cMovies, tip: cTipMovies},
	{key: launch.Video.Key, value: func(s *settings) any { return &s.Video }, act: aVideo, label: cMissionMovies, tip: cTipVideo,
		values: []captionID{cValueNormal, "", ""}},
	{key: launch.Markers.Key, value: func(s *settings) any { return &s.Markers }, act: aMarkers, label: cMarkers, tip: cTipMarkers},
	{key: launch.Saves.Key, value: func(s *settings) any { return &s.Saves }, edit: fSaves, label: cSavesFolder, tip: cTipSaves, empty: cBesideProgram},
	{key: launch.Window.Key, value: func(s *settings) any { return &s.Windowed }, act: aWindowed, label: cWindowed, tip: cTipWindowed},
	{key: launch.CursorInWindow.Key, value: func(s *settings) any { return &s.CursorInWindow }, act: aCursorInWindow, label: cCursorInWindow, tip: cTipCursor},
	{key: launch.Mission.Key, value: func(s *settings) any { return &s.Mission }, edit: fMission, label: cMissionNumber, tip: cTipMission,
		empty: cFirstMission, refusal: cBadMission, clash: cPickerMission},
	{key: launch.Picker.Key, value: func(s *settings) any { return &s.Picker }, act: aPicker, label: cMapPicker, tip: cTipPicker},
	{key: launch.Chicken.Key, value: func(s *settings) any { return &s.Chicken }, act: aChicken, label: cChicken, tip: cTipChicken},
	{key: launch.SmoothRegen.Key, value: func(s *settings) any { return &s.SmoothRegen }, act: aSmoothRegen, label: cSmoothRegen, tip: cTipSmoothRegen},
	{key: launch.NetworkMapDebug.Key, value: func(s *settings) any { return &s.NetworkMapDebug }, act: aNetworkMapDebug, label: cNetworkMapDebug, tip: cTipNetworkMapDebug},
	{key: launch.Skill.Key, value: func(s *settings) any { return &s.Skill }, act: aSkill, label: cSkill, tip: cTipSkill,
		values: []captionID{cValueDefault, cValueBlade, cValueAxe, cValueBludgeon, cValuePike, cValueShooting}},
	{key: launch.ShopStockMultiplier.Key, value: func(s *settings) any { return &s.ShopStockMultiplier }, edit: fShopStockMultiplier,
		label: cShopStockMultiplier, tip: cTipShop, bounds: true, refusal: cBadShopStockMultiplier},
	{key: launch.Extra.Key, value: func(s *settings) any { return &s.Extra }, edit: fExtra, label: cExtraArgs, tip: cTipExtra, empty: cNothing, refusal: cExtraQuote},
	{key: launch.WindowFilter.Key, value: func(s *settings) any { return &s.WindowFilter }, act: aWindowFilter, label: cWindowFilter, tip: cTipFilter,
		values: []captionID{cValueCatmullRom, cValueMitchell}},
}

// settingsRowKind is what one line of a settings page shows.
type settingsRowKind int

const (
	rowSetting settingsRowKind = iota
	rowLanguage
	rowCloseOnPlay
	rowGameProgram
)

// settingsRow is one line of the settings.
type settingsRow struct {
	kind  settingsRowKind
	key   string // the launch setting of a rowSetting
	tab   int    // its tab of the page of all settings, by settingsTabs
	daily bool   // it stands on the first page of the settings too
}

// settingsTabs name the tabs of the page of all settings.
var settingsTabs = [...]captionID{cTabGame, cHeadAdvanced, cHeadStarter}

// settingsRows are the settings in the order both pages show them.
var settingsRows = []settingsRow{
	{key: launch.Sound.Key, daily: true},
	{key: launch.Volume.Key, daily: true},
	{key: launch.Movies.Key, daily: true},
	{key: launch.Video.Key},
	{key: launch.Markers.Key},
	{key: launch.Saves.Key},
	{key: launch.Window.Key, daily: true},
	{key: launch.CursorInWindow.Key},
	{kind: rowLanguage, tab: 2},
	{kind: rowCloseOnPlay, tab: 2, daily: true},
	{kind: rowGameProgram, tab: 2},
	{key: launch.Mission.Key, tab: 1},
	{key: launch.Picker.Key, tab: 1},
	{key: launch.Chicken.Key, tab: 1},
	{key: launch.SmoothRegen.Key, tab: 1},
	{key: launch.NetworkMapDebug.Key, tab: 1},
	{key: launch.Skill.Key, tab: 1},
	{key: launch.ShopStockMultiplier.Key, tab: 1},
	{key: launch.Extra.Key, tab: 1},
	{key: launch.WindowFilter.Key, tab: 1, daily: true},
}

// stepOption flips the Switch or steps the Override or Choice that the link act
// edits. It reports whether act is one of those links.
func (a *app) stepOption(act actionKind) bool {
	for _, v := range optionViews {
		if act == aNone || v.act != act {
			continue
		}
		st, _ := launch.ByKey(v.key)
		if st.Kind == launch.Switch {
			p := v.value(&a.s).(*bool)
			*p = !*p
			return true
		}
		a.s.setOption(st, st.Next(a.s.option(st)))
		return true
	}
	return false
}

// defaultOptions puts every line of the settings back but the starter's
// language, which is seen at once and has a switch of two words.
func (a *app) defaultOptions() {
	for _, st := range launch.Settings {
		a.s.setOption(st, st.Load(""))
	}
	program := a.s.Againrom
	a.s.CloseOnPlay, a.s.Againrom = false, ""
	if program != "" {
		a.probeVersion()
	}
}

// viewOf is the view of the row with key.
func viewOf(key string) optionView {
	for _, v := range optionViews {
		if v.key == key {
			return v
		}
	}
	panic("starter: no view of launch setting " + key)
}

// option is the text of the row st in s: a Switch as the settings file
// spells it.
func (s *settings) option(st launch.Setting) string {
	switch p := viewOf(st.Key).value(s).(type) {
	case *bool:
		return launch.FormatBool(*p)
	case *string:
		return *p
	}
	return ""
}

// setOption sets the row st in s to the text v.
func (s *settings) setOption(st launch.Setting, v string) {
	switch p := viewOf(st.Key).value(s).(type) {
	case *bool:
		*p = launch.ParseBool(v, false)
	case *string:
		*p = v
	}
}

// labelText is the label of the row st.
func (a *app) labelText(st launch.Setting, v optionView) string {
	if v.bounds {
		return a.t(v.label, st.Min, st.Max)
	}
	return a.t(v.label)
}

// refusalErr is the starter's caption for a value the launch table refuses.
func refusalErr(err error) error {
	r, ok := err.(*launch.Refusal)
	if !ok {
		return err
	}
	v := viewOf(r.Setting.Key)
	if r.Clash {
		if r.Setting.Kind == launch.Arguments {
			return captionErr(cExtraMode, r.Value)
		}
		return captionErr(v.clash)
	}
	if r.Setting.Kind != launch.Number {
		return captionErr(v.refusal)
	}
	if v.bounds {
		return captionErr(v.refusal, r.Value, r.Setting.Min, r.Setting.Max)
	}
	return captionErr(v.refusal, r.Value)
}

// field is what a typed value is: the text it holds, what an empty one stands
// for, the bounds of a number, what it refuses and what takes a new text in.
type field struct {
	text, empty string
	number      bool
	slow        bool // check reads the disk
	min, max    int64
	endless     bool // max does not count
	blank       bool // a number may be empty
	from, step  int64
	check       func(s string) error
	take        func(s string)
}

// fieldOf is the field id of the shown page, and whether there is one.
func (a *app) fieldOf(id fieldID) (field, bool) {
	switch {
	case id >= fSetting0:
		return a.modField(int(id - fSetting0))
	case id >= fFolder0 && id < fFolder0+frontGameCount:
		game := int(id - fFolder0)
		f := field{empty: a.t(cNoFolder), slow: true, check: func(s string) error {
			if s == "" {
				return nil
			}
			_, err := a.folderFit(s)
			return err
		}, take: func(s string) {
			if s != "" {
				a.front.want = game + 1
				a.takeFolder(s)
			}
		}}
		if b, ok := a.shownFolder(game); ok {
			f.text = b.Path
		}
		return f, true
	case id == fModsDir:
		// A line the package wrote itself is not shown as the player's.
		text, used := a.s.ModsDir, a.s.modsDir(a.selfDir())
		if used != strings.TrimSpace(text) {
			text = ""
		}
		return field{text: text, empty: used, take: func(s string) {
			a.s.ModsDir = s
			a.rescan()
		}}, true
	case id == fAgainrom:
		return field{text: a.s.Againrom, empty: a.t(cBesideStarter), take: func(s string) {
			a.s.Againrom = s
			a.probeVersion()
		}}, true
	}
	for _, v := range optionViews {
		if v.edit != id || id == fNone {
			continue
		}
		st, _ := launch.ByKey(v.key)
		f := field{text: a.s.option(st), number: st.Kind == launch.Number, min: int64(st.Min), max: int64(st.Max), endless: st.Max == 0, blank: st.Default == "",
			from: v.from, step: max(v.step, 1), check: func(s string) error {
				if _, err := st.Args(s); err != nil {
					return refusalErr(err)
				}
				return nil
			}, take: func(s string) { a.s.setOption(st, st.Load(s)) }}
		if v.empty != "" {
			f.empty = a.t(v.empty)
		}
		return f, true
	}
	return field{}, false
}

// modField is the field of the setting i of the mod whose settings are shown.
func (a *app) modField(i int) (field, bool) {
	id, decl, ok := a.panelSettings()
	if !ok || i >= len(decl) || decl[i].Kind != mod.KindInt {
		return field{}, false
	}
	st := decl[i]
	f := field{text: a.settingText(id, st), number: true, min: st.Min, max: st.Max, from: st.Default.Int, step: 1,
		check: func(s string) error {
			if s == "" {
				return nil
			}
			_, err := st.Parse(s)
			return err
		}, take: func(s string) {
			if s == "" {
				a.s.dropModValue(id, st.Key)
				return
			}
			*a.s.modValuePtr(id, st.Key, s) = s
		}}
	return f, true
}

// stepField moves the number id by its step and keeps it within its bounds; one
// that is no number is stepped from where an empty one is. Below the least
// stands the empty value, where there is one.
func (a *app) stepField(id fieldID, by int64) {
	f, ok := a.fieldOf(id)
	if !ok || !f.number {
		return
	}
	n, err := strconv.ParseInt(strings.TrimSpace(f.text), 10, 64)
	if err != nil {
		n = f.from
	}
	if by < 0 && f.blank && n <= f.min {
		f.take("")
		return
	}
	if by > 0 {
		n = min(n, math.MaxInt64-f.step) + f.step
	} else {
		n = max(n, math.MinInt64+f.step) - f.step
	}
	n = max(n, f.min)
	if f.endless {
		n = min(n, math.MaxInt)
	} else {
		n = min(n, f.max)
	}
	f.take(strconv.FormatInt(n, 10))
}

// rangeText says what a number may be.
func (a *app) rangeText(f field) string {
	switch {
	case f.endless:
		return a.t(cRangeFrom, f.min)
	case f.blank:
		return a.t(cRangeEmpty, f.min, f.max)
	}
	return a.t(cRange, f.min, f.max)
}

func (a *app) wrongNow(f field) error {
	switch {
	case f.slow:
		return a.wrong
	case f.check == nil:
		return nil
	}
	return f.check(strings.TrimSpace(a.draft))
}

// open begins typing in the field id.
func (a *app) open(id fieldID) {
	if f, ok := a.fieldOf(id); ok {
		a.focus, a.draft, a.dirty, a.front.told, a.wrong = id, f.text, true, false, nil
	}
}

// takeField takes the typed text and closes the field. A text it refuses stays
// open; the line under the page says why.
func (a *app) takeField() bool {
	f, ok := a.fieldOf(a.focus)
	a.dirty = a.dirty || a.focus != fNone
	if s := strings.TrimSpace(a.draft); ok && s != strings.TrimSpace(f.text) {
		if f.check != nil {
			if err := f.check(s); err != nil {
				if f.slow {
					a.wrong, a.front.told = err, false
				}
				return false
			}
		}
		a.focus = fNone
		f.take(s)
		a.keep()
		return true
	}
	a.focus = fNone
	return true
}
