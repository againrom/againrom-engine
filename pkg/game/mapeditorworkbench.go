package game

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"againrom/pkg/launch"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

// editorWorkbenchFolder is the folder of the player profile the mod window
// proposes working mods in, beside the profile's saves and maps.
const editorWorkbenchFolder = "workbench"

// profileFolder is the player profile's subfolder name, made when absent, and
// the grant that admits writes beneath it when the profile sits inside the
// install. It answers none when the editor has no player profile.
func (x *MapInspector) profileFolder(name string) (string, *runtimeProfileAccess) {
	if x.testPlay == nil || x.testPlay.Profile == nil {
		return "", nil
	}
	profile, err := x.testPlay.Profile()
	if err != nil {
		return "", nil
	}
	root := ""
	if x.archives != nil {
		root = x.archives.Root
	}
	dir, grant, err := profile.folder(name, root)
	if err != nil {
		return "", nil
	}
	return dir, grant
}

// hostFolderName reports whether every host keeps a folder named id: Windows
// keeps none that ends in a dot or is a reserved device name.
func hostFolderName(id string) bool {
	return !strings.HasSuffix(id, ".") && !namefold.WindowsReserved(id)
}

// admitModID is the one admission of a mod id that names a folder the editor
// writes: a valid id, not the test play guest's, an ordinary file name and a
// folder name every host keeps. reserved reports the two names the editor
// keeps for itself, so a caller can word that refusal apart.
func admitModID(id string) (ok, reserved bool) {
	reserved = id == TestPlayModID || !editorOrdinaryFilename(id)
	return !reserved && mod.ValidID(id) && hostFolderName(id), reserved
}

// checkModID refuses an id admitModID does not admit, in the words every
// route to a mod folder uses.
func (x *MapInspector) checkModID(id string) error {
	if ok, _ := admitModID(id); !ok {
		return wordErr("editor.mod.err.badid", id)
	}
	return nil
}

// modsFolder is the mods folder the game reads, empty when none is configured.
func (x *MapInspector) modsFolder() string {
	dir, _ := x.modsFolderChoice()
	return dir
}

// proposedModFolder is the folder where a new mod is made: <mods folder>/<id>.
// It makes no folder, and answers none without a mods folder or an id that can
// name a folder on every host.
func (x *MapInspector) proposedModFolder(id string) string {
	mods := x.modsFolder()
	if ok, _ := admitModID(id); mods == "" || !ok {
		return ""
	}
	return filepath.Join(mods, id)
}

// modWriteGrants admits a mod's writes, with the programs inside an install,
// beneath the workbench, the maps folder and beneath the resolved mods folder when it is the
// one launch.ModsFolder names beside the programs; both are made when absent.
// Elsewhere it grants nothing.
func (x *MapInspector) modWriteGrants() []*runtimeProfileAccess {
	if x.testPlay == nil || x.testPlay.Profile == nil {
		return nil
	}
	profile, err := x.testPlay.Profile()
	if err != nil || profile.Saves.profile == nil {
		return nil
	}
	root := ""
	if x.archives != nil {
		root = x.archives.Root
	}
	_, workbench, err := profile.folder(editorWorkbenchFolder, root)
	if err != nil || workbench == nil {
		return nil
	}
	grants := []*runtimeProfileAccess{workbench}
	// A recovery copy opens and saves where it lies.
	if _, maps := x.mapsFolder(); maps != nil {
		grants = append(grants, maps)
	}
	named := strings.TrimSpace(x.testPlay.ModsFolder)
	if named == "" {
		return grants
	}
	mods, err := filepath.Abs(named)
	if err != nil {
		return grants
	}
	parent, err := editorPhysicalDirectory(filepath.Dir(mods))
	beside := launch.ModsFolder("", filepath.Dir(workbench.root.path))
	if err != nil || !sameSaveName(filepath.Join(parent, filepath.Base(mods)), beside) {
		return grants
	}
	dir, err := createProfileDirectory(beside)
	if err != nil {
		return grants
	}
	grant := &runtimeProfileAccess{root: dir, directory: dir, descendants: true}
	if allowed, err := grant.allows(dir.path); err != nil || !allowed {
		return grants
	}
	return append(grants, grant)
}

// ensureProposedParent creates the resolved mods folder when dir is a proposed
// new mod folder and the mods folder does not exist yet, after checking the
// install write fence.
func (x *MapInspector) ensureProposedParent(dir string) error {
	want := x.proposedModFolder(filepath.Base(dir))
	if want == "" || !namefold.HostEqual(filepath.Clean(want), filepath.Clean(dir)) {
		return nil
	}
	mods := filepath.Dir(want)
	if _, err := os.Lstat(mods); !errors.Is(err, os.ErrNotExist) {
		return nil
	}
	parent, err := editorPhysicalDirectory(filepath.Dir(mods))
	if err != nil {
		return err
	}
	root := ""
	if x.archives != nil {
		root = x.archives.Root
	}
	grants := x.modWriteGrants()
	target := filepath.Join(parent, filepath.Base(mods))
	if err := fenceEditorWrite(root, target, "Save mod package", grants...); err != nil {
		return err
	}
	if err := os.Mkdir(target, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

// editorPublishedFolder is the profile folder Publish writes into when no path is typed.
const editorPublishedFolder = "published"

// publishFolder is the folder Publish writes the packed mod into: the one
// typed in the mod window, else the profile's published folder, which Publish
// makes on first use. typed tells them apart.
func (x *MapInspector) publishFolder() (dir string, typed bool) {
	if x.modOutput != "" {
		return x.modOutput, true
	}
	if x.testPlay == nil || x.testPlay.Profile == nil {
		return "", false
	}
	profile, err := x.testPlay.Profile()
	if err != nil || profile.Directory == "" {
		return "", false
	}
	return filepath.Join(profile.Directory, editorPublishedFolder), false
}

// setPublishFolder takes in the Publish folder field. A blank value, or the
// resolved mods folder itself, returns Publish to the published folder; any
// other must be an existing folder.
func (x *MapInspector) setPublishFolder(value string) error {
	value = strings.TrimSpace(value)
	x.modOutput = ""
	if resolved, _ := x.publishFolder(); value == "" || resolved != "" && namefold.HostEqual(filepath.Clean(resolved), filepath.Clean(value)) {
		return nil
	}
	dir, err := editorPhysicalDirectory(value)
	if err != nil {
		return err
	}
	x.modOutput = dir
	return nil
}

// resolvedPublishFolder is the physical folder Publish writes into, and the
// grant that admits the published folder, which it makes when absent.
func (x *MapInspector) resolvedPublishFolder() (out string, grant *runtimeProfileAccess, err error) {
	dir, typed := x.publishFolder()
	if dir == "" {
		return "", nil, wordErr("editor.mod.err.nooutput")
	}
	if !typed {
		if dir, grant = x.profileFolder(editorPublishedFolder); dir == "" {
			return "", nil, wordErr("editor.mod.err.nooutput")
		}
	}
	out, err = editorPhysicalDirectory(dir)
	return out, grant, err
}
