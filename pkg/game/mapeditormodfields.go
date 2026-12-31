package game

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) modFields(out []ui.InspectionField) []ui.InspectionField {
	x, p := s.inspector, s.workspace.Package
	for i := range out {
		f := &out[i]
		f.Label = x.modFieldLabel(f.Key)
		// Column 0 holds the mod's own fields, column 1 the chosen map's.
		f.Column, f.Group = 1, x.word("editor.mod.source")
		if _, manifest := mod.ManifestKeyNamed(f.Key); manifest || f.Key == "folder" || f.Key == "id" || f.Key == "title" || f.Key == secondGamePickKey || f.Key == secondGameKey+".info" {
			f.Column, f.Group = 0, x.word("editor.mod.window")
		}
		if f.Key == "id" && x.mod != nil {
			f.ReadOnly = true
			f.Lines = []ui.InspectionLine{{Text: f.Label + ": " + x.readOnlyValue(*f)}}
		}
	}
	if packs := s.mapPacks(); packs != nil && packs.note != "" {
		group := x.word("editor.mod.window")
		out = append(out, x.pageLine(ui.NoteWarning, "pack.missing", group, packs.note),
			ui.InspectionField{Key: addMapPacksKey, Label: x.word("editor.mod.pack.add"), Action: true, Of: "requires", Group: group})
	}
	out = append(out, s.missionFields(s.workspace, &p)...)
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
	// The second-game folder is chosen in the same system folder window.
	out = append(out, ui.InspectionField{Key: secondGameChooseKey, Label: x.word("editor.mod.second-game.choose"), Action: true, Of: secondGameKey,
		Meaning: x.word("editor.pick.folder.help")})
	s.normalizeModFields(out)
	out = s.missionBlock(out)
	x.groupMissionFields(out)
	return out
}

// normalizeModFields gives each field its (?) help and its heading where it
// names none.
func (s *mapInspectionEdits) normalizeModFields(out []ui.InspectionField) {
	x := s.inspector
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
}

// missionFields is the Maps page's Mission block of the selected row of
// w as p holds it; the graph page shows the same block for its selected
// mission through this one builder.
func (s *mapInspectionEdits) missionFields(w *editorWorkspaceState, p *editorPackageSpec) []ui.InspectionField {
	out := s.missionSpec(w, p, "").shows()
	s.normalizeModFields(out)
	s.inspector.groupMissionFields(out)
	return out
}

// missionSpec is the row p of a mission in the draft w, a field of it set to
// value.
func (s *mapInspectionEdits) missionSpec(w *editorWorkspaceState, p *editorPackageSpec, value string) *specAt {
	return &specAt{fieldAt: fieldAt{s: s, x: s.inspector, project: w.Project, k: kindFiles{s: s, w: w}, value: value, kept: map[string]any{}}, kind: missionSpecs, r: p}
}

// missionSpecs is a mission's row: its own fields, then its tables.
var missionSpecs *recordKind[editorPackageSpec]

func init() {
	missionSpecs = &recordKind[editorPackageSpec]{words: "editor.mod.", rows: missionRows()}
}

// inCampaign reports a row that stands in the campaign: its own or one that
// replaces a mission of the game.
func (p *editorPackageSpec) inCampaign() bool {
	return p.Kind == mod.MissionCampaign || p.Kind == mod.MissionReplace
}

// chosen is the project's chosen mission row, nil for none.
func (d *editorModDocument) chosen() *mod.Mission {
	if d == nil || d.Selected < 0 || d.Selected >= len(d.Missions) {
		return nil
	}
	return &d.Missions[d.Selected]
}

