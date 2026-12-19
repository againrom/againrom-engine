package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// dollsAddKey is the Dolls page's adder.
const dollsAddKey = "newdoll"

// dollAssets is the folder of the mod's doll pictures.
const dollAssets = "dolls"

// dollName names a record where the page shows it.
func dollName(r mod.Doll) string { return fmt.Sprintf("%s %d", r.Figure, r.Face) }

// dollFile is the name of the picture of the doll of figure and face.
func dollFile(figure string, face int32) string { return fmt.Sprintf("%s-%d.png", figure, face) }

// modDollList is the dolls the open mod declares in the draft of w.
func (x *MapInspector) modDollList(w *editorWorkspaceState) []mod.Doll {
	if x.mod == nil {
		return nil
	}
	var d *editorModDocument
	if w != nil {
		d = w.Project
	}
	held, err := x.heldRows(d, nil, mod.DollsFile)
	if err != nil {
		return nil
	}
	return held.Dolls.Dolls
}

// dollsRows is the Dolls page as rows: written whole, and its save gate,
// which refuses a doll whose picture the game cannot read.
var dollsRows = pageRows{kinds: []pageKind{placedKind("doll", func(d mod.Data) int { return len(d.Dolls.Dolls) })},
	draft: (*mapInspectionEdits).dollsDraft, files: heldFiles(mod.DollsFile), save: "editor.dolls.err.save",
	check: func(s *mapInspectionEdits, held mod.Data) error {
		x := s.inspector
		for _, r := range held.Dolls.Dolls {
			if _, err := encodeDollSheet(r.PictureBytes); err != nil {
				return fmt.Errorf(x.word("editor.dolls.err.save"), dollName(r), err)
			}
		}
		return nil
	}}

// dollsFields is W's Dolls page: the Add button, then each doll's figure,
// face, picture and removal.
func (s *mapInspectionEdits) dollsFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	held, err := s.heldRows(project, nil, mod.DollsFile)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	add := workspaceText(dollsAddKey, x.word("editor.dolls.add"), "")
	add.Pick = []string{"png"}
	add.Meaning = x.word("editor.dolls.add.help")
	out := []ui.InspectionField{add}
	for i, r := range held.Dolls.Dolls {
		key := "doll." + strconv.Itoa(i) + "."
		start := len(out)
		figure := ui.InspectionField{Key: key + "figure", Label: x.word("editor.dolls.figure"), Meaning: x.word("editor.dolls.figure.help")}
		for n, name := range mod.DollFigures {
			figure.Choices = append(figure.Choices, x.textChoice(int64(n+1), name))
			if name == r.Figure {
				figure.Value = int64(n + 1)
			}
		}
		face := workspaceText(key+"face", x.word("editor.dolls.face"), strconv.Itoa(int(r.Face)))
		face.Meaning = fmt.Sprintf(x.word("editor.dolls.face.help"), mod.MinDollFace, mod.MaxDollFace)
		file := workspaceText(key+"picture", x.word("editor.dolls.picture"), "")
		file.Pick = []string{"png"}
		file.Meaning = x.word("editor.dolls.picture.help")
		out = append(out, figure, face, x.dataLine(key+"file", r.Picture, fmt.Sprintf(x.word("editor.dolls.picture.is"), r.Picture)), file)
		if pic, err := decodeDollPreview(r.PictureBytes); err == nil {
			out = append(out, ui.InspectionField{Key: key + "look", ReadOnly: true, Picture: pic})
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: x.word("editor.dolls.remove"), Meaning: x.word("editor.dolls.remove.help"), Action: true, Column: 1})
		for k := start; k < len(out); k++ {
			out[k].Group = dollName(r)
		}
	}
	return out
}

// editDolls is one draft step of the dolls file in the project w.
func (s *mapInspectionEdits) editDolls(w *editorWorkspaceState, edit func(*mod.DollData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, []string{mod.DollsFile}, func(d *mod.Data) error { return edit(&d.Dolls) })
}

// setDollsField makes one edit of the Dolls page a draft step.
func (s *mapInspectionEdits) setDollsField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.dollsEdit)
}

func (s *mapInspectionEdits) dollsEdit(key, value string) (*ui.InspectionDocument, error) {
	if key == dollsAddKey {
		return s.dollPictureReplacing(-1, value, nil, false)
	}
	if kind, i, field, ok := modRowKey(key); ok && kind == "doll" && field == "picture" {
		return s.dollPictureReplacing(i, value, s.inspector.modGone("editor.dolls.err.gone", key), false)
	}
	return s.editKind(func(k kindFiles) error { return s.dollsDraft(k, key, value) })
}

// dollPictureReplacing imports the host file value as the picture of doll i,
// or, for i below 0, as a new doll's, the import of the mod's assets in one
// draft step with the record.
func (s *mapInspectionEdits) dollPictureReplacing(i int, value string, gone error, replace bool) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	im, err := s.dollImport(s.workspace.Project, i, value, gone)
	if err != nil {
		return nil, err
	}
	_, doc, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		return s.dollPictureReplacing(i, value, gone, true)
	})
	return doc, err
}

