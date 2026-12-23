package archtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestOperationVariantsHaveOneRowForm keeps the readings by first parameter
// in Op.Variants: the older command and form fields are not written again.
func TestOperationVariantsHaveOneRowForm(t *testing.T) {
	gone := []string{"CommandSignatures", "CommandWord:", "op.CommandWord", ".FormOf(", "scriptprofile.Form{", "Forms: []", "Commands: groupCommands", "func groupCommand("}
	root := filepath.Join("..", "..")
	for _, dir := range []string{"pkg", "cmd"} {
		list, err := sourceList(root, shippedGo, dir)
		for _, f := range list {
			path := filepath.Join(root, filepath.FromSlash(f.Rel))
			src := f.Src
			for _, g := range gone {
				if strings.Contains(string(src), g) {
					t.Errorf("%s holds %q; an operation's readings by first parameter are Op.Variants", path, g)
				}
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}
