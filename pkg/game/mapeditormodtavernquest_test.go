package game

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// tavernQuestPage is one tavern quest row the Towns page added, with a
// speaker record, an imported voice sound and a two-page dialogue in the
// mod's own dialogue folder; it answers the row's key, the speaker's number
// and the voice's install path.
func tavernQuestPage(t *testing.T, h modHarness) (added, speaker, voice string) {
	t.Helper()
	scope := ui.ModTownsScope
	adds(scope, "add", "9")(t, h)
	for _, o := range h.edits().workspace.Project.Towns {
		if o.Row.NPC == 9 {
			added = strings.TrimSuffix(townsOfferName(town.TavernTable.Key(o.Row)), ".")
		}
	}
	if added == "" {
		t.Fatal("Add talk made no offer of NPC 9")
	}
	size := speakerPictureSize()
	h.set(t, ui.ModSpeakersScope, speakersAddKey, facePNGSized(t, size.X, size.Y))
	held := heldSpeakers(t, h.edits())
	if len(held) == 0 {
		t.Fatal("the Speakers page added no record")
	}
	id := int(held[0].ID)
	speaker = strconv.Itoa(id)
	wav := filepath.Join(t.TempDir(), "quest.wav")
	if err := os.WriteFile(wav, speechWAV(1000), 0o600); err != nil {
		t.Fatal(err)
	}
	address, _, err := h.edits().ImportVoice(wav)
	if err != nil || address != "sfx/voice/quest.wav" {
		t.Fatalf("importing a voice: %q, %v", address, err)
	}
	voice = address
	nodes := []map[string]any{
		{"id": 1, "speaker": id, "voice": voice, "text": map[string]string{"en": "Hold the ford.", "ru": "Держи брод."}, "next": 2},
		{"id": 2, "text": map[string]string{"en": "Paid in gold.", "ru": "Плата золотом."}},
	}
	h.must("write_dialogue", map[string]any{"name": "ford", "folder": mod.ModDialogs, "nodes": nodes})
	return added, speaker, voice
}

// A tavern quest row made on the Towns page, with a two-page dialogue in
// the mod's dialogue folder and a voice sound imported as the mod's file,
// round-trips: the saved files load through the tavern and dialogue loaders
// with the same conditions, mission key, payment, lifetime, speaker, talk
// and texts.
func TestATavernQuestMadeOnTheTownsPageRoundTrips(t *testing.T) {
	e, _, dir := handoutEditFixture(t, "english", "")
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	h.x = h.edits().inspector
	scope := ui.ModTownsScope
	added, speaker, voice := tavernQuestPage(t, h)
	pageWrite(t, h, scope, []any{row(added, "missionkey", "first", "payment", "250", "lasts", "1", "talk", "ford", "speaker", speaker)})
	pageWrite(t, h, scope, []any{newRow(added+".addwhen", "won"), newRow(added+".addwhen", "hero")})
	pageWrite(t, h, scope, []any{row(added+".when.1", "won", "20"), row(added+".when.2", "hero", "1")})
	h.set(t, "package", "save", "")
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.ModDialogs+"/ford.toml"))); err != nil {
		t.Fatalf("the saved dialogue: %v", err)
	} else if !bytes.Contains(b, []byte("Hold the ford.")) {
		t.Fatalf("the saved dialogue is %q", b)
	}
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash("files/common/sfx/voice/quest.wav"))); err != nil || len(b) == 0 {
		t.Fatalf("the saved voice: %d bytes, %v", len(b), err)
	}
	_, res := h.loaded(t)
	found := false
	for _, o := range res.Towns.Offers {
		name := strings.TrimSuffix(townsOfferName(town.TavernTable.Key(o.Row)), ".")
		if name != added {
			continue
		}
		found = true
		r := o.Row
		if r.MissionKey != "first" || r.Topic != 10 || r.Talk.Name != "ford" || r.Talk.Mod != "ambush" ||
			r.Lasts != 1 || strconv.Itoa(r.Speaker) != speaker || len(r.When) != 2 ||
			r.When[0].Won != 20 || r.When[1].Hero != town.HeroMage {
			t.Fatalf("the tavern loader finds the quest row %s as %+v", added, o)
		}
	}
	if !found {
		t.Fatalf("the tavern loader finds no row %s in %+v", added, res.Towns.Offers)
	}
	paid := false
	for _, m := range res.Missions.Missions {
		if m.Key == "first" {
			paid = m.Payment != nil && *m.Payment == 250
		}
	}
	if !paid {
		t.Fatalf("the mod reader finds no Payment 250 on mission first: %+v", res.Missions.Missions)
	}
	b := res.Towns.Dialogues["ambush"]["ford"]
	f, err := mod.ParseDialogue("ford.toml", b)
	if err != nil || len(f.Nodes) != 2 {
		t.Fatalf("the dialogue loader reads %s/ford as %+v, %v", mod.ModDialogs, f, err)
	}
	first, second := f.Nodes[0], f.Nodes[1]
	if !first.Speaks || strconv.Itoa(first.Speaker) != speaker || first.Voice != voice ||
		first.Text["en"] != "Hold the ford." || first.Text["ru"] != "Держи брод." || first.Next != second.ID ||
		second.Text["en"] != "Paid in gold." || second.Text["ru"] != "Плата золотом." || second.Voice != "" {
		t.Fatalf("the dialogue loader reads %+v and %+v", first, second)
	}
}

// Deleting the tavern quest row on the Towns page removes the dialogue
// file it named and the voice sound only that dialogue played, with the
// talk texts, in one undo step; one undo brings them back.
func TestDeletingATavernQuestRowRemovesItsFiles(t *testing.T) {
	e, _, dir := handoutEditFixture(t, "english", "")
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	h.x = h.edits().inspector
	scope := ui.ModTownsScope
	added, _, _ := tavernQuestPage(t, h)
	pageWrite(t, h, scope, []any{row(added, "talk", "ford")})
	files := func() []string {
		var out []string
		for name, b := range h.edits().workspace.Project.Files {
			if b == nil {
				continue
			}
			low := strings.ToLower(name)
			if strings.HasSuffix(low, "/ford.toml") || strings.HasSuffix(low, "/quest.wav") || strings.Contains(low, "/inn/npc/npc09m") {
				out = append(out, name)
			}
		}
		return out
	}
	before := files()
	if len(before) != 4 {
		t.Fatalf("the row's files are %v, want the dialogue, the sound and two talk texts", before)
	}
	pageWrite(t, h, scope, []any{map[string]any{"key": added, "remove": true}})
	if left := files(); len(left) != 0 {
		t.Fatalf("deleting the row left %v", left)
	}
	h.must("undo", map[string]any{})
	if back := files(); len(back) != len(before) {
		t.Fatalf("undoing the delete left %v, want %v", back, before)
	}
}
