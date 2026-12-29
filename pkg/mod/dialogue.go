package mod

import (
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/town"
)

// A dialogue file is one interactive dialogue of a mission, read from
// maps/<stem>.dialogs/<name>.toml. It holds [[node]] tables, each followed by
// the [[reply]] tables that belong to it. A text is written once per language
// under the language's code. A node may name its speaker (speaker = the
// speaker record), tell its words apart by the hero's sex or class under keys
// such as en_woman, en_mage or en_man_fighter, and continue to a node with
// next when it has no replies.

// A reply's next is the node it pages to (0 or
// absent ends the dialogue); a node may carry the name the editor shows; do
// lists action node ids and when lists condition pairs by condition node ids
// and comparison code, as a trigger does, and starting hero conditions
// { hero = "warrior" | "mage" | "male" | "female" }, as an offer row's
// when does; once offers the reply until it is chosen and records the choice in
// script variable mark; unavailable is hidden (default) or disabled. A reply
// holds as many conditions and actions as an extended trigger does.
//
// A talk in town has no map (ModDialogs): its reply's when takes an offer
// row's conditions, set changes globals of the mod and take takes the
// mission the talk's row gives; it takes no do and no once.

// The dialogue file's bounds.
const (
	// MaxDialogueReplies is the most replies one node holds.
	MaxDialogueReplies = 4
	// MaxDialogueNodes is the most nodes one file holds.
	MaxDialogueNodes = 256
	// MaxDialogueVariable is the highest script variable a mark names.
	MaxDialogueVariable = 4095
	// maxDialogueID bounds a node id and a node reference.
	maxDialogueID = 1 << 20
)

// dialogueName is the name of a dialogue file, without its extension.
var dialogueName = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// ValidDialogueName reports that name can name a dialogue file.
func ValidDialogueName(name string) bool { return dialogueName.MatchString(name) }

func DialogueName(entry string) (string, bool) {
	name, ok := strings.CutSuffix(entry, ".toml")
	return name, ok && !strings.Contains(entry, "/") && ValidDialogueName(name)
}

// DialogueFiles is the dialogue files one map folder holds, keyed by name.
// entries are the folder's names, a nested path is not one, and read gives
// the bytes of an entry, false when the view holds none. A file over limit
// bytes is left out; limit 0 bounds none (an editor draft is never dropped).
// The game, the editor and the Globals page all read the folder here.
func DialogueFiles(entries []string, limit int, read func(entry string) ([]byte, bool)) map[string][]byte {
	files := map[string][]byte{}
	for _, e := range entries {
		name, ok := DialogueName(e)
		if !ok {
			continue
		}
		if b, ok := read(e); ok && (limit == 0 || len(b) <= limit) {
			files[name] = b
		}
	}
	return files
}

// DialogueText is one text in each language the file wrote it in.
type DialogueText map[string]string

// Words is the text in lang, else in the language paired with it, else the first
// language the file wrote by code order, else "".
func (t DialogueText) Words(lang string) string {
	if s, ok := t[lang]; ok {
		return s
	}
	if s, ok := t[locale.Other(lang)]; ok {
		return s
	}
	for _, code := range slices.Sorted(maps.Keys(t)) {
		return t[code]
	}
	return ""
}

// DialogueCondition is one condition of a reply: a condition pair, the two
// condition node ids a trigger's pair names and its comparison code, or a
// starting hero condition, Hero naming one of the four hero words. A hero
// condition holds Left, Right and Cmp zero. Offer is, in a talk in town, an
// offer row's condition of another kind.
type DialogueCondition struct {
	Left, Right, Cmp int
	Hero             string
	Offer            town.OfferCondition
}

// OfferCondition is c as an offer row's condition, zero for a map's pair.
func (c DialogueCondition) OfferCondition() town.OfferCondition {
	if c.Hero != "" {
		return town.OfferCondition{Hero: c.Hero}
	}
	return c.Offer
}

// mapPair reports that c names condition nodes of a map.
func (c DialogueCondition) mapPair() bool {
	return c.Hero == "" && c.Offer == (town.OfferCondition{})
}

// DialogueGlobal is one change a talk's reply makes to global ID of its mod:
// Value is what it sets, or what it adds when Add.
type DialogueGlobal struct {
	ID, Value int32
	Add       bool
}

