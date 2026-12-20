package game

import (
	"fmt"
	"image"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// speakersAddKey is the Speakers page's adder.
const speakersAddKey = "newspeaker"

// speakerName names a record where the page shows it.
func speakerName(r mod.Speaker) string { return fmt.Sprintf("%s (%d)", r.Name, r.ID) }

// speakersRows is the Speakers page as rows: written whole, and its save
// gate, which refuses a speaker record the game cannot show, naming the
// record and what to do.
var speakersRows = pageRows{kinds: []pageKind{placedKind("speaker", func(d mod.Data) int { return len(d.Speakers.Speakers) })},
	draft: (*mapInspectionEdits).speakersDraft, files: heldFiles(mod.SpeakersFile), save: "editor.speakers.err.save",
	check: func(s *mapInspectionEdits, held mod.Data) error {
		x := s.inspector
		for _, r := range held.Speakers.Speakers {
			if r.Off {
				continue
			}
			var problem string
			switch {
			case r.Name == "":
				problem = x.word("editor.speakers.err.noname")
			case len(r.PictureBytes) == 0 && !r.Bound:
				problem = x.word("editor.speakers.err.nopicture")
			default:
				if _, err := decodeSpeakerPicture(r.PictureBytes); err != nil && len(r.PictureBytes) != 0 {
					problem = x.inLanguage(err).Error()
				} else if _, err := encodeSaveLabel(r.Name, x.speakerSelector()); err != nil {
					problem = fmt.Sprintf(x.word("editor.speaker.err.undrawable"), r.Name)
				}
			}
			if problem != "" {
				return wordErr("editor.speakers.err.save", speakerName(r), problem)
			}
		}
		return nil
	}}

// speakersFields is W's Speakers page: the Add button, then each record's
// name, picture and removal.
func (s *mapInspectionEdits) speakersFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	held, err := s.heldRows(project, nil, mod.SpeakersFile)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	add := workspaceText(speakersAddKey, x.word("editor.speakers.add"), "")
	add.Pick = []string{"png"}
	add.Meaning = x.word("editor.speakers.add.help")
	out := []ui.InspectionField{add}
	for i, r := range held.Speakers.Speakers {
		key := "speaker." + strconv.Itoa(i) + "."
		start := len(out)
		if r.Off {
			out = append(out, x.pageLine(ui.NoteInfo, key+"off", "", x.word("editor.speakers.isoff")))
		} else {
			name := workspaceText(key+"name", x.word("editor.speakers.name"), r.Name)
			name.Meaning = x.word("editor.speakers.name.help")
			pic := x.word("editor.speakers.nopicture")
			if r.Bound {
				pic = x.word("editor.speakers.nopicture.bound")
			}
			if r.Picture != "" {
				pic = fmt.Sprintf(x.word("editor.speakers.picture.is"), r.Picture)
			}
			file := workspaceText(key+"picture", x.word("editor.speakers.picture"), "")
			file.Pick = []string{"png"}
			file.Meaning = x.word("editor.speakers.picture.help")
			out = append(out, name, x.dataLine(key+"file", r.Picture, pic), file)
			if face, err := decodeSpeakerPicture(r.PictureBytes); err == nil && len(r.PictureBytes) != 0 {
				out = append(out, ui.InspectionField{Key: key + "look", ReadOnly: true, Picture: face})
			}
			if r.Bound {
				out = append(out, x.pageLine(ui.NoteInfo, key+"bound", "", fmt.Sprintf(x.word("editor.speakers.bound"), r.Unit, r.Map)))
			}
			out = append(out, s.speakerFigureField(key, r))
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: x.word("editor.speakers.remove"), Meaning: x.word("editor.speakers.remove.help"), Action: true, Column: 1})
		for k := start; k < len(out); k++ {
			out[k].Group = speakerName(r)
		}
	}
	return out
}

