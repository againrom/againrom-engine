package maptool

import (
	"fmt"
	"os"

	"againrom/pkg/formats/alm"
	"againrom/pkg/game"
	"againrom/pkg/ui"
)

// namesHint is what content and loot say when no game folder names the records.
const namesHint = "names: not shown; add the game folder of this map as the last argument"

// inspectNamed reads the map as the map editor does against the game folder
// root, so classes and items are named from that game's own tables. An empty
// root yields no document.
func inspectNamed(path, root string) (*ui.InspectionDocument, error) {
	if root == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	a, err := game.OpenArchives(root)
	if err != nil {
		return nil, fmt.Errorf("game folder %s: %w", root, err)
	}
	// The other game's tables would name the wrong classes and items.
	if alm.FormatNamed(a.Game().Edition().MapFormat) != alm.FormatOf(data) {
		return nil, fmt.Errorf("game folder %s is of the other game; name the folder of this map's own game", root)
	}
	x, err := game.NewMapInspector(root)
	if err != nil {
		return nil, fmt.Errorf("game folder %s: %w", root, err)
	}
	return x.Open(path)
}

// recordNames are the document's labels of one record kind, by file index.
func recordNames(d *ui.InspectionDocument, kind ui.RecordKind) map[int]string {
	names := map[int]string{}
	if d != nil {
		for _, r := range d.Records {
			if r.Kind == kind {
				names[r.Index] = r.Label
			}
		}
	}
	return names
}

// itemName is the editor's name of an item code, false without a document.
func itemName(d *ui.InspectionDocument, code uint16) (string, bool) {
	if d == nil {
		return "", false
	}
	look, ok := d.Edits.(ui.InspectionItemLook)
	if !ok {
		return "", false
	}
	name, _ := look.ItemLook(int64(code))
	return name, true
}