// missionRows are the fields of a mission's row beside its tables, each shown
// as a line where locked tells.
func missionRows() []fieldRow[editorPackageSpec] {
	row := func(group int, locked func(at *specAt) bool, f fieldRow[editorPackageSpec]) fieldRow[editorPackageSpec] {
		show := f.show
		f.show = func(at *specAt) shown {
			out := show(at)
			for i := range out {
				out[i].Column, out[i].GroupOrder = 1, group
				if locked != nil && locked(at) {
					out[i].ReadOnly = true
					out[i].Lines = []ui.InspectionLine{{Text: out[i].Label + ": " + at.x.readOnlyValue(out[i])}}
				}
			}
			return out
		}
		return f
	}
	number := func(key string, lo, hi int64, of func(p *editorPackageSpec) *int, choices func(at *specAt) []ui.InspectionChoice, then func(at *specAt)) fieldRow[editorPackageSpec] {
		return fieldRow[editorPackageSpec]{key: key, show: func(at *specAt) shown {
			f := at.choice(int64(*of(at.r)))
			if choices != nil {
				f[0].Choices = choices(at)
			}
			return f
		}, set: func(at *specAt) error {
			n, err := strconv.ParseInt(at.value, 0, 32)
			if err != nil || n < lo || n > hi {
				return wordErr("editor.mod.err.range", at.label(), lo, hi)
			}
			if *of(at.r) = int(n); then != nil {
				then(at)
			}
			return nil
		}}
	}
	fixed := func(at *specAt) bool { return at.s.fileMissionFixed(at.k.w) != nil }
	joined := func(at *specAt) bool {
		p := at.r
		return p.inCampaign() && p.Guest == 0 && len(p.Party) == 0 || p.MainParty
	}
	linked := func(at *specAt) bool { return at.r.inCampaign() && at.s.campaignLocked() != nil }
	hero := func(key string, of func(p *editorPackageSpec) *string) fieldRow[editorPackageSpec] {
		return row(groupWho, linked, fieldRow[editorPackageSpec]{key: key, when: func(p *editorPackageSpec) bool {
			return p.Kind != mod.MissionCampaign
		}, show: func(at *specAt) shown {
			return shown{at.x.heroField(key, *of(at.r))}
		}, set: func(at *specAt) error {
			word, ok := heroWord(key, at.value)
			if !ok {
				return at.gone
			}
			*of(at.r) = word
			return nil
		}})
	}
	text := func(key string) fieldRow[editorPackageSpec] {
		return row(groupReads, nil, fieldRow[editorPackageSpec]{key: key + ".", spaces: true, show: func(at *specAt) shown { return at.s.missionTextFields(key) },
			set: func(at *specAt) error { return at.s.editMissionText(at.k.w, at.key, at.value) }})
	}
	placed := number("number", 1, 65535, func(p *editorPackageSpec) *int { return &p.Number }, nil, nil)
	typed := placed.set
	placed.set = func(at *specAt) error {
		if m := at.project.chosen(); at.x.mod != nil && m != nil && m.Kind != mod.MissionReplace {
			return at.s.placeMission(at.k.w, m.Number, missionPlacement{op: "number", number: at.value})
		}
		return typed(at)
	}
	fields := []fieldRow[editorPackageSpec]{
		row(groupRest, fixed, fieldRow[editorPackageSpec]{key: "kind", show: showMissionKind, set: setMissionKind}),
		row(groupRest, fixed, fieldRow[editorPackageSpec]{key: "key", show: func(at *specAt) shown {
			m := at.project.chosen()
			return at.only(m != nil, func() shown { return at.typed(m.Key) })
		}, set: func(at *specAt) error { return at.s.editMissionKey(at.k.w, at.value) }}),
		row(groupRest, fixed, placed),
		row(groupRest, func(at *specAt) bool { return at.r.inCampaign() }, number("after", 1, 65535, func(p *editorPackageSpec) *int { return &p.After }, missionAfterChoices, func(at *specAt) {
			if len(at.r.Party) == 0 && !at.r.MainParty {
				if town, ok := at.s.modDestination(at.k.w); ok {
					at.r.Chapter = town
				}
			}
		})),
		row(groupWho, func(at *specAt) bool { return joined(at) || len(at.r.Party) > 0 }, number("guest", 1, 65535, func(p *editorPackageSpec) *int { return &p.Guest }, func(at *specAt) []ui.InspectionChoice {
			met := at.x.campaignCompanions()
			return slices.DeleteFunc(slices.Clone(at.x.npcChoices(65535, at.s.row().heroRoles)), func(c ui.InspectionChoice) bool {
				return c.Value <= 0 || c.Value > 65535 || !met.holds(int(c.Value))
			})
		}, nil)),
		row(groupWin, func(*specAt) bool { return true }, number("chapter", 1, 65535, func(p *editorPackageSpec) *int { return &p.Chapter }, nil, nil)),
		row(groupWho, joined, number("gold", 0, 1_000_000, func(p *editorPackageSpec) *int { return &p.Gold }, nil, nil)),
		row(groupWin, linked, fieldRow[editorPackageSpec]{key: "AutoGetMission", show: func(at *specAt) shown {
			if !at.r.inCampaign() {
				return nil
			}
			f := at.s.successorField(at.s.CampaignGraph(), at.r.Number, at.r.AutoGetMission)
			f.Meaning = at.x.word("editor.graph.flowhint")
			if len(at.r.Links) != 0 {
				f.ReadOnly, f.Text, f.TextValue = true, true, at.x.word("editor.mod.linkbyhero")
				f.Lines = []ui.InspectionLine{{Text: f.Label + ": " + f.TextValue}}
			}
			return shown{f}
		}, set: func(at *specAt) error {
			if at.r.Links, at.r.AutoGetMission = nil, nil; at.value == "" || at.value == "0" {
				return nil
			}
			n, err := strconv.Atoi(at.value)
			if err != nil {
				return wordErr("editor.graph.err.successor")
			}
			at.r.AutoGetMission = &n
			return nil
		}}),
		row(groupWho, linked, fieldRow[editorPackageSpec]{key: "landing", show: func(at *specAt) shown {
			// The landing is the main hero's current party (a campaign row's
			// default) or one companion, for every kind of row; a row already
			// written with a party array shows that form and keeps it until
			// another landing is chosen.
			f := at.choice(int64(missionLanding(at.r.mission(nil, nil, mod.MissionPlace{}))), at.x.wordChoice(2, "editor.graph.mainparty"), at.x.wordChoice(0, "editor.mod.companion"))
			if f[0].Value == 1 {
				f[0].Choices = append(f[0].Choices, at.x.wordChoice(1, "editor.mod.party"))
			}
			return f
		}, set: setMissionLanding}),
		hero("class", func(p *editorPackageSpec) *string { return &p.Class }),
		hero("sex", func(p *editorPackageSpec) *string { return &p.Sex }),
		row(groupWin, nil, fieldRow[editorPackageSpec]{key: "carry", show: func(at *specAt) shown {
			m := at.r.mission(nil, nil, mod.MissionPlace{})
			if npc := m.Companion(); npc != 0 {
				return shown{at.x.modLine(at.key, at.s.joinPlace(npc))}
			}
			var places []string
			for _, k := range herokind.PictureOrder {
				if npc := m.ForHero(k).Companion(); m.Heroes().Holds(k) && npc != 0 {
					places = append(places, fmt.Sprintf("%s / %s", ui.HeroNames(ui.HeroOf(k.Mage(), k.Female()), at.x.word), at.s.joinPlace(npc)))
				}
			}
			if len(places) == 0 {
				return nil
			}
			return shown{at.x.modLine(at.key, strings.Join(places, ", "))}
		}}),
		row(groupWin, nil, missionPick("report", "report", "editor.mod.reportnone", func(at *specAt) []string { return at.s.reportNames(at.k.w) },
			func(at *specAt, name string) string { return name }, func(p *editorPackageSpec, name string) {
				// A row without a report names no place either.
				if p.Report = name; name == "" {
					p.ReportPlace = ""
				}
			}, func(p *editorPackageSpec) string { return p.Report })),
		row(groupRoad, nil, missionPick("route_color", "routecolor", "editor.mod.routecolor.auto", func(*specAt) []string { return mod.RouteColorNames() },
			func(at *specAt, name string) string { return at.x.word("editor.mod.routecolor." + name) },
			func(p *editorPackageSpec, name string) { p.RouteColor = name }, func(p *editorPackageSpec) string { return p.RouteColor })),
		row(groupRest, nil, fieldRow[editorPackageSpec]{key: "off", show: func(at *specAt) shown {
			m := at.project.chosen()
			return at.only(m != nil && m.Off, func() shown { return shown{at.x.modLine(at.key, at.x.word("editor.mod.offyes"))} })
		}}),
		text(missionTitleKey), text(missionBriefKey),
	}
	table := func(group int, rows []fieldRow[editorPackageSpec]) {
		for _, f := range rows {
			fields = append(fields, row(group, nil, f))
		}
	}
	table(groupWho, partyTable.fields())
	table(groupWho, adjustTable.fields())
	table(groupWin, linksTable.fields())
	return fields
}

