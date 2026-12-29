package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"againrom/pkg/launch"
)

// RuntimeProfile keeps all mutable player files under one launch choice.
type RuntimeProfile struct {
	Directory  string
	Saves      SaveStore
	Options    OptionsStore
	Characters CharacterStore
	// WriteFault is why the private profile beside the game took no test
	// write at the launch, nil when it did.
	WriteFault error
	// other is the profile folder whose newer files BringPlayerFiles takes:
	// the private one this one serves in place of, or the one that served in
	// place of this one. Empty when there is none.
	other         string
	unmarkedSaves string
}

func (p RuntimeProfile) PrepareDirectory(originalDir string) (string, error) {
	dir, _, err := p.folder("", originalDir)
	return dir, err
}

type ProfileLaunch struct {
	Saves    string
	TestPlay bool
}

func (l ProfileLaunch) Resolve(executable, userConfigDir, originalDir string) (RuntimeProfile, error) {
	return l.resolve(executable, userConfigDir, originalDir, true)
}

func (l ProfileLaunch) resolve(executable, userConfigDir, originalDir string, copyOptions bool) (RuntimeProfile, error) {
	player, err := ResolveRuntimeProfile(l.Saves, executable, userConfigDir, originalDir)
	if err != nil || !l.TestPlay {
		return player, err
	}
	root, _, err := player.folder("testplay-profile", originalDir)
	if err != nil {
		return RuntimeProfile{}, err
	}
	private := player.Saves.profile != nil
	access, err := prepareRuntimeProfile(root, originalDir, private)
	if err != nil {
		return RuntimeProfile{}, err
	}
	// Test play saves cannot leave their directory. An explicit path still has to
	// pass the usual install fence.
	access.confined = true
	access.ordinaryFence = !private
	child := runtimeProfileStores(access.directory.path, originalDir, access)
	child.WriteFault = player.WriteFault
	if copyOptions {
		values, err := player.Options.readAll()
		if err != nil {
			return RuntimeProfile{}, err
		}
		if err := child.Options.writeAll(values); err != nil {
			return RuntimeProfile{}, err
		}
	}
	return child, nil
}

