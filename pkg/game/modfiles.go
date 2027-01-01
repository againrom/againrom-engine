package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"againrom/pkg/audio"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

// modFiles is the one boundary through which a front end's mods reach the
// files the game reads out of the install's archives. It is this front end's
// own container filesystem and the sound archive's: every file a mod serves
// at an install path is an entry on it, and every reader of the archives reads
// through it. The install files mods carry, the pictures of mod items, the
// body choice and the maps and texts of mod missions are its entries.
//
// Entries are decided in mod order: an entry for a path another mod serves
// goes to the mod that loads after the other, and the pair is an override;
// when neither mod loads after the other the entry is refused.
type modFiles struct {
	fs, sounds *vfs.FS
	order      mod.Precedence
	owners     map[string]modFileEntry
	dense      map[string]modFileEntry // the dense pictures, which cover no path
	whole      bool                    // decode every frame of a dense sheet at its check
	overrides  []string
}

// modFileEntry is one file served at an install path. mod and file name the
// mod and the file in it that serve it; mod is empty for a file the mods'
// tables compose together, which no other entry shares. An entry with dense
// stands beside the file of its path and is drawn where the map is composed
// at a density above 1.
type modFileEntry struct {
	mod, file, address string
	read               func() ([]byte, error)
	dense              *densePicture
}

// newModFileLayer is the one builder of a layer: entries go to archives'
// containers, and sfx/ entries to sounds when it is not nil, in the mod order.
func newModFileLayer(archives *Archives, order mod.Precedence, sounds *vfs.FS) *modFiles {
	return &modFiles{fs: archives.Containers, sounds: sounds, order: order, owners: map[string]modFileEntry{}}
}

// modFileLayer is the front end's boundary, made on first use from order and
// sounds: the archives become this front end's own copy, whose containers fork
// the shared ones, since the archives are shared by every front end over the
// install. A layer already made keeps its order and sounds.
func (f *FrontEnd) modFileLayer(order mod.Precedence, sounds *vfs.FS) *modFiles {
	f.Archives = layeredArchives(f.Archives, order, sounds)
	return f.Archives.mods
}

// layeredArchives is a, or when it has no layer yet its own copy whose
// containers fork a's and carry a new layer.
func layeredArchives(a *Archives, order mod.Precedence, sounds *vfs.FS) *Archives {
	if a.mods != nil {
		return a
	}
	own := *a
	own.Containers = a.Containers.Fork()
	own.mods = newModFileLayer(&own, order, sounds)
	return &own
}

// ModFileOverrides are the lines naming each install path a later mod serves
// over an earlier one.
func (f *FrontEnd) ModFileOverrides() []string {
	if f == nil || f.Archives == nil || f.Archives.mods == nil {
		return nil
	}
	return slices.Clone(f.Archives.mods.overrides)
}

// serve puts e on the boundary under the mod order. A later file of the
// install's size hides an earlier dense one; an earlier such file stays under
// a later dense one.
func (b *modFiles) serve(e modFileEntry) error {
	key := mod.FoldAddress(e.address)
	for _, held := range []map[string]modFileEntry{b.owners, b.dense} {
		prior, ok := held[key]
		if !ok || prior.mod == "" || e.mod == "" || prior.mod == e.mod {
			continue
		}
		switch {
		case b.order.After(e.mod, prior.mod):
			if prior.dense != nil {
				delete(b.dense, key)
				b.fs.SetBeside(e.address, nil)
			}
			b.overrides = append(b.overrides, fmt.Sprintf("install file %s: mod %q (%s) overrides mod %q (%s)", e.address, e.mod, e.file, prior.mod, prior.file))
		case b.order.After(prior.mod, e.mod):
			b.overrides = append(b.overrides, fmt.Sprintf("install file %s: mod %q (%s) overrides mod %q (%s)", e.address, prior.mod, prior.file, e.mod, e.file))
			if e.dense != nil || prior.dense == nil {
				return nil
			}
		default:
			return mod.Source{Mod: e.mod, File: e.file}.Errorf("install file %s is served by mod %q (%s) and by mod %q, and neither loads after the other: add load-after to one of them",
				e.address, prior.mod, prior.file, e.mod)
		}
	}
	if e.dense != nil {
		if b.dense == nil {
			b.dense = map[string]modFileEntry{}
		}
		b.dense[key] = e
		b.fs.SetBeside(e.address, e.dense)
		return nil
	}
	b.owners[key] = e
	target := b.fs
	if b.sounds != nil && strings.HasPrefix(key, sfxPrefix) {
		target = b.sounds
	}
	target.Overlay(e.address, e.read)
	return nil
}

