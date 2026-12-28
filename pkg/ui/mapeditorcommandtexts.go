package ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/words"
)

type ModText struct{ Lang, Key, Text, Cite string }

// TextWalk visits stored values on a private copy. Visit returns the proposed value.
type TextWalk struct {
	Scope, Lang  string
	Sources      []string
	Dry          bool
	Visit        func(scope, source, where, lang, text string) string
	Skip, Refuse func(source, reason string)
}

type ModTexts interface {
	WalkTexts(TextWalk) (*InspectionDocument, error)
	TextRefresh() (*InspectionDocument, error)
}

var textBoundary = regexp.MustCompile(`(^|[^\\])(\\\\)*\\[bB]`)
var textCyrillic = regexp.MustCompile(`\p{Cyrillic}|\\p\{Cyrillic\}`)
var textGroupSuffix = regexp.MustCompile(`\$\$|\$[0-9]+\p{Cyrillic}`)

var textScopes = []string{"all", "messages", "triggers", "dialogues", "strings", "talks", "names", "pages", "files"}

func textLanguageCodes() []string {
	var codes []string
	for _, l := range locale.All() {
		codes = append(codes, l.Code)
	}
	return codes
}

func textOptions() []commandArg {
	return []commandArg{
		opt("scope", textArg("Default all", textScopes...)),
		opt("sources", stringsArg("Paths from preview")),
		opt("lang", textArg("Only tagged matches", textLanguageCodes()...)),
		opt("regex", boolArg("Regular expression")),
	}
}

type textReplace struct {
	Find, Replace, Scope, Lang string
	Sources                    []string
	Regex, Dry                 bool
	re                         *regexp.Regexp
	search                     bool
}

func (e *MapEditor) decodeReplaceText(raw json.RawMessage) (textReplace, error) {
	return decodeArgs[textReplace](raw, editorCommandArgs("replace_text"))
}

func (e *MapEditor) findTexts(m mapInput) (any, error) {
	a, err := decodeArgs[struct {
		Text, Scope, Lang string
		Sources           []string
		Regex             bool
	}](m.raw(), mapKeys("text ?scope ?lang ?sources ?regex"))
	if err != nil {
		return nil, err
	}
	ch, err := e.commandReplaceText(textReplace{Find: a.Text, Scope: a.Scope, Lang: a.Lang, Sources: a.Sources, Regex: a.Regex, Dry: true, search: true})
	return ch.detail, err
}

func (e *MapEditor) commandReplaceText(a textReplace) (editorChange, error) {
	host, ok := Seam[ModTexts](e.modEdits())
	if !ok {
		return editorChange{}, errNoEditHost
	}
	if !a.search && !a.Dry && e.objectTyping() {
		return editorChange{}, e.mcpBusy()
	}
	if a.Scope == "" {
		a.Scope = "all"
	}
	switch {
	case a.Sources != nil && len(a.Sources) == 0:
		return editorChange{}, words.Refuse("editor.texts.unavailable")
	case a.Find == "":
		return editorChange{}, words.Refuse("editor.refusal.find_empty")
	case !slices.Contains(textScopes, a.Scope):
		return editorChange{}, words.Refuse("editor.refusal.scope_one", strings.Join(textScopes, ", "))
	case a.Lang != "" && !locale.Known(a.Lang):
		return editorChange{}, words.Refuse("editor.refusal.scope_one", strings.Join(textLanguageCodes(), ", "))
	}
	if a.Regex {
		if textBoundary.MatchString(a.Find) && textCyrillic.MatchString(a.Find) {
			return editorChange{}, words.Refuse("editor.texts.boundary")
		}
		re, err := regexp.Compile(a.Find)
		if err != nil {
			return editorChange{}, words.Refuse("editor.refusal.find_no_regular_expression", err)
		}
		a.re = re
		a.Replace = textGroupSuffix.ReplaceAllStringFunc(a.Replace, func(s string) string {
			if s == "$$" {
				return s
			}
			i := strings.IndexFunc(s, func(r rune) bool { return r > 127 })
			return "${" + s[1:i] + "}" + s[i:]
		})
	}
	hits := []map[string]any{}
	counts := map[string]int{}
	langs := map[string]int{}
	for _, l := range textLanguageCodes() {
		if a.Lang == "" || a.Lang == l {
			langs[l] = 0
		}
	}
	skipped := []string{}
	skip := func(source, why string) { skipped = append(skipped, source+": "+e.mcpDisplay(why)) }
	var refused []string
	refuse := func(source, why string) { refused = append(refused, source+": "+e.mcpDisplay(why)) }
	visit := func(scope, source, where, lang, text string) string {
		if a.Lang != "" && a.Lang != lang {
			return text
		}
		if _, ok := counts[source]; !ok {
			counts[source] = 0
		}
		next := text
		if a.search {
			if a.re != nil && !a.re.MatchString(text) || a.re == nil && !strings.Contains(text, a.Find) {
				return text
			}
		} else {
			if a.re != nil {
				next = a.re.ReplaceAllString(text, a.Replace)
			} else {
				next = strings.ReplaceAll(text, a.Find, a.Replace)
			}
			if next == text {
				return text
			}
		}
		hit := map[string]any{"scope": scope, "source": source, "where": where, "old": e.mcpDisplay(text), "new": e.mcpDisplay(next)}
		if lang != "" {
			hit["lang"] = lang
			langs[lang]++
		}
		hits = append(hits, hit)
		counts[source]++
		return next
	}
	next, err := host.WalkTexts(TextWalk{Scope: a.Scope, Lang: a.Lang, Sources: a.Sources, Dry: a.Dry, Visit: visit, Skip: skip, Refuse: refuse})
	if err != nil {
		return editorChange{}, err
	}
	blocked := len(refused) != 0
	if !a.Dry && blocked {
		return editorChange{}, words.Refuse("editor.refusal.replace_text_changed_nothing", strings.Join(refused, "; "))
	}
	if blocked {
		skipped = append(refused, skipped...)
	}
	missing := []string{}
	for _, lang := range slices.Sorted(maps.Keys(langs)) {
		if langs[lang] == 0 {
			missing = append(missing, lang)
		}
	}
	detail := map[string]any{"count": len(hits), "hits": hits, "sources": counts, "languages": langs, "no_hit": missing, "skipped": skipped, "blocked": blocked, "excluded": e.word("editor.texts.excluded"), "dry": a.Dry}
	ch := editorChange{detail: detail}
	if !a.Dry {
		detail["steps"] = 0
		if len(hits) > 0 {
			detail["steps"] = 1
			detail["changed"] = true
			if next != nil && e.doc != nil {
				_ = e.adoptEdit(next, nil)
				ch.doc = e.doc
			}
		}
	}
	return ch, nil
}

func textPreview(report map[string]any) string {
	lines := slices.Clone(report["skipped"].([]string))
	lines = append(lines, report["excluded"].(string))
	counts := report["sources"].(map[string]int)
	for _, src := range slices.Sorted(maps.Keys(counts)) {
		if counts[src] > 0 {
			lines = append(lines, fmt.Sprintf("%s (%d)", src, counts[src]))
		}
	}
	for i, h := range report["hits"].([]map[string]any) {
		lang, _ := h["lang"].(string)
		lines = append(lines, fmt.Sprintf("%d. %s\n%s %s\n%s\n-> %s", i+1, h["source"], h["where"], lang, h["old"], h["new"]))
	}
	return strings.Join(lines, "\n")
}
