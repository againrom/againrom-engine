package game

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// Local persisted game preferences (1018 spec behaviour 4).
//
// THE FILE HOLDS ONLY THE OPTIONS THIS BUILD ACTUALLY CONSUMES. TipsMode,
// GameSpeed, WimpyMode, FormationMode, ShowAllHitPoints, ShowFlyingHP,
// ShowTimeFlow, TooltipDelay and the local audio master controls are consumed.
// Unknown key/value pairs survive writes; line order and comments do not.

// OptionsStore is the small persisted-preference store beside saves/.
type OptionsStore struct {
	Path        string
	originalDir string
	profile     *runtimeProfileAccess
	// report is nil until a window is wired.
	report func(error)
	// inline tells whether a key's write runs before the key returns, as in
	// deterministic runs. It is nil until a window is wired, and then nothing
	// tells the end of a late write.
	inline func() bool
	// late is set by fromKey: update leaves the change to the writer.
	late bool
	// words says a refusal the player sees.
	words words.Book
}

// keep reports a key's change the store refused; the value stays in force.
func (s OptionsStore) keep(err error) {
	if s.report != nil && err != nil {
		s.report(err)
	}
}

const optionsFileName = "options.txt"

// DefaultOptionsPath is the store beside saves/, not inside it: DefaultSaveDir
// resolves the saves directory itself (override forwarded unchanged, so
// cmd/againrom's own -saves flag places the two consistently), and this
// takes the parent of whatever that answers — beside the running executable,
// beside the working directory for a `go run` launch, or beside an
// overridden saves directory.
func DefaultOptionsPath(saveDirOverride string) (string, error) {
	dir, err := DefaultSaveDir(saveDirOverride)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dir), optionsFileName), nil
}

// optionsReadFile is the read seam of readFile.
var optionsReadFile = os.ReadFile

// errOptionsUnchanged is returned by an update callback that changed nothing,
// so update writes nothing and reports success.
var errOptionsUnchanged = errors.New("options unchanged")

// update is the one read-modify-write of the options file. A missing file
// starts from an empty map. A file that exists and cannot be read is left as
// it is and the read error is returned: writing from an empty map would drop
// every other preference. So is one another program wrote since it was read.
// A change made in place comes after the changes of keys that wait.
func (s OptionsStore) update(change optionsChange) error {
	if s.Path == "" {
		return errors.New("no options path configured")
	}
	w := s.writer()
	if s.late {
		w.later(s, change)
		return nil
	}
	w.queue.wait()
	return w.write(s, change)
}

// readAll is the options with every change made so far.
func (s OptionsStore) readAll() (map[string]string, error) {
	if s.Path == "" {
		return map[string]string{}, nil
	}
	w := s.writer()
	w.queue.wait()
	w.disk.Lock()
	defer w.disk.Unlock()
	return s.readFile()
}

func (s OptionsStore) readFile() (map[string]string, error) {
	m := map[string]string{}
	b, err := optionsReadFile(s.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return m, nil
		}
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		k, v, ok := strings.Cut(line, "=")
		if !ok || k == "" {
			continue
		}
		m[k] = v
	}
	return m, nil
}

// optionInt is an integer options key with its range: outside it a stored
// value reads as absent and a write is refused.
type optionInt struct {
	key    string
	lo, hi int
}

type optionValue struct {
	optionInt
	value int
}

func (k optionInt) at(value int) optionValue { return optionValue{k, value} }

func (k optionInt) read(m map[string]string) (int, bool) {
	v, err := strconv.Atoi(m[k.key])
	return v, err == nil && v >= k.lo && v <= k.hi
}

func (s OptionsStore) readInt(k optionInt, fallback int) (int, error) {
	m, err := s.readAll()
	if err != nil {
		return fallback, err
	}
	if v, ok := k.read(m); ok {
		return v, nil
	}
	return fallback, nil
}

// switchAt is an on/off option as the value setInts writes: 0 or 1.
func switchAt(key string, on bool) optionValue { return optionInt{key, 0, 1}.at(boolOption(on)) }

// readSwitch is the stored on/off option, or fallback where none is stored.
func (s OptionsStore) readSwitch(key string, fallback bool) (bool, error) {
	v, err := s.readInt(optionInt{key, 0, 1}, boolOption(fallback))
	return v != 0, err
}

