package mod

import (
	"fmt"
	"regexp"
	"strings"
)

var talkTag = regexp.MustCompile(`(?i)<[^<>]*\bpart=1\b[^<>]*>\r?\n?`)

// TalkText is the text file of a tavern talk of NPC record npc that says
// body, in the part form of the install's talk texts.
func TalkText(npc int, body string) []byte { return EditTalkText(nil, npc, body) }

func EditTalkText(source []byte, npc int, body string) []byte {
	if i, j, ok := talkBodySpan(string(source)); ok {
		return []byte(string(source[:i]) + talkLines(body) + "\r\n" + string(source[j:]))
	}
	part := TalkParts([]TalkPart{{Speaks: true, NPC: npc, Body: body}})
	if next := strings.IndexByte(string(source), '<'); next >= 0 {
		return append(part, source[next:]...)
	}
	return part
}

// TalkPart is one page of a talk text: whether its tag names a speaker, the
// NPC record it names, and its words. A tag that names no speaker leaves the
// standing face alone.
type TalkPart struct {
	Speaks bool
	NPC    int
	Body   string
}

// TalkParts is the text of a talk whose pages are parts, numbered from 1, in
// the part form of the install's talk texts.
func TalkParts(parts []TalkPart) []byte {
	var out strings.Builder
	for i, p := range parts {
		if p.Speaks {
			fmt.Fprintf(&out, "<part=%d npc=%d>\r\n", i+1, p.NPC)
		} else {
			fmt.Fprintf(&out, "<part=%d>\r\n", i+1)
		}
		out.WriteString(talkLines(p.Body) + "\r\n")
	}
	return []byte(out.String())
}

// talkLines is body trimmed, its lines ending in CR LF.
func talkLines(body string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n"), "\n", "\r\n")
}

func talkBodySpan(s string) (start, end int, ok bool) {
	at := talkTag.FindStringIndex(s)
	if at == nil {
		return 0, len(s), false
	}
	start, end = at[1], len(s)
	if n := strings.IndexByte(s[start:], '<'); n >= 0 {
		end = start + n
	}
	return start, end, true
}

// TalkBody is the words of the first part of a talk text file.
func TalkBody(b []byte) string {
	s := string(b)
	i, j, _ := talkBodySpan(s)
	s = s[i:j]
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
