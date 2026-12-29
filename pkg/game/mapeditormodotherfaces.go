package game

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// dollImportKey and speakerImportKey are the Dolls and the Speakers page's
// choice of a doll or a talking face of the other game; the value is the doll
// value (mod.DollValue) or the speaker's number in that game.
const (
	dollImportKey    = "dollimport"
	speakerImportKey = "speakerimport"
)

var otherDollKind = &otherKind{file: mod.DollsFile, page: "doll", lasting: true,
	rows: func(d mod.Data) (out []otherHeld) {
		for _, r := range d.Dolls.Dolls {
			out = append(out, otherHeld{dollName(r), dollName(r), r.Origin, r.Mod, r.Off})
		}
		return out
	},
	list: func(s *mapInspectionEdits) []int {
		f, _ := s.otherGameFaces()
		return f.dolls
	},
	named: func(s *mapInspectionEdits, n int) (string, string, error) {
		f, ok := s.otherGameFaces()
		if !ok {
			return "", "", wordErr("editor.other.none")
		}
		if !slices.Contains(f.dolls, n) {
			return "", "", wordErr("editor.other.gone", strconv.Itoa(n))
		}
		figure, face, _ := mod.DollOfValue(int32(n))
		name := dollName(mod.Doll{Figure: figure, Face: face})
		return name, name, nil
	},
	free: func(s *mapInspectionEdits, d mod.Data, n int) (string, error) {
		figure, _, _ := mod.DollOfValue(int32(n))
		face, ok := s.inspector.dollFreeFace(d.Dolls, figure)
		if !ok {
			return "", wordErr("editor.dolls.err.full", figure)
		}
		return dollName(mod.Doll{Figure: figure, Face: face}), nil
	},
	brings: func(s *mapInspectionEdits, d mod.Data, n int, _ string, held bool) (pageImport, error) {
		if held {
			return pageImport{}, nil
		}
		return s.otherDollImport(d.Dolls, n)
	},
	label: func(name string, _ int) string { return name },
	picture: func(s *mapInspectionEdits, n int) *image.RGBA {
		f, _ := s.otherGameFaces()
		return f.doll(n)
	},
}

var otherSpeakerKind = &otherKind{file: mod.SpeakersFile, page: "speaker", lasting: true,
	rows: func(d mod.Data) (out []otherHeld) {
		for _, r := range d.Speakers.Speakers {
			out = append(out, otherHeld{strconv.Itoa(int(r.ID)), r.Name, r.Origin, r.Mod, r.Off})
		}
		return out
	},
	list: func(s *mapInspectionEdits) []int {
		f, _ := s.otherGameFaces()
		return f.speakers
	},
	named: func(s *mapInspectionEdits, n int) (string, string, error) {
		f, ok := s.otherGameFaces()
		if !ok {
			return "", "", wordErr("editor.other.none")
		}
		name, ok := f.names[n]
		if !ok {
			return "", "", wordErr("editor.other.gone", strconv.Itoa(n))
		}
		return name, name, nil
	},
	free: func(s *mapInspectionEdits, _ mod.Data, _ int) (string, error) {
		id, err := s.freeSpeakerNumber()
		return strconv.Itoa(int(id)), err
	},
	brings: func(s *mapInspectionEdits, _ mod.Data, n int, key string, held bool) (pageImport, error) {
		if held {
			return pageImport{}, nil
		}
		id, err := strconv.ParseInt(key, 10, 32)
		if err != nil {
			return pageImport{}, err
		}
		return s.otherSpeakerImport(n, int32(id))
	},
	label: func(name string, n int) string { return speakerName(mod.Speaker{Name: name, ID: int32(n)}) },
	picture: func(s *mapInspectionEdits, n int) *image.RGBA {
		f, _ := s.otherGameFaces()
		return f.speaker(n)
	},
}

// otherFaces are the other game's dolls, by doll value, and its talking
// faces, by speaker number, each list ascending. The game's own composers
// draw both over that install.
type otherFaces struct {
	faces    speakerResolver
	dolls    []int
	speakers []int
	names    map[int]string
	windows  map[int32]image.Point // of the creatures a message has no window for
}

// otherGameFaces are the faces of the other game's install, looked up once
// beside its other art; empty and false without one.
func (s *mapInspectionEdits) otherGameFaces() (*otherFaces, bool) {
	art, ok := s.otherGameArt()
	if !ok || art.archives == nil {
		return &otherFaces{}, false
	}
	look := s.inspector.spellsLook()
	if look.otherArt.faces == nil {
		look.otherArt.faces = s.inspector.readOtherFaces(art)
	}
	return look.otherArt.faces, true
}