// dollsDraft is the Dolls page's edit of key to value in the draft step k.
// An add or a picture imports its file in the same step.
func (s *mapInspectionEdits) dollsDraft(k kindFiles, key, value string) error {
	gone := s.inspector.modGone("editor.dolls.err.gone", key)
	if key == dollsAddKey {
		im, err := s.dollImport(k.w.Project, -1, value, gone)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	kind, i, field, ok := modRowKey(key)
	if !ok || kind != "doll" {
		return gone
	}
	if field == "picture" {
		im, err := s.dollImport(k.w.Project, i, value, gone)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	return s.editDolls(k.w, func(d *mod.DollData) error {
		if i >= len(d.Dolls) {
			return gone
		}
		return s.editDoll(k, d, i, field, value, gone)
	})
}

// dollFreeFace is the first face of figure from MinDollFace on that no doll
// of d holds.
func dollFreeFace(d mod.DollData, figure string) (int32, bool) {
	for face := int32(mod.MinDollFace); face <= mod.MaxDollFace; face++ {
		if !slices.ContainsFunc(d.Dolls, func(o mod.Doll) bool { return o.Figure == figure && o.Face == face }) {
			return face, true
		}
	}
	return 0, false
}

// dollImport is the host file value as the picture of doll i, or, for i
// below 0, of a new doll of the first figure at its first free face.
func (s *mapInspectionEdits) dollImport(project *editorModDocument, i int, value string, gone error) (pageImport, error) {
	x := s.inspector
	if value == "" {
		return pageImport{}, errors.New(x.word("editor.dolls.err.nopath"))
	}
	held, err := s.heldRows(project, nil, mod.DollsFile)
	if err != nil {
		return pageImport{}, err
	}
	figure, face := mod.DollFigures[0], int32(0)
	if i >= 0 {
		if i >= len(held.Dolls.Dolls) {
			return pageImport{}, gone
		}
		figure, face = held.Dolls.Dolls[i].Figure, held.Dolls.Dolls[i].Face
	} else {
		var ok bool
		if face, ok = dollFreeFace(held.Dolls, figure); !ok {
			return pageImport{}, fmt.Errorf(x.word("editor.dolls.err.full"), figure)
		}
	}
	rel, data, err := s.modAssetDraft(dollAssets, value, dollFile(figure, face), noSlot)
	if err != nil {
		return pageImport{}, err
	}
	own := i >= 0 && namefold.ModTree(held.Dolls.Dolls[i].Picture) == namefold.ModTree(rel)
	return pageImport{files: []modDraftFile{{rel, data}}, own: own, edit: func(w *editorWorkspaceState, rels []string) error {
		return s.editDolls(w, func(d *mod.DollData) error {
			if i < 0 {
				d.Dolls = append(d.Dolls, mod.Doll{Mod: x.mod.id, File: mod.DollsFile, Figure: figure, Face: face, Picture: rels[0]})
				return nil
			}
			if i >= len(d.Dolls) {
				return gone
			}
			d.Dolls[i].Picture = rels[0]
			return nil
		})
	}}, nil
}

// dollPictureFree reports that the picture of a removed doll out of the draft when
// is a draft asset of the doll folder that no doll names.
func dollPictureFree(d *mod.DollData, pic string) bool {
	return pic != "" && !slices.ContainsFunc(d.Dolls, func(o mod.Doll) bool { return o.Picture == pic }) && mod.HeldDraft(pic) &&
		strings.HasPrefix(namefold.ModTree(pic), mod.AssetsFolder+"/"+dollAssets+"/")
}

// editDoll makes the figure or face change or the removal of doll i.
func (s *mapInspectionEdits) editDoll(k kindFiles, d *mod.DollData, i int, field, value string, gone error) error {
	x := s.inspector
	r := &d.Dolls[i]
	switch field {
	case "remove":
		pic := r.Picture
		d.Dolls = slices.Delete(d.Dolls, i, i+1)
		if dollPictureFree(d, pic) {
			return k.drop(pic)
		}
	case "figure":
		figure := strings.TrimSpace(value)
		if n, err := strconv.Atoi(figure); err == nil && n >= 1 && n <= len(mod.DollFigures) {
			figure = mod.DollFigures[n-1]
		}
		if !slices.Contains(mod.DollFigures, figure) {
			return fmt.Errorf(x.word("editor.dolls.err.figure"), value)
		}
		return s.moveDoll(d, i, figure, r.Face)
	case "face":
		face, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || face < mod.MinDollFace || face > mod.MaxDollFace {
			return fmt.Errorf(x.word("editor.dolls.err.face"), mod.MinDollFace, mod.MaxDollFace)
		}
		return s.moveDoll(d, i, r.Figure, int32(face))
	default:
		return gone
	}
	return nil
}

// moveDoll gives doll i the figure and face, refused when another doll holds
// them.
func (s *mapInspectionEdits) moveDoll(d *mod.DollData, i int, figure string, face int32) error {
	for j, o := range d.Dolls {
		if j != i && o.Figure == figure && o.Face == face {
			return fmt.Errorf(s.inspector.word("editor.dolls.err.twice"), figure, face)
		}
	}
	d.Dolls[i].Figure, d.Dolls[i].Face = figure, face
	return nil
}