// DialogueReply is one answer of a node.
type DialogueReply struct {
	Line     int
	Text     DialogueText
	Next     int
	Once     bool
	Mark     int
	Disabled bool
	When     []DialogueCondition
	Do       []int
	// Take takes the mission of a talk's row; Set are the globals the reply
	// changes, in order.
	Take bool
	Set  []DialogueGlobal
}

// DialogueNode is one page of a dialogue and the replies it offers. Speaker
// is the speaker record whose face the page shows when Speaks. Variants are
// the page's words for the hero's sex or class, by variant key, each in the
// languages the file wrote; Text is the words for every other hero. Next is the
// node a page with no replies continues to (0 ends the dialogue). Voice is
// the install path of the sound the page speaks, a WAV the mod carries under
// files/, "" for none.
type DialogueNode struct {
	Line     int
	ID       int
	Name     string
	Text     DialogueText
	Speaker  int
	Speaks   bool
	Variants map[string]DialogueText
	Next     int
	Replies  []DialogueReply
	Voice    string
}

// VoiceFolder is the sound folder where a mod adds a sound the install does
// not hold; only a dialogue page's voice reads one (DIV-5798).
const VoiceFolder = "sfx/voice/"

// ValidVoice reports that address can name a page's voice: a slash path of
// the sound archive, no folder named "." or "..", ending in .wav.
func ValidVoice(address string) bool {
	low := FoldAddress(address)
	return len(address) <= 200 && strings.HasPrefix(low, "sfx/") && strings.HasSuffix(low, ".wav") &&
		!strings.ContainsAny(address, `\:`) && path.Clean(address) == address && !strings.HasPrefix(path.Base(low), ".")
}

// IsVoiceFile reports that address stands in VoiceFolder.
func IsVoiceFile(address string) bool { return strings.HasPrefix(FoldAddress(address), VoiceFolder) }

// The hero variant keys, by the hero's sex, class or both. A node uses the
// keys of one family.
var dialogueVariantFamilies = [][]string{
	{"woman", "man"},
	{"mage", "fighter"},
	{"woman_mage", "woman_fighter", "man_mage", "man_fighter"},
}

// DialogueVariantKeys are the keys a node's Variants may hold, family by family.
func DialogueVariantKeys() []string {
	return slices.Concat(dialogueVariantFamilies...)
}

func dialogueVariantKnown(key string) bool { return slices.Contains(DialogueVariantKeys(), key) }

// TextFor is the page's words in lang for a hero of the sex and class given:
// the variant of the hero's sex and class, of the sex, of the class, in that
// order, in lang, else the page's own words.
func (n DialogueNode) TextFor(lang string, female, mage bool) string {
	sex, class := "man", "fighter"
	if female {
		sex = "woman"
	}
	if mage {
		class = "mage"
	}
	for _, key := range []string{sex + "_" + class, sex, class} {
		variant := n.Variants[key]
		if s, ok := variant[lang]; ok {
			return s
		}
		if _, local := n.Text[lang]; !local && len(variant) != 0 {
			return variant.Words(lang)
		}
	}
	return n.Text.Words(lang)
}

// Dialogue is a parsed dialogue file; its first node opens it.
type Dialogue struct {
	File  string
	Nodes []DialogueNode
}

// Node is the node with id.
func (d Dialogue) Node(id int) (DialogueNode, bool) {
	i := slices.IndexFunc(d.Nodes, func(n DialogueNode) bool { return n.ID == id })
	if i < 0 {
		return DialogueNode{}, false
	}
	return d.Nodes[i], true
}

// Pages are the dialogue's pages in the order a talk without choices shows
// them: the first node, then each page's next, every node once. A shown page
// that offers replies is refused by the file and the reply's line.
func (d Dialogue) Pages() ([]DialogueNode, error) {
	var out []DialogueNode
	seen := map[int]bool{}
	for i := 0; i >= 0 && i < len(d.Nodes); {
		n := d.Nodes[i]
		if len(n.Replies) != 0 {
			return nil, badAt(d.File, n.Replies[0].Line, "dlg.pagechoices", "node %d offers replies; a talk without choices shows its pages one after another", n.ID)
		}
		seen[n.ID] = true
		out = append(out, n)
		if n.Next == 0 || seen[n.Next] {
			break
		}
		i = slices.IndexFunc(d.Nodes, func(o DialogueNode) bool { return o.ID == n.Next })
	}
	return out, nil
}

