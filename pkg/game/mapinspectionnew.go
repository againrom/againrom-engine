package game

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// A new map is opened through the same route as an installed one: the source
// "new/<W>x<H>" is read by MapInspector.Open, the catalogue lists one row per
// side of the format's list, and the editor window, the command line and the tests
// reach the map the same way.
var newMapPrefix = ui.MapSourceKey(ui.SourceNew, "")

func newMapSource(w, h int) string { return fmt.Sprintf("%s%dx%d", newMapPrefix, w, h) }

// NewMapSource is the source of the new map whose size is written "<W>x<H>".
func NewMapSource(size string) string { return newMapPrefix + size }

// newMapRows are the catalogue rows of format f's new-map sides (DIV-3208).
func newMapRows(f alm.Format) []ui.EditorMap {
	sides := alm.NewMapSides(f)
	rows := make([]ui.EditorMap, len(sides))
	for i, side := range sides {
		rows[i] = ui.EditorMap{Key: newMapSource(side, side), Label: fmt.Sprintf("New map %d x %d", side, side), Lands: newMapLands(f)}
	}
	return rows
}

// newMapLands are the grounds format f's new-map question offers, the
// original dialog's list, with the format's own default ground chosen
// (TERR-246, R2-ASSET-469).
func newMapLands(f alm.Format) []ui.EditorLand {
	fill := alm.DefaultNewMapOf(f).Tile
	var out []ui.EditorLand
	for _, p := range mapedit.NewMapTerrains() {
		out = append(out, ui.EditorLand{Name: p.Name, Tile: p.Word, Default: p.Word == fill})
	}
	return out
}

// newMapSpec reads a "new/<W>x<H>" source, then ui.NewMapAltitude and a
// starting height for a map not at the default height, then
// ui.NewMapMultiplayer for a multiplayer map, into format f's default spec of
// that size and height and the map's mode.
func newMapSpec(source string, f alm.Format) (alm.NewMapSpec, uint32, error) {
	mode := ui.MapModeSingle
	if rest, ok := strings.CutSuffix(source, ui.NewMapMultiplayer); ok {
		source, mode = rest, ui.MapModeMultiplayer
	}
	spec := alm.DefaultNewMapOf(f)
	if at := strings.LastIndex(source, ui.NewMapLand); at >= 0 {
		v, err := strconv.ParseUint(source[at+len(ui.NewMapLand):], 10, 16)
		if err != nil {
			return alm.NewMapSpec{}, 0, wordErr("editor.err.newmapsize", source, newMapPrefix)
		}
		source, spec.Tile = source[:at], uint16(v)
	}
	if at := strings.LastIndex(source, ui.NewMapAltitude); at >= 0 {
		var a int
		var rest string
		if n, _ := fmt.Sscanf(source[at+len(ui.NewMapAltitude):], "%d%s", &a, &rest); n != 1 || a < 0 || a > alm.NewMapMaxAltitude {
			return alm.NewMapSpec{}, 0, wordErr("editor.err.newmapaltitude", source, ui.NewMapAltitude, alm.NewMapMaxAltitude)
		}
		source, spec.Altitude = source[:at], uint8(a)
	}
	var w, h int
	var rest string
	if n, _ := fmt.Sscanf(source, newMapPrefix+"%dx%d%s", &w, &h, &rest); n != 2 {
		return alm.NewMapSpec{}, 0, wordErr("editor.err.newmapsize", source, newMapPrefix)
	}
	spec.Width, spec.Height = w, h
	return spec, mode, spec.Validate()
}

// addFirstPlayers gives a new map without a roster, as the second game's
// original editor writes it, the two players the first game's new map has: the
// party's and an enemy's, so that its units have an owner to stand for.
func addFirstPlayers(m *mapedit.Editor) error {
	if m.Count(mapedit.KindPlayer) > 0 {
		return nil
	}
	for i, name := range []string{"Self", "Enemy"} {
		rec, err := m.NewPlayerRecord()
		if err != nil {
			return err
		}
		if _, err := m.Place(mapedit.KindPlayer, rec); err != nil {
			return err
		}
		if err := m.SetTextField(mapedit.KindPlayer, i, "name", name); err != nil {
			return err
		}
	}
	return nil
}

