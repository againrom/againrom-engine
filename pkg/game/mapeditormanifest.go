package game

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// defaultPackageManifest is a new package's manifest: it applies to game's
// family and names no author or description, which the modder writes.
func defaultPackageManifest(game base.Game) mod.Manifest {
	return mod.Manifest{Version: "1.0.0", API: 1, AppliesTo: []string{base.ModFamilyOf(game)}, PictureDensity: 1}
}

// secondGameKey is the manifest key naming the other game's install,
// secondGameChooseKey the main page's action opening the folder window for
// it and secondGamePickKey the action taking the starter's install for it.
const (
	secondGameKey       = "second-game"
	secondGameChooseKey = "second-game.pick"
	secondGamePickKey   = "second-game.starter"
)

// manifestOmitted are the string keys a new mod's manifest leaves out when
// empty. pictureDensityKey is left out too while it is 1.
var manifestOmitted = []string{"author", "description", secondGameKey}

const pictureDensityKey = "picture-density"

// installGame is the game of the open install, the first game with none.
func (x *MapInspector) installGame() base.Game {
	var p base.Profile
	if x.archives != nil {
		p = x.archives.Base.Profile
	}
	return p.GameOf()
}

// manifestValues are the keys the editor writes, from mod.ManifestKeys.
func (p editorPackageSpec) manifestValues(creating bool) map[string]any {
	m := p.Manifest
	if m.Version == "" {
		m = defaultPackageManifest(base.Profile{}.GameOf())
	}
	values := map[string]any{}
	for _, k := range mod.ManifestKeys {
		if k.Edit != mod.EditNone || creating && k.Name == "api" {
			values[k.Name] = k.Get(m)
		}
	}
	values["id"], values["title"] = p.ID, p.Title
	return values
}

func (p editorPackageSpec) manifestBytes(source []byte) ([]byte, error) {
	values := p.manifestValues(len(source) == 0)
	if len(source) != 0 {
		m, err := mod.ParseManifest(source)
		if err != nil {
			return nil, err
		}
		before := editorPackageSpec{ID: m.ID, Title: m.Title, Manifest: m}.manifestValues(false)
		for key, value := range values {
			if reflect.DeepEqual(value, before[key]) {
				delete(values, key)
			}
		}
		if api := p.Manifest.API; api > 0 && api != m.API {
			values["api"] = api
		}
	} else {
		for _, k := range mod.ManifestKeys {
			if list, ok := values[k.Name].([]string); ok && !k.Bases && len(list) == 0 {
				delete(values, k.Name)
			}
			if text, ok := values[k.Name].(string); ok && text == "" && slices.Contains(manifestOmitted, k.Name) {
				delete(values, k.Name)
			}
		}
		if p.Manifest.Density() == 1 {
			delete(values, pictureDensityKey)
		}
	}
	out, err := mod.WriteManifest(source, values)
	if err == nil {
		_, err = mod.ParseManifest(out)
	}
	return out, err
}

func isManifestField(key string) bool {
	k, ok := mod.ManifestKeyNamed(key)
	return ok && k.Edit != mod.EditNone
}

// manifestBases are the applies-to choices, from base.ModBases.
func manifestBases() []string {
	names := make([]string, len(base.ModBases))
	for i, b := range base.ModBases {
		names[i] = b.Name
	}
	return names
}

// baseName is the applies-to entry id in the window's words; an id the table
// of bases lacks stays as written.
func (x *MapInspector) baseName(id string) string {
	if word, ok := baseWords[id]; ok {
		return x.word(word)
	}
	return id
}

// baseWords are the word ids of the applies-to entries of base.ModBases.
var baseWords = map[string]string{
	base.AllBases: "editor.mod.base.common", base.ROM1: "editor.mod.base.rom1", base.ROM1EN: "editor.mod.base.rom1-en",
	base.ROM1RU: "editor.mod.base.rom1-ru", base.ROM2: "editor.mod.base.rom2", base.ROM2EN: "editor.mod.base.rom2-en",
	base.ROM2RU: "editor.mod.base.rom2-ru",
}

// baseNames is a comma-separated list of applies-to entries, each by its name.
func (x *MapInspector) baseNames(list string) string {
	ids := strings.Split(list, ",")
	for i, id := range ids {
		ids[i] = x.baseName(strings.TrimSpace(id))
	}
	return strings.Join(ids, ", ")
}

func (s *mapInspectionEdits) manifestFields() []ui.InspectionField {
	p := s.workspace.Package
	values := p.manifestValues(false)
	bases := manifestBases()
	var fields []ui.InspectionField
	for _, k := range mod.ManifestKeys {
		if k.Edit != mod.EditField {
			continue
		}
		if n, ok := values[k.Name].(int); ok {
			f := ui.InspectionField{Key: k.Name, Label: s.inspector.modFieldLabel(k.Name), Value: int64(n)}
			for _, v := range k.Numbers {
				f.Choices = append(f.Choices, s.inspector.textChoice(int64(v), strconv.Itoa(v)))
			}
			fields = append(fields, f)
			continue
		}
		value, ok := values[k.Name].(string)
		if !ok {
			value = strings.Join(values[k.Name].([]string), ", ")
		}
		f := workspaceText(k.Name, s.inspector.modFieldLabel(k.Name), value)
		if k.Bases {
			f.Text, f.Value = false, -1
			for n, base := range bases {
				f.Choices = append(f.Choices, s.inspector.textChoice(int64(n), s.inspector.baseName(base)))
				if base == value {
					f.Value = int64(n)
				}
			}
			if f.Value == -1 {
				f.Choices = append(f.Choices, s.inspector.textChoice(-1, value))
			}
		}
		fields = append(fields, f)
	}
	// With no second game stored, the starter's install of the other game
	// fills it in at one press; the row's Choose button opens the folder
	// window (modFields), and the line reports the stored folder.
	if p.Manifest.SecondGame == "" {
		if _, ok := s.starterOtherInstall(); ok {
			fields = append(fields, ui.InspectionField{Key: secondGamePickKey, Label: s.inspector.word("editor.mod.second-game.pick"),
				Meaning: s.inspector.word("editor.mod.second-game.pick.help"), Action: true})
		}
	}
	if p.Manifest.SecondGame != "" {
		fields = append(fields, s.secondGameNote())
	}
	return fields
}

