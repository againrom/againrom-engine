package ui

import "testing"

// The reply row's Ответ field is UTF-8 in the window and reaches the row as UTF-8;
// the face converts it as the row is drawn.
func TestReplyRowKeepsTheTextUTF8(t *testing.T) {
	e := &MapEditor{}
	e.hostText = func(s string) string { return "font:" + s }
	e.obj.fields = []InspectionField{{Key: dlgReplyText, Text: true}}
	e.obj.buf = []string{"Продолжить борьбу"}
	got := e.replyScope().Values["text"]
	if want := "Продолжить борьбу"; got != want {
		t.Fatalf("the reply row shows %q, want %q", got, want)
	}
}