// readOtherFaces lists every doll sheet of the four figure folders and every
// speaker a message of that game names with a face of its own. The player's own
// character is left out, and a speaker that repeats the name and the look of an
// earlier one is that one.
func (x *MapInspector) readOtherFaces(art otherGameArt) *otherFaces {
	f := &otherFaces{names: map[int]string{}, faces: speakerResolver{src: art.archives.artSource(), units: art.units,
		portraits: map[string]*image.RGBA{}, figurePics: map[figureCacheKey]*image.RGBA{},
		cast: newSpeakerCast(editorHero(), &speakerWorld{})}}
	for _, figure := range mod.DollFigures {
		for face := int32(1); face <= mod.MaxFace; face++ {
			if n := int(mod.DollValue(figure, face)); f.doll(n) != nil {
				f.dolls = append(f.dolls, n)
			}
		}
	}
	defs, err := LoadDefinitionsOf(art.archives.Containers, art.archives.Base.Profile)
	if err != nil {
		return f
	}
	other := &MapInspector{archives: art.archives, table: defs.Table, menu: x.menuLanguage()}
	f.faces.npcFaces, f.windows = speakerFaces(defs.Table), filesOf(art.archives.Game()).copiedPortraits
	// A face is there when its bare figure is: the list composes no worn set.
	bare := f.faces
	bare.npcFaces = maps.Clone(f.faces.npcFaces)
	for id, rec := range bare.npcFaces {
		rec.Worn = data.Equipment{}
		bare.npcFaces[id] = rec
	}
	type look struct {
		name string
		face data.NPCFace
	}
	seen, rows := map[look]bool{}, other.humanRowNames()
	for _, id := range slices.Sorted(maps.Keys(f.faces.npcFaces)) {
		rec := f.faces.npcFaces[id]
		if pic, _, ok := bare.SpeakerFace(int(id)); !ok || pic.Bounds().Empty() || rec.Tokens.Has(data.NPCTokenMe) {
			continue
		}
		name := x.otherSpeakerName(other, id, rec, rows[id])
		rec.ByNumber = false
		if key := (look{name, rec}); !seen[key] {
			seen[key] = true
			f.speakers, f.names[int(id)] = append(f.speakers, int(id)), name
		}
	}
	return f
}

// humanRowNames are the names of the Humans rows by server id, of several
// rows of one id the last, whose figure the speaker shows
// (data.HumanSpeakerFaces).
func (x *MapInspector) humanRowNames() map[int32]string {
	out := map[int32]string{}
	if x.table.Humans == nil {
		return out
	}
	for i := 1; i < x.table.Humans.Len(); i++ {
		if id, ok := data.HumanServerID(x.table.Humans.EntryParams(i)); ok {
			out[id] = x.fontUTF8(x.table.Humans.EntryName(i))
		}
	}
	return out
}

// otherSpeakerName is the name speaker id of the other install takes in the
// mod: the role word where the person depends on the player's hero, else the
// name that game's texts give him, a creature's class name, the person's row
// name, and the number where this install's font cannot draw the name.
func (x *MapInspector) otherSpeakerName(other *MapInspector, id int32, rec data.NPCFace, row string) string {
	number := fmt.Sprintf("npc%d", id)
	roles := editRows[editFormat(nil, other)].heroRoles
	name, role := other.speakerRole(roles, int64(id))
	if !role || !rec.Archetype {
		if rec.HasClass {
			row = cmp.Or(other.gameUnitName(int(rec.Class)), row)
		}
		e, _ := other.table.NPCCatalog.Entry(id)
		e.ID, e.Section = id, cmp.Or(row, number)
		name = strings.TrimSpace(other.npcName(e, nil))
	}
	if _, err := encodeSaveLabel(name, x.textSelector()); name == "" || err != nil {
		return number
	}
	return name
}

// doll is the bare figure of doll value n at a doll picture's size, nil for
// one the install does not carry.
func (f *otherFaces) doll(n int) *image.RGBA {
	figure, face, ok := mod.DollOfValue(int32(n))
	if !ok {
		return nil
	}
	return cutPicture(f.faces.speakerFigure(figureID{Dir: data.FigureDir(figure), Face: int(face)}, data.Equipment{}), dollPictureSize())
}

// speaker is what the message window's face pane shows for speaker n, at a
// speaker picture's size.
func (f *otherFaces) speaker(n int) *image.RGBA {
	face, window, ok := f.faces.SpeakerFace(n)
	if !ok {
		return nil
	}
	rec := f.faces.npcFaces[int32(n)]
	if at, own := f.windows[rec.Class]; own && rec.Kind == data.NPCPortrait && window.Empty() {
		window = ui.NoticeFaceWindow(at.X, at.Y)
	}
	return cutPicture(ui.SpeakerPortrait(face, window), speakerPictureSize())
}

// cutPicture is the middle of pic's width, from its top, on a clear picture
// of size; nil for no picture.
func cutPicture(pic *image.RGBA, size image.Point) *image.RGBA {
	if pic == nil || pic.Bounds().Empty() {
		return nil
	}
	out := image.NewRGBA(image.Rectangle{Max: size})
	b := pic.Bounds()
	draw.Draw(out, out.Bounds(), pic, b.Min.Add(image.Pt((b.Dx()-size.X)/2, 0)), draw.Src)
	return out
}

