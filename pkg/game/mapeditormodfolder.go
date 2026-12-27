package game

import (
	"crypto/sha256"
	"encoding/hex"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// ModFolder is the mod at folder read as data for a diff of mods and a
// copy of rows: it is read as SetMod reads a mod (describedMod) into the
// document the open mod's pages read (document), and each page of rows is
// that page's fields over it, read by these edits with the folder's mod in
// place of the open one. The open mod and its workspace do not change.
func (s *mapInspectionEdits) ModFolder(folder string) (_ ui.ModFolderData, said error) {
	defer s.worded(&said)
	x := s.inspector
	var out ui.ModFolderData
	if !s.modPageHolds() {
		return out, wordErr("editor.moddiff.err.nomod")
	}
	e := mod.Load(folder)
	if e.Err != nil {
		return out, wordErr("editor.mod.err.folder", folder, e.Err)
	}
	tree, err := mod.OpenTree(folder)
	if err != nil {
		return out, wordErr("editor.mod.err.folder", folder, err)
	}
	m, err := x.describedMod(e.Dir, e, tree, x.pageLanguage())
	if err != nil {
		return out, err
	}
	d, err := m.document()
	if err != nil {
		return out, err
	}
	if !m.packed {
		out.Dir = m.dir
	}
	out.Files = map[string]string{}
	for _, name := range m.files {
		b, err := tree.ReadFile(name)
		if err != nil {
			return out, err
		}
		sum := sha256.Sum256(b)
		out.Files[name] = hex.EncodeToString(sum[:])
	}
	for _, r := range d.Missions {
		row := ui.ModFolderMission{Key: r.Key, Kind: r.Kind, Map: r.Map, Number: r.Number, After: r.After}
		if r.AutoGetMission != nil {
			row.Successor = *r.AutoGetMission
		}
		for _, l := range r.Links {
			row.Links = append(row.Links, ui.ModFolderLink{Mission: l.Mission, Sex: l.Sex, Class: l.Class})
		}
		out.Missions = append(out.Missions, row)
	}
	was := x.mod
	x.mod = m
	defer func() { x.mod = was }()
	t := s.editsOver(&editorWorkspaceState{Project: d})
	held, err := t.heldRows(d, nil, textFiles()...)
	if err != nil {
		return out, err
	}
	out.Texts = map[string]map[string]string{}
	for lang, set := range held.Strings {
		out.Texts[lang] = set
	}
	for _, r := range workspaceScopes {
		if r.rows == nil {
			continue
		}
		fields, kinds := t.ModPageFields(r.scope)
		out.Pages = append(out.Pages, ui.ModFolderPage{Scope: r.scope, Fields: fields, Kinds: kinds})
	}
	return out, nil
}