// secondGameNote is the Сведения line of the stored second-game folder:
// which game and language its install is and how many structures, objects
// and creatures it offers, or why the folder is not used.
func (s *mapInspectionEdits) secondGameNote() ui.InspectionField {
	x := s.inspector
	root := strings.TrimSpace(s.workspace.Package.Manifest.SecondGame)
	text := ""
	if err := s.checkSecondGame(root); err != nil {
		text = fmt.Sprintf(x.word("editor.mod.second-game.refused"), err.Error())
	} else {
		structures, objects := s.otherGameCounts()
		text = fmt.Sprintf(x.word("editor.mod.second-game.added"), x.baseName(InspectInstall(root).BaseID()), structures, objects, s.otherCreatureCount())
	}
	return x.pageLine(ui.NoteInfo, secondGameKey+".info", "", text)
}

// checkSecondGame refuses a second-game folder that is not a valid install
// of the other game: why it is not, in plain words. The editor's own game
// is not the other game.
func (s *mapInspectionEdits) checkSecondGame(root string) error {
	x := s.inspector
	info := InspectInstall(root)
	if !info.Valid() {
		if len(info.Missing) > 0 {
			return wordErr("editor.mod.second-game.err.install", strings.Join(info.Missing, ", "))
		}
		return wordErr("editor.mod.second-game.err.notinstall")
	}
	if campaignOf(x.installGame()).ownsGame(info.Base.Profile.GameOf()) == nil {
		return wordErr("editor.mod.second-game.err.same", x.baseName(info.BaseID()))
	}
	return nil
}

func (s *mapInspectionEdits) setManifestField(key, text string) (*ui.InspectionDocument, error) {
	row, _ := mod.ManifestKeyNamed(key)
	if row.Bases && text == "-1" {
		return nil, nil
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		if key == "id" && s.inspector.mod != nil && text != w.Package.ID {
			return wordErr("editor.mod.err.keepid")
		}
		if s.inspector.mod == nil && (key == "id" || key == "title") {
			if key == "id" {
				id := strings.TrimSpace(text)
				if ok, reserved := admitModID(id); !ok {
					if reserved {
						return wordErr("editor.mod.err.reservedid", TestPlayModID)
					}
					return wordErr("editor.mod.err.badid", id)
				}
				w.Package.ID, w.Package.Manifest.ID = id, id
				return nil
			}
			w.Package.Title, w.Package.Manifest.Title = strings.TrimSpace(text), strings.TrimSpace(text)
			return nil
		}
		source := []byte(nil)
		if w.Project != nil {
			source = w.Project.Manifest
		}
		source, err := w.Package.manifestBytes(source)
		if err != nil {
			return err
		}
		var value any = text
		switch {
		case key == secondGameKey:
			text = strings.TrimSpace(text)
			if text != "" {
				if err := s.checkSecondGame(text); err != nil {
					return err
				}
			}
			value = text
		case row.Bases:
			bases := manifestBases()
			if n, err := strconv.Atoi(text); err == nil && n >= 0 && n < len(bases) {
				text = bases[n]
			}
			if !slices.Contains(bases, text) {
				return wordErr("editor.mod.err.appliesto")
			}
			value = []string{text}
		case row.Value == mod.ManifestInt:
			n, err := strconv.Atoi(strings.TrimSpace(text))
			if err != nil {
				return wordErr("editor.handout.err.number", wordRef("editor.mod."+key))
			}
			value = n
		case row.Value == mod.ManifestList:
			var list []string
			if strings.TrimSpace(text) != "" {
				for _, id := range strings.Split(text, ",") {
					list = append(list, strings.TrimSpace(id))
				}
			}
			value = list
		}
		out, err := mod.WriteManifest(source, map[string]any{key: value})
		if err != nil {
			return err
		}
		m, err := mod.ParseManifest(out, true)
		if err != nil {
			return err
		}
		if ok, reserved := admitModID(m.ID); key == "id" && !ok {
			if reserved {
				return wordErr("editor.mod.err.reservedid", TestPlayModID)
			}
			return wordErr("editor.mod.err.badid", m.ID)
		}
		w.Package.ID, w.Package.Title, w.Package.Manifest = m.ID, m.Title, m
		return nil
	})
}

// pickSecondGame writes the starter's install of the other game into the
// manifest's second-game, through the manifest's own writer. With no such
// install listed nothing changes.
func (s *mapInspectionEdits) pickSecondGame() (*ui.InspectionDocument, error) {
	root, ok := s.starterOtherInstall()
	if !ok {
		return nil, nil
	}
	return s.setManifestField(secondGameKey, root)
}
