package mod

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/namefold"
)

// FirstModSpeaker and LastModSpeaker bound the record numbers a mod's speaker
// record takes. A message tag names a record by this number, the game's own
// records stand below the band and a row's server id never reaches it. The
// band ends at the largest five-digit number: the second game's message tag
// reads five bytes after `npc=`, so a longer number would name another record.
const (
	FirstModSpeaker = 20000
	LastModSpeaker  = 99999
)

// Speaker is one speaker record a mod holds: a number a message tag names, a
// name, a picture file of the mod and, by choice, one placement of one map. A
// record bound to a placement shows that unit and needs no picture.
type Speaker struct {
	RowHead

	ID   int32
	Name string
	// Picture is the record's PNG, relative to the mod; PictureBytes its
	// content when the mod loaded.
	Picture      string
	PictureBytes []byte
	// Map and Unit bind the record to one unit of one map, when Bound: the
	// map's path in the mod and the unit's script number on that map.
	Map   string
	Unit  int32
	Bound bool
	// BoundMod is the mod whose map the record is bound to: the one that set
	// Map and Unit, not a later mod that only renames the record.
	BoundMod string
	// Figure is the tavern talk-cell sheet the record is drawn in, as the
	// file writes it (TavernFigure); empty names none.
	Figure string
}

// SpeakerData is the speaker records the mods declare, in load order.
type SpeakerData struct {
	Speakers []Speaker
	Order    Precedence
}

// Empty reports whether no mod declares a speaker record.
func (d SpeakerData) Empty() bool { return len(d.Speakers) == 0 }

// speakerKind is the speakers kind: [[speaker]] rows named by id.
var speakerKind = rowKind[int32, Speaker]{
	table: "speaker",
	id:    func(s Speaker) int32 { return s.ID },
	head:  func(s *Speaker) *RowHead { return &s.RowHead },
	rows:  func(d *Data) *[]Speaker { return &d.Speakers.Speakers },
	fields: []kindField[Speaker]{
		speakerNumber("id", FirstModSpeaker, LastModSpeaker, func(s *Speaker) *int32 { return &s.ID }, "spk.idrange",
			"id is %d; a mod's speaker record takes a number from %d to %d, below that the numbers are the game's records"),
		speakerName(),
		fileField("picture", SpeakerPicture, func(s *Speaker) (*string, *[]byte) { return &s.Picture, &s.PictureBytes }),
		speakerPlace("unit", textField("map", func(s *Speaker) *string { return &s.Map })),
		speakerPlace("map", speakerNumber("unit", 1, 65535, func(s *Speaker) *int32 { return &s.Unit }, "spk.unit",
			"unit is %d; it must be a unit's script number, from %d to %d")),
		speakerFigure(),
		flagField(OffField, func(s *Speaker) *bool { return &s.Off }),
	},
	record: func(s *Speaker) error {
		if s.Name == "" {
			return s.Errorf("name", "speaker record %d has no name", s.ID)
		}
		if len(s.PictureBytes) == 0 && !s.Bound {
			return Refuse("editor.mod.why.speaker", s.Errorf("picture", "speaker record %d has no picture and is bound to no unit", s.ID), strconv.Itoa(int(s.ID)))
		}
		return nil
	},
}

// speakerName is the name key, written empty too: the writer's read back then
// refuses a record whose name was cleared.
func speakerName() kindField[Speaker] {
	f := textField("name", func(s *Speaker) *string { return &s.Name })
	f.write = func(s Speaker) (string, error) { return writeString(s.Name) }
	return f
}

// speakerNumber is a number key whose own refusal says what the number is.
func speakerNumber(name string, lo, hi int64, at func(*Speaker) *int32, id, outside string) kindField[Speaker] {
	f := wholeField(name, lo, hi, at)
	read := f.read
	f.read = func(v rowValue, s *Speaker) error {
		if v.val.kind == tomlInt && (v.val.num < lo || v.val.num > hi) {
			return v.bad(id, outside, v.val.num, lo, hi)
		}
		return read(v, s)
	}
	return f
}

// speakerPlace is f, one of the two keys that place the record: it stands
// beside the other, and is laid over an earlier mod's as the whole placement.
func speakerPlace(other string, f kindField[Speaker]) kindField[Speaker] {
	read := f.read
	f.read = func(v rowValue, s *Speaker) error {
		if s.Bound = v.beside(other); !s.Bound {
			return badAt(v.file, v.row.line, "spk.mapunit", "a speaker record names map and unit together or neither of them")
		}
		return read(v, s)
	}
	f.lay = func(s *Speaker, from Speaker) {
		s.Map, s.Unit, s.Bound, s.BoundMod = from.Map, from.Unit, from.Bound, from.Mod
	}
	return f
}

