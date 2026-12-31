package game

import (
	"bytes"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

const scriptExample = `def hunt(v):
    return ui.window("Hunt", ui.value("Monsters", v.kills))

ui.entry("panel", "Hunt", hunt)
`

func scriptNames(d *editorModDocument) []string {
	var names []string
	for name, data := range d.Files {
		if data != nil && (mod.ScriptPath(name) || name == d.ScriptEntry) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func sameScriptText(a, b []byte) bool {
	return (a == nil) == (b == nil) && bytes.Equal(a, b)
}

func (w *editorWorkspaceState) exampleName() string {
	name := w.Package.Manifest.Entry
	if name == "" {
		name = mod.EntryName
	}
	view := projectView(nil, w.Project.Files)
	if _, held := view.Draft(name); !held && namefold.ModTree(name) == mod.EntryName {
		return mod.EntryName
	}
	for n := 1; ; n++ {
		module := "hunt.star"
		if n > 1 {
			module = "hunt" + strconv.Itoa(n) + ".star"
		}
		if _, held := view.Draft(module); !held && namefold.ModTree(name) != module {
			return module
		}
	}
}

func (s *mapInspectionEdits) scriptFields() []ui.InspectionField {
	if !s.modPageHolds() || s.workspace.Project == nil {
		return nil
	}
	x, w := s.inspector, s.workspace
	var out []ui.InspectionField
	add := "editor.mod.scripts.new"
	if w.exampleName() != mod.EntryName {
		add = "editor.mod.scripts.module"
	}
	out = append(out,
		ui.InspectionField{Key: "new", Label: x.word(add), Action: true},
		ui.InspectionField{Key: "check", Label: x.word("editor.mod.scripts.check"), Action: true},
		ui.InspectionField{Key: "preview", Label: x.word("editor.mod.scripts.preview"), Action: true})
	for _, name := range scriptNames(w.Project) {
		b := w.Project.Files[name]
		f := workspaceText(name+".source", x.word("editor.mod.scripts.source"), string(b))
		f.Group, f.TextLines = name, 16
		if !utf8.Valid(b) {
			f.TextValue, f.ReadOnly = x.word("editor.mod.scripts.encoding"), true
		}
		out = append(out, f)
	}
	return out
}

func (s *mapInspectionEdits) setScriptField(key, value string) (*ui.InspectionDocument, error) {
	if !s.modPageHolds() || s.workspace.Project == nil {
		return nil, wordErr("editor.mod.err.nofolder")
	}
	return s.editKind(func(k kindFiles) error {
		if key == "new" {
			name := k.w.exampleName()
			if name == mod.EntryName {
				k.w.Package.Manifest.API = 2
			}
			return k.put(name, []byte(scriptExample))
		}
		name, ok := strings.CutSuffix(key, ".source")
		data := k.w.Project.Files[name]
		if !ok || !mod.ScriptPath(name) && name != k.w.Project.ScriptEntry || data == nil || !utf8.Valid(data) || !utf8.ValidString(value) {
			return wordErr("editor.mod.scripts.invalid", key)
		}
		if len(value) > mod.MaxFileBytes {
			return wordErr("editor.mod.why.tree.big", name, mod.MaxFileBytes)
		}
		return k.put(name, []byte(value))
	})
}

func (s *mapInspectionEdits) CheckScripts(preview bool) (_ []string, _ []ui.ScriptPreview, said error) {
	defer s.worded(&said)
	if !s.modPageHolds() || s.workspace.Project == nil {
		return nil, nil, wordErr("editor.mod.err.nofolder")
	}
	x, w := s.inspector, s.workspace
	m, d := x.mod, w.Project
	files := map[string][]byte{}
	for _, name := range scriptNames(d) {
		files[name] = d.Files[name]
	}
	saved := s.savedProject(s.UnsavedParts())
	for _, name := range scriptNames(saved) {
		if _, present := files[name]; !present {
			files[name] = nil
		}
	}
	var lines []string
	for name, data := range files {
		if !sameScriptText(s.modDiskBytes(name), data) {
			lines = append(lines, x.word("editor.mod.scripts.disk"))
			break
		}
	}
	source, err := w.Package.manifestBytes(d.Manifest)
	if err != nil {
		return lines, nil, err
	}
	project := mod.Load(m.dir)
	if project.Err != nil {
		return lines, nil, project.Err
	}
	project.Manifest, err = mod.ParseManifest(source)
	if err != nil {
		return lines, nil, err
	}
	files[mod.ManifestName] = source
	for _, name := range []string{mod.SettingsName, mod.StateName} {
		if b, held := d.Files[name]; held {
			files[name] = b
		} else if _, held := saved.Files[name]; held {
			files[name] = nil
		}
	}
	result, err := x.loadProject(project, m.base, false, &mod.FolderDraft{Dir: m.dir, Files: files})
	if err != nil {
		return lines, nil, err
	}
	var windows []ui.ScriptPreview
	var townPages bool
	for i := range result.Views {
		entry := &result.Views[i]
		entry.Press = nil
		if entry.Place == "town" {
			townPages = true
			continue
		}
		if preview && entry.Mod == m.id && entry.Place != "hud" && entry.Fill != nil {
			windows = append(windows, ui.ScriptPreview{Entry: *entry})
		}
	}
	if !preview {
		told, err := s.checkScriptWords(&result, townPages)
		lines = append(append(lines, told...), ModCheckLines(result)...)
		if faults := result.PageErrors; len(faults) > 0 {
			if err != nil {
				faults = append(faults, x.contextError(err))
			}
			err = errors.New(strings.Join(faults, "\n"))
		}
		return lines, nil, err
	}
	var sample *InstallResources
	if townPages {
		f, err := s.scriptFork(&result)
		if err != nil {
			return lines, nil, err
		}
		if f != nil {
			sample = &f.InstallResources
			a, err := f.checkPageApp(result.Views)
			if err != nil {
				return lines, nil, err
			}
			lines = append(lines, a.ModEntryWarnings()...)
			a.SetGameMenuArt(f.gameMenuArt())
			f.wireMenuArt(a)
			windows = append(windows, a.TownScriptPreviews(m.id, f.InstallResources.previewTown(&f.CampaignSession))...)
		}
	}
	if len(windows) != 0 {
		if sample == nil && x.table != nil {
			sample = &InstallResources{Table: x.table, Archives: x.archives, Words: ui.AuthoredWords(), Font: resolved(x.font, nil)}
			sample.Words.Engine = words.For(x.pageLanguage())
		}
		if sample != nil {
			host := &townScreen{shopController: shopController{in: sample}}
			items := host.PageItems()
			for i := range windows {
				windows[i].SampleItems = items
			}
		}
	}
	if townPages {
		lines = append(lines, ModCheckLines(result)...)
	}
	return lines, windows, nil
}

// scriptFork is the fork a script is checked and shown on: the game with the
// draft of the project.
func (s *mapInspectionEdits) scriptFork(result *modrt.Result) (*FrontEnd, error) {
	x, w := s.inspector, s.workspace
	if err := x.campaignDraftRows(result, w, projectView(x.mod.files, w.Project.Files)); err != nil {
		return nil, err
	}
	f, _, err := x.admittedFork(*result, x.mod.checks)
	return f, err
}

// checkScriptWords answers what -check says of the words and the town buttons
// of a script. A mod that needs neither builds no fork.
func (s *mapInspectionEdits) checkScriptWords(result *modrt.Result, townPages bool) ([]string, error) {
	var f *FrontEnd
	if townPages || result.HoldsWords() {
		var err error
		if f, err = s.scriptFork(result); err != nil {
			return nil, err
		}
	}
	if f == nil {
		_, warnings := result.CheckPageItems(nil, func(string, string) bool { return true }, nil, nil)
		return warnings, nil
	}
	lines, err := f.checkPageItems(*result)
	if err != nil || !townPages {
		return lines, err
	}
	a, err := f.checkPageApp(result.Views)
	if err != nil {
		return lines, err
	}
	return append(lines, a.ModEntryWarnings()...), nil
}

func (in *InstallResources) previewTown(s *CampaignSession) func(int, bool) {
	return func(id int, mage bool) {
		c := in.Campaign.Value()
		if c.Towns == nil {
			c.Towns = townBookOf(in.profile())
		}
		t := NewTown(c)
		t.resetTownStates(c.Towns.entries().Towns, nil)
		t.selectTownState(id)
		if t.holdsDestinations() {
			t.second.current = partyPlace{kind: placeTown, id: id}
		}
		t.open = true
		s.Town = t
		s.Carried = MissionPartyAs(mage, in.StartWeapon.Value(), in.Bodies, in.Table)
	}
}
