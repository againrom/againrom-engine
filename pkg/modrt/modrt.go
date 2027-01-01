// Package modrt runs mods: it orders the resolved mods, executes each mod's
// Starlark entry file and calls init(game, settings), and returns the rules the
// mods set together with the mod set a save records.
//
// A script reaches the game through three values only. settings holds the mod's
// own resolved settings. game.rules holds the declared rule parameters; each is
// an integer within a declared range and every other type or value is a script
// error. game.data.add reads one of the mod's data files, which add the items,
// screens, companion join conditions or hero bodies the file describes, or
// edit the characters it names. The interpreter is given no file, network, clock or
// randomness: the
// predeclared names are the Starlark language's own, load() reads only files of
// the mod's own folder, and a script that runs too long or holds too much is
// stopped. After a
// mod's init returns, the values it built and its handle on game are frozen.
//
// This is the only package that imports the interpreter. The simulation never
// sees it: it receives the finished rules.Rules value and nothing else.
package modrt

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"go.starlark.net/resolve"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

// EntryName is the entry file of a mod that does not name one.
const EntryName = mod.EntryName

// MaxSteps bounds the work one mod's script may do.
const MaxSteps = 20_000_000

// Options configures a run.
type Options struct {
	Draft *mod.FolderDraft
	// Authoring reads one project's data in the editor's base context without
	// requiring its target base or companion mods to be active in that editor.
	Authoring bool
	// Print receives the lines of the script's print function, each after its
	// file and line. Nil discards them.
	Print  func(modID, msg string)
	Report func(string)
	Trace  func(string)
}

// Result is what running a mod set produced.
type Result struct {
	Views      []modui.Entry
	PageErrors []string
	pageItems  []pageItem
	// Rules are the parameters the mods set; the original game's when no mod
	// sets one.
	Rules rules.Rules
	// Set describes the active mods in load order with their settings.
	Set mod.Set
	// Ordered are the mods in load order.
	Ordered []mod.Entry
	// Data is what the mods' data files declare, each kind of
	// mod.DataKinds in load order, with the order the mods state.
	mod.Data
	// Files are the install files the mods carry for the base's language, in
	// load order, with the order the mods state.
	Files     mod.FileData
	Warnings  []string
	Providers []string
}

