package ui

import (
	"image"

	"againrom/pkg/render/text"
)

// tipTextLines breaks a tip's text to width: the dialogue paragraphs, with
// discretionary hyphens where the text has them.
func tipTextLines(f *text.Font, s string, width int) []dialogueLine {
	return dialogueLinesOf(tipTextRule, f, s, width)
}

// tipTextDialogLines places a tip's broken lines in r as positioned lines:
// pitch apart from r's top, an indented line one '@' advance in, none whose
// glyphs pass r's bottom.
func tipTextDialogLines(f *text.Font, lines []dialogueLine, r image.Rectangle) []dialogLine {
	if f == nil {
		return nil
	}
	pitch := f.Height() + 2
	indent := 0
	if glyph := f.GlyphFor('@'); glyph != nil {
		indent = glyph.Advance
	}
	var out []dialogLine
	for i, ln := range lines {
		y := r.Min.Y + i*pitch
		if pitch <= 0 || y+f.Height() > r.Max.Y {
			break
		}
		x, width := r.Min.X, r.Dx()
		if ln.indent {
			x, width = x+indent, width-indent
		}
		out = append(out, dialogLine{Runs: []inkRun{{Text: ln.visible()}}, At: image.Pt(x, y), Ink: dialogueButtonInk,
			Shadow: dialogueTextShadow, Justify: ln.justify, Width: width})
	}
	return out
}
