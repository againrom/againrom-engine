package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"strings"
	"testing"
)

func editFieldDigest(pic *image.RGBA) string {
	sum := sha256.Sum256(pic.Pix)
	return hex.EncodeToString(sum[:8])
}

// TestEditFieldPixelsUnchanged pins the pictures of the text field users that
// share drawEditField: a labelled save-style field, the editor's single-line
// and multiline rows with a selection, the chargen name with its caret and the
// cheat chat line.
func TestEditFieldPixelsUnchanged(t *testing.T) {
	got := map[string]string{}
	labelled := image.NewRGBA(image.Rect(0, 0, 120, 30))
	drawEditField(labelled, editField{Rect: labelled.Bounds().Inset(2), TextH: 8, Focus: true, Phase: true, Caret: 12, SelFrom: 2, SelTo: 9}, func(at image.Point) {
		labelled.SetRGBA(at.X, at.Y, color.RGBA{255, 255, 0, 255})
	})
	got["labelled"] = editFieldDigest(labelled)
	face := newEditorFace(panelFont(), func(s string) string { return strings.ReplaceAll(s, "\r", "?") })
	for _, multi := range []bool{false, true} {
		pic := image.NewRGBA(image.Rect(0, 0, 240, 100))
		v := &editorTextView{text: "First line\nSecond", caret: 13, anchor: 3, multiline: multi}
		row := popupRow{Kind: popupMultiline, Focus: true, Edit: v}
		drawEditorInput(pic, face, row, pic.Bounds(), editorPopupInk, editorLight)
		got[map[bool]string{false: "single", true: "multi"}[multi]] = editFieldDigest(pic)
	}
	art := &ChargenPresentation{Layout: testGenerator(), Font: chargenTestFont(), NameFont: chargenTestFont()}
	c := NewChargen(ChargenSetup{PreCreate: &ChargenPreCreate{Prompt: "P", Art: art}})
	erase(c)
	c.EditName("NNNN", false)
	got["name"] = editFieldDigest(composeChargenPage(c, chargenNone, chargenNone))
	a, v := mkOnMap(t)
	v.SetFont(messageFont())
	a.SetCheatCommands(func(string) {}, nil)
	if err := a.HeadlessKey("enter"); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessType("#Chicken", false); err != nil {
		t.Fatal(err)
	}
	pic, _ := a.cheatChatPicture()
	got["chat"] = editFieldDigest(pic)
	want := map[string]string{"chat": "e1b1fc7d3adb5b00", "labelled": "796805047e418720", "multi": "37591adb9c75cb4a", "name": "9b472efd5c334493", "single": "ee5e51864cae9fe3"}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s digest %s, want %s", k, got[k], w)
		}
	}
	t.Logf("%v", got)
}