// Load orders mods for the base, resolves their settings from given and runs
// each mod in order. Every refusal names the mod, and a script error names the
// file and line.
func Load(mods []mod.Entry, base string, given []mod.SettingFlag, opt Options) (Result, error) {
	if len(mods) == 0 {
		if len(given) != 0 {
			return Result{}, fmt.Errorf("-mod-setting names mod %q, which is not enabled", given[0].Mod)
		}
		return Result{Rules: rules.Default(), Set: mod.Set{Base: base}}, nil
	}
	dirs := make([]string, 0, len(mods))
	for _, m := range mods {
		dirs = append(dirs, m.Dir)
	}
	release, err := mod.HoldDraft(dirs, opt.Draft)
	if err != nil {
		return Result{}, err
	}
	defer release()
	ordering := mods
	if opt.Authoring {
		if len(mods) != 1 {
			return Result{}, fmt.Errorf("authoring loads one project")
		}
		src, _, err := mod.ReadInside(mods[0].Dir, mod.ManifestName)
		if err != nil {
			return Result{}, err
		}
		if _, err := mod.ParseManifest(src, true); err != nil {
			return Result{}, err
		}
		ordering = append([]mod.Entry(nil), mods...)
		m := &ordering[0].Manifest
		m.AppliesTo, m.Requires, m.Conflicts, m.LoadAfter = []string{"common"}, nil, nil, nil
	}
	order := mod.Order(ordering, base)
	if err := order.Err(); err != nil {
		return Result{}, err
	}
	ordered := order.Mods
	if opt.Authoring {
		ordered = mods
	}
	byMod := map[string]map[string]string{}
	enabled := map[string]bool{}
	for _, m := range ordered {
		enabled[m.Manifest.ID] = true
	}
	for _, g := range given {
		if !enabled[g.Mod] {
			return Result{}, fmt.Errorf("-mod-setting %s.%s names a mod that is not enabled", g.Mod, g.Key)
		}
		if byMod[g.Mod] == nil {
			byMod[g.Mod] = map[string]string{}
		}
		if _, dup := byMod[g.Mod][g.Key]; dup {
			return Result{}, fmt.Errorf("-mod-setting %s.%s is given twice", g.Mod, g.Key)
		}
		byMod[g.Mod][g.Key] = g.Value
	}
	sh := &shared{params: rules.Defaults(), lang: LanguageFor(base)}
	set := mod.Set{Base: base}
	var live, globals []rules.LiveField
	var warnings, pageErrors []string
	var pageItems []pageItem
	for _, m := range ordered {
		id := m.Manifest.ID
		decl, err := mod.LoadSettings(m.Dir, m.Manifest.API)
		if err != nil {
			return Result{}, mod.InMod(id, err)
		}
		memory, err := mod.LoadState(m.Dir, m.Manifest.API)
		if err != nil {
			return Result{}, mod.InMod(id, err)
		}
		start, presses := len(live), len(sh.presses)
		var lookup func(string) (string, bool)
		for _, s := range decl {
			if s.Scope == "" {
				continue
			}

			if len(s.Choices) > 0 && lookup == nil {
				lookup, err = mod.TextLookup(m.Dir, sh.lang)
				if err != nil {
					return Result{}, mod.InMod(id, err)
				}
			}
			live = append(live, liveField(id, sh.lang, s, lookup))
		}

		for _, s := range memory {
			f := liveField(id, sh.lang, s, nil)
			f.State, f.Mission = true, s.Scope == "mission"
			live = append(live, f)
		}
		values, err := mod.ResolveSettings(id, decl, byMod[id])
		if err != nil {
			return Result{}, err
		}
		digest, err := mod.ContentDigest(m.Dir)
		if err != nil {
			return Result{}, mod.InMod(id, err)
		}
		files, err := mod.ReadInstallFiles(id, m.Manifest.Density(), m.Dir, sh.lang)
		if err != nil {
			return Result{}, err
		}
		sh.files.Files = append(sh.files.Files, files...)
		data, err := readBesideManifest(m, values, sh)
		if err != nil {
			return Result{}, err
		}
		var script *scriptLimits
		if m.Manifest.API >= 2 {
			script = &scriptLimits{decl: decl, memory: slices.Clone(memory), draw: drawChecks{texts: textsOf(m.Dir)}}
			for _, g := range sh.data.Globals.Of(id) {
				script.memory = append(script.memory, mod.Setting{Key: g.Name})
			}
		}
		state, err := runMod(m, values, sh, opt, data, script)
		if err != nil {
			return Result{}, err
		}
		for _, global := range sh.data.Globals.Of(id) {
			for _, s := range memory {
				if global.Name == s.Key {
					return Result{}, mod.InMod(id, fmt.Errorf("%s and %s both declare %q", mod.StateName, mod.GlobalsFile, s.Key))
				}
			}
		}
		state = state || start != len(live) || presses != len(sh.presses) || data.state || mod.FilesChangeState(files)
		tree, err := mod.OpenTree(m.Dir)
		if err != nil {
			return Result{}, err
		}
		description, err := tree.Describe()
		if err != nil {
			return Result{}, mod.InMod(id, err)
		}
		for _, w := range description.Warnings {
			warnings = append(warnings, fmt.Sprintf("mod %q: %s", id, w))
		}
		state = state || !data.maps && description.HoldsDialogues()
		var held []string
		for _, f := range description.Files {
			held = append(held, f.Path)
		}
		for _, w := range mod.MapWarnings(mod.MapList(held, id, sh.data.Missions)) {
			warnings = append(warnings, fmt.Sprintf("mod %q: %s", id, w))
		}
		rest, materials, err := tree.Rest(id, sh.data)
		if err != nil {
			return Result{}, mod.InMod(id, err)
		}
		// A manifest naming the other game's folder keeps the digest that
		// covered that line, so saves made under it still match.
		withPath := ""
		if m.Manifest.SecondGame != "" {
			if v, err := tree.Draft().Digest(); err != nil {
				return Result{}, mod.InMod(id, err)
			} else if v != digest {
				withPath = v
			}
		}
		entry := mod.SetEntry{ID: id, Version: m.Manifest.Version, Digest: digest, DigestWithPath: withPath, Settings: values, StateFree: !state && !data.maps, MapsOnly: !state && data.maps,
			Rest: rest, Materials: materials}
		if script != nil {
			entry.IncludeScripts(script.files)
			own := slices.Clone(live[start:])
			if len(script.files) != 0 {
				for _, g := range sh.data.Globals.Of(id) {
					own = append(own, globalField(g))
				}
				globals = append(globals, own[len(live)-start:]...)
			}
			faults, notes := script.draw.errors(id, script.pages, own, &pageItems)
			pageErrors, warnings = append(pageErrors, faults...), append(warnings, notes...)
			pageItems = append(pageItems, script.pressNames(id)...)
		}
		set.Mods = append(set.Mods, entry)
	}
	r, err := rules.New(sh.params)
	if err != nil {
		return Result{}, fmt.Errorf("the mods set rules the game refuses: %w", err)
	}
	precedence := mod.PrecedenceOf(ordered)
	var providers []string
	var digest string
	if len(sh.listeners) > 0 || len(sh.questions) > 0 || len(live) > 0 || len(sh.presses) > 0 {
		digest = set.Marked().Digest()
	}
	if len(live)+len(globals) > 0 {
		slices.SortFunc(live, func(a, b rules.LiveField) int {
			if a.State != b.State {
				if a.State {
					return 1
				}
				return -1
			}
			if a.Mod != b.Mod {
				return strings.Compare(a.Mod, b.Mod)
			}
			return strings.Compare(a.Key, b.Key)
		})
		// The globals come last: the number of every other field is the one a
		// save knows it by.
		live = append(live, globals...)
		r = r.WithLiveFields(live, digest)
		shared, hero := false, false
		for i, s := range live {
			sh.live = append(sh.live, boundSetting{int32(i), s})
			if s.State {
				continue
			}
			shared, hero = shared || !s.Hero, hero || s.Hero
		}
		if shared {
			sh.views = append(sh.views, modui.Entry{Place: "settings", Live: true})
		}
		if hero {
			sh.views = append(sh.views, modui.Entry{Place: "hero", Hero: "any", Live: true})
		}
	}
	for _, p := range append(sh.questions, sh.listeners...) {
		p.live, p.memory = sh.liveOf(p.Mod, false), sh.liveOf(p.Mod, true)
		r = r.WithDecision(p.kind, p.bind(opt, digest, r.Decision(p.kind)))
		providers = append(providers, fmt.Sprintf("%s: %s/%s", p.name, p.Mod, p.Position()))
	}
	if d, ok := sh.pressing(opt, digest); ok {
		r = r.WithDecision(rules.Pressing, d)
	}
	sh.data.SetOrder(precedence)
	if !sh.data.Missions.Empty() || !sh.data.Documents.Empty() {
		requires := mod.RequiresOf(ordered)
		if !opt.Authoring {
			if err := sh.data.Documents.CheckSources(requires); err != nil {
				return Result{}, err
			}
		}
		if !sh.data.Missions.Empty() {
			sh.data.Missions.Requires = requires
			sh.data.Missions.OwnOrder = mod.OwnOrderOf(ordered, base)
		}
	}
	if !sh.files.Empty() {
		sh.files.Order = precedence
	}
	return Result{Views: sh.views, PageErrors: pageErrors, pageItems: pageItems, Rules: r, Set: set, Ordered: ordered, Data: sh.data, Files: sh.files, Warnings: warnings, Providers: providers}, nil
}

