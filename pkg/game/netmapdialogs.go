package game

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// The bounds of the dialogue files that go with a map to a joined player: one
// file, and all of them.
const (
	netDialogueLimit  = 1 << 18
	netDialoguesLimit = 1 << 20
)

// netMapFiles is a map file with the dialogue files it raises, by name. Both go to
// the joined player as one run of bytes with one sum, so a player who has the
// map with other dialogues, or none, is sent both.
type netMapFiles struct {
	data    []byte
	dialogs map[string][]byte
}

func (f netMapFiles) whole() []byte {
	if len(f.dialogs) == 0 {
		return f.data
	}
	b, _ := json.Marshal(f.dialogs) // by name in byte order; bytes always encode
	return slices.Concat(f.data, b)
}

// splitMapFiles is whole again as a map of size bytes and its dialogues. An
// error is dialogues that break a rule; the map is then without them.
func splitMapFiles(whole []byte, size int) (netMapFiles, error) {
	size = min(max(size, 0), len(whole), netMapLimit)
	f := netMapFiles{data: whole[:size:size]}
	if size == len(whole) {
		return f, nil
	}
	var files map[string][]byte
	if err := json.Unmarshal(whole[size:], &files); err != nil {
		return f, err
	}
	if err := checkDialogues(files, raisedDialogues(f.data)); err != nil {
		return f, err
	}
	f.dialogs = files
	return f, nil
}

func netDialogueName(name string) bool {
	return mod.ValidDialogueName(name) && !namefold.WindowsReserved(name)
}

// checkDialogues refuses files that are not dialogues the map raises, by a plain
// name every system takes, within the bounds.
func checkDialogues(files map[string][]byte, raised []string) error {
	total := 0
	for name, b := range files {
		if !slices.Contains(raised, name) || !netDialogueName(name) {
			return fmt.Errorf("%q is no dialogue file of the map", name)
		}
		if total += len(b); len(b) > netDialogueLimit || total > netDialoguesLimit {
			return fmt.Errorf("dialogue %s: more than %d bytes, or all more than %d", name, netDialogueLimit, netDialoguesLimit)
		}
		if _, err := mod.ParseDialogue(name+".toml", b); err != nil {
			return err
		}
	}
	return nil
}

// raisedDialogues names the interactive dialogues the script of a map raises, by
// either game's reading of an unset parameter type.
func raisedDialogues(data []byte) (names []string) {
	m, err := alm.OpenFormat(data, alm.FormatOf(data))
	if err != nil {
		return nil
	}
	sc, err := m.Script()
	if err != nil || !sc.Extended {
		return nil
	}
	for _, a := range sc.Actions {
		if a.InteractiveMessage() && !slices.Contains(names, a.Label) {
			names = append(names, a.Label)
		}
	}
	return names
}

// withDialogues is the map data at source with the dialogues src holds beside
// it. A file that is missing or no dialogue is left out, as the game shows none;
// a folder that breaks another rule leaves the map without dialogues.
func withDialogues(data []byte, source string, src entrySource) netMapFiles {
	files, raised := map[string][]byte{}, raisedDialogues(data)
	for _, name := range raised {
		if !netDialogueName(name) {
			tellDialogueLoss(source, fmt.Sprintf("dialogue %q", name), "invalid or reserved file name")
			continue
		}
		b, err := src.ReadFile(mod.MissionPlace{Map: source}.Dialogs() + "/" + name + ".toml")
		if err != nil {
			continue
		}
		if _, err := mod.ParseDialogue(name+".toml", b); err == nil {
			files[name] = b
		}
	}
	if err := checkDialogues(files, raised); err != nil {
		tellNoDialogues(source, err)
		files = nil
	}
	return netMapFiles{data: data, dialogs: files}
}

func tellNoDialogues(source string, err error) {
	tellDialogueLoss(source, "its dialogues", err.Error())
}

func tellDialogueLoss(source, missing, reason string) {
	fmt.Fprintf(os.Stderr, "network game: the map %q goes without %s: %s\n", source, missing, reason)
}

