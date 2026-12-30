package mod

import (
	"againrom/pkg/ini"
	"againrom/pkg/locale"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var settingKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ValidSettingKey reports whether key can name a setting.
func ValidSettingKey(key string) bool { return settingKeyPattern.MatchString(key) }

// Kind is the type of a setting.
type Kind int

// The setting types.
const (
	KindInt Kind = iota
	KindBool
	KindChoice
)

func (k Kind) String() string { return [...]string{"int", "bool", "choice"}[k] }

// Value is a setting's value: one of an integer, a boolean or a string.
type Value struct {
	Kind Kind
	Int  int64
	Bool bool
	Str  string
}

// String is the canonical text of the value, the form -mod-setting reads back.
func (v Value) String() string {
	switch v.Kind {
	case KindInt:
		return strconv.FormatInt(v.Int, 10)
	case KindBool:
		return strconv.FormatBool(v.Bool)
	}
	return v.Str
}

// Setting is one declared knob of a mod.
type Setting struct {
	Scope    string
	RuleOnly bool
	Key      string
	// Labels holds the label per locale code; the reference language's
	// label is also what a plain string sets.
	Labels   map[string]string
	Kind     Kind
	Default  Value
	Min, Max int64    // KindInt only
	Choices  []string // KindChoice only
}

// Label is the setting's label in lang, a locale code; a language the mod
// gave no label for reads the reference language's label, then any other
// language's, then the key.
func (s Setting) Label(lang string) string {
	if v := s.Labels[lang]; v != "" {
		return v
	}
	if v := s.Labels[locale.Fallback]; v != "" {
		return v
	}
	for _, l := range locale.All() {
		if v := s.Labels[l.Code]; v != "" {
			return v
		}
	}
	return s.Key
}

// Parse reads text as a value of the setting. The error says what is allowed.
func (s Setting) Parse(text string) (Value, error) {
	switch s.Kind {
	case KindInt:
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return Value{}, Refuse("editor.mod.why.value.notint", fmt.Errorf("%q is not an integer", text), text)
		}
		if n < s.Min || n > s.Max {
			return Value{}, Refuse("editor.mod.why.value.range", fmt.Errorf("%d is outside %d..%d", n, s.Min, s.Max), n, s.Min, s.Max)
		}
		return Value{Kind: KindInt, Int: n}, nil
	case KindBool:
		if on, ok := ini.Bool(text); ok {
			return Value{Kind: KindBool, Bool: on}, nil
		}
		return Value{}, Refuse("editor.mod.why.value.notbool", fmt.Errorf("%q is not true or false", text), text)
	}
	for _, c := range s.Choices {
		if c == text {
			return Value{Kind: KindChoice, Str: c}, nil
		}
	}
	return Value{}, Refuse("editor.mod.why.value.notchoice", fmt.Errorf("%q is not one of %s", text, strings.Join(s.Choices, ", ")), text, strings.Join(s.Choices, ", "))
}

// LoadSettings reads settings.toml of the mod at dir, its folder or its RES
// file. A mod without the file declares no settings.
func LoadSettings(dir string, api ...int) ([]Setting, error) {
	return loadDeclarations(dir, SettingsName, api...)
}

func loadDeclarations(dir, file string, api ...int) ([]Setting, error) {
	t, err := OpenTree(dir)
	if err != nil {
		return nil, err
	}
	data, err := t.ReadFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out, err := parseDeclarations(data, file == StateName, api...)
	if err != nil {
		return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", filepath.Join(dir, file), err), err, filepath.Join(dir, file))
	}
	return out, nil
}

// ParseSettings reads a settings.toml. The error names the line and the key.
func ParseSettings(data []byte, api ...int) ([]Setting, error) {
	return parseDeclarations(data, false, api...)
}

func parseDeclarations(data []byte, state bool, api ...int) ([]Setting, error) {
	version := 0
	if len(api) > 0 {
		version = api[0]
	}
	if state && version != 2 {
		return nil, errors.New("state needs api = 2")
	}
	return parseSettings(data, version, state)
}

