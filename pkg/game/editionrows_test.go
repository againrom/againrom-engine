package game

import (
	"reflect"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// Each game's edition names its deep rows: the game files, the saved forms,
// the script dialect with its operations, the new map's grammar and the
// spell game. Every lookup answers the row the game ran on before the
// edition named it, and an edition naming no row reads the first game's.
func TestEditionNamesItsDeepRows(t *testing.T) {
	type rows struct {
		files     *gameFiles
		forms     savedForms
		dialect   sim.ScriptDialect
		format    alm.Format
		spellGame rules.SpellGame
	}
	first := rows{&firstGameFiles, firstSavedForms, sim.ScriptROM1, alm.FirstFormat, rules.SpellGameFirst}
	second := rows{&secondGameFiles, secondSavedForms, sim.ScriptROM2, alm.SecondFormat, rules.SpellGameSecond}
	of := func(e base.Edition) rows {
		return rows{editionFiles(e), editionSavedForms(e), editionDialect(e), alm.FormatNamed(e.MapFormat), data.SpellPresentationNamed(e.Spells).Game}
	}
	same := func(a, b rows) bool {
		return a.files == b.files && reflect.ValueOf(a.forms).Pointer() == reflect.ValueOf(b.forms).Pointer() &&
			a.dialect == b.dialect && a.format == b.format && a.spellGame == b.spellGame
	}
	want := map[base.Game]rows{base.GameROM1: first, base.GameROM2: second}
	if len(base.Games()) != len(want) {
		t.Fatalf("games %v", base.Games())
	}
	for _, g := range base.Games() {
		e := g.Edition()
		if got := of(e); !same(got, want[g]) {
			t.Errorf("%s: edition rows %+v, want %+v", g, got, want[g])
		}
		if filesOf(g) != want[g].files || tableFiles(&mapload.Table{Edition: &e}) != want[g].files || tableDialect(&mapload.Table{Edition: &e}) != want[g].dialect {
			t.Errorf("%s: the files or dialect of its table are not its edition's", g)
		}
		if p := data.SpellPresentationOf(want[g].spellGame); p != data.SpellPresentationNamed(e.Spells) {
			t.Errorf("%s: spell game %d presents another set", g, want[g].spellGame)
		}
		if ops := editionDialect(e).Profile().Ops; sim.DialectOf(ops) != want[g].dialect {
			t.Errorf("%s: dialect %d runs operations %d of another dialect", g, editionDialect(e), ops)
		}
	}
	for name, lookup := range map[string]func(base.Edition){
		"files":  func(e base.Edition) { editionFiles(e) },
		"forms":  func(e base.Edition) { editionSavedForms(e) },
		"script": func(e base.Edition) { editionDialect(e) },
		"format": func(e base.Edition) { alm.FormatNamed(e.MapFormat) },
		"spells": func(e base.Edition) { data.SpellPresentationNamed(e.Spells) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("an edition naming no %s row was answered", name)
				}
			}()
			lookup(base.Edition{Files: "rom9", Save: "rom9", Script: "rom9", MapFormat: "rom9", Spells: "rom9"})
		}()
	}
	if err := base.CheckEditions(); err != nil {
		t.Errorf("the games' editions: %v", err)
	}
	if tableFiles(nil) != &firstGameFiles || tableDialect(nil) != sim.ScriptROM1 {
		t.Error("no table is not the first game's")
	}
}
