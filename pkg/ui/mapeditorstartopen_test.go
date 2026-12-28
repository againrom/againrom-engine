package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/pathdialog"
	"againrom/pkg/render/terrain"
	"againrom/pkg/words"
)

// startWithServerEditor is an editor as it starts at 1920 by 1080 with two
// maps, and the connection rows it keeps when it starts with its MCP server.
func startWithServerEditor(t *testing.T, server bool) *MapEditor {
	t.Helper()
	maps := []EditorMap{{Key: "new/32x32", Label: "New map 32 x 32"}, {Key: "scenario/10.alm", Label: "The First Contact (10.alm)"}}
	e := NewMapEditor(panelFont(), maps, nil)
	e.SetWords(words.For("en"))
	e.Layout(1920, 1080)
	if server {
		e.SetMCPConnection("MCP http://127.0.0.1:8765/mcp",
			MCPDetail{Value: "http://127.0.0.1:8765/mcp"},
			MCPDetail{Label: "Bearer token: ", Value: "0123456789abcdef"},
			MCPDetail{Label: "Token file: ", Value: "mapedit-mcp.json"})
	}
	return e
}

// When requested the Map window opens in the middle with the server running,
// where a start without the server shows it, and does not open the server
// connection window by itself. The Window menu's MCP connection row opens it
// in the top right corner of the editor window, out of the Map window; the
// close button closes it and leaves the Map window as it was.
func TestMapEditorStartWithTheMCPServerKeepsTheMapWindowCentred(t *testing.T) {
	plain, server := startWithServerEditor(t, false), startWithServerEditor(t, true)
	for _, e := range []*MapEditor{plain, server} {
		if e.listKind() != "" {
			t.Fatal("editor opened a list")
		}
		e.menuAct("catalog")
	}
	cat, ok := plain.listSpec()
	if !ok || plain.listKind() != "catalog" {
		t.Fatalf("the start without the server shows no Map window: kind %q", plain.listKind())
	}
	want := layoutPopup(cat, plain.font, plain.bodyFont()).Rect
	if want.Min != plain.centreCorner(want.Size(), openPlace{}) {
		t.Fatalf("the Map window of the start without the server stands at %v, not in the middle", want.Min)
	}
	s, ok := server.listSpec()
	if !ok || server.listKind() != "catalog" {
		t.Fatalf("the start with the server shows no Map window: kind %q", server.listKind())
	}
	if got := layoutPopup(s, server.font, server.bodyFont()).Rect; got != want {
		t.Fatalf("the Map window with the server stands at %v, without it at %v", got, want)
	}
	if server.serverShown() {
		t.Fatal("the start with the server opened the connection window by itself")
	}
	openMenuRow(t, server, "window", mcpConnectionKey)
	win, ok := server.serverSpec()
	if !ok || !server.serverShown() {
		t.Fatal("the MCP connection row shows no server window")
	}
	l := layoutPopup(win, server.font, server.bodyFont())
	bounds := server.popupBounds()
	if l.Rect.Min.Y != bounds.Min.Y || l.Rect.Max.X != bounds.Max.X {
		t.Fatalf("the server window stands at %v, not in the top right corner of %v", l.Rect, bounds)
	}
	if l.Rect.Overlaps(want) {
		t.Fatalf("the server window %v covers the Map window %v", l.Rect, want)
	}
	if len(win.Rows) != 3 || win.Rows[0].Label != "http://127.0.0.1:8765/mcp" || win.Rows[1].Label != "Bearer token: 0123456789abcdef" {
		t.Fatalf("the server window shows %v", win.Rows)
	}
	chromeClick(server, center(l.Close))
	if server.serverShown() || server.ReportSelected() != -1 {
		t.Fatal("the close button left the server window open")
	}
	if s, ok := server.listSpec(); !ok || layoutPopup(s, server.font, server.bodyFont()).Rect != want {
		t.Fatal("closing the server window moved the Map window")
	}
}

// modListHost is a mod window host that lists two mods for the Map window's
// Mods block and records the path its open command is given.
type modListHost struct {
	mods   []InspectionMod
	opened []string
}

