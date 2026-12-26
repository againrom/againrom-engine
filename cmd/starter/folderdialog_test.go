package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/pathdialog"
)

func folderAppState(a *app) string {
	state := *a
	state.deps = deps{}
	state.file = nil
	state.results = nil
	state.folderDialogResults = nil
	state.outputWords, state.said = nil, captionError{} // the lines they word are compared
	state.front, state.kept, state.dirty = frontState{}, nil, false
	return fmt.Sprintf("%#v\n%s", state, a.file.Bytes())
}

// Both links ask the path window for a folder, from where the folder in use lies,
// and the chosen one is taken. A window that fails opens the field to type in.
func TestFolderLinksAskThePathWindow(t *testing.T) {
	for _, tc := range []struct {
		language       string
		link           action
		caption, title string
	}{
		{"english", action{aChooseBase, 0}, "change", "The folder of the game Rage of Mages"},
		{"russian", action{aChooseBase, 0}, "изменить", "Папка игры Аллоды: Печать Тайны"},
		{"english", action{kind: aChooseMods}, "other folder", "Choose the modules folder"},
		{"russian", action{kind: aChooseMods}, "другая папка", "Выберите папку модулей"},
	} {
		r := rigWithLanguage(t, tc.language)
		a := r.app()
		chosen, start, id, failed := t.TempDir(), r.root, fieldID(fFolder0), cFolderDialogFailed
		if tc.link.kind == aChooseMods {
			writeModFolder(t, chosen, "picked", manifest("picked"))
			start, id, failed = a.s.modsDir(a.selfDir()), fModsDir, cModsDialogFailed
		} else {
			a.setView(viewSettings)
			r.fakes.validRoots[chosen] = r.fakes.validRoots[r.root]
		}
		var got []pathdialog.Request
		failure := errors.New("test dialog failure")
		a.deps.pathDialog = func(req pathdialog.Request) (pathdialog.Result, error) {
			if got = append(got, req); len(got) > 1 {
				return pathdialog.Result{}, failure
			}
			return pathdialog.Result{Path: chosen}, nil
		}
		if !containsText(a, tc.caption) {
			t.Fatalf("no link %q in %q", tc.caption, texts(a))
		}
		do(t, a, tc.link)
		if !a.pollFolderDialog() || a.folderDialogResults != nil {
			t.Fatal("dialog completion was not consumed")
		}
		if want := (pathdialog.Request{Kind: pathdialog.ChooseFolder, Title: tc.title, StartDir: start}); len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Fatalf("requests %+v, want %+v", got, want)
		}
		if b := a.selected(); a.statusBad || a.focus != fNone || id == fFolder0 && b.Path != chosen || id == fModsDir && (a.s.ModsDir != chosen || len(a.scan) != 1) {
			t.Fatalf("%q was not taken: %+v, %q", chosen, a.s, a.status)
		}
		if again := r.app(); !reflect.DeepEqual(again.s, a.s) {
			t.Fatalf("the choice did not reach the file: %+v", again.s)
		}
		do(t, a, tc.link)
		a.pollFolderDialog()
		if a.focus != id || !a.statusBad || a.status != a.t(failed, failure) || !strings.Contains(strings.Join(texts(a), " "), a.status) {
			t.Fatalf("failed window left focus %d, status %q", a.focus, a.status)
		}
	}
}

func TestFolderDialogCancelPreservesStateAndExcludesInput(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
	a := r.app()
	a.setView(viewSettings)
	a.ok(cText, "existing status")
	a.output = []string{"existing output"}
	a.dirty = false
	r.fakes.clipboard = "clipboard input"
	var jobs []func()
	a.deps.async = func(f func()) { jobs = append(jobs, f) }
	var calls int
	a.deps.pathDialog = func(pathdialog.Request) (pathdialog.Result, error) {
		calls++
		return pathdialog.Result{Path: "ignored on cancel", Cancelled: true}, nil
	}
	before := folderAppState(a)
	settingsBefore, err := os.ReadFile(r.ini)
	if err != nil {
		t.Fatal(err)
	}
	do(t, a, action{aChooseBase, 0})
	if len(jobs) != 1 || calls != 0 || a.folderDialogResults == nil {
		t.Fatalf("dialog did not dispatch off input handling: jobs=%d calls=%d", len(jobs), calls)
	}
	do(t, a, action{aChooseBase, 0})
	a.apply(action{kind: aRemoveBase})
	a.apply(action{kind: aMarkers})
	a.typed("typed input")
	a.backspace()
	a.enter()
	a.escape()
	a.step(1)
	a.pasteText()
	a.wheel(2)
	a.click(image.Pt(1, 1))
	if len(jobs) != 1 || folderAppState(a) != before {
		t.Fatalf("pending dialog changed app state or accepted input:\n%s\n%s", folderAppState(a), before)
	}
	w := &window{a: a}
	if !w.blockDialogInput(false) || a.folderDialogResults == nil {
		t.Fatal("pending dialog did not keep the input loop modal")
	}
	jobs[0]()
	if !w.blockDialogInput(true) || a.folderDialogResults != nil || calls != 1 {
		t.Fatal("completion frame accepted input or did not consume cancellation")
	}
	if !w.blockDialogInput(true) || !w.blockDialogInput(false) || w.blockDialogInput(false) {
		t.Fatal("dialog dismissal was not held until a released-input frame")
	}
	if after := folderAppState(a); after != before {
		t.Fatalf("cancel changed app state:\ngot %s\nwant %s", after, before)
	}
	settingsAfter, err := os.ReadFile(r.ini)
	if err != nil || !bytes.Equal(settingsBefore, settingsAfter) {
		t.Fatalf("cancel changed settings file: %v", err)
	}
}