func checkSetting(s Setting, index int, api int, state bool) error {
	if s.Scope != "" && api == 1 {
		return errors.New("live settings need api = 2")
	}
	if api < 2 && s.Scope == "" {
		return nil
	}
	if state && index >= 64 {
		return errors.New("at most 64 state names")
	}
	if !state && index >= 32 {
		return errors.New("at most 32 settings")
	}

	if s.Min < -1<<31 || s.Max > 1<<31-1 {
		return fmt.Errorf("%s needs signed 32-bit bounds", s.Key)
	}
	if len(s.Choices) > 32 {
		return fmt.Errorf("%s has more than 32 choices", s.Key)
	}
	for i, k := range s.Choices {
		if len(k) == 0 || len(k) > 32 || slices.Contains(s.Choices[:i], k) {
			return fmt.Errorf("%s needs distinct short choices", s.Key)
		}
		for _, c := range k {
			if c > 127 {
				return fmt.Errorf("%s needs ASCII choices", s.Key)
			}
		}
	}
	return nil
}

func parseSettings(data []byte, api int, state bool) ([]Setting, error) {
	tables, err := parseTOML(data)
	if err != nil {
		return nil, err
	}
	if len(tables[0].pairs) != 0 {
		return nil, Refuse("editor.mod.why.set.outside", fmt.Errorf("line %d: a setting is a [table]; %s is outside one", tables[0].pairs[0].line, tables[0].pairs[0].key), tables[0].pairs[0].line, tables[0].pairs[0].key)
	}
	var out []Setting
	for _, t := range tables[1:] {
		s, err := settingFrom(t, state)
		if err == nil {
			err = checkSetting(s, len(out), api, state)
		}
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.settingline", fmt.Errorf("setting %s (line %d): %w", t.name, t.line, err), err, t.name, t.line)
		}
		out = append(out, s)
	}
	return out, nil
}