func (h *modListHost) OpenMods() []InspectionMod { return h.mods }
func (h *modListHost) ModStatus() ModStatus      { return ModStatus{} }
func (h *modListHost) WorkspaceFields(string) []InspectionField {
	return nil
}
func (h *modListHost) SetWorkspaceField(scope, key, value string) (*InspectionDocument, error) {
	if scope == "package" && key == "folder-open" {
		h.opened = append(h.opened, value)
	}
	return nil, nil
}

// startsWithModsEditor is an editor at its start over host, at 1920 by 1080,
// whose map opener answers a fresh map for any source.
func startsWithModsEditor(t *testing.T, host *modListHost) *MapEditor {
	t.Helper()
	open := func(source string) (*InspectionDocument, error) {
		v, err := NewViewer("editor", terrain.Grid{Width: 50, Height: 50, Tiles: make([]uint16, 2500)}, &terrain.Tileset{})
		if err != nil {
			return nil, err
		}
		return &InspectionDocument{Viewer: v, Source: source, Width: 50, Height: 50, SourceBytes: []byte("map")}, nil
	}
	maps := []EditorMap{{Key: "new/32x32", Label: "New map 32 x 32"}, {Key: "scenario/10.alm", Label: "The First Contact (10.alm)"}}
	e := NewMapEditor(panelFont(), maps, open)
	e.SetWords(words.For("en"))
	e.SetModHost(func() ModWindowHost { return host })
	e.enterCatalog()
	e.Layout(1920, 1080)
	return e
}

// The Map window's Mods block lists the mods the editor can open under its
// heading, after the new-map sizes, the single-player maps and the
// multiplayer maps, and a press on a mod opens it through the mod window's
// open command. The File... button asks for a map or a mod and opens either
// through its own open route.
func TestMapEditorMapsWindowListsModsAndFileOpensAMapOrMod(t *testing.T) {
	mods := []InspectionMod{
		{Label: "My Mod (my-mod)", Path: `C:\mods\my-mod`},
		{Label: "Packed (mod-packed.res) (packed)", Path: `C:\mods\mod-packed.res`},
	}
	host := &modListHost{mods: mods}
	e := startsWithModsEditor(t, host)
	rows, maps := e.catalogRows()
	var labels []string
	var choosable []bool
	for _, r := range rows {
		labels, choosable = append(labels, r.Text), append(choosable, r.Choosable)
	}
	want := []string{"Create new map", "  32 x 32", "Single-player maps", "  The First Contact (10.alm)",
		"Mods", "  My Mod (my-mod)", "  Packed (mod-packed.res) (packed)"}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("the map list reads %q, want %q", labels, want)
	}
	if len(choosable) != len(want) || choosable[4] || !choosable[5] || !choosable[6] {
		t.Fatalf("the rows' choose flags are %v", choosable)
	}
	if mod, ok := catalogModOf(maps[5]); !ok || mod != 0 {
		t.Fatalf("the first Mods row opens mod %d, ok %v", mod, ok)
	}
	if mod, ok := catalogModOf(maps[6]); !ok || mod != 1 {
		t.Fatalf("the second Mods row opens mod %d, ok %v", mod, ok)
	}
	s, ok := e.listSpec()
	if !ok {
		t.Fatal("the Map window does not show")
	}
	l := layoutPopup(s, e.font, e.bodyFont())
	chromeClick(e, center(l.List.Row(5)))
	if len(host.opened) != 1 || host.opened[0] != mods[0].Path {
		t.Fatalf("a press on a Mods row opened %q", host.opened)
	}
	if !e.ModWindowOpen() {
		t.Fatal("the press on a Mods row left the mod window closed")
	}
	for _, tc := range []struct {
		name, answer string
		openMap      bool
	}{
		{"map", `C:\maps\mine.alm`, true},
		{"mod folder", t.TempDir(), false},
		{"mod.toml", `C:\mods\my-mod\mod.toml`, false},
		{"packed mod", `C:\mods\mod-packed.res`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &modListHost{mods: mods}
			e := startsWithModsEditor(t, h)
			requests := make(chan pathdialog.Request, 1)
			e.SetPathDialog(func(r pathdialog.Request) (pathdialog.Result, error) {
				requests <- r
				return pathdialog.Result{Path: tc.answer}, nil
			}, "")
			s, ok := e.listSpec()
			if !ok {
				t.Fatal("the Map window does not show")
			}
			l := layoutPopup(s, e.font, e.bodyFont())
			chromeClick(e, center(l.Buttons[1]))
			finishEditorDialog(t, e)
			select {
			case r := <-requests:
				if r.Kind != pathdialog.OpenFile || r.Title != e.plainWord("editor.openany.title") || len(r.Filters) != 2 || !strings.Contains(strings.Join(r.Filters[0].Extensions, " "), "toml") {
					t.Fatalf("the File... window asked %+v", r)
				}
			default:
				t.Fatal("File... asked no system file window")
			}
			if tc.openMap {
				if e.Document() == nil || e.Document().Source != tc.answer && e.Document().Source != filepath.FromSlash(tc.answer) {
					t.Fatalf("File... opened map %v", e.Document())
				}
				if len(h.opened) != 0 {
					t.Fatalf("File... with a map ran the mod open with %q", h.opened)
				}
				return
			}
			if len(h.opened) != 1 || h.opened[0] != tc.answer {
				t.Fatalf("File... with a mod ran the mod open with %q", h.opened)
			}
		})
	}
}

