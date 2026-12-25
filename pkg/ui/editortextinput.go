package ui

import (
	"strings"
)

func textInputKeys(in appInput) TextInputKeys {
	return TextInputKeys{Typed: in.Typed, Backspace: in.Backspace, Delete: in.Delete,
		Home: in.Home, End: in.End, Left: in.Left, Right: in.Right, SelectAll: in.SelectText, Ctrl: in.Viewer.Ctrl}
}

// editsText reports a key a text field answers. It shows the caret at once and
// starts its time anew (MENU-091, MENU-126, R2-ENGINE-5964).
func editsText(in appInput) bool {
	return in.Typed != "" || in.Backspace || in.Delete || in.Home || in.End || in.Left || in.Right
}

// typedWithout is typed less the characters of refused.
func typedWithout(typed, refused string) string {
	if refused == "" {
		return typed
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(refused, r) {
			return -1
		}
		return r
	}, typed)
}

func editorSingleLine(s string, multiline bool) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if !multiline {
		s = strings.ReplaceAll(s, "\n", " ")
	}
	return s
}