// speakerFigureField is the choice of record r's tavern figure: None, then
// each sheet the first game's tavern draws, valued from 1 in that order.
func (s *mapInspectionEdits) speakerFigureField(key string, r mod.Speaker) ui.InspectionField {
	x := s.inspector
	f := ui.InspectionField{Key: key + "figure", Label: x.word("editor.speakers.figure"), Meaning: x.word("editor.speakers.figure.help"),
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.speakers.figure.none")}, Strip: true, Icons: map[int64]*image.RGBA{}}
	for i, sheet := range tavernSheets(ROM1TownDescription()) {
		f.Choices = append(f.Choices, x.textChoice(int64(i+1), sheet.String()))
		f.Icons[int64(i+1)] = x.tavernPicture(sheet)
		if sheet.String() == r.Figure {
			f.Value = int64(i + 1)
		}
	}
	if r.Figure != "" && f.Value == 0 {
		f.Value = int64(len(f.Choices))
		f.Choices = append(f.Choices, x.textChoice(f.Value, r.Figure))
	}
	return f
}

// speakerFigure is the figure a Speakers page value names: a choice's
// number, or a figure as the file writes it; "" for None.
func speakerFigure(value string) (string, bool) {
	sheets := tavernSheets(ROM1TownDescription())
	if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
		if n == 0 {
			return "", true
		}
		if n < 0 || n > len(sheets) {
			return "", false
		}
		return sheets[n-1].String(), true
	}
	fig, ok := mod.ParseTavernFigure(strings.TrimSpace(value))
	return fig.String(), ok && slices.Contains(sheets, fig)
}

// editSpeakers is one draft step of the speakers file in the project w.
func (s *mapInspectionEdits) editSpeakers(w *editorWorkspaceState, edit func(*mod.SpeakerData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, []string{mod.SpeakersFile}, func(d *mod.Data) error { return edit(&d.Speakers) })
}

// setSpeakersField makes one edit of the Speakers page a draft step.
func (s *mapInspectionEdits) setSpeakersField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.speakersEdit)
}

func (s *mapInspectionEdits) speakersEdit(key, value string) (*ui.InspectionDocument, error) {
	if key == speakersAddKey {
		return s.addSpeakerFrom(value)
	}
	if kind, i, field, ok := modRowKey(key); ok && kind == "speaker" && field == "picture" {
		return s.changeSpeakerPicture(i, value, wordErr("editor.speakers.err.gone", key))
	}
	return s.editKind(func(k kindFiles) error { return s.speakersDraft(k, key, value) })
}

// speakersDraft is the Speakers page's edit of key to value in the draft
// step k. An add or a picture imports its file in the same step.
func (s *mapInspectionEdits) speakersDraft(k kindFiles, key, value string) error {
	gone := wordErr("editor.speakers.err.gone", key)
	if key == speakersAddKey {
		im, err := s.speakerPageImport(value)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	kind, i, field, ok := modRowKey(key)
	if !ok || kind != "speaker" {
		return gone
	}
	if field == "picture" {
		im, err := s.speakerPictureImport(i, value, gone)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	return s.editSpeakers(k.w, func(d *mod.SpeakerData) error {
		if i >= len(d.Speakers) {
			return gone
		}
		return s.editSpeaker(k, d, i, field, value, gone)
	})
}

// addSpeakerFrom adds a record of a free number, named New speaker, whose
// picture is the host file value, imported as the mod's asset in the same
// draft step: a record with no picture is no draft the run can read.
func (s *mapInspectionEdits) addSpeakerFrom(value string) (*ui.InspectionDocument, error) {
	return s.addSpeakerReplacing(value, false)
}

func (s *mapInspectionEdits) addSpeakerReplacing(value string, replace bool) (*ui.InspectionDocument, error) {
	im, err := s.speakerPageImport(value)
	if err != nil {
		return nil, err
	}
	_, doc, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		return s.addSpeakerReplacing(value, true)
	})
	return doc, err
}

// speakerAddImport is the one add of a speaker record of a free number: the
// face picture draws for the file name the record takes, and the record named
// name, bound by bind (nil: unbound), in the speakers file in the same draft
// step. The file the step writes is read back as the run reads it.
func (s *mapInspectionEdits) speakerAddImport(name string, bind func(*mod.Speaker), picture func(file string) (string, []byte, error)) (pageImport, int32, error) {
	x := s.inspector
	own, err := s.draftSpeakersFile()
	if err != nil {
		return pageImport{}, 0, err
	}
	id, err := x.freeSpeakerNumber(own)
	if err != nil {
		return pageImport{}, 0, err
	}
	rel, data, err := picture(path.Base(speakerPictureFile(id)))
	if err != nil {
		return pageImport{}, 0, err
	}
	return pageImport{files: []modDraftFile{{rel, data}}, edit: func(w *editorWorkspaceState, rels []string) error {
		err := s.editSpeakers(w, func(d *mod.SpeakerData) error {
			rec := mod.NewSpeaker(id, name, rels[0])
			if bind != nil {
				bind(&rec)
			}
			d.Speakers = append(d.Speakers, rec)
			return nil
		})
		if err != nil {
			return err
		}
		m := x.mod
		if _, err := mod.ReadSpeakers(m.id, m.dir, mod.SpeakersFile, w.Project.Files[mod.SpeakersFile], projectView(nil, w.Project.Files).Draft); err != nil {
			return x.libraryRefusal(err)
		}
		return nil
	}}, id, nil
}