// serveBytes serves a copy of data at address for mod's file.
func (b *modFiles) serveBytes(modID, file, address string, data []byte) error {
	return b.serve(modFileEntry{mod: modID, file: file, address: address, read: func() ([]byte, error) { return slices.Clone(data), nil }})
}

// modSource returns the mod and the file that serve the install path address,
// when a mod serves it.
func (b *modFiles) modSource(address string) (modID, file string, ok bool) {
	if b == nil {
		return "", "", false
	}
	e, ok := b.owners[mod.FoldAddress(address)]
	if !ok || e.mod == "" {
		return "", "", false
	}
	return e.mod, e.file, true
}

// modSource returns the mod and the file that serve the install path address
// through a's layer, when a mod serves it.
func modSource(a *Archives, address string) (modID, file string, ok bool) {
	if a == nil {
		return "", "", false
	}
	return a.mods.modSource(address)
}

// serveInstallFiles checks each install file the mods carry against the
// install of a and serves it: a file the install holds by the row of its kind
// (modFileKinds), a file it does not hold by the row of the family of new
// files its kind and path fall in (modNewFiles). A file the game cannot use
// is refused, naming the mod, the file and the reason. A picture of a mod with
// a density above 1 is of a dense kind and in the install, or is refused.
func (b *modFiles) serveInstallFiles(a *Archives, files []mod.InstallFile) error {
	c := modFileCheck{selector: LanguageSelector(a.Containers), code: InstallTextCode(a.Containers, a.Game().Edition()), whole: b.whole}
	// A later mask needs the install's indices even if an earlier mod replaces it.
	pictures := make(map[*vfs.FS]*vfs.FS)
	packed := make(map[int][]byte)
	for i, file := range files {
		installed, err := b.installed(file, pictures)
		if file.Folder() {
			if errors.Is(err, fs.ErrNotExist) {
				return file.Refusal(words.Refuse("editor.files.err.nosheet", file.Address))
			}
			if err != nil {
				return file.Refusal(words.Refuse("editor.files.err.installsheet", err))
			}
			if packed[i] == nil {
				if err := packSheetFolders(files, i, installed, func(address string) ([]byte, error) {
					return b.installed(mod.InstallFile{Address: address, Kind: mod.FilePicture}, pictures)
				}, packed); err != nil {
					return err
				}
			}
			body := packed[i]
			file.Bytes, file.Read = body, func() ([]byte, error) { return body, nil }
		}
		c.installed = installed
		if file.Kind == mod.FilePicture && file.Density > 1 && (err == nil || errors.Is(err, fs.ErrNotExist)) {
			kind := denseKindOf(file.Address)
			if err != nil || kind == nil {
				return file.Refusal(words.Refuse("editor.files.err.densekind", file.Density))
			}
			p, err := newDensePicture(kind, c, file)
			if err != nil {
				return file.Refusal(err)
			}
			if err := b.serve(modFileEntry{mod: file.Mod, file: file.File, address: file.Address, dense: p}); err != nil {
				return err
			}
			continue
		}
		var check func(modFileCheck, mod.InstallFile) ([]byte, error)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			i := slices.IndexFunc(modNewFiles, func(r modNewFileRow) bool { return r.kind == file.Kind && r.admits(file.Address) })
			if i >= 0 {
				check = modNewFiles[i].check
				break
			}
			return file.Errorf("the install holds no file %s; a mod shadows a file the archives %s hold, and may add a numbered mission page, offer dialogue or terrain strip of a group it adds (%s), or a dialogue voice under %s", file.Address, strings.Join(shadowedArchives(), ", "), terrain.GroupStripPath(mod.FirstModTerrainGroup, 0), mod.VoiceFolder)
		case err != nil:
			return file.Errorf("the install's file %s: %v", file.Address, err)
		default:
			check = modFileKindCheck(file.Kind)
		}
		body, err := check(c, file)
		if err != nil {
			return file.Refusal(err)
		}
		if err := b.serveBytes(file.Mod, file.File, file.Address, body); err != nil {
			return err
		}
	}
	return nil
}

