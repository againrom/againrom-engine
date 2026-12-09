package game

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) modFields(out []ui.InspectionField) []ui.InspectionField {
	x, p := s.inspector, s.workspace.Package
	campaign := p.Kind == mod.MissionCampaign || p.Kind == mod.MissionReplace
	fixed := s.fileMissionFixed(s.workspace) != nil
	for i := range out {
		f := &out[i]
		f.Label = x.modFieldLabel(f.Key)
		// The mod's own fields stand left under Mod, the chosen mission's
		// right under Mission.
		f.Column, f.Group = 1, x.word("editor.mod.source")
		if _, manifest := mod.ManifestKeyNamed(f.Key); manifest || f.Key == "folder" || f.Key == "id" || f.Key == "title" {
			f.Column, f.Group = 0, x.word("editor.mod.window")
		}
		switch f.Key {
		case "kind":
			if p.Kind == mod.MissionCampaign {
				f.ReadOnly, f.Text, f.TextValue = true, true, x.word("editor.mod.campaign")
				f.Lines = []ui.InspectionLine{{Text: x.inspectionUTF8(f.Label + ": " + f.TextValue)}}
				break
			}
			f.Text = false
			f.Value = 0
			if p.Kind == mod.MissionReplace {
				f.Value = 1
			}
			f.Choices = []ui.InspectionChoice{x.wordChoice(0, "editor.mod.guestmode"), x.wordChoice(1, "editor.mod.replace")}
		case "after":
			if x.archives == nil || x.archives.Containers == nil {
				break
			}
			c, e := x.loadCampaign()
			if e == nil {
				for _, n := range c.Main {
					if _, _, ok := c.opensTown(n); ok {
						f.Choices = append(f.Choices, x.textChoice(int64(n), fmt.Sprintf("%s %d", x.word("editor.mod.campaign"), n)))
					}
				}
			}
			if d := s.workspace.Project; d != nil {
				for _, m := range d.Missions {
					if !m.Off && m.Kind == mod.MissionGuest && m.Number != p.Number {
						f.Choices = append(f.Choices, x.textChoice(int64(m.Number), fmt.Sprintf("%s (%d)", m.Key, m.Number)))
					}
				}
			}
		case "guest":
			met := x.campaignCompanions()
			for _, choice := range x.npcChoices(65535, s.row().heroRoles) {
				if choice.Value > 0 && choice.Value <= 65535 && met.holds(int(choice.Value)) {
					f.Choices = append(f.Choices, choice)
				}
			}
		}
		if f.Key == "chapter" || f.Key == "id" && x.mod != nil || fixed && (f.Key == "kind" || f.Key == "number" || f.Key == "key") || campaign && f.Key == "after" || (campaign && p.Guest == 0 && len(p.Party) == 0 || p.MainParty) && (f.Key == "guest" || f.Key == "gold") || len(p.Party) > 0 && (f.Key == "guest" || f.Key == "chapter") {
			f.ReadOnly = true
			f.Lines = []ui.InspectionLine{{Text: x.inspectionUTF8(f.Label+": ") + fieldLabel(*f)}}
		}
	}
	landing := int64(missionLanding(p.mission(nil, nil, mod.MissionPlace{})))
	{
		// The landing is the main hero's current party (a campaign row's
		// default) or one companion, for every kind of row; a row already
		// written with a party array shows that form and keeps it until
		// another landing is chosen.
		choices := []ui.InspectionChoice{x.wordChoice(2, "editor.graph.mainparty"), x.wordChoice(0, "editor.mod.companion")}
		if landing == 1 {
			choices = append(choices, x.wordChoice(1, "editor.mod.party"))
		}
		if campaign {
			auto := ""
			if p.AutoGetMission != nil {
				auto = strconv.Itoa(*p.AutoGetMission)
			}
			out = append(out, ui.InspectionField{Key: "AutoGetMission", Label: x.word("editor.graph.successor"), Meaning: x.word("editor.graph.flowhint"), Text: true, TextValue: auto, Column: 1})
		}
		out = append(out, ui.InspectionField{Key: "landing", Label: x.word("editor.mod.landing"), Value: landing, Column: 1, Choices: choices})
		if campaign && s.campaignLocked() != nil {
			for i := range out {
				if f := &out[i]; f.Key == "AutoGetMission" || f.Key == "landing" {
					f.ReadOnly = true
					f.Lines = []ui.InspectionLine{{Text: x.inspectionUTF8(f.Label+": ") + fieldLabel(*f)}}
				}
			}
		}
		if !campaign {
			out = append(out, x.heroField("class", p.Class), x.heroField("sex", p.Sex))
		}
		if npc := p.mission(nil, nil, mod.MissionPlace{}).Companion(); npc != 0 {
			out = append(out, x.modLine("carry", s.joinPlace(npc)))
		}
	}
	if names := s.reportNames(s.workspace); len(names) > 0 {
		choices := []ui.InspectionChoice{x.wordChoice(0, "editor.mod.reportnone")}
		value := int64(0)
		for i, name := range names {
			choices = append(choices, x.textChoice(int64(i+1), name))
			if name == p.Report {
				value = int64(i + 1)
			}
		}
		out = append(out, ui.InspectionField{Key: "report", Label: x.word("editor.mod.report"), Value: value, Column: 1, Choices: choices})
	}
	off := "editor.mod.offno"
	if d := s.workspace.Project; d != nil && d.Selected >= 0 && d.Selected < len(d.Missions) && d.Missions[d.Selected].Off {
		off = "editor.mod.offyes"
	}
	out = append(out, x.modLine("off", x.word(off)))
	for _, key := range []string{missionTitleKey, missionBriefKey} {
		out = append(out, s.missionTextFields(key)...)
	}
	for n, g := range p.Party {
		prefix := fmt.Sprintf("party.%d.", n)
		choices, value := s.catalogChoices(g.Character)
		label := fmt.Sprintf("%s %d", x.word("editor.mod.member"), n+1)
		if n == 0 {
			label += " / " + x.word("editor.mod.leader")
		}
		out = append(out, ui.InspectionField{Key: prefix + "character", Label: label, Value: value, Choices: choices, Column: 1})
		levels := []ui.InspectionChoice{x.wordChoice(0, "editor.mod.default")}
		for level := 1; level <= 4; level++ {
			levels = append(levels, x.textChoice(int64(level), strconv.Itoa(level)))
		}
		out = append(out, ui.InspectionField{Key: prefix + "level", Label: x.word("editor.mod.level"), Value: int64(g.Level), Choices: levels, Column: 1, Parent: prefix})
		for _, cell := range []struct {
			key   string
			value *string
		}{{"weapon", g.Weapon}, {"shield", g.Shield}} {
			out = append(out, s.partyItemField(prefix, cell.key, cell.key, cell.value))
		}
		armour := int64(0)
		if g.Armour != nil {
			armour = 1
		}
		out = append(out, ui.InspectionField{Key: prefix + "armour", Label: x.word("editor.mod.armour"), Value: armour, Column: 1, Parent: prefix, Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.mod.template"), x.wordChoice(1, "editor.mod.override")}})
		if g.Armour != nil {
			for cell := 0; cell < 8; cell++ {
				name := ""
				if cell < len(g.Armour) {
					name = g.Armour[cell]
				}
				out = append(out, s.partyItemField(prefix, "armour"+strconv.Itoa(cell), "armour", &name))
			}
		}
		for _, action := range []string{"up", "down", "remove"} {
			out = append(out, ui.InspectionField{Key: prefix + action, Label: x.modFieldLabel(action), Column: 1, Parent: prefix, Action: true})
		}
	}
	if len(p.Party) > 0 && len(p.Party) < mod.MaxGuestParty {
		out = append(out, ui.InspectionField{Key: "party.0.add", Label: x.word("editor.mod.addmember"), Column: 1, Action: true})
	}
	out = append(out, s.adjustFields(p.Adjust)...)
	for _, action := range []string{"add", "up", "down", "remove"} {
		out = append(out, ui.InspectionField{Key: action, Label: x.modFieldLabel(action), Action: true})
	}
	output, _ := x.publishFolder()
	f := workspaceText("output", x.word("editor.mod.output"), output)
	f.Group = x.word("editor.mod.window")
	out = append(out, f)
	// The working and publish folders are chosen in the system folder
	// window: each row carries its Choose button.
	for _, field := range []string{"folder", "output"} {
		out = append(out, ui.InspectionField{Key: field + ".pick", Label: x.word("editor.pick.choose"), Action: true, Of: field, Meaning: x.word("editor.pick.folder.help")})
	}
	for i := range out {
		if out[i].Meaning == "" {
			out[i].Meaning = x.modFieldHelp(out[i].Key)
		}
		if out[i].Group == "" {
			out[i].Group = x.word("editor.mod.source")
			if out[i].Column == 0 {
				out[i].Group = x.word("editor.mod.window")
			}
		}
	}
	return s.missionBlock(out)
}

// missionBlock leads the Mission block with the mission choice, its chain
// line with Move up and Move down, and, while the open map is no mission of
// the mod, the button that adds it: the actions a mission has stand beside
// it, not in the window's button row.
func (s *mapInspectionEdits) missionBlock(out []ui.InspectionField) []ui.InspectionField {
	x := s.inspector
	chosen := false
	if d := s.workspace.Project; d != nil && d.Selected >= 0 && d.Selected < len(d.Missions) && !d.Missions[d.Selected].Off {
		chosen = true
	}
	summary := s.ModSummary()
	head := []ui.InspectionField{}
	if i := slices.IndexFunc(out, func(f ui.InspectionField) bool { return f.Key == "source" }); i >= 0 {
		head = append(head, out[i])
		out = slices.Delete(out, i, i+1)
	}
	if summary != "" {
		chain := ui.InspectionField{Key: ui.ModChainKey, ReadOnly: true, Text: true, TextValue: summary, Column: 1, Group: x.word("editor.mod.source"),
			Lines: []ui.InspectionLine{{Text: x.inspectionUTF8(summary)}}}
		if chosen {
			chain.Value = 1
		}
		head = append(head, chain)
	}
	if i := slices.IndexFunc(out, func(f ui.InspectionField) bool { return f.Key == "add" }); i >= 0 && !chosen {
		out[i].Column, out[i].Group = 1, x.word("editor.mod.source")
		head = append(head, out[i])
		out = slices.Delete(out, i, i+1)
	}
	at := slices.IndexFunc(out, func(f ui.InspectionField) bool { return f.Column == 1 })
	if at < 0 {
		at = len(out)
	}
	return slices.Insert(out, at, head...)
}

// reportNames are the dialogues the selected mission's report can name, in
// name order: the dialogue files of its map's folder in the open mod with the
// project's drafts over them, the report the row names among them; with no
// mod open, the open map's dialogues. A mission with no map has none.
func (s *mapInspectionEdits) reportNames(w *editorWorkspaceState) []string {
	if w == nil {
		return nil
	}
	held := w.dialogueFiles()
	d := w.Project
	if s.inspector.mod != nil && d != nil && d.Selected >= 0 && d.Selected < len(d.Missions) {
		m := d.Missions[d.Selected]
		if m.Map == "" {
			return nil
		}
		prefix := namefold.ModTree(mod.MissionPlace{Map: m.Map}.Dialogs()) + "/"
		var entries []string
		for _, name := range projectView(s.inspector.mod.files, d.Files).names {
			if e := path0(name); namefold.ModTree(name) == prefix+namefold.ModTree(e) {
				entries = append(entries, e)
			}
		}
		held = mod.DialogueFiles(entries, 0, func(string) ([]byte, bool) { return nil, true })
		if w.Package.Report != "" {
			held[w.Package.Report] = nil
		}
	}
	return slices.Sorted(maps.Keys(held))
}

// setReport sets the package's report to the dialogue the choice value
// names, 0 for none; a row without a report names no place either.
func (s *mapInspectionEdits) setReport(w *editorWorkspaceState, value string) error {
	names := s.reportNames(w)
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 0 || n > len(names) {
		return fmt.Errorf(s.inspector.word("editor.mod.err.range"), s.inspector.modFieldLabel("report"), 0, len(names))
	}
	if n == 0 {
		w.Package.Report, w.Package.ReportPlace = "", ""
		return nil
	}
	w.Package.Report = names[n-1]
	return nil
}

// modFieldHelp is the (?) help of the Missions page field key, the word
// "editor.mod.help.<key>" with the key's numbers dropped ("party.0.level"
// reads "party.level"); "" when the table has none.
func (x *MapInspector) modFieldHelp(key string) string {
	var parts []string
	for _, p := range strings.Split(key, ".") {
		if _, err := strconv.Atoi(p); err != nil {
			parts = append(parts, p)
		}
	}
	id := "editor.mod.help." + strings.Join(parts, ".")
	if h := x.word(id); h != id {
		return h
	}
	return ""
}

// missionLanding is the landing field's choice for row m: 0 one companion
// (guest, or a party of one installed character: mod.Mission.Companion), 2
// the main party (a campaign or replace row's default, or party = main), 1
// a party array a mod file already holds.
func missionLanding(m mod.Mission) int {
	switch {
	case m.Companion() != 0:
		return 0
	case len(m.Party) > 0:
		return 1
	case m.Campaign() || m.MainParty:
		return 2
	}
	return 0
}

func fieldLabel(f ui.InspectionField) string {
	if f.Text {
		return f.TextValue
	}
	for _, c := range f.Choices {
		if c.Value == f.Value {
			return c.Label
		}
	}
	return strconv.FormatInt(f.Value, 10)
}

// catalogChoices are the catalog's characters as a page's character choice
// offers them, by index of modCharacters, and the index of key (0 when the
// catalog does not hold it).
func (s *mapInspectionEdits) catalogChoices(key string) ([]ui.InspectionChoice, int64) {
	x := s.inspector
	var choices []ui.InspectionChoice
	value := int64(0)
	for i, c := range s.modCharacters() {
		name := x.inspectionUTF8(c.Name)
		if name == "" {
			name = c.Key
		}
		for _, npc := range x.npcChoices(65535, s.row().heroRoles) {
			if npc.Value == int64(c.NPC) {
				name = npc.Label
				break
			}
		}
		choices = append(choices, encodedChoice(int64(i), name+" ("+x.inspectionUTF8(c.Key)+")"))
		if c.Key == key {
			value = int64(i)
		}
	}
	return choices, value
}

// catalogKey is the key a page's character choice value names: the index of
// modCharacters, or a key typed as is. With hero set, -1 is the main hero
// (mod.PartyHero). A catalog index out of range is refused, and so is a key
// taken reports true for (another row already names it).
func (s *mapInspectionEdits) catalogKey(value string, hero bool, taken func(key string) bool) (string, error) {
	if n, e := strconv.Atoi(value); e == nil {
		cs := s.modCharacters()
		switch {
		case hero && n == -1:
			value = mod.PartyHero
		case n < 0 || n >= len(cs):
			return "", errors.New(s.inspector.word("editor.mod.err.character"))
		default:
			value = cs[n].Key
		}
	}
	if taken(value) {
		return "", fmt.Errorf(s.inspector.word("editor.mod.err.named"), value)
	}
	return value, nil
}

// firstFreeKey is what an Add button names: the main hero first when hero is
// set, then the first catalog character no row names.
func (s *mapInspectionEdits) firstFreeKey(hero bool, named func(key string) bool) (string, error) {
	if hero && !named(mod.PartyHero) {
		return mod.PartyHero, nil
	}
	for _, c := range s.modCharacters() {
		if !named(c.Key) {
			return c.Key, nil
		}
	}
	return "", errors.New(s.inspector.word("editor.mod.err.nocharacter"))
}

// adjustNumberKeys are the keys of an adjustment's numbers as the page names
// them: the statistics, then each skill slot by its fighter's word.
func adjustNumberKeys() []string {
	keys := slices.Clone(mod.AdjustStats[:])
	for _, w := range mod.AdjustSkills {
		keys = append(keys, w[0])
	}
	return keys
}

// adjustFields are the page's rows of the adjust list: each adjustment's
// character (the main hero, -1, or a catalog character), numbers, wear and
// pack, and its Remove; then Add adjustment.
func (s *mapInspectionEdits) adjustFields(list []mod.Adjustment) []ui.InspectionField {
	x := s.inspector
	var out []ui.InspectionField
	for n, a := range list {
		prefix := fmt.Sprintf("adjust.%d.", n)
		choices, value := s.catalogChoices(a.Character)
		if a.Character == mod.PartyHero {
			value = -1
		}
		choices = append([]ui.InspectionChoice{x.wordChoice(-1, "editor.testparty.hero")}, choices...)
		out = append(out, ui.InspectionField{Key: prefix + "character", Label: fmt.Sprintf("%s %d", x.word("editor.mod.adjust"), n+1), Value: value, Choices: choices, Column: 1})
		for i, key := range adjustNumberKeys() {
			word := "editor.unit.override." + key
			if i >= len(mod.AdjustStats) {
				word = "editor.unit.override.skill." + key
			}
			v, _ := a.Number(key)
			out = append(out, ui.InspectionField{Key: prefix + key, Label: x.word(word), Text: true, TextValue: v.String(), Column: 1, Parent: prefix,
				Meaning: x.word("editor.mod.help.adjustvalue")})
		}
		for _, l := range []struct {
			key   string
			items []string
		}{{"wear", a.Wear}, {"pack", a.Pack}} {
			out = append(out, ui.InspectionField{Key: prefix + l.key, Label: x.word("editor.mod.adjust" + l.key), Text: true, TextValue: strings.Join(l.items, ", "), Column: 1, Parent: prefix})
		}
		for _, action := range []string{"up", "down", "remove"} {
			out = append(out, ui.InspectionField{Key: prefix + action, Label: x.modFieldLabel(action), Column: 1, Parent: prefix, Action: true})
		}
	}
	return append(out, ui.InspectionField{Key: "adjust.0.add", Label: x.word("editor.mod.addadjust"), Column: 1, Action: true})
}

func (s *mapInspectionEdits) partyItemField(prefix, key, kind string, current *string) ui.InspectionField {
	x := s.inspector
	f := ui.InspectionField{Key: prefix + key, Label: x.modFieldLabel(kind), Column: 1, Parent: prefix, Value: -1, Choices: []ui.InspectionChoice{x.wordChoice(-1, "editor.mod.template"), x.wordChoice(0, "editor.mod.empty")}}
	if kind == "armour" {
		f.Label = fmt.Sprintf("%s %s", f.Label, strings.TrimPrefix(key, "armour"))
		f.Choices = f.Choices[1:]
	}
	if current != nil {
		f.Value = -2
		if *current == "" {
			f.Value = 0
		}
	}
	for _, item := range x.recordCatalog("item") {
		name, ok := s.partyItemName(kind, item.Value)
		if !ok {
			continue
		}
		f.Choices = append(f.Choices, encodedChoice(item.Value, item.Label))
		if current != nil && *current == name {
			f.Value = item.Value
		}
	}
	if f.Value == -2 {
		f.Choices = append(f.Choices, x.textChoice(-2, *current))
	}
	return f
}

// heroField is the class or sex field over the install's hero choices; with
// none it is one read-only line saying so.
func (x *MapInspector) heroField(key, word string) ui.InspectionField {
	choices, ok := x.editorTables().heroChoices[key]
	if !ok {
		return x.modLine(key, x.word("editor.tables.none"))
	}
	f := ui.InspectionField{Key: key, Label: x.modFieldLabel(key), Column: 1}
	for i, c := range choices {
		f.Choices = append(f.Choices, x.wordChoice(int64(i), c[1]))
		if c[0] == word {
			f.Value = int64(i)
		}
	}
	return f
}

// modLine is a read-only line of the mission page: key's label and text.
func (x *MapInspector) modLine(key, text string) ui.InspectionField {
	label := x.modFieldLabel(key)
	return ui.InspectionField{Key: key, Label: label, Column: 1, ReadOnly: true, Text: true, TextValue: text, Lines: []ui.InspectionLine{{Text: x.inspectionUTF8(label + ": " + text)}}}
}

func (x *MapInspector) modFieldLabel(key string) string {
	labels := map[string]string{
		"folder": x.word("editor.mod.folder"), "id": x.word("editor.mod.id"),
		"title": x.word("editor.mod.title"), "source": x.word("editor.mod.source"),
		"kind": x.word("editor.mod.kind"), "number": x.word("editor.mod.number"), "key": x.word("editor.mod.key"),
		"after": x.word("editor.mod.after"), "guest": x.word("editor.mod.guest"),
		"chapter": x.word("editor.mod.chapter"), "gold": x.word("editor.mod.gold"),
		"weapon": x.word("editor.mod.weapon"), "shield": x.word("editor.mod.shield"),
		"armour": x.word("editor.mod.armour"), "add": x.word("editor.mod.add"),
		"up": x.word("editor.mod.up"), "down": x.word("editor.mod.down"),
		"remove": x.word("editor.mod.remove"),
	}
	if label, ok := labels[key]; ok {
		return label
	}
	return x.word("editor.mod." + key)
}

func (s *mapInspectionEdits) modDestination(w *editorWorkspaceState) (int, bool) {
	c, err := s.inspector.loadCampaign()
	if err != nil {
		return 0, false
	}
	m := w.Package.mission(nil, nil, mod.MissionPlace{})
	if w.Package.Kind == mod.MissionCampaign || w.Package.Kind == mod.MissionReplace {
		copy := cloneWorkspace(w)
		s.syncModDocument(copy, copy.Pages, copy.Labels, false)
		set, _ := s.inspector.modMissions(s.inspector.mod.description(), copy.Project.Missions)
		set.HandedOut = mod.TownData{Offers: copy.Project.Towns}.HandedOut()
		if flow, err := c.withModMissions(set); err == nil {
			towns := flow.missionTowns[w.Package.Number]
			if len(towns) > 0 {
				return towns[0], true
			}
		}
		return 0, false
	}
	d := mod.MissionData{Missions: []mod.Mission{m}}
	if p := w.Project; p != nil && p.Selected >= 0 {
		m, err = p.selected(w.Package, s.inspector.word)
		if err != nil {
			return 0, false
		}
		d.Missions = append([]mod.Mission(nil), p.Missions...)
		d.Missions[p.Selected] = m
	}
	d, _, err = mod.MergeMissions(d)
	if err != nil {
		return 0, false
	}
	chain := d.Chain(m)
	if len(chain) == 0 {
		return 0, false
	}
	town, ok := c.NextMission(chain[0].After)
	return town.Mission, ok && town.Town
}

// companionKeep is the campaign's companion list for one table and archive.
type companionKeep struct {
	table    *mapload.Table
	archives *Archives
	met      joinCatalog
}

// campaignCompanions is the companion catalog the game joins by (joins),
// over the open mod's table, with the campaign's map handovers; read again
// only when the table or the archives change.
func (x *MapInspector) campaignCompanions() joinCatalog {
	if x.archives == nil || x.archives.Containers == nil {
		return nil
	}
	k := &x.companions
	if k.met == nil || k.table != x.table || k.archives != x.archives {
		c, err := x.loadCampaign()
		if err != nil {
			return nil
		}
		met := newTownInstall(x.table, data.BodyList{}, c, nil).joins(mapHandovers(c, x.archives.Containers, x.table)...)
		*k = companionKeep{table: x.table, archives: x.archives, met: met}
	}
	return k.met
}

// joinPlace is the read-only line of where companion npc's record joins
// after the selected mission, as the game joins him: the first town that
// grants him, at its tavern talk when a mod holds the grant for one, or map
// that hands him over, from the town the mission returns to; or nowhere.
func (s *mapInspectionEdits) joinPlace(npc int) string {
	x := s.inspector
	if from, ok := s.modDestination(s.workspace); ok {
		if p, ok := x.campaignCompanions().meeting(npc, from); ok {
			switch {
			case p.Trigger == base.JoinMap:
				return fmt.Sprintf(x.word("editor.mod.joinsmap"), p.Chapter)
			case p.Trigger == base.JoinTalkOpen:
				return fmt.Sprintf(x.word("editor.mod.joinstalk"), p.Chapter, s.characterLabel(p.Talker))
			case p.Chapter != 0:
				return fmt.Sprintf(x.word("editor.mod.joinstown"), p.Chapter)
			}
			return x.word("editor.mod.joinsevent")
		}
	}
	return x.word("editor.mod.carryjoin")
}

// modContextRefusal is the read-only line of a mod whose records did not load,
// empty for any other mod and with no mod open.
func (x *MapInspector) modContextRefusal() string {
	if x.mod == nil || x.mod.contextIssue == "" {
		return ""
	}
	return x.word("editor.mod.readonly") + " " + x.mod.contextIssue
}

func (s *mapInspectionEdits) ModSummary() string {
	if refusal := s.inspector.modContextRefusal(); refusal != "" {
		return refusal
	}
	w := s.workspace
	if w == nil || w.Project == nil {
		return ""
	}
	d, _, err := mod.MergeMissions(mod.MissionData{Missions: w.Project.Missions})
	if err != nil {
		return s.inspector.word("editor.mod.brokenchain")
	}
	if w.Project.Selected < 0 || w.Project.Selected >= len(w.Project.Missions) {
		return s.inspector.word("editor.mod.unregistered")
	}
	m := w.Project.Missions[w.Project.Selected]
	if m.Kind == mod.MissionReplace {
		return s.inspector.word("editor.mod.replace")
	}
	chain := d.Chain(m)
	var labels []string
	if len(chain) > 0 {
		labels = append(labels, fmt.Sprintf("%s %d", s.inspector.word("editor.mod.campaign"), chain[0].After))
	}
	for _, m := range chain {
		labels = append(labels, fmt.Sprintf("%s (%d)", m.Key, m.Number))
	}
	if town, ok := s.modDestination(w); ok {
		labels = append(labels, fmt.Sprintf("%s %d", s.inspector.word("editor.mod.chapter"), town))
	}
	return strings.Join(labels, " -> ")
}

func (s *mapInspectionEdits) ModOutput() string {
	output, _ := s.inspector.publishFolder()
	if output == "" || s.workspace == nil {
		return ""
	}
	return filepath.Join(output, mod.PackedName(s.workspace.Package.ID))
}