// LanguageFor is the language a mod's text is read in on a base: the locale
// whose code ends the base id, else the reference language.
func LanguageFor(base string) string {
	if l, ok := locale.ByBaseSuffix(base); ok {
		return l.Code
	}
	return locale.Fallback
}

// shared holds what every mod's game handle edits.
type shared struct {
	views  []modui.Entry
	live   []boundSetting
	params rules.Params
	lang   string
	data   mod.Data
	files  mod.FileData
	// questions are asked from the last mod back until one answers.
	questions []provider
	listeners []provider
	presses   []pagePress
}

// ruleField declares one parameter of game.rules. Adding a parameter is adding
// an entry here and a field to rules.Params.
type ruleField struct {
	name     string
	min, max int64
	get      func(rules.Params) int64
	set      func(*rules.Params, int64)
}

var ruleFields = []ruleField{
	{
		name: "skill_cap",
		min:  int64(rules.MinSkillCap), max: int64(rules.MaxSkillCap),
		get: func(p rules.Params) int64 { return int64(p.SkillCap) },
		set: func(p *rules.Params, v int64) { p.SkillCap = int32(v) },
	},
	{
		name: "abandon", min: 0, max: 1,
		get: func(p rules.Params) int64 { return int64(p.Abandon) },
		set: func(p *rules.Params, v int64) { p.Abandon = int32(v) },
	},
}

// FieldNames lists the parameters game.rules declares, in order.
func FieldNames() []string {
	out := make([]string, len(ruleFields))
	for i, f := range ruleFields {
		out[i] = f.name
	}
	return out
}