// missionPick is a name of names, valued by its place from 1, or none, 0; the
// field shows while there is one to choose.
func missionPick(key, word, none string, names func(at *specAt) []string, label func(at *specAt, name string) string, put func(p *editorPackageSpec, name string), of func(p *editorPackageSpec) string) fieldRow[editorPackageSpec] {
	return fieldRow[editorPackageSpec]{key: key, word: word, show: func(at *specAt) shown {
		list := names(at)
		return at.only(len(list) > 0, func() shown {
			f := at.choice(int64(slices.Index(list, of(at.r))+1), at.x.wordChoice(0, none))
			for i, name := range list {
				f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(i+1), label(at, name)))
			}
			return f
		})
	}, set: func(at *specAt) error {
		list := append([]string{""}, names(at)...)
		n, err := at.whole(0, len(list)-1, wordErr("editor.mod.err.range", wordRef(at.word), 0, len(list)-1))
		if err == nil {
			put(at.r, list[n])
		}
		return err
	}}
}

func showMissionKind(at *specAt) shown {
	if at.r.Kind == mod.MissionCampaign {
		f := at.typed(at.x.word("editor.mod.campaign"))
		f[0].ReadOnly, f[0].Lines = true, []ui.InspectionLine{{Text: f[0].Label + ": " + f[0].TextValue}}
		return f
	}
	return at.choice(int64(slices.Index(missionKinds, at.r.Kind)), at.x.wordChoice(0, "editor.mod.guestmode"), at.x.wordChoice(1, "editor.mod.replace"))
}

