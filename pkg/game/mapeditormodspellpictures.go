package game

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/installpath"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
)

// spellPictureKeys are the fields of a spell row that name a picture, in
// the page's order.
var spellPictureKeys = []string{"icon", "cast", "burst"}

// setSpellPicture sets the picture field of r to p. A cast picture or burst
// set anew draws by its own sheet's frames, so the registry row the row
// stated for the picture before goes; the row's imported mark goes with its
// last picture.
func setSpellPicture(r *mod.SpellRow, field string, p mod.SpellPicture) {
	if p.Set {
		p.Line = map[string]int{"icon": r.Icon.Line, "cast": r.Cast.Line, "burst": r.Burst.Line}[field]
	}
	switch field {
	case "icon":
		r.Icon = p
	case "cast":
		r.Cast, r.CastRow = p, nil
	case "burst":
		r.Burst, r.BurstRow = p, nil
	}
	if len(r.Pictures()) == 0 {
		r.Imported = mod.SpellBool{}
	}
}

// spellSheetText is sheet row s as its file keys, "" for none.
func spellSheetText(s *mod.SpellSheet) string {
	if s == nil {
		return ""
	}
	var parts []string
	for i, v := range s.Ints() {
		if v.Set {
			parts = append(parts, fmt.Sprintf("%s = %d", mod.SpellSheetKeys()[i], v.Val))
		}
	}
	return strings.Join(parts, ", ")
}

// spellSheetOf is the sheet row text (spellSheetText) states, nil for "".
func spellSheetOf(field, text string) (*mod.SpellSheet, error) {
	if text == "" {
		return nil, nil
	}
	vals, given := make([]int32, 6), make([]bool, 6)
	for _, part := range strings.Split(text, ",") {
		k, v, ok := strings.Cut(part, "=")
		i := slices.Index(mod.SpellSheetKeys(), strings.TrimSpace(k))
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32)
		if !ok || i < 0 || err != nil {
			return nil, wordErr("editor.err.spell.number", field, text)
		}
		vals[i], given[i] = int32(n), true
	}
	s := mod.NewSpellSheet(vals...)
	for i, v := range s.Ints() {
		if !given[i] {
			*v = mod.SpellInt{}
		} else if !v.Set {
			return nil, wordErr("editor.err.spell.number", field, text)
		}
	}
	return s, nil
}

// importSpellPicture copies the host file source into the open mod under
// assets/spells, held to the check the game reads the picture by, and makes
// it field of catalog spell name's row in the same draft step, through the
// one file import.
func (s *mapInspectionEdits) importSpellPicture(base *mapload.Table, name, field, source string, replace bool) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	im, err := s.spellPictureImport(base, name, field, source)
	if err != nil {
		return nil, err
	}
	_, d, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		return s.importSpellPicture(base, name, field, source, true)
	})
	return d, err
}

// spellPictureImport is the host file source on its way into the mod as
// the picture field of catalog spell name's row.
func (s *mapInspectionEdits) spellPictureImport(base *mapload.Table, name, field, source string) (pageImport, error) {
	rel, b, err := s.modAssetDraft(mod.SpellIcon.Kind, source, modAssetName(source))
	if err != nil {
		return pageImport{}, err
	}
	if want := mod.SpellIcon.Names(rel); want != (field == "icon") {
		return pageImport{}, s.inspector.notSpellPicture(field, rel)
	}
	return pageImport{files: []modDraftFile{{rel, b}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return spellsDraft(base, func(d *mod.SpellData) error {
			setSpellPicture(spellRow(d, name), field, mod.SpellPicture{Set: true, Path: rels[0]})
			return nil
		})(kindFiles{s: s, w: w})
	}}, nil
}

// notSpellPicture refuses a file of the wrong sort for field: a PNG for the
// book icon, a sheet for the cast picture and the burst.
func (x *MapInspector) notSpellPicture(field, rel string) error {
	return x.inLanguage(spellPictureRefusal(field, rel))
}

// spellPictureRefusal is the refusal of rel for the picture field: the
// file sorts the field takes.
func spellPictureRefusal(field, rel string) error {
	takes := data.ProjectileSheetExt(true) + ", " + data.ProjectileSheetExt(false)
	if field == "icon" {
		takes = ".png"
	}
	return wordErr("editor.spells.err.kind", path.Base(rel), wordRef("editor.spells."+field), takes)
}

