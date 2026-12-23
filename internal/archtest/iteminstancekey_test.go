package archtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestItemInstanceKeyHasOneBuilder: in pkg/game the only production source
// that formats a value with %#v is the item instance key function and the
// capture comparison in headless.go. An item instance formatted anywhere else
// would key on the native record pointer, which differs per copy.
func TestItemInstanceKeyHasOneBuilder(t *testing.T) {
	root := moduleRootForTest(t)
	allowed := map[string]bool{"consumables.go": true, "headless.go": true}
	list, err := sourceList(root, shippedGo, "pkg/game")
	for _, f := range list {
		path := filepath.Join(root, filepath.FromSlash(f.Rel))
		src := f.Src
		if allowed[filepath.Base(path)] {
			continue
		}
		if strings.Contains(string(src), "%#v") {
			t.Errorf("%s formats a value with %%#v; an item instance key comes from itemCastKey", path)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}