func settingFrom(t tomlTable, state bool) (Setting, error) {
	if !ValidSettingKey(t.name) {
		return Setting{}, Refuse("editor.mod.why.set.key", errors.New("the key must be 1 to 32 of a-z, 0-9 and '_', starting with a letter"))
	}
	s := Setting{Key: t.name}
	var typ string
	var editable, hasChoices bool
	var def, lo, hi *tomlPair
	var choices []string
	for i := range t.pairs {
		p := &t.pairs[i]
		if state && (p.key == "editable" || p.key == "label") {
			return Setting{}, fmt.Errorf("line %d: state does not take %s", p.line, p.key)
		}
		switch p.key {
		case "scope":
			if state {
				if p.val.kind != tomlString || (p.val.str != "mission" && p.val.str != "campaign" && p.val.str != "hero") {
					return Setting{}, fmt.Errorf("line %d: scope must be mission, campaign or hero", p.line)
				}
			} else if p.val.kind != tomlString || (p.val.str != "mod" && p.val.str != "hero") {
				return Setting{}, fmt.Errorf("line %d: scope must be mod or hero", p.line)
			}
			s.Scope = p.val.str
		case "editable":
			if p.val.kind != tomlBool {
				return Setting{}, fmt.Errorf("line %d: editable must be a boolean", p.line)
			}
			editable = true
			s.RuleOnly = !p.val.flag
		case "label":
			switch p.val.kind {
			case tomlString:
				s.Labels = map[string]string{locale.Fallback: p.val.str}
			case tomlInline:
				for _, q := range p.val.tbl {
					if q.val.kind != tomlString {
						return Setting{}, Refuse("editor.mod.why.set.labelstr", fmt.Errorf("line %d: label.%s must be a string", p.line, q.key), p.line, q.key)
					}
					if _, ok := locale.ByCode(q.key); !ok {
						return Setting{}, Refuse("editor.mod.why.set.labelcode", fmt.Errorf("line %d: label has no language %q (use %s)", p.line, q.key, labelCodes()), p.line, q.key, labelCodes())
					}
					if s.Labels == nil {
						s.Labels = map[string]string{}
					}
					s.Labels[q.key] = q.val.str
				}
			default:
				return Setting{}, Refuse("editor.mod.why.set.labeltype", fmt.Errorf("line %d: label must be a string or { en = \"...\", ru = \"...\" }", p.line), p.line)
			}
		case "type":
			if p.val.kind != tomlString {
				return Setting{}, Refuse("editor.mod.why.set.typestr", fmt.Errorf("line %d: type must be a string", p.line), p.line)
			}
			typ = p.val.str
		case "default":
			def = p
		case "min":
			lo = p
		case "max":
			hi = p
		case "choices":
			hasChoices = true
			if p.val.kind != tomlArray {
				return Setting{}, Refuse("editor.mod.why.set.choicesarr", fmt.Errorf("line %d: choices must be an array of strings", p.line), p.line)
			}
			for _, c := range p.val.list {
				if c.kind != tomlString {
					return Setting{}, Refuse("editor.mod.why.set.choicesarr", fmt.Errorf("line %d: choices must be an array of strings", p.line), p.line)
				}
				choices = append(choices, c.str)
			}
		default:
			return Setting{}, Refuse("editor.mod.why.set.unknownkey", fmt.Errorf("line %d: unknown key %q", p.line, p.key), p.line, p.key)
		}
	}
	if state && s.Scope == "" {
		return Setting{}, errors.New("scope is missing")
	}
	if editable && s.Scope == "" {
		return Setting{}, errors.New("editable needs a live scope")
	}
	if s.Scope != "" && hasChoices && typ != "choice" {
		return Setting{}, errors.New("only a choice setting takes choices")
	}
	if def == nil {
		return Setting{}, Refuse("editor.mod.why.set.nodefault", errors.New("default is missing"))
	}
	switch typ {
	case "int":
		s.Kind = KindInt
		if def.val.kind != tomlInt {
			return Setting{}, Refuse("editor.mod.why.set.defaultint", fmt.Errorf("line %d: default must be %s", def.line, tomlInt), def.line)
		}
		if lo == nil || hi == nil {
			return Setting{}, Refuse("editor.mod.why.set.nominmax", errors.New("an int setting needs min and max"))
		}
		if lo.val.kind != tomlInt || hi.val.kind != tomlInt {
			return Setting{}, Refuse("editor.mod.why.set.minmaxint", fmt.Errorf("line %d: min and max must be integers", lo.line), lo.line)
		}
		s.Min, s.Max = lo.val.num, hi.val.num
		if s.Min > s.Max {
			return Setting{}, Refuse("editor.mod.why.set.minabove", fmt.Errorf("line %d: min %d is above max %d", lo.line, s.Min, s.Max), lo.line, s.Min, s.Max)
		}
		if def.val.num < s.Min || def.val.num > s.Max {
			return Setting{}, Refuse("editor.mod.why.set.defaultrange", fmt.Errorf("line %d: default %d is outside %d..%d", def.line, def.val.num, s.Min, s.Max), def.line, def.val.num, s.Min, s.Max)
		}
		s.Default = Value{Kind: KindInt, Int: def.val.num}
	case "bool":
		s.Kind = KindBool
		if def.val.kind != tomlBool {
			return Setting{}, Refuse("editor.mod.why.set.defaultbool", fmt.Errorf("line %d: default must be %s", def.line, tomlBool), def.line)
		}
		if lo != nil || hi != nil || len(choices) != 0 {
			return Setting{}, Refuse("editor.mod.why.set.boolextra", errors.New("a bool setting takes no min, max or choices"))
		}
		s.Default = Value{Kind: KindBool, Bool: def.val.flag}
	case "choice":
		s.Kind = KindChoice
		if def.val.kind != tomlString {
			return Setting{}, Refuse("editor.mod.why.set.defaultstr", fmt.Errorf("line %d: default must be %s", def.line, tomlString), def.line)
		}
		if len(choices) == 0 {
			return Setting{}, Refuse("editor.mod.why.set.nochoices", errors.New("a choice setting needs choices"))
		}
		if lo != nil || hi != nil {
			return Setting{}, Refuse("editor.mod.why.set.choicesminmax", errors.New("a choice setting takes no min or max"))
		}
		s.Choices = choices
		if _, err := s.Parse(def.val.str); err != nil {
			return Setting{}, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: default: %w", def.line, err), err, def.line)
		}
		s.Default = Value{Kind: KindChoice, Str: def.val.str}
	case "":
		return Setting{}, Refuse("editor.mod.why.set.notype", errors.New("type is missing (int, bool or choice)"))
	default:
		return Setting{}, Refuse("editor.mod.why.set.badtype", fmt.Errorf("type %q is not int, bool or choice", typ), typ)
	}
	return s, nil
}