// setInts refuses any value out of range, then writes all in one update.
func (s OptionsStore) setInts(values ...optionValue) error {
	for _, v := range values {
		if v.value < v.lo || v.value > v.hi {
			return fmt.Errorf("option %s value %d outside [%d,%d]", v.key, v.value, v.lo, v.hi)
		}
	}
	return s.update(func(m map[string]string) error {
		for _, v := range values {
			m[v.key] = strconv.Itoa(v.value)
		}
		return nil
	})
}

// readText is the stored text option, empty when none.
func (s OptionsStore) readText(key string) (string, error) {
	m, err := s.readAll()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(m[key]), nil
}

// setText stores a one-line text option; an empty value forgets it.
func (s OptionsStore) setText(key, value string) error {
	return s.update(func(m map[string]string) error {
		if m[key] == value {
			return errOptionsUnchanged
		}
		if value == "" {
			delete(m, key)
		} else {
			m[key] = value
		}
		return nil
	})
}

// netAddressOption is the TCP/IP Settings address last confirmed (MENU-558).
const netAddressOption = "NetAddress"

func (s OptionsStore) NetAddress() (string, error) { return s.readText(netAddressOption) }
func (s OptionsStore) SetNetAddress(address string) error {
	return s.setText(netAddressOption, address)
}

