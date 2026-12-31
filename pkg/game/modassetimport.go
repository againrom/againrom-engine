package game

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"againrom/pkg/formats/pal"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// modAsset is one sort of file a mod keeps under assets: the folder of its
// data kind, its extension, the rule its path passes and the check the
// loader of that kind runs on its bytes. A row with a slot is the same sort
// of file read for one slot of a page, and takes the extension of the
// folder's row with no slot.
type modAsset struct {
	folder, slot, ext string
	ref               mod.Reference
	check             func([]byte) error
}

// buttonAssets is the folder of a mod's small button pictures.
var buttonAssets = path.Base(mod.ButtonsFolder)

// buttonPictureRule is a small button's picture.
var buttonPictureRule = modPictureRule{size: sizeExact, w: modui.ButtonSide, h: modui.ButtonSide,
	sizeWord: wordRef("editor.asset.err.buttonsize")}

// noSlot is the slot of a file the folder's own sort of check reads.
const noSlot = ""

// dollLayerSlot is the slot of an item picture drawn on the paper doll.
const dollLayerSlot = "doll"

// modAssets is every sort of file the tree keeps under assets. The import
// takes a file of each; a sort is added here, with its loader's own check.
// The rows of one folder stand in the order of the extensions the tree takes
// there, which is where each row's extension comes from.
var modAssets = append([]modAsset{
	{folder: "items", ref: mod.ItemSprite, check: func(b []byte) error { _, err := modIconSprite(b); return err }},
	{folder: "bodies", ref: mod.BodySheetPicture, check: plainPictureRule.takes},
	{folder: "bodies", ref: mod.BodySheetPicture, check: sheetCheck},
	{folder: speakerAssets, ref: mod.SpeakerPicture, check: speakerPictureRule().takes},
	{folder: "towns", ref: mod.TownDescription, check: func(b []byte) error { _, err := town.Parse(b); return err }},
	{folder: "towns", ref: mod.TownArt, check: bmpPictureRule.takes},
	{folder: "towns", ref: mod.TownPicture, check: plainPictureRule.takes},
	{folder: mod.SpellIcon.Kind, ref: mod.SpellIcon, check: spellIconRule().takes},
	{folder: mod.SpellEffect.Kind, ref: mod.SpellEffect, check: effectSheetCheck(true)},
	{folder: mod.SpellEffect.Kind, ref: mod.SpellEffect, check: effectSheetCheck(false)},
	{folder: mod.SpellSound.Kind, ref: mod.SpellSound, check: modSoundError},
	{folder: documentAssets, ref: mod.DocumentPicture, check: plainPictureRule.takes},
	{folder: mod.StructurePicture.Kind, ref: mod.StructurePicture, check: plainPictureRule.takes},
	{folder: mod.DollPicture.Kind, ref: mod.DollPicture, check: func(b []byte) error { _, err := encodeDollSheet(b); return err }},
	{folder: "items", slot: dollLayerSlot, ref: mod.ItemSprite, check: dollPictureRule().takes},
	{folder: mod.ObjectPicture.Kind, ref: mod.ObjectPicture, check: plainPictureRule.takes},
	{folder: mod.CreatureSheet.Kind, ref: mod.CreatureSheet, check: sheetCheck},
	{folder: mod.CreatureSheet.Kind, ref: mod.CreaturePalette, check: func(b []byte) error { _, err := pal.Decode(b); return err }},
	{folder: mod.CreatureSheet.Kind, ref: mod.CreaturePicture, check: bmpPictureRule.takes},
	{folder: mod.CreatureSheet.Kind, ref: mod.CreatureSound, check: modSoundError},
	{folder: buttonAssets, ref: mod.ButtonIcon, check: buttonPictureRule.takes},
}, documentLookAssets()...)

// documentLookAssets are the pictures of a register's look, each held to the
// size of its slot.
func documentLookAssets() []modAsset {
	out := make([]modAsset, len(mod.DocumentLookKeys))
	for k, key := range mod.DocumentLookKeys {
		out[k] = modAsset{folder: documentAssets, slot: key, ref: mod.DocumentPicture, check: documentLookRule(k).takes}
	}
	return out
}

func init() {
	seen := map[string]int{}
	for i := range modAssets {
		a := &modAssets[i]
		if a.slot != noSlot {
			continue
		}
		k, _ := mod.AssetKind(a.folder)
		if _, exts := k.AssetPlace(); seen[a.folder] < len(exts) {
			a.ext = exts[seen[a.folder]]
		}
		seen[a.folder]++
	}
	for i := range modAssets {
		if a := &modAssets[i]; a.slot != noSlot {
			a.ext = modAssets[slices.IndexFunc(modAssets, func(o modAsset) bool { return o.folder == a.folder && o.slot == noSlot })].ext
		}
	}
}

