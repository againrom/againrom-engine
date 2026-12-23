package game

import (
	"strings"
	"testing"

	"againrom/pkg/mod"
)

// A mod whose records did not load refuses an edit on every page the one page
// step opens, in the read-only line, and writes nothing.
func TestModPageStepRefusesEveryPageWhenContextIsBroken(t *testing.T) {
	x, s, _ := charactersPage(t, "en")
	src := "# knobs\n[speed]  # how fast\nlabel = \"Speed\"\ntype = \"int\"\ndefault = 3\nmin = 1\nmax = 9\n"
	seedProject(t, x, s, map[string]string{mod.SettingsName: src})
	x.mod.contextIssue = "records broken"
	refusal := x.word("editor.mod.readonly")
	for name, page := range map[string]struct {
		rows       *pageRows
		key, value string
	}{
		"settings":   {&settingsRows, settingsAddKey, ""},
		"speakers":   {&speakersRows, speakersAddKey, ""},
		"bodies":     {&bodiesRows, bodiesAddKey, "x"},
		"screens":    {&screensRows, screensAddKey, ""},
		"companions": {&companionsRows, companionsAddKey, ""},
	} {
		if _, err := s.modPageEdit(page.rows, page.key, page.value); err == nil || !strings.Contains(err.Error(), refusal) {
			t.Errorf("%s: an edit under a broken context gave %v, want the read-only line", name, err)
		}
	}
	if got := string(s.workspace.Project.Files[mod.SettingsName]); got != src {
		t.Fatalf("a refused edit wrote the settings file: %q", got)
	}
}