// newAuthorMap is the map an author starts from (DIV-3597): the original
// editor's new map in the mode asked for, single-player by default, with its
// drop cell at the centre so the party has a start point. The second game
// reads the same word and node (R2-ENGINE-2651, R2-ENGINE-2650). The defaults
// are the map's first bytes, not edits in its history.
func newAuthorMap(spec alm.NewMapSpec, mode uint32) (*mapedit.Editor, error) {
	model, err := mapedit.NewMap(spec)
	if err != nil {
		return nil, err
	}
	if err := model.SetWord70(mode); err != nil {
		return nil, err
	}
	if err := model.SetDropCell(uint32(spec.Width/2), uint32(spec.Height/2)); err != nil {
		return nil, err
	}
	if err := addFirstPlayers(model); err != nil {
		return nil, err
	}
	return mapedit.New(model.Bytes())
}

// openNew builds the new map of source in the install's map grammar and
// inspects it as any opened map.
func (x *MapInspector) openNew(source string) (*ui.InspectionDocument, error) {
	spec, mode, err := newMapSpec(source, alm.FormatNamed(x.installGame().Edition().MapFormat))
	if err != nil {
		return nil, err
	}
	model, err := newAuthorMap(spec, mode)
	if err != nil {
		return nil, err
	}
	if model, err = x.openModel(model.Bytes()); err != nil {
		return nil, err
	}
	// The map stands under a name in the page's language.
	if name, err := model.TextField(alm.MapNameText).Encode(words.For(x.pageLanguage()).Text("editor.newmap.name")); err == nil {
		if err := model.SetEncodedName(name); err != nil {
			return nil, err
		}
		if model, err = x.openModel(model.Bytes()); err != nil {
			return nil, err
		}
	}
	s := &mapInspectionEdits{inspector: x, model: model, source: source, saved: model.Bytes(), modDir: x.modFolder()}
	return s.project(model)
}

// WriteNewMap writes the blank map of source to the new file path, through the
// fenced writer Save As uses, and returns the file written and the findings
// the map reports. The blank map is the starting file of an author, so the
// findings it holds do not refuse the write (DIV-3211).
func (x *MapInspector) WriteNewMap(source, path string) (string, []ui.InspectionFinding, error) {
	d, err := x.openNew(source)
	if err != nil {
		return "", nil, err
	}
	s := d.Edits.(*mapInspectionEdits)
	b, err := s.mapBytes(mapSaveBare)
	if err != nil {
		return "", nil, err
	}
	target, err := s.writeEdited(path, b, nil, false)
	if err != nil {
		return "", nil, err
	}
	return target, s.Report(), nil
}

// newUnitFraction is the position within its cell a new unit's words carry,
// the cell's centre as a new sack's.
const newUnitFraction = 128

// secondaryKey is the secondary key of the first installed definition row that
// has the class key, so a new unit resolves to a definition (DIV-3209). A key
// below the creature floor is a human, which the class key alone selects.
func (x *MapInspector) secondaryKey(class int16) (uint16, error) {
	if x.table == nil {
		return 0, wordErr("editor.err.notables.class", class)
	}
	best, face := data.NotFound, uint16(0)
	for k := 0; k <= math.MaxUint8; k++ {
		r := mapload.Resolve(alm.Unit{ClassID: class, ClassSubID: uint16(k)}, x.table)
		if r.Found() && (best == data.NotFound || r.Index < best) {
			best, face = r.Index, uint16(k)
		}
	}
	if best == data.NotFound {
		return 0, wordErr("editor.err.noclass", class)
	}
	return face, nil
}

// unwrittenEntry is the mission of the mod whose map file the mod folder does
// not hold yet: the entry a new map is saved under. It answers only when
// exactly one entry is unwritten, so a new map never chooses between two
// (DIV-3210).
func (m *editorMod) unwrittenEntry() (mod.Mission, bool) {
	var found []mod.Mission
	for _, e := range m.missions.Missions {
		if _, err := os.Lstat(filepath.Join(m.dir, filepath.FromSlash(e.Map))); errors.Is(err, fs.ErrNotExist) {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		return mod.Mission{}, false
	}
	return found[0], true
}
