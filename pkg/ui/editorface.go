package ui

import (
	"unicode/utf8"

	"againrom/pkg/render/text"
)

// editorFace is the one place the editor's text meets the game's font. The
// editor keeps every string it draws or measures as UTF-8; the face is a copy of
// the font whose Encode hook converts a string to the install's 8-bit encoding
// right where text.Font reads its bytes, so a new field cannot forget the
// conversion and no string is converted twice.
//
// A byte that is not part of a valid multi-byte UTF-8 sequence is already a font
// byte (the game tier hands the editor some installed text that way) and passes
// through unchanged.
//
// This file is the only editor file that names text.Font apart from the two
// public setters; the architecture test holds that line.
type editorFace = text.Font

// newEditorFace is a copy of raw whose Encode is convert; a nil raw gives nil.
func newEditorFace(raw *text.Font, convert func(string) string) *editorFace {
	if raw == nil {
		return nil
	}
	face := *raw
	face.Encode = convert
	return &face
}

// hostConverter is the face conversion through encode, which may change later: a
// nil encoder keeps the text, and a byte outside a valid multi-byte sequence stays.
func hostConverter(encode func() func(string) string) func(string) string {
	return func(s string) string {
		if e := encode(); e != nil && !isASCII(s) {
			return encodeEditorText(s, e)
		}
		return s
	}
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// encodeEditorText encodes each run of valid non-ASCII UTF-8 in s and keeps
// every other byte as it is.
func encodeEditorText(s string, encode func(string) string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			out = append(out, s[i])
			i++
			continue
		}
		if r, n := utf8.DecodeRuneInString(s[i:]); r == utf8.RuneError && n <= 1 {
			out = append(out, s[i])
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] >= utf8.RuneSelf {
			r, n := utf8.DecodeRuneInString(s[j:])
			if r == utf8.RuneError && n <= 1 {
				break
			}
			j += n
		}
		out = append(out, encode(s[i:j])...)
		i = j
	}
	return string(out)
}
