package ui

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// import_mod_rows reads another mod (ModFolders) and its page's rows
// (modPageRows) and writes them as rows of the page's whole write as
// modRowCopies says: one edit, one undo step.

// rowsImport is an import_mod_rows call.
type rowsImport struct {
	FromMod string `json:"from_mod"`
	Page    string
	Keys    []string
	Rename  map[string]string
	Replace bool
	Dry     bool
}

// rowsPlan is an import's write and each row's key in the other mod.
type rowsPlan struct {
	rows  []ModPageRow
	from  []string
	files []map[string]string
	texts []string
}

func importModRowsCommand() editorCommand {
	var pages []string
	for _, p := range modRowPages {
		if len(modRowCopies[p.Scope]) > 0 {
			pages = append(pages, p.Name())
		}
	}
	return windowCommand("import_mod_rows", "Copy rows of a page of another mod into the open mod as one edit and one undo step, each row through the page's own write as write_<page> writes it: a new row by the page's add field, which makes its key here (the result's rows map each key of from_mod to its key here), then its fields; a row every mod's page shows (a spell, a town) is written over the open mod's row of that key. "+
		"Pictures the rows name are imported from from_mod's folder as write_<page> imports a file; one under a name the open mod holds already refuses unless replace is true. Texts come in every language through the row's text fields, under keys the page makes. "+
		"A choice naming another row of the page follows that row's key here when the call copies it; else it names the open mod's row of the key rename gives, or of the same key, and a row the open mod does not hold refuses, naming it. A row the page refuses (a name the mod holds already) refuses the call in the page's words and nothing changes: import_mod_rows changed nothing: <reason>. "+
		"A row arrives as the game reads it: the lines the game reads that the page shows but does not offer (a spell's cast_row, burst_row and imported, a body's frame times) are copied, a row that is off arrives off, and a row showing any other such line (kept: keys of the file the page cannot write) refuses the call, naming the row and the line; dry refuses the same. "+
		"Pages and kinds of row copied: items (item, weapon, change, material), spells (spell, global), towns (town), bodies (body), companions (join), settings (setting), speakers (speaker), globals (global)",
		[]commandArg{req("from_mod", textArg("The other mod's folder on the computer")),
			req("page", textArg("The page, as read_<page> names it", pages...)),
			req("keys", map[string]any{"type": "array", "minItems": 1, "items": textArg("A row key of from_mod's page, as read_<page> lists it there"), "description": "The rows to copy"}),
			opt("rename", map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"},
				"description": "Row key of from_mod to its key here: for a copied row the page names by a field (a global's or a body's name) the new name, for a copied row every mod shows the row here it is written over, for a row the call does not copy the open mod's row the copied rows' choices name instead"}),
			opt("replace", boolArg("Replace a picture the open mod holds with other bytes; default false, which refuses and changes nothing")),
			opt("dry", boolArg("List what the call would write (rows, files, texts, renames) and change nothing"))},
		(*MapEditor).decodeImportModRows, (*MapEditor).commandImportModRows)
}

func (e *MapEditor) decodeImportModRows(raw json.RawMessage) (rowsImport, error) {
	a, err := decodeArgs[rowsImport](raw, editorCommandArgs("import_mod_rows"))
	if err != nil {
		return a, err
	}
	if strings.TrimSpace(a.FromMod) == "" {
		return a, errors.New("from_mod names a mod's folder")
	}
	for i, k := range a.Keys {
		if slices.Contains(a.Keys[:i], k) {
			return a, fmt.Errorf("keys names row %q twice", k)
		}
	}
	return a, nil
}