// ResolveRuntimeProfile grants only an implicit install-contained executable
// its own private profile. Explicit output paths retain the ordinary fences.
// While the private profile takes no write, the user configuration
// directory's profile serves in its place.
func ResolveRuntimeProfile(saveOverride, executable, userConfigDir, originalDir string) (RuntimeProfile, error) {
	directory := os.Getenv(launch.ProfileEnv)
	if saveOverride == "" && directory != "" && !filepath.IsAbs(directory) {
		return RuntimeProfile{}, errors.New("AGAINROM_PROFILE must be an absolute directory")
	}
	if saves := launch.NamedSaves(saveOverride, directory); saves != "" {
		return runtimeProfileStores(saves, originalDir, nil), nil
	}
	if executable == "" {
		return RuntimeProfile{}, fmt.Errorf("cannot locate the executable for the player profile")
	}
	exeDir, err := editorPhysicalDirectory(filepath.Dir(executable))
	if err != nil {
		return RuntimeProfile{}, err
	}
	_, install, err := requiredArchiveAncestor(exeDir)
	if err != nil {
		return RuntimeProfile{}, err
	}
	if !install {
		var wd string
		roots := toolchainRoots()
		if insideAny(roots, filepath.Dir(executable)) {
			wd, err = os.Getwd()
			if err != nil {
				return RuntimeProfile{}, err
			}
		}
		return runtimeProfileStores(saveDirFor(executable, wd, roots...), originalDir, nil), nil
	}
	root := launch.ProfileFolder("", "", exeDir, install)
	access, privateErr := prepareRuntimeProfile(root, originalDir, true)
	fallback := ""
	if userConfigDir != "" {
		fallback = filepath.Join(userConfigDir, launch.PrivateProfile)
	}
	if privateErr == nil {
		profile := runtimeProfileStores(access.directory.path, originalDir, access)
		if fallback != "" && !sameSaveName(fallback, access.root.path) {
			if servedInPlaceOf(fallback, access.root.path) {
				profile.other = fallback
			} else {
				profile.unmarkedSaves = filepath.Join(fallback, launch.SavesFolder)
			}
		}
		return profile, nil
	}
	if userConfigDir == "" {
		return RuntimeProfile{}, fmt.Errorf("private profile unavailable and user configuration directory is absent: %w", privateErr)
	}
	root = fallback
	if err := refuseOriginalWriteTarget(root, originalDir); err != nil {
		return RuntimeProfile{}, fmt.Errorf("fallback profile: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return RuntimeProfile{}, err
	}
	if _, err := prepareRuntimeProfile(root, originalDir, false); err != nil {
		return RuntimeProfile{}, fmt.Errorf("private profile: %v; fallback profile: %w", privateErr, err)
	}
	profile := runtimeProfileStores(filepath.Join(root, launch.SavesFolder), originalDir, nil)
	profile.WriteFault = privateErr
	if access != nil {
		profile.other = access.root.path
	}
	return profile, nil
}

// folder creates, when absent, the profile's subfolder name and answers its
// path. A profile inside an install answers the access that admits writes
// beneath the folder; any other profile answers none, and its writes keep the
// ordinary install fence, which also holds the install originalDir.
func (p RuntimeProfile) folder(name, originalDir string) (string, *runtimeProfileAccess, error) {
	if p.Directory == "" {
		return "", nil, errors.New("no player profile directory")
	}
	access := p.Saves.profile.rootAccess()
	if access == nil {
		if err := refuseOriginalWriteTarget(p.Directory, originalDir); err != nil {
			return "", nil, err
		}
		dir, err := createProfileDirectory(filepath.Join(p.Directory, name))
		if err != nil {
			return "", nil, err
		}
		return dir.path, nil, refuseOriginalWriteTarget(dir.path, originalDir)
	}
	if allowed, err := access.allows(access.root.path); err != nil || !allowed {
		return "", nil, fmt.Errorf("profile directory %s is not writable: %v", access.root.path, err)
	}
	dir, err := createProfileDirectory(filepath.Join(access.root.path, name))
	if err != nil {
		return "", nil, err
	}
	grant := &runtimeProfileAccess{root: access.root, directory: dir, descendants: true}
	if allowed, err := grant.allows(dir.path); err != nil || !allowed {
		return "", nil, fmt.Errorf("profile folder %s is not writable: %v", dir.path, err)
	}
	return dir.path, grant, nil
}

func runtimeProfileStores(saves, originalDir string, access *runtimeProfileAccess) RuntimeProfile {
	return RuntimeProfile{Directory: filepath.Dir(saves),
		Saves:      SaveStore{Dir: saves, profile: access},
		Options:    OptionsStore{Path: filepath.Join(filepath.Dir(saves), optionsFileName), originalDir: originalDir, profile: access.rootAccess()},
		Characters: CharacterStore{Dir: filepath.Join(filepath.Dir(saves), characterFolder), profile: access.rootAccess()}}
}

// within is p's root granting the existing folder dir alone, or nil when p is
// nil or dir is not a folder. It creates nothing.
func (p *runtimeProfileAccess) within(dir string) *runtimeProfileAccess {
	if p == nil || p.ordinaryFence {
		return nil
	}
	folder, err := resolveSaveDirectory(dir)
	if err != nil {
		return nil
	}
	return &runtimeProfileAccess{root: p.root, directory: folder}
}

type runtimeProfileAccess struct {
	root, directory saveDirectoryIdentity
	descendants     bool
	confined        bool
	ordinaryFence   bool
}

func (p *runtimeProfileAccess) rootAccess() *runtimeProfileAccess {
	if p == nil || p.ordinaryFence {
		return nil
	}
	return &runtimeProfileAccess{root: p.root, directory: p.root}
}

// prepareRuntimeProfile makes the profile folder root with its saves folder and
// answers the access to them. When only the test write fails, it answers the
// access together with the error.
func prepareRuntimeProfile(root, originalDir string, allowInstall bool) (*runtimeProfileAccess, error) {
	if !allowInstall {
		if err := refuseOriginalWriteTarget(root, originalDir); err != nil {
			return nil, err
		}
	}
	anchor, err := createProfileDirectory(root)
	if err != nil {
		return nil, err
	}
	if !allowInstall {
		if err := refuseOriginalWriteTarget(anchor.path, originalDir); err != nil {
			return nil, err
		}
	}
	if install, err := directoryHasRequiredArchives(anchor.path); err != nil || install {
		return nil, fmt.Errorf("private profile is a game install: %s: %v", root, err)
	}
	dir, err := createProfileDirectory(filepath.Join(anchor.path, "saves"))
	if err != nil {
		return nil, err
	}
	access := &runtimeProfileAccess{root: anchor, directory: dir, descendants: true}
	for _, directory := range []saveDirectoryIdentity{anchor, dir} {
		if !allowInstall {
			if err := refuseOriginalWriteTarget(directory.path, originalDir); err != nil {
				return nil, err
			}
		}
		grant := access
		if sameSaveName(directory.path, anchor.path) {
			grant = access.rootAccess()
		}
		if _, err := grant.allows(directory.path); err != nil {
			return nil, err
		}
	}
	for _, directory := range []saveDirectoryIdentity{anchor, dir} {
		if err := probeProfileWrite(directory.path); err != nil {
			return access, err
		}
	}
	return access, nil
}

// probeProfileWrite is the test write of a profile folder; tests replace it.
var probeProfileWrite = func(dir string) error {
	probe, err := os.CreateTemp(dir, ".againrom-write-probe-*")
	if err != nil {
		return err
	}
	_, writeErr := probe.Write([]byte{0})
	syncErr, closeErr := probe.Sync(), probe.Close()
	return errors.Join(writeErr, syncErr, closeErr, os.Remove(probe.Name()))
}

func createProfileDirectory(path string) (saveDirectoryIdentity, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return saveDirectoryIdentity{}, err
	}
	parent, err := editorPhysicalDirectory(filepath.Dir(abs))
	if err != nil {
		return saveDirectoryIdentity{}, err
	}
	path = filepath.Join(parent, filepath.Base(abs))
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		err = os.Mkdir(path, 0700)
		if err == nil {
			info, err = os.Lstat(path)
		}
	}
	if err != nil {
		return saveDirectoryIdentity{}, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return saveDirectoryIdentity{}, fmt.Errorf("profile directory is not a private directory: %s", path)
	}
	physical, err := editorPhysicalDirectory(path)
	if err != nil || !sameSaveName(physical, path) {
		return saveDirectoryIdentity{}, fmt.Errorf("profile directory redirects: %s: %v", path, err)
	}
	return saveDirectoryIdentity{path: path, info: info}, nil
}

