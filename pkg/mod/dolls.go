package mod

import (
	"fmt"
	"slices"
	"strconv"
)

// DollsFile is the file a mod declares its paper dolls in.
const DollsFile = "data/dolls.toml"

// The faces a mod's doll may take: above the faces the install's four figure
// folders carry, up to the highest face a character can name.
const (
	MinDollFace = 64
	MaxDollFace = MaxFace
)

// DollPicture is a doll's picture: a PNG of the mod.
var DollPicture = Reference{Kind: "dolls", tables: []string{"doll"}, fields: []string{"picture"}, exts: []string{".png"}}

// DollFigures are the four figure folders a doll is drawn in, as the
// dolls file writes them.
var DollFigures = []string{"mfighter", "mmage", "ffighter", "fmage"}

// dollFigureStep separates a doll value's figure folder from its face.
const dollFigureStep = 1000

// DollValue is the number a trigger's change-doll action names a doll by:
// the figure folder's place in DollFigures, from 1, times 1000, plus the
// face. 0 is no doll: the unit's own doll.
func DollValue(figure string, face int32) int32 {
	return int32(slices.Index(DollFigures, figure)+1)*dollFigureStep + face
}

// DollOfValue is the figure folder and face doll value v names, false for
// 0 or a value outside the four folders and the faces 1 to MaxFace.
func DollOfValue(v int32) (string, int32, bool) {
	figure, face := v/dollFigureStep, v%dollFigureStep
	if v <= 0 || figure < 1 || int(figure) > len(DollFigures) || face < 1 || face > MaxFace {
		return "", 0, false
	}
	return DollFigures[figure-1], face, true
}

// Doll is one record: the bare figure a paper doll starts from, in the figure
// folder Figure at the face number Face. A character takes it by naming that
// face, and every worn layer is drawn over it as over an install's doll.
type Doll struct {
	Mod, File, Dir string
	Line           int
	Figure         string
	Face           int32
	Picture        string
	PictureBytes   []byte
}

// DollData is the dolls the mods declare, each mod's in its file order.
type DollData struct {
	Dolls []Doll
}

// Empty reports whether no mod declares a doll.
func (d DollData) Empty() bool { return len(d.Dolls) == 0 }

// Errorf is a refusal of the record, naming the mod, the file and the line.
func (r Doll) Errorf(format string, args ...any) error {
	return Source{Mod: r.Mod, File: r.File, Line: r.Line}.Errorf(format, args...)
}

// ParseDolls reads data/dolls.toml of the mod id: [[doll]] tables with the
// keys figure, face and picture. A refusal names the file and the line.
func ParseDolls(id, file string, data []byte) (DollData, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return DollData{}, fileError(file, err)
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return DollData{}, bad(p.line, "doll.isoutsideadoll", "%s is outside a [[doll]] table", p.key)
	}
	var out DollData
	for _, t := range tables[1:] {
		if !t.array || t.name != "doll" {
			return DollData{}, bad(t.line, "doll.unknowntablethisfile", "unknown table %q (this file holds [[doll]])", t.name)
		}
		r := Doll{Mod: id, File: file, Line: t.line, Face: -1}
		for _, p := range t.pairs {
			switch p.key {
			case "figure", "picture":
				if p.val.kind != tomlString || p.val.str == "" {
					return DollData{}, bad(p.line, "dlg.mustbeanon", "%s must be a non-empty string", p.key)
				}
				if p.key == "figure" {
					if !slices.Contains(DollFigures, p.val.str) {
						return DollData{}, bad(p.line, "doll.figureisnota", "figure %q is not a figure folder (%v)", p.val.str, DollFigures)
					}
					r.Figure = p.val.str
				} else {
					if _, err := DollPicture.Check(file, p.line, "picture", p.val.str); err != nil {
						return DollData{}, err
					}
					r.Picture = p.val.str
				}
			case "face":
				if p.val.kind != tomlInt {
					return DollData{}, bad(p.line, "chr.facemustbean", "face must be an integer, not %s", p.val.kind)
				}
				if p.val.num < MinDollFace || p.val.num > MaxDollFace {
					return DollData{}, bad(p.line, "doll.faceisoutside", "face is %d, outside %d..%d", p.val.num, MinDollFace, MaxDollFace)
				}
				r.Face = int32(p.val.num)
			default:
				return DollData{}, bad(p.line, "doll.unknownkeykeysfigure", "unknown key %q (keys: figure, face, picture)", p.key)
			}
		}
		if r.Figure == "" || r.Face < 0 || r.Picture == "" {
			return DollData{}, bad(t.line, "doll.dolltakesfigureface", "[[doll]] takes figure, face and picture")
		}
		if slices.ContainsFunc(out.Dolls, func(o Doll) bool { return o.Figure == r.Figure && o.Face == r.Face }) {
			return DollData{}, bad(t.line, "doll.thedollofface", "the doll of %s face %d stands twice in this file", r.Figure, r.Face)
		}
		out.Dolls = append(out.Dolls, r)
	}
	return out, nil
}