// Shown are the nodes a talk can show, in file order: those reached from the
// first by a page's next and by its replies.
func (d Dialogue) Shown() []DialogueNode {
	return d.shown(func(DialogueReply) bool { return true })
}

// shown is Shown over the replies open admits.
func (d Dialogue) shown(open func(DialogueReply) bool) []DialogueNode {
	seen := map[int]bool{}
	var visit func(id int)
	visit = func(id int) {
		n, ok := d.Node(id)
		if !ok || seen[id] {
			return
		}
		seen[id] = true
		if len(n.Replies) == 0 {
			visit(n.Next)
		}
		for _, r := range n.Replies {
			if open(r) {
				visit(r.Next)
			}
		}
	}
	if len(d.Nodes) > 0 {
		visit(d.Nodes[0].ID)
	}
	return slices.DeleteFunc(slices.Clone(d.Nodes), func(n DialogueNode) bool { return !seen[n.ID] })
}

// Ends are the ids of the nodes whose page can end a talk: one with a reply
// that names no next, one whose every reply waits on a condition, so that
// none may be offered, and the last page of a run of pages without replies,
// which a next to a page the run has shown ends too.
func (d Dialogue) Ends() map[int]bool {
	ends := map[int]bool{}
	run := func(id int) {
		seen := map[int]bool{}
		for {
			n, ok := d.Node(id)
			if !ok || len(n.Replies) > 0 {
				return
			}
			seen[id] = true
			if n.Next == 0 || seen[n.Next] {
				ends[id] = true
				return
			}
			id = n.Next
		}
	}
	for i, n := range d.Shown() {
		if i == 0 {
			run(n.ID)
		}
		free := len(n.Replies) == 0
		for _, r := range n.Replies {
			free = free || len(r.When) == 0
			if r.Next == 0 {
				ends[n.ID] = true
			} else {
				run(r.Next)
			}
		}
		if !free {
			ends[n.ID] = true
		}
	}
	return ends
}

