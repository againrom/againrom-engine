package ui

import (
	"againrom/pkg/words"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The text reader reads every text of the open map and its mod as one list
// of sites: the map's message pages part by part, its triggers' text fields,
// its dialogues node by node (every language and hero variant, and each
// reply) and the mod's strings files, which hold the mission texts. Each
// site writes into the reader's copy; the write takes each changed page,
// trigger and dialogue through its own command and the strings through the
// host's strings write.

// ModText is one text of the open mod's strings files: its language, key and
// text, and the mission rows that cite the key ("m1 title"), "" for none.
type ModText struct{ Lang, Key, Text, Cite string }

// ModTexts is the optional host seam of the text reader over the open mod's
// strings files. ModTexts reads every language's texts; WriteModTexts writes
// texts over keys their files hold as one draft step and one undo step.
type ModTexts interface {
	ModTexts() ([]ModText, error)
	WriteModTexts(texts []ModText) (*InspectionDocument, error)
}

// Text scopes: what replace_text reads.
var textScopes = []string{"all", "messages", "triggers", "dialogues", "strings"}

// textSite is one text the reader holds: its scope, where it stands, its
// language ("" for a map text, which carries none), its text and the write
// of a new text into the reader's copy.
type textSite struct {
	scope, where, lang, text string
	put                      func(string)
}

// textBook is the texts as the reader holds them: each message page's parts,
// each trigger text field, each dialogue and the mod's strings, the sites
// over them, and which of them a put changed.
type textBook struct {
	parts     map[uint32][]InspectionMessagePart
	pages     []uint32
	triggers  []triggerText
	dialogues []namedDialogue
	strings   []ModText
	sites     []textSite
	dirty     map[string]bool
}

type triggerText struct {
	index     int
	key, text string
}

type namedDialogue struct {
	name string
	data DialogueData
}

// readTexts is the one text reader: the sites of the scopes of scope ("all"
// for every one), in the order messages, triggers, dialogues, strings.
func (e *MapEditor) readTexts(scope string) (*textBook, error) {
	b := &textBook{parts: map[uint32][]InspectionMessagePart{}, dirty: map[string]bool{}}
	wants := func(s string) bool { return scope == "all" || scope == s }
	if !e.editable() {
		return nil, errNoEditHost
	}
	if host, ok := Seam[InspectionMessages](e.doc.Edits); ok && e.doc.Script != nil && wants("messages") {
		for _, t := range e.doc.Script.Targets[ScriptMessageParameter] {
			if t.NewChoice != 0 || b.parts[t.Value] != nil {
				continue
			}
			page := t.Value
			parts := host.MessageParts(page)
			if len(parts) == 0 {
				continue
			}
			b.parts[page], b.pages = parts, append(b.pages, page)
			for i := range parts {
				b.add("messages", fmt.Sprintf("message %d part %d", page, i), "", parts[i].Body, "page:"+strconv.Itoa(int(page)), func(s string) { b.parts[page][i].Body = s })
			}
		}
	}
	if wants("triggers") {
		for _, r := range e.doc.Records {
			if r.Kind != KindTrigger {
				continue
			}
			for _, f := range e.doc.Edits.Fields(KindTrigger, r.Index) {
				if !f.Text || f.ReadOnly || f.Action {
					continue
				}
				at := len(b.triggers)
				b.triggers = append(b.triggers, triggerText{r.Index, f.Key, f.TextValue})
				b.add("triggers", fmt.Sprintf("trigger %d %s", r.Index, f.Key), "", f.TextValue, "trigger:"+strconv.Itoa(at), func(s string) { b.triggers[at].text = s })
			}
		}
	}
	if h, ok := e.dialogueHostIn(""); ok && wants("dialogues") {
		for _, name := range h.DialogueNames() {
			d, err := h.ReadDialogue(name)
			if err != nil {
				return nil, words.Refuse("editor.refusal.dialogue", name, e.mcpDisplay(err.Error()))
			}
			b.dialogues = append(b.dialogues, namedDialogue{name, d})
			b.dialogueSites(len(b.dialogues) - 1)
		}
	}
	if host, ok := Seam[ModTexts](e.modEdits()); ok && wants("strings") {
		texts, err := host.ModTexts()
		if err != nil {
			return nil, err
		}
		b.strings = texts
		for i, t := range texts {
			where := "strings " + t.Key
			if t.Cite != "" {
				where += " (" + t.Cite + ")"
			}
			b.add("strings", where, t.Lang, t.Text, "string:"+strconv.Itoa(i), func(s string) { b.strings[i].Text = s })
		}
	}
	return b, nil
}

// dialogueSites are the sites of dialogue at: each node's text by language,
// its hero variants' texts and its replies' texts.
func (b *textBook) dialogueSites(at int) {
	dl := &b.dialogues[at]
	unit := "dialogue:" + dl.name
	lang := func(where string, texts map[string]string) {
		for _, l := range slices.Sorted(maps.Keys(texts)) {
			b.add("dialogues", where, l, texts[l], unit, func(s string) { texts[l] = s })
		}
	}
	for n := range dl.data.Nodes {
		node := &dl.data.Nodes[n]
		where := fmt.Sprintf("dialogue %s node %d", dl.name, node.ID)
		lang(where, node.Text)
		for _, v := range slices.Sorted(maps.Keys(node.Variants)) {
			lang(where+" variant "+v, node.Variants[v])
		}
		for r := range node.Replies {
			lang(fmt.Sprintf("%s reply %d", where, r), node.Replies[r].Text)
		}
	}
}

func (b *textBook) add(scope, where, lang, text, unit string, put func(string)) {
	b.sites = append(b.sites, textSite{scope, where, lang, text, func(s string) { put(s); b.dirty[unit] = true }})
}

// textReplace is a replace_text call.
type textReplace struct {
	find    string
	replace string
	scope   string
	lang    string
	re      *regexp.Regexp
	dry     bool
}

func (e *MapEditor) decodeReplaceText(raw json.RawMessage) (textReplace, error) {
	a, err := decodeArgs[struct {
		Find, Replace, Scope, Lang string
		Regex, Dry                 bool
	}](raw, editorCommandArgs("replace_text"))
	if err != nil {
		return textReplace{}, err
	}
	out := textReplace{find: a.Find, replace: a.Replace, scope: a.Scope, lang: a.Lang, dry: a.Dry}
	if out.scope == "" {
		out.scope = "all"
	}
	switch {
	case a.Find == "":
		return out, words.Refuse("editor.refusal.find_empty")
	case !slices.Contains(textScopes, out.scope):
		return out, words.Refuse("editor.refusal.scope_one", strings.Join(textScopes, ", "))
	}
	if a.Regex {
		if out.re, err = regexp.Compile(a.Find); err != nil {
			return out, words.Refuse("editor.refusal.find_no_regular_expression", err)
		}
	}
	return out, nil
}

// replaced is text with a's replacement made.
func (a textReplace) replaced(text string) string {
	if a.re != nil {
		return a.re.ReplaceAllString(text, a.replace)
	}
	return strings.ReplaceAll(text, a.find, a.replace)
}

// commandReplaceText replaces a's text over the reader's sites. A dry call
// lists each hit and changes nothing. A real call writes the map's changed
// pages, trigger fields and dialogues through their commands in one edit
// group of the host (one undo step of the map), then the changed strings
// through the host's strings write (one undo step of the mod); a refusal
// of the map's group changes nothing.
func (e *MapEditor) commandReplaceText(a textReplace) (editorChange, error) {
	b, err := e.readTexts(a.scope)
	if err != nil {
		return editorChange{}, err
	}
	hits := []map[string]any{}
	for _, s := range b.sites {
		if a.lang != "" && s.lang != a.lang {
			continue
		}
		next := a.replaced(s.text)
		if next == s.text {
			continue
		}
		hit := map[string]any{"scope": s.scope, "where": s.where, "old": e.mcpDisplay(s.text), "new": e.mcpDisplay(next)}
		if s.lang != "" {
			hit["lang"] = s.lang
		}
		hits = append(hits, hit)
		s.put(next)
	}
	detail := map[string]any{"count": len(hits), "hits": hits}
	if a.dry || len(hits) == 0 {
		detail["dry"] = a.dry
		return editorChange{detail: detail}, nil
	}
	var edits []func() error
	for _, page := range b.pages {
		if b.dirty["page:"+strconv.Itoa(int(page))] {
			w := messageWrite{Page: page, Parts: b.parts[page]}
			edits = append(edits, func() error { _, err := e.commandWriteMessage(w); return err })
		}
	}
	for i, t := range b.triggers {
		if b.dirty["trigger:"+strconv.Itoa(i)] {
			text := t.text
			o, err := e.objectValues(KindTrigger, t.index, []fieldArgs{{Key: t.key, Text: &text}})
			if err != nil {
				return editorChange{}, words.Refuse("editor.refusal.replace_text_changed_nothing_trigger", t.index, t.key, err)
			}
			edits = append(edits, func() error { _, err := e.commandSetFields(o); return err })
		}
	}
	for _, d := range b.dialogues {
		if b.dirty["dialogue:"+d.name] {
			w := dialogueWrite{Name: d.name, Data: d.data}
			edits = append(edits, func() error { _, err := e.commandWriteDialogue(w); return err })
		}
	}
	steps := 0
	var ch editorChange
	if len(edits) > 0 {
		next, refusals, err := e.groupedEdits(edits)
		if err != nil {
			return editorChange{}, err
		}
		var refused []string
		for _, r := range refusals {
			if r != nil {
				refused = append(refused, e.mcpDisplay(e.refusalText(r)))
			}
		}
		if len(refused) > 0 {
			return editorChange{}, words.Refuse("editor.refusal.replace_text_changed_nothing", strings.Join(refused, "; "))
		}
		ch, _ = e.adopted(next, nil)
		steps++
	}
	var changed []ModText
	for i, t := range b.strings {
		if b.dirty["string:"+strconv.Itoa(i)] {
			changed = append(changed, t)
		}
	}
	if len(changed) > 0 {
		host, ok := Seam[ModTexts](e.modEdits())
		if !ok {
			return editorChange{}, errNoEditHost
		}
		next, err := host.WriteModTexts(changed)
		if err != nil {
			return ch, words.Refuse("editor.refusal.replace_text_wrote_map", e.mcpDisplay(err.Error()))
		}
		if next != nil && e.doc != nil {
			_ = e.adoptEdit(next, nil)
			ch.doc = e.doc
		}
		steps++
	}
	detail["steps"] = steps
	ch.detail = detail
	return ch, nil
}
