package main

import (
	"bytes"
	"strings"
	"testing"

	"againrom/pkg/pathdialog"
)

func TestUnknownFlagOfAnUnreadStartOpensAWindow(t *testing.T) {
	saved := desktop
	defer func() { desktop = saved }()
	var notices []string
	desktop.tell = func(_, text string) error { notices = append(notices, text); return nil }
	desktop.console = func() pathdialog.Console { return pathdialog.CallerConsole }
	getenv := func(key string) string {
		if key == "AGAINROM_UNREAD" {
			return "1"
		}
		return ""
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"--mod", "x"}, getenv, &out, &errOut); code != 2 || len(notices) != 1 || !strings.Contains(notices[0], "unknown flag") {
		t.Errorf("-mod: exit %d, notices %q, %q", code, notices, errOut.String())
	}
}