// modAssetImportKey starts the mod window's key that imports a file of the
// kind named after it; the value is the host path of the file.
const (
	modAssetImportKey  = ui.ModAssetImportKey
	modAssetReplaceKey = ui.ModAssetReplaceKey
)

// modAssetRequest is an import that waits for the answer to its question:
// again repeats it with the replacement allowed.
type modAssetRequest struct {
	keys  []string
	again func() (*ui.InspectionDocument, error)
}

// modAssetName is the name an imported file takes: the picked file's name in
// lower case, its stem cut so the name stays within a packed component.
func modAssetName(source string) string {
	name := namefold.Host(filepath.Base(source))
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for len(stem)+len(ext) > mod.MaxNameBytes && stem != "" {
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	return stem + ext
}

// modAssetDraft is the one check of a file on its way into the open mod: the
// host file source as a draft of kind named name, at assets/<kind>/<name>.
// It answers the draft's path and bytes and changes nothing. The mod must be
// a folder the editor writes, the name pass the kind's reference rule, and
// the bytes pass the check the kind's loader runs, or the one check given
// for a file the kind's loader reads another way.
func (s *mapInspectionEdits) modAssetDraft(kind, source, name, slot string) (string, []byte, error) {
	x := s.inspector
	rel, asset, err := s.modAssetPlace(kind, slot, name)
	if err != nil {
		return "", nil, err
	}
	data, err := x.hostFileBytes(source, mod.MaxFileBytes, asset.check, x.notModAsset(kind, name))
	if err != nil {
		return "", nil, err
	}
	return rel, data, nil
}

// modAssetBytes is modAssetDraft for bytes the editor holds rather than a
// host file: a copy from a game install the editor reads.
func (s *mapInspectionEdits) modAssetBytes(kind, name string, data []byte) (string, error) {
	x := s.inspector
	rel, asset, err := s.modAssetPlace(kind, noSlot, name)
	if err != nil {
		return "", err
	}
	if int64(len(data)) > mod.MaxFileBytes {
		return "", fmt.Errorf(x.word("editor.asset.err.size"), mod.MaxFileBytes)
	}
	if err := asset.check(data); err != nil {
		return "", x.inLanguage(err)
	}
	return rel, nil
}

// modAssetPlace is the path in the open mod a file of kind named name
// takes and the sort of asset it is.
func (s *mapInspectionEdits) modAssetPlace(kind, slot, name string) (string, *modAsset, error) {
	x := s.inspector
	if err := s.modWritable(); err != nil {
		return "", nil, err
	}
	var takes []string
	var asset *modAsset
	for i, a := range modAssets {
		if a.folder != kind {
			continue
		}
		if a.slot == noSlot {
			takes = append(takes, a.ext)
		}
		if a.slot == slot && namefold.HostEqual(path.Ext(name), a.ext) {
			asset = &modAssets[i]
		}
	}
	if len(takes) == 0 {
		return "", nil, fmt.Errorf(x.word("editor.asset.err.kind"), kind)
	}
	if asset == nil {
		return "", nil, x.notModAsset(kind, name)
	}
	rel, err := asset.ref.Path(mod.AssetsFolder + "/" + kind + "/" + name)
	if err != nil {
		return "", nil, err
	}
	return rel, asset, nil
}

// notModAsset is the refusal of a file named name that is not of a sort
// the mod keeps under assets/<kind>.
func (x *MapInspector) notModAsset(kind, name string) error {
	var takes []string
	for _, a := range modAssets {
		if a.folder == kind && a.slot == noSlot {
			takes = append(takes, a.ext)
		}
	}
	return fmt.Errorf(x.word("editor.asset.err.type"), name, mod.AssetsFolder+"/"+kind, strings.Join(takes, ", "))
}

// modWritable refuses an import into no mod; a packed mod is edited in the project and unpacked at Save.
func (s *mapInspectionEdits) modWritable() error {
	if s.inspector.mod == nil {
		return errors.New(s.inspector.word("editor.mod.err.nofolder"))
	}
	return nil
}

// hostFileBytes is the bytes of the host file source on its way into a
// mod: a file of at most limit bytes, the bound of its kind of mod file,
// that passes check, the loader's own rule for its kind; notFile is the
// refusal of a folder.
func (x *MapInspector) hostFileBytes(source string, limit int64, check func([]byte) error, notFile error) ([]byte, error) {
	st, err := os.Stat(source)
	if err != nil {
		return nil, x.hostFileError(source, err)
	}
	if st.IsDir() {
		return nil, notFile
	}
	var data []byte
	if c := x.cropped; c != nil && c.source == source {
		data = c.png
	} else {
		if st.Size() > limit {
			return nil, fmt.Errorf(x.word("editor.asset.err.size"), limit)
		}
		if data, err = os.ReadFile(source); err != nil {
			return nil, x.hostFileError(source, err)
		}
	}
	if err := check(data); err != nil {
		var wrong *wrongPictureSize
		if errors.As(err, &wrong) && wrong.crop {
			return nil, x.pictureCrop(source, wrong)
		}
		return nil, x.inLanguage(err)
	}
	return data, nil
}

// hostFileError is the operating system's refusal err of the host file
// source in the window's words: what is missing or forbidden, and the path.
func (x *MapInspector) hostFileError(source string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return x.inLanguage(wordCause(err, "editor.asset.err.missing", source))
	case errors.Is(err, fs.ErrPermission):
		return x.inLanguage(wordCause(err, "editor.asset.err.denied", source))
	}
	return x.inLanguage(wordCause(err, "editor.asset.err.unread", source))
}