// CanEnd reports that a talk standing on node from can come to an end by the
// replies open admits, i being a reply's place in its node. A page none of
// whose replies is open ends the talk, and so in time does one whose open
// replies are offered once each; pages without replies that lead round end it.
func (d Dialogue) CanEnd(from int, open func(n DialogueNode, i int) bool) bool {
	seen := map[int]bool{}
	for next := []int{from}; len(next) > 0; {
		id := next[len(next)-1]
		next = next[:len(next)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		n, ok := d.Node(id)
		for range d.Nodes {
			if !ok || len(n.Replies) > 0 {
				break
			}
			n, ok = d.Node(n.Next)
		}
		if !ok || len(n.Replies) == 0 {
			return true
		}
		spent := true
		for i, r := range n.Replies {
			if !open(n, i) {
				continue
			}
			if r.Next == 0 {
				return true
			}
			spent = spent && r.Once
			next = append(next, r.Next)
		}
		if spent {
			return true
		}
	}
	return false
}

// Endless is the first node a talk can show one of the heroes from which no
// reply open to that hero ever leads to an end; ok is false for a talk without
// one. Each of heroes reports the replies one hero can ever be offered.
func (d Dialogue) Endless(heroes []func(DialogueReply) bool) (n DialogueNode, ok bool) {
	for _, open := range heroes {
		for _, n := range d.shown(open) {
			if !d.CanEnd(n.ID, func(n DialogueNode, i int) bool { return open(n.Replies[i]) }) {
				return n, true
			}
		}
	}
	return DialogueNode{}, false
}

// Takes reports that a reply of n takes the mission of the talk's row.
func (n DialogueNode) Takes() bool {
	return slices.ContainsFunc(n.Replies, func(r DialogueReply) bool { return r.Take })
}

// checkFolder refuses, by file and line, a reply that uses what dialogues of
// folder do not have: a map's nodes and variables in a talk in town, a
// row's mission, the globals and an offer row's conditions beside a map.
func (d Dialogue) checkFolder(folder string) error {
	for _, n := range d.Nodes {
		for _, r := range n.Replies {
			pairs := slices.ContainsFunc(r.When, DialogueCondition.mapPair)
			offers := slices.ContainsFunc(r.When, func(c DialogueCondition) bool { return c.Offer != (town.OfferCondition{}) })
			switch talk := folder == ModDialogs; {
			case talk && (r.Once || len(r.Do) != 0 || pairs):
				return badAt(d.File, r.Line, "dlg.talkmap", "a talk in town has no map; its reply takes no do, once or mark and no left and right condition")
			case !talk && (r.Take || len(r.Set) != 0 || offers):
				return badAt(d.File, r.Line, "dlg.maptalk", "take, set and an offer row's conditions belong to a talk of %s/; a reply on a map uses do and node conditions", ModDialogs)
			}
		}
	}
	return nil
}

// ParseDialogue reads the dialogue file named file. A refusal names the file
// and the line.
func ParseDialogue(file string, data []byte) (Dialogue, error) {
	tables, err := rowTables(file, data, "[[node]]", "[[reply]]")
	if err != nil {
		return Dialogue{}, err
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	d := Dialogue{File: file}
	for _, t := range tables {
		switch t.name {
		case "node":
			if len(d.Nodes) >= MaxDialogueNodes {
				return Dialogue{}, bad(t.line, "dlg.morethannodes", "more than %d nodes", MaxDialogueNodes)
			}
			n, err := readDialogueNode(t, bad)
			if err != nil {
				return Dialogue{}, err
			}
			if slices.ContainsFunc(d.Nodes, func(o DialogueNode) bool { return o.ID == n.ID }) {
				return Dialogue{}, bad(t.line, "dlg.nodeidisgiven", "node id %d is given twice", n.ID)
			}
			d.Nodes = append(d.Nodes, n)
		default:
			if len(d.Nodes) == 0 {
				return Dialogue{}, bad(t.line, "dlg.replycomesbeforeany", "[[reply]] comes before any [[node]]")
			}
			r, err := readDialogueReply(t, bad)
			if err != nil {
				return Dialogue{}, err
			}
			last := &d.Nodes[len(d.Nodes)-1]
			if len(last.Replies) == MaxDialogueReplies {
				return Dialogue{}, bad(t.line, "dlg.nodeholdsmorethan", "node %d holds more than %d replies", last.ID, MaxDialogueReplies)
			}
			last.Replies = append(last.Replies, r)
		}
	}
	if len(d.Nodes) == 0 {
		return Dialogue{}, bad(0, "dlg.nonode", "no [[node]]")
	}
	for _, n := range d.Nodes {
		if _, ok := d.Node(n.Next); n.Next != 0 && !ok {
			return Dialogue{}, bad(n.Line, "dlg.nextnamesnonode", "next = %d names no node", n.Next)
		}
		for _, r := range n.Replies {
			if _, ok := d.Node(r.Next); r.Next != 0 && !ok {
				return Dialogue{}, bad(r.Line, "dlg.nextnamesnonode", "next = %d names no node", r.Next)
			}
		}
	}
	return d, nil
}

type dialogueBad func(line int, id, format string, args ...any) error

// dialogueInt reads an integer key within 0..max.
func dialogueInt(p tomlPair, max int64, bad dialogueBad) (int, error) {
	if p.val.kind != tomlInt {
		return 0, bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
	}
	if p.val.num < 0 || p.val.num > max {
		return 0, bad(p.line, "dlg.isuseto", "%s is %d; use 0 to %d", p.key, p.val.num, max)
	}
	return int(p.val.num), nil
}

// dialogueText reads a language key; ok is false for any other key.
func dialogueText(p tomlPair, text *DialogueText, bad dialogueBad) (ok bool, err error) {
	if !locale.Known(p.key) {
		return false, nil
	}
	if p.val.kind != tomlString {
		return true, bad(p.line, "muststr", "%s must be a string, not %s", p.key, p.val.kind)
	}
	if p.val.str == "" {
		return true, bad(p.line, "nonempty", "%s is empty", p.key)
	}
	if *text == nil {
		*text = DialogueText{}
	}
	(*text)[p.key] = p.val.str
	return true, nil
}

func readDialogueNode(t tomlTable, bad dialogueBad) (DialogueNode, error) {
	n := DialogueNode{Line: t.line}
	have := false
	for _, p := range t.pairs {
		if ok, err := dialogueText(p, &n.Text, bad); ok || err != nil {
			if err != nil {
				return n, err
			}
			continue
		}
		if lang, variant, ok := strings.Cut(p.key, "_"); ok && locale.Known(lang) && dialogueVariantKnown(variant) {
			var t DialogueText
			if err := readVariantText(p, lang, n.Variants[variant], &t, bad); err != nil {
				return n, err
			}
			if n.Variants == nil {
				n.Variants = map[string]DialogueText{}
			}
			n.Variants[variant] = t
			continue
		}
		switch p.key {
		case "speaker":
			v, err := dialogueInt(p, maxDialogueID, bad)
			if err != nil {
				return n, err
			}
			n.Speaker, n.Speaks = v, true
			continue
		case "next":
			v, err := dialogueInt(p, maxDialogueID, bad)
			if err != nil {
				return n, err
			}
			n.Next = v
			continue
		}
		if p.key == "name" {
			if p.val.kind != tomlString || p.val.str == "" {
				return n, bad(p.line, "dlg.namemustbea", "name must be a non-empty string")
			}
			n.Name = p.val.str
			continue
		}
		if p.key == "voice" {
			if p.val.kind != tomlString || !ValidVoice(p.val.str) {
				return n, bad(p.line, "dlg.voicemustnamea", "voice must name a .wav sound of the mod's files by its install path, such as \"%ssay1.wav\"", VoiceFolder)
			}
			n.Voice = p.val.str
			continue
		}
		if p.key != "id" {
			return n, bad(p.line, "dlg.unknownkeyinnode", "unknown key %q in [[node]]", p.key)
		}
		id, err := dialogueInt(p, maxDialogueID, bad)
		if err != nil {
			return n, err
		}
		if id < 1 {
			return n, bad(p.line, "dlg.idisuseor", "id is 0; use 1 or more")
		}
		n.ID, have = id, true
	}
	if err := checkVariantFamily(n.Variants, t.line, bad); err != nil {
		return n, err
	}
	switch {
	case !have:
		return n, bad(t.line, "dlg.nodehasnoid", "[[node]] has no id")
	case len(n.Text) == 0:
		return n, bad(t.line, "dlg.nodehasnotext", "node %d has no text (write one key per language, such as en = \"...\")", n.ID)
	}
	return n, nil
}

// readVariantText reads one language of a variant's text, adding it to the
// languages already read in have.
func readVariantText(p tomlPair, lang string, have DialogueText, out *DialogueText, bad dialogueBad) error {
	if p.val.kind != tomlString || p.val.str == "" {
		return bad(p.line, "dlg.mustbeanon", "%s must be a non-empty string", p.key)
	}
	*out = DialogueText{}
	maps.Copy(*out, have)
	(*out)[lang] = p.val.str
	return nil
}

// checkVariantFamily refuses a node whose variant keys mix families.
func checkVariantFamily(v map[string]DialogueText, line int, bad dialogueBad) error {
	for _, family := range dialogueVariantFamilies {
		for key := range v {
			if slices.Contains(family, key) {
				for other := range v {
					if !slices.Contains(family, other) {
						return bad(line, "dlg.variantsandareof", "variants %q and %q are of different kinds (use woman and man, mage and fighter, or the four of both)", key, other)
					}
				}
				return nil
			}
		}
	}
	return nil
}

func readDialogueReply(t tomlTable, bad dialogueBad) (DialogueReply, error) {
	r := DialogueReply{Line: t.line}
	hasMark := false
	for _, p := range t.pairs {
		ok, err := dialogueText(p, &r.Text, bad)
		if err != nil {
			return r, err
		}
		if ok {
			continue
		}
		switch p.key {
		case "next":
			r.Next, err = dialogueInt(p, maxDialogueID, bad)
		case "mark":
			r.Mark, err = dialogueInt(p, MaxDialogueVariable, bad)
			hasMark = true
		case "once":
			if p.val.kind != tomlBool {
				err = bad(p.line, "dlg.oncemustbetrue", "once must be true or false, not %s", p.val.kind)
			}
			r.Once = p.val.flag
		case "unavailable":
			switch {
			case p.val.kind != tomlString:
				err = bad(p.line, "dlg.unavailablemustbea", "unavailable must be a string, not %s", p.val.kind)
			case p.val.str == "disabled":
				r.Disabled = true
			case p.val.str != "hidden":
				err = bad(p.line, "dlg.unavailableisusehidden", "unavailable is %q; use \"hidden\" or \"disabled\"", p.val.str)
			}
		case "do":
			r.Do, err = dialogueList(p, scriptprofile.Extended.Actions, bad, func(v tomlValue, line int) (int, error) {
				if v.kind != tomlInt || v.num < 1 || v.num > maxDialogueID {
					return 0, bad(line, "dlg.doholdsactionnode", "do holds action node ids, whole numbers from 1")
				}
				return int(v.num), nil
			})
		case "when":
			var pairs []DialogueCondition
			pairs, err = dialogueList(p, scriptprofile.Extended.Pairs, bad, func(v tomlValue, line int) (DialogueCondition, error) {
				return readDialogueCondition(v, line, bad)
			})
			r.When = pairs
		case "take":
			if p.val.kind != tomlBool {
				err = bad(p.line, "mustbool", "%s must be true or false, not %s", p.key, p.val.kind)
			}
			r.Take = p.val.flag
		case "set":
			r.Set, err = dialogueList(p, scriptprofile.Extended.Actions, bad, func(v tomlValue, line int) (DialogueGlobal, error) {
				return readDialogueGlobal(v, line, bad)
			})
		default:
			err = bad(p.line, "dlg.unknownkeyinreply", "unknown key %q in [[reply]]", p.key)
		}
		if err != nil {
			return r, err
		}
	}
	switch {
	case len(r.Text) == 0:
		return r, bad(t.line, "dlg.replyhasnotext", "[[reply]] has no text (write one key per language, such as en = \"...\")")
	case r.Once && !hasMark:
		return r, bad(t.line, "dlg.oncetrueneedsmark", "once = true needs mark = the script variable that records the choice")
	case hasMark && !r.Once:
		return r, bad(t.line, "dlg.markissetbut", "mark is set but once is not true")
	}
	return r, nil
}

func dialogueList[T any](p tomlPair, max int, bad dialogueBad, item func(tomlValue, int) (T, error)) ([]T, error) {
	if p.val.kind != tomlArray {
		return nil, bad(p.line, "dlg.mustbeanarray", "%s must be an array, not %s", p.key, p.val.kind)
	}
	if len(p.val.list) > max {
		return nil, bad(p.line, "dlg.holdsmorethanentries", "%s holds more than %d entries", p.key, max)
	}
	var out []T
	for _, v := range p.val.list {
		x, err := item(v, p.line)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// readDialogueGlobal reads one table of a reply's set list.
func readDialogueGlobal(v tomlValue, line int, bad dialogueBad) (DialogueGlobal, error) {
	var g DialogueGlobal
	ok := v.kind == tomlInline && len(v.tbl) == 2
	for _, q := range v.tbl {
		lo, hi := int64(math.MinInt32), int64(math.MaxInt32)
		if q.key == "global" {
			lo, hi = FirstGlobal, LastGlobal
		}
		ok = ok && q.val.kind == tomlInt && q.val.num >= lo && q.val.num <= hi
		switch q.key {
		case "global":
			g.ID = int32(q.val.num)
		case "value", "add":
			g.Value, g.Add = int32(q.val.num), q.key == "add"
		default:
			ok = false
		}
	}
	if !ok || g.ID == 0 {
		return DialogueGlobal{}, bad(line, "dlg.setholds", "set holds { global = N, value = N } and { global = N, add = N } tables, a global from %d to %d", FirstGlobal, LastGlobal)
	}
	return g, nil
}

func readDialogueCondition(v tomlValue, line int, bad dialogueBad) (DialogueCondition, error) {
	var c DialogueCondition
	if v.kind != tomlInline || len(v.tbl) == 0 {
		return c, bad(line, "dlg.whenholdsleftn", "when holds { left = N, right = N, cmp = N } and { hero = \"...\" } tables")
	}
	if slices.Contains(ConditionKinds(), v.tbl[0].key) {
		held, err := readCondition(v)
		if err != nil {
			return c, bad(line, "dlg.when", "%v", err)
		}
		if c.Hero = held.Hero; c.Hero == "" {
			c.Offer = held
		}
		return c, nil
	}
	seen := map[string]bool{}
	for _, p := range v.tbl {
		p.line = line
		var err error
		switch p.key {
		case "left":
			c.Left, err = dialogueInt(p, maxDialogueID, bad)
		case "right":
			c.Right, err = dialogueInt(p, maxDialogueID, bad)
		case "cmp":
			c.Cmp, err = dialogueInt(p, 5, bad)
		default:
			err = bad(line, "dlg.unknownkeyina", "unknown key %q in a when table", p.key)
		}
		if err != nil {
			return c, err
		}
		seen[p.key] = true
	}
	if !seen["left"] || !seen["right"] {
		return c, bad(line, "dlg.awhentableneeds", "a when table needs left and right condition node ids")
	}
	return c, nil
}