// missionKinds are the kinds a mission's row changes between, by the value of
// its field.
var missionKinds = []string{mod.MissionGuest, mod.MissionReplace}

func setMissionKind(at *specAt) error {
	p, kind := at.r, at.value
	if n, err := strconv.Atoi(kind); err == nil && n >= 0 && n < len(missionKinds) {
		kind = missionKinds[n]
	}
	if !slices.Contains(missionKinds, kind) {
		return wordErr("editor.mod.err.routekind")
	}
	if kind == p.Kind {
		return nil
	}
	p.Kind = kind
	p.swapRoute()
	if kind == mod.MissionGuest && p.After == 0 && p.Guest == 0 && len(p.Party) == 0 {
		at.s.defaultGuestRoute(p)
	}
	return nil
}

// missionAfterChoices are the missions a guest mission can follow: the game's
// that open a town, then the mod's other guest missions.
func missionAfterChoices(at *specAt) []ui.InspectionChoice {
	x := at.x
	var out []ui.InspectionChoice
	if x.archives == nil || x.archives.Containers == nil {
		return nil
	}
	if c, err := x.installCampaign(); err == nil {
		for _, n := range c.Main {
			if _, _, ok := c.opensTown(n); ok {
				out = append(out, x.textChoice(int64(n), fmt.Sprintf("%s %d", x.word("editor.mod.campaign"), n)))
			}
		}
	}
	if at.project != nil {
		for _, m := range at.project.Missions {
			if !m.Off && m.Kind == mod.MissionGuest && m.Number != at.r.Number {
				out = append(out, x.textChoice(int64(m.Number), fmt.Sprintf("%s (%d)", m.Key, m.Number)))
			}
		}
	}
	return out
}

func setMissionLanding(at *specAt) error {
	p := at.r
	p.MainParty = false
	switch {
	case at.value == "2":
		p.MainParty, p.Party, p.Guest, p.Chapter, p.Gold = true, nil, 0, 0, 0
		return nil
	case at.value == "1" && len(p.Party) > 0:
		// A party array is no landing to choose: a row already written with
		// one keeps it, and another landing replaces it.
		return nil
	case at.value != "0":
		return wordErr("editor.mod.err.landing")
	}
	n := p.mission(nil, nil, mod.MissionPlace{}).Companion()
	if n != 0 && len(p.Party) > 0 {
		return nil
	}
	if n == 0 {
		c, err := at.s.inspector.loadCampaign()
		if err != nil {
			return err
		}
		m, err := testPlayGuest(c, at.x.archives.Containers)
		if err != nil {
			return err
		}
		n = m.Guest
	}
	p.Party, p.Guest, p.Chapter = nil, n, 0
	return nil
}