// heldModFile is the spelling under which the open project holds the file
// rel names, matched as the mod tree matches names; false when it holds none.
func (s *mapInspectionEdits) heldModFile(rel string) (string, bool) {
	var d *editorModDocument
	if s.workspace != nil {
		d = s.workspace.Project
	}
	if d == nil {
		d = &editorModDocument{}
	}
	for _, name := range s.projectFiles(d) {
		if namefold.ModTree(name) == namefold.ModTree(rel) {
			return name, true
		}
	}
	if m := s.inspector.mod; m != nil && d.Files[rel] == nil {
		if _, removed := d.Files[rel]; !removed {
			if st, err := os.Stat(filepath.Join(m.dir, filepath.FromSlash(rel))); err == nil && !st.IsDir() {
				return rel, true
			}
		}
	}
	return "", false
}

// ImportModAsset copies the host file source into the open mod as a draft at
// assets/<kind>/<name>, the name being the file's own in lower case. It is
// one undo step and Ctrl+S writes it with the rest of the project. A file
// the project holds under that name is replaced only when replace is set;
// otherwise the answer is the question to ask.
func (s *mapInspectionEdits) ImportModAsset(kind, source string, replace bool) (_ string, _ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return "", nil, err
	}
	rel, data, err := s.modAssetDraft(kind, source, modAssetName(source), noSlot)
	if err != nil {
		return "", nil, err
	}
	return s.importModFile(rel, data, replace, func() (*ui.InspectionDocument, error) {
		_, d, err := s.ImportModAsset(kind, source, true)
		return d, err
	})
}

// importModFile puts data into the open project at rel as one undo step,
// the commit of every import; a held file is replaced only when replace is
// set, otherwise the answer is the question to ask.
// A with edit runs in the import's own draft step, given the file's path.
func (s *mapInspectionEdits) importModFile(rel string, data []byte, replace bool, again func() (*ui.InspectionDocument, error), with ...func(*editorWorkspaceState, string) error) (string, *ui.InspectionDocument, error) {
	im := pageImport{files: []modDraftFile{{rel, data}}}
	if len(with) > 0 {
		im.edit = func(w *editorWorkspaceState, rels []string) error {
			for _, edit := range with {
				if err := edit(w, rels[0]); err != nil {
					return err
				}
			}
			return nil
		}
	}
	rels, d, err := s.importModFiles(nil, im, replace, again)
	if err != nil {
		return "", nil, err
	}
	return rels[0], d, nil
}

// modDraftFile is one file an import puts into the open project.
type modDraftFile struct {
	rel  string
	data []byte
}

// importModFiles is the one import of host files into the project: places,
// held-file rule and write. A held file is replaced only when replace is set
// or im says it is the record's own, else the question is the answer. With w
// nil it is its own undo step, and again repeats it; else it runs in step w.
func (s *mapInspectionEdits) importModFiles(w *editorWorkspaceState, im pageImport, replace bool, again func() (*ui.InspectionDocument, error)) ([]string, *ui.InspectionDocument, error) {
	rels, ask := s.importPlaces(im.files, replace || im.own)
	if ask != nil && im.question != nil {
		if err := im.question(ask); err != nil {
			return nil, nil, err
		}
		ask = nil
	}
	if ask != nil {
		if w == nil {
			s.assetAsk = &modAssetRequest{again: again}
		}
		return nil, nil, ask
	}
	defer func() { s.inspector.cropped = nil }()
	put := func(w *editorWorkspaceState) error {
		putDraftFiles(w, im.files, rels)
		if im.edit == nil {
			return nil
		}
		return im.edit(w, rels)
	}
	if w != nil {
		return rels, nil, put(w)
	}
	m := s.inspector.mod
	d, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		if err := w.openProject(m); err != nil {
			return err
		}
		return put(w)
	})
	if err != nil {
		return nil, nil, err
	}
	s.saveNote = fmt.Sprintf(s.inspector.word("editor.asset.imported"), strings.Join(rels, ", "))
	if im.note != nil && *im.note != "" {
		s.saveNote += ". " + *im.note
	}
	return rels, d, nil
}

