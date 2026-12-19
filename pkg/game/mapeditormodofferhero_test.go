package game

import (
	"strings"
	"testing"

	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// A tavern row made on the Towns page takes a class and a sex from the row's
// own choices; the saved mod loads the row with both, and the choices clear
// back to every hero.
func TestAnOfferRowOnTheTownsPageTakesClassAndSex(t *testing.T) {
	e, _, dir := handoutEditFixture(t, "english", "")
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	h.x = h.edits().inspector
	scope := ui.ModTownsScope
	adds(scope, "add", "9")(t, h)
	added := ""
	for _, o := range h.edits().workspace.Project.Towns {
		if o.Row.NPC == 9 {
			added = strings.TrimSuffix(townsOfferName(town.TavernTable.Key(o.Row)), ".")
		}
	}
	if added == "" {
		t.Fatal("Add talk made no offer of NPC 9")
	}
	pageWrite(t, h, scope, []any{row(added, "class", "1", "sex", "2")})
	if w, ok := secondEditorTables.heroWord("sex", "2"); !ok || w != "female" {
		t.Fatalf("the second game offers no sex choice: %q %v", w, ok)
	}
	h.set(t, "package", "save", "")
	_, res := h.loaded(t)
	for _, o := range res.Towns.Offers {
		if strings.TrimSuffix(townsOfferName(town.TavernTable.Key(o.Row)), ".") != added {
			continue
		}
		class, sex := o.Row.Stated(town.FormClass), o.Row.Stated(town.FormSex)
		if len(class) != 1 || class[0].Hero != town.HeroWarrior || len(sex) != 1 || sex[0].Hero != town.HeroFemale {
			t.Fatalf("the loader finds class %+v and sex %+v", class, sex)
		}
		return
	}
	t.Fatalf("the loader finds no row %s", added)
}
