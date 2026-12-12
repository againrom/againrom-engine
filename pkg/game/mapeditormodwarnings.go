package game

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"againrom/pkg/modrt"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// Only the location prefix is needed for page navigation and fallback text.
var (
	modLineMod  = regexp.MustCompile(`^mod "[^"]*": `)
	modLineFile = regexp.MustCompile(`^([^\s:]+\.[A-Za-z0-9]+)(?::[0-9]+)?: `)
)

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

func (x *MapInspector) modRefusalWords(line string) string {
	var cause error
	if x.mod != nil {
		cause = x.mod.contextCause
	}
	return x.modRefusal(line, cause)
}

func (x *MapInspector) modRefusal(line string, cause error) string {
	page, _, reason := modLineParts(line)
	var r *words.Refusal
	var say string
	if errors.As(cause, &r) {
		local := *r
		if r.ID == "editor.mod.why.appliesto" {
			local.Args = []any{x.baseNames(r.Args[0].(string)), x.baseNames(r.Args[1].(string))}
		}
		say = local.Worded(words.For(x.pageLanguage()))
	} else {
		say = fmt.Sprintf(x.word("editor.mod.why.other"), reason)
	}
	if page == "" {
		return say
	}
	return x.word(modPageTab[page]) + ": " + say
}

// modWarningLine is a check warning of the mod's run in the window's words:
// what is wrong, which mission by its name and what to do. The page a
// warning opens is the Missions page unless the file it names has a page.
func (s *mapInspectionEdits) modWarningLine(warning error) ui.ModStatusLine {
	x := s.inspector
	page, _, reason := modLineParts(warning.Error())
	opens := page
	if opens == "" {
		opens = ui.ModMissionsPage
	}
	line := ui.ModStatusLine{Page: opens}
	var r *words.Refusal
	if errors.As(warning, &r) {
		local := *r
		switch r.ID {
		case "editor.mod.warn.mapplain":
			file := r.Args[0].(string)
			if name := s.warnedMission(file); name != "" {
				local.ID = "editor.mod.warn.map"
				local.Args = []any{name, file, r.Args[1]}
			}
		case "editor.mod.warn.companion":
			d := &editorModDocument{}
			if s.workspace != nil && s.workspace.Project != nil {
				d = s.workspace.Project
			}
			local.Args = []any{s.missionLabel(d, r.Args[0].(int)), s.characterLabel(r.Args[1].(int))}
		}
		line.Text = local.Worded(words.For(x.pageLanguage()))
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
