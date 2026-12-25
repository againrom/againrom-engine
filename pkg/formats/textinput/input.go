// Package textinput is the install text codec: it converts a typed rune or a
// UTF-8 text into the byte alphabet an install's fonts draw and its character
// field and save label store.
package textinput

import (
	"fmt"
	"sync"

	"golang.org/x/text/encoding/charmap"

	"againrom/pkg/locale"
)

// Windows1251 is the one Windows-1251 table map text fields and typed text
// share. Decode answers the text of raw bytes and Encode the code page's bytes
// of s; an unassigned byte decodes to U+FFFD and a rune outside the table is
// refused. Each caller keeps its own control-byte and selector rules around it.
var Windows1251 codePageTable

type codePageTable struct{}

func (codePageTable) Decode(raw []byte) (string, error) {
	s, err := charmap.Windows1251.NewDecoder().Bytes(raw)
	return string(s), err
}

func (codePageTable) Encode(s string) ([]byte, error) {
	return charmap.Windows1251.NewEncoder().Bytes([]byte(s))
}

// codePageCodes holds each rune's answer of codePageByte once it is
// asked: the editor encodes every word of every frame.
var codePageCodes sync.Map

type codePageCode struct {
	b  byte
	ok bool
}

// codePageByte is the one Windows-1251 byte of r, false for a control byte
// or a rune the code page cannot represent.
func codePageByte(r rune) (byte, bool) {
	if c, held := codePageCodes.Load(r); held {
		return c.(codePageCode).b, c.(codePageCode).ok
	}
	c := codePageCode{}
	if r >= 0x20 && r != 0x7f {
		if b, err := Windows1251.Encode(string(r)); err == nil && len(b) == 1 && b[0] >= 0x20 && b[0] != 0x7f {
			c = codePageCode{b[0], true}
		}
	}
	codePageCodes.Store(r, c)
	return c.b, c.ok
}

// EncodeRune encodes r as one Windows-1251 byte, the byte a typed character
// stores in an install's character field, for every selector. Control bytes and
// runes that the code page cannot represent are refused.
//
// Selector 1 applies the original's input conversion (TEXT-108): a typed byte
// 0xC0..0xEF is stored 0x40 lower and 0xF0..0xFF 0x10 lower. The draw then runs
// render/text.Convert on the stored byte, so a typed byte t reaches record t-0x30
// over 0xC0..0xEF and t-0x20 over 0xF0..0xFF. Those hold the typed letter in
// font1 and font2; in font4 and font5 only the advances agree (TEXT-109). Selector 0 stores the typed byte and draws record t-0x20 (TEXT-110).
//
// A code point whose own Windows-1251 byte lies in 0x80..0xAF has no byte of
// its own at selector 1: there it is the shifted form of a letter in
// 0xC0..0xEF. Ё is written as Е, the other 46 are refused; DIV-2330.
func EncodeRune(r rune, selector int) (byte, bool) {
	if r == 'Ё' && locale.FontRemaps(selector) {
		r = 'Е'
	}
	v, ok := codePageByte(r)
	if !ok {
		return 0, false
	}
	if locale.FontRemaps(selector) {
		switch {
		case v >= 0xc0 && v <= 0xef:
			v -= 0x40
		case v >= 0xf0:
			v -= 0x10
		case v >= 0x80 && v <= 0xaf:
			return 0, false
		}
	}
	return v, true
}

// DecodeByte is EncodeRune's exact inverse: given a byte this install stored
// under selector (a SAVE label or character-field byte), it answers the rune
// EncodeRune made it from.
//
// It refuses only a control byte or 0x7f at either selector and, at selector 0
// (no shift), 0x98, which Windows-1251 leaves unassigned. At selector 1 the
// shift routes 0x98 to 0xD8, so every other byte in 0x20..0xFF decodes.
//
// A byte this build did not write (an original .sav) cannot be told from an
// unshifted Windows-1251 byte; it always takes the shift reading (DIV-1339).
func DecodeByte(b byte, selector int) (rune, bool) {
	if b < 0x20 || b == 0x7f {
		return 0, false
	}
	v := b
	if locale.FontRemaps(selector) {
		switch {
		case v >= 0x80 && v <= 0xaf:
			v += 0x40
		case v >= 0xe0 && v <= 0xef:
			v += 0x10
		}
	}
	decoded, err := Windows1251.Decode([]byte{v})
	if err != nil {
		return 0, false
	}
	runes := []rune(decoded)
	if len(runes) != 1 || runes[0] == '�' {
		return 0, false
	}
	return runes[0], true
}

// Unrepresentable is what EncodeText does with a rune EncodeRune refuses.
type Unrepresentable int

const (
	// Refuse refuses the whole text: a save label, which is stored.
	Refuse Unrepresentable = iota
	// Drop leaves the rune out: install and engine words, which are drawn.
	Drop
	// Substitute draws '?' for the rune: the map editor's host text, so a
	// path or message keeps the place of every character. A rune whose byte
	// the font draws as another letter (0xB0..0xBF on a remapping selector)
	// is replaced too.
	Substitute
)

// RefusedError names the first rune a Refuse encode could not store.
type RefusedError struct{ Rune rune }

func (e RefusedError) Error() string { return fmt.Sprintf("textinput: %U has no byte", e.Rune) }

// drawsOtherLetter reports whether the font draws stored byte c as a Cyrillic
// letter other than the rune that made it: on a remapping selector 0xB0..0xBF
// selects the records of the capitals shifted down into 0x80..0xAF.
func drawsOtherLetter(c byte, selector int) bool {
	return locale.FontRemaps(selector) && c >= 0xb0 && c <= 0xbf
}

// EncodeText is the install text codec: s rune by rune through EncodeRune
// under selector, a refused rune handled by policy. Only Refuse returns an
// error, a RefusedError.
func EncodeText(s string, selector int, policy Unrepresentable) (string, error) {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		c, ok := EncodeRune(r, selector)
		switch {
		case ok && policy == Substitute && drawsOtherLetter(c, selector):
			b = append(b, '?')
		case ok:
			b = append(b, c)
		case policy == Refuse:
			return "", RefusedError{r}
		case policy == Substitute:
			b = append(b, '?')
		}
	}
	return string(b), nil
}
