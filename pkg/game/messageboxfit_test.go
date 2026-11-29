package game

import (
	"fmt"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// fitBody is a body of many short words: it wraps to more lines than the
// message box draws, whichever shape the box has.
var fitBody = strings.Repeat("word ", 400)

// boxLines is the lines the dialogue layout lays out for body, asked of the
// layout directly and not through the editor's measure.
func boxLines(host *mapInspectionEdits, body string, portrait bool) int {
	l := ui.AuthoredDialogueLayout().WithPortrait(portrait)
	produced, _ := ui.DialogueFit(l, host.inspector.font, body)
	return produced
}

type fitHost struct {
	name string
	host *mapInspectionEdits
	page uint32
	file string
	raw  string
}

func fitHosts(t *testing.T) []fitHost {
	t.Helper()
	e, _ := openGoalMap(t, emptyScriptMap(t, 40))
	first := formHost(e)
	first.inspector.font = viewsCardFont()
	workspacePage(t, e, "event01.txt", "<part=1>\nHello")
	const secondText = "#event5\r\n<part=1>\r\nHello\r\n"
	second, _ := secondEventTextHost(t, secondText)
	second.inspector.font = viewsCardFont()
	return []fitHost{
		{"first", first, 1, "event01.txt", "<part=1>\nHello"},
		{"second", second, 5, "main/text/mission10.txt", secondText},
	}
}

// A body longer than the box shows is refused with the part and the limit in
// words, and the file keeps its bytes; a body that fits is written.
func TestMessagePartLongerThanTheBoxIsRefused(t *testing.T) {
	for _, h := range fitHosts(t) {
		t.Run(h.name, func(t *testing.T) {
			parts := h.host.MessageParts(h.page)
			parts[0].Body = fitBody
			used, limit := h.host.MessageFit(parts, 0)
			if limit <= 0 || used <= limit {
				t.Fatalf("fixture body measures %d of %d lines", used, limit)
			}
			_, err := h.host.SetMessageParts(h.page, parts)
			want := fmt.Sprintf(h.host.inspector.word("editor.message.toolong"), parts[0].Number, used, limit)
			if err == nil || err.Error() != want {
				t.Fatalf("refusal %v, want %q", err, want)
			}
			if got := string(h.host.workspace.Pages[h.file]); got != h.raw {
				t.Fatalf("the file changed to %q", got)
			}
			parts[0].Body = "Short."
			if _, err := h.host.SetMessageParts(h.page, parts); err != nil {
				t.Fatalf("a body that fits was refused: %v", err)
			}
			if got := string(h.host.workspace.Pages[h.file]); !strings.Contains(got, "Short.") {
				t.Fatalf("the file after the fitting edit %q", got)
			}
		})
	}
}

// The count the card shows is the lines the box lays out for the body, and a
// message naming a speaker has the narrower box.
func TestMessageFitCountsTheBoxLines(t *testing.T) {
	for _, h := range fitHosts(t) {
		t.Run(h.name, func(t *testing.T) {
			body := strings.Repeat("word ", 60)
			parts := h.host.MessageParts(h.page)
			parts[0].Body, parts[0].Speaker = body, -1
			plain, limit := h.host.MessageFit(parts, 0)
			if want := boxLines(h.host, body, false); plain != want || limit != ui.NoticeMaxLines(ui.AuthoredDialogueLayout().WithPortrait(false), h.host.inspector.font) {
				t.Fatalf("plain box %d of %d, want %d", plain, limit, want)
			}
			parts[0].Speaker = 51
			named, narrow := h.host.MessageFit(parts, 0)
			if want := boxLines(h.host, body, true); named != want || named <= plain || narrow <= 0 {
				t.Fatalf("speaker box %d of %d, want %d (plain %d)", named, narrow, want, plain)
			}
		})
	}
}

// A long part already in the file stays editable: only a part the author
// changed is refused.
func TestStoredLongPartDoesNotBlockEditingAnother(t *testing.T) {
	e, _ := openGoalMap(t, emptyScriptMap(t, 40))
	host := formHost(e)
	host.inspector.font = viewsCardFont()
	workspacePage(t, e, "event01.txt", "<part=1>\r\n"+fitBody+"\r\n<part=2>\r\nTwo")
	parts := host.MessageParts(1)
	if used, limit := host.MessageFit(parts, 0); used <= limit {
		t.Fatalf("the stored part measures %d of %d", used, limit)
	}
	parts[1].Body = "Two b."
	if _, err := host.SetMessageParts(1, parts); err != nil {
		t.Fatalf("editing the short part was refused: %v", err)
	}
	if got := string(host.workspace.Pages["event01.txt"]); !strings.HasSuffix(got, "Two b.") {
		t.Fatalf("the file after the edit %q", got)
	}
}

// A hero cell's body is measured as a part's, and a cell left as it stands is
// not refused again.
func TestHeroCellBodyIsMeasuredAsAPartIs(t *testing.T) {
	e, _ := openGoalMap(t, emptyScriptMap(t, 40))
	host := formHost(e)
	host.inspector.font = viewsCardFont()
	raw := "<part=1,iamfemale>\r\nShe\r\n<part=1,iammale>\r\nHe"
	workspacePage(t, e, "event01.txt", raw)
	parts := host.MessageParts(1)
	cell := -1
	for i, p := range parts {
		if p.Heroes != 0 && !p.Never && !p.Ends {
			cell = i
		}
	}
	if cell < 0 {
		t.Fatalf("no hero cell in %+v", parts)
	}
	parts[cell].Body = fitBody
	used, limit := host.MessageFit(parts, cell)
	if want := boxLines(host, fitBody, false); used != want || used <= limit {
		t.Fatalf("cell measures %d of %d, want %d lines over the limit", used, limit, want)
	}
	if _, err := host.SetMessageParts(1, parts); err == nil || !strings.Contains(err.Error(), fmt.Sprint(used)) {
		t.Fatalf("the long cell was not refused with its count: %v", err)
	}
	if got := string(host.workspace.Pages["event01.txt"]); got != raw {
		t.Fatalf("the file changed to %q", got)
	}
}
