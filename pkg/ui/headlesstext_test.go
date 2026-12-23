package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
)

// A headless caller reads a dialogue's replies in UTF-8, chooses one by the
// text it read, and sees the page on the mission screen's picture.
func TestHeadlessReplyIsReadAndChosenByItsText(t *testing.T) {
	const yes, no = "\x84\xa0", "\x8d\xa5\xe2"
	a, seam := replyApp(t, []string{yes, no})
	v := seam.v
	v.set = zoomTileset(true)
	// Text that is UTF-8 already comes out broken from a second decoding.
	decode := func(s string) string {
		return strings.NewReplacer(yes, "Да", no, "Нет", "\xd0", "Р", "\xd1", "С").Replace(s)
	}
	a.SetHeadlessText(decode)
	want := []HeadlessTextLine{{Place: "dialogue", Text: "Strangers! Will you drive them out?"},
		{Place: "reply", Text: "Да"}, {Place: "reply", Text: "Нет"}}
	if got := a.HeadlessTextLines(); !slices.Equal(got, want) {
		t.Fatalf("texts %v, want %v", got, want)
	}
	screen, _, err := a.HeadlessPicture(HeadlessRequest{Part: HeadlessPartScreen})
	if err != nil || screen.Rect.Size() != image.Pt(v.frameW, v.frameH) {
		t.Fatalf("the mission screen: %v", err)
	}
	page, at, scale, ok := v.noticePresent()
	if !ok || scale != 1 {
		t.Fatalf("setup: page %v at scale %v", ok, scale)
	}
	for _, p := range []image.Point{rowCentre(v, 1), rowCentre(v, 2), at.Add(image.Pt(2, 2))} {
		if q := p.Sub(at); q.In(page.Rect) && page.RGBAAt(q.X, q.Y).A == 255 && screen.RGBAAt(p.X, p.Y) != page.RGBAAt(q.X, q.Y) {
			t.Fatalf("at %v the screen shows %v, the page %v", p, screen.RGBAAt(p.X, p.Y), page.RGBAAt(q.X, q.Y))
		}
	}
	if err := a.HeadlessActivate("maybe"); err == nil || !strings.Contains(err.Error(), `["Да" "Нет"]`) {
		t.Fatalf("activate maybe: %v", err)
	}
	if err := a.HeadlessActivate("нет"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seam.actions, []NoticeAction{NoticeReply2}) {
		t.Fatalf("actions %v, want the second reply", seam.actions)
	}

	lit, litSeam := replyApp(t, []string{yes, no})
	for _, err := range []error{lit.HeadlessKey("down"), lit.HeadlessActivate("notice")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(litSeam.actions, []NoticeAction{NoticeReply1}) {
		t.Fatalf("notice gave %v, want the lit first reply", litSeam.actions)
	}

	const save = "Миссия у моста"
	entries := []SaveEntry{{Name: "a.sav", Label: save, Detail: save}}
	list := newTestApp(t, nil, nil)
	list.SetHeadlessText(decode)
	list.SetSaveSeams(nil, func() []SaveEntry { return entries }, nil)
	list.flow.openLoad(ScreenMenu)
	if got := list.HeadlessTextLines(); !slices.Equal(got, []HeadlessTextLine{{Place: "row", Text: save}}) {
		t.Fatalf("the LOAD list reads %v", got)
	}
	for _, target := range []string{"миссия", "МИССИЯ У МОСТА"} {
		if row, err := list.matchPickerRow(list.flow.loadList, target, ScreenLoad); err != nil || row != 0 {
			t.Fatalf("%q finds row %d: %v", target, row, err)
		}
	}
	dialog := newSaveDialogApp(t, &saveDialogSpy{directories: map[string]SaveDirectory{"saves": {Path: "saves", Entries: entries}}}, ScreenTown)
	dialog.SetHeadlessText(decode)
	if state, ok := dialog.HeadlessSaveState(); !ok || !slices.Equal(state.Entries, entries) {
		t.Fatalf("the SAVE dialog reads %v", state.Entries)
	}
}
