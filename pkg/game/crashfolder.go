package game

import "againrom/pkg/crashreport"

// CrashFolder answers the launch's player profile and the folder of it that
// holds crash reports, created when absent.
func CrashFolder(saveOverride, executable, userConfigDir string) (RuntimeProfile, string, error) {
	profile, err := ResolveRuntimeProfile(saveOverride, executable, userConfigDir, "")
	if err != nil {
		return profile, "", err
	}
	folder, _, err := profile.folder(crashreport.Folder, "")
	return profile, folder, err
}
