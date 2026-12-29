package game

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func TestModReferencesBeforeRemovalOrMove(t *testing.T) {
	const talk = "[[node]]\nid = 1\nen = \"Hi\"\nspeaker = 20007\n"
	const voiced = talk + "voice = \"sfx/voice/hello.wav\"\n"
	const voice = "files/common/sfx/voice/hello.wav"
	const pub = "dialogs/pub.toml"
	const other = "maps/other.dialogs/greeting.toml"
	for _, tc := range []struct{ name, file, src string }{
		{"speaker", pub, talk},
		{"free speaker", "route.json", "{"},
		{"shared messages", pub, "[["},
		{"map texts", "maps/other.almx", "bad"},
		{"dialogue", other, "[["},
		{"missing page", "maps/other.text/event01.txt", ""},
		{"talk condition", pub, "[["},
		{"script", "main.star", "def broken("},
		{"scenario", "route.json", "{\"version\":1,\"steps\":"},
		{"invalid step", "route.json", "{\"version\":1,\"steps\":[{\"command\":\"unknown\"}]}"},
		{"unrelated json", "palette.json", "{\"colors\":[1,2]}"},
		{"town steps", "square.json", "{\"town\":\"ford\",\"steps\":[{\"clock\":\"day\",\"run\":[\"walk\"]}]}"},
		{"road", "maps/other.almx", "bad"},
		{"guest", "route.star", "mission = 32"},
		{"replacement", "route.star", "mission = 32"},
		{"keyed offer", "", ""},
		{"map reply", other, "[["},
		{"town reply", pub, "[["},
		{"register", "maps/other.almx", "bad"},
		{"terrain", "maps/other.almx", "bad"},
		{"short map", "maps/m11.almx", "broken"},
		{"own talk", pub, voiced + "[["},
		{"no sound", other, "[["},
		{"other voice", other, voiced},
		{"town voice", "dialogs/other.toml", voiced},
		{"unknown voice", other, "[["},
		{"start", "", ""},
		{"offer companion", "", ""},
		{"reply companion", pub, talk + "[[reply]]\nen = \"Go\"\nwhen = [{ companion = \"peter\", in = \"party\" }]\n"},
		{"portrait", "assets/speakers/shared.png", "picture"},
		{"sound", "assets/creatures/wolf/bark.wav", "sound"},
		{"install sound", "files/common/sfx/wolf.wav", "sound"},
		{"script by key", "scripts/flee.star", "pass"},
		{"copy source", other, talk},
		{"region roster", mod.SpeakersFile, "[["},
		{"cache", other, talk},
		{"maps cached", "", ""},
		{"live dialogue", other, talk},
		{"not a map condition", other, talk + "[[reply]]\nen = \"Go\"\nwhen = [{won = 32}]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			x := &MapInspector{mod: &editorMod{dir: dir}}
			d := &editorModDocument{Files: map[string][]byte{}, Selected: -1}
			w := &editorWorkspaceState{Project: d}
			s := &mapInspectionEdits{inspector: x, workspace: w}
			disk := func(body string) {
				file := filepath.Join(dir, filepath.FromSlash(tc.file))
				if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			switch tc.name {
			case "other voice", "town voice", "unknown voice", "cache":
				disk(tc.src)
				x.mod.files = []string{tc.file}
			case "missing page":
				x.mod.files = []string{tc.file}
			default:
				if tc.file != "" {
					d.Files[tc.file] = []byte(tc.src)
				}
			}
			refs := s.references(w)
			refusal := func(err error, place string) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), place) {
					t.Fatalf("expected refusal naming %q, got %v", place, err)
				}
			}
			switch tc.name {
			case "free speaker":
				x.mod.id = "ambush"
				start := speakerNumberStart(x.mod.id)
				w.Pages = map[string][]byte{"event01.txt": []byte(fmt.Sprintf("<part=1,npc=%d>Hello", start))}
				d.Files[other] = []byte(strings.Replace(talk, "20007", fmt.Sprint(start+1), 1))
				d.Towns = []mod.OfferRecord{{Row: town.OfferRow{Speaker: int(start + 2)}}}
				d.Files["maps/other.almx"] = withInside(t, insideMap(t, true), map[string][]byte{
					"event02.txt": []byte(fmt.Sprintf("<part=1,npc=%d>Hello", start+3)),
				})
				if got, err := s.freeSpeakerNumber(); err != nil || got != start+4 {
					t.Fatalf("number after four references without records: %d, %v", got, err)
				}
				delete(w.Pages, "event01.txt")
				if got, err := s.freeSpeakerNumber(); err != nil || got != start {
					t.Fatalf("speaker number after removing the page: %d, %v", got, err)
				}
			case "shared messages":
				const peer = "maps/peer.almx"
				d.Selected = 0
				d.Missions = []mod.Mission{
					{Key: "here", Map: "maps/here.almx", Texts: "shared/{lang}"},
					{Key: "peer", Map: peer, Texts: "shared/{lang}"},
					{Key: "away", Map: "maps/bad.almx", Texts: "away"},
				}
				d.Files[peer] = copyPagesMap(t)
				d.Files["maps/bad.almx"] = []byte("bad")
				var err error
				s.model, err = x.openModel(insideMap(t, true))
				if err != nil {
					t.Fatal(err)
				}
				owner := ui.InspectionMessageOwner{Kind: ui.KindAction, Index: 0}
				check := func(want uint32) {
					t.Helper()
					if got, err := s.freeMessage(w, owner); err != nil || got != want {
						t.Fatalf("new page %d, want %d, %v", got, want, err)
					}
				}
				check(3)
				if _, read := x.mod.refs.files["maps/bad.almx"]; read {
					t.Fatal("opened a map with a separate page folder")
				}
				d.Files[peer] = insideMap(t, true)
				check(2)
				d.Files["shared/"+x.pageLanguage()+"/event02.txt"] = []byte("held")
				check(3)
				d.Files[peer] = []byte("bad")
				const broken = "maps/alsobad.almx"
				d.Missions = append(d.Missions,
					mod.Mission{Key: "broken", Map: broken, Texts: "shared/{lang}"},
					mod.Mission{Key: "last", Map: "maps/last.almx", Texts: "shared/{lang}"})
				d.Files[broken] = []byte("bad")
				d.Files["maps/last.almx"] = insideMap(t, true)
				w.Pages = map[string][]byte{}
				if got, err := s.addMessageChecked(w, "Hello", false, owner); err != nil || got != 3 || len(w.Pages) != 1 {
					t.Fatalf("new page %d, %v", got, err)
				}
				note := s.SaveNote()
				why := fmt.Sprintf(x.word("editor.refs.shortmap"), 3)
				if strings.Count(note, why) != 2 || !strings.Contains(note, peer) || !strings.Contains(note, broken) || strings.Contains(note, "maps/bad.almx") {
					t.Fatalf("shared page warnings %q", note)
				}
				s.eventNote = "unreadable workspace"
				if _, err := s.addMessageChecked(w, "No", false, owner); err == nil || s.SaveNote() != "" || len(w.Pages) != 1 {
					t.Fatalf("refusal %v, stale note %q", err, s.SaveNote())
				}
				s.eventNote = ""
				d.Missions = d.Missions[:3]
				d.Missions[1].Texts = "elsewhere"
				check(1)
			case "speaker":
				users, err := refs.speakers()
				if err != nil || len(users[20007]) != 1 || users[20007][0] != pub {
					t.Fatalf("users %v, %v", users, err)
				}
			case "map texts", "dialogue", "missing page":
				users, unread := refs.speakers()
				if len(unread) != 1 {
					t.Fatalf("unread %v", unread)
				}
				refusal(unread[0], tc.file)
				if got, err := s.freeSpeakerNumber(); err != nil || got == 0 || !strings.Contains(s.SaveNote(), tc.file) {
					t.Fatalf("speaker %d, %v, note %q", got, err, s.SaveNote())
				}
				if len(users[20007]) != 0 {
					t.Fatal("unread file reported as a user")
				}
			case "talk condition", "script", "scenario", "invalid step":
				err := refs.moveMission(32, 34)
				refusal(err, tc.file)
				if tc.name == "script" {
					refusal(x.inLanguage(err), tc.file+":")
				}
				refusal(s.references(w).moveMission(32, 0), tc.file)
			case "unrelated json", "town steps", "road":
				d.Missions = []mod.Mission{{Key: "next", Number: 40, RoadFrom: 32}}
				refusal(refs.moveMission(32, 0), "road-from")
				if err := refs.moveMission(32, 34); err != nil || d.Missions[0].RoadFrom != 34 {
					t.Fatalf("road %d, %v", d.Missions[0].RoadFrom, err)
				}
			case "guest", "replacement", "keyed offer":
				d.Missions = []mod.Mission{{Kind: mod.MissionReplace, Number: 32, Key: "ford", Map: "maps/ford.almx"}, {Kind: mod.MissionReplace, Number: 33, Key: "next", Map: "maps/next.almx"}}
				d.Selected = 0
				if tc.name == "guest" {
					d.Missions[0].Kind = mod.MissionGuest
				}
				if tc.name == "keyed offer" {
					d.Towns = []mod.OfferRecord{{Row: town.OfferRow{MissionKey: "ford"}}}
				}
				err := s.editModControl(w, "remove", "confirmed")
				if tc.name == "replacement" {
					if err != nil || len(d.Missions) != 1 {
						t.Fatalf("replacement removal %v", err)
					}
				} else if tc.name == "guest" {
					refusal(err, tc.file)
				} else {
					refusal(err, "ford")
				}
			case "map reply", "town reply":
				refusal(refs.globalUsers().err, tc.file)
			case "register":
				users := refs.documentUsers()
				if len(users.unread) != 1 {
					t.Fatalf("unread %v", users.unread)
				}
				refusal(users.unread[0], tc.file)
			case "terrain":
				used, unknown := refs.placements(func(*alm.Map) bool { return true })
				if len(used) != 0 || len(unknown) != 1 {
					t.Fatalf("placed %v, unread %v", used, unknown)
				}
				refusal(unknown[0], tc.file)
			case "short map":
				for _, lang := range []string{"en", "ru"} {
					x.menu = lang
					ask := s.classRemoveAsk(classRemoval{name: "tower", keys: []string{"tower"},
						ordinals: map[string]int{"tower": 0}, first: 1, noun: "structures",
						places: func(*alm.Map, map[int]bool) bool { return false }})
					cause := fmt.Sprintf(x.word("editor.refs.shortmap"), len(tc.src))
					if ask == nil || !strings.Contains(ask.Message, tc.file) || !strings.Contains(ask.Message, cause) {
						t.Fatalf("%s question %#v, want %s and %s", lang, ask, tc.file, cause)
					}
				}
			case "own talk", "no sound":
				if tc.name == "no sound" {
					d.Files[pub] = []byte(talk)
				}
				d.Files[voice] = []byte("hello")
				before := town.OfferRow{Talk: town.TalkDialogue{Name: "pub"}}
				if err := s.dropTalkDialogue(w, before); err != nil || d.Files[pub] != nil || d.Files[voice] == nil {
					t.Fatalf("expected to drop only the talk, files %v, %v", d.Files, err)
				}
			case "other voice", "town voice", "unknown voice":
				d.Files[pub] = []byte(voiced)
				d.Files[voice] = []byte("hello")
				before := town.OfferRow{Talk: town.TalkDialogue{Name: "pub"}}
				err := s.dropTalkDialogue(w, before)
				if tc.name == "unknown voice" {
					refusal(err, tc.file)
					if d.Files[pub] == nil {
						t.Fatal("refusal dropped the dialogue")
					}
				} else if err != nil || d.Files[pub] != nil {
					t.Fatalf("drop %v", err)
				}
				if d.Files[voice] == nil {
					t.Fatal("lost shared voice")
				}
				d.Files[tc.file] = nil
				d.Files[pub] = []byte(voiced)
				if err := s.dropTalkDialogue(w, before); err != nil || d.Files[voice] != nil {
					t.Fatalf("unshared voice stayed, %v", err)
				}
			case "offer companion":
				d.Towns = []mod.OfferRecord{{Row: town.OfferRow{When: []town.OfferCondition{{Companion: "peter", In: town.CompanionInParty}}}}}
				refusal(refs.characterUse("peter"), mod.TownsFile)
			case "reply companion":
				refusal(refs.characterUse("peter"), pub)
				if err := s.references(w).characterUse("john"); err != nil {
					t.Fatal(err)
				}
			case "start":
				d.Missions = []mod.Mission{{Key: "ford", Number: 32, Adjust: []mod.Adjustment{{Character: "peter"}}}}
				refusal(refs.characterUse("peter"), "ford")
				if err := refs.characterUse("john"); err != nil {
					t.Fatal(err)
				}
			case "install sound", "script by key":
				k := kindFiles{s: s, w: w, cleanup: &assetCleanup{}}
				k.cleanAfter("")
				if tc.name == "install sound" {
					k.cleanup.before[mod.CreaturesFile] = []byte("[[creature]]\nsounds = [\"" + tc.file + "\"]\n")
				} else {
					k.cleanup.extra = []string{tc.file}
				}
				if err := k.cleanAssets(); err != nil || d.Files[tc.file] == nil || !mod.KeptByKey(tc.file) {
					t.Fatalf("lost %s read by key, %v", tc.file, err)
				}
			case "portrait", "sound":
				k := kindFiles{s: s, w: w, cleanup: &assetCleanup{}}
				k.cleanAfter("")
				if tc.name == "portrait" {
					k.cleanup.before[mod.SpeakersFile] = []byte("[[speaker]]\npicture = \"" + tc.file + "\"\n")
					d.TownsSource = []byte("[[town]]\nid = 1\npicture = \"" + tc.file + "\"\n")
				} else {
					d.Files[mod.DollsFile] = []byte("[[")
					k.cleanup.before[mod.CreaturesFile] = []byte("[[creature]]\nsounds = [\"" + tc.file + "\"]\n")
					d.Files[mod.SpellsFile] = []byte("[[spell]]\ncast_sound = \"" + tc.file + "\"\n")
				}
				if err := k.cleanAssets(); err != nil || d.Files[tc.file] == nil {
					t.Fatalf("lost shared file, %v", err)
				}
				d.TownsSource = nil
				delete(d.Files, mod.SpellsFile)
				if err := k.cleanAssets(); err != nil || d.Files[tc.file] != nil {
					t.Fatalf("unused file stayed, %v", err)
				}
			case "maps cached":
				x := insideInspector(t)
				x.mod = s.inspector.mod
				s.inspector = x
				raw := insideMap(t, true)
				for i := range 40 {
					d.Files[fmt.Sprintf("maps/test%02d.almx", i)] = raw
				}
				if _, err := s.references(w).speakers(); err != nil {
					t.Fatal(err)
				}
				saved := s.references(w).file("maps/test00.almx").level
				first := s.references(w).levels()
				if saved == nil || len(first) == 0 || first[0] != saved {
					t.Fatal("map opened for speaker references was not reused")
				}
				if len(first) != 40 {
					t.Fatalf("maps %d", len(first))
				}
				again := s.references(w).levels()
				for i, one := range first {
					if one.err != nil || one != again[i] {
						t.Fatalf("map %s was unreadable or reopened: %v", one.rel, one.err)
					}
				}
				rel := first[0].rel
				d.Files[rel] = []byte("broken")
				if changed := s.references(w).levels(); changed[0].err == nil || changed[1] != first[1] {
					t.Fatal("draft did not invalidate just its map")
				}
				d.Loose = rel
				s.model = first[0].model.Clone()
				if open := s.references(w).levels()[0]; !open.open || open.err != nil {
					t.Fatal("the current editor did not replace the file")
				}
				d.Loose = first[1].rel
				if next := s.references(w).levels(); next[0].err == nil || !next[1].open {
					t.Fatal("tab switch kept the old map")
				}
				d.Files[rel] = raw
				if restored := s.references(w).levels()[0]; restored.err != nil {
					t.Fatal(restored.err)
				}
			case "live dialogue":
				d.Loose = "maps/other.almx"
				w.Dialogues = map[string][]byte{"greeting": nil}
				users, err := s.references(w).speakers()
				if err != nil || len(users[20007]) > 0 {
					t.Fatalf("deleted talk retained: %v %v", users, err)
				}
				w.Dialogues["greeting"] = []byte(talk)
				if users, err = s.references(w).speakers(); err != nil || len(users[20007]) != 1 {
					t.Fatalf("restored talk: %v %v", users, err)
				}
			case "not a map condition":
				if err := refs.moveMission(32, 34); err != nil {
					t.Fatal(err)
				}
				users, err := refs.speakers()
				if err != nil || len(users[20007]) != 1 || users[20007][0] != tc.file {
					t.Fatalf("lost speaker of a readable map dialogue: %v, %v", users, err)
				}
			case "copy source":
				loose := &mapInspectionEdits{inspector: &MapInspector{}}
				talkFile := loose.references(nil).clipDialogue(map[string][]byte{"hello": []byte(talk)}, "hello")
				if _, err := talkFile.dialogueData(); err != nil || talkFile.rel != "hello.toml" || len(talkFile.speakerRefs(loose.inspector)[20007]) != 1 {
					t.Fatalf("standalone dialogue %q, speakers %v, error %v", talkFile.rel, talkFile.speakers, err)
				}
				dest := refs.file(other)
				folder := t.TempDir()
				writeTestPlayInput(t, filepath.Join(folder, other), []byte(strings.Replace(talk, "20007", "20008", 1)))
				tree, err := mod.OpenTree(folder)
				if err != nil {
					t.Fatal(err)
				}
				source := copyReferences(tree, []string{other})
				file := source.file(other)
				if len(file.speakerRefs(x)[20008]) != 1 || file.speakerErr != nil {
					t.Fatalf("source speakers %v, %v", file.speakers, file.speakerErr)
				}
				if got := s.references(w).file(other); got != dest || len(got.speakerRefs(x)[20007]) != 1 {
					t.Fatal("source displaced the held dialogue")
				}
			case "region roster":
				p := &regionPlan{source: refs, refs: map[copyReference]uint32{}}
				clip := &selectionClip{host: s}
				p.planSpeakers(clip, s)
				if len(p.Refused) != 0 {
					t.Fatalf("unrelated roster blocked a copy: %v", p.Refused)
				}
				p.speaker(20007)
				p.planSpeakers(clip, s)
				if !strings.Contains(strings.Join(p.Refused, " "), tc.file) {
					t.Fatalf("missing source file in %v", p.Refused)
				}
			case "cache":
				first := refs.file(tc.file)
				if _, err := refs.speakers(); err != nil {
					t.Fatal(err)
				}
				if got := s.references(w).file(tc.file); got != first || got.dialogue == nil {
					t.Fatal("unchanged dialogue parsed again")
				}
				file := filepath.Join(dir, filepath.FromSlash(tc.file))
				stamp, err := os.Stat(file)
				if err != nil {
					t.Fatal(err)
				}
				disk(strings.Replace(talk, "20007", "20008", 1))
				if err := os.Chtimes(file, stamp.ModTime(), stamp.ModTime()); err != nil {
					t.Fatal(err)
				}
				if users, err := s.references(w).forChange().speakers(); err != nil || len(users[20008]) == 0 {
					t.Fatalf("missed external edit: %v %v", users, err)
				}
				disk("[[")
				if _, unread := s.references(w).speakers(); len(unread) != 1 {
					t.Fatalf("unread %v", unread)
				} else {
					refusal(unread[0], tc.file)
				}
				d.Files[tc.file] = []byte(talk)
				if _, err := s.references(w).speakers(); err != nil {
					t.Fatal(err)
				}
				d.Files[tc.file][0] = '!'
				if _, unread := s.references(w).speakers(); len(unread) != 1 {
					t.Fatalf("unread %v", unread)
				} else {
					refusal(unread[0], tc.file)
				}
				d.Files[tc.file] = nil
				if _, err := s.references(w).speakers(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
