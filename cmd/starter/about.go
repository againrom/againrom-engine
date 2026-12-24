package main

import (
	"os"
	"path/filepath"
	"strings"

	basepkg "againrom/pkg/base"
	"againrom/pkg/hostfile"
	"againrom/pkg/launch"
)

const (
	repositoryURL = "https://github.com/againrom/againrom-engine"
	problemsURL   = "https://github.com/againrom/againrom-engine/issues"
	noticesFile   = "THIRD_PARTY_NOTICES.md"
)

// readNotices reads the component rows of the notices file the packages ship
// with the starter, the one list of what the programs are built from.
func (a *app) readNotices() {
	a.components, a.notices = nil, ""
	dir := noticesFolder(a.selfPath, a.goos)
	data, err := os.ReadFile(filepath.Join(dir, noticesFile))
	if err != nil {
		return
	}
	a.components, a.notices = componentRows(string(data)), dir
}

// componentRows is the name, version and licence of each table row of the
// notices: the cells of a row whose first cell is a code name.
func componentRows(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		var cells []string
		for _, c := range strings.Split(strings.Trim(line, "|"), "|") {
			cells = append(cells, strings.Trim(strings.TrimSpace(c), "`"))
		}
		switch len(cells) {
		case 3:
			out = append(out, strings.Join(cells, "  "))
		case 5: // path, library, version, author, licence
			out = append(out, strings.Join([]string{cells[1], cells[2], cells[4]}, "  "))
		}
	}
	return out
}

// profileFolder is where the game the starter self runs keeps the player's
// files, for the About view and for the starter's crash report; a starter in a
// macOS bundle has named the folder in launch.ProfileEnv. A read-only look: it
// creates nothing.
func (s settings) profileFolder(self, goos string) string {
	dir := filepath.Dir(s.gameExecutable(self, goos))
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	fence := hostfile.Fence{Archives: basepkg.RequiredArchives()}
	_, inInstall, err := fence.InstallAncestor(dir)
	return launch.ProfileFolder(strings.TrimSpace(s.Saves), os.Getenv(launch.ProfileEnv), dir, err == nil && inInstall)
}

// profileFolders are the profile and the saves folder of the game this starter
// runs.
func (a *app) profileFolders() (profile, saves string) {
	profile = a.s.profileFolder(a.selfPath, a.goos)
	if saves = a.s.Saves; saves == "" {
		saves = filepath.Join(profile, launch.SavesFolder)
	}
	return profile, saves
}

// aboutRows is the About view.
func (a *app) aboutRows(text func(x, y int, s string, t tone)) {
	gameVersion := a.gameVersion
	if gameVersion == versionUnknown {
		gameVersion = a.t(cUnknown)
	}
	profile, saves := a.profileFolders()
	text(10, 48, a.t(cAboutHead), toneNormal)
	text(10, 72, a.t(cAboutVersions, gameVersion, a.starterVersion), toneNormal)
	text(10, 96, a.t(cAboutEngine), toneNormal)
	text(10, 114, a.t(cAboutNotMade), toneNormal)
	text(10, 138, a.t(cAboutLicence), toneNormal)
	text(10, 162, a.t(cAboutRepository, repositoryURL), toneNormal)
	text(10, 180, a.t(cAboutProblems, problemsURL), toneNormal)
	text(10, 204, a.t(cAboutProfile, profile), toneNormal)
	text(10, 222, a.t(cAboutSaves, saves), toneNormal)
	if a.notices == "" {
		text(10, 246, a.t(cAboutNoNotices), toneDim)
		return
	}
	text(10, 246, a.t(cAboutComponents), toneNormal)
	y := 264
	for _, row := range a.components {
		text(24, y, row, toneDim)
		y += 17
	}
	text(10, y+6, a.t(cAboutTexts, filepath.Join(a.notices, "LICENSES")), toneNormal)
}
