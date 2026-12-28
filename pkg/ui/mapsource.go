package ui

import (
	"strconv"
	"strings"
)

// MapSourceKind is what an editor map source addresses.
type MapSourceKind uint8

const (
	// SourceHost is a host file path, the whole source.
	SourceHost MapSourceKind = iota
	// SourceNew is "new/<W>x<H>": a map built from nothing.
	SourceNew
	// SourceScenario is "scenario/<name>": a map in the install's scenario
	// archive, read by the whole source.
	SourceScenario
	// SourceLoose is "loose/<path>": a loose map of the install.
	SourceLoose
)

// mapSourcePrefixes is each addressed kind's prefix. The scenario prefix is
// the scenario archive's address prefix, which pkg/game derives from the
// archive's name and its test holds equal to this one.
var mapSourcePrefixes = [...]struct {
	kind   MapSourceKind
	prefix string
}{{SourceNew, "new/"}, {SourceScenario, "scenario/"}, {SourceLoose, "loose/"}}

// MapSource is an editor map source parsed once: its kind, the source as
// written, the path after the kind's prefix (the whole source for a host
// file), and for a scenario map the mission number its file name gives. Game is
// the game a map of an install or a new map is named with, "" for the one shown.
type MapSource struct {
	Kind      MapSourceKind
	Game      string
	Text      string
	Path      string
	Number    int
	HasNumber bool
}

// ParseMapSource is the one reading of an editor map source.
func ParseMapSource(source string) MapSource {
	if game, rest, ok := strings.Cut(source, gameMark); ok && len(game) > 1 {
		if s := ParseMapSource(rest); s.Game == "" && s.Kind != SourceHost {
			s.Game, s.Text = game, source
			return s
		}
	}
	for _, p := range mapSourcePrefixes {
		if rest, ok := strings.CutPrefix(source, p.prefix); ok {
			s := MapSource{Kind: p.kind, Text: source, Path: rest}
			if p.kind == SourceScenario {
				n, err := strconv.Atoi(strings.TrimSuffix(rest, ".alm"))
				s.Number, s.HasNumber = n, err == nil
			}
			return s
		}
	}
	return MapSource{Kind: SourceHost, Text: source, Path: source}
}

// MapSourceKey is the source of a map of kind at path.
func MapSourceKey(kind MapSourceKind, path string) string {
	for _, p := range mapSourcePrefixes {
		if p.kind == kind {
			return p.prefix + path
		}
	}
	return path
}

// gameMark parts the game from the source of a map of its install.
const gameMark = ":"

// GameMapSource is source with the game it is of, "rom2:scenario/10.alm": the
// installs of the games hold maps of the same names. A host file, a new map and
// a source that names its game stay as they are.
func GameMapSource(game, source string) string {
	if s := ParseMapSource(source); s.Game == "" && (s.Kind == SourceScenario || s.Kind == SourceLoose) {
		return game + gameMark + source
	}
	return source
}

// NewMapOfGame is the source of the new map written size, of game, "" for the
// one shown. A blank size is not asked yet.
func NewMapOfGame(game, size string) string {
	source := MapSourceKey(SourceNew, size)
	if game != "" {
		source = game + gameMark + source
	}
	return source
}

// newModOfGame stands for a mod's folder where a new mod of game is to be made:
// that game, with no mod open.
func newModOfGame(game string) string { return game + gameMark }

// NewModGame is the game path names for a new mod.
func NewModGame(path string) (string, bool) {
	game, ok := strings.CutSuffix(path, gameMark)
	return game, ok && len(game) > 1 && !strings.ContainsAny(game, `/\`)
}

// PlainMapSource is source without the game it names.
func PlainMapSource(source string) string {
	if s := ParseMapSource(source); s.Game != "" {
		return MapSourceKey(s.Kind, s.Path)
	}
	return source
}
