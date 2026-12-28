package main

import (
	"errors"
	"io/fs"
	"strings"

	basepkg "againrom/pkg/base"
	"againrom/pkg/installinfo"
	"againrom/pkg/installpath"
	"againrom/pkg/launch"
	"againrom/pkg/locale"
)

// reinspect looks at a base again, so that a folder the player has mended is
// answered as it now is.
func (a *app) reinspect(path string) {
	delete(a.infos, path)
	a.inspectBase(path)
	for _, b := range a.s.Bases {
		if launch.SameFolder(b.Path, path) {
			a.seenBase(b)
		}
	}
}

// untested reports an install that has what it needs but is no known build.
func untested(info installinfo.Info) bool {
	return info.Valid() && info.Base.Profile.Known() && !info.Base.Exact
}

// notInstall says why the folder with this key cannot be used.
func notInstall(key string, info installinfo.Info) error {
	return captionErr(cBaseNotInstall, key, folderProblem(info))
}

// folderProblem is what is wrong with a folder that is no install.
func folderProblem(info installinfo.Info) error {
	var mixed *basepkg.MixedError
	var names *installpath.AmbiguousError
	var file *fs.PathError
	switch err := info.BaseErr; {
	case info.NoFolder:
		return captionErr(cProblemMissing)
	case len(info.Missing) > 0:
		return captionErr(cNoFiles, strings.Join(info.Missing, ", "))
	case err == nil:
		return captionErr(cProblemMissing)
	case errors.As(err, &mixed):
		return captionErr(cMixedShort)
	case errors.As(err, &names):
		return captionErr(cSameNames, strings.Join(names.Names, ", "))
	case errors.As(err, &file):
		return captionErr(cCannotRead, file.Path)
	default:
		return err
	}
}

// explainBase puts into the output box what is wrong with the selected base and
// what to do, and empties it for a base with nothing to say.
func (a *app) explainBase() {
	if root, ok := a.selectedRoot(); ok {
		a.explain(root)
	}
}

func (a *app) explain(root string) {
	info := a.infos[root]
	a.tell(func() []string { return a.answer(root, info) })
}

// tell puts lines into the output box, and asks for them anew in another
// language.
func (a *app) tell(lines func() []string) {
	a.output, a.outputWords = lines(), lines
	a.dirty, a.front.noted = true, false
}

// answer is the lines about the install at root.
func (a *app) answer(root string, info installinfo.Info) []string {
	missing := strings.Join(info.Missing, ", ")
	var partial *basepkg.PartialError
	var mixed *basepkg.MixedError
	switch {
	case info.NoFolder:
		return []string{a.t(cFolderGone, root), a.t(cFolderGoneDo)}
	case errors.As(info.BaseErr, &partial):
		return []string{a.t(cIncomplete, a.baseText(partial.Profile), missing), a.t(cIncompleteDo)}
	case len(info.Missing) > 0:
		return []string{a.t(cNotGame, missing), a.t(cNotGameDo), a.t(cNotGameCopy)}
	case errors.As(info.BaseErr, &mixed):
		return []string{a.t(cOtherGame), a.t(cOtherGameDo)}
	case info.BaseErr != nil:
		return []string{a.t(cUnreadable, folderProblem(info)), a.t(cUnreadableDo)}
	case !untested(info):
		return nil
	case info.Language == "":
		return []string{a.t(cDamaged), a.t(cDamagedDo)}
	}
	return []string{a.t(cUntested)}
}

// baseTexts are the texts of pkg/base the starter shows, by their English
// words. Any other text of it is shown as it reads.
var baseTexts = []captionID{
	cBaseDemo, cBaseFirstEN, cBaseFirstRU, cBaseSecondEN, cBaseSecondRU, cBaseFirst, cBaseSecond,
	cBuildExact, cBuildLike, cBuildUnknown, cDemoMissions, cDemoLacks,
}

// baseText is a text of pkg/base in the starter's language.
func (a *app) baseText(s string) string {
	for _, id := range baseTexts {
		if caption(locale.Fallback, id) == s {
			return a.t(id)
		}
	}
	return s
}