// Opening a map while the MCP server window stands leaves that corner window
// the only window with the connection rows: the list popup is no second
// connection window, and the corner window keeps its corner.
// The start window drawn over it still closes.
func TestMapEditorMCPConnectionWindowIsNotListedTwiceAfterOpeningAMap(t *testing.T) {
	e := startsWithModsEditor(t, &modListHost{})
	e.SetMCPConnection("MCP http://127.0.0.1:8765/mcp", MCPDetail{Value: "http://127.0.0.1:8765/mcp"})
	if e.serverShown() {
		t.Fatal("the connection window opened by itself")
	}
	openMenuRow(t, e, "window", mcpConnectionKey)
	if err := e.openMap("scenario/10.alm"); err != nil {
		t.Fatal(err)
	}
	e.listShown = true
	if !e.serverShown() {
		t.Fatal("opening a map closed the server window")
	}
	if k := e.listKind(); k == "report" {
		t.Fatal("the list popup shows the server connection as a second report window")
	}
	if spec, ok := e.listSpec(); ok && len(spec.Rows) > 0 && spec.Rows[0].Label == "http://127.0.0.1:8765/mcp" {
		t.Fatal("the list popup lists the connection rows")
	}
	e.openReport([]InspectionFinding{{Text: "x"}}, "Check", nil)
	if e.serverShown() || e.listKind() != "report" {
		t.Fatal("the map check report does not replace the server window")
	}
	// The start window is drawn over the connection window: its cross and Esc
	// close it while the connection window stands, and that one closes by its
	// own cross.
	w, _ := newModesEditor(t, "workspace")
	w.doc.Edits.(*modesWorkspace).status = ModStatus{}
	w.Layout(1920, 1080)
	w.SetMCPConnection("MCP http://127.0.0.1:8765/mcp", MCPDetail{Value: "http://127.0.0.1:8765/mcp"}, MCPDetail{Label: "Bearer token: ", Value: "0123456789abcdef"},
		MCPDetail{Label: "Token file: ", Value: "mapedit-mcp.json"}, MCPDetail{Label: "Port: ", Value: "8765"}, MCPDetail{Label: "Tools: ", Value: "80"})
	if err := w.Key(mcpConnectionKey); err != nil {
		t.Fatal(err)
	}
	for _, how := range []string{"cross", "escape"} {
		if err := w.Key("package"); err != nil || !w.ModWindowOpen() {
			t.Fatalf("the mod window did not open: %v", err)
		}
		l, _ := w.popupLayoutOf(popObject)
		corner, _ := w.popupLayoutOf(popServer)
		if !center(l.Close).In(corner.Rect) {
			t.Fatalf("the cross at %v stands off the connection window %v", l.Close, corner.Rect)
		}
		if how == "cross" {
			chromeClick(w, center(l.Close))
		} else if err := w.Key("escape"); err != nil {
			t.Fatal(err)
		}
		if w.ModWindowOpen() || !w.serverShown() {
			t.Fatalf("%s: mod window open %t, connection window shown %t", how, w.ModWindowOpen(), w.serverShown())
		}
	}
	corner, _ := w.popupLayoutOf(popServer)
	chromeClick(w, center(corner.Close))
	if w.serverShown() {
		t.Fatal("the cross left the connection window open")
	}
}
