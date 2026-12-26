package mod

import (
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
	RowHead

	Figure       string
	Face         int32
	Picture      string
	PictureBytes []byte
	// Origin is a note where the picture came from; no reader resolves it.
	Origin string
}

// DollData is the dolls the mods declare, each mod's in its file order.
type DollData struct {
	Dolls []Doll
}

// Empty reports whether no mod declares a doll.
func (d DollData) Empty() bool { return len(d.Dolls) == 0 }

// dollKind is the dolls kind: [[doll]] rows named by figure and face.
var dollKind = rowKind[string, Doll]{
	table: "doll",
	id:    func(r Doll) string { return r.Figure + " " + strconv.Itoa(int(r.Face)) },
	head:  func(r *Doll) *RowHead { return &r.RowHead },
	rows:  func(d *Data) *[]Doll { return &d.Dolls.Dolls },
	whole: true,
	fields: []kindField[Doll]{
		named(judged(textField("figure", func(r *Doll) *string { return &r.Figure }), func(v rowValue, r *Doll) error {
			if !slices.Contains(DollFigures, r.Figure) {
				return v.bad("doll.figureisnota", "figure %q is not a figure folder (%v)", r.Figure, DollFigures)
			}
			return nil
		})),
		named(boundField("face", MinDollFace, MaxDollFace, func(r *Doll) *int32 { return &r.Face }, "doll.faceisoutside", "face is %d, outside %d..%d")),
		needed(judged(fileField("picture", DollPicture, func(r *Doll) (*string, *[]byte) { return &r.Picture, &r.PictureBytes }), func(v rowValue, r *Doll) error {
			_, err := DollPicture.Check(v.file, v.line, v.key, r.Picture)
			return err
		})),
		textField("origin", func(r *Doll) *string { return &r.Origin }),
	},
}