// looseFiles is looseMap with the dialogues beside it.
func (in *InstallResources) looseFiles(source string) (netMapFiles, error) {
	b, err := in.looseMap(source)
	if err != nil {
		return netMapFiles{}, err
	}
	src := entrySource(in.Archives.Loose)
	if i := slices.IndexFunc(in.Maps, func(e MapEntry) bool { return e.received != nil && e.Source == source }); i >= 0 {
		src = in.Maps[i].received
	}
	return withDialogues(b, source, src), nil
}

// sentMap is the host's map as it goes out: the map's bytes, size of them, and
// its dialogues.
type sentMap struct {
	source    string
	sum       uint32
	whole     []byte
	size      int
	computers []string
}

// entry is the map as it goes out, for the host's own start, so all play the same
// bytes whatever became of the file; nil where these are not source with sum.
func (s sentMap) entry(source string, sum uint32) *MapEntry {
	if s.source != source || s.sum != sum || len(s.whole) == 0 {
		return nil
	}
	files, _ := splitMapFiles(s.whole, s.size)
	e, err := receivedEntry(source, files, sum)
	if err != nil {
		return nil
	}
	return &e
}

// ReadFile is the dialogue file named, whatever folder name gives: a received
// map's dialogues are its own.
func (m *receivedMap) ReadFile(name string) ([]byte, error) {
	files := m.files
	if m.path != "" {
		var err error
		if files, err = readKeptMap(m.path, m.sum); err != nil {
			return nil, err
		}
	}
	if b, ok := files.dialogs[strings.TrimSuffix(path.Base(name), ".toml")]; ok {
		return b, nil
	}
	return nil, fmt.Errorf("%s: %w", name, os.ErrNotExist)
}

// keptDialogues reads the dialogue files beside a kept map.
type keptDialogues struct{}

func (keptDialogues) ReadFile(name string) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !hostfile.IsFile(info) || info.Size() > netDialogueLimit {
		return nil, fmt.Errorf("%s is no kept dialogue", name)
	}
	return os.ReadFile(name)
}

// keptDialogueFolder is the folder of the dialogues beside the kept map at file,
// when it is a folder of its own and no link.
func keptDialogueFolder(file string) (string, bool) {
	dir := mod.MissionPlace{Map: file}.Dialogs()
	info, err := os.Lstat(dir)
	return dir, err == nil && info.IsDir()
}

// newDialogueFolder makes the folder of files' dialogues beside the kept map at
// file, and reports whether they are still to be written. A folder that is there
// already is never written to: it must hold the same dialogues.
func newDialogueFolder(file string, files netMapFiles) (bool, error) {
	if len(files.dialogs) == 0 {
		return false, nil
	}
	dir, found := keptDialogueFolder(file)
	if !found {
		return true, os.Mkdir(dir, 0o700)
	}
	if held := withDialogues(files.data, file, keptDialogues{}); mapFileSum(held.whole()) != mapFileSum(files.whole()) {
		return false, fmt.Errorf("%s holds other dialogues", dir)
	}
	return false, nil
}

// removeKeptMap removes the kept map at file and the dialogues that came with
// it. A file of another name keeps their folder.
func removeKeptMap(file string) {
	var raised []string
	dir, found := keptDialogueFolder(file)
	if found {
		if b, err := os.ReadFile(file); err == nil {
			raised = raisedDialogues(b)
		}
	}
	if os.Remove(file) != nil || !found {
		return
	}
	for _, name := range raised {
		if netDialogueName(name) {
			_ = os.Remove(filepath.Join(dir, name+".toml"))
		}
	}
	_ = os.Remove(dir)
}

// keptDialogueBytes is the size of the dialogues beside the kept map at file.
func keptDialogueBytes(file string) (total int64) {
	dir, found := keptDialogueFolder(file)
	if !found {
		return 0
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && hostfile.IsFile(info) {
			total += info.Size()
		}
	}
	return total
}