// otherPNG is the PNG of picture n of the other game, refused when the
// install does not carry it.
func otherPNG(pic *image.RGBA, n int) ([]byte, error) {
	if pic == nil {
		return nil, wordErr("editor.other.gone", strconv.Itoa(n))
	}
	var b bytes.Buffer
	err := png.Encode(&b, pic)
	return b.Bytes(), err
}

// otherDollImport is doll value n of the other game as a doll of the same
// figure folder at its first free face.
func (s *mapInspectionEdits) otherDollImport(d mod.DollData, n int) (pageImport, error) {
	f, _ := s.otherGameFaces()
	b, err := otherPNG(f.doll(n), n)
	if err != nil {
		return pageImport{}, err
	}
	figure, _, _ := mod.DollOfValue(int32(n))
	return s.dollRowImport(d, figure, otherOrigin(n), func(file string) (string, []byte, error) {
		rel, err := s.modAssetBytes(dollAssets, file, b)
		return rel, b, err
	})
}

// otherSpeakerImport is speaker n of the other game as an unbound speaker of
// the mod.
func (s *mapInspectionEdits) otherSpeakerImport(n int, id int32) (pageImport, error) {
	f, _ := s.otherGameFaces()
	b, err := otherPNG(f.speaker(n), n)
	if err != nil {
		return pageImport{}, err
	}
	return s.speakerAddImport(id, f.names[n], func(r *mod.Speaker) {
		r.Origin = otherOrigin(n)
		r.SetField("origin")
	}, func(file string) (string, []byte, error) {
		rel, err := s.modAssetBytes(speakerAssets, path.Base(file), b)
		return rel, b, err
	})
}

// otherGameAbsence is why the other game offers nothing: the mod names no
// folder, or the folder it names is refused.
func (s *mapInspectionEdits) otherGameAbsence() error {
	root := ""
	if s.workspace != nil {
		root = strings.TrimSpace(s.workspace.Package.Manifest.SecondGame)
	}
	if root == "" {
		return wordErr("editor.other.none")
	}
	if err := s.checkSecondGame(root); err != nil {
		return wordErr("editor.mod.second-game.refused", s.inspector.inLanguage(err).Error())
	}
	return nil
}

// otherShut is a field that takes from the other game while no install of it
// is named: the reason in place of the field. Nil with an install.
func (at *fieldAt) otherShut() shown {
	if _, ok := at.s.otherGameArt(); ok {
		return nil
	}
	why := at.s.otherGameAbsence()
	if why == nil {
		why = wordErr("editor.other.none")
	}
	return shown{{Key: at.key, Label: at.label(), Meaning: at.help(), ReadOnly: true, Text: true, TextValue: at.x.inLanguage(why).Error()}}
}

// otherImportField is a page's choice of the things of kind k the other game
// has, each with its picture in the tip of its row; shut with the reason
// while no install of the other game is named.
func otherImportField(key string, k *otherKind) fieldRow[mod.Data] {
	return fieldRow[mod.Data]{key: key, word: "import",
		show: func(at *pageAt) shown {
			if shut := at.otherShut(); shut != nil {
				return shut
			}
			f := at.choice(0)
			for _, n := range k.list(at.s) {
				if name, _, err := k.named(at.s, n); err == nil {
					f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(n), fmt.Sprintf(at.x.word("editor.other.object"), k.label(name, n))))
				}
			}
			if len(f[0].Choices) == 0 {
				return shown{at.x.pageLine(ui.NoteInfo, at.key+".none", "", at.x.word(at.word+".none"))}
			}
			s := at.s
			f[0].IconTip = true
			f[0].Pictures = func(choices []ui.InspectionChoice) map[int64]*image.RGBA {
				out := map[int64]*image.RGBA{}
				for _, c := range choices {
					if pic := k.picture(s, int(c.Value)); pic != nil {
						out[c.Value] = pic
					}
				}
				return out
			}
			return f
		},
		file: func(at *pageAt) (pageImport, error) { return importOtherOn(at, k) }}
}

// importedNames are the things of d whose pictures are copied from a game
// install: its spells and the rows the editor wrote for things of the other
// game.
func importedNames(d mod.Data, id string) []string {
	d.Spells.Rows = slices.DeleteFunc(slices.Clone(d.Spells.Rows), func(r mod.SpellRow) bool { return r.Mod != id })
	out := d.Spells.ImportedSpells()
	for _, k := range []*otherKind{otherCreatureKind, otherStructureKind, otherObjectKind, otherDollKind, otherSpeakerKind} {
		for _, r := range k.rows(d) {
			if r.owner == id && strings.HasPrefix(r.origin, otherOriginPrefix) {
				out = append(out, cmp.Or(r.name, r.key))
			}
		}
	}
	return out
}