// SettingValue is one resolved setting of a mod.
type SettingValue struct {
	Key   string
	Value Value
}

// ResolveSettings applies given (key to text) over the declared defaults, in
// declaration order. A key the mod does not declare, or a value its setting
// refuses, is an error naming the mod and the key.
func ResolveSettings(modID string, decl []Setting, given map[string]string) ([]SettingValue, error) {
	known := map[string]bool{}
	out := make([]SettingValue, 0, len(decl))
	for _, s := range decl {
		if s.Scope != "" {
			continue
		}
		known[s.Key] = true
		v := s.Default
		if text, ok := given[s.Key]; ok {
			var err error
			if v, err = s.Parse(text); err != nil {
				return nil, refuseIn("editor.mod.wrap.modsetting", fmt.Errorf("mod %q setting %s: %w", modID, s.Key, err), err, modID, s.Key)
			}
		}
		out = append(out, SettingValue{Key: s.Key, Value: v})
	}
	for key := range given {
		if !known[key] {
			return nil, Refuse("editor.mod.why.set.nosuch", fmt.Errorf("mod %q has no setting %q", modID, key), modID, key)
		}
	}
	return out, nil
}

// SettingFlag is one parsed -mod-setting argument.
type SettingFlag struct{ Mod, Key, Value string }

// String is the -mod-setting value ParseSettingFlag reads back to f.
func (f SettingFlag) String() string { return f.Mod + "." + f.Key + "=" + f.Value }

// SettingFlags is the player's values of the settings modID declares, in
// declaration order. A blank value, a key no longer declared and one that has
// become a live setting are left out; a value the declaration refuses is an
// error.
func SettingFlags(modID string, decl []Setting, stored func(key string) (string, bool)) ([]SettingFlag, error) {
	given := map[string]string{}
	for _, s := range decl {
		if s.Scope != "" {
			continue
		}
		if v, ok := stored(s.Key); ok && strings.TrimSpace(v) != "" {
			given[s.Key] = v
		}
	}
	if _, err := ResolveSettings(modID, decl, given); err != nil {
		return nil, err
	}
	var out []SettingFlag
	for _, s := range decl {
		if v, ok := given[s.Key]; ok {
			out = append(out, SettingFlag{Mod: modID, Key: s.Key, Value: strings.TrimSpace(v)})
		}
	}
	return out, nil
}

// ParseSettingFlag reads "<mod id>.<key>=<value>". The key is the text after
// the last '.' before the '=', since a mod id may itself contain dots and a
// key may not.
func ParseSettingFlag(arg string) (SettingFlag, error) {
	eq := strings.IndexByte(arg, '=')
	if eq < 0 {
		return SettingFlag{}, Refuse("editor.mod.why.set.flagform", fmt.Errorf("-mod-setting %q: want <mod>.<key>=<value>", arg), arg)
	}
	name := arg[:eq]
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 || dot == len(name)-1 {
		return SettingFlag{}, Refuse("editor.mod.why.set.flagform", fmt.Errorf("-mod-setting %q: want <mod>.<key>=<value>", arg), arg)
	}
	f := SettingFlag{Mod: name[:dot], Key: name[dot+1:], Value: arg[eq+1:]}
	if !ValidID(f.Mod) {
		return SettingFlag{}, Refuse("editor.mod.why.set.flagmod", fmt.Errorf("-mod-setting %q: %q is not a valid mod id", arg, f.Mod), arg, f.Mod)
	}
	if !ValidSettingKey(f.Key) {
		return SettingFlag{}, Refuse("editor.mod.why.set.flagkey", fmt.Errorf("-mod-setting %q: %q is not a valid setting key", arg, f.Key), arg, f.Key)
	}
	return f, nil
}

// labelCodes lists the locale codes a label table may name.
func labelCodes() string {
	var codes []string
	for _, l := range locale.All() {
		codes = append(codes, l.Code)
	}
	return strings.Join(codes, " and ")
}