// speakerFigure is the figure key: a sheet ParseTavernFigure reads.
func speakerFigure() kindField[Speaker] {
	f := textField("figure", func(s *Speaker) *string { return &s.Figure })
	read := f.read
	f.read = func(v rowValue, s *Speaker) error {
		if err := read(v, s); err != nil {
			return err
		}
		if _, ok := ParseTavernFigure(s.Figure); !ok {
			return v.bad("spk.figure", "figure %q is not a tavern figure: HeroFighter, HeroMage or Unit<n>, n from 1 to %d", s.Figure, MaxTavernSheet)
		}
		return nil
	}
	return f
}

// ParseSpeakers reads data/speakers.toml of the mod id.
func ParseSpeakers(id, file string, data []byte) (SpeakerData, error) {
	list, err := speakerKind.parse(id, file, data)
	return SpeakerData{Speakers: list}, err
}

// ReadSpeakers is ParseSpeakers with the picture each record names read from
// pending, for a file not written yet, or from the mod at dir.
func ReadSpeakers(id, dir, rel string, src []byte, pending func(rel string) ([]byte, bool)) (SpeakerData, error) {
	list, err := speakerKind.load(id, dir, rel, src, pending)
	return SpeakerData{Speakers: list}, err
}

// NewSpeaker is a record of the number id that sets a name and a picture, and
// one placement of one map when bound. An empty picture sets none: a record
// bound to a unit shows the unit.
func NewSpeaker(id int32, name, picture string) Speaker {
	s := Speaker{ID: id, Name: name, Picture: picture}
	s.SetField("name")
	if picture != "" {
		s.SetField("picture")
	}
	return s
}

// Bind places the record on unit of the map.
func (s *Speaker) Bind(mapPath string, unit int32) {
	s.Map, s.Unit, s.Bound = mapPath, unit, true
	s.SetField("map")
	s.SetField("unit")
}

// MaxTavernSheet is the highest n of a Unit<n> tavern sheet a figure may
// name: the inn sheets' census tops out at Unit64 (TOWN-470).
const MaxTavernSheet = 64

// TavernFigure is the sheet a tavern talk cell draws a speaker record in, the
// object bits the cell's loader reads (TAVERN-TALKPIC-016): HeroMage or
// HeroFighter when Hero, else Unit<Sheet>. The loader reads no sex and paints
// no worn layer: each sheet is a shipped animation drawn whole.
type TavernFigure struct {
	Hero, Mage bool
	Sheet      int
}

// ParseTavernFigure reads a figure as the speakers file writes it:
// HeroFighter, HeroMage or Unit<n> with n from 1 to MaxTavernSheet.
func ParseTavernFigure(s string) (TavernFigure, bool) {
	switch s {
	case "HeroFighter":
		return TavernFigure{Hero: true}, true
	case "HeroMage":
		return TavernFigure{Hero: true, Mage: true}, true
	}
	digits, ok := strings.CutPrefix(s, "Unit")
	n, err := strconv.Atoi(digits)
	if !ok || err != nil || n < 1 || n > MaxTavernSheet || strconv.Itoa(n) != digits {
		return TavernFigure{}, false
	}
	return TavernFigure{Sheet: n}, true
}

// String is the figure as the speakers file writes it.
func (f TavernFigure) String() string {
	switch {
	case f.Hero && f.Mage:
		return "HeroMage"
	case f.Hero:
		return "HeroFighter"
	}
	return "Unit" + strconv.Itoa(f.Sheet)
}

// MergeSpeakers is the speaker records of the set after the layer step, sorted
// by number; a record the layers leave with no name or picture is refused at
// its line.
func MergeSpeakers(d SpeakerData) ([]Speaker, []Override, error) {
	records, overrides, err := speakerKind.merge(d.Speakers, d.Order)
	slices.SortFunc(records, func(a, b Speaker) int { return int(a.ID - b.ID) })
	return records, overrides, err
}

// MoveSpeakerMaps is the speakers file src with each record's map that a
// move takes From, compared folded, written as its To; the file's other text
// stands. moved is false when no record names a moved map.
func MoveSpeakerMaps(src []byte, moves []FileMove) (out []byte, moved bool, err error) {
	d, err := ParseSpeakers("", SpeakersFile, src)
	if err != nil {
		return nil, false, err
	}
	lines := strings.SplitAfter(string(src), "\n")
	for _, s := range d.Speakers {
		i := slices.IndexFunc(moves, func(m FileMove) bool { return s.Bound && namefold.ModTree(m.From) == namefold.ModTree(s.Map) })
		if i < 0 {
			continue
		}
		line := s.fieldLine("map") - 1
		q, err := writeString(moves[i].To)
		if err != nil {
			return nil, false, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", line+1, err), err, line+1)
		}
		if _, err = rewritePair(lines, line, 0, q); err != nil {
			return nil, false, refuseIn("editor.mod.wrap.line", fmt.Errorf("line %d: %w", line+1, err), err, line+1)
		}
		moved = true
	}
	return []byte(strings.Join(lines, "")), moved, nil
}
