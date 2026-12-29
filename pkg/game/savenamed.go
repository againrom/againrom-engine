package game

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"againrom/pkg/base"
	"againrom/pkg/hostfile"
	"againrom/pkg/namefold"
	"againrom/pkg/savename"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

type namedSavePayload struct {
	ext  string
	data []byte
}

type namedSaveTarget struct {
	path    string
	data    []byte
	remove  bool
	before  os.FileInfo
	oldHash [32]byte
	old     []byte
}

// namedSaveFileOps is the host-file transaction's file seam.
type namedSaveFileOps = hostfile.Ops

type osNamedSaveFiles struct{ hostfile.OS }

var namedSaveMu sync.Mutex

// validatedSaveName is a validated basename with one optional format suffix
// removed. Keeping it distinct prevents a later layer from stripping again.
type validatedSaveName string

// saveNameLimit is the longest base name of a save in bytes: a cleaned label
// and the number of a taken one (saveFileBase, secondSaveSlot).
const saveNameLimit = saveFileBaseLimit + len(" 9999")

// saveNameForbidden are the characters no host admits in a file name.
const saveNameForbidden = `<>:"/\|?*`

func namedSaveBase(name string) (validatedSaveName, error) {
	ext := filepath.Ext(name)
	if namefold.HostEqual(ext, ".ags") || savename.Is(name) {
		name = name[:len(name)-len(ext)]
	}
	if name == "" || name != strings.TrimSpace(name) || strings.HasSuffix(name, ".") || len(name) > saveNameLimit ||
		strings.ContainsAny(name, saveNameForbidden) || name == "." || name == ".." {
		return "", words.Refuse("save.refused.bad_name")
	}
	for _, r := range name {
		if r < 32 {
			return "", words.Refuse("save.refused.control_char")
		}
	}
	if namefold.WindowsReserved(name) {
		return "", words.Refuse("save.refused.reserved_name")
	}
	return validatedSaveName(name), nil
}

func namedSaveDirectory(path string, fences []string, profiles ...*runtimeProfileAccess) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", words.Refuse("save.refused.choose_dir")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// A profile grant admits the path for every fence alike. Otherwise each
	// fence is checked, and even callers without a configured fence retain
	// the archive census, which runs once for all of them.
	if len(profiles) != 0 {
		allowed, err := profiles[0].allows(abs)
		if err != nil {
			return "", err
		}
		if allowed {
			return filepath.Clean(abs), nil
		}
	}
	if err := refuseOriginalWriteTargets(abs, fences); err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// listSaveDirectory is the save page's list: game g's saves in path by bare
// file name, and the folders in it.
func listSaveDirectory(path string, fences []string, selector int, g base.Game, listed map[string]saveFacts, profiles ...*runtimeProfileAccess) (ui.SaveDirectory, error) {
	dir, err := namedSaveDirectory(path, fences, profiles...)
	if err != nil {
		return ui.SaveDirectory{}, err
	}
	out := ui.SaveDirectory{Path: dir}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			out.Directories = append(out.Directories, entry.Name())
		}
	}
	scan := gameScan(dir, g)
	scan.listed = listed
	out.Entries = ownSaveRows(g, gameSaves(scan, selector), func(name string) string { return name })
	return out, nil
}

func (t namedSaveTarget) checkRow(g base.Game, listed map[string]saveFacts) error {
	if errors.Is(listedSave(t.old, g), errOtherGame) {
		forgetSaveFacts(t.path)
		return words.Refuse("load.failure.other_game")
	}
	// For an unread save, only the file identity, size and write time are known.
	if row, ok := listed[t.path]; ok {
		if row.state.Present && row.state != *t.was() || !row.state.Present && !row.matches(t.before) {
			forgetSaveFacts(t.path)
			return words.Refuse("save.refused.changed")
		}
	}
	return nil
}

// prepareNamedSave captures exact targets and bytes without writing. A
// changed target invalidates confirmation, including a corrupt existing file
// that does not appear in SaveStore.List. The old automatic writer is separate.
func prepareNamedSave(directory string, base validatedSaveName, payloads []namedSavePayload, fences []string, files namedSaveFileOps, profiles ...*runtimeProfileAccess) (ui.PreparedSave, error) {
	return prepareOwnedNamedSave(directory, base, payloads, "", fences, files, nil, profiles...)
}

