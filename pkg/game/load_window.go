package game

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"againrom/pkg/hostfile"
	"againrom/pkg/savename"
	"againrom/pkg/ui"
)

func (f *FrontEnd) wireLoadWindow(a *ui.App) {
	book := f.Words.Engine
	w := ui.LoadWindowWords{Title: book.Text("load.window.title"), Subtitle: book.Text("load.window.subtitle"), OK: book.Text("mapchoice.ok"),
		Delete: book.Text("save.delete"), Cancel: book.Text("save.cancel"), Confirm: book.Text("load.window.confirm")}
	if f.Archives != nil {
		t := LoadTextTable(f.Archives.Containers, DialogsTextPath, f.textCode())
		t.Overlay(map[int]*string{151: &w.Title, 24: &w.Subtitle, 0: &w.OK, 157: &w.Delete, 1: &w.Cancel, 158: &w.Confirm})
	}
	a.SetLoadWindowWords(w)
	if f.Archives != nil {
		a.SetGameMenuProfile(filesOf(f.Archives.Game()).gameMenu)
		if pages := filesOf(f.Archives.Game()).savePages; pages != nil {
			a.SetSavePages(*pages(f))
		}
		a.SetCharacterPage(f.characterPage())
		a.SetConnectionWords(f.connectionWords())
	}
}

// connectionWords are the multiplayer connection boxes' words: the install's
// dialogs table, which both games number alike, and the engine's protocol
// row, as the original lists the system's provider name there (DIV-5196).
func (f *FrontEnd) connectionWords() ui.ConnectionWords {
	return connectionWordsOf(LoadTextTable(f.Archives.Containers, DialogsTextPath, f.textCode()),
		encodeEngineWord(f.Words.Engine.Text("connect.protocol"), f.textSelector()))
}

// connectionWordsOf are the boxes' words in dialogs table t with the
// protocol row.
func connectionWordsOf(t *TextTable, protocol string) ui.ConnectionWords {
	w := ui.ConnectionWords{Protocol: protocol}
	t.Overlay(map[int]*string{146: &w.Select, 80: &w.Head, 149: &w.Settings, 116: &w.Prompt, 142: &w.CreateOrJoin, 83: &w.Games,
		85: &w.Players, 87: &w.Join, 86: &w.Create, 0: &w.OK, 1: &w.Cancel})
	return w
}

// characterPage is the character list page's data: the engine's title, Ok
// caption and last row, as the original's texts are not read, and
// the buttons' sfx.res members, one set in both games (MENU-554).
func (f *FrontEnd) characterPage() ui.CharacterPage {
	selector := f.textSelector()
	page := ui.CharacterPage{
		Title:  encodeEngineWord(f.Words.Engine.Text("characters.title"), selector),
		OK:     encodeEngineWord(f.Words.Engine.Text("characters.ok"), selector),
		Delete: true,
		New:    f.Words.Engine.Text("characters.new"),
		Sounds: ui.CharacterSounds{Accept: "Click_Ok.wav", Delete: "Delete.wav", Cancel: "Undo.wav", Rename: "Rename.wav"},
	}
	// A generator with a loader shows the list on the full-screen character
	// page; the portrait of no character says no unit is selected.
	if a := f.ChargenAssets; a != nil && a.Presentation != nil && a.Presentation.Layout != nil && a.Presentation.Layout.Loader != nil {
		page.Frame = &ui.CharacterFrame{Art: a.Presentation, Words: a.LoaderWords,
			Empty: [2]string{f.Words.SelectionStatus[0], f.Words.SelectionStatus[1]}}
	}
	return page
}

func (f *FrontEnd) prepareLoadDelete(dir, token string, fences []string, listed map[string]saveFacts, files namedSaveFileOps, profiles ...*runtimeProfileAccess) (func() error, error) {
	path, err := loadDeletePath(dir, token, fences, profiles...)
	if err != nil {
		return nil, err
	}
	check := func(target namedSaveTarget) error {
		if listed == nil {
			return nil
		}
		if err := target.checkRow(f.savedGame(), listed); err != nil {
			return ui.SaveRowChanged(f.playerSaveError(err).Error())
		}
		return nil
	}
	remove, err := prepareFileDelete(path, true, fences, files, check, profiles...)
	if err != nil || listed == nil {
		return remove, err
	}
	return func() error {
		err := remove()
		var changed changedSave
		if errors.As(err, &changed) {
			return ui.SaveRowChanged(f.playerSaveError(err).Error())
		}
		return err
	}, nil
}

