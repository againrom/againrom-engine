package game

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/witness"
	"againrom/pkg/ui"
)

func releaseLoadScroll(t *testing.T, f *FrontEnd) {
	t.Helper()
	root, err := filepath.Abs(f.Archives.Root)
	if err != nil {
		t.Fatal(err)
	}
	root, err = editorPhysicalDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	rootHash := sha256.Sum256([]byte(root))
	dir := witness.OutputDir(t, "AGAINROM_LOAD_SCROLL_ARTIFACTS")
	if !filepath.IsAbs(dir) {
		t.Fatal("absolute AGAINROM_LOAD_SCROLL_ARTIFACTS required")
	}
	rel, err := filepath.Rel(root, filepath.Clean(dir))
	if err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)) {
		t.Fatal("Load scroll output is inside the installed asset root")
	}
	out := filepath.Join(dir, fmt.Sprintf("%s-%x", filepath.Base(root), rootHash[:4]))
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	const artPath = graphicsPrefix + "interface/scrlbars.256"
	raw, err := f.Archives.Containers.ReadFile(artPath)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := decodeCursor256Frames(artPath, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 26 {
		t.Fatalf("installed scroll frames=%d, want26", len(frames))
	}
	for _, index := range []int{16, 18, 19, 20} {
		if frames[index] == nil || frames[index].Bounds().Size() != image.Pt(24, 24) {
			t.Fatalf("installed frame%d bounds", index)
		}
	}
	rows := make([]ui.SaveEntry, 27)
	for i := range rows {
		rows[i] = ui.SaveEntry{Name: fmt.Sprintf("slot-%02d.sav", i), Label: fmt.Sprintf("Saved game %02d", i)}
	}
	loaded, prepared, removed := []string{}, []string{}, 0
	makeApp := func(record bool) *ui.App {
		a := f.App("load thumb witness")
		t.Cleanup(a.StopAudio)
		a.SetCutscenes(nil)
		a.Layout(640, 480)
		a.SetSaveSeams(nil, func() []ui.SaveEntry { return rows }, func(name string) (ui.MapOpener, bool, error) {
			if record {
				loaded = append(loaded, name)
			}
			return nil, false, fmt.Errorf("witness received exact Load token")
		})
		a.SetSaveDelete(func(string) bool { return true }, func(name string) (func() error, error) {
			if record {
				prepared = append(prepared, name)
			}
			return func() error {
				if record {
					removed++
				}
				return nil
			}, nil
		})
		if err := a.HeadlessKey("load"); err != nil {
			t.Fatal(err)
		}
		if a.Screen() != ui.ScreenLoad || len(a.HeadlessRows()) != 27 {
			t.Fatal("ordinary App fixture did not open27 Load rows")
		}
		return a
	}
	a, oracle := makeApp(true), makeApp(false)
	bar, _ := sharedListBar(f, releaseLoadList, 10, releaseLoadBarGap)
	type receipt struct {
		Stage, Input         string
		X, Y, Selection, Top int
		Frame                string
		FrameSHA256          string
		OraclePixels         int
		OpaquePixels         map[int]int
	}
	receipts := []receipt{}
	key := func(a *ui.App, key string, count int) {
		for i := 0; i < count; i++ {
			if err := a.HeadlessKey(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	capture := func(stage, input string, x, y, selection, top int) {
		t.Helper()
		pic, note, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
		if err != nil || note.Note != "" {
			t.Fatal(note.Note, err)
		}
		want, note, err := oracle.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
		if err != nil || note.Note != "" {
			t.Fatal(note.Note, err)
		}
		checked := 0
		for yy := 152; yy < 366; yy++ {
			for xx := 116; xx < 528; xx++ {
				checked++
				if pic.RGBAAt(xx, yy) != want.RGBAAt(xx, yy) {
					t.Fatalf("%s before release: pixel%d,%d differs from keyboard selection%d/top%d", stage, xx, yy, selection, top)
				}
			}
		}
		counts := assertInstalledChooserBar(t, pic, frames, bar, selection, len(rows))
		if len(loaded) != 0 || len(prepared) != 0 || removed != 0 {
			t.Fatalf("%s scroll activated Load/Delete: %v/%v/%d", stage, loaded, prepared, removed)
		}
		name := stage + ".png"
		witness.PNG(t, filepath.Join(out, name), pic)
		hash := sha256.Sum256(witness.Bytes(t, pic))
		receipts = append(receipts, receipt{stage, input, x, y, selection, top, name, fmt.Sprintf("%x", hash), checked, counts})
	}
	pointer := func(action string, x, y int) {
		t.Helper()
		if err := a.HeadlessPointer(action, x, y); err != nil {
			t.Fatal(err)
		}
	}
	// The oracle's pointer moves over the button too: that gives the button
	// the focus and the list is lit only with the focus; the bar never takes
	// it (R2-ENGINE-5966).
	point := func(x, y int) {
		t.Helper()
		for _, p := range []image.Point{{8, 8}, {x, y}} {
			if err := oracle.HeadlessPointer("hover", p.X, p.Y); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The drag maps the pointer row to (N-1)*(y-T-24)/(H-3*(W-4)) (MENU-119):
	// rowFor is the first row reading pos, thumbAt the thumb's centre at pos.
	span := bar.Dy() - 3*(bar.Dx()-4)
	rowFor := func(pos int) int { return bar.Min.Y + 24 + (pos*span+len(rows)-2)/(len(rows)-1) }
	thumbAt := func(pos int) int { return bar.Min.Y + 24 + pos*(bar.Dy()-3*bar.Dx()+8)/(len(rows)-1) - 4 + 12 }
	x := bar.Min.X + 12
	capture("initial", "load", 0, 0, 0, 0)
	pointer("press", x, thumbAt(0))
	capture("pressed", "press", x, thumbAt(0), 0, 0)
	pointer("move", x, rowFor(13))
	key(oracle, "down", 13)
	capture("held-midpoint", "move", x, rowFor(13), 13, 4)
	pointer("move", x, rowFor(26))
	key(oracle, "down", 13)
	capture("held-end", "move", x, rowFor(26), 26, 17)
	pointer("move", x, rowFor(7))
	key(oracle, "up", 19)
	capture("held-reversal", "move", x, rowFor(7), 7, 7)
	pointer("move", 140, rowFor(13))
	key(oracle, "down", 6)
	capture("held-outside-bar", "move", 140, rowFor(13), 13, 7)
	pointer("release", 140, 272)
	capture("release-on-selected-row", "release", 140, 272, 13, 7)
	pointer("move", x, rowFor(26))
	capture("release-tail", "move", x, rowFor(26), 13, 7)
	pointer("release", 324, 380)
	point(324, 380)
	capture("delete-release-tail", "release", 324, 380, 13, 7)
	pointer("press", x, thumbAt(13))
	if err := a.HeadlessFocus(false); err != nil {
		t.Fatal(err)
	}
	pointer("move", x, rowFor(26))
	if err := a.HeadlessFocus(true); err != nil {
		t.Fatal(err)
	}
	pointer("move", x, rowFor(26))
	pointer("release", 200, 380)
	point(200, 380)
	capture("focus-cancelled", "release", 200, 380, 13, 7)
	pointer("press", x, thumbAt(13))
	key(a, "escape", 1)
	key(a, "load", 1)
	pointer("move", x, rowFor(26))
	pointer("release", 200, 380)
	key(oracle, "home", 1)
	point(200, 380)
	capture("reopened", "release", 200, 380, 0, 0)
	pointer("press", x, thumbAt(0))
	pointer("move", x, rowFor(13))
	pointer("release", x, rowFor(13))
	key(oracle, "down", 13)
	point(200, 380)
	capture("final-selected", "release", x, rowFor(13), 13, 4)
	key(a, "enter", 1)
	if len(loaded) != 1 || loaded[0] != "slot-13.sav" || len(prepared) != 0 || removed != 0 {
		t.Fatalf("exact token/action ownership=%v/%v/%d", loaded, prepared, removed)
	}
	manifest := struct {
		Root             string
		ArtSHA256        string
		Stages           []receipt
		Loaded, Prepared []string
		Removed          int
	}{root, fmt.Sprintf("%x", sha256.Sum256(raw)), receipts, loaded, prepared, removed}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "receipt.json"), append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("Load thumb: root=%s stages=%d,27 rows, keyboard oracle pixels/stage=%d; held13/top4,26/top17,reversal7/top7; exact token=%s; artifacts=%s", root, len(receipts), receipts[0].OraclePixels, loaded[0], out)
}
