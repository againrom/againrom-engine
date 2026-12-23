package game

import (
	"strings"
	"unicode/utf8"
)

// headlessText decodes a text of the game's font under the install's text
// selector to UTF-8. ASCII stays as it is, line ends included, and a byte
// the table leaves out becomes U+FFFD.
func headlessText(selector int) func(string) string {
	codec := fontTextCodec{selector}
	return func(s string) string {
		var out strings.Builder
		for i := range len(s) {
			if s[i] < utf8.RuneSelf {
				out.WriteByte(s[i])
			} else {
				out.WriteString(codec.Decode([]byte{s[i]}))
			}
		}
		return out.String()
	}
}

// decodeText puts the member's own texts through text.
func (m *HeadlessMemberSnapshot) decodeText(text func(string) string) {
	m.Name = text(m.Name)
	if m.Weapon != nil {
		m.Weapon.Name = text(m.Weapon.Name)
	}
	for i := range m.Worn {
		w := &m.Worn[i]
		w.Name = text(w.Name)
		info := make([]string, len(w.Info))
		for j, line := range w.Info {
			info[j] = text(line)
		}
		w.Info = info
	}
}