func fieldByName(name string) *ruleField {
	for i := range ruleFields {
		if ruleFields[i].name == name {
			return &ruleFields[i]
		}
	}
	return nil
}

// gameValue is the game argument of init.
type gameValue struct {
	rules *rulesValue
	data  *dataValue
}

func (g *gameValue) String() string        { return "<game>" }
func (g *gameValue) Type() string          { return "game" }
func (g *gameValue) Freeze()               { g.rules.Freeze(); g.data.Freeze() }
func (g *gameValue) Truth() starlark.Bool  { return true }
func (g *gameValue) Hash() (uint32, error) { return 0, errors.New("unhashable type: game") }
func (g *gameValue) AttrNames() []string   { return []string{"data", "rules"} }
func (g *gameValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "rules":
		return g.rules, nil
	case "data":
		return g.data, nil
	}
	return nil, nil
}

// rulesValue is game.rules: a record of integer parameters, each assigned
// within its declared range.
type rulesValue struct {
	sh     *shared
	frozen bool
	// state is set when the script sets a rule.
	state *bool
}

func (r *rulesValue) String() string        { return "<game.rules>" }
func (r *rulesValue) Type() string          { return "game.rules" }
func (r *rulesValue) Freeze()               { r.frozen = true }
func (r *rulesValue) Truth() starlark.Bool  { return true }
func (r *rulesValue) Hash() (uint32, error) { return 0, errors.New("unhashable type: game.rules") }

func (r *rulesValue) AttrNames() []string {
	names := FieldNames()
	sort.Strings(names)
	return names
}

func (r *rulesValue) Attr(name string) (starlark.Value, error) {
	f := fieldByName(name)
	if f == nil {
		return nil, starlark.NoSuchAttrError(fmt.Sprintf("game.rules has no parameter %q (declared: %s)", name, strings.Join(FieldNames(), ", ")))
	}
	return starlark.MakeInt64(f.get(r.sh.params)), nil
}

func (r *rulesValue) SetField(name string, val starlark.Value) error {
	f := fieldByName(name)
	if f == nil {
		return starlark.NoSuchAttrError(fmt.Sprintf("game.rules has no parameter %q (declared: %s)", name, strings.Join(FieldNames(), ", ")))
	}
	if r.frozen {
		return fmt.Errorf("game.rules.%s cannot be set: the rules are frozen once init has returned", name)
	}
	i, ok := val.(starlark.Int)
	if !ok {
		return fmt.Errorf("game.rules.%s must be an int, got %s", name, val.Type())
	}
	n, ok := i.Int64()
	if !ok || n < f.min || n > f.max {
		return fmt.Errorf("game.rules.%s: %s is outside the declared range %d..%d", name, i.String(), f.min, f.max)
	}
	f.set(&r.sh.params, n)
	if r.state != nil {
		*r.state = true
	}
	return nil
}

var fileOptions = &syntax.FileOptions{}

// runMod executes one mod's entry file and its init, and reports whether the
// script set a rule. Held data determines its own state mark.
func runMod(m mod.Entry, values []mod.SettingValue, sh *shared, opt Options, data *dataValue, script *scriptLimits) (state bool, err error) {
	id := m.Manifest.ID
	entry := m.Manifest.Entry
	if entry == "" {
		t, err := mod.OpenTree(m.Dir)
		if err != nil {
			return false, mod.InMod(id, err)
		}
		if _, err := t.Stat(EntryName); err != nil {
			return false, nil
		}
		entry = EntryName
	}
	l := &loader{id: id, dir: m.Dir, opt: opt, cache: map[string]*module{}, watch: newHeldWatch(), script: script}
	src, rel, err := l.read(entry)
	if err != nil {
		if l.script != nil {
			return false, mod.InMod(id, fmt.Errorf("%s:1: %w", entry, err))
		}
		return false, mod.InMod(id, fmt.Errorf("entry %s: %w", entry, err))
	}
	thread := l.newThread()
	thread.SetLocal("pages", script)
	thread.SetLocal("lang", sh.lang)
	if script != nil {
		thread.SetLocal("texts", script.draw.texts)
	}
	globals, err := l.execFile(thread, rel, src)
	if err != nil {
		return false, describe(id, err)
	}
	initFn, ok := globals["init"].(starlark.Callable)
	if l.script == nil && !ok {
		return false, mod.InMod(id, fmt.Errorf("%s defines no init(game, settings)", rel))
	}
	dict := starlark.StringDict{}
	for _, v := range values {
		switch v.Value.Kind {
		case mod.KindInt:
			dict[v.Key] = starlark.MakeInt64(v.Value.Int)
		case mod.KindBool:
			if l.script != nil {
				dict[v.Key] = flagValue(v.Value.Bool)
			} else {
				dict[v.Key] = starlark.Bool(v.Value.Bool)
			}
		default:
			dict[v.Key] = starlark.String(v.Value.Str)
		}
	}
	settings := record(dict)
	if l.script != nil {
		settings.Freeze()
		state, err = l.register(rel, globals, settings, sh)
		if err != nil || globals["init"] == nil {
			return state, err
		}
	}
	data.loader = l
	game := &gameValue{rules: &rulesValue{sh: sh, state: &state}, data: data}
	if _, err := starlark.Call(thread, initFn, starlark.Tuple{game, settings}, nil); err != nil {
		game.Freeze()
		return false, describe(id, err)
	}
	game.Freeze()
	settings.Freeze()
	return state, nil
}