// prepareFileDelete is the Load page's deletion of the file at path, held to
// the bytes it has now; companions adds an owned slot's companion file.
func prepareFileDelete(path string, companions bool, fences []string, files namedSaveFileOps, check func(namedSaveTarget) error, profiles ...*runtimeProfileAccess) (func() error, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	raw, err := ReadSaveFile(path)
	if err != nil {
		return nil, err
	}
	identity, err := resolveSaveDirectory(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	targets := []namedSaveTarget{{path: path, before: info, oldHash: sha256.Sum256(raw), old: raw}}
	if check != nil {
		if err := check(targets[0]); err != nil {
			return nil, err
		}
	}
	for _, kind := range allOwnedSlotKinds() {
		if !companions {
			break
		}
		if companion, owned := kind.deleteCompanion(path, raw); owned {
			targets = append(targets, companion)
			break
		}
	}
	return func() error {
		namedSaveMu.Lock()
		defer namedSaveMu.Unlock()
		return deleteNamedSaveSet(identity, targets, fences, files, profiles...)
	}, nil
}

func deleteNamedSaveSet(dir saveDirectoryIdentity, targets []namedSaveTarget, fences []string, files namedSaveFileOps, profiles ...*runtimeProfileAccess) error {
	checkDirectory := func() error {
		for _, path := range []string{dir.path, filepath.Dir(targets[0].path)} {
			current, err := resolveSaveDirectory(path)
			if err != nil || !os.SameFile(dir.info, current.info) {
				return fmt.Errorf("save directory changed before deletion")
			}
			if _, err := namedSaveDirectory(path, fences, profiles...); err != nil {
				return err
			}
		}
		return nil
	}
	if err := checkDirectory(); err != nil {
		return err
	}
	for _, target := range targets {
		if err := checkNamedSaveTarget(target); err != nil {
			return err
		}
	}
	rows := make([]hostfile.File, len(targets))
	for i, target := range targets {
		rows[i] = hostfile.File{Path: target.path, Remove: true, Prior: target.old, Was: target.was()}
	}
	_, err := hostfile.Commit(hostfile.Set{
		Files: rows, Dir: dir.path, DirInfo: dir.info, Temp: namedSaveStage, Sync: true, Ops: files,
		Check:   func(hostfile.Step, int) error { return checkDirectory() },
		Changed: func(i int) error { return changedNamedSave(targets[i]) },
		Words:   hostfile.Words{Restore: "restore %s from %s: %w", RestoreNoCommit: "restore did not commit"},
	})
	return err
}

// LOAD tokens distinguish authored SAVs from read-only install saves even when
// both directories contain the same filename. Deletion uses that same boundary.
func loadDeletePath(dir, token string, fences []string, profiles ...*runtimeProfileAccess) (string, error) {
	name := token
	if local, ok := localOriginalSaveName(token); ok {
		name = local
	} else if IsOriginal(token) {
		return "", fmt.Errorf("the original save is read-only")
	}
	if !savename.Is(name) {
		return "", fmt.Errorf("invalid save name")
	}
	return listedFilePath(dir, name, fences, profiles...)
}

// listedFilePath is the regular file name inside dir, which the fences or the
// profile grant admit.
func listedFilePath(dir, name string, fences []string, profiles ...*runtimeProfileAccess) (string, error) {
	if name == "" || name != filepath.Base(name) {
		return "", fmt.Errorf("invalid save name")
	}
	root, err := namedSaveDirectory(dir, fences, profiles...)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !hostfile.IsFile(info) {
		return "", fmt.Errorf("save is not a regular file")
	}
	return path, nil
}