func (p *runtimeProfileAccess) allows(path string) (bool, error) {
	if p == nil {
		return false, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	if !sameSaveName(abs, p.directory.path) && (!p.descendants || !insideDir(p.directory.path, abs)) {
		if p.confined {
			return false, fmt.Errorf("test play saves must stay in %s", p.directory.path)
		}
		return false, nil
	}
	for _, held := range []saveDirectoryIdentity{p.root, p.directory} {
		info, err := os.Lstat(held.path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !os.SameFile(held.info, info) {
			return false, fmt.Errorf("profile directory changed: %s", held.path)
		}
	}
	for probe := filepath.Clean(abs); ; probe = filepath.Dir(probe) {
		info, err := os.Lstat(probe)
		if err == nil {
			physical, physicalErr := editorPhysicalDirectory(probe)
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || physicalErr != nil || !sameSaveName(physical, probe) {
				return false, fmt.Errorf("profile target redirects: %s", probe)
			}
			if install, err := directoryHasRequiredArchives(probe); err != nil || install {
				return false, fmt.Errorf("profile contains a game install: %s: %v", probe, err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		if sameSaveName(probe, p.root.path) {
			break
		}
		if filepath.Dir(probe) == probe {
			return false, fmt.Errorf("profile target escaped its root")
		}
	}
	return !p.ordinaryFence, nil
}

func refuseProfileWriteTarget(path, originalDir string, profiles ...*runtimeProfileAccess) error {
	if len(profiles) != 0 {
		allowed, err := profiles[0].allows(path)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return refuseOriginalWriteTarget(path, originalDir)
}