// missionBlock leads the chosen map's fields with its head, the mission
// choice, its chain line with Move up and Move down, and, while the open map
// is no map of the mod, the button that adds it.
func (s *mapInspectionEdits) missionBlock(out []ui.InspectionField) []ui.InspectionField {
	x := s.inspector
	row := s.workspace.Project.chosen()
	chosen := row != nil && !row.Off
	summary := s.ModSummary()
	head := s.mapHeadFields()
	s.normalizeModFields(head)
	if i := slices.IndexFunc(out, func(f ui.InspectionField) bool { return f.Key == "source" }); i >= 0 {
		head = append(head, out[i])
		out = slices.Delete(out, i, i+1)
	}
	if summary != "" {
		chain := ui.InspectionField{Key: ui.ModChainKey, ReadOnly: true, Text: true, TextValue: summary, Column: 1, GroupOrder: groupRest,
			Lines: []ui.InspectionLine{{Text: x.word("editor.mod.listplace")}}}
		if chosen {
			chain.Value = 1
		}
		head = append(head, chain)
	}
	// The open map of no mod is added here; a mission switched off has no
	// answer to change and is removed here.
	action := "add"
	if row != nil && row.Off {
		action = "remove"
	}
	if i := slices.IndexFunc(out, func(f ui.InspectionField) bool { return f.Key == action }); i >= 0 && !chosen && (row != nil || s.workspace.Project.ownMap() == "") {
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
	if m := d.chosen(); s.inspector.mod != nil && m != nil {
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

// modFieldHelp is the (?) help of the Maps page field key, the word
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

// readOnlyValue is the value a read-only line shows: the field's own, and
// the word for none where it is a number 0 that no choice names.
func (x *MapInspector) readOnlyValue(f ui.InspectionField) string {
	if !f.Text && f.Value == 0 && !slices.ContainsFunc(f.Choices, func(c ui.InspectionChoice) bool { return c.Value == 0 }) {
		return x.word("editor.graph.none")
	}
	return fieldLabel(f)
}

// catalogChoices are the catalog's characters as a page's character choice
// offers them, by index of modCharacters, and the index of key (0 when the
// catalog does not hold it).
func (s *mapInspectionEdits) catalogChoices(key string) ([]ui.InspectionChoice, int64) {
	x := s.inspector
	var choices []ui.InspectionChoice
	value := int64(0)
	for i, c := range s.modCharacters() {
		name := c.Name
		if name == "" {
			name = c.Key
		}
		for _, npc := range x.npcChoices(65535, s.row().heroRoles) {
			if npc.Value == int64(c.NPC) {
				name = npc.Label
				break
			}
		}
		choices = append(choices, encodedChoice(int64(i), name+" ("+c.Key+")"))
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
			return "", wordErr("editor.mod.err.character")
		default:
			value = cs[n].Key
		}
	}
	if taken(value) {
		return "", wordErr("editor.mod.err.named", value)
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
	return "", wordErr("editor.mod.err.nocharacter")
}

// Both pages show the fighter's words.
func adjustNumberKeys() []string {
	keys := slices.Clone(mod.AdjustStats[:])
	for _, w := range mod.AdjustSkills {
		keys = append(keys, w[0], w[0]+mod.AdjustExperienceSuffix)
	}
	return keys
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
	choices, ok := modHeroChoices[key]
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
	return ui.InspectionField{Key: key, Label: label, Column: 1, ReadOnly: true, Text: true, TextValue: text, Lines: []ui.InspectionLine{{Text: label + ": " + text}}}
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
		"remove":              x.word("editor.mod.remove"),
		"second-game.starter": x.word("editor.mod.second-game.pick"),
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
		s.syncModDocument(copy, copy.Pages, copy.Variables, false)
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
// grants him, at its tavern or inn talk when a mod joins him at one, or map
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
			case p.Trigger == base.JoinTalkEnd && p.Chapter != 0:
				return fmt.Sprintf(x.word("editor.mod.joinsinn"), p.Chapter, s.characterLabel(p.Talker))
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
	return x.word("editor.mod.readonly") + " " + x.modRefusalWords(x.mod.contextIssue)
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
		if w.Project.ownMap() != "" {
			return s.inspector.word("editor.mod.play.not.say")
		}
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
