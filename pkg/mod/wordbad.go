package mod

import (
	"errors"
	"fmt"
	"slices"
)

// The mission, town and item files refuse a modder's mistake through the one
// builder, Refuse: the refusal carries a word id and the figures the word
// reads, and atRow puts the file and line around it, so one word stands for
// the same mistake in every file.

// wordFigures are args without the TOML kinds: a kind is an English phrase
// and stays in the log only.
func wordFigures(args []any) []any {
	figures := make([]any, 0, len(args))
	for _, a := range args {
		if _, kind := a.(tomlKind); !kind {
			figures = append(figures, a)
		}
	}
	return figures
}

// whyID is the word id of a mistake named by its short name.
func whyID(name string) string { return "editor.mod.why." + name }

// refuseWords is a refusal with no place yet, for a value read before its row
// is known; the caller puts the place around it with atRow.
func refuseWords(id, format string, args ...any) error {
	return Refuse(whyID(id), fmt.Errorf(format, args...), wordFigures(args)...)
}

// badAt is the refusal of a row at file:line. The log text is the English
// format.
func badAt(file string, line int, id, format string, args ...any) error {
	return atRow(file, line, refuseWords(id, format, args...))
}

// atRow puts file and line (none when 0) around err. A refusal stays a
// refusal, its words saying where it stands; any other error becomes the
// plain file error.
func atRow(file string, line int, err error) error {
	held := &ItemFileError{File: file, Line: line, Msg: err.Error()}
	var r *WordRefusal
	if !errors.As(err, &r) {
		return held
	}
	if line > 0 {
		return Refuse("editor.mod.why.at", held, file, line, r)
	}
	return Refuse("editor.mod.why.infile", held, file, r)
}

// atSource is atRow for a layer record, which also names its mod.
func atSource(s Source, err error) error {
	held := &LayerError{Source: s, Msg: err.Error()}
	var r *WordRefusal
	if !errors.As(err, &r) {
		return held
	}
	if s.Line > 0 {
		return Refuse("editor.mod.why.atmod", held, s.Mod, s.File, s.Line, r)
	}
	return Refuse("editor.mod.why.atmodfile", held, s.Mod, s.File, r)
}

// refuseSource is the refusal of a layer record at its source.
func refuseSource(s Source, id, format string, args ...any) error {
	return atSource(s, refuseWords(id, format, args...))
}

// inFile is err read from the file name, which a refusal keeps in its words.
func inFile(name string, err error) error {
	log := fmt.Errorf("%s: %w", name, err)
	var r *WordRefusal
	if !errors.As(err, &r) {
		return log
	}
	return Refuse("editor.mod.why.infile", log, name, r)
}

// badIn is the refusal of a row at file:line whose message ends in a cause
// the row's reader met; the figures come first and the cause follows them.
func badIn(file string, line int, id string, cause error, format string, args ...any) error {
	log := fmt.Errorf(format, append(slices.Clone(args), cause)...)
	return atRow(file, line, refuseIn("editor.mod.wrap."+id, log, cause, wordFigures(args)...))
}
