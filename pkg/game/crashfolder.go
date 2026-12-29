package game

import (
	"os"
	"path/filepath"

	"againrom/pkg/crashreport"
	"againrom/pkg/launch"
)

// CrashFolder prepares the report folder without copying preferences.
// Only ordinary launches may fall back to the player's crash reports.
func (l ProfileLaunch) CrashFolder(executable, userConfigDir string) (RuntimeProfile, string, error) {
	profile, err := l.resolve(executable, userConfigDir, "", false)
	var folder string
	if err == nil {
		folder, _, err = profile.folder(crashreport.Folder, "")
	}
	if err == nil {
		err = probeProfileWrite(folder)
	}
	if err != nil {
		if l.TestPlay {
			return profile, "", err
		}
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
