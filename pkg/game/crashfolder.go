package game

import (
	"os"
	"path/filepath"

	"againrom/pkg/crashreport"
	"againrom/pkg/launch"
)

// CrashFolder answers the launch's player profile and the folder of it that
// holds crash reports, created when absent. A profile that does not resolve,
// or whose folder lies in an install, gives way to the user configuration
// directory's profile.
func CrashFolder(saveOverride, executable, userConfigDir string) (RuntimeProfile, string, error) {
	profile, err := ResolveRuntimeProfile(saveOverride, executable, userConfigDir, "")
	if err != nil {
		return crashFolderOutside(profile, err, userConfigDir)
	}
	folder, _, err := profile.folder(crashreport.Folder, "")
	if err == nil {
		err = probeProfileWrite(folder)
	}
	if err != nil {
		return crashFolderOutside(profile, err, userConfigDir)
	}
	return profile, folder, nil
}

// crashFolderOutside answers the user configuration directory's profile and
// its crash folder when the launch profile's folder failed with first. Without
// a user configuration directory, or on a failure there too, it answers first
// with the launch profile.
func crashFolderOutside(profile RuntimeProfile, first error, userConfigDir string) (RuntimeProfile, string, error) {
	if userConfigDir == "" {
		return profile, "", first
	}
	private := filepath.Join(userConfigDir, launch.PrivateProfile)
	if refuseOriginalWriteTarget(private, "") != nil {
		return profile, "", first
	}
	if err := os.MkdirAll(userConfigDir, 0700); err != nil {
		return profile, "", first
	}
	if _, err := createProfileDirectory(private); err != nil {
		return profile, "", first
	}
	fallback := runtimeProfileStores(filepath.Join(private, launch.SavesFolder), "", nil)
	folder, _, err := fallback.folder(crashreport.Folder, "")
	if err != nil {
		return profile, "", first
	}
	return fallback, folder, nil
}
