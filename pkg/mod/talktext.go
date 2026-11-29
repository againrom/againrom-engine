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
	body = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n"), "\n", "\r\n")
	if i, j, ok := talkBodySpan(string(source)); ok {
		return []byte(string(source[:i]) + body + "\r\n" + string(source[j:]))
	}
	part := []byte(fmt.Sprintf("<part=1 npc=%d>\r\n%s\r\n", npc, body))
	if next := strings.IndexByte(string(source), '<'); next >= 0 {
		return append(part, source[next:]...)
	}
	return part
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