// otherGameInstall is the root of the first install the starter lists whose
// spells are not the game's of the editor's install, looked for once.
func (s *mapInspectionEdits) otherGameInstall() (string, bool) {
	x := s.inspector
	look := x.spellsLook()
	if !look.otherTried {
		look.otherTried = true
		game := mapload.SpellGameOf(x.contextBase().table)
		if x.testPlay != nil && x.testPlay.Installs != nil {
			for _, root := range x.testPlay.Installs() {
				info := InspectInstall(root)
				if root == "" || !info.Valid() {
					continue
				}
				if data.SpellPresentationNamed(info.Base.Profile.GameOf().Edition().Spells).Game != game {
					look.other = root
					break
				}
			}
		}
	}
	return look.other, look.other != ""
}

// copyOtherGameSpell copies catalog spell name's book icon, flying object
// and burst from the install of the other game into the open mod's
// assets/spells, each sheet with its registry row, and writes them into the
// spell's row in the same draft step, marked imported. The mod keeps no
// reference to the install. A picture the other game lacks is left out; a
// spell with no book cell there lacks only its icon.
func (s *mapInspectionEdits) copyOtherGameSpell(base *mapload.Table, name string, replace bool) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	im, err := s.otherGameImport(base, name)
	if err != nil {
		return nil, err
	}
	_, d, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		return s.copyOtherGameSpell(base, name, true)
	})
	return d, err
}

// otherGameImport is catalog spell name's pictures of the other game's
// install on their way into the mod, with the spell row's edit.
func (s *mapInspectionEdits) otherGameImport(base *mapload.Table, name string) (pageImport, error) {
	x := s.inspector
	root, ok := s.otherGameInstall()
	if !ok {
		return pageImport{}, errors.New(x.word("editor.spells.othergame.absent"))
	}
	host, err := installpath.New(root).Path(GraphicsArchive)
	if err != nil {
		return pageImport{}, err
	}
	src, err := OpenContainers(host)
	if err != nil {
		return pageImport{}, err
	}
	other := data.SpellPresentationNamed(InspectInstall(root).Base.Profile.GameOf().Edition().Spells)
	spaced := strings.ReplaceAll(rules.SpellKey(name), "_", " ")
	n, ok := rules.SpellNumber(other.Game, name)
	if !ok {
		return pageImport{}, fmt.Errorf(x.word("editor.spells.othergame.lacking"), spaced)
	}
	stem := namefold.ModTree(rules.SpellKey(name))
	var files []modDraftFile
	var fields []string
	var sheets []*mod.SpellSheet
	add := func(field, file string, b []byte, sheet *mod.SpellSheet) error {
		rel, err := s.modAssetBytes(mod.SpellIcon.Kind, file, b)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		files, fields, sheets = append(files, modDraftFile{rel, b}), append(fields, field), append(sheets, sheet)
		return nil
	}
	if icon := cutBookIcon(loadSpellAtlas(src), other.BookRows, nil, uint16(n)); icon != nil {
		var buf bytes.Buffer
		if err := png.Encode(&buf, icon); err != nil {
			return pageImport{}, err
		}
		if err := add("icon", stem+".png", buf.Bytes(), nil); err != nil {
			return pageImport{}, err
		}
	}
	records, _ := loadProjectileRecords(src)
	for _, c := range []struct {
		field   string
		picture int
	}{{"cast", data.CastPicture(n)}, {"burst", data.BurstPicture(n)}} {
		rec, ok := records.ByID(int32(c.picture))
		if !ok || rec.SpritePath() == "" {
			continue
		}
		b, err := src.ReadFile(graphicsPrefix + rec.SpritePath())
		if err != nil {
			continue
		}
		sheet := mod.NewSpellSheet(rec.Phases, rec.RotationPhases, rec.Width, rec.Height, rec.Palette, rec.Flip)
		if err := add(c.field, stem+"-"+c.field+path.Ext(rec.SpritePath()), b, sheet); err != nil {
			return pageImport{}, err
		}
	}
	if len(files) == 0 {
		return pageImport{}, fmt.Errorf(x.word("editor.spells.othergame.nothing"), spaced)
	}
	return pageImport{files: files, edit: func(w *editorWorkspaceState, rels []string) error {
		return spellsDraft(base, func(d *mod.SpellData) error {
			r := spellRow(d, name)
			for i, field := range fields {
				setSpellPicture(r, field, mod.SpellPicture{Set: true, Path: rels[i]})
				switch field {
				case "cast":
					r.CastRow = sheets[i]
				case "burst":
					r.BurstRow = sheets[i]
				}
			}
			r.Imported = mod.SpellBool{Set: true, Val: true, Line: r.Imported.Line}
			return nil
		})(kindFiles{s: s, w: w})
	}}, nil
}
