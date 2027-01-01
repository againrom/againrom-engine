package words

import (
	"bufio"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// sameWord maps a site id of the replaced code onto the message id that site
// reads now: the Game Options page draws the game menu's own slower, faster
// and unit words, which the replaced code also held once.
var sameWord = map[string]string{
	"options.slower":       "speed.slower",
	"options.faster":       "speed.faster",
	"tooltip.unit_options": "tooltip.unit",
}

// TestTablesEqualTheReplacedWords checks each historical EN/RU word against
// testdata/replaced.tsv and rejects English ids absent from that dump.
// editorPrefix starts every id of the map editor's own words.
const editorPrefix = "editor."

// recaptioned holds ids whose words were changed on purpose after the dump:
// the shortcut slots now serve books and inventory, not spells only, and the
// owner named the support setting anew. A row led by a language holds for that
// language alone.
var recaptioned = map[string]bool{"load.mods.changed_hint": true, "load.mods.layer": true, "keys.action.spell": true, "options.autocast": true,
	"ru options.autocast_minimum": true, "ru options.autocast_maximum": true,
	"ru options.loot_dots": true, "ru options.pathfinding": true, "ru tooltip.delay": true, "ru tooltip.delay_options": true}

// laterIDs are ids authored after the dump, like the editor words.
var laterIDs = map[string]bool{
	"load.mods.number": true, "load.mods.trigger": true, "load.mods.reset": true, "load.mods.unit": true, "load.mods.on_ground": true,
	"load.mods.unnamed_settings": true,
	"load.mods.ground":           true, "load.mods.creature": true, "load.mods.building": true, "load.mods.class": true,
	"load.mods.size": true, "load.mods.kept": true, "load.mods.kept_creature": true, "load.mods.back_creature": true,
	"load.mods.kept_building": true, "load.mods.back_building": true, "load.mods.expired_building": true, "load.mods.kept_unread": true,
	"load.mods.expired_creature": true, "load.mods.cast": true, "load.mods.goal": true, "load.mods.unheld": true, "load.mods.waits": true,
	"load.mods.no_mission": true, "load.mods.no_party": true,
	"load.mods.global": true, "load.mods.register": true, "load.mods.report": true, "load.mods.unread": true,
	"load.mods.item_number": true, "load.mods.town": true, "load.mods.town_moved": true, "load.mods.main": true,
	"load.mods.map": true, "load.mods.guest_gone": true, "load.mods.guest_moved": true, "load.mods.kept_item": true, "load.mods.kept_ground": true, "load.mods.kept_spell": true,
	"load.mods.kept_state": true, "load.mods.back_item": true, "load.mods.back_worn": true, "load.mods.back_ground": true,
	"load.mods.back_spell": true, "load.mods.back_state": true, "load.mods.expired_item": true, "load.mods.expired_spell": true,
	"load.roles.title": true, "load.roles.row": true,
	"load.part.title": true, "load.part.town": true, "load.part.mission": true, "load.part.chance": true,
	"menu.mods": true, "menu.mod_close": true,
	"mods.room.body": true, "mods.room.reaction": true, "mods.room.mind": true, "mods.room.spirit": true,
	"mods.room.exit": true, "mods.room.pack": true, "mods.room.book": true, "mods.room.previous": true,
	"mods.act.pay": true, "mods.act.value": true, "mods.act.item": true, "mods.act.pack": true, "mods.act.unavailable": true,
	"mods.act.visit": true, "mods.act.handler": true, "mods.act.large": true, "mods.act.gone": true, "load.mods.press": true,
	"mods.act.setting": true, "mods.act.state": true, "mods.act.enchant": true,
	"mods.act.fallen": true,
	"mods.act.map":    true, "mods.act.chance": true, "mods.act.cell": true, "mods.act.owner": true, "mods.act.limit": true, "mods.act.diplomacy": true,
	"mods.act.unit": true, "mods.act.hero": true, "mods.act.mission": true, "mods.act.aim": true, "mods.act.target": true, "mods.act.spells": true,
	"mods.act.order_owner": true, "mods.act.order_target": true, "mods.act.order_mission": true,
	"mods.room.next": true, "mods.room.character": true,
	"mods.town.any": true, "mods.town.fighter": true, "mods.town.mage": true,
	"mods.all_lines": true, "mods.set.name": true, "mods.set.record": true, "mods.set.clear": true, "mods.set.take": true, "mods.set.held": true, "mods.failed": true, "mods.map_lines": true, "mods.corner.next": true, "mods.need.any": true, "mods.need.fighter": true, "mods.need.mage": true, "mods.number": true, "mods.refused": true, "mods.settings": true,
	"keys.action.traffic": true, "traffic.in": true, "traffic.current": true, "traffic.average": true, "traffic.maximum": true, "traffic.unit": true,
	"load.mods.spell": true, "mission.unknown.class": true, "load.mods.material": true, "load.mods.kept_material": true, "load.mods.hire": true, "load.mods.kept_hire": true, "load.mods.own_hire": true, "load.mods.back_material": true, "item.material.adjective_endings": true, "item.material.noun_endings": true, "keys.action.message-colours": true, "options.message_colours": true, "keys.action.unit-names": true, "keys.action.map-debug": true, "options.unit_names": true, "keys.action.bind-item": true, "keys.action.bind-spell": true,
	"characters.changed": true,
	"characters.retry":   true,
	"characters.discard": true,
	"characters.title":   true, "characters.ok": true, "characters.new": true, "characters.left": true,
	"characters.full": true, "characters.unstored": true, "characters.unheld": true, "characters.unwritten": true, "characters.unusable": true, "connect.protocol": true,
	"gold.title": true, "quick.save_unavailable": true, "quick.load_unavailable": true, "save.nowhere": true, "save.installed": true, "save.installed_kept": true,
	"save.overwrite.ask": true, "load.worn.title": true, "load.worn.hint": true, "load.worn.pack": true,
	"load.bodies.title": true, "load.bodies.row": true, "load.lost.title": true, "load.lost.row": true,
	"load.err.notown": true, "load.err.nogame": true, "options.not_saved": true, "options.changed": true, "load.header": true,
	"load.window.title": true, "load.window.subtitle": true, "load.window.confirm": true,
	"mapchoice.title": true, "mapchoice.title.play": true, "mapchoice.ok": true, "mapchoice.cancel": true,
	"mapchoice.level": true, "mapchoice.level.1": true, "mapchoice.level.2": true,
	"mapchoice.level.3": true, "mapchoice.level.4": true,
	"mapchoice.col.name": true, "mapchoice.col.size": true, "mapchoice.col.level": true,
	"mapchoice.chat": true, "mapchoice.players": true,
	"mapchoice.empty": true, "mapchoice.received": true, "session.return": true,
	"session.score.team": true,
	"autocast.choose":    true, "autocast.manual": true, "help.autocastseries": true,
	"options.autocast_hint": true, "options.autocast_hint_off": true,
	"session.net.left": true, "session.net.lost": true, "session.net.desync": true,
	"session.net.waits": true,
	"connect.local":     true, "connect.unreachable": true, "connect.fetchmap": true, "connect.othergame": true, "connect.otherbuild": true, "connect.othermods": true, "connect.otherdata": true, "connect.samename": true, "connect.nomap": true, "connect.full": true, "connect.refused": true, "connect.over": true, "session.net.nomap": true,
	"dialogue.answers": true, "dialogue.answered": true, "spell.areaWait": true,
	"mapchoice.toostrong": true, "mapchoice.tooweak": true,
	"mapchoice.otherstrong": true, "mapchoice.otherweak": true,
	"quick.save_failed": true, "quick.load_done": true, "quick.load_failed": true,
	"quick.load_fallback": true, "save.recovery": true, "save.other.title": true, "save.other.line": true,
	"picker.title": true, "picker.help": true, "picker.none": true, "picker.extent": true, "picker.refuse.loader": true,
	"chargen.refuse.hero": true, "chargen.refuse.spread": true, "chargen.refuse.begin": true, "chargen.refuse.name": true,
	"chargen.refuse.reserved": true, "chargen.refuse.row": true, "load.failure.damaged": true, "load.failure.other_game": true, "load.failure.newer": true, "load.failure.refused": true, "load.failure.gone": true, "load.failure.held": true, "save.unread": true,
	"town.book.page": true, "town.potion.failed": true, "town.train.failed": true, "item.on_kill": true, "item.on_struck": true, "item.chance": true,
	"autosave.timed_failed": true, "autosave.mission_start_failed": true, "autosave.town_leave_failed": true, "autosave.stopped": true,
	"autosave.timed_sequence_exhausted": true, "autosave.timed_slots_protected": true,
	"autosave.options_unreadable": true,
	"ending.profile_read":         true, "ending.install_read": true, "ending.profile_write": true,
	"quick.save_no_dir": true, "quick.save_sequence_exhausted": true, "quick.save_slots_protected": true, "quick.load_none": true,
	"diplomacy.visible": true, "diplomacy.disconnect": true, "diplomacy.disconnect.ask": true, "session.net.kicked": true, "session.net.removed": true, "session.net.returned": true,
	"save.refused.no_game": true, "save.refused.completed": true, "save.refused.world_map_return": true,
	"save.refused.list_map": true, "save.refused.passage": true, "save.refused.changed": true,
	"save.refused.outside": true, "save.earlierfile": true,
	"save.refused.label_rune": true, "save.refused.bad_name": true, "save.refused.control_char": true,
	"save.refused.reserved_name": true, "save.refused.choose_dir": true, "save.refused.read_only": true, "save.moved.title": true, "save.moved.line": true,
	"save.refused.room": true, "save.refused.disk_full": true, "save.refused.dir_gone": true,
	"save.refused.file_held": true, "save.refused.disk_full_restore": true, "save.refused.read_only_restore": true,
	"save.refused.file_held_restore": true, "save.refused.dir_gone_restore": true, "save.refused.saves_folder": true,
	"sound.fault.title": true, "sound.fault.line": true, "sound.fault.none": true,
	"crash.title": true, "crash.line": true,
	"base.not_install": true,
	"win.loss.changes": true, "win.loss.party": true, "win.loss.companion": true, "win.loss.next": true, "win.loss.next.town": true, "win.loss.waiting": true, "win.loss.all": true}

func TestTablesEqualTheReplacedWords(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "replaced.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	seen := map[string]bool{}
	perLang := map[string]int{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.SplitN(line, "\t", 3)
		if len(cols) != 3 {
			t.Fatalf("malformed row %q", line)
		}
		want, err := strconv.Unquote(cols[2])
		if err != nil {
			t.Fatalf("row %q: %v", line, err)
		}
		id := cols[1]
		if to, ok := sameWord[id]; ok {
			id = to
		}
		entry := map[string]string{"en": "english", "ru": "russian"}[cols[0]]
		if recaptioned[id] || recaptioned[cols[0]+" "+id] {
			// The caption was changed on purpose after the dump.
		} else if got := For(entry).Text(id); got != want {
			t.Errorf("%s %s = %q, the replaced code drew %q", cols[0], id, got, want)
		}
		seen[id] = true
		perLang[cols[0]]++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	ids, err := IDs(Engine())
	if err != nil {
		t.Fatal(err)
	}
	// Editor words and the shared smoothing caption are authored here.
	fresh := 0
	for _, id := range ids {
		if strings.HasPrefix(id, editorPrefix) || strings.HasPrefix(id, "inn.") || strings.HasPrefix(id, "mapdebug.") || id == "options.smoothing" || laterIDs[id] {
			fresh++
			continue
		}
		if !seen[id] {
			t.Errorf("English id %s is a word the replaced code did not draw", id)
		}
	}
	if len(seen) != len(ids)-fresh || perLang["en"] != perLang["ru"] {
		t.Errorf("ids: dump %d, table %d; rows en %d, ru %d", len(seen), len(ids), perLang["en"], perLang["ru"])
	}
	t.Logf("%d message ids; %d site rows per language", len(ids), perLang["en"])
}

// TestShippedTablesLackNoID reports, per shipped table, the English ids it
// lacks; those draw in English. English and Russian lack none.
func TestShippedTablesLackNoID(t *testing.T) {
	langs := Languages()
	if !slices.Equal(langs, []string{"en", "ru"}) {
		t.Fatalf("shipped tables %v, want [en ru]", langs)
	}
	for _, lang := range langs {
		lacking, err := Lacking(Engine(), lang)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s lacks %d ids: %v", lang, len(lacking), lacking)
		if len(lacking) != 0 {
			t.Errorf("table %s lacks %v", lang, lacking)
		}
	}
}

func TestAThirdLanguageIsATableAndFallsBackToEnglish(t *testing.T) {
	fsys := fstest.MapFS{
		"text/en/strings.toml": {Data: []byte("\"a\" = \"A\"\n\"b\" = \"B\"\n")},
		"text/xx/strings.toml": {Data: []byte("# synthetic\n\"a\" = \"xa\"\n")},
	}
	b, err := Load(fsys, "xx")
	if err != nil {
		t.Fatal(err)
	}
	if b.Lang() != "xx" || b.Text("a") != "xa" || b.Text("b") != "B" || b.Text("c") != "c" {
		t.Fatalf("xx book: lang %q a=%q b=%q c=%q", b.Lang(), b.Text("a"), b.Text("b"), b.Text("c"))
	}
	lacking, err := Lacking(fsys, "xx")
	if err != nil || !slices.Equal(lacking, []string{"b"}) {
		t.Fatalf("xx lacks %v (%v), want [b]", lacking, err)
	}
	if _, err := Load(fstest.MapFS{"text/xx/strings.toml": {Data: []byte("[t]\n")}}, "xx"); err == nil {
		t.Fatal("a table holding a table header loaded")
	}
}

func TestLanguageReadsTheInstallEntry(t *testing.T) {
	for entry, want := range map[string]string{"": "en", "english": "en", "russian": "ru", "xx": "xx"} {
		if got := Language(entry); got != want {
			t.Errorf("Language(%q) = %q, want %q", entry, got, want)
		}
	}
	if (Book{}).Lang() != English || (Book{}).Text("save.title") != For("english").Text("save.title") {
		t.Fatal("the zero Book is not English")
	}
	if For("language selector 2").Text("save.title") != For("").Text("save.title") {
		t.Fatal("a language without a table did not read English")
	}
}

// TestEveryUsedIDIsInTheEnglishTable reads the production sources of pkg/ui, pkg/modrt,
// pkg/sim and pkg/game for word lookups by a literal id: Text, word and menuWord, and a
// literal id in a field word or ...Word of a literal, assigned to a field word,
// or in a list whose name ends in Words. Every id read is in the English table, and every English id is read.
func TestEveryUsedIDIsInTheEnglishTable(t *testing.T) {
	ids, err := IDs(Engine())
	if err != nil {
		t.Fatal(err)
	}
	table := map[string]bool{}
	for _, id := range ids {
		table[id] = true
	}
	used := map[string]bool{}
	// Ids built as a literal prefix plus a key (`"editor.mod." + key`) are
	// read by prefix; the scan cannot see which keys reach them.
	var prefixes []string
	for _, dir := range []string{"../ui", "../game", "../mapload", "../mapedit", "../scriptprofile", "../mod", "../modrt", "../sim"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				var args []ast.Expr
				switch n := n.(type) {
				case *ast.KeyValueExpr:
					if key, ok := n.Key.(*ast.Ident); ok {
						// A kind of record of a mod page reads the ids its words head.
						if lit, ok := n.Value.(*ast.BasicLit); ok && key.Name == "words" {
							args = append(args, &ast.BinaryExpr{X: lit, Op: token.ADD})
						}
						if key.Name == "lacks" {
							args = append(args, n.Value)
						}
						switch {
						case key.Name == "word" || key.Name == "CopyRefused" || strings.HasSuffix(key.Name, "Word"):
							args = append(args, n.Value)
						case editorID(n.Value) && (key.Name == "label" || key.Name == "title" || key.Name == "help"):
							args = append(args, n.Value)
						case key.Name == "Hint" || key.Name == "sceneryLabel" || key.Name == "sceneryDetail":
							args = append(args, n.Value)
						case key.Name == "Label" || key.Name == "NoTip" || key.Name == "save" || key.Name == "refusal" || key.Name == "Refusal" || key.Name == "terrainRefusal" || key.Name == "scriptRefusal" || key.Name == "undecoded" || key.Name == "unstated":
							args = append(args, n.Value)
						case slices.Contains([]string{"off", "on", "note", "unnumber", "unitBookNote", "head", "scaling", "named", "missing", "stockUnavailable", "stockOther"}, key.Name):
							args = append(args, n.Value)
						case key.Name == "itemSuits":
							if list, ok := n.Value.(*ast.CompositeLit); ok {
								for _, suit := range list.Elts {
									if pair, ok := suit.(*ast.CompositeLit); ok && len(pair.Elts) == 2 {
										args = append(args, pair.Elts[1])
									}
								}
							}
						case strings.HasSuffix(key.Name, "Words") || key.Name == "Heads":
							if list, ok := n.Value.(*ast.CompositeLit); ok {
								args = append(args, list.Elts...)
							}
						}
					}
				case *ast.CallExpr:
					sel, ok := n.Fun.(*ast.SelectorExpr)
					if ok && sel.Sel.Name == "modGone" && len(n.Args) >= 1 {
						args = append(args, n.Args[0])
					}
					if ok && (sel.Sel.Name == "say" || sel.Sel.Name == "sessionWord") && len(n.Args) >= 1 {
						args = append(args, n.Args[0])
					}
					if ok && sel.Sel.Name == "tail" && len(n.Args) == 2 {
						args = append(args, n.Args[1])
					}
					if ok && len(n.Args) == 1 && (sel.Sel.Name == "Text" || sel.Sel.Name == "word" || sel.Sel.Name == "Word" || sel.Sel.Name == "plainWord" || sel.Sel.Name == "menuWord" || sel.Sel.Name == "goldWord") {
						args = append(args, n.Args[0])
					}
					if fn, ok := n.Fun.(*ast.Ident); ok && (fn.Name == "wordChoices" || fn.Name == "num" || fn.Name == "choice") {
						args = append(args, n.Args...)
					}
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "pageOwn" {
						args = append(args, &ast.BinaryExpr{X: n.Args[0], Op: token.ADD})
					}
					if fn, ok := n.Fun.(*ast.Ident); ok && (fn.Name == "word" || fn.Name == "text") && len(n.Args) == 1 {
						args = append(args, n.Args[0])
					}
					if ok && (sel.Sel.Name == "wordChoices" || sel.Sel.Name == "num" || sel.Sel.Name == "choice" || sel.Sel.Name == "plainWord") {
						args = append(args, n.Args...)
					}
					// The names a table gives are words under a prefix.
					if ok && sel.Sel.Name == "tableWord" && len(n.Args) == 2 {
						args = append(args, &ast.BinaryExpr{X: n.Args[0], Op: token.ADD})
					}
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "serverIDCatalog" {
						args = append(args, n.Args...)
					}
					// wordErr(id, figures...) holds the id the editor reads in
					// its language.
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "wordErr" && len(n.Args) >= 1 {
						args = append(args, n.Args[0])
					}
					// replyIssues(issues, dialogue, id, foreign) holds the id of the
					// issue it adds.
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "replyIssues" && len(n.Args) == 4 {
						args = append(args, n.Args[2])
					}
					// wordCause(err, id, figures...) and wordRef(id) hold ids
					// the editor reads in its language.
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "wordCause" && len(n.Args) >= 2 {
						args = append(args, n.Args[1])
					}
					// secondWord(condition, id) forms the second game's word id.
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "secondWord" && len(n.Args) == 2 {
						if cond, ok := n.Args[0].(*ast.Ident); ok {
							if num, ok := n.Args[1].(*ast.BasicLit); ok {
								kind := "action"
								if cond.Name == "true" {
									kind = "check"
								}
								args = append(args, &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote("editor.second." + kind + "." + num.Value)})
							}
						}
					}
					// answererLine(id, who, selector) holds the id of its line.
					if ok && sel.Sel.Name == "answererLine" && len(n.Args) == 3 {
						args = append(args, n.Args[0])
					}
					// words.Refuse(id, figures...) holds a refusal's id.
					if ok && sel.Sel.Name == "Refuse" && len(n.Args) >= 1 {
						args = append(args, n.Args[0])
					}
					if ok && sel.Sel.Name == "Or" && len(n.Args) == 2 {
						args = append(args, n.Args[1])
					}
					if ok && sel.Sel.Name == "records" && len(n.Args) == 1 {
						args = append(args, n.Args[0])
					}
					if ok && sel.Sel.Name == "addMenuNotice" && len(n.Args) >= 2 {
						args = append(args, n.Args[0], n.Args[1])
					}
					if ok && sel.Sel.Name == "wordChoice" && len(n.Args) == 2 {
						args = append(args, n.Args[1])
					}
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "worded" && len(n.Args) == 2 {
						args = append(args, n.Args[1])
					}
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "wordRef" && len(n.Args) == 1 {
						args = append(args, n.Args[0])
					}
					// lifted(err, id, figures...) holds the id the editor reads
					// in its language.
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "lifted" && len(n.Args) >= 2 {
						args = append(args, n.Args[1])
					}
				case *ast.AssignStmt:
					// A word id held in a local named key or word, or in a field word.
					if len(n.Lhs) == len(n.Rhs) {
						for i, l := range n.Lhs {
							if name, ok := l.(*ast.Ident); ok && (name.Name == "key" || name.Name == "word") {
								args = append(args, n.Rhs[i])
							}
							if sel, ok := l.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Label" || sel.Sel.Name == "word" || editorID(n.Rhs[i]) && (sel.Sel.Name == "title" || sel.Sel.Name == "help")) {
								args = append(args, n.Rhs[i])
							}
						}
					}
				case *ast.ValueSpec:
					for i, v := range n.Values {
						if typ, ok := n.Type.(*ast.Ident); editorID(v) || ok && typ.Name == "winLoss" {
							args = append(args, v)
						}
						list, ok := v.(*ast.CompositeLit)
						if ok && i < len(n.Names) && strings.HasSuffix(n.Names[i].Name, "Words") {
							// A table of words holds its ids as elements,
							// map values or the fields of an element.
							var gather func(elts []ast.Expr)
							gather = func(elts []ast.Expr) {
								for _, x := range elts {
									if kv, ok := x.(*ast.KeyValueExpr); ok {
										x = kv.Value
									}
									if inner, ok := x.(*ast.CompositeLit); ok {
										gather(inner.Elts)
										continue
									}
									args = append(args, x)
								}
							}
							gather(list.Elts)
						}
					}
				}
				for _, arg := range args {
					if sum, ok := arg.(*ast.BinaryExpr); ok && sum.Op == token.ADD {
						if head, ok := sum.X.(*ast.BasicLit); ok && head.Kind == token.STRING {
							if prefix, err := strconv.Unquote(head.Value); err == nil {
								prefixes = append(prefixes, prefix)
							}
						}
					}
					lit, ok := arg.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					id, err := strconv.Unquote(lit.Value)
					if err != nil || !strings.Contains(id, ".") || strings.ContainsAny(id, " /\\") {
						continue
					}
					// A format id read with a figure (CommandWord) is read by its
					// literal prefix, like a prefix plus a key.
					if head, _, found := strings.Cut(id, "%d"); found {
						prefixes = append(prefixes, head)
						continue
					}
					used[id] = true
					// A row of a mod page names its word below its kind's words.
					if strings.HasPrefix(filepath.Base(name), "mapeditormod") && !strings.HasPrefix(id, "editor.") &&
						slices.ContainsFunc(ids, func(full string) bool {
							return strings.HasPrefix(full, "editor.") && strings.HasSuffix(full, "."+strings.TrimPrefix(id, "."))
						}) {
						continue
					}
					if !table[id] {
						t.Errorf("%s reads %q, which the English table lacks", filepath.Base(name), id)
					}
				}
				return true
			})
		}
	}
	screens, err := filepath.Glob(filepath.Join("../ui/screens", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range screens {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		for _, id := range screenWordIDs(doc) {
			used[id] = true
			if !table[id] {
				t.Errorf("%s names %q, which the English table lacks", filepath.Base(name), id)
			}
		}
	}
	var unused []string
	for _, id := range ids {
		// itemGroupWord forms these ids from the decoder's row keys; the
		// pkg/game test TestEditorItemWordsAreExactlyTheKeysTheDecoderProduces
		// holds them to those keys.
		if strings.HasPrefix(id, "editor.item.kind.") || strings.HasPrefix(id, "editor.item.material.") || strings.HasPrefix(id, "editor.item.tier.") {
			continue
		}
		// The base menu action table holds these two as positional struct
		// fields, which the scan above does not read.
		if id == "mission.abandon" || id == "mission.abandon.confirm" {
			continue
		}
		// The brush mask table holds its two words as struct fields, and the
		// variant grid reads its heads and their tips through a range
		// variable.
		if id == "editor.brush.mask.all" || id == "editor.brush.mask.water" || strings.HasPrefix(id, "editor.brush.variants.") {
			continue
		}
		// So does the table of map properties, which reads the help word of
		// each by its suffix.
		if head := strings.TrimSuffix(id, ".help"); head == "editor.meta.level" || head == "editor.meta.players" {
			continue
		}
		// The character store's game rows hold the list's last row word as a
		// struct field.
		if id == "characters.new" {
			continue
		}
		// The rows of Game Options hold their hints as struct fields.
		if strings.HasPrefix(id, "options.autocast_hint") {
			continue
		}
		// The question about units given to another owner or group holds its
		// button's word in a variable.
		if id == "editor.group.warngo" || id == "editor.owner.warngo" {
			continue
		}
		// The place windows of the editor take their help word as an argument.
		if id == "editor.bar.sacks.help" || id == "editor.cast.palette.help" {
			continue
		}
		prefixed := false
		for _, prefix := range prefixes {
			prefixed = prefixed || strings.HasPrefix(id, prefix)
		}
		if prefixed {
			continue
		}
		if !used[id] {
			unused = append(unused, id)
		}
	}
	sort.Strings(unused)
	if len(unused) != 0 {
		t.Errorf("English ids no production source reads: %v", unused)
	}
}

// editorID reports a literal id of the editor's words.
func editorID(x ast.Expr) bool {
	id, ok := x.(*ast.BasicLit)
	return ok && strings.HasPrefix(id.Value, `"editor.`)
}

// screenWordIDs are the word ids an editor window description names: its
// title, help, labels, hints, tabs, column heads, button and sample words.
func screenWordIDs(doc any) []string {
	var ids []string
	switch v := doc.(type) {
	case map[string]any:
		for k, x := range v {
			switch k {
			case "title", "titleHelp", "label", "hint", "help", "word", "head":
				if id, ok := x.(string); ok && id != "" {
					ids = append(ids, id)
				}
				continue
			case "tabs", "words":
				var list []any
				if m, ok := x.(map[string]any); ok {
					for _, w := range m {
						list = append(list, w)
					}
				} else if l, ok := x.([]any); ok {
					list = l
				}
				for _, w := range list {
					if id, ok := w.(string); ok {
						ids = append(ids, id)
					}
				}
				continue
			}
			ids = append(ids, screenWordIDs(x)...)
		}
	case []any:
		for _, x := range v {
			ids = append(ids, screenWordIDs(x)...)
		}
	}
	return ids
}