// ReadDolls parses a dolls file of the mod at dir and reads the picture each
// record names, refusing a missing one at its line. A picture pending holds is
// taken from there and not from the mod, for a file not written yet.
func ReadDolls(id, dir, rel string, src []byte, pending func(rel string) ([]byte, bool)) (DollData, error) {
	dolls, err := ParseDolls(id, rel, src)
	if err != nil {
		return DollData{}, err
	}
	for i := range dolls.Dolls {
		r := &dolls.Dolls[i]
		r.Dir = dir
		b, err := readPicture(DollPicture, dir, "picture", r.Picture, pending, pictureFailAt(rel, r.Line))
		if err != nil {
			return DollData{}, err
		}
		r.PictureBytes = b
	}
	return dolls, nil
}

func readDolls(r DataReader, d *Data, rel string, src []byte) error {
	dolls, err := ReadDolls(r.Mod, r.Dir, rel, src, r.Draft)
	if err != nil {
		return err
	}
	d.Dolls.Dolls = append(d.Dolls.Dolls, dolls.Dolls...)
	return nil
}

// draftDolls puts the draft of the dolls file, with the drafted pictures it
// names, over the dolls r.Mod declares; none when absent.
func draftDolls(r DataReader, d *Data, view DraftView, _ func() (textLookup, error)) error {
	src, _ := view.Draft(DollsFile)
	d.Dolls.Dolls = slices.DeleteFunc(d.Dolls.Dolls, func(o Doll) bool { return o.Mod == r.Mod })
	if src == nil {
		return nil
	}
	dolls, err := ReadDolls(r.Mod, r.Dir, DollsFile, src, view.Draft)
	if err != nil {
		return err
	}
	d.Dolls.Dolls = append(d.Dolls.Dolls, dolls.Dolls...)
	return nil
}

// writeDolls is the dolls kind's writer: source made to hold d.Dolls.Dolls,
// each [[doll]] table kept where it stands with its lines but for the keys it
// changes. A record the source does not hold is appended; one d lacks leaves
// with its table.
func writeDolls(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Dolls.Dolls, rowFile[[]Doll]{
		parse: func(b []byte) ([]Doll, error) {
			dolls, err := ParseDolls("", rel, b)
			return dolls.Dolls, err
		},
		rows:     dollSourceRows,
		mismatch: rel + ": the written rows do not read back as the rows given",
	})
}

// dollSourceRows is the dolls as the row writer sees them: a doll is named by
// its figure folder and face.
func dollSourceRows(list []Doll) ([]sourceRow, error) {
	rows := make([]sourceRow, len(list))
	for i, r := range list {
		face := strconv.Itoa(int(r.Face))
		figure, err := writeString(r.Figure)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.doll", fmt.Errorf("doll %s %d: %w", r.Figure, r.Face, err), err, r.Figure, r.Face)
		}
		picture, err := writeString(r.Picture)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.doll", fmt.Errorf("doll %s %d: %w", r.Figure, r.Face, err), err, r.Figure, r.Face)
		}
		pairs := []missionPair{{"figure", figure}, {"face", face}, {"picture", picture}}
		rows[i] = sourceRow{table: "doll", identity: r.Figure + "." + face, pairs: pairs}
	}
	return rows, nil
}
