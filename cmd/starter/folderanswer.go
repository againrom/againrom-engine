package main

import (
	"errors"
	"strings"

	basepkg "againrom/pkg/base"
	"againrom/pkg/installinfo"
	"againrom/pkg/locale"
)

// reinspect looks at a base again, so that a folder the player has mended is
// answered as it now is.
func (a *app) reinspect(path string) {
	delete(a.infos, path)
	a.inspectBase(path)
}

// untested reports an install that has what it needs but is no known build.
func untested(info installinfo.Info) bool {
	return info.Valid() && info.Base.Profile.Known() && !info.Base.Exact
}

// lacking is what a status line says an install that cannot be used lacks.
func (a *app) lacking(info installinfo.Info) string {
	if len(info.Missing) > 0 {
		return strings.Join(info.Missing, ", ")
	}
	if info.NoFolder || info.BaseErr == nil {
		return a.t(cProblemMissing)
	}
	return info.BaseErr.Error()
}

// explainBase puts into the output box what is wrong with the selected base and
// what to do, and empties it for a base with nothing to say. A folder whose
// language cannot be read is answered in every language.
func (a *app) explainBase() {
	root, ok := a.selectedRoot()
	if !ok {
		return
	}
	info := a.infos[root]
	langs := []string{a.lang()}
	if _, known := locale.ByEntry(info.Language); !known && !info.Valid() {
		langs = nil
		for _, l := range locale.All() {
			langs = append(langs, l.Code)
		}
	}
	a.output, a.dirty = nil, true
	for _, lang := range langs {
		a.output = append(a.output, answer(lang, root, info)...)
	}
}

// answer is the lines about the install at root in lang.
func answer(lang, root string, info installinfo.Info) []string {
	say := func(id captionID, args ...any) string { return caption(lang, id, args...) }
	missing := strings.Join(info.Missing, ", ")
	var partial *basepkg.PartialError
	var mixed *basepkg.MixedError
	switch {
	case info.NoFolder:
		return []string{say(cFolderGone, root), say(cFolderGoneDo)}
	case errors.As(info.BaseErr, &partial):
		return []string{say(cIncomplete, partial.Profile, missing), say(cIncompleteDo)}
	case len(info.Missing) > 0:
		return []string{say(cNotGame, missing), say(cNotGameDo), say(cNotGameCopy)}
	case errors.As(info.BaseErr, &mixed):
		return []string{say(cOtherGame), say(cOtherGameDo)}
	case info.BaseErr != nil:
		return []string{say(cUnreadable, info.BaseErr.Error()), say(cUnreadableDo)}
	case !untested(info):
		return nil
	case info.Language == "":
		return []string{say(cDamaged), say(cDamagedDo)}
	}
	return []string{say(cUntested)}
}