// modFileCheck is what a mod's install file is checked against: the
// install's text selector and code, and the install's own file of the same
// path. whole decodes every frame of a dense sheet.
type modFileCheck struct {
	selector  int
	code      TextCode
	installed []byte
	whole     bool
}

// modFileKindRow is the check an install file of kind meets before it
// shadows the install's: the bytes it serves, or why the game cannot use it.
type modFileKindRow struct {
	kind  mod.FileKind
	check func(modFileCheck, mod.InstallFile) ([]byte, error)
}

// modFileKinds are the kinds of install file a mod may shadow.
var modFileKinds = []modFileKindRow{
	{kind: mod.FilePicture, check: checkModPicture},
	{kind: mod.FileSound, check: func(_ modFileCheck, f mod.InstallFile) ([]byte, error) { return f.Bytes, modSoundError(f.Bytes) }},
	{kind: mod.FileText, check: modTextCheck},
	{kind: mod.FileRegistry, check: modRegistryCheck},
}

// modFileKindCheck is the check of kind's row; a kind with no row is refused.
func modFileKindCheck(kind mod.FileKind) func(modFileCheck, mod.InstallFile) ([]byte, error) {
	if i := slices.IndexFunc(modFileKinds, func(r modFileKindRow) bool { return r.kind == kind }); i >= 0 {
		return modFileKinds[i].check
	}
	return func(modFileCheck, mod.InstallFile) ([]byte, error) {
		return nil, fmt.Errorf("the game takes no install file of kind %q", kind)
	}
}

// modNewFileRow is a family of install paths a mod may add a file at that
// the install does not hold: the kind and paths it admits, and the check the
// new file meets.
type modNewFileRow struct {
	kind   mod.FileKind
	admits func(address string) bool
	check  func(modFileCheck, mod.InstallFile) ([]byte, error)
}

// modNewFiles are the families of new install files. A campaign text leaf
// is a text like any other. A strip of a tile group past the install's is
// held to the loader's strip rule, not to an installed picture. A new sound
// of the voice folder is read only as a page's voice; checkDialogueVoices
// holds it to the sound check there.
var modNewFiles = []modNewFileRow{
	{kind: mod.FileText, admits: isCampaignTextLeaf, check: modTextCheck},
	{kind: mod.FilePicture, admits: func(address string) bool {
		_, _, strip := terrain.ModGroupStrip(mod.FoldAddress(address))
		return strip
	}, check: modStripCheck},
	{kind: mod.FileSound, admits: mod.IsVoiceFile, check: func(_ modFileCheck, f mod.InstallFile) ([]byte, error) { return f.Bytes, nil }},
}

// modTextCheck serves a text in the install's own bytes, refusing a rune
// the install's alphabet lacks.
func modTextCheck(c modFileCheck, f mod.InstallFile) ([]byte, error) {
	var err error
	if r, dropped := ModTextDropped(f.Bytes, c.selector); dropped {
		err = fmt.Errorf("the install's alphabet has no %q (%U)", r, r)
	}
	body := c.code.modTextFile(modLineEnds(f.Bytes), c.selector)
	body = c.modTextKeepInstalled(body)
	for _, d := range worldMapDescriptions {
		if d.Text != nil && mod.FoldAddress(d.Text.Source) == mod.FoldAddress(f.Address) {
			merged, refused := withTextSections(string(c.installed), string(body))
			body, err = []byte(merged), errors.Join(err, refused)
		}
	}
	return body, err
}

