package game

import (
	"fmt"
	"regexp"
	"strings"

	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

// The mod loader and the checks word their lines in English for the log:
// `mod "id": file:line: reason`. W shows each in its own words, so these
// patterns read the shapes of those lines and the word table says them.
var (
	modLineMod      = regexp.MustCompile(`^mod "[^"]*": `)
	modLineFile     = regexp.MustCompile(`^([^\s:]+\.[A-Za-z0-9]+)(?::[0-9]+)?: `)
	modLineMapCheck = regexp.MustCompile(`^map (\S+): (?:warning|error) \S+ (?:map|\S+ #[0-9]+)(?: cell [0-9]+,[0-9]+)?: (.*)$`)
	modLineCompany  = regexp.MustCompile(`^companion ([0-9]+) of mission ([0-9]+) is met nowhere after it`)
	modLineNothing  = regexp.MustCompile(`; the file replaces nothing$`)
)

// modLineReasons are the loader's refusals W words: the pattern of the
// reason and the word that says it, the pattern's groups its arguments.
var modLineReasons = []struct {
	re   *regexp.Regexp
	word string
	args func(x *MapInspector, groups []string) []any
}{
	{regexp.MustCompile(`^the install has no item tables for the mods to extend$`), "editor.mod.why.items", nil},
	{regexp.MustCompile(`^the game has no spell table$`), "editor.mod.why.spells", nil},
	{regexp.MustCompile(`^applies-to (.+) does not include the active base (.+)$`), "editor.mod.why.appliesto", func(x *MapInspector, g []string) []any {
		return []any{x.baseNames(g[0]), x.baseNames(g[1])}
	}},
	{regexp.MustCompile(`^.*?(\S+): no such file in the mod folder$`), "editor.mod.why.nofile", nil},
	{regexp.MustCompile(`^character "(.+)" is not in the character catalog`), "editor.mod.why.character", nil},
	{regexp.MustCompile(`^terrain group ([0-9]+) has no strip for column ([0-9]+);`), "editor.mod.why.strip", nil},
	{regexp.MustCompile(`^speaker record ([0-9]+) has no picture and is bound to no unit`), "editor.mod.why.speaker", nil},
	{regexp.MustCompile(`^(?:name|label|title) must be 1 to ([0-9]+) bytes`), "editor.mod.why.namelength", nil},
}

// modLineParts splits a loader line into the page its file belongs to (empty
// for a file no page edits), the file and the reason.
func modLineParts(line string) (page, file, reason string) {
	reason = modLineMod.ReplaceAllString(line, "")
	if m := modLineFile.FindStringSubmatch(reason); m != nil {
		file, reason = m[1], reason[len(m[0]):]
		if p, ok := warningPage(file); ok {
			page = p
		}
	}
	return page, file, reason
}

// modRefusalWords is a loader refusal in the window's words: the page its
// file belongs to, then the reason said as a sentence. A reason the table
// does not know keeps the loader's text, which the log holds as well.
func (x *MapInspector) modRefusalWords(line string) string {
	page, _, reason := modLineParts(line)
	if reason == x.word("editor.mod.err.bodyinstall") {
		return reason
	}
	say := fmt.Sprintf(x.word("editor.mod.why.other"), reason)
	for _, r := range modLineReasons {
		if m := r.re.FindStringSubmatch(reason); m != nil {
			var args []any
			if r.args != nil {
				args = r.args(x, m[1:])
			}
			for _, g := range m[1:] {
				if r.args == nil {
					args = append(args, g)
				}
			}
			say = fmt.Sprintf(x.word(r.word), args...)
			break
		}
	}
	if page == "" {
		return say
	}
	return x.word(modPageTab[page]) + ": " + say
}

// modWarningLine is a check warning of the mod's run in the window's words:
// what is wrong, which mission by its name and what to do. The page a
// warning opens is the Missions page unless the file it names has a page.
func (s *mapInspectionEdits) modWarningLine(warning string) ui.ModStatusLine {
	x := s.inspector
	page, file, reason := modLineParts(warning)
	opens := page
	if opens == "" {
		opens = ui.ModMissionsPage
	}
	line := ui.ModStatusLine{Page: opens}
	if m := modLineMapCheck.FindStringSubmatch(reason); m != nil {
		if name := s.warnedMission(m[1]); name != "" {
			line.Text = fmt.Sprintf(x.word("editor.mod.warn.map"), name, m[1], m[2])
		} else {
			line.Text = fmt.Sprintf(x.word("editor.mod.warn.mapplain"), m[1], m[2])
		}
		return line
	}
	if m := modLineCompany.FindStringSubmatch(reason); m != nil {
		var npc, mission int
		fmt.Sscan(m[1], &npc)
		fmt.Sscan(m[2], &mission)
		d := &editorModDocument{}
		if s.workspace != nil && s.workspace.Project != nil {
			d = s.workspace.Project
		}
		line.Text = fmt.Sprintf(x.word("editor.mod.warn.companion"), s.missionLabel(d, mission), s.characterLabel(npc))
		return line
	}
	if modLineNothing.MatchString(reason) && file != "" {
		line.Text = fmt.Sprintf(x.word("editor.mod.warn.nothing"), file)
		return line
	}
	if page != "" {
		line.Text = fmt.Sprintf(x.word("editor.mod.overview.warn"), x.word(modPageTab[page]))
		return line
	}
	line.Text = fmt.Sprintf(x.word("editor.mod.warn.other"), reason)
	return line
}

// warnedMission is the name of the mission whose map is the file a check
// warning names: its title, else its key; empty when no row holds that map.
// The project's rows come first, as the modder edits them.
func (s *mapInspectionEdits) warnedMission(mapFile string) string {
	x := s.inspector
	lang := modrt.LanguageFor(x.mod.base)
	rows := x.mod.description().Missions
	if s.workspace != nil && s.workspace.Project != nil {
		rows = s.workspace.Project.Missions
	}
	for _, m := range rows {
		if strings.ReplaceAll(m.Map, "{lang}", lang) != mapFile {
			continue
		}
		if m.Title != "" {
			return m.Title
		}
		return m.RowID()
	}
	return ""
}