// module is a loaded file's globals, or the error loading it gave.
type module struct {
	globals starlark.StringDict
	err     error
	loading bool
}

type loader struct {
	id     string
	dir    string
	opt    Options
	cache  map[string]*module
	watch  *heldWatch
	script *scriptLimits
	print  *printing
}

func (l *loader) newThread() *starlark.Thread {
	t := &starlark.Thread{Name: l.id}
	if l.script == nil {
		t.OnMaxSteps = l.watch.step
		t.SetMaxExecutionSteps(1)
	} else {
		limitThread(t, 1_000_000)
	}
	if l.print == nil {
		l.print = &printing{}
		if show := l.opt.Print; show != nil {
			l.print.tell = func(line string) { show(l.id, line) }
		}
	}
	l.print.run(t)
	t.Load = l.load
	return t
}

// read returns the bytes of a file of the mod, its folder or its RES file,
// and its clean relative slash path; see mod.ReadInside.
func (l *loader) read(name string) ([]byte, string, error) {
	return mod.ReadInside(l.dir, name)
}

func (l *loader) load(thread *starlark.Thread, name string) (starlark.StringDict, error) {
	if !strings.HasSuffix(name, ".star") {
		return nil, fmt.Errorf("load(%q): only .star files of the mod folder can be loaded", name)
	}
	src, rel, err := l.read(name)
	if err != nil {
		return nil, fmt.Errorf("load(%q): %w", name, err)
	}
	if c, ok := l.cache[rel]; ok {
		if c.loading {
			return nil, fmt.Errorf("load(%q): cycle: the file is already being loaded", name)
		}
		return c.globals, c.err
	}
	c := &module{loading: true}
	l.cache[rel] = c
	c.globals, c.err = l.execFile(thread, rel, src)
	if c.err != nil {
		c.err = errors.New(where(c.err))
	}
	c.loading = false
	return c.globals, c.err
}

// describe turns an interpreter error into one that names the mod, the file and
// the line of the failing statement.
func describe(modID string, err error) error {
	return mod.WithWords(mod.InMod(modID, errors.New(where(err))), err)
}

// where renders an interpreter error as "file:line: message".
func where(err error) string {
	var fe *mod.ItemFileError
	if errors.As(err, &fe) {
		return fe.Error()
	}
	var ev *starlark.EvalError
	if errors.As(err, &ev) {
		msg := ev.Msg
		if rest, ok := strings.CutPrefix(msg, "global variable "); ok {
			if name, ok := strings.CutSuffix(rest, " referenced before assignment"); ok {
				msg += "; define " + name + " above this line, or load it from another file"
			}
		}
		for i := len(ev.CallStack) - 1; i >= 0; i-- {
			p := ev.CallStack[i].Pos
			if p.Filename() != "<builtin>" {
				return fmt.Sprintf("%s:%d: %s", p.Filename(), p.Line, msg)
			}
		}
		return msg
	}
	var se syntax.Error
	if errors.As(err, &se) {
		return fmt.Sprintf("%s:%d: %s", se.Pos.Filename(), se.Pos.Line, se.Msg)
	}
	var rl resolve.ErrorList
	if errors.As(err, &rl) && len(rl) > 0 {
		return fmt.Sprintf("%s:%d: %s", rl[0].Pos.Filename(), rl[0].Pos.Line, rl[0].Msg)
	}
	return err.Error()
}