// modTextKeepInstalled serves each line body shares with the installed file
// in the bytes the install holds, since the mod text encoding loses some
// (0x92 comes back as 0x27); an ambiguous line is left to the author's bytes.
func (c modFileCheck) modTextKeepInstalled(body []byte) []byte {
	installed := bytes.SplitAfter(c.installed, []byte("\n"))
	kept := map[string][]byte{}
	for _, line := range installed {
		u, ok := c.code.modTextDecoded(line, c.selector)
		asMod := c.code.modTextFile(modLineEnds(u), c.selector)
		if ok && !bytes.Equal(asMod, line) {
			kept[string(asMod)] = line
		}
	}
	if len(kept) == 0 {
		return body
	}
	for _, line := range installed {
		delete(kept, string(line))
	}
	lines := bytes.SplitAfter(body, []byte("\n"))
	for i, line := range lines {
		if orig, ok := kept[string(line)]; ok {
			lines[i] = orig
		}
	}
	return bytes.Join(lines, nil)
}

// modStripCheck holds a new terrain strip to the tile loader's strip rule.
func modStripCheck(_ modFileCheck, f mod.InstallFile) ([]byte, error) {
	body, _, err := readModStrip(f)
	return body, err
}

func readModStrip(f mod.InstallFile) ([]byte, *terrain.Strip, error) {
	body, err := stripPictureRule.installBytes(f)
	var strip *terrain.Strip
	if err == nil {
		strip, err = terrain.ReadStrip(body)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("the terrain strip %s is not one the tile loader reads (an 8-bit BMP or opaque PNG with at most 256 colours, %d px wide, 1 to %d cells of %d px): %v",
			f.Address, terrain.CellSize, terrain.MaxStripFrames, terrain.CellSize, err)
	}
	return body, strip, nil
}

// modRegistryRow is a registry a mod may replace: its folded install path
// and the read the game gives it.
type modRegistryRow struct {
	folded string
	read   func([]byte) error
}

// modRegistries are the map registry and the campaign registries.
var modRegistries = []modRegistryRow{
	{folded: terrainCostsAddress, read: func(b []byte) error { _, err := data.OriginalMapRegistry(b); return err }},
	{folded: mod.FoldAddress(ScenarioRegistry), read: parseModRegistry},
	{folded: mod.FoldAddress(globalMapRegistry), read: parseModRegistry},
	{folded: mod.FoldAddress(NPCRegistry), read: parseModRegistry},
}

func parseModRegistry(b []byte) error { _, err := reg.Parse(b); return err }

// modRegistryCheck serves a registry the game can read at its path.
func modRegistryCheck(_ modFileCheck, f mod.InstallFile) ([]byte, error) {
	folded := mod.FoldAddress(f.Address)
	i := slices.IndexFunc(modRegistries, func(r modRegistryRow) bool { return r.folded == folded })
	if i < 0 {
		return nil, fmt.Errorf("the game reads the map registry at %s and the campaign registries at %s, %s and %s only",
			terrainCostsAddress, ScenarioRegistry, globalMapRegistry, NPCRegistry)
	}
	if err := modRegistries[i].read(f.Bytes); err != nil {
		return nil, fmt.Errorf("the game cannot read this registry: %v", err)
	}
	return f.Bytes, nil
}

// modSoundError is the one sound check of a mod's sound: nil when the sound
// loader decodes it.
func modSoundError(b []byte) error {
	if _, err := audio.DecodeWAV(b, audio.DeviceRate); err != nil {
		return fmt.Errorf("the game cannot decode this sound: %v", err)
	}
	return nil
}

// checkDialogueVoices refuses a page of m's dialogues whose voice names no
// sound m's mod serves, or one the sound check refuses, naming the dialogue
// file, the page's line and its node.
func (b *modFiles) checkDialogueVoices(m mod.Mission) error {
	folder := mod.MissionPlace{Map: m.Map}.Dialogs()
	for _, name := range slices.Sorted(maps.Keys(m.DialogueFiles)) {
		d, err := mod.ParseDialogue(folder+"/"+name+".toml", m.DialogueFiles[name])
		if err != nil {
			return itemFileError(m.Mod, m.File, m.Line, "%v", err)
		}
		if err := b.checkPageVoices(m.Mod, d); err != nil {
			return err
		}
	}
	return nil
}

