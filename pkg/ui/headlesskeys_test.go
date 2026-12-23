package ui

import (
	"slices"
	"strings"
	"testing"
)

// The refusal of an unknown key lists the keys HeadlessKey accepts: every
// listed name is accepted, and every name of its tables is listed.
func TestHeadlessKeyRefusalListsTheAcceptedKeys(t *testing.T) {
	table := []string{"patrol"}
	for name := range headlessKeyCodes {
		table = append(table, name)
	}
	for name := range headlessKeyActions {
		table = append(table, name)
	}
	for name := range headlessKeyAliases {
		table = append(table, name)
	}
	for _, name := range table {
		if !slices.Contains(headlessKeyNames, name) {
			t.Errorf("headlessKeyNames lacks %q", name)
		}
	}
	for _, name := range headlessKeyNames {
		if _, ok := newTestApp(t, appRows(1), nil).headlessKeyInput(name); !ok {
			t.Errorf("listed key %q is refused", name)
		}
	}
	a := newTestApp(t, appRows(1), nil)
	err := a.HeadlessKey("zzz")
	if err == nil || !strings.Contains(err.Error(), `unknown key "zzz"; accepted keys: enter, `) || !strings.Contains(err.Error(), "alt- followed by a letter") {
		t.Fatalf("unknown key: %v", err)
	}
	if err := a.HeadlessKey("alt-q"); err != nil && strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("alt-q is refused as unknown: %v", err)
	}
}
