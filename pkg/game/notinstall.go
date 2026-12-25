package game

import (
	"fmt"
	"strings"

	"againrom/pkg/installinfo"
	"againrom/pkg/locale"
	"againrom/pkg/words"
)

// NotInstallText is the one-line sentence for a root that lacks required
// archives: it names every missing file and the root, in the language
// main.res states. An unknown language or no main.res gives both.
func NotInstallText(root string, missing []string) string {
	files := strings.Join(missing, ", ")
	say := func(entry string) string {
		return fmt.Sprintf(words.For(entry).Text("base.not_install"), root, files)
	}
	if l, ok := locale.ByEntry(installinfo.ArchiveLanguage(root)); ok {
		return say(l.Entry)
	}
	var all []string
	for _, l := range locale.All() {
		all = append(all, say(l.Entry))
	}
	return strings.Join(all, " / ")
}
