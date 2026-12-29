package game

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
)

func modPackageSpec(m mod.Mission, previous editorPackageSpec) editorPackageSpec {
	m = mod.CloneMission(m)
	return editorPackageSpec{ID: previous.ID, Title: previous.Title, Manifest: mod.CloneManifest(previous.Manifest), Kind: m.Kind, Number: m.Number, After: m.After, Guest: m.Guest, Chapter: m.Chapter, Gold: m.Gold, Party: m.Party, Class: m.Class, Sex: m.Sex, AutoGetMission: m.AutoGetMission, Links: m.Links, MainParty: m.MainParty,
		Report: m.Report, ReportPlace: m.ReportPlace, RouteColor: m.RouteColor, Adjust: m.Adjust}
}

func sameWorkspace(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var left, right editorWorkspaceState
	decodeWorkspace(a, &left)
	decodeWorkspace(b, &right)
	if left.Project == nil || right.Project == nil {
		return false
	}
	// The project's drafts hold the pages of a map of the mod; those of a map
	// outside it are in Pages alone.
	if l, r := left.Project, right.Project; l.Selected < 0 && l.Loose == "" && r.Selected < 0 && r.Loose == "" && !sameTexts(&left, &right) {
		return false
	}
	for _, w := range []*editorWorkspaceState{&left, &right} {
		w.Pages = nil
		w.Package = editorPackageSpec{ID: w.Package.ID, Title: w.Package.Title, Manifest: w.Package.Manifest}
		w.Project.Selected, w.Project.Loose = 0, ""
	}
	x, _ := json.Marshal(left)
	y, _ := json.Marshal(right)
	return bytes.Equal(x, y)
}

// syncModDocument writes the selected row's edits into the project's
// drafts: the map when mapChanged, each page that differs from oldPages,
// and the labels file beside the map when w's variables are not oldVariables.
func (s *mapInspectionEdits) syncModDocument(w *editorWorkspaceState, oldPages map[string][]byte, oldVariables mapVariables, mapChanged bool) error {
	d := w.Project
	if d == nil || d.Selected >= len(d.Missions) {
		return nil
	}
	m, row, err := d.current(w.Package, s.inspector.word)
	if err != nil || m.Off {
		return nil
	}
	place := draftPlace(m)
	if mapChanged {
		// A map whose record cannot be made keeps its draft as it was: a
		// draft without the record would lose the pages the map holds inside.
		// With the switch off those pages go into the map's folder drafts.
		b, err := s.mapBytes(mapDraft)
		if err == nil && !s.TextsInside() {
			err = s.unfoldTexts(d.Files, place.Map, b)
		}
		if err != nil {
			return err
		}
		d.Files[place.Map] = b
	}
	if !maps.Equal(w.Variables, oldVariables) {
		d.Files[place.Labels()] = encodeMapLabels(w.Variables)
	}
	s.syncDialogueDrafts(d, place.Dialogs(), w.Dialogues)
	for name, b := range w.Pages {
		if bytes.Equal(b, oldPages[name]) {
			continue
		}
		if rel, held := s.sectionPage(w, name); held {
			d.Files[rel] = bytes.Clone(b)
			continue
		}
		lang := s.inspector.pageLanguage()
		folder, sibling := draftPageFolder(m, lang), place.Pages(lang)
		for _, root := range []string{sibling, place.Pages("")} {
			rel := path.Join(root, name)
			if _, pending := d.Files[rel]; pending {
				folder = sibling
				break
			}
			if s.inspector.mod != nil {
				if info, err := os.Stat(filepath.Join(s.inspector.mod.dir, filepath.FromSlash(rel))); err == nil && !info.IsDir() {
					folder = sibling
					break
				}
			}
		}
		d.Files[path.Join(folder, name)] = bytes.Clone(b)
	}
	if row {
		d.Missions[d.Selected] = m
	}
	return nil
}

// A new page goes to the declared folder or beside the map.
func draftPageFolder(m mod.Mission, lang string) string {
	if m.Texts != "" {
		return strings.ReplaceAll(m.Texts, "{lang}", lang)
	}
	return draftPlace(m).Pages(lang)
}

func (s *mapInspectionEdits) unfoldProjectTexts(d *editorModDocument, b []byte) {
	_ = s.unfoldTexts(d.Files, d.ownMap(), b)
	for _, t := range s.openEdits() {
		if t == s || !t.savedInside {
			continue
		}
		if m, ok := t.ownMission(d); ok {
			_ = t.unfoldTexts(d.Files, m.Map, d.Files[m.Map])
		}
	}
}

func (s *mapInspectionEdits) unfoldTexts(files map[string][]byte, name string, b []byte) error {
	if name == "" || !s.savedInside || len(b) == 0 {
		return nil
	}
	if _, held, _ := alm.TextsOf(b); held {
		return nil
	}
	inside, _, _, err := s.sourceTexts()
	place := mod.MissionPlace{Map: name}
	for page, data := range inside {
		rel := path.Join(place.Pages(""), page)
		if _, drafted := files[rel]; !drafted {
			files[rel] = data
		}
	}
	return err
}

func (s *mapInspectionEdits) refreshModSelection(readFile bool) {
	if s.inspector.mod == nil || s.workspace.Project == nil {
		return
	}
	d := s.workspace.Project
	if d.Selected < 0 || d.Selected >= len(d.Missions) {
		return
	}
	m := d.Missions[d.Selected]
	s.inspector.mod.selected = m.RowID()
	if !readFile {
		return
	}
	if b, err := os.ReadFile(filepath.Join(s.inspector.mod.dir, filepath.FromSlash(m.Map))); err == nil {
		s.saved, s.savedInside = alm.WithoutTextsRecord(b)
		// The script count is a word the save alone writes (ALM-TRIGMETA-166), so
		// the file's count is no change of the open map.
		if at := alm.FileHeaderSize + alm.RecordHeaderSize + alm.MetaWord28; s.model != nil {
			if open := s.model.Bytes(); len(open) >= at+4 && len(s.saved) >= at+4 {
				copy(s.saved[at:at+4], open[at:at+4])
			}
		}
	}
}
