package game

import (
	"encoding/binary"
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
	"againrom/pkg/formats/bmp"
	"againrom/pkg/formats/reg"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/vfs"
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
	overrides  []string
}

// modFileEntry is one file served at an install path. mod and file name the
// mod and the file in it that serve it; mod is empty for a file the mods'
// tables compose together, which no other entry shares.
type modFileEntry struct {
	mod, file, address string
	read               func() ([]byte, error)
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

// serve puts e on the boundary under the mod order.
func (b *modFiles) serve(e modFileEntry) error {
	key := mod.FoldAddress(e.address)
	if prior, ok := b.owners[key]; ok && prior.mod != "" && e.mod != "" && prior.mod != e.mod {
		switch {
		case b.order.After(e.mod, prior.mod):
			b.overrides = append(b.overrides, fmt.Sprintf("install file %s: mod %q (%s) overrides mod %q (%s)", e.address, e.mod, e.file, prior.mod, prior.file))
		case b.order.After(prior.mod, e.mod):
			b.overrides = append(b.overrides, fmt.Sprintf("install file %s: mod %q (%s) overrides mod %q (%s)", e.address, prior.mod, prior.file, e.mod, e.file))
			return nil
		default:
			return mod.Source{Mod: e.mod, File: e.file}.Errorf("install file %s is served by mod %q (%s) and by mod %q, and neither loads after the other: add load-after to one of them",
				e.address, prior.mod, prior.file, e.mod)
		}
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
// install of a and serves it: a picture as it stands, a sound as it stands
// and a text in the install's own bytes. A file the game cannot use is
// refused, naming the mod, the file and the reason.
func (b *modFiles) serveInstallFiles(a *Archives, files []mod.InstallFile) error {
	selector := LanguageSelector(a.Containers)
	code := InstallTextCode(a.Containers, a.Game().Edition())
	for _, file := range files {
		installed, err := b.installed(file.Address)
		if errors.Is(err, fs.ErrNotExist) && file.Kind == mod.FileText && isCampaignTextLeaf(file.Address) {
			err = nil
		}
		if _, _, strip := terrain.ModGroupStrip(mod.FoldAddress(file.Address)); errors.Is(err, fs.ErrNotExist) && file.Kind == mod.FilePicture && strip {
			// A strip of a tile group past the install's is new: it is held
			// to the loader's strip rule, not to an installed picture.
			if _, serr := terrain.ReadStrip(file.Bytes); serr != nil {
				return file.Errorf("the terrain strip %s is not one the tile loader reads (an 8-bit BMP with its own colour table, %d px wide, 1 to %d cells of %d px): %v",
					file.Address, terrain.CellSize, terrain.MaxStripFrames, terrain.CellSize, serr)
			}
			if err := b.serveBytes(file.Mod, file.File, file.Address, file.Bytes); err != nil {
				return err
			}
			continue
		}
		if errors.Is(err, fs.ErrNotExist) && file.Kind == mod.FileSound && mod.IsVoiceFile(file.Address) {
			// A new sound of the voice folder is read only as a page's
			// voice; checkDialogueVoices holds it to the sound check there.
			if err := b.serveBytes(file.Mod, file.File, file.Address, file.Bytes); err != nil {
				return err
			}
			continue
		}
		if errors.Is(err, fs.ErrNotExist) {
			return file.Errorf("the install holds no file %s; a mod shadows a file the archives %s hold, and may add a numbered mission page, offer dialogue or terrain strip of a group it adds (%s), or a dialogue voice under %s", file.Address, strings.Join(shadowedArchives(), ", "), terrain.GroupStripPath(mod.FirstModTerrainGroup, 0), mod.VoiceFolder)
		}
		if err != nil {
			return file.Errorf("the install's file %s: %v", file.Address, err)
		}
		body := file.Bytes
		switch file.Kind {
		case mod.FilePicture:
			err = checkModPicture(installed, body)
		case mod.FileSound:
			err = modSoundError(body)
		case mod.FileText:
			if r, dropped := ModTextDropped(body, selector); dropped {
				err = fmt.Errorf("the install's alphabet has no %q (%U)", r, r)
			}
			body = code.modTextFile(body, selector)
		case mod.FileRegistry:
			switch mod.FoldAddress(file.Address) {
			case terrainCostsAddress:
				if _, rerr := data.OriginalMapRegistry(file.Bytes); rerr != nil {
					err = fmt.Errorf("the game cannot read this registry: %v", rerr)
				}
			case mod.FoldAddress(ScenarioRegistry), mod.FoldAddress(globalMapRegistry), mod.FoldAddress(NPCRegistry):
				if _, rerr := reg.Parse(file.Bytes); rerr != nil {
					err = fmt.Errorf("the game cannot read this registry: %v", rerr)
				}
			default:
				err = fmt.Errorf("the game reads the map registry at %s and the campaign registries at %s, %s and %s only",
					terrainCostsAddress, ScenarioRegistry, globalMapRegistry, NPCRegistry)
			}
		default:
			err = fmt.Errorf("the game takes no install file of kind %q", file.Kind)
		}
		if err != nil {
			return file.Errorf("%v", err)
		}
		if err := b.serveBytes(file.Mod, file.File, file.Address, body); err != nil {
			return err
		}
	}
	return nil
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
		for _, n := range d.Nodes {
			if n.Voice == "" {
				continue
			}
			bad := func(format string, args ...any) error {
				return itemFileError(m.Mod, d.File, n.Line, "node %d: voice %s %s", n.ID, n.Voice, fmt.Sprintf(format, args...))
			}
			var e modFileEntry
			held := false
			if b != nil {
				e, held = b.owners[mod.FoldAddress(n.Voice)]
			}
			if !held || e.mod != m.Mod {
				return bad("names no sound mod %q carries under %s/ on this install", m.Mod, mod.FilesDir)
			}
			raw, err := e.read()
			if err == nil {
				err = modSoundError(raw)
			}
			if err != nil {
				return bad("names %s: %v", e.file, err)
			}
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

// installed is the install's own bytes at address, out of the archives or
// the sound archive.
func (b *modFiles) installed(address string) ([]byte, error) {
	src := b.fs
	if strings.HasPrefix(mod.FoldAddress(address), sfxPrefix) {
		src = b.sounds
	}
	if src == nil {
		return nil, fs.ErrNotExist
	}
	return src.ReadFile(address)
}

// shadowedArchives names the archives a mod's install file may shadow.
func shadowedArchives() []string {
	var out []string
	for _, name := range append(RequiredArchives(), SfxArchive) {
		out = append(out, strings.TrimSuffix(name, ".res"))
	}
	return out
}

// bmpDepth is the bits per pixel a BMP's header states, 0 for bytes too
// short to hold one.
func bmpDepth(b []byte) int {
	if len(b) < 30 {
		return 0
	}
	return int(binary.LittleEndian.Uint16(b[28:]))
}

// decodeModPicture decodes a BMP as the game's decoder for bits per pixel
// reads it.
func decodeModPicture(b []byte, bits int) (image.Image, error) {
	switch bits {
	case bmp.BitsPerPixel:
		pic, err := bmp.DecodeRGBA(b)
		if err != nil {
			return nil, err
		}
		return pic, nil
	case bmp.IndexedBitsPerPixel:
		pic, err := bmp.DecodePaletted(b)
		if err != nil {
			return nil, err
		}
		return pic, nil
	}
	return nil, fmt.Errorf("bmp: %d bits per pixel; the game reads %d or %d", bits, bmp.IndexedBitsPerPixel, bmp.BitsPerPixel)
}

// checkModPicture refuses a picture the game cannot draw in place of the
// install's: one the install's own decoder for that file does not read, or of
// another size, which the screens that draw the picture at fixed places
// cannot take.
func checkModPicture(installed, modded []byte) error {
	bits := bmpDepth(installed)
	want, err := decodeModPicture(installed, bits)
	if err != nil {
		return fmt.Errorf("the install's picture at this path is not one the game decodes (%v)", err)
	}
	got, err := decodeModPicture(modded, bits)
	if err != nil {
		return fmt.Errorf("the game cannot decode this picture as the install's %d-bit picture: %v", bits, err)
	}
	if g, w := got.Bounds(), want.Bounds(); g.Size() != w.Size() {
		return fmt.Errorf("the picture is %dx%d; the install's is %dx%d, the size the game draws it at", g.Dx(), g.Dy(), w.Dx(), w.Dy())
	}
	return nil
}