func (e *MapEditor) commandImportModRows(a rowsImport) (editorChange, error) {
	i := slices.IndexFunc(modRowPages, func(p ModRowPage) bool { return p.Name() == a.Page })
	if i < 0 || len(modRowCopies[modRowPages[i].Scope]) == 0 {
		return editorChange{}, fmt.Errorf("import_mod_rows copies no rows of a page %q", a.Page)
	}
	p := modRowPages[i]
	host, ok := Seam[ModFolders](e.modEdits())
	if !ok {
		return editorChange{}, errors.New("import_mod_rows reads the other mod through the open mod's pages: open a mod in W first")
	}
	from, err := host.ModFolder(a.FromMod)
	if err != nil {
		return editorChange{}, fmt.Errorf("%s: %s", a.FromMod, e.mcpDisplay(err.Error()))
	}
	plan, err := e.importPlan(p, from, a)
	if err != nil {
		return editorChange{}, fmt.Errorf("import_mod_rows changed nothing: %s", err)
	}
	detail := map[string]any{"page": p.Name(), "files": plan.files, "texts": plan.texts, "renames": a.Rename}
	if plan.files == nil {
		detail["files"] = []map[string]string{}
	}
	if plan.texts == nil {
		detail["texts"] = []string{}
	}
	if a.Rename == nil {
		detail["renames"] = map[string]string{}
	}
	if a.Dry {
		detail["dry"], detail["rows"] = true, e.planRows(plan)
		return editorChange{detail: detail}, nil
	}
	ch, err := e.commandWritePage(modPageWrite{scope: p.Scope, name: p.Name(), rows: plan.rows, confirmed: a.Replace,
		retry: "call it again with the same arguments and replace true to replace"})
	if err != nil {
		return editorChange{}, fmt.Errorf("import_mod_rows changed nothing: %s", err)
	}
	keys, _ := ch.detail["rows"].([]string)
	got := map[string]string{}
	for j, k := range keys {
		got[plan.from[j]] = k
	}
	detail["rows"] = got
	ch.detail = detail
	return ch, nil
}

// importPlan is the write of a's rows of from's page p into the open mod.
func (e *MapEditor) importPlan(p ModRowPage, from ModFolderData, a rowsImport) (rowsPlan, error) {
	var plan rowsPlan
	at := slices.IndexFunc(from.Pages, func(f ModFolderPage) bool { return f.Scope == p.Scope })
	if at < 0 {
		return plan, fmt.Errorf("%s shows no %s page", a.FromMod, p.Name())
	}
	src := from.Pages[at]
	_, tree := modPageRows(src.Fields, src.Kinds)
	rows := everyRow(tree)
	_, here, err := e.modPageRead(p.Scope)
	if err != nil {
		return plan, err
	}
	hereRows := everyRow(here)
	shown := func(key string) bool {
		return slices.ContainsFunc(hereRows, func(r modPageRow) bool { return r.key == key })
	}
	held := func(key string) bool {
		return slices.ContainsFunc(rows, func(r modPageRow) bool { return r.key == key })
	}
	for old := range a.Rename {
		if !held(old) {
			return plan, fmt.Errorf("rename names %q, which is no row of the %s page of %s", old, p.Name(), a.FromMod)
		}
	}
	copies := modRowCopies[p.Scope]
	type copied struct {
		row  modPageRow
		copy int
	}
	var picked []copied
	for _, key := range a.Keys {
		i := slices.IndexFunc(rows, func(r modPageRow) bool { return r.key == key })
		if i < 0 {
			return plan, fmt.Errorf("the %s page of %s has no row %q", p.Name(), a.FromMod, key)
		}
		kind, _ := ModRowOf(key, src.Kinds)
		c := slices.IndexFunc(copies, func(c ModRowCopy) bool { return c.Kind == kind.Kind && kind.Parent == "" })
		if c < 0 {
			return plan, fmt.Errorf("row %q: the %s page's %s rows are not copied", key, p.Name(), kind.Kind)
		}
		picked = append(picked, copied{rows[i], c})
	}
	slices.SortStableFunc(picked, func(x, y copied) int { return x.copy - y.copy })
	order := map[string]int{}
	for i, c := range picked {
		order[c.row.key] = i + 1
	}
	for _, it := range picked {
		r, c := it.row, copies[it.copy]
		w := ModPageRow{Add: c.Add}
		name, renamed := a.Rename[r.key]
		switch {
		case c.Add == "":
			if w.Key = cmp.Or(name, r.key); !shown(w.Key) {
				return plan, fmt.Errorf("the open mod's %s page has no row %q to take row %q", p.Name(), w.Key, r.key)
			}
		case renamed && c.Key == "":
			return plan, fmt.Errorf("row %q: the %s page makes the key of a new %s row; rename maps a copied row only where the page names it by a field or every mod shows it", r.key, p.Name(), c.Kind)
		}
		off := false
		for _, f := range r.fields {
			held := f.f.ReadOnly || f.f.Action
			switch {
			case held && f.key == c.Off:
				off = true
				continue
			case held && slices.Contains(c.Shown, f.key):
				continue
			case held && !slices.Contains(c.Carried, f.key) && f.key != c.From && !slices.Contains(c.Pictures, f.key):
				return plan, fmt.Errorf("row %q shows %s (%s), which the %s page cannot write; leave the row out of keys", r.key, f.key, e.mcpDisplay(f.value), p.Name())
			}
			value := f.value
			if f.key == c.Key && renamed {
				value = name
			}
			pick, err := e.copiedChoice(f, order, a.Rename, shown, r.key, a.FromMod)
			if err != nil {
				return plan, err
			}
			if slices.Contains(c.Pictures, f.key) {
				if value == "" {
					continue
				}
				if from.Dir == "" {
					return plan, fmt.Errorf("%s is a packed file: row %q names the file %s, which is taken only from a mod folder", a.FromMod, r.key, value)
				}
				plan.files = append(plan.files, map[string]string{"row": r.key, "field": f.key, "file": value})
				value = filepath.Join(from.Dir, filepath.FromSlash(value))
			}
			if f.key == c.From && c.Add != "" {
				w.Value = value
				if pick != nil {
					pick.Field = ""
					w.Picks = append(w.Picks, *pick)
				}
				continue
			}
			if base, _, _ := strings.Cut(f.key, "."); slices.Contains(c.Texts, base) {
				plan.texts = append(plan.texts, r.key+"."+f.key)
			}
			if pick != nil {
				w.Picks = append(w.Picks, *pick)
			}
			w.Fields = append(w.Fields, ModField{Key: f.key, Value: value})
		}
		hereOff := false
		if i := slices.IndexFunc(hereRows, func(o modPageRow) bool { return o.key == w.Key }); i >= 0 && c.Off != "" {
			hereOff = slices.ContainsFunc(hereRows[i].fields, func(g modPageField) bool { return g.key == c.Off })
		}
		switch {
		case off && !hereOff:
			w.Fields = append(w.Fields, ModField{Key: c.OffPress})
		case !off && hereOff:
			w.Fields = append([]ModField{{Key: c.OnPress}}, w.Fields...)
		}
		plan.rows, plan.from = append(plan.rows, w), append(plan.from, r.key)
	}
	return plan, nil
}