func (b *modFiles) checkPageVoices(id string, d mod.Dialogue) error {
	for _, n := range d.Nodes {
		if n.Voice == "" {
			continue
		}
		bad := func(format string, args ...any) error {
			return itemFileError(id, d.File, n.Line, "node %d: voice %s %s", n.ID, n.Voice, fmt.Sprintf(format, args...))
		}
		var e modFileEntry
		held := false
		if b != nil {
			e, held = b.owners[mod.FoldAddress(n.Voice)]
		}
		if !held || e.mod != id {
			return bad("names no sound mod %q carries under %s/ on this install", id, mod.FilesDir)
		}
		raw, err := e.read()
		if err == nil {
			err = modSoundError(raw)
		}
		if err != nil {
			return bad("names %s: %v", e.file, err)
		}
	}
	return nil
}

func isCampaignTextLeaf(address string) bool {
	if isTavernTalkLeaf(address) {
		return true
	}
	folded := mod.FoldAddress(address)
	missionPath := func(row *textSource, address string) bool {
		n, ok := row.numbersIn(address, 1)
		return ok && n[0] > 0 && n[0] <= 65535 && row.at(n...).path == address
	}
	for _, row := range townBuildingTalkSource {
		if missionPath(row, folded) {
			return true
		}
	}
	if missionPath(missionTextSource, folded) {
		return true
	}
	dir, leaf := path.Split(folded)
	return missionPath(missionPageDirSource, dir) && missionPageName(leaf)
}

// isTavernTalkLeaf reports whether address is a tavern talk text's path as
// TownNPCTextPath forms it, case folded.
func isTavernTalkLeaf(address string) bool {
	folded := mod.FoldAddress(address)
	n, ok := innNPCTextSource.numbersIn(folded, 2)
	if !ok {
		return false
	}
	path, ok := TownNPCTextPath(n[0], n[1])
	return ok && mod.FoldAddress(path) == folded
}

// installed reads the archive that serves file.
func (b *modFiles) installed(file mod.InstallFile, pictures map[*vfs.FS]*vfs.FS) ([]byte, error) {
	src := b.fs
	if strings.HasPrefix(mod.FoldAddress(file.Address), sfxPrefix) {
		src = b.sounds
	}
	if src == nil {
		return nil, fs.ErrNotExist
	}
	if file.Kind == mod.FilePicture {
		if pictures[src] == nil {
			pictures[src] = src.Fork()
		}
		src = pictures[src]
	}
	return src.ReadFile(file.Address)
}

// shadowedArchives names the archives a mod's install file may shadow.
func shadowedArchives() []string {
	var out []string
	for _, name := range append(RequiredArchives(), SfxArchive) {
		out = append(out, strings.TrimSuffix(name, ".res"))
	}
	return out
}

// installedPicture is the install's own picture of c and its bits per pixel.
func installedPicture(c modFileCheck) (image.Image, int, error) {
	bits := bmpDepth(c.installed)
	pic, err := decodeModPicture(c.installed, modPictureRule{format: pictureBMP, bmpBits: bits})
	if err != nil {
		return nil, 0, fmt.Errorf("the install's picture at this path is not one the game decodes (%v)", err)
	}
	return pic, bits, nil
}

func checkModBitmap(c modFileCheck, f mod.InstallFile) ([]byte, error) {
	want, bits, err := installedPicture(c)
	if err != nil {
		return nil, err
	}
	body, err := replacementPictureRule(want, bits, f.Address).installBytes(f)
	if err != nil {
		var size *wrongPictureSize
		if errors.As(err, &size) {
			return nil, err
		}
		return nil, fmt.Errorf("the game cannot decode this picture as the install's %d-bit picture: %v", bits, err)
	}
	return body, nil
}
