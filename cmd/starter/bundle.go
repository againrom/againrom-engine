package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/launch"
)

// bundleProfile is the player's folder of a starter that runs inside a macOS
// application bundle, empty elsewhere. A bundle takes no writes: its signature
// covers its files, and macOS may run a downloaded one from a read-only copy.
func bundleProfile(self, goos, userConfigDir string) string {
	if goos != "darwin" || userConfigDir == "" ||
		!strings.HasSuffix(filepath.ToSlash(filepath.Dir(self)), ".app/Contents/MacOS") {
		return ""
	}
	return filepath.Join(userConfigDir, "Againrom")
}

// prepareBundleProfile makes the profile as the Linux AppImage does: its mods
// and saves folders, a first starter.ini that names them, and AGAINROM_PROFILE
// for the programs the starter runs. It returns the settings file.
func prepareBundleProfile(profile string) (string, error) {
	mods, saves := filepath.Join(profile, "mods"), filepath.Join(profile, "saves")
	for _, dir := range []string{mods, saves} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
	}
	if err := os.Setenv("AGAINROM_PROFILE", profile); err != nil {
		return "", err
	}
	path := launch.StarterINI(profile)
	_, err := hostfile.Commit(hostfile.Set{Files: []hostfile.File{{
		Path: path, Perm: 0o600, Staging: hostfile.Direct, Overwrite: hostfile.Refuse,
		Data: []byte("[" + secMods + "]\n" + launch.ModsDirKey + " = " + mods +
			"\n\n[" + secOptions + "]\n" + launch.Saves.Key + " = " + saves + "\n"),
	}}})
	if err != nil && !hostfile.IsCollision(err) {
		return "", err
	}
	return path, nil
}

// withoutProcessSerial drops the -psn_ argument some macOS versions add to the
// first start of a downloaded application.
func withoutProcessSerial(args []string) []string {
	return slices.DeleteFunc(slices.Clone(args), func(a string) bool { return strings.HasPrefix(a, "-psn_") })
}
