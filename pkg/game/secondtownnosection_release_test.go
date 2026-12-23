package game

import (
	"bytes"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// R2-ENGINE-343: TALK counts without the section.
func TestReleaseSecondTownLoadWithoutInnSection(t *testing.T) {
	secondGameRoot(t)
	dir := secondMissionSaveDirectory(t)
	f, app := secondTownNew(t, true, false)
	// The shop and the inn refuse SAVE.
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	raw := secondTownNamedSave(t, f, app, dir, "First town")
	secondTownShape(t, raw)

	withSection, a := secondTownCold(t, dir, secondSaveFile(t, dir, "First town"))
	withSectionScreen := withSection.TownScreen()
	a.SetTown(withSectionScreen)
	if err := a.HeadlessActivate("TAVERN"); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessActivate("TALK 517"); err != nil {
		t.Fatal(err)
	}
	if _, open := withSectionScreen.(ui.TownDialogueScreen).TownDialogue(); !open {
		t.Fatal("control: the installed section shows no conversation")
	}
	control := withSection.Town.second.bank

	without := func(f *FrontEnd) {
		fs := f.Archives.Containers.Fork()
		fs.Overlay(mainPrefix+"text/town.txt", func() ([]byte, error) {
			return []byte("#other\r\nunrelated\r\n"), nil
		})
		own := *f.Archives
		own.Containers = fs
		f.Archives = &own
	}
	cold, b := secondTownCold(t, dir, secondSaveFile(t, dir, "First town"), without)
	withoutSectionScreen := cold.TownScreen()
	b.SetTown(withoutSectionScreen)
	if got, _ := cold.Archives.Containers.ReadFile(mainPrefix + "text/town.txt"); bytes.Contains(got, []byte("npc517talk10")) {
		t.Fatal("overlay left the section in place")
	}
	if err := b.HeadlessActivate("TAVERN"); err != nil {
		t.Fatal(err)
	}
	before := cold.Town.second.bank
	if before == control {
		t.Fatal("TALK has not yet changed the bank, the control proves nothing")
	}
	if err := b.HeadlessActivate("TALK 517"); err != nil {
		t.Fatal(err)
	}
	if body, open := withoutSectionScreen.(*townScreen).dialogueBody(); !open || !strings.Contains(body, "Nothing to say") {
		t.Fatalf("a missing section shows %q open %v, want the fixed line", body, open)
	}
	if cold.Town.second.bank != control {
		t.Fatal("TALK without the section did not record the talk as the control did")
	}
}
