package game

import (
	"fmt"
	"image"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// speakersAddKey is the Speakers page's adder.
const speakersAddKey = "newspeaker"

// speakerName names a record where the page shows it.
func speakerName(r mod.Speaker) string { return fmt.Sprintf("%s (%d)", r.Name, r.ID) }

type speakerAt = recordAt[mod.Speaker]

// speakersRows is the Speakers page: the Add field, then each record. Its
// save gate refuses a speaker record the game cannot show, naming the record
// and what to do.
var speakersRows = pageRows{files: heldFiles(mod.SpeakersFile), save: "editor.speakers.err.save", noted: true, records: []pageRecords{
	pageOwn("editor.speakers.", fieldRow[mod.Data]{key: speakersAddKey, word: "add", show: (*pageAt).png, refusal: "editor.speakers.err.nopath", file: addSpeaker},
		otherImportField(speakerImportKey, otherSpeakerKind)),
	&recordKind[mod.Speaker]{pageKind: pageKind{name: "speaker"}, words: "editor.speakers.",
		list:  func(at *fieldAt) *[]mod.Speaker { return &at.d.Speakers.Speakers },
		isOff: func(r *mod.Speaker) bool { return r.Off },
		head:  func(at *speakerAt) string { return speakerName(*at.r) },
		rows: []fieldRow[mod.Speaker]{
			{key: "off", word: "isoff", off: true, when: func(r *mod.Speaker) bool { return r.Off }, show: (*speakerAt).says},
			{key: "name", show: func(at *speakerAt) shown { return at.typed(at.r.Name) }, set: func(at *speakerAt) error {
				if at.value == "" {
					return wordErr("editor.speaker.add.noname")
				}
				if _, err := encodeSaveLabel(at.value, at.x.textSelector()); err != nil {
					return at.x.inLanguage(wordErr("editor.speaker.err.undrawable", at.value))
				}
				at.r.Name = at.value
				at.r.SetField("name")
				return nil
			}},
			{key: "file", word: "editor.speakers.picture.is", show: func(at *speakerAt) shown {
				is := at.x.word("editor.speakers.nopicture")
				switch {
				case at.r.Picture != "":
					is = fmt.Sprintf(at.label(), at.r.Picture)
				case at.r.Bound:
					is = at.x.word("editor.speakers.nopicture.bound")
				}
				return at.data(at.r.Picture, is)
			}},
			{key: "picture", show: (*speakerAt).png, refusal: "editor.speakers.err.nopath", file: importSpeakerPicture},
			{key: "look", show: func(at *speakerAt) shown {
				if len(at.r.PictureBytes) == 0 {
					return nil
				}
				face, _ := modPictureRGBA(at.r.PictureBytes, speakerPictureRule())
				return at.look(face)
			}},
			{key: "bound", when: func(r *mod.Speaker) bool { return r.Bound }, show: func(at *speakerAt) shown {
				return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), at.r.Unit, at.r.Map))
			}},
			{key: "figure", show: showSpeakerFigure, set: func(at *speakerAt) error {
				fig, ok := speakerFigure(at.value)
				if !ok {
					return wordErr("editor.speakers.err.figure", at.value)
				}
				if at.r.Figure = fig; fig == "" {
					at.r.Fields = slices.DeleteFunc(slices.Clone(at.r.Fields), func(f mod.PatchField) bool { return f.Name == "figure" })
				} else {
					at.r.SetField("figure")
				}
				return nil
			}},
			{key: "remove", off: true, show: (*speakerAt).action, set: removeSpeaker},
		}},
},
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
				if err := speakerPictureRule().takes(r.PictureBytes); err != nil && len(r.PictureBytes) != 0 {
					problem = x.inLanguage(err).Error()
				} else if _, err := encodeSaveLabel(r.Name, x.textSelector()); err != nil {
					problem = fmt.Sprintf(x.word("editor.speaker.err.undrawable"), r.Name)
				}
			}
			if problem != "" {
				return wordErr("editor.speakers.err.save", speakerName(r), problem)
			}
		}
		return nil
	}}

// showSpeakerFigure is the choice of the record's tavern figure.
func showSpeakerFigure(at *speakerAt) shown {
	return at.figures(at.r.Figure, "editor.speakers.figure.none")
}

// figures is the choice of a tavern figure, now the one held: the word none,
// then each sheet the first game's tavern draws, valued from 1 in that order.
func (at *fieldAt) figures(now, none string) shown {
	out := at.choice(0, at.x.wordChoice(0, none))
	f := &out[0]
	f.Strip, f.Icons = true, map[int64]*image.RGBA{}
	for i, sheet := range tavernSheets(ROM1TownDescription()) {
		f.Choices = append(f.Choices, at.x.textChoice(int64(i+1), sheet.String()))
		f.Icons[int64(i+1)] = at.x.tavernPicture(sheet)
		if sheet.String() == now {
			f.Value = int64(i + 1)
		}
	}
	if now != "" && f.Value == 0 {
		f.Value = int64(len(f.Choices))
		f.Choices = append(f.Choices, at.x.textChoice(f.Value, now))
	}
	return out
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

// The new record and its picture share one draft step.
func (s *mapInspectionEdits) speakerAddImport(id int32, name string, bind func(*mod.Speaker), picture func(file string) (string, []byte, error)) (pageImport, error) {
	x := s.inspector
	rel, data, err := picture(path.Base(speakerPictureFile(id)))
	if err != nil {
		return pageImport{}, err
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
	}}, nil
}

// addSpeaker is the Speakers page's add: a record named New speaker, unbound,
// with the host file value as its picture: a record with no picture is no
// draft the run can read.
func addSpeaker(at *pageAt) (pageImport, error) {
	id, err := at.s.freeSpeakerNumber()
	if err != nil {
		return pageImport{}, err
	}
	return at.s.speakerAddImport(id, at.x.word("editor.speaker.add.name"), nil, func(file string) (string, []byte, error) {
		return at.s.modAssetDraft(speakerAssets, at.value, file, noSlot)
	})
}

// removeSpeaker takes the record out. A record a message names is not
// removed: the refusal names where it is used.
func removeSpeaker(at *speakerAt) error {
	users, unread := at.s.references(at.k.w).forChange().speakers()
	if len(unread) != 0 {
		return unread[0]
	}
	if uses := users[int(at.r.ID)]; len(uses) > 0 {
		return wordErr("editor.speakers.err.used", speakerName(*at.r), strings.Join(uses, ", "))
	}
	at.k.cleanAfter("")
	return removeRecord(at)
}

// importSpeakerPicture is the host file value as the record's new picture.
func importSpeakerPicture(at *speakerAt) (pageImport, error) {
	rel, data, err := at.s.modAssetDraft(speakerAssets, at.value, path.Base(speakerPictureFile(at.r.ID)), noSlot)
	return at.brings([]modDraftFile{{rel, data}}, namefold.ModTree(at.r.Picture) == namefold.ModTree(rel), func(at *speakerAt, rels []string) error {
		at.k.cleanAfter(speakerAssets)
		at.r.Picture = rels[0]
		at.r.SetField("picture")
		return nil
	}), err
}