// speakerPageImport is the Speakers page's add: a record named New speaker,
// unbound, with the host file value as its picture.
func (s *mapInspectionEdits) speakerPageImport(value string) (pageImport, error) {
	x := s.inspector
	if value == "" {
		return pageImport{}, wordErr("editor.speakers.err.nopath")
	}
	im, _, err := s.speakerAddImport(x.word("editor.speaker.add.name"), nil, func(file string) (string, []byte, error) {
		return s.modAssetDraft(speakerAssets, value, file, noSlot)
	})
	return im, err
}

// editSpeaker makes the rename or removal of record i. A record a message
// names is not removed: the refusal names where it is used.
func (s *mapInspectionEdits) editSpeaker(k kindFiles, d *mod.SpeakerData, i int, field, value string, gone error) error {
	x := s.inspector
	r := &d.Speakers[i]
	switch field {
	case "remove":
		if uses := s.speakerUses(k.w, r.ID); len(uses) > 0 {
			return wordErr("editor.speakers.err.used", speakerName(*r), strings.Join(uses, ", "))
		}
		pic := r.Picture
		d.Speakers = slices.Delete(d.Speakers, i, i+1)
		if pic != "" && !slices.ContainsFunc(d.Speakers, func(o mod.Speaker) bool { return o.Picture == pic }) && mod.HeldDraft(pic) {
			return k.drop(pic)
		}
	case "name":
		if r.Off {
			return gone
		}
		if value == "" {
			return wordErr("editor.speaker.add.noname")
		}
		if _, err := encodeSaveLabel(value, x.speakerSelector()); err != nil {
			return x.inLanguage(wordErr("editor.speaker.err.undrawable", value))
		}
		r.Name = value
		r.SetField("name")
	case "figure":
		if r.Off {
			return gone
		}
		fig, ok := speakerFigure(value)
		if !ok {
			return wordErr("editor.speakers.err.figure", value)
		}
		if r.Figure = fig; fig == "" {
			r.Fields = slices.DeleteFunc(slices.Clone(r.Fields), func(f mod.PatchField) bool { return f.Name == "figure" })
		} else {
			r.SetField("figure")
		}
	default:
		return gone
	}
	return nil
}

// changeSpeakerPicture imports the host file value as record i's picture, the
// import of the mod's assets, in one draft step with the record's new
// picture path.
func (s *mapInspectionEdits) changeSpeakerPicture(i int, value string, gone error) (*ui.InspectionDocument, error) {
	return s.changeSpeakerPictureReplacing(i, value, gone, false)
}

func (s *mapInspectionEdits) changeSpeakerPictureReplacing(i int, value string, gone error, replace bool) (*ui.InspectionDocument, error) {
	im, err := s.speakerPictureImport(i, value, gone)
	if err != nil {
		return nil, err
	}
	_, doc, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		return s.changeSpeakerPictureReplacing(i, value, gone, true)
	})
	return doc, err
}