// importPlaces is the path of each of files in the project: a held file goes
// over its held name, and without replace the question names them all.
func (s *mapInspectionEdits) importPlaces(files []modDraftFile, replace bool) ([]string, *ui.WorkspaceConfirmation) {
	rels := make([]string, len(files))
	var asked []string
	for i, f := range files {
		rels[i] = f.rel
		if held, ok := s.heldModFile(f.rel); ok {
			asked = append(asked, held)
			rels[i] = held
		}
	}
	if len(asked) > 0 && !replace {
		x := s.inspector
		return rels, &ui.WorkspaceConfirmation{Action: modAssetReplaceKey, Message: fmt.Sprintf(x.word("editor.asset.replace"), strings.Join(asked, ", ")), Confirm: x.word("editor.mod.replacefile")}
	}
	return rels, nil
}

// pageImport is host files on their way into the mod for a record: their
// paths and bytes, whether a held file there is the record's own, and the
// record's edit (nil: none), given the files' paths. note, filled by the edit,
// follows the imported text in the status line.
type pageImport struct {
	question func(*ui.WorkspaceConfirmation) error
	files    []modDraftFile
	own      bool
	edit     func(w *editorWorkspaceState, rels []string) error
	note     *string
}

// importFiles is im in the draft step k; files the step put already with
// the same bytes ask nothing.
func (k kindFiles) importFiles(im pageImport) error {
	again := k.before != nil && len(im.files) > 0 && !slices.ContainsFunc(im.files, func(f modDraftFile) bool {
		held, ok := k.s.heldModFile(f.rel)
		now, put := k.w.Project.Files[held]
		return !ok || !put || !bytes.Equal(now, f.data) || bytes.Equal(k.before[held], f.data)
	})
	im.own = im.own || again
	if k.questions != nil {
		im.question = k.question
	}
	_, _, err := k.s.importModFiles(k.w, im, k.replace, nil)
	return err
}

// putDraftFiles puts files at rels into the draft w's project.
func putDraftFiles(w *editorWorkspaceState, files []modDraftFile, rels []string) {
	for i, f := range files {
		w.Project.Files[rels[i]] = bytes.Clone(f.data)
	}
}

// setModAsset is the mod window's route to the import: the key names the
// kind and the value the host file, and the answer to a replace question
// repeats the import that asked.
func (s *mapInspectionEdits) setModAsset(key, value string) (*ui.InspectionDocument, bool, error) {
	if key == modAssetReplaceKey {
		ask := s.assetAsk
		s.assetAsk = nil
		if ask == nil || value != "confirmed" {
			s.inspector.cropped = nil
			return nil, true, nil
		}
		d, err := ask.again()
		return d, true, err
	}
	kind, ok := strings.CutPrefix(key, modAssetImportKey)
	if !ok {
		return nil, false, nil
	}
	s.assetAsk = nil
	_, d, err := s.ImportModAsset(kind, strings.TrimSpace(value), false)
	return d, true, err
}

// importedModFile reports a project file an import or a page drafts: one
// under assets, where the import writes, or a file of a kind the project
// holds whole. A save drops from the folder such a file the last save wrote
// and the project no longer holds.
func importedModFile(name string) bool {
	return strings.HasPrefix(name, mod.AssetsFolder+"/") || mod.HeldDraft(name)
}

// isModAssetKey reports a key of the import route.
func isModAssetKey(key string) bool {
	return key == modAssetReplaceKey || strings.HasPrefix(key, modAssetImportKey)
}

// ModAssetKinds lists the import's kinds for the tools.
func (*mapInspectionEdits) ModAssetKinds() []string { return modAssetKinds() }

// modAssetKinds is the kinds the import takes, in the order of modAssets.
func modAssetKinds() []string {
	var out []string
	for _, a := range modAssets {
		if !slices.Contains(out, a.folder) {
			out = append(out, a.folder)
		}
	}
	return out
}