// copiedChoice is the pick of choice field f of copied row key: the copy of
// the row it names (order), the open mod's row rename or the same key
// gives, or its label; nil for no choice.
func (e *MapEditor) copiedChoice(f modPageField, order map[string]int, rename map[string]string, shown func(string) bool, key, fromMod string) (*ModPick, error) {
	if fieldKind(f.f) != "choice" {
		return nil, nil
	}
	k := slices.IndexFunc(f.f.Choices, func(c InspectionChoice) bool { return c.Value == f.f.Value })
	if k < 0 {
		return nil, nil
	}
	row := f.f.ChoiceRows[f.f.Value]
	if row == "" {
		return &ModPick{Field: f.key, Label: f.f.Choices[k].Label}, nil
	}
	if n, ok := order[row]; ok {
		return &ModPick{Field: f.key, Of: n}, nil
	}
	if target := cmp.Or(rename[row], row); shown(target) {
		return &ModPick{Field: f.key, Row: target}, nil
	}
	return nil, fmt.Errorf("row %q names row %q of %s, which the call does not copy and the open mod does not hold; add it to keys or rename it to a row of the open mod", key, row, fromMod)
}

// planRows is a dry import's rows as data.
func (e *MapEditor) planRows(plan rowsPlan) []map[string]any {
	out := []map[string]any{}
	for i, r := range plan.rows {
		shown := func(field, value string) string {
			j := slices.IndexFunc(r.Picks, func(p ModPick) bool { return p.Field == field })
			switch {
			case j < 0:
				return value
			case r.Picks[j].Of > 0:
				return "the copy of " + plan.from[r.Picks[j].Of-1]
			case r.Picks[j].Row != "":
				return r.Picks[j].Row
			}
			return e.mcpDisplay(r.Picks[j].Label)
		}
		fields := []map[string]string{}
		for _, f := range r.Fields {
			fields = append(fields, map[string]string{"key": f.Key, "value": shown(f.Key, f.Value)})
		}
		row := map[string]any{"from": plan.from[i], "key": r.Key, "fields": fields}
		if r.Add != "" {
			row["add"], row["value"] = r.Add, shown("", r.Value)
		}
		out = append(out, row)
	}
	return out
}
