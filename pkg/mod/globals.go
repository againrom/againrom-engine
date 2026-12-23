package mod

import (
	"math"
	"slices"

	"againrom/pkg/locale"
	"againrom/pkg/scriptprofile"
)

// FirstGlobal and LastGlobal bound the id a mod's global variable takes, as
// the script limits state them; MaxGlobals is how many one mod declares.
const (
	FirstGlobal = scriptprofile.FirstGlobal
	LastGlobal  = scriptprofile.LastGlobal
	MaxGlobals  = LastGlobal - FirstGlobal + 1
)

// Global is one global variable a mod declares: the id a map names it by, a
// name for the editor and the checks, the value a run starts with, and
// optional notes per language code.
type Global struct {
	RowHead

	ID      int32
	Name    string
	Initial int32
	Notes   map[string]string
}

// GlobalData is the global variables the mods declare, each mod's in its
// file order.
type GlobalData struct {
	Globals []Global
}

// Empty reports whether no mod declares a global.
func (d GlobalData) Empty() bool { return len(d.Globals) == 0 }

// Of is the globals mod id declares, in its file order.
func (d GlobalData) Of(id string) []Global {
	var out []Global
	for _, g := range d.Globals {
		if g.Mod == id {
			out = append(out, g)
		}
	}
	return out
}

// Declares reports that mod id declares global n.
func (d GlobalData) Declares(id string, n int32) bool {
	return slices.ContainsFunc(d.Globals, func(g Global) bool { return g.Mod == id && g.ID == n })
}

// globalKind is the globals kind: [[global]] rows named by id. More than
// MaxGlobals of them repeat an id.
var globalKind = rowKind[int32, Global]{
	table: "global",
	id:    func(g Global) int32 { return g.ID },
	head:  func(g *Global) *RowHead { return &g.RowHead },
	rows:  func(d *Data) *[]Global { return &d.Globals.Globals },
	whole: true,
	fields: append([]kindField[Global]{
		named(boundField("id", FirstGlobal, LastGlobal, func(g *Global) *int32 { return &g.ID }, "glob.idisaglobal", "id is %d; a global takes an id from %d to %d")),
		needed(nameField("name", func(g *Global) *string { return &g.Name })),
		wholeField("initial", math.MinInt32, math.MaxInt32, func(g *Global) *int32 { return &g.Initial }),
	}, globalNotes()...),
	row: func(g *Global, above []Global) error {
		if slices.ContainsFunc(above, func(o Global) bool { return o.Name == g.Name }) {
			return g.bad("", "glob.thenamestandstwice", "the name %q stands twice in this file", g.Name)
		}
		return nil
	},
}

// globalNotes are the note keys of a global, one per language code.
func globalNotes() []kindField[Global] {
	var out []kindField[Global]
	for _, l := range locale.All() {
		out = append(out, kindField[Global]{name: l.Code,
			read: func(v rowValue, g *Global) error {
				if v.val.kind != tomlString {
					return v.bad("glob.thenotemustbe", "the %s note must be a string", v.key)
				}
				if g.Notes == nil {
					g.Notes = map[string]string{}
				}
				g.Notes[v.key] = v.val.str
				return nil
			},
			write: func(g Global) (string, error) {
				if s, ok := g.Notes[l.Code]; ok {
					return writeString(s)
				}
				return "", nil
			}})
	}
	return out
}

// ParseGlobals reads data/globals.toml of the mod id.
func ParseGlobals(id, file string, data []byte) (GlobalData, error) {
	list, err := globalKind.parse(id, file, data)
	return GlobalData{Globals: list}, err
}