// writeAll writes m over the options file, only while that is still was where
// it is given.
func (s OptionsStore) writeAll(m map[string]string, was ...*hostfile.State) error {
	if s.Path == "" {
		return errors.New("no options path configured")
	}
	delete(m, frameSmoothingKey)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\n", k, m[k])
	}
	dir, err := namedSaveDirectory(filepath.Dir(s.Path), []string{s.originalDir}, s.profile)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, filepath.Base(s.Path))
	target := namedSaveTarget{path: path, data: []byte(b.String())}
	target.before, err = os.Lstat(path)
	if err == nil {
		if !hostfile.IsFile(target.before) {
			return fmt.Errorf("options target is not a regular file")
		}
		target.old, err = os.ReadFile(path)
		if err != nil {
			return err
		}
		target.oldHash = sha256.Sum256(target.old)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(was) != 0 && *was[0] != *target.was() {
		return &hostfile.ChangedError{Path: path}
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	identity, err := resolveSaveDirectory(dir)
	if err != nil {
		return err
	}
	if _, err := namedSaveDirectory(identity.path, []string{s.originalDir}, s.profile); err != nil {
		return err
	}
	return commitNamedSaveSet(identity, []namedSaveTarget{target}, []string{s.originalDir}, osNamedSaveFiles{}, s.profile)
}

// tipsModeKey is TOWN-186's own registry value name, unchanged.
const tipsModeKey = "TipsMode"
const textSmoothingKey = "TextSmoothing"

// frameSmoothingKey is obsolete. The mission preference wins, including its
// default when absent; the next ordinary options write drops the old key.
const frameSmoothingKey = "FrameSmoothing"

// smoothingSwitches keeps the separate glyph-overlay preference, negated.
type smoothingSwitches struct {
	text bool
}

// gameSpeedKey is TOWN-186's own registry value name, unchanged. The local
// file stores this build's complete normal cadence rung rather than the
// unpaced owner-loop selector: the ladder deliberately extends beyond the
// original's nine shipped speed indexes, and every one of its rungs remains a
// normal deadline-paced speed.
const gameSpeedKey = "GameSpeed"

// wimpyModeKey is TOWN-186's own registry value name, unchanged. The local
// value is the current label in Ctrl+W's Off/Low/High cycle. Reading it does
// not rewrite a loaded world's canonical thresholds; only the next player
// command does that.
const wimpyModeKey = "WimpyMode"

const (
	wimpyModeOff = iota
	wimpyModeLow
	wimpyModeHigh
)

var (
	gameSpeedOption = optionInt{gameSpeedKey, terrain.CadenceRungMin, terrain.CadenceRungMax}
	wimpyModeOption = optionInt{wimpyModeKey, wimpyModeOff, wimpyModeHigh}
)

func defaultGameSpeedRung() int {
	return terrain.DefaultCadenceRung
}

// TipsMode reads the stored preference.
func (s OptionsStore) TipsMode() (bool, error) {
	return s.readSwitch(tipsModeKey, true)
}

// TextSmoothing reads owner decision method C's own stored preference
// (DIV-1385), the presentation-layer text overlay's on/off switch. It
// defaults true (on), the same shape TipsMode gives an old options file that
// predates its own key: absent or malformed reads as the new default rather
// than silently turning it off.
func (s OptionsStore) TextSmoothing() (bool, error) {
	return s.readSwitch(textSmoothingKey, true)
}

// SetTextSmoothing writes the preference, keeping every other key already in
// the file untouched.
func (s OptionsStore) SetTextSmoothing(on bool) error {
	return s.setSwitch(textSmoothingKey, on)
}

// FrameSmoothing reads the shared Smoothing preference. The obsolete frame
// key has no influence on it.
func (s OptionsStore) FrameSmoothing() (bool, error) {
	value, err := s.gameOptionValue(ui.GameOptionSmoothing)
	return value != 0, err
}

// SetFrameSmoothing writes the choice, keeping every other key in the file.
func (s OptionsStore) SetFrameSmoothing(on bool) error {
	return s.setGameOption(ui.GameOptionSmoothing, boolOption(on))
}

func (s OptionsStore) setSwitch(key string, on bool) error {
	return s.setInts(switchAt(key, on))
}

// SetTipsMode writes the preference, keeping every other key already in the
// file untouched.
func (s OptionsStore) SetTipsMode(on bool) error {
	return s.setSwitch(tipsModeKey, on)
}

// GameSpeed reads the normal deadline-paced cadence rung. A missing store,
// key, malformed integer or value outside the complete ladder all answer the
// existing shipped default; a damaged preference must never select an edge
// speed merely because it was out of range. The unpaced selector has no key
// and cannot be restored through this method.
func (s OptionsStore) GameSpeed() (int, error) {
	return s.readInt(gameSpeedOption, defaultGameSpeedRung())
}

// SetGameSpeed persists one normal cadence rung while preserving every other
// option. Invalid caller values are refused rather than clamped: clamping a
// corrupted value here would make a later process treat an unintended ladder
// edge as a deliberate player choice.
func (s OptionsStore) SetGameSpeed(rung int) error { return s.setInts(gameSpeedOption.at(rung)) }

// WimpyMode reads Ctrl+W's current persisted label. Missing, malformed and
// out-of-range values all answer Off, the inert fallback: a damaged process
// preference must not silently arm retreat. This method returns only the
// cycle state and never applies it to a world.
func (s OptionsStore) WimpyMode() (int, error) { return s.readInt(wimpyModeOption, wimpyModeOff) }

// SetWimpyMode persists one decoded retreat-mode label while preserving every
// other option. Invalid values are refused rather than folded onto a real
// label.
func (s OptionsStore) SetWimpyMode(mode int) error { return s.setInts(wimpyModeOption.at(mode)) }

// LoadOptions reads the process preferences cached by FrontEnd. Called once
// after Options is set (cmd/againrom's own wiring, on SaveSeams's own
// precedent — the store's location is a main-package concern, not
// NewFrontEnd's). A FrontEnd a test builds by hand and never calls this keeps
// both zero-value defaults: tips shown and retreat Off.
//
// Loading WimpyMode deliberately changes no world and no entity threshold.
// It is only the current label from which the next Ctrl+W press cycles; a
// loaded world's canonical Withdraw/Wimpy values remain the save's values
// until an ordinary parameter-3 command is executed.
func (f *FrontEnd) LoadOptions() {
	if f == nil {
		return
	}
	on, _ := f.Options.TipsMode()
	f.tipsOff = !on
	smoothing, _ := f.Options.TextSmoothing()
	f.smoothingOff.text = !smoothing
	acknowledgments, _ := f.Options.Acknowledgments()
	f.speech.acknowledgmentsOff = !acknowledgments
	f.loadGameOptions()
}

// TipsOff is the permanent suppression's current state (1018 spec behaviour
// 4). A room reads this at its own entry, on TOWN-186's own gate-tested-at-
// construction reading: toggling it does not retroactively hide an already
// open panel.
func (f *FrontEnd) TipsOff() bool { return f != nil && f.PersistenceContext.tipsOffNow() }

func (p *PersistenceContext) tipsOffNow() bool { return p.tipsOff }

// SetTipsOff updates the cached flag and persists it; a store with no Path
// writes nothing.
func (f *FrontEnd) SetTipsOff(off bool) {
	if f == nil {
		return
	}
	f.PersistenceContext.setTipsOff(off)
}

func (p *PersistenceContext) setTipsOff(off bool) {
	p.tipsOff = off
	p.Options.keep(p.Options.fromKey().SetTipsMode(!off))
}