func prepareOwnedNamedSave(directory string, base validatedSaveName, payloads []namedSavePayload, retire string, fences []string, files namedSaveFileOps, validate func([]namedSaveTarget) ([]namedSavePayload, error), profiles ...*runtimeProfileAccess) (ui.PreparedSave, error) {
	var out ui.PreparedSave
	if base == "" {
		return out, fmt.Errorf("save name has not been prepared")
	}
	dir, err := namedSaveDirectory(directory, fences, profiles...)
	if err != nil {
		return out, err
	}
	resolved, err := resolvePathForSaveSafety(dir)
	if err != nil {
		return out, err
	}
	ancestor := dir
	var ancestorInfo os.FileInfo
	for {
		ancestorInfo, err = os.Stat(ancestor)
		if err == nil {
			if !ancestorInfo.IsDir() {
				return out, fmt.Errorf("save directory has a non-directory parent")
			}
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(ancestor) == ancestor {
			return out, saveDiskError(err, savedFolder(dir))
		}
		ancestor = filepath.Dir(ancestor)
	}
	if len(payloads) == 0 || len(payloads) > 3 {
		return out, fmt.Errorf("invalid named save payload count")
	}
	targets := make([]namedSaveTarget, 0, len(payloads))
	seen := make(map[string]bool)
	for _, payload := range payloads {
		valid := payload.ext == ".ags" || savename.Is(payload.ext) || payload.ext == timedSlots.ownerExt || payload.ext == quickSlots.ownerExt
		if !valid || filepath.Ext(payload.ext) != payload.ext || seen[payload.ext] || len(payload.data) == 0 {
			return out, fmt.Errorf("invalid named save payload")
		}
		seen[payload.ext] = true
		path := filepath.Join(dir, string(base)+payload.ext)
		targets = append(targets, namedSaveTarget{path: path, data: bytes.Clone(payload.data)})
		out.Paths = append(out.Paths, path)
	}
	// Retire the old file last so a failed removal rolls back the new one.
	if retire != "" {
		if filepath.Base(retire) != retire || !savename.Is(retire) {
			return out, fmt.Errorf("invalid replaced save name")
		}
		old := filepath.Join(dir, retire)
		for _, path := range out.Paths {
			if sameSaveName(path, old) {
				return out, fmt.Errorf("duplicate save target: %s", path)
			}
		}
		targets = append(targets, namedSaveTarget{path: old, remove: true})
	}
	for i := range targets {
		target := &targets[i]
		target.before, err = os.Lstat(target.path)
		if err == nil {
			if !hostfile.IsFile(target.before) {
				return out, words.Refuse("save.unread", filepath.Base(target.path))
			}
			target.old, err = ReadSaveFile(target.path)
			if err != nil {
				name := filepath.Base(target.path)
				var refusal *words.Refusal
				if err = saveDiskError(err, name); !errors.As(err, &refusal) {
					err = fmt.Errorf("%w: %w", words.Refuse("save.unread", name), err)
				}
				return out, err
			}
			target.oldHash = sha256.Sum256(target.old)
			out.Existing = append(out.Existing, target.path)
		} else if !os.IsNotExist(err) {
			return out, saveDiskError(err, filepath.Base(target.path))
		} else if target.remove {
			targets = targets[:i]
		}
	}
	written := targets[:len(payloads)]
	if validate != nil {
		keep, err := validate(targets)
		if err != nil {
			return out, err
		}
		if len(keep) != 0 {
			free := freeSaveBase(dir, string(base), nil)
			if free == "" {
				return out, fmt.Errorf("no free name for a copy of %s", base)
			}
			copies := make([]namedSaveTarget, 0, len(keep)+len(targets))
			for _, p := range keep {
				copies = append(copies, namedSaveTarget{path: filepath.Join(dir, free+p.ext), data: p.data})
			}
			targets = append(copies, targets...)
		}
	}
	if files == nil {
		files = osNamedSaveFiles{}
	}
	used := false
	out.Commit = func(overwrite bool) ([]string, error) {
		namedSaveMu.Lock()
		defer namedSaveMu.Unlock()
		if used {
			return nil, fmt.Errorf("save request already committed; prepare a new request")
		}
		for _, target := range targets {
			if target.before != nil && !overwrite {
				return nil, fmt.Errorf("confirm replacement of %s", target.path)
			}
		}
		if _, err := namedSaveDirectory(dir, fences, profiles...); err != nil {
			return nil, err
		}
		nowPath, err := resolvePathForSaveSafety(dir)
		if err != nil || !sameSaveName(resolved, nowPath) {
			return nil, fmt.Errorf("save directory changed after preparation")
		}
		info, err := os.Stat(ancestor)
		if err != nil || !os.SameFile(ancestorInfo, info) {
			return nil, fmt.Errorf("save directory parent changed after preparation")
		}
		for _, target := range targets {
			if err := checkNamedSaveTarget(target); err != nil {
				return nil, err
			}
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, saveDiskError(err, savedFolder(dir))
		}
		actual, err := resolveSaveDirectory(dir)
		if err != nil {
			return nil, err
		}
		if err := commitNamedSaveSet(actual, targets, fences, files, profiles...); err != nil {
			return nil, saveDiskError(err, filepath.Base(written[0].path))
		}
		used = true
		paths := make([]string, len(payloads))
		for i := range paths {
			paths[i] = written[i].path
		}
		return paths, nil
	}
	return out, nil
}

// was is what preparation read at the target's path.
func (t namedSaveTarget) was() *hostfile.State {
	if t.before == nil {
		return hostfile.NoFile()
	}
	return &hostfile.State{Present: true, Sum: t.oldHash}
}

// changedNamedSave refuses a target that is no longer what preparation read.
func changedNamedSave(target namedSaveTarget) error {
	forgetSaveFacts(target.path)
	if target.before == nil {
		return changedSave("target appeared after preparation: " + target.path)
	}
	return changedSave("target contents changed after confirmation: " + target.path)
}

// changedSave is hostfile.ErrChanged in the words of a named save.
type changedSave string

func (e changedSave) Error() string { return string(e) }
func (changedSave) Unwrap() error   { return hostfile.ErrChanged }

func checkNamedSaveTarget(target namedSaveTarget) error {
	now, err := os.Lstat(target.path)
	if target.before == nil {
		if os.IsNotExist(err) {
			return nil
		}
		return changedNamedSave(target)
	}
	if err != nil || !hostfile.IsFile(now) || !os.SameFile(target.before, now) {
		return changedNamedSave(target)
	}
	raw, err := ReadSaveFile(target.path)
	if err != nil || sha256.Sum256(raw) != target.oldHash {
		return changedNamedSave(target)
	}
	return nil
}

// namedSaveStage is the staging pattern of a named save set's files and
// backups.
const namedSaveStage = ".save-dialog-*"

func namedSaveStageFile(name string) bool {
	suffix, ok := strings.CutPrefix(name, strings.TrimSuffix(namedSaveStage, "*"))
	return ok && suffix != "" && strings.Trim(suffix, "0123456789") == ""
}

// commitNamedSaveSet publishes targets as one host-file set. Both payloads
// and replacement backups are durable before either final path changes. A
// publication error restores every changed path before returning.
func commitNamedSaveSet(dir saveDirectoryIdentity, targets []namedSaveTarget, fences []string, files namedSaveFileOps, profiles ...*runtimeProfileAccess) error {
	rows := make([]hostfile.File, len(targets))
	for i, target := range targets {
		rows[i] = hostfile.File{Path: target.path, Data: target.data, Overwrite: hostfile.Backup, Seen: hostfile.SeenAbsent, Prior: target.old, Was: target.was(), Remove: target.remove}
		if target.before != nil {
			rows[i].Seen = hostfile.SeenPresent
		}
	}
	_, err := commitSaveRow(dir, saveWriteRow{
		files: rows, temp: namedSaveStage, ops: files,
		fence: func(current saveDirectoryIdentity, i int) error {
			_, err := namedSaveDirectory(current.path, fences, profiles...)
			return err
		},
		changed: func(i int) error { return changedNamedSave(targets[i]) },
		words: hostfile.Words{
			Stage:       "prepare save files: %w",
			StageBackup: "prepare overwrite backup: %w",
			Publish:     "publish %s: %w",
			NoCommit:    "save publication did not commit",
			Restore:     "restore %s from %s: %w",
		},
	})
	return err
}