// speakerPictureImport is the host file value as record i's new picture.
func (s *mapInspectionEdits) speakerPictureImport(i int, value string, gone error) (pageImport, error) {
	if value == "" {
		return pageImport{}, wordErr("editor.speakers.err.nopath")
	}
	held, err := s.heldRows(s.workspace.Project, nil, mod.SpeakersFile)
	if err != nil {
		return pageImport{}, err
	}
	if i >= len(held.Speakers.Speakers) || held.Speakers.Speakers[i].Off {
		return pageImport{}, gone
	}
	id := held.Speakers.Speakers[i].ID
	rel, data, err := s.modAssetDraft(speakerAssets, value, path.Base(speakerPictureFile(id)), noSlot)
	if err != nil {
		return pageImport{}, err
	}
	own := namefold.ModTree(held.Speakers.Speakers[i].Picture) == namefold.ModTree(rel)
	return pageImport{files: []modDraftFile{{rel, data}}, own: own, edit: func(w *editorWorkspaceState, rels []string) error {
		rel := rels[0]
		return s.editSpeakers(w, func(d *mod.SpeakerData) error {
			r := &d.Speakers[i]
			old := r.Picture
			r.Picture = rel
			r.SetField("picture")
			if old != "" && old != rel && !slices.ContainsFunc(d.Speakers, func(o mod.Speaker) bool { return o.Picture == old }) &&
				strings.HasPrefix(namefold.ModTree(old), mod.AssetsFolder+"/"+speakerAssets+"/") {
				return kindFiles{s: s, w: w}.drop(old)
			}
			return nil
		})
	}}, nil
}

// speakerUses is where the open project names record id in a message or a
// tavern row: the towns file, the project's page and strings files, the
// open map's pages and the mod's page files the project does not hold.
func (s *mapInspectionEdits) speakerUses(w *editorWorkspaceState, id int32) []string {
	var uses []string
	scan := func(place string, b []byte) {
		if namesSpeaker(string(b), int(id)) && !slices.Contains(uses, place) {
			uses = append(uses, place)
		}
	}
	if slices.ContainsFunc(w.Project.Towns, func(o mod.OfferRecord) bool { return !o.Off && o.Row.Speaker == int(id) }) {
		uses = append(uses, mod.TownsFile)
	}
	held := map[string]bool{}
	for name, b := range w.Project.Files {
		held[namefold.ModTree(name)] = true
		if strings.HasSuffix(namefold.ModTree(name), ".txt") || slices.Contains(textFiles(), name) {
			scan(name, b)
		}
	}
	for name, b := range w.Pages {
		scan(name, b)
	}
	own := ""
	if w.Project != nil {
		if p := w.Project.ownMap(); p != "" {
			own = namefold.ModTree(mod.MissionPlace{Map: p}.Dialogs()) + "/"
		}
	}
	scanDialogue := func(place string, b []byte) {
		if d, err := mod.ParseDialogue(place, b); err == nil && slices.ContainsFunc(d.Nodes, func(n mod.DialogueNode) bool { return n.Speaks && n.Speaker == int(id) }) && !slices.Contains(uses, place) {
			uses = append(uses, place)
		}
	}
	scanFile := func(rel string, b []byte) {
		low := namefold.ModTree(rel)
		switch {
		case mod.IsDialogueFile(low):
			if stem, ok := strings.CutPrefix(low, own); ok && own != "" {
				if _, mine := w.Dialogues[strings.TrimSuffix(stem, ".toml")]; mine {
					return
				}
			}
			scanDialogue(rel, b)
		case strings.HasSuffix(low, mod.ExtendedMapExt):
			if pages, _, err := alm.TextsOf(b); err == nil {
				for name, text := range pages {
					scan(rel+" ("+name+")", text)
				}
			}
		}
	}
	for name, b := range w.dialogueFiles() {
		scanDialogue(name, b)
	}
	for name, b := range w.Project.Files {
		scanFile(name, b)
	}
	if m := s.inspector.mod; m != nil {
		for _, rel := range m.files {
			if held[namefold.ModTree(rel)] {
				continue
			}
			if _, removed := w.Project.Files[rel]; removed {
				continue
			}
			b, err := modDataFile(m.dir, rel)
			if err != nil {
				uses = append(uses, rel)
				continue
			}
			if strings.HasSuffix(namefold.ModTree(rel), ".txt") {
				scan(rel, b)
			} else {
				scanFile(rel, b)
			}
		}
	}
	slices.Sort(uses)
	return uses
}

// namesSpeaker reports whether a tag of text names speaker id with npc=.
func namesSpeaker(text string, id int) bool {
	for {
		i := strings.IndexByte(text, '<')
		if i < 0 {
			return false
		}
		text = text[i+1:]
		j := strings.IndexByte(text, '>')
		if j < 0 {
			return false
		}
		if v, named := tagSpeaker(text[:j]); named && v == id {
			return true
		}
		text = text[j+1:]
	}
}
