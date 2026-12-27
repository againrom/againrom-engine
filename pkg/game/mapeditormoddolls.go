package game

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// dollsAddKey is the Dolls page's adder.
const dollsAddKey = "newdoll"

// dollAssets is the folder of the mod's doll pictures.
const dollAssets = "dolls"

// dollName names a record where the page shows it.
func dollName(r mod.Doll) string { return fmt.Sprintf("%s %d", r.Figure, r.Face) }

// dollFile is the name of the picture of the doll of figure and face.
func dollFile(figure string, face int32) string { return fmt.Sprintf("%s-%d.png", figure, face) }

// modDollList lists the draft's dolls and those of required mods.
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
	return x.withRequiredDolls(held.Dolls)
}

func (x *MapInspector) withRequiredDolls(d mod.DollData) []mod.Doll {
	if x.mod == nil || x.mod.loaded == nil {
		return d.Dolls
	}
	rows := x.mod.loaded.Dolls.Dolls
	out := slices.Clip(d.Dolls)
	seen := make(map[int32]bool, len(rows))
	for _, r := range out {
		seen[mod.DollValue(r.Figure, r.Face)] = true
	}
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		value := mod.DollValue(r.Figure, r.Face)
		if r.Mod != x.mod.id && !seen[value] {
			seen[value] = true
			out = append(out, r)
		}
	}
	return out
}

type dollAt = recordAt[mod.Doll]

// dollsRows is the Dolls page: the Add field, then each doll. Its save gate
// refuses a doll whose picture the game cannot read.
var dollsRows = pageRows{files: heldFiles(mod.DollsFile), save: "editor.dolls.err.save", noted: true, records: []pageRecords{
	pageOwn("editor.dolls.", fieldRow[mod.Data]{key: dollsAddKey, word: "add", show: (*pageAt).png, refusal: "editor.dolls.err.nopath", file: addDoll},
		otherImportField(dollImportKey, otherDollKind)),
	&recordKind[mod.Doll]{pageKind: pageKind{name: "doll"}, words: "editor.dolls.",
		list: func(at *fieldAt) *[]mod.Doll { return &at.d.Dolls.Dolls },
		head: func(at *dollAt) string { return dollName(*at.r) },
		rows: []fieldRow[mod.Doll]{
			{key: "figure", show: func(at *dollAt) shown {
				f := at.choice(0)
				for n, name := range mod.DollFigures {
					f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(n+1), name))
					if name == at.r.Figure {
						f[0].Value = int64(n + 1)
					}
				}
				return f
			}, set: func(at *dollAt) error {
				figure := at.value
				if n, err := strconv.Atoi(figure); err == nil && n >= 1 && n <= len(mod.DollFigures) {
					figure = mod.DollFigures[n-1]
				}
				if !slices.Contains(mod.DollFigures, figure) {
					return wordErr("editor.dolls.err.figure", at.value)
				}
				return moveDoll(at, figure, at.r.Face)
			}},
			{key: "face", show: func(at *dollAt) shown {
				f := withBounds(at.number(int64(at.r.Face)), mod.MinDollFace, mod.MaxDollFace)
				f[0].Meaning = fmt.Sprintf(at.help(), mod.MinDollFace, mod.MaxDollFace)
				return f
			}, set: func(at *dollAt) error {
				face, err := at.whole(mod.MinDollFace, mod.MaxDollFace, wordErr("editor.dolls.err.face", mod.MinDollFace, mod.MaxDollFace))
				if err != nil {
					return err
				}
				return moveDoll(at, at.r.Figure, int32(face))
			}},
			{key: "file", word: "editor.dolls.picture.is", show: func(at *dollAt) shown { return at.data(at.r.Picture, fmt.Sprintf(at.label(), at.r.Picture)) }},
			{key: "picture", show: (*dollAt).png, refusal: "editor.dolls.err.nopath", file: func(at *dollAt) (pageImport, error) {
				rel, data, err := at.s.modAssetDraft(dollAssets, at.value, dollFile(at.r.Figure, at.r.Face), noSlot)
				return at.brings([]modDraftFile{{rel, data}}, namefold.ModTree(at.r.Picture) == namefold.ModTree(rel), func(at *dollAt, rels []string) error {
					at.r.Picture = rels[0]
					return nil
				}), err
			}},
			{key: "look", show: func(at *dollAt) shown {
				pic, _ := modPictureRGBA(at.r.PictureBytes, dollPictureRule())
				return at.look(pic)
			}},
			{key: "remove", show: (*dollAt).action, set: func(at *dollAt) error {
				pic := at.r.Picture
				if err := removeRecord(at); err != nil || !dollPictureFree(&at.d.Dolls, pic) {
					return err
				}
				return at.k.drop(pic)
			}},
		}},
},
	check: func(s *mapInspectionEdits, held mod.Data) error {
		for _, r := range held.Dolls.Dolls {
			if _, err := encodeDollSheet(r.PictureBytes); err != nil {
				return wordErr("editor.dolls.err.save", dollName(r), err)
			}
		}
		return nil
	}}

// dollFreeFace finds the first face of figure unused by the mod draft or its required mods.
func (x *MapInspector) dollFreeFace(d mod.DollData, figure string) (int32, bool) {
	rows := x.withRequiredDolls(d)
	for face := int32(mod.MinDollFace); face <= mod.MaxDollFace; face++ {
		if !slices.ContainsFunc(rows, func(o mod.Doll) bool { return o.Figure == figure && o.Face == face }) {
			return face, true
		}
	}
	return 0, false
}

// addDoll is the host file value as the picture of a new doll of the first
// figure at its first free face.
func addDoll(at *pageAt) (pageImport, error) {
	return at.s.dollRowImport(at.d.Dolls, mod.DollFigures[0], "", func(file string) (string, []byte, error) {
		return at.s.modAssetDraft(dollAssets, at.value, file, noSlot)
	})
}

// dollRowImport is the one add of a doll: figure at its first free face in d,
// with the picture picture gives for the file name of that face.
func (s *mapInspectionEdits) dollRowImport(d mod.DollData, figure, origin string, picture func(file string) (string, []byte, error)) (pageImport, error) {
	face, ok := s.inspector.dollFreeFace(d, figure)
	if !ok {
		return pageImport{}, wordErr("editor.dolls.err.full", figure)
	}
	rel, data, err := picture(dollFile(figure, face))
	return pageImport{files: []modDraftFile{{rel, data}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.DollsFile}, func(d *mod.Data) error {
			d.Dolls.Dolls = append(d.Dolls.Dolls, mod.Doll{RowHead: mod.RowHead{Mod: s.inspector.mod.id, File: mod.DollsFile},
				Figure: figure, Face: face, Picture: rels[0], Origin: origin})
			return nil
		})
	}}, err
}

// dollPictureFree reports that the picture of a removed doll out of the draft when
// is a draft asset of the doll folder that no doll names.
func dollPictureFree(d *mod.DollData, pic string) bool {
	return pic != "" && !slices.ContainsFunc(d.Dolls, func(o mod.Doll) bool { return namesFile(pic, o.Picture) }) && mod.HeldDraft(pic) &&
		strings.HasPrefix(namefold.ModTree(pic), mod.AssetsFolder+"/"+dollAssets+"/")
}

// moveDoll gives the doll the figure and face, refused when another doll
// holds them.
func moveDoll(at *dollAt, figure string, face int32) error {
	for j, o := range *at.list {
		if j != at.i && o.Figure == figure && o.Face == face {
			return wordErr("editor.dolls.err.twice", figure, face)
		}
	}
	at.r.Figure, at.r.Face = figure, face
	return nil
}
